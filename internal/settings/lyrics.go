package settings

import (
	"math"
	"net"
	"net/url"
	"regexp"
	"slices"
	"strings"
)

// The ways of showing lyrics in Latin letters (LyricsRomanize).
const (
	// RomanizeUnder shows each line in Latin letters under it.
	RomanizeUnder = "under"
	// RomanizeOnly shows the lines in Latin letters in place of theirs.
	RomanizeOnly = "only"
)

// languageRe matches the code of a language, as "ja" or "zh-Hant".
var languageRe = regexp.MustCompile(`^[a-z]{2,3}(-[A-Z][a-z]{3})?$`)

// LyricStyle chooses how the full-screen lyrics look: their face, weight
// and size, how the lines away from the one sung fade and blur, and the glow
// of the words sung. The stage has its own ink over the cover, so the
// theme's colours don't change them.
type LyricStyle string

const (
	// LyricStyleGlow is Quicksand, round and bold, with a soft glow on the
	// words as they are sung and the lines away from them blurred.
	LyricStyleGlow LyricStyle = "glow"
	// LyricStyleFocus is Roboto Flex in bold, the lines away from the one
	// sung fading and blurring in steps.
	LyricStyleFocus LyricStyle = "focus"
	// LyricStyleSimple is Selawik, as the rest of MixYun is set: no
	// blur, the lines away from the one sung only fading.
	LyricStyleSimple LyricStyle = "simple"
	// LyricStyleBold is Archivo SemiCondensed ExtraBold, large and tight,
	// as a poster is.
	LyricStyleBold LyricStyle = "bold"
	// LyricStyleCalm is Roboto Flex in medium, small and calm: a light fade
	// and no glow.
	LyricStyleCalm LyricStyle = "calm"
	// LyricStyleSpotlight is Selawik Bold, very large, the lines away from
	// the one sung blurred hard.
	LyricStyleSpotlight LyricStyle = "spotlight"
	// LyricStyleCustom is the style the user shapes in LyricsCustom: its
	// face, weight, line height, fade, blur, glow and cover corners.
	LyricStyleCustom LyricStyle = "custom"
)

// LyricStyles are the lyrics' styles, in the order the settings list them.
// The first is the one a new install has, and the one a style the settings
// don't know becomes.
var LyricStyles = []LyricStyle{LyricStyleSpotlight, LyricStyleGlow, LyricStyleFocus, LyricStyleSimple, LyricStyleBold, LyricStyleCalm, LyricStyleCustom}

// The faces the custom lyrics style can be set in, in the order the settings
// offer them.
const (
	LyricFaceSelawik   = "selawik"
	LyricFaceQuicksand = "quicksand"
	LyricFaceRoboto    = "roboto"
	LyricFaceArchivo   = "archivo"
)

// LyricFaces are the faces of the custom lyrics style, in the order the
// settings list them. The first is the one a new install has, and the one a
// face the settings don't know becomes.
var LyricFaces = []string{LyricFaceSelawik, LyricFaceQuicksand, LyricFaceRoboto, LyricFaceArchivo}

// LyricCustom is the style of the full-screen lyrics when LyricsStyle is
// LyricStyleCustom. Its bounds keep a line sung readable and the lines
// around it fading and blurring as they lie farther from it.
type LyricCustom struct {
	// Face is the typeface, one of LyricFaces.
	Face string `json:"face"`
	// Weight is the weight of the letters: 400 to 800, in steps of 100.
	Weight int `json:"weight"`
	// Leading is the line height, a multiple of the text size: 0.95 to 1.6.
	Leading float64 `json:"leading"`
	// Dim is the opacity of the lines beside the one sung, 0.2 to 0.7.
	Dim float64 `json:"dim"`
	// Fade is how much each line farther away takes off Dim, from 0 to 0.15.
	Fade float64 `json:"fade"`
	// Floor is the least opacity a far line keeps, 0.1 to 0.5, up to Dim.
	Floor float64 `json:"floor"`
	// Blur is the blur each line of distance from the one sung takes on, in
	// DIPs, from 0 to 4.
	Blur float64 `json:"blur"`
	// MaxBlur is the most blur a far line takes on, in DIPs, 0 to 16.
	MaxBlur float64 `json:"maxBlur"`
	// Glow is the blur of the glow behind the words sung, in DIPs, 0 to 16.
	Glow float64 `json:"glow"`
	// Cover is the corner radius of the track's cover, in DIPs, 0 to 32.
	Cover float64 `json:"cover"`
	// Scrim is how dark the blurred cover is under the lyrics, from
	// MinLyricsScrim to 0.9, so that the stage's white ink reads on any cover.
	Scrim float64 `json:"scrim"`
}

// The bounds of the custom style's values, shared by the settings that keep
// them and the controls that set them.
const (
	MinLyricWeight  = 400
	MaxLyricWeight  = 800
	LyricWeightStep = 100
	MinLyricLeading = 0.95
	MaxLyricLeading = 1.6
	MinLyricDim     = 0.2
	MaxLyricDim     = 0.7
	MinLyricFade    = 0
	MaxLyricFade    = 0.15
	MinLyricFloor   = 0.1
	MaxLyricFloor   = 0.5
	MinLyricBlur    = 0
	MaxLyricBlur    = 4
	MinLyricMaxBlur = 0
	MaxLyricMaxBlur = 16
	MinLyricGlow    = 0
	MaxLyricGlow    = 16
	MinLyricCover   = 0
	MaxLyricCover   = 32
	MinLyricsScrim  = 0.62
	MaxLyricsScrim  = 0.9
)

// DefaultLyricCustom is the custom style of a new install: Selawik Bold,
// with a soft glow and a modest fade and blur.
func DefaultLyricCustom() LyricCustom {
	return LyricCustom{
		Face: LyricFaceSelawik, Weight: 700, Leading: 1.2,
		Dim: 0.42, Fade: 0.06, Floor: 0.16,
		Blur: 1.5, MaxBlur: 6, Glow: 6, Cover: 12, Scrim: 0.64,
	}
}

// Clean puts each value of the custom style in its range, and the default
// in place of one missing or invalid.
func (c LyricCustom) Clean() LyricCustom {
	d := DefaultLyricCustom()
	if !slices.Contains(LyricFaces, c.Face) {
		c.Face = d.Face
	}
	if c.Weight < MinLyricWeight || c.Weight > MaxLyricWeight {
		c.Weight = d.Weight
	}
	if !(c.Leading >= MinLyricLeading && c.Leading <= MaxLyricLeading) {
		c.Leading = d.Leading
	}
	if !(c.Dim >= MinLyricDim && c.Dim <= MaxLyricDim) {
		c.Dim = d.Dim
	}
	if !(c.Fade >= MinLyricFade && c.Fade <= MaxLyricFade) {
		c.Fade = d.Fade
	}
	if !(c.Floor >= MinLyricFloor && c.Floor <= MaxLyricFloor) {
		c.Floor = d.Floor
	}
	c.Floor = min(c.Floor, c.Dim)
	if !(c.Blur >= MinLyricBlur && c.Blur <= MaxLyricBlur) {
		c.Blur = d.Blur
	}
	if !(c.MaxBlur >= MinLyricMaxBlur && c.MaxBlur <= MaxLyricMaxBlur) {
		c.MaxBlur = d.MaxBlur
	}
	c.MaxBlur = max(c.MaxBlur, c.Blur)
	if !(c.Glow >= MinLyricGlow && c.Glow <= MaxLyricGlow) {
		c.Glow = d.Glow
	}
	if !(c.Cover >= MinLyricCover && c.Cover <= MaxLyricCover) {
		c.Cover = d.Cover
	}
	if !(c.Scrim >= MinLyricsScrim && c.Scrim <= MaxLyricsScrim) {
		c.Scrim = d.Scrim
	}
	return c
}

// The bounds of the scale of the full-screen lyrics' text (LyricsSize), and
// the step the settings move it by.
const (
	MinLyricsSize  = 0.6
	MaxLyricsSize  = 1.8
	LyricsSizeStep = 0.1
)

// The bounds of the timing of lyrics, in milliseconds (LyricsOffset, and
// each song's own), and the steps the controls move it by: the slider of
// Settings goes LyricsOffsetSlider either way, and a timing typed goes as
// far as MaxLyricsOffset.
const (
	MaxLyricsOffset    = 120_000
	LyricsOffsetSlider = 10_000
	LyricsOffsetStep   = 50
)

// CleanLyricsOffset is the timing of lyrics ms, in milliseconds, within
// MaxLyricsOffset either way.
func CleanLyricsOffset(ms int) int { return min(max(ms, -MaxLyricsOffset), MaxLyricsOffset) }

// LyricBallMotion chooses how the ball of the full-screen lyrics goes from the
// last word of a line to the first of the next, where it hops from word to
// word over each line as the words are sung.
type LyricBallMotion string

const (
	// LyricBallMix has a different motion for each line, in an order the
	// line's place in the song sets.
	LyricBallMix LyricBallMotion = "mix"
	// LyricBallHop is one arc, as the hops between words are.
	LyricBallHop LyricBallMotion = "hop"
	// LyricBallBoomerang throws the ball out past the end of the line, and has
	// it curve back to the next.
	LyricBallBoomerang LyricBallMotion = "boomerang"
	// LyricBallLoop has it turn a loop over the last word, and dive to the
	// next line.
	LyricBallLoop LyricBallMotion = "loop"
	// LyricBallDive has it rise a little, as to gather itself, and drop to the
	// next line in one swoop.
	LyricBallDive LyricBallMotion = "dive"
	// LyricBallRicochet has it bounce off the right edge of the lyrics and
	// their floor on its way to the next line.
	LyricBallRicochet LyricBallMotion = "ricochet"
)

// LyricBallMotions are the ball's motions between lines, in the order the
// settings list them. The first is the one a new install has, and the one a
// motion the settings don't know becomes.
var LyricBallMotions = []LyricBallMotion{LyricBallMix, LyricBallHop, LyricBallBoomerang, LyricBallLoop, LyricBallDive, LyricBallRicochet}

// Lyrics is how the lyrics show, as the user leaves the switches beside
// them.
type Lyrics struct {
	// LyricsPlain shows synchronized lyrics as plain text.
	LyricsPlain bool `json:"lyricsPlain"`
	// LyricsInterludeComments shows top comments during quiet parts of the
	// lyrics: the intro, long gaps and the outro.
	LyricsInterludeComments bool `json:"lyricsInterludeComments,omitempty"`
	// LyricsSources are the sources of lyrics as the user put them in
	// order and switched them off, by their keys; none asks every source,
	// in their own order (SourceOrder).
	LyricsSources []LyricsSource `json:"lyricsSources"`
	// LyricsPreferWords has lyrics timed word by word from a later source
	// win over lyrics timed line by line from an earlier one.
	LyricsPreferWords bool `json:"lyricsPreferWords"`
	// LyricsTimeVideos times a music video's lyrics that are its song's,
	// as LRCLIB has them, to the video: MixYun finds where the song
	// starts in it, comparing the two recordings' audio, and moves each
	// line by that much (#565). Off, they keep the song's times.
	LyricsTimeVideos bool `json:"lyricsTimeVideos"`
	// LyricsOffset moves the synced lyrics of every song, in milliseconds:
	// earlier above 0, as an LRC [offset:] tag does, and later below, for an
	// output that sounds late, as Bluetooth headphones may (#610). It adds
	// to the timing each song has of its own, and, as a delay of the output,
	// grows with the speed the track plays at. From -MaxLyricsOffset to
	// MaxLyricsOffset.
	LyricsOffset int `json:"lyricsOffset"`
	// LyricsCaptionLanguage is the language of the captions lyrics come
	// from, a code of ISO 639-1 as "ja", when the video has captions in
	// it; "" is the video's own.
	LyricsCaptionLanguage string `json:"lyricsCaptionLanguage"`
	// LyricsStyle is the style of the full-screen lyrics, one of
	// LyricStyles.
	LyricsStyle LyricStyle `json:"lyricsStyle"`
	// LyricsCustom shapes the full-screen lyrics when LyricsStyle is
	// LyricStyleCustom.
	LyricsCustom LyricCustom `json:"lyricsCustom"`
	// LyricsSize scales the text of the full-screen lyrics, from
	// MinLyricsSize to MaxLyricsSize, in steps of LyricsSizeStep.
	LyricsSize float64 `json:"lyricsSize"`
	// LyricsBall has a ball bounce from word to word over the line of the
	// full-screen lyrics that is sung, for lyrics timed word by word.
	LyricsBall bool `json:"lyricsBall"`
	// LyricsBallMotion is how the ball goes from one line to the next, one of
	// LyricBallMotions.
	LyricsBallMotion LyricBallMotion `json:"lyricsBallMotion"`
	// LyricsTranslate are the languages of the lyrics the user translates,
	// codes of ISO 639-1 as "ja": their translation shows under each line.
	// "" stands for lyrics whose language MixYun can't tell.
	LyricsTranslate []string `json:"lyricsTranslate"`
	// LyricsRomanize shows the lyrics of a language in Latin letters,
	// RomanizeUnder or RomanizeOnly, by the language's code; lyrics of
	// other languages show as they are written.
	LyricsRomanize map[string]string `json:"lyricsRomanize"`
}

// defaultLyrics is how a new install shows the lyrics.
func defaultLyrics() Lyrics {
	var l Lyrics
	l.LyricsSources = []LyricsSource{}
	l.LyricsTimeVideos = true
	l.LyricsStyle = LyricStyles[0]
	l.LyricsCustom = DefaultLyricCustom()
	l.LyricsSize = 1
	l.LyricsBall = true
	l.LyricsBallMotion = LyricBallMotions[0]
	l.LyricsTranslate = []string{}
	l.LyricsRomanize = map[string]string{}
	return l
}

// clean is l without the languages that aren't one.
func (l Lyrics) clean() Lyrics {
	l.LyricsSources = cleanSources(l.LyricsSources)
	if !languageRe.MatchString(l.LyricsCaptionLanguage) {
		l.LyricsCaptionLanguage = ""
	}
	if !slices.Contains(LyricStyles, l.LyricsStyle) {
		l.LyricsStyle = LyricStyles[0]
	}
	l.LyricsCustom = l.LyricsCustom.Clean()
	if !(l.LyricsSize >= MinLyricsSize && l.LyricsSize <= MaxLyricsSize) {
		l.LyricsSize = 1
	}
	l.LyricsSize = math.Round(l.LyricsSize*10) / 10
	l.LyricsOffset = CleanLyricsOffset(l.LyricsOffset)
	if !slices.Contains(LyricBallMotions, l.LyricsBallMotion) {
		l.LyricsBallMotion = LyricBallMotions[0]
	}
	translate := []string{}
	for _, lang := range l.LyricsTranslate {
		if (lang == "" || languageRe.MatchString(lang)) && !slices.Contains(translate, lang) && len(translate) < 200 {
			translate = append(translate, lang)
		}
	}
	l.LyricsTranslate = translate
	romanize := map[string]string{}
	for lang, how := range l.LyricsRomanize {
		if (lang == "" || languageRe.MatchString(lang)) && (how == RomanizeUnder || how == RomanizeOnly) && len(romanize) < 200 {
			romanize[lang] = how
		}
	}
	l.LyricsRomanize = romanize
	return l
}

// Translation is the language lyrics translate to, as Settings › Playback
// › Lyrics sets it. It is apart from Lyrics, as settings.json has its key
// after the playback's.
type Translation struct {
	// LyricsTranslateTo is the language lyrics translate to, a code of ISO
	// 639-1; "" is the system's.
	LyricsTranslateTo string `json:"lyricsTranslateTo"`
	// LyricsLLMURL is the server of the language model that translates
	// lyrics without a translation of their own, in place of Unison: its
	// base URL, as "https://api.openai.com/v1", of a server that speaks
	// OpenAI's chat completions; "" leaves translations to Unison. Its API
	// key is kept in the system's credential store.
	LyricsLLMURL string `json:"lyricsLlmUrl"`
	// LyricsLLMModel is the model LyricsLLMURL translates with, as
	// "gpt-4o-mini".
	LyricsLLMModel string `json:"lyricsLlmModel"`
}

// LLM tells whether a language model translates lyrics.
func (t Translation) LLM() bool { return t.LyricsLLMURL != "" && t.LyricsLLMModel != "" }

// LLMURL accepts an explicit HTTP or HTTPS endpoint, including servers
// hosted on another machine. Presets keep their original scheme.
func LLMURL(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && u.Hostname() != "" && (u.Scheme == "https" || u.Scheme == "http")
}

// LLMRemoteHTTP reports when lyrics and the API key would leave this
// machine over an unencrypted connection.
func LLMRemoteHTTP(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "http" || u.Hostname() == "" {
		return false
	}
	host := u.Hostname()
	return !strings.EqualFold(host, "localhost") && !net.ParseIP(host).IsLoopback()
}

// clean is t with the system's language in place of one that isn't one.
func (t Translation) clean() Translation {
	if !languageRe.MatchString(t.LyricsTranslateTo) {
		t.LyricsTranslateTo = ""
	}
	t.LyricsLLMURL = strings.TrimSpace(t.LyricsLLMURL)
	if !LLMURL(t.LyricsLLMURL) {
		t.LyricsLLMURL = ""
	}
	t.LyricsLLMModel = strings.TrimSpace(t.LyricsLLMModel)
	return t
}
