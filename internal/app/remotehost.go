package app

// The computer controlled's side of remote control: who may control it,
// the code it shows while another pairs with it, and its player, which the
// server tells of and runs the commands on.

import (
	"errors"
	"log"
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/remote"
)

// RemoteCode is the code this computer shows while another pairs with it:
// the other's name, as it told it, and the code.
type RemoteCode struct {
	Name, Code string
	// Until is when the code no longer holds.
	Until  time.Time
	cancel func()
}

// Code returns the code this computer shows while another pairs with it,
// and whether one pairs.
func (rc *Remote) Code() (RemoteCode, bool) {
	r := &rc.a.remote
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.code == nil {
		return RemoteCode{}, false
	}
	return *r.code, true
}

// CancelCode ends the pairing whose code shows: the user refused it.
func (rc *Remote) CancelCode() {
	r := &rc.a.remote
	r.mu.Lock()
	code := r.code
	r.mu.Unlock()
	if code != nil {
		code.cancel()
	}
}

// remoteHost is the app as the server's remote.Host.
type remoteHost struct{ a *App }

// Allowed reports whether the computer of fp may control this one: one
// paired as such, while remote control is on.
func (h remoteHost) Allowed(fp remote.Fingerprint) bool {
	kept := h.a.remoteKept()
	if !kept.On {
		return false
	}
	for _, c := range kept.Computers {
		if c.Key == fp.String() && c.ControlsThis {
			return true
		}
	}
	return false
}

// Pairing shows the code of req, one pairing at a time, while remote
// control is on.
func (h remoteHost) Pairing(req remote.PairRequest) (remote.PairEnd, error) {
	a := h.a
	if !a.remoteKept().On {
		return remote.PairEnd{}, remote.ErrOff
	}
	r := &a.remote
	r.mu.Lock()
	if r.code != nil {
		r.mu.Unlock()
		return remote.PairEnd{}, remote.ErrBusy
	}
	code := &RemoteCode{Name: req.Name, Code: req.Code, Until: time.Now().Add(remoteCodeHolds(a)), cancel: req.Cancel}
	r.code = code
	r.mu.Unlock()
	log.Printf("mixmusic: remote control: %s asks to pair", req.Name)
	a.notifyRemote("")
	// The code shows no more once both proved it, so that the next pairing
	// can show its own as soon as the other computer hears how this went.
	unshow := func() {
		r.mu.Lock()
		if r.code == code {
			r.code = nil
		}
		r.mu.Unlock()
	}
	// What Keep did, which Done reads: the server calls one after the
	// other.
	var (
		keepErr error
		unkeep  func()
	)
	return remote.PairEnd{
		Keep: func() error {
			unshow()
			was := a.remoteKept().Computers
			if keepErr = a.keepPaired(req.Peer, req.Name, true); keepErr != nil {
				return keepErr
			}
			unkeep = func() { a.unkeepPaired(req.Peer, was) }
			return nil
		},
		Done: func(err error) {
			unshow()
			note := ""
			switch {
			case err == nil:
				log.Printf("mixmusic: remote control: paired with %s, which may control this computer", req.Name)
				note = "Paired with " + req.Name + ": it can control Mixyun on this computer"
			case keepErr != nil:
				log.Printf("mixmusic: remote control: keeping %s: %v", req.Name, keepErr)
				note = "Couldn't keep " + req.Name + " as paired: " + keepErr.Error()
			case unkeep != nil:
				// Kept, but the other computer didn't hear it, and keeps
				// nothing: neither does this one.
				unkeep()
				log.Printf("mixmusic: remote control: the pairing with %s didn't finish: %v", req.Name, err)
				why := "it stopped answering"
				if errors.Is(err, remote.ErrNotKept) {
					why = "keeping it took longer than " + req.Name + " waits"
				}
				note = "Didn't pair with " + req.Name + ": the pairing didn't finish, as " + why
			case errors.Is(err, remote.ErrCanceled):
			case errors.Is(err, remote.ErrWrongCode):
				log.Printf("mixmusic: remote control: %s typed another code", req.Name)
				note = "Didn't pair with " + req.Name + ": the code typed there wasn't the one shown"
			default:
				log.Printf("mixmusic: remote control: pairing with %s: %v", req.Name, err)
				note = "Didn't pair with " + req.Name + ": it stopped answering"
			}
			a.relistRemote()
			a.notifyRemote(note)
		},
	}, nil
}

// remoteCodeHolds is how long a code holds.
func remoteCodeHolds(a *App) time.Duration {
	if o := a.opts.Remote; o != nil && o.Timing.Code > 0 {
		return o.Timing.Code
	}
	return 2 * time.Minute
}

// player is the player the others control.
func (h remoteHost) player() *player.Player {
	if o := h.a.opts.Remote; o != nil && o.Player != nil {
		return o.Player()
	}
	return h.a.goPlayer.Load()
}

// State is what the player does now, and the version of the settings the
// controller reloads from the shared settings.json when it changes. The
// track's media ID and the NetEase recording it is or is matched to travel
// separately from the queue entry, without searching or asking the network.
func (h remoteHost) State() remote.State {
	var match func(media.Track) (media.Track, bool)
	if h.a != nil && h.a.matcher != nil {
		c := &Catalog{a: h.a}
		match = c.neteaseMatch
	}
	var out remote.State
	if p := h.player(); p != nil {
		out = remoteStateOfMatched(p.State(), match)
	}
	if h.a != nil && h.a.settings != nil {
		out.SettingsVersion = h.a.settings.Version()
	}
	return out
}

// remoteStateOf is the state the player's st tells the computer that
// controls it: the track, where it is, the volume, and the tracks it moves
// on to, each with its entry's UID, which the commands on the queue name.
func remoteStateOf(st player.State) remote.State {
	return remoteStateOfMatched(st, nil)
}

func remoteStateOfMatched(st player.State, match func(media.Track) (media.Track, bool)) remote.State {
	out := remote.State{Playing: st.Playing || st.Waiting && st.WillPlay, Loading: st.Loading, Live: st.Live,
		PositionMs: st.Position.Milliseconds(), DurationMs: st.Duration.Milliseconds(), Volume: st.Volume, Muted: st.Muted,
		Shuffle: st.Shuffle, Repeat: string(st.Repeat)}
	cur, ok := st.Current()
	if !ok {
		return out
	}
	t := remoteTrackOfMatched(cur.Track, match)
	t.Entry = cur.UID
	out.Track = &t
	if out.DurationMs <= 0 && !st.Live {
		out.DurationMs = int64(cur.Track.DurationMs)
	}
	for i := st.Index + 1; i < len(st.Queue) && len(out.Next) < remote.MaxNext; i++ {
		if st.Queue[i].Skip == "" {
			next := remoteTrackOfMatched(st.Queue[i].Track, match)
			next.Entry = st.Queue[i].UID
			out.Next = append(out.Next, next)
		}
	}
	return out
}

// remoteTrackOf is t as a state tells it: its cover only where it has one
// online, which the other computer can fetch, and only public media IDs.
func remoteTrackOf(t media.Track) remote.Track { return remoteTrackOfMatched(t, nil) }

func remoteTrackOfMatched(t media.Track, match func(media.Track) (media.Track, bool)) remote.Track {
	out := remote.Track{Title: t.Title, Source: string(t.Source), Artwork: largeArtwork(t.Artwork)}
	out.ID = remoteMediaID(t)
	if match != nil {
		if ne, ok := match(t); ok && ne.Source == media.SourceNetEase {
			out.NeteaseID = remoteNeteaseID(ne.ID)
		}
	}
	for _, ar := range t.Artists {
		out.Artists = append(out.Artists, ar.Name)
	}
	if t.Album != nil {
		out.Album = t.Album.Name
	}
	return out
}

// remoteMediaID keeps only IDs of public services, never local or server
// paths. RecordingSource recovers the service of an old queue entry that
// kept just its ID, and refuses an ID that conflicts with a set Source.
func remoteMediaID(t media.Track) string {
	src := t.RecordingSource()
	if _, _, ok := media.ParsePluginSource(src); ok {
		return t.ID
	}
	switch src {
	case media.SourceNetEase, media.SourceSpotify, media.SourceQQMusic, media.SourceYouTube:
		return t.ID
	}
	return ""
}

func remoteNeteaseID(id string) string {
	if source, _, err := media.ParseID(id); err == nil && source == media.SourceNetEase {
		return id
	}
	return ""
}

// Do runs a command on the player.
func (h remoteHost) Do(c remote.Command) {
	p := h.player()
	if p == nil {
		return
	}
	switch c.Op {
	case remote.OpPlay:
		p.Play()
	case remote.OpPause:
		p.Pause()
	case remote.OpNext:
		p.RemoteNext()
	case remote.OpPrevious:
		p.Previous()
	case remote.OpSeek:
		p.Seek(time.Duration(c.PositionMs) * time.Millisecond)
	case remote.OpVolume:
		p.SetVolume(c.Volume)
	case remote.OpMute:
		p.ToggleMute()
	case remote.OpShuffle:
		p.ToggleShuffle()
	case remote.OpRepeat:
		p.CycleRepeat()
	case remote.OpPlayEntry:
		p.PlayEntry(c.Entry)
	case remote.OpRemove:
		p.RemoveEntry(c.Entry)
	case remote.OpMove:
		p.MoveEntry(c.Entry, c.To)
	case remote.OpClear:
		p.ClearUpcoming()
	}
}

// Watch has fn told as the player or the app's settings change: the
// computer controlling this one reads the settings for its own lyrics.
func (h remoteHost) Watch(fn func()) func() {
	var stops []func()
	if p := h.player(); p != nil {
		stops = append(stops, p.Subscribe(func(player.Event) { fn() }))
	}
	if h.a != nil {
		stops = append(stops, h.a.Watch(fn))
	}
	return func() {
		for _, stop := range stops {
			stop()
		}
	}
}

// localRemoteHost accepts connections only from this computer's own identity
// (used by mixyun-tui running beside the desktop app), without requiring
// pairing or LAN remote control to be enabled.
type localRemoteHost struct {
	remoteHost
	self remote.Fingerprint
}

func (h localRemoteHost) Allowed(fp remote.Fingerprint) bool { return fp == h.self }

func (h localRemoteHost) Pairing(remote.PairRequest) (remote.PairEnd, error) {
	return remote.PairEnd{}, remote.ErrOff
}
