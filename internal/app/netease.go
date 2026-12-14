package app

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo"

	"github.com/fzn0x/mixmusic/internal/core/engine"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/netease"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/internal/stream"
	"github.com/fzn0x/mixmusic/internal/youtube"
)

// neteaseSecret is the key of the NetEase Cloud Music session in the
// system's credential store.
const neteaseSecret = "netease-session"

// neteaseLevel is the quality NetEase is asked for, as Settings › Quality
// says: lossless (FLAC) at best, of which NetEase gives the most the
// account may have, 320 kbit/s MP3 to one who isn't a member; 128 kbit/s
// MP3 to save data.
func neteaseLevel(q stream.Quality) string { return engine.NetEaseLevel(q) }

// neteaseLevelNow is neteaseLevel, but when data saver comes only of the
// metered connection (SaverOnMetered), as a phone's mobile data, NetEase
// drops one step from lossless: 320 kbit/s, not 128.
func (a *App) neteaseLevelNow(q stream.Quality) string {
	if q == stream.QualitySaver && a.settings.Get().Quality != settings.QualitySaver {
		return "exhigh"
	}
	return neteaseLevel(q)
}

// NetEaseAccount is the state of the NetEase Cloud Music account.
type NetEaseAccount struct {
	SignedIn bool             `json:"signedIn"`
	Profile  *netease.Profile `json:"profile"`
	Error    string           `json:"error,omitempty"`
}

// openNetEase signs the client in with the session kept, if any.
func (a *App) openNetEase() {
	if u, err := a.neteaseStore.Load(); err == nil && u != "" {
		a.netease.SetSession(u)
	}
	a.resolver.NetEase = a.neteaseStream
}

// neteaseAccount is the state of the account, reading the profile once.
func (a *App) neteaseAccount(ctx context.Context) NetEaseAccount {
	acc := NetEaseAccount{SignedIn: a.netease.SignedIn()}
	if !acc.SignedIn {
		return acc
	}
	me, err := a.neteaseProfile(ctx)
	if err != nil {
		acc.Error = err.Error()
	} else {
		acc.Profile = &me
	}
	return acc
}

// neteaseProfile returns the signed-in user, asking NetEase once. A
// session NetEase no longer takes is dropped.
func (a *App) neteaseProfile(ctx context.Context) (netease.Profile, error) {
	a.mu.Lock()
	me := a.neteaseMe
	a.mu.Unlock()
	if me != nil {
		return *me, nil
	}
	p, err := a.netease.Me(ctx)
	if errors.Is(err, netease.ErrSignedOut) {
		a.signOutNetEase()
	}
	if err != nil {
		return netease.Profile{}, err
	}
	a.mu.Lock()
	a.neteaseMe = &p
	a.mu.Unlock()
	return p, nil
}

// neteaseUserID returns the signed-in user's ID, or "".
func (a *App) neteaseUserID(ctx context.Context) string {
	if !a.netease.SignedIn() {
		return ""
	}
	me, err := a.neteaseProfile(ctx)
	if err != nil {
		return ""
	}
	return me.ID
}

// NetEaseLogin opens NetEase Cloud Music's sign-in page in a window, where
// the user scans its QR code with the NetEase Cloud Music app, and keeps
// the session once the page has one.
func (s *Accounts) NetEaseLogin(ctx context.Context) (AccountsStatus, error) {
	if err := needWebView("signing in to NetEase Cloud Music"); err != nil {
		return AccountsStatus{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, loginTimeout)
	defer cancel()
	closed := make(chan struct{})
	win := mygo.NewWindow(mygo.WindowOptions{Title: "登录网易云音乐", Width: 960, Height: 720, URL: netease.SignInURL})
	win.OnClosed(func() { close(closed) })
	defer win.Close()
	// The page signs in without navigating: its cookies tell.
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	for {
		select {
		case <-closed:
			return AccountsStatus{}, errors.New("the sign-in window closed before signing in")
		case <-ctx.Done():
			return AccountsStatus{}, errors.New("signing in to NetEase Cloud Music took too long; try again")
		case <-tick.C:
		}
		list, err := mygo.Cookies.List(mygo.CookieFilter{URL: "https://music.163.com/"})
		if err != nil {
			continue
		}
		for _, c := range list {
			if c.Name == netease.CookieName && c.Value != "" {
				return s.a.neteaseSignIn(ctx, c.Value)
			}
		}
	}
}

// NetEaseAppLogin signs in on a phone without a QR code to scan: it opens
// the address the QR code holds, for the NetEase Cloud Music app to confirm,
// and keeps the session once the user has.
func (s *Accounts) NetEaseAppLogin(ctx context.Context) (AccountsStatus, error) {
	ctx, cancel := context.WithTimeout(ctx, loginTimeout)
	defer cancel()
	key, err := s.a.netease.QRKey(ctx)
	if err != nil {
		return AccountsStatus{}, err
	}
	if err := mygo.Shell.OpenExternal(netease.QRURL(key)); err != nil {
		return AccountsStatus{}, err
	}
	tick := time.NewTicker(2 * time.Second)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return AccountsStatus{}, errors.New("signing in to NetEase Cloud Music took too long; try again")
		case <-tick.C:
		}
		status, accounts, err := s.NetEaseQRCheck(ctx, key)
		if err != nil {
			var transportErr *url.Error
			if status != netease.QRSigned && errors.As(err, &transportErr) {
				continue // the phone may be switching apps
			}
			return AccountsStatus{}, err
		}
		switch status {
		case netease.QRWaiting, netease.QRConfirm:
		case netease.QRSigned:
			return accounts, nil
		case netease.QRExpired:
			return AccountsStatus{}, errors.New("the NetEase Cloud Music sign-in expired; try again")
		default:
			return AccountsStatus{}, fmt.Errorf("NetEase Cloud Music refused signing in (code %d)", status)
		}
	}
}

// neteaseSignIn keeps a session once NetEase shows it takes it.
func (a *App) neteaseSignIn(ctx context.Context, musicU string) (AccountsStatus, error) {
	candidate := netease.New()
	candidate.HTTP, candidate.BaseURL = a.netease.HTTP, a.netease.BaseURL
	candidate.SetSession(musicU)
	profile, err := candidate.Me(ctx)
	if err != nil {
		return AccountsStatus{}, fmt.Errorf("NetEase Cloud Music did not accept the sign-in: %w", err)
	}
	if err := ctx.Err(); err != nil {
		return AccountsStatus{}, err
	}
	if err := a.neteaseStore.Save(musicU); err != nil {
		return AccountsStatus{}, err
	}
	a.mu.Lock()
	a.netease.SetSession(musicU)
	a.neteaseMe, a.profileErrs.netease = &profile, ""
	a.mu.Unlock()
	notify()
	return a.knownAccountsStatus(), nil
}

// NetEaseLogout signs out of NetEase Cloud Music.
func (s *Accounts) NetEaseLogout(ctx context.Context) error {
	return s.a.signOutNetEase()
}

// signOutNetEase forgets the session, in the sign-in window's cookies too:
// signing in again shows the QR code, not the dead session, which the
// sign-in would find there and NetEase refuse.
func (a *App) signOutNetEase() error {
	a.netease.SetSession("")
	a.mu.Lock()
	a.neteaseMe, a.profileErrs.netease = nil, ""
	a.mu.Unlock()
	err := a.neteaseStore.Clear()
	if list, lerr := mygo.Cookies.List(mygo.CookieFilter{Domain: "music.163.com"}); lerr == nil {
		for _, c := range list {
			err = errors.Join(err, mygo.Cookies.Delete(c))
		}
	}
	notify()
	return err
}

// NetEaseQR is a QR login challenge for NetEase Cloud Music.
type NetEaseQR struct {
	Key    string
	URL    string
	Matrix [][]bool
}

// NetEaseQR creates a QR login code for NetEase Cloud Music, for platforms
// where the web sign-in window is not suitable (such as phones).
func (s *Accounts) NetEaseQR(ctx context.Context) (NetEaseQR, error) {
	key, err := s.a.netease.QRKey(ctx)
	if err != nil {
		return NetEaseQR{}, err
	}
	u := netease.QRURL(key)
	m, err := netease.QRMatrix(u)
	if err != nil {
		return NetEaseQR{}, err
	}
	return NetEaseQR{Key: key, URL: u, Matrix: m}, nil
}

// NetEaseQRCheck polls key once and signs in when NetEase returns a session.
func (s *Accounts) NetEaseQRCheck(ctx context.Context, key string) (netease.QRStatus, AccountsStatus, error) {
	st, musicU, err := s.a.netease.QRCheck(ctx, key)
	if err != nil {
		return 0, AccountsStatus{}, err
	}
	if st == netease.QRSigned {
		if musicU == "" {
			return 0, AccountsStatus{}, errors.New("NetEase Cloud Music did not return a session")
		}
		acc, err := s.a.neteaseSignIn(ctx, musicU)
		return st, acc, err
	}
	return st, AccountsStatus{}, nil
}

// neteaseStream finds the audio of a song in quality, as the resolver
// asks.
func (a *App) neteaseStream(ctx context.Context, songID string, quality stream.Quality) (stream.Stream, error) {
	return engine.ResolveNetEaseStream(ctx, a.netease, songID, a.neteaseLevelNow(quality))
}

// neteaseSearcher is NetEase as the matcher searches it, in YouTube Music's
// place: songs alone, it has no videos.
type neteaseSearcher struct{ c *netease.Client }

func (s neteaseSearcher) Search(ctx context.Context, query string, filter youtube.Filter) ([]media.Item, error) {
	if filter != youtube.FilterSongs {
		return nil, nil
	}
	tracks, err := s.c.SearchSongs(ctx, query)
	if err != nil {
		log.Printf("mixmusic: searching NetEase Cloud Music: %v", err)
		return nil, err
	}
	items := make([]media.Item, len(tracks))
	for i := range tracks {
		items[i] = media.Item{Kind: media.ItemTrack, Track: &tracks[i]}
	}
	return items, nil
}

// streamKey returns the key the proxy knows a track's audio by: a
// video's ID, or a NetEase song's key.
func streamKey(t media.Track) (string, error) {
	return engine.StreamKey(t)
}

// NetEasePlaylists returns the playlists the user made and saved on NetEase
// Cloud Music.
func (c *Collection) NetEasePlaylists(ctx context.Context) ([]media.Playlist, error) {
	uid := c.a.neteaseUserID(ctx)
	if uid == "" {
		return nil, netease.ErrSignedOut
	}
	return c.a.netease.UserPlaylists(ctx, uid)
}

// NetEaseLiked returns the user's liked songs on NetEase Cloud Music: the
// first playlist they made, which NetEase keeps them in.
func (c *Collection) NetEaseLiked(ctx context.Context) (media.Playlist, error) {
	list, err := c.NetEasePlaylists(ctx)
	if err != nil {
		return media.Playlist{}, err
	}
	for _, p := range list {
		if p.Mine {
			return c.a.wholePlaylist(ctx, p.ID)
		}
	}
	return media.Playlist{Source: media.SourceNetEase, Tracks: []media.Track{}}, nil
}

// RoamStyles lists the public genre tree, including subgenres.
func (c *Catalog) RoamStyles(ctx context.Context) ([]netease.Style, error) {
	if !c.a.settings.Get().SourceOn(settings.SourceNetEase) {
		return nil, context.Canceled
	}
	return c.a.netease.Styles(ctx)
}

// Roam returns songs of a tag of netease.RoamTags to play shuffled, or
// after what the user liked for netease.RoamLiked, but those the settings
// hide, as a radio leaves them out.
func (c *Catalog) Roam(ctx context.Context, tag string) ([]media.Track, error) {
	if !c.a.settings.Get().SourceOn(settings.SourceNetEase) {
		return nil, context.Canceled
	}
	var tracks []media.Track
	var err error
	if tag != netease.RoamLiked {
		tracks, err = c.a.netease.Roam(ctx, tag)
	} else if uid := c.a.neteaseUserID(ctx); uid != "" {
		tracks, err = c.a.netease.RoamLiked(ctx, uid)
	} else {
		err = netease.ErrSignedOut
	}
	if err != nil {
		return nil, err
	}
	if c.a.settings.Get().HideExplicit {
		tracks = media.WithoutExplicit(tracks)
	}
	if c.a.settings.Get().SkipDisliked {
		tracks = withoutDisliked(tracks, c.a.library.Disliked())
	}
	tracks, err = c.a.orderRoam(ctx, tag, tracks)
	if err != nil {
		return nil, err
	}
	return tracks, nil
}

// roamRemembered is how many songs of a roam MixMusic keeps from pushing
// again in the roam after: three batches of 20.
const roamRemembered = 60

// orderRoam orders a roam's candidates after what the roam before pushed
// for the same tag, and after what the user played before, and keeps the
// head of what it returns for the next roam of the tag (roamPushed): a
// roam starts with songs it did not push, and of those with ones the user
// has not played, so that it leads to discoveries rather than replays;
// songs it pushed last come after, the least recent first, since a small
// library has no others to play.
func (a *App) orderRoam(ctx context.Context, tag string, candidates []media.Track) ([]media.Track, error) {
	played := func(track media.Track) bool { return false }
	if a.library != nil {
		history := make(map[string]bool)
		for _, play := range a.library.History(1000) {
			history[player.SongKey(play.Track)] = true
		}
		played = func(track media.Track) bool { return history[player.SongKey(track)] }
	}
	a.roamMu.Lock()
	defer a.roamMu.Unlock()
	// A canceled request is a stale answer the user no longer waits for:
	// it must not replace what the tag remembered for the request that won.
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	tracks := orderRoamBatch(candidates, a.roamPushed[tag], played)
	// An empty answer pushed nothing: keep what the tag pushed before, so a
	// blank or filtered-out response does not make its next roam repeat.
	if len(tracks) == 0 {
		return tracks, nil
	}
	pushed := make([]string, 0, roamRemembered)
	for _, track := range tracks[:min(roamRemembered, len(tracks))] {
		pushed = append(pushed, player.SongKey(track))
	}
	if a.roamPushed == nil {
		a.roamPushed = make(map[string][]string)
	}
	a.roamPushed[tag] = pushed
	return tracks, nil
}

// orderRoamBatch orders a roam's candidates: those recent does not hold
// first, those the user never played before those they played, and then
// those it holds, the least recent first. Artists spread as orderRoam does.
func orderRoamBatch(candidates []media.Track, recent []string, played func(media.Track) bool) []media.Track {
	tracks := player.RadioTracks(candidates, nil)
	pushedAt := make(map[string]int, len(recent))
	for index, key := range recent {
		pushedAt[key] = index + 1
	}
	rank := make(map[string]int, len(tracks))
	allPushed := len(tracks) > 0
	for _, track := range tracks {
		key := player.SongKey(track)
		switch {
		case pushedAt[key] > 0:
			rank[key] = 2*len(recent) + pushedAt[key]
		case played(track):
			allPushed = false
			rank[key] = len(recent) + 1
		default:
			allPushed = false
			rank[key] = 0
		}
	}
	// When every candidate was pushed last time, a small library has no
	// unpushed song to lead with. Keep the fresh draw's order there rather
	// than the previous roam's order, so it does not repeat the same start.
	if !allPushed {
		slices.SortStableFunc(tracks, func(x, y media.Track) int {
			return cmp.Compare(rank[player.SongKey(x)], rank[player.SongKey(y)])
		})
	}
	tiers := make([]int, len(tracks))
	for index, track := range tracks {
		r := rank[player.SongKey(track)]
		switch {
		case r == 0:
			tiers[index] = 0
		case r <= len(recent)+1:
			tiers[index] = 1
		default:
			tiers[index] = 2
		}
	}
	return spaceRoamArtists(tracks, tiers)
}

// orderRoam orders a roam's candidates: each song once, its artists apart.
func orderRoam(candidates []media.Track) []media.Track {
	return spaceRoamArtists(player.RadioTracks(candidates, nil), nil)
}

// spaceRoamArtists keeps the first artist of a track the one after it
// while it can, preferring the better freshness tier first, then songs of
// an artist it has played less, and songs of an artist with more left than
// others after. tiers is aligned to tracks; nil means one tier for all.
func spaceRoamArtists(tracks []media.Track, tiers []int) []media.Track {
	artists := make([]string, len(tracks))
	remaining := make(map[string]int)
	for index, track := range tracks {
		if len(track.Artists) > 0 {
			artist := track.Artists[0]
			artists[index] = cmp.Or(artist.ID, strings.ToLower(strings.TrimSpace(artist.Name)))
		}
		if artists[index] == "" {
			artists[index] = track.ID
		}
		remaining[artists[index]]++
	}
	played := make(map[string]int)
	previous := ""
	for position := range tracks {
		best, bestTier := -1, 0
		for index := position; index < len(tracks); index++ {
			artist := artists[index]
			if artist == previous {
				continue
			}
			// A strict majority is picked before any freshness or play
			// preference, so an artist cannot be left with consecutive
			// songs just to keep fresher songs first.
			if remaining[artist]*2 > len(tracks)-position {
				best = index
				break
			}
			tier := 0
			if tiers != nil {
				tier = tiers[index]
			}
			if best < 0 || tier < bestTier {
				best, bestTier = index, tier
				continue
			}
			if tier > bestTier {
				continue
			}
			if played[artist] < played[artists[best]] {
				best = index
			}
		}
		if best < 0 {
			break
		}
		track, artist := tracks[best], artists[best]
		copy(tracks[position+1:best+1], tracks[position:best])
		copy(artists[position+1:best+1], artists[position:best])
		if tiers != nil {
			copy(tiers[position+1:best+1], tiers[position:best])
		}
		tracks[position], artists[position] = track, artist
		played[artist]++
		remaining[artist]--
		previous = artist
	}
	return tracks
}

// wikiWait is how long a play waits for its song's 音乐百科.
const wikiWait = 15 * time.Second

// wantsWiki reports whether a play's song is NetEase's, without its genre
// or language, while signed in, as 音乐百科 answers.
func (a *App) wantsWiki(t media.Track) bool {
	return t.Source == media.SourceNetEase && (t.Genre == "" || t.Language == "") && a.netease.SignedIn()
}

// withWiki fills in the genre and language a NetEase song lacks: from an
// earlier play of it, else from its 音乐百科. A song NetEase tells nothing
// of stays as it was.
func (a *App) withWiki(t media.Track) media.Track {
	genre, language := "", ""
	for _, p := range a.library.History(0) {
		if p.Track.ID == t.ID && (p.Track.Genre != "" || p.Track.Language != "") {
			genre, language = p.Track.Genre, p.Track.Language
			break
		}
	}
	if genre == "" && language == "" {
		if _, native, err := media.ParseID(t.ID); err == nil {
			ctx, cancel := context.WithTimeout(context.Background(), wikiWait)
			var err error
			genre, language, err = a.netease.SongWiki(ctx, native)
			cancel()
			if err != nil {
				log.Printf("mixmusic: reading the 音乐百科 of %s: %v", t.ID, err)
			}
		}
	}
	t.Genre = cmp.Or(t.Genre, genre)
	t.Language = cmp.Or(t.Language, language)
	return t
}
