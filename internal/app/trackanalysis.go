package app

// Full-track audio analysis of online sources. A track held as a local file,
// a download or a complete offline copy is read by audio analysis directly.
// This reads the audio Mixyun plays as a stream instead, through the same
// validated range readers the engine uses, without touching playback or the
// queue: YouTube Music and Navidrome, plugin sources, NAS and Jellyfin.

import (
	"context"
	"errors"
	"strings"

	"github.com/fzn0x/mixmusic/internal/audio"
	"github.com/fzn0x/mixmusic/internal/match"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/pluginsources"
	"github.com/fzn0x/mixmusic/internal/settings"
)

// ErrAnalysisUnavailable reports that a track has no complete audio stream
// Mixyun can read for full-track analysis, as Spotify's own players and live
// streams haven't.
var ErrAnalysisUnavailable = errors.New("no complete audio stream is available for analysis")

// AnalyseTrackAudio measures the full audio of t, streaming it when it isn't
// held as a complete local file. now is how t plays when it is the track
// playing, and info is its TrackInfo. The caller closes or cancels ctx to
// stop the analysis. It returns ErrAnalysisUnavailable when the source has no
// complete audio to read.
func (p *Player) AnalyseTrackAudio(ctx context.Context, t media.Track, now *player.Source, info TrackInfo) (*audio.FileAnalysis, error) {
	a := p.a
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if info.Plays == PlaysSpotify || info.Plays == PlaysConnect ||
		now != nil && (now.Mode == player.ModeSpotify || now.Mode == player.ModeConnect) {
		return nil, ErrAnalysisUnavailable
	}
	t = pluginRecording(t)
	source := t.RecordingSource()
	if source == "" {
		return nil, ErrAnalysisUnavailable
	}
	t.Source = source
	if source == media.SourceFile {
		return nil, ErrAnalysisUnavailable // read as a file by the caller
	}
	if _, _, ok := media.ParsePluginSource(source); ok {
		return p.analysePluginTrack(ctx, t, now)
	}
	switch source.Info().Playback {
	case media.NASFile:
		return analyseOnlineSource(ctx, func(ctx context.Context) (audio.Source, error) {
			_, native, err := media.ParseID(t.ID)
			if err != nil || t.Source != source {
				return nil, media.ErrBadID
			}
			return a.openNAS(ctx, native, interruptedBy(ctx))
		})
	case media.JellyfinFile:
		return analyseOnlineSource(ctx, func(ctx context.Context) (audio.Source, error) {
			_, native, err := media.ParseID(t.ID)
			if err != nil || t.Source != source {
				return nil, media.ErrBadID
			}
			return a.openJellyfinStream(ctx, native, interruptedBy(ctx))
		})
	case media.NativeStream, media.SpotifyPlayback:
		return p.analyseNativeStream(ctx, t, now, info)
	default:
		return nil, ErrAnalysisUnavailable
	}
}

func (p *Player) analyseNativeStream(ctx context.Context, t media.Track, now *player.Source, info TrackInfo) (*audio.FileAnalysis, error) {
	a := p.a
	_, video := recordingOf(a, t, now)
	if video == "" && t.Source == media.SourceSpotify && info.Plays == PlaysEngine && now == nil &&
		a.matcher != nil && a.settings != nil && a.settings.Get().SpotifyPlayback == settings.SpotifyPlaybackMatch {
		if a.offline() {
			return nil, player.ErrOffline
		}
		found, err := a.matcher.Match(ctx, t)
		if errors.Is(err, match.ErrNoMatch) {
			return nil, ErrAnalysisUnavailable
		}
		if err != nil {
			return nil, err
		}
		var keyErr error
		if video, keyErr = streamKey(found); keyErr != nil {
			return nil, ErrAnalysisUnavailable
		}
	}
	if video == "" {
		return nil, ErrAnalysisUnavailable
	}
	if info.Stream != nil && info.Stream.Live || now != nil && now.Live ||
		a.resolver != nil && a.resolver.Live(video) {
		return nil, ErrAnalysisUnavailable
	}
	if a.proxy == nil {
		return nil, ErrAnalysisUnavailable
	}
	open := a.proxy.OpenRanges
	if info.Surround {
		open = a.proxy.OpenSurroundRanges
	}
	reader, err := open(ctx, video)
	if err != nil {
		if a.resolver != nil && a.resolver.Live(video) {
			return nil, ErrAnalysisUnavailable
		}
		return nil, err
	}
	if a.resolver != nil && a.resolver.Live(video) {
		reader.Close()
		return nil, ErrAnalysisUnavailable
	}
	defer reader.Close()
	return audio.AnalyseFile(ctx, reader, 0, 0)
}

func (p *Player) analysePluginTrack(ctx context.Context, t media.Track, now *player.Source) (*audio.FileAnalysis, error) {
	a := p.a
	source, _, err := media.ParseID(t.ID)
	if err != nil || t.Source != source {
		return nil, media.ErrBadID
	}
	if _, _, ok := media.ParsePluginSource(source); !ok {
		return nil, ErrAnalysisUnavailable
	}
	reg := a.PluginSources()
	if !reg.Has(source) {
		return nil, pluginsources.ErrDisabled
	}
	if a.offline() {
		return nil, player.ErrOffline
	}
	// Reuse the address playback resolved, so the analysis reads the same
	// quality and account stream without asking the source again. A held
	// address that fails falls through to a fresh resolution.
	if token, ok := heldPluginToken(reg, now, t.ID); ok {
		reader, err := a.openPluginAudio(ctx, token, interruptedBy(ctx))
		if err == nil {
			defer reader.Close()
			return audio.AnalyseFile(ctx, reader, 0, 0)
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
	}
	quality := pluginsources.QualityBest
	if a.settings != nil {
		if a.streamQuality(a.settings.Get()) == settings.QualitySaver {
			quality = pluginsources.QualitySaver
		}
	}
	resolved, err := reg.ResolveQuality(ctx, t, quality)
	if err != nil {
		return nil, err
	}
	token, err := reg.Hold(t, resolved)
	if err != nil {
		return nil, err
	}
	reader, err := a.openPluginAudio(ctx, token, interruptedBy(ctx))
	reg.Drop(token)
	if err != nil {
		return nil, err
	}
	defer reader.Close()
	return audio.AnalyseFile(ctx, reader, 0, 0)
}

// heldPluginToken returns the plugin audio token of the track playing when
// it belongs to trackID and its source is still loaded.
func heldPluginToken(reg *pluginsources.Registry, now *player.Source, trackID string) (string, bool) {
	if reg == nil || now == nil || now.Mode != player.ModeStream || now.URL == "" {
		return "", false
	}
	prefix := schemeURL(streamScheme) + "plugin/"
	token, ok := strings.CutPrefix(now.URL, prefix)
	if !ok {
		return "", false
	}
	held, ok := reg.Held(token)
	if !ok || held.Track.ID != trackID {
		return "", false
	}
	return token, true
}

func analyseOnlineSource(ctx context.Context, open func(context.Context) (audio.Source, error)) (*audio.FileAnalysis, error) {
	src, err := open(ctx)
	if err != nil {
		return nil, err
	}
	defer src.Close()
	return audio.AnalyseFile(ctx, src, 0, 0)
}

func interruptedBy(ctx context.Context) func() bool {
	return func() bool { return ctx.Err() != nil }
}
