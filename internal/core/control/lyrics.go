package control

import (
	"context"
	"errors"
	"sort"
	"time"

	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/lyrics"
)

// LyricsView reports the line of the current track's lyrics at the player's
// position, without keeping the lyrics: they are asked for afresh, from the
// service that finds them. A track that changes while they are asked for
// makes the answer track_changed, with no line of the old track.
// It also returns the player's snapshot the line was chosen in, so that the
// answer's status is of the same moment.
func (svc Service) LyricsView(ctx context.Context, p *player.Player, state player.State) (*Lyric, player.State, error) {
	out := &Lyric{State: LyricNoTrack, PositionMs: state.Position.Milliseconds(), LineIndex: -1}
	cur, ok := state.Current()
	if !ok {
		return out, state, nil
	}
	track := cur.Track
	out.TrackID = track.ID
	if svc.Lyrics == nil {
		return nil, state, errors.New("lyrics unavailable")
	}
	src, err := svc.Lyrics(ctx, track)
	after := p.State()
	if cur, ok := after.Current(); !ok || cur.Track.ID != track.ID {
		out.State = LyricTrackChanged
		out.TrackID, out.PositionMs, out.LineIndex = "", after.Position.Milliseconds(), -1
		if ok {
			out.TrackID = cur.Track.ID
		}
		return out, after, nil
	}
	out.PositionMs = after.Position.Milliseconds()
	if err != nil {
		if errors.Is(err, lyrics.ErrNotFound) || errors.Is(err, lyrics.ErrNotFoundYet) {
			out.State = LyricNone
			return out, after, nil
		}
		return nil, after, err
	}
	ly := src.Lyrics
	// The settings' timing of every song is of the song's time: it moves
	// with the speed the track plays at, as the desktop's lyricsShift moves
	// it; the track's own timing stays where the listener put it.
	speed := after.Speed
	if speed <= 0 {
		speed = 1
	}
	own := time.Duration(src.OffsetMs-src.EveryMs) * time.Millisecond
	every := time.Duration(float64(time.Duration(src.EveryMs)*time.Millisecond) * speed)
	shift := own + every
	out.Source, out.OffsetMs = ly.Source, int(shift/time.Millisecond)
	switch {
	case ly.Instrumental:
		out.State = LyricInstrumental
	case len(ly.Lines) == 0:
		out.State = LyricNone
	case !ly.Synced:
		out.State = LyricUnsynced
	default:
		out.State, out.Synced = LyricSynced, true
		pos := after.Position + shift
		i := sort.Search(len(ly.Lines), func(i int) bool { return time.Duration(ly.Lines[i].TimeMs)*time.Millisecond > pos }) - 1
		out.LineIndex = i
		if i >= 0 {
			out.Line, out.LineTimeMs = ly.Lines[i].Text, ly.Lines[i].TimeMs
		}
	}
	return out, after, nil
}
