package control

import (
	"context"
	"errors"
	"sort"

	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/lyrics"
)

// lyricsView reports the line of the current track's lyrics at the player's
// position, without keeping the lyrics: they are asked for afresh, from the
// service that finds them. A track that changes while they are asked for
// makes the answer track_changed, with no line of the old track.
func (svc Service) lyricsView(ctx context.Context, p *player.Player, state player.State) (*Lyric, error) {
	out := &Lyric{State: LyricNoTrack, PositionMs: state.Position.Milliseconds(), LineIndex: -1}
	cur, ok := state.Current()
	if !ok {
		return out, nil
	}
	track := cur.Track
	out.TrackID = track.ID
	if svc.Lyrics == nil {
		return nil, errors.New("lyrics unavailable")
	}
	src, err := svc.Lyrics(ctx, track)
	after := p.State()
	if cur, ok := after.Current(); !ok || cur.Track.ID != track.ID {
		out.State = LyricTrackChanged
		out.TrackID, out.PositionMs, out.LineIndex = "", after.Position.Milliseconds(), -1
		if ok {
			out.TrackID = cur.Track.ID
		}
		return out, nil
	}
	out.PositionMs = after.Position.Milliseconds()
	if err != nil {
		if errors.Is(err, lyrics.ErrNotFound) || errors.Is(err, lyrics.ErrNotFoundYet) {
			out.State = LyricNone
			return out, nil
		}
		return nil, err
	}
	ly := src.Lyrics
	out.Source, out.OffsetMs = ly.Source, src.OffsetMs
	switch {
	case ly.Instrumental:
		out.State = LyricInstrumental
	case len(ly.Lines) == 0:
		out.State = LyricNone
	case !ly.Synced:
		out.State = LyricUnsynced
	default:
		out.State, out.Synced = LyricSynced, true
		pos := out.PositionMs + int64(src.OffsetMs)
		i := sort.Search(len(ly.Lines), func(i int) bool { return int64(ly.Lines[i].TimeMs) > pos }) - 1
		out.LineIndex = i
		if i >= 0 {
			out.Line, out.LineTimeMs = ly.Lines[i].Text, ly.Lines[i].TimeMs
		}
	}
	return out, nil
}
