package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/fzn0x/mixmusic/internal/core/catalog"
	"github.com/fzn0x/mixmusic/internal/core/control"
	"github.com/fzn0x/mixmusic/internal/core/lyricssources"
	"github.com/fzn0x/mixmusic/internal/core/paths"
	"github.com/fzn0x/mixmusic/internal/core/secrets"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/netease"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/qqmusic"
	"github.com/fzn0x/mixmusic/internal/remote"
	"github.com/fzn0x/mixmusic/internal/romanize"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/internal/tui"
	"github.com/fzn0x/mixmusic/lyrics"
)

// RemoteBackend implements tui.Backend as a lightweight remote controller of a
// running Mixyun desktop instance over internal/remote using the desktop session's
// ephemeral Ed25519 identity (no pairing step, no second player or library copy).
type RemoteBackend struct {
	dirs    paths.Dirs
	setMu   sync.RWMutex
	set     settings.Settings
	setData []byte
	// setVersion is the desktop settings version last taken in, and
	// setStat the file's stat for a desktop that tells no version.
	setVersion    uint64
	setVersionSet bool
	setModTime    time.Time
	setSize       int64
	setStatSet    bool
	// A failed reload retries on the next state, then backs off so
	// progress states don't read the file over and over while it fails.
	settingsFailSet     bool
	settingsFailVersion uint64
	settingsFailCount   int
	settingsRetryAt     time.Time
	// readFile reads settings.json; tests count its calls.
	readFile func(string) ([]byte, error)
	// now is the clock for retry backoff; tests control it.
	now     func() time.Time
	session *remote.Session

	// identities maps a media track ID to the NetEase recording the desktop
	// says it is or is matched to. Entry stays the queue identity.
	identityMu sync.RWMutex
	identities map[string]string

	neteaseOnce  sync.Once
	netease      *netease.Client
	neteaseStore secrets.JSON[string]

	lyricsOnce   sync.Once
	lrclib       *lyrics.Client
	unison       *lyrics.Unison
	betterLyrics *lyrics.BetterLyrics

	canSearch   bool
	sourcesMu   sync.RWMutex
	sourceNames map[media.Source]string
	noticeMu    sync.Mutex
	noticeFns   map[int]func(player.Notice)
	nextNotice  int
}

// readRemoteSettings reads the settings the desktop keeps in the shared data
// folder, or the defaults when it has none that read.
func readRemoteSettings(dirs paths.Dirs) (settings.Settings, []byte) {
	if dirs.Data == "" {
		return settings.Default(), nil
	}
	data, err := os.ReadFile(filepath.Join(dirs.Data, "settings.json"))
	if err != nil {
		return settings.Default(), nil
	}
	parsed, err := settings.Decode(data)
	if err != nil {
		return settings.Default(), nil
	}
	return parsed.Clean(), data
}

const remoteSettingsRetry = 2 * time.Second

func (r *RemoteBackend) readSettingsFile(path string) ([]byte, error) {
	if r.readFile != nil {
		return r.readFile(path)
	}
	return os.ReadFile(path)
}

func (r *RemoteBackend) currentTime() time.Time {
	if r.now != nil {
		return r.now()
	}
	return time.Now()
}

// recordSettingsFailure retries the same version on the next state, then
// waits remoteSettingsRetry before trying again, so a file that stays
// unreadable or malformed doesn't cause a read for every progress state.
func (r *RemoteBackend) recordSettingsFailure(version uint64, now time.Time) {
	r.setMu.Lock()
	defer r.setMu.Unlock()
	if !r.settingsFailSet || r.settingsFailVersion != version {
		r.settingsFailSet = true
		r.settingsFailVersion = version
		r.settingsFailCount = 0
	}
	r.settingsFailCount++
	if r.settingsFailCount >= 2 {
		r.settingsRetryAt = now.Add(remoteSettingsRetry)
	}
}

// reloadSettings takes in an edit of the desktop's settings.json when the
// desktop's settings version changes. A desktop that tells no version
// falls back to looking at the file's stat, not reading it on every state.
func (r *RemoteBackend) reloadSettings(version uint64) {
	if r.dirs.Data == "" {
		return
	}
	path := filepath.Join(r.dirs.Data, "settings.json")
	now := r.currentTime()
	r.setMu.RLock()
	seen := r.setVersionSet
	last := r.setVersion
	statSet, modTime, size := r.setStatSet, r.setModTime, r.setSize
	failSet, failVersion, failCount, retryAt := r.settingsFailSet, r.settingsFailVersion, r.settingsFailCount, r.settingsRetryAt
	r.setMu.RUnlock()
	if seen && version != 0 && last == version {
		return
	}
	var info os.FileInfo
	if version == 0 {
		var err error
		if info, err = os.Stat(path); err != nil {
			return
		}
		if seen && last == 0 && statSet && info.ModTime().Equal(modTime) && info.Size() == size {
			return
		}
	}
	if failSet && failVersion == version && failCount >= 2 && now.Before(retryAt) {
		return
	}
	data, err := r.readSettingsFile(path)
	if err != nil {
		r.recordSettingsFailure(version, now)
		return
	}
	parsed, decodeErr := settings.Decode(data)
	if decodeErr != nil {
		r.recordSettingsFailure(version, now)
		return
	}
	set := parsed.Clean()
	r.setMu.Lock()
	defer r.setMu.Unlock()
	// Commit the version and stat only once the file read and decoded, so a
	// failed reload is retried by the next state of the same version.
	r.setVersion, r.setVersionSet = version, true
	if version == 0 && info != nil {
		r.setModTime, r.setSize, r.setStatSet = info.ModTime(), info.Size(), true
	} else {
		r.setStatSet = false
	}
	r.settingsFailSet, r.settingsFailCount = false, 0
	r.settingsRetryAt = time.Time{}
	if bytes.Equal(data, r.setData) {
		return
	}
	r.set, r.setData = set, data
}

// NewRemoteBackend connects to a running desktop Mixyun's local remote server
// at addr using the identity of the active desktop session.
func NewRemoteBackend(ctx context.Context, dirs paths.Dirs, addr string) (*RemoteBackend, error) {
	id, err := control.LocalIdentity(dirs.Data)
	if errors.Is(err, control.ErrLegacyDesktop) {
		id, err = loadLocalIdentity(dirs.Data)
	}
	if err != nil {
		return nil, fmt.Errorf("loading local remote identity: %w", err)
	}
	name := "Mixyun"
	if host, _ := os.Hostname(); host != "" {
		name = host + " (Mixyun)"
	}
	dialer := remote.Dialer{
		Identity: id,
		Name:     name,
	}
	dialCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	sess, err := dialer.Connect(dialCtx, addr, id.Fingerprint())
	if err != nil {
		return nil, fmt.Errorf("connecting to desktop Mixyun at %s: %w", addr, err)
	}

	set, data := readRemoteSettings(dirs)
	rb := &RemoteBackend{
		dirs:    dirs,
		set:     set,
		setData: data,
		session: sess,
	}
	rb.probeSearch(ctx)
	return rb, nil
}

func (r *RemoteBackend) Settings() settings.Settings {
	r.setMu.RLock()
	defer r.setMu.RUnlock()
	return r.set
}

func (r *RemoteBackend) Snapshot() tui.Snapshot {
	st, at, ok := r.session.State()
	r.rememberIdentities(st, ok)
	snap := tui.Snapshot{
		RemoteMode: true,
		RemoteName: r.session.Name(),
		CapturedAt: at,
		Speed:      1,
		Index:      -1,
	}
	if !ok {
		if err := r.session.Err(); err != nil {
			snap.Error = err.Error()
		}
		return snap
	}
	snap.Playing = st.Playing
	snap.Loading = st.Loading
	snap.Live = st.Live
	snap.Position = time.Duration(st.PositionMs) * time.Millisecond
	snap.Duration = time.Duration(st.DurationMs) * time.Millisecond
	snap.Volume = st.Volume
	snap.Muted = st.Muted
	snap.Shuffle = st.Shuffle
	snap.Repeat = player.Repeat(st.Repeat)

	if st.Track != nil {
		t := trackFromRemote(*st.Track)
		snap.Track = &t
		snap.Index = 0
		snap.Queue = append(snap.Queue, tui.QueueItem{UID: st.Track.Entry, Track: t})
	}
	for _, nt := range st.Next {
		snap.Queue = append(snap.Queue, tui.QueueItem{UID: nt.Entry, Track: trackFromRemote(nt)})
	}
	if err := r.session.Err(); err != nil {
		snap.Error = err.Error()
	}
	return snap
}

func (r *RemoteBackend) rememberIdentities(st remote.State, ok bool) {
	ids := map[string]string{}
	if ok {
		add := func(rt remote.Track) {
			t := trackFromRemote(rt)
			if t.ID != "" && rt.NeteaseID != "" {
				ids[t.ID] = rt.NeteaseID
			}
		}
		if st.Track != nil {
			add(*st.Track)
		}
		for _, nt := range st.Next {
			add(nt)
		}
	}
	r.identityMu.Lock()
	r.identities = ids
	r.identityMu.Unlock()
}

// LyricsIdentity names the recording whose lyrics Lyrics returns for t, so
// the TUI fetches again when a Spotify track is rematched to another NetEase
// recording.
func (r *RemoteBackend) LyricsIdentity(t media.Track) string {
	r.identityMu.RLock()
	ne := r.identities[t.ID]
	r.identityMu.RUnlock()
	return string(t.Source) + "\x00" + t.ID + "\x00" + ne
}

func (r *RemoteBackend) neteaseIDFor(t media.Track) string {
	r.identityMu.RLock()
	ne := r.identities[t.ID]
	r.identityMu.RUnlock()
	if ne != "" {
		return ne
	}
	if t.Source == media.SourceNetEase {
		if source, _, err := media.ParseID(t.ID); err == nil && source == media.SourceNetEase {
			return t.ID
		}
	}
	return ""
}

func trackFromRemote(rt remote.Track) media.Track {
	artists := make([]media.Ref, len(rt.Artists))
	for i, name := range rt.Artists {
		artists[i] = media.Ref{Name: name}
	}
	var album *media.Ref
	if rt.Album != "" {
		album = &media.Ref{Name: rt.Album}
	}
	id := rt.ID
	if id == "" {
		id = rt.Entry
	}
	if id == "" {
		id = rt.Title + ":" + rt.Album
	}
	return media.Track{
		ID:      id,
		Source:  media.Source(rt.Source),
		Title:   rt.Title,
		Artists: artists,
		Album:   album,
	}
}

func (r *RemoteBackend) Subscribe(fn func()) (cancel func()) {
	tell := func() {
		var version uint64
		if st, _, ok := r.session.State(); ok {
			version = st.SettingsVersion
		}
		r.reloadSettings(version)
		fn()
	}
	unsub := r.session.Watch(tell)
	done := make(chan struct{})
	go func() {
		select {
		case <-r.session.Done():
			tell()
		case <-done:
		}
	}()
	return func() {
		close(done)
		unsub()
	}
}

func (r *RemoteBackend) Toggle() {
	st, _, ok := r.session.State()
	if ok && st.Playing {
		_ = r.session.Do(remote.Command{Op: remote.OpPause})
	} else {
		_ = r.session.Do(remote.Command{Op: remote.OpPlay})
	}
}

func (r *RemoteBackend) Next()     { _ = r.session.Do(remote.Command{Op: remote.OpNext}) }
func (r *RemoteBackend) Previous() { _ = r.session.Do(remote.Command{Op: remote.OpPrevious}) }
func (r *RemoteBackend) Seek(pos time.Duration) {
	_ = r.session.Do(remote.Command{Op: remote.OpSeek, PositionMs: pos.Milliseconds()})
}

func (r *RemoteBackend) ChangeVolume(delta float64) {
	st, _, _ := r.session.State()
	v := min(max(st.Volume+delta, 0), 1)
	_ = r.session.Do(remote.Command{Op: remote.OpVolume, Volume: v})
}

func (r *RemoteBackend) ToggleMute()    { _ = r.session.Do(remote.Command{Op: remote.OpMute}) }
func (r *RemoteBackend) ToggleShuffle() { _ = r.session.Do(remote.Command{Op: remote.OpShuffle}) }
func (r *RemoteBackend) CycleRepeat()   { _ = r.session.Do(remote.Command{Op: remote.OpRepeat}) }

func (r *RemoteBackend) PlayEntry(uid string) {
	_ = r.session.Do(remote.Command{Op: remote.OpPlayEntry, Entry: uid})
}

func (r *RemoteBackend) MoveEntry(uid, toUID string) {
	_ = r.session.Do(remote.Command{Op: remote.OpMove, Entry: uid, To: toUID})
}

func (r *RemoteBackend) RemoveEntry(uid string) {
	_ = r.session.Do(remote.Command{Op: remote.OpRemove, Entry: uid})
}

func (r *RemoteBackend) ClearUpcoming() {
	_ = r.session.Do(remote.Command{Op: remote.OpClear})
}

func (r *RemoteBackend) PlayTracks(tracks []media.Track, index int) {
	if !r.canSearch || r.dirs.Data == "" || index < 0 || index >= len(tracks) {
		return
	}
	track := tracks[index]
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		res, err := control.Call(ctx, r.dirs.Data, control.Request{Command: "play", ID: track.ID})
		if err != nil {
			r.emitNotice(player.Notice{Message: err.Error(), Error: true})
			return
		}
		if !res.OK && res.Error != "" {
			r.emitNotice(player.Notice{Message: res.Error, Error: true})
		}
	}()
}

// PlayPartsFrom does nothing in remote mode: the terminal never lists a
// desktop's search results, so it has no remote pages to start from.
func (r *RemoteBackend) PlayPartsFrom(media.Track) {}
func (r *RemoteBackend) Enqueue(t media.Track) {
	if !r.canSearch || r.dirs.Data == "" || t.ID == "" {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		res, err := control.Call(ctx, r.dirs.Data, control.Request{Command: "queue-add", ID: t.ID})
		if err != nil {
			r.emitNotice(player.Notice{Message: err.Error(), Error: true})
			return
		}
		if !res.OK && res.Error != "" {
			r.emitNotice(player.Notice{Message: res.Error, Error: true})
		}
	}()
}
func (r *RemoteBackend) IsLiked(string) bool { return false }
func (r *RemoteBackend) ToggleLike(context.Context, media.Track) (bool, error) {
	return false, errors.New("unsupported in remote mode")
}
func (r *RemoteBackend) LikedTracks() []media.Track        { return nil }
func (r *RemoteBackend) MixyunPlaylists() []media.Playlist { return nil }
func (r *RemoteBackend) ServicePlaylists(context.Context) ([]tui.ServicePlaylistGroup, error) {
	return nil, nil
}
func (r *RemoteBackend) History() []media.Track { return nil }
func (r *RemoteBackend) PlaylistTracks(context.Context, string) ([]media.Track, error) {
	return nil, nil
}
func (r *RemoteBackend) AlbumTracks(context.Context, string) ([]media.Track, error) {
	return nil, nil
}
func (r *RemoteBackend) ArtistTracks(context.Context, string) ([]media.Track, error) {
	return nil, nil
}

func (r *RemoteBackend) CanSearch() bool { return r.canSearch }

func (r *RemoteBackend) SourceName(src media.Source) string {
	r.sourcesMu.RLock()
	name := r.sourceNames[src]
	r.sourcesMu.RUnlock()
	return name
}

func (r *RemoteBackend) Notices(fn func(player.Notice)) func() {
	r.noticeMu.Lock()
	if r.noticeFns == nil {
		r.noticeFns = map[int]func(player.Notice){}
	}
	id := r.nextNotice
	r.nextNotice++
	r.noticeFns[id] = fn
	r.noticeMu.Unlock()
	return func() {
		r.noticeMu.Lock()
		delete(r.noticeFns, id)
		r.noticeMu.Unlock()
	}
}

func (r *RemoteBackend) emitNotice(n player.Notice) {
	r.noticeMu.Lock()
	fns := make([]func(player.Notice), 0, len(r.noticeFns))
	for _, fn := range r.noticeFns {
		fns = append(fns, fn)
	}
	r.noticeMu.Unlock()
	for _, fn := range fns {
		fn(n)
	}
}

func (r *RemoteBackend) probeSearch(ctx context.Context) {
	if r.dirs.Data == "" {
		return
	}
	pctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	if _, err := r.fetchSources(pctx); err == nil {
		r.canSearch = true
	}
}

func (r *RemoteBackend) fetchSources(ctx context.Context) ([]control.Source, error) {
	if r.dirs.Data == "" {
		return nil, errors.New("no local control directory")
	}
	res, err := control.Call(ctx, r.dirs.Data, control.Request{Command: "sources"})
	if err != nil {
		return nil, err
	}
	if !res.OK {
		if res.Error != "" {
			return nil, errors.New(res.Error)
		}
		return nil, errors.New("sources unavailable")
	}
	names := make(map[media.Source]string, len(res.Sources))
	for _, s := range res.Sources {
		if _, _, ok := media.ParsePluginSource(s.ID); ok && s.Name != "" {
			names[s.ID] = s.Name
		}
	}
	r.sourcesMu.Lock()
	r.sourceNames = names
	r.sourcesMu.Unlock()
	return res.Sources, nil
}

func (r *RemoteBackend) SearchFuncs(only media.Source) catalog.SearchFuncs {
	fn := catalog.SearchFuncs{Settings: r.Settings()}
	if !r.canSearch || r.dirs.Data == "" {
		return fn
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	sources, err := r.fetchSources(ctx)
	if err != nil {
		if only != "" {
			fn.RegisterDirect(only, func(context.Context, string) (media.SearchResults, error) {
				return catalog.EmptyResults(), err
			})
		}
		return fn
	}
	foundOnly := false
	for _, src := range sources {
		if only != "" && src.ID != only {
			continue
		}
		foundOnly = true
		sourceID := src.ID
		fn.RegisterDirect(sourceID, func(ctx context.Context, q string) (media.SearchResults, error) {
			return r.searchOverIPC(ctx, sourceID, q)
		})
	}
	if only != "" && !foundOnly {
		fn.RegisterDirect(only, func(ctx context.Context, q string) (media.SearchResults, error) {
			return r.searchOverIPC(ctx, only, q)
		})
	}
	return fn
}

func (r *RemoteBackend) searchOverIPC(ctx context.Context, source media.Source, query string) (media.SearchResults, error) {
	out := catalog.EmptyResults()
	res, err := control.Call(ctx, r.dirs.Data, control.Request{
		Command: "search",
		Query:   query,
		Source:  source,
		Limit:   50,
	})
	if err != nil {
		return out, err
	}
	if !res.OK {
		if res.Error != "" {
			return out, errors.New(res.Error)
		}
		return out, errors.New("search failed")
	}
	for _, ct := range res.Tracks {
		var artists []media.Ref
		if ct.Artist != "" {
			artists = []media.Ref{{Name: ct.Artist}}
		}
		var album *media.Ref
		if ct.Album != "" {
			album = &media.Ref{Name: ct.Album}
		}
		out.Tracks = append(out.Tracks, media.Track{
			ID:         ct.ID,
			Source:     ct.Source,
			Title:      ct.Title,
			Artists:    artists,
			Album:      album,
			DurationMs: ct.Duration,
		})
	}
	return out, nil
}

func (r *RemoteBackend) RecordSearch(string) {}

func (r *RemoteBackend) initLyrics() {
	r.lyricsOnce.Do(func() {
		ua := tuiUserAgent()
		r.lrclib = lyrics.New(ua)
		r.unison = lyrics.NewUnison(ua)
		r.betterLyrics = lyrics.NewBetterLyrics(ua)
	})
}

func (r *RemoteBackend) getNetEase() *netease.Client {
	r.neteaseOnce.Do(func() {
		r.netease = netease.New()
		r.neteaseStore = secrets.JSON[string]{
			Store: secrets.NewStore(r.dirs.Data, secrets.KeyNetEase, "netease-session.json", "netease-session.dpapi"),
		}
		if u, err := r.neteaseStore.Load(); err == nil && u != "" {
			r.netease.SetSession(u)
		}
	})
	return r.netease
}

func (r *RemoteBackend) Lyrics(ctx context.Context, t media.Track) (tui.LyricsBundle, error) {
	r.initLyrics()
	set := r.Settings()

	// QQ Music's own lyrics come first for its recordings, as they do in this
	// machine's own TUI: they are of that recording, not of a match
	// elsewhere. Its translation of them comes with them, line by line.
	l, found, ok, err := lyricssources.QQMusicLyricsOf(ctx, t, set.Customize, qqGetLyrics)
	if err != nil && !errors.Is(err, qqmusic.ErrNoLyrics) {
		log.Printf("mixyun: the lyrics of %s, on QQ Music: %v", t.ID, err)
	}
	if ok {
		var tr *lyrics.Translation
		to := set.Translation.LyricsTranslateTo
		if to == "" {
			to = "zh"
		}
		if aligned, ok := lyricssources.AlignQQMusicTranslation(found, l, to); ok {
			tr = &aligned
		}
		return buildLyricsBundle(ctx, l, set, r.unison, tr), nil
	}

	// NetEase Cloud Music's own lyrics come next, of its songs and of the
	// tracks matched to one, when the user left its source on. The desktop
	// sends the recording identity separately from the queue entry.
	if set.Customize.SourceOn(settings.SourceNetEase) {
		if neID := r.neteaseIDFor(t); neID != "" {
			if source, native, err := media.ParseID(neID); err == nil && source == media.SourceNetEase {
				if found, err := r.getNetEase().Lyrics(ctx, native); err == nil {
					if l, ok := lyricssources.ParseNetEase(found); ok {
						var tr *lyrics.Translation
						to := set.Translation.LyricsTranslateTo
						if to == "" {
							to = "zh"
						}
						if aligned, ok := lyricssources.AlignNetEaseTranslation(found, l, to); ok {
							tr = &aligned
						}
						return buildLyricsBundle(ctx, l, set, r.unison, tr), nil
					}
				} else {
					log.Printf("mixyun: the lyrics of %s, on NetEase Cloud Music: %v", t.ID, err)
				}
			}
		}
	}

	q := lyricssources.Query(t)
	lookups := map[string]lyricssources.Lookup{
		settings.LyricsBetterLyrics: func(ctx context.Context, _ media.Track, q lyrics.Query) (lyrics.Lyrics, error) {
			if !r.betterLyrics.Asks(q) {
				return lyrics.Lyrics{}, lyricssources.ErrNotAsked
			}
			return r.betterLyrics.Get(ctx, q)
		},
		settings.LyricsUnison: func(ctx context.Context, _ media.Track, q lyrics.Query) (lyrics.Lyrics, error) {
			return r.unison.Get(ctx, q)
		},
		settings.LyricsLRCLIB: func(ctx context.Context, _ media.Track, q lyrics.Query) (lyrics.Lyrics, error) {
			return r.lrclib.Get(ctx, q)
		},
	}
	l, err = lyricssources.Ask(ctx, t, q, set.Lyrics, lookups)
	if err != nil {
		return tui.LyricsBundle{}, err
	}
	return buildLyricsBundle(ctx, l, set, r.unison, nil), nil
}

func (r *RemoteBackend) AccountStatuses(context.Context) []tui.AccountStatus { return nil }
func (r *RemoteBackend) StartNetEaseQR(context.Context) (tui.QRLogin, error) {
	return tui.QRLogin{}, errors.New("unsupported in remote mode")
}
func (r *RemoteBackend) CheckNetEaseQR(context.Context, string) (netease.QRStatus, string, error) {
	return 0, "", errors.New("unsupported in remote mode")
}

func (r *RemoteBackend) Flush() error {
	r.session.Close()
	return nil
}

func buildLyricsBundle(ctx context.Context, l lyrics.Lyrics, set settings.Settings, unison *lyrics.Unison, neteaseTr *lyrics.Translation) tui.LyricsBundle {
	b := tui.LyricsBundle{
		Lyrics:   l,
		OffsetMs: set.Lyrics.LyricsOffset,
	}
	lang := l.Language
	if lang == "" {
		lang = lyrics.GuessLanguage(l.Lines)
	}
	// Romanization according to settings.Lyrics.LyricsRomanize.
	if how, ok := set.Lyrics.LyricsRomanize[lang]; ok && (how == settings.RomanizeUnder || how == settings.RomanizeOnly) {
		b.RomanizeOnly = how == settings.RomanizeOnly
		rom := make([]string, len(l.Lines))
		for i, ln := range l.Lines {
			if neteaseTr != nil && i < len(neteaseTr.Lines) && neteaseTr.Lines[i].Romanized != "" {
				rom[i] = neteaseTr.Lines[i].Romanized
			} else if r := romanize.Line(ln.Text, lang); r != "" {
				rom[i] = r
			}
		}
		b.Romanized = rom
	}
	// Translation according to settings.Lyrics.LyricsTranslate.
	if slices.Contains(set.Lyrics.LyricsTranslate, lang) {
		if neteaseTr != nil && len(neteaseTr.Lines) == len(l.Lines) {
			tr := make([]string, len(l.Lines))
			for i, tl := range neteaseTr.Lines {
				tr[i] = tl.Text
			}
			b.Translations = tr
		} else if unison != nil {
			to := set.Translation.LyricsTranslateTo
			if to == "" {
				to = "en"
			}
			rawLines := make([]string, len(l.Lines))
			for i, ln := range l.Lines {
				rawLines[i] = ln.Text
			}
			if res, err := unison.Translate(ctx, rawLines, to, lang, ""); err == nil && len(res.Lines) == len(l.Lines) {
				tr := make([]string, len(l.Lines))
				for i, tl := range res.Lines {
					tr[i] = tl.Text
				}
				b.Translations = tr
			}
		}
	}
	return b
}

// Older desktop releases authenticate local sessions with the LAN key.
type remoteKeyFile struct {
	Seed []byte `json:"seed"`
}

func loadLocalIdentity(dataDir string) (*remote.Identity, error) {
	st := secrets.JSON[remoteKeyFile]{
		Store: secrets.NewStore(dataDir, secrets.KeyRemote, "remote-key.json", "remote-key.dpapi"),
	}
	k, err := st.Load()
	if err != nil {
		return nil, err
	}
	return remote.IdentityOf(k.Seed)
}
