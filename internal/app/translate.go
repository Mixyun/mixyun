package app

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/lyrics"
)

const (
	// translationsKept bounds the translations kept on disk: past it, the
	// least used go.
	translationsKept = 1000
	// firstHold is how long Unison isn't asked for translations after it
	// first says it is rate limited, and longestHold the longest: each
	// rate limit in a row holds it off twice as long as the one before.
	firstHold, longestHold = 30 * time.Second, 10 * time.Minute
)

// errHeldOff is a translation not asked for while Unison's translation is
// rate limited.
var errHeldOff = fmt.Errorf("%w: not asking again yet", lyrics.ErrRateLimited)

// translations keeps the translations of lyrics on disk, a file each, by
// track, language and lyrics, and holds off asking Unison for more while
// its translation is rate limited.
type translations struct {
	dir string
	// keep bounds the translations kept, translationsKept but in tests.
	keep int
	now  func() time.Time

	mu sync.Mutex
	// until is when Unison may be asked again, after a rate limit, and
	// hold how long that one held it off.
	until         time.Time
	hold          time.Duration
	gatewayFailed bool
	gatewayUntil  time.Time
}

func newTranslations(dir string) *translations {
	return &translations{dir: dir, keep: translationsKept, now: time.Now}
}

// translationKey names the translation of the lines of a track's lyrics
// into the language to: a translation of other lyrics of the track, as
// another source's, is another.
func translationKey(trackID, to string, lines []string) string {
	h := sha256.New()
	fmt.Fprintf(h, "%s\x00%s\x00%d", trackID, to, len(lines))
	for _, l := range lines {
		fmt.Fprintf(h, "\x00%s", l)
	}
	return hex.EncodeToString(h.Sum(nil))[:32]
}

// get returns the translation kept under key, of n lines.
func (t *translations) get(key string, n int) (lyrics.Translation, bool) {
	path := filepath.Join(t.dir, key+".json")
	data, err := os.ReadFile(path)
	if err != nil {
		return lyrics.Translation{}, false
	}
	var tr lyrics.Translation
	if json.Unmarshal(data, &tr) != nil || len(tr.Lines) != n {
		return lyrics.Translation{}, false
	}
	// Used now, it is among the last to go.
	now := t.now()
	os.Chtimes(path, now, now)
	return tr, true
}

// put keeps tr under key, and lets the least used translations go past
// those kept.
func (t *translations) put(key string, tr lyrics.Translation) error {
	data, err := json.Marshal(tr)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(t.dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(t.dir, "*.tmp")
	if err != nil {
		return err
	}
	_, err = tmp.Write(data)
	if err = cmp.Or(err, tmp.Close()); err == nil {
		err = os.Rename(tmp.Name(), filepath.Join(t.dir, key+".json"))
	}
	if err != nil {
		os.Remove(tmp.Name())
		return err
	}
	t.prune()
	return nil
}

// prune lets the least used translations go past those kept.
func (t *translations) prune() {
	entries, err := os.ReadDir(t.dir)
	if err != nil || len(entries) <= t.keep {
		return
	}
	type file struct {
		name string
		used time.Time
	}
	var files []file
	for _, e := range entries {
		if info, err := e.Info(); err == nil && strings.HasSuffix(e.Name(), ".json") {
			files = append(files, file{e.Name(), info.ModTime()})
		}
	}
	slices.SortFunc(files, func(a, b file) int { return a.used.Compare(b.used) })
	for _, f := range files[:max(len(files)-t.keep, 0)] {
		os.Remove(filepath.Join(t.dir, f.name))
	}
}

// blocked returns the reason to wait before the next Unison translation.
func (t *translations) blocked() error {
	t.mu.Lock()
	defer t.mu.Unlock()
	now := t.now()
	if now.Before(t.until) {
		return errHeldOff
	}
	if now.Before(t.gatewayUntil) {
		return lyrics.ErrUnavailable
	}
	return nil
}

// answered holds off asking Unison again after it said it was rate
// limited, twice as long each time in a row, and asks it again at once
// after it answered.
func (t *translations) answered(err error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	// Allow one immediate retry for a transient gateway error. During an
	// outage, avoid asking the same gateway on every track change.
	if errors.Is(err, lyrics.ErrTranslationGateway) {
		if t.gatewayFailed {
			t.gatewayUntil = t.now().Add(firstHold)
		}
		t.gatewayFailed = true
		return
	}
	t.gatewayFailed = false
	switch {
	case errors.Is(err, lyrics.ErrRateLimited):
		t.hold = min(max(t.hold*2, firstHold), longestHold)
		t.until = t.now().Add(t.hold)
	case err == nil:
		t.hold, t.until = 0, time.Time{}
		t.gatewayUntil = time.Time{}
	}
}

// resume asks Unison again at the next translation, as the user asked.
func (t *translations) resume() {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.until = time.Time{}
	t.gatewayUntil = time.Time{}
}

// Source translations from plugins can lack a language tag. Detect the
// language across all translated lines while retaining gaps in the original.
func sourceTranslation(l lyrics.Lyrics, to string) (lyrics.Translation, bool) {
	var text []lyrics.Line
	for i, line := range l.Lines {
		value := strings.TrimSpace(line.Translation)
		if value == "" || value == "//" || value == strings.TrimSpace(line.Text) {
			continue
		}
		if text == nil {
			text = make([]lyrics.Line, len(l.Lines))
		}
		text[i].Text = value
	}
	if text == nil || to == "" || lyrics.GuessLanguage(text) != to {
		return lyrics.Translation{}, false
	}
	tr := lyrics.Translation{From: l.Language, To: to, Lines: make([]lyrics.TranslatedLine, len(text))}
	for i, line := range text {
		tr.Lines[i].Text = line.Text
	}
	return tr, true
}

// TranslateLyrics prefers a matching source translation in automatic mode,
// then uses the cached or remote translation from the selected service.
//
// After Unison said its translation was rate limited, it isn't asked
// again for a while, from 30 seconds to 10 minutes, unless TranslateAgain
// asks it to.
func (c *Catalog) TranslateLyrics(ctx context.Context, track media.Track, l lyrics.Lyrics, to string) (lyrics.Translation, error) {
	translationSource := c.LyricsPreference(track).TranslationSource
	if translationSource == "" || translationSource == TranslationAuto {
		if tr, ok := sourceTranslation(l, to); ok {
			return tr, nil
		}
	}
	lines := make([]string, len(l.Lines))
	for i, line := range l.Lines {
		lines[i] = line.Text
	}
	// The user's language model, when they chose one, in place of Unison:
	// its translations are kept apart, by its server and model.
	set := c.a.settings.Get().Clean()
	useLLM := set.LLM() && translationSource != TranslationUnison
	key := translationKey(track.ID, to, lines)
	if useLLM {
		key = translationKey(track.ID, to+"\x00"+set.LyricsLLMURL+"\x00"+set.LyricsLLMModel, lines)
	}
	if tr, ok := c.a.translations.get(key, len(lines)); ok {
		return tr, nil
	}
	var tr lyrics.Translation
	var err error
	if useLLM {
		llm := lyrics.LLM{URL: set.LyricsLLMURL, Model: set.LyricsLLMModel, Key: c.a.llm.load()}
		tr, err = llm.Translate(ctx, lines, to, l.Language, lyrics.LLMOptions{SkipRomanization: !llmRomanizes(l.Language)})
	} else {
		if err := c.a.translations.blocked(); err != nil {
			return lyrics.Translation{}, translationError{err}
		}
		tr, err = c.a.unison.Translate(ctx, lines, to, l.Language, c.videoID(track))
		c.a.translations.answered(err)
	}
	if err != nil {
		log.Printf("mixmusic: the translation of the lyrics of %s: %v", track.ID, err)
		return lyrics.Translation{}, translationError{err}
	}
	if err := c.a.translations.put(key, tr); err != nil {
		log.Printf("mixmusic: keeping the translation of the lyrics of %s: %v", track.ID, err)
	}
	return tr, nil
}

// llmRomanizes reports whether a language model is asked for lines in
// Latin letters too: MixMusic romanizes every script on the computer, but
// Arabic prefers the romanization it brings, and Dhivehi has none here.
func llmRomanizes(lang string) bool { return lang == "ar" || lang == "dv" }

// TranslateAgain has the next translation ask Unison, though it said its
// translation was rate limited not long ago: the user asked to try again.
func (c *Catalog) TranslateAgain() { c.a.translations.resume() }

// translationError is why a translation doesn't show, in the words the
// lyrics show it with.
type translationError struct{ err error }

func (e translationError) Error() string { return "Translation isn't available right now." }
func (e translationError) Unwrap() error { return e.err }

// Language returns the language the user reads, which lyrics translate to
// unless they chose another: the system's first preferred language, as a
// code to translate into, as "en" or "zh-Hant"; English before MixMusic
// runs.
func (s *System) Language() string {
	if !mygo.App.IsReady() {
		return "en"
	}
	langs := mygo.App.PreferredLanguages()
	if len(langs) == 0 {
		return "en"
	}
	return translationLanguage(langs[0])
}

// translationLanguage returns the language of a BCP 47 tag as a code to
// translate into: the language alone, as "pt" for "pt-BR", but Chinese in
// traditional characters, "zh-Hant", and the codes of today for the old.
func translationLanguage(tag string) string {
	parts := strings.Split(strings.ReplaceAll(strings.TrimSpace(tag), "_", "-"), "-")
	lang := strings.ToLower(parts[0])
	if len(lang) < 2 || len(lang) > 3 || strings.Trim(lang, "abcdefghijklmnopqrstuvwxyz") != "" {
		return "en"
	}
	switch lang {
	case "zh":
		// The script, when the tag names one, else the region.
		for _, p := range parts[1:] {
			switch strings.ToLower(p) {
			case "hans":
				return "zh"
			case "hant", "tw", "hk", "mo":
				return "zh-Hant"
			}
		}
	case "nb", "nn":
		return "no"
	case "iw":
		return "he"
	case "in":
		return "id"
	case "fil":
		return "tl"
	}
	return lang
}
