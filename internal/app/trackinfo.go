package app

// Track info (#342): what MixYun knows of a track and of how it plays,
// as the dialog of Track info in a track's menu shows it. It reads the
// file a track plays from, and what the resolver and the engine hold of
// it, and asks no service.

import (
	"cmp"
	"context"
	"errors"
	"io/fs"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/mixyun/mixyun/internal/audio"
	"github.com/mixyun/mixyun/internal/audio/output"
	"github.com/mixyun/mixyun/internal/localfiles"
	"github.com/mixyun/mixyun/internal/media"
	"github.com/mixyun/mixyun/internal/player"
	"github.com/mixyun/mixyun/internal/pluginsources"
	"github.com/mixyun/mixyun/internal/settings"
	"github.com/mixyun/mixyun/internal/stream"
	"github.com/mixyun/mixyun/internal/tags"
)

// TrackPlays is what plays a track.
type TrackPlays string

const (
	// PlaysEngine plays it in MixYun's own audio engine.
	PlaysEngine TrackPlays = "engine"
	// PlaysSpotify plays it in Spotify's own player, in MixYun.
	PlaysSpotify TrackPlays = "spotify"
	// PlaysConnect plays it on a Spotify Connect device.
	PlaysConnect TrackPlays = "connect"
)

// FileKind is what the file a track plays from is.
type FileKind string

const (
	// FileMusic is a track's own file, of the music on this computer.
	FileMusic FileKind = "music"
	// FileDownload is the audio of its recording, downloaded.
	FileDownload FileKind = "download"
	// FileCache is the audio of its recording, which the offline cache
	// kept once it played to its end.
	FileCache FileKind = "cache"
)

// TrackInfo is what MixYun knows of a track, and of how it plays.
type TrackInfo struct {
	PluginQuality pluginsources.QualityReport
	// Plays is what plays it: Spotify's tracks play in Spotify's own
	// player while the settings ask for it, which tells MixYun nothing
	// of their audio, and the rest in MixYun's engine.
	Plays TrackPlays
	// Playing is set for the track that plays.
	Playing bool
	// Remote playback leaves processing and output to the receiver.
	Remote bool
	// Recording is the track of YouTube Music that plays for a Spotify
	// track, once MixYun found it, or that its download holds.
	Recording *media.Track
	// File is the file its audio plays from, when one holds it: its own,
	// its download, or the offline cache's copy.
	File *TrackFile
	// Stream is YouTube's stream of its audio, when it plays from none of
	// those and MixYun holds the one it found last.
	Stream *TrackStream
	// Surround is set when it plays YouTube's 5.1 surround audio, as the
	// settings ask.
	Surround bool
	// Engine is what MixYun's audio engine plays of the track playing,
	// once it loaded it.
	Engine *audio.Loaded
	// LKFS is how loud YouTube measured its audio, when Measured.
	LKFS     float64
	Measured bool
	// EvenLoudness and Levelling tell whether the settings have Even
	// loudness and Volume levelling on, and Trim is the gain, in dB, Even
	// loudness plays the track at: 0, or less for a loud one.
	EvenLoudness, Levelling bool
	Trim                    float64
	// ReplayGain is what a file's ReplayGain tags make of it, while the
	// settings play files by them: nil while they don't.
	ReplayGain *audio.Gain
	// Output is the device the engine plays the track on, once it plays.
	Output *TrackOutput
	// Equalizer is set while the equalizer changes the sound: on, and not
	// flat; Preamp is its preamp then, in dB.
	Equalizer bool
	Preamp    float64
}

// TrackOutput is the output device MixYun's engine plays on.
type TrackOutput struct {
	USB output.USBStats
	// Name is what the system calls it, "" for the system's default
	// device when the system names none.
	Name string
	// Rate is the sample rate the system runs it at, in Hz, 0 when it
	// can't be read.
	Rate float64
}

// TrackFile is a file a track plays from.
type TrackFile struct {
	Kind FileKind
	Path string
	// Size is its size, in bytes.
	Size int64
	// Format is what it holds, as the engine reads it, unless Problem
	// tells why it can't.
	Format  audio.Format
	Problem string
	// Tags are the tags of a file of the music on this computer, without
	// its picture.
	Tags *tags.Tags
}

// Bitrate is how many kbit/s the file holds in each second of its audio,
// on average, its tags and pictures among them: 0 when its length is
// unknown.
func (f TrackFile) Bitrate() float64 {
	if f.Format.Duration <= 0 {
		return 0
	}
	return float64(f.Size) * 8 / 1000 / f.Format.Duration.Seconds()
}

// TrackStream is YouTube's stream of a track's audio.
type TrackStream struct {
	// Codec and Container name what it is, as people know them: "Opus"
	// and "WebM".
	Codec, Container string
	// Bitrate is in kbit/s, as YouTube tells it.
	Bitrate float64
	// Size is in bytes, 0 when unknown, as of a live stream.
	Size     int64
	Duration time.Duration
	Live     bool
	// Route is how MixYun found it, and Command, of a run of yt-dlp, the
	// arguments it ran with, as yt-dlp's command line, without the file of
	// the user's session, tokens, or their home folder (stream.ShownArgs).
	Route   stream.Route
	Command string
	// AsAccount is set when it was asked for as the user's YouTube Music
	// account, and not signed out.
	AsAccount bool
	// URL is the address of the audio, which the engine plays through its
	// proxy. It stops working after a few hours, it is tied to the network
	// that asked for it, and it may carry that network's IP address: it is
	// never logged, and only shown to the user who copies it.
	URL string
}

// engineLoaded returns what MixYun's audio engine plays, while the
// player plays in it: tests replace it.
var engineLoaded = func(a *App) (audio.Loaded, bool) {
	if a.goPlayer.Load() == nil || a.cast.remote.Load() {
		return audio.Loaded{}, false
	}
	e := a.nativeEngine()
	if e == nil {
		return audio.Loaded{}, false
	}
	l, ok := e.Loaded()
	if !a.chosenOutput().NativeRate {
		l.Fallback = nil // the setting is off: nothing fell back
	}
	return l, ok
}

// TrackInfo tells what MixYun knows of a track, and of how it plays:
// now is how it plays when it's the track that plays, nil otherwise. It
// reads the file the track plays from, and asks no service: of a track
// that didn't play, it may know no more than where it comes from.
func (p *Player) TrackInfo(ctx context.Context, t media.Track, now *player.Source) (TrackInfo, error) {
	a := p.a
	st := a.settings.Get()
	info := TrackInfo{Plays: PlaysEngine, Playing: now != nil, Remote: now != nil && a.cast.remote.Load(), EvenLoudness: st.Loudness, Levelling: st.Normalize}
	if now != nil && now.Mode == player.ModeStream {
		if token, ok := strings.CutPrefix(now.URL, schemeURL(streamScheme)+"plugin/"); ok {
			if held, ok := a.PluginSources().Held(token); ok && held.Track.ID == now.Track.ID {
				info.PluginQuality = held.Audio.Quality
			}
		}
	}
	if t.Source == media.SourceFile {
		path, _, _, ok := localfiles.CuePartOf(t.ID)
		if !ok {
			path, ok = a.localFiles.FileOf(t.ID)
		}
		if !ok {
			return TrackInfo{}, errors.New("not a file of this computer: " + t.ID)
		}
		info.File = readTrackFile(FileMusic, path, true)
		if info.File.Tags != nil {
			if g, ok := audio.ReplayGain(info.File.Tags.ReplayGain).Applied(audio.ReplayGainMode(st.ReplayGain)); ok {
				info.ReplayGain = &g
			}
		}
		info.engine(a, now)
		return info, ctx.Err()
	}
	if plays, ok := spotifyPlayer(t, st, now); ok {
		info.Plays = plays
		return info, nil
	}
	rec, video := recordingOf(a, t, now)
	if rec.ID != "" && rec.ID != t.ID {
		info.Recording = &rec
	}
	if video == "" {
		info.engine(a, now)
		return info, nil
	}
	if lkfs, ok := a.loudness.lkfs(video); ok {
		info.LKFS, info.Measured = lkfs, true
		if info.EvenLoudness {
			info.Trim = audio.LoudnessTrim(lkfs)
		}
	}
	info.Surround = now != nil && st.Surround && now.SurroundURL != ""
	if now != nil && now.LoadedURL != "" {
		info.Surround = now.LoadedSurround
	}
	key := video
	info.engine(a, now)
	if info.Surround {
		key = stream.SurroundKey(video)
	} else if l := info.Engine; l != nil && (l.CacheKey == video || l.CacheKey == stream.StereoKey(video, stream.QualitySaver)) {
		key = l.CacheKey
	} else {
		key = a.stereoKey(video)
	}
	// What plays of a video, as the proxy serves it: its download, which
	// holds its stereo audio, else the cache's copy, else its stream.
	if path, ok := a.downloads.Snapshot().VideoFile(video); ok && !info.Surround {
		info.File = readTrackFile(FileDownload, path, false)
	} else {
		if path, _, ok := a.cache.Find(key); ok {
			info.File = readTrackFile(FileCache, path, false)
		} else {
			known := a.resolver.Known
			if info.Surround {
				known = a.resolver.KnownSurround
			}
			if s, ok := known(video); ok && (info.Surround || key == s.StereoKey(video)) {
				info.Stream = trackStream(s)
				// A Navidrome song's address carries the credentials.
				if _, nd := stream.NavidromeSong(video); nd {
					info.Stream.URL = ""
				}
			}
		}
	}
	return info, ctx.Err()
}

// spotifyPlayer tells whether Spotify's own player plays a track, and
// which: the track playing, as now tells, or else a track of Spotify,
// while the settings ask for Spotify to play its tracks.
func spotifyPlayer(t media.Track, st settings.Settings, now *player.Source) (TrackPlays, bool) {
	if now != nil {
		switch now.Mode {
		case player.ModeConnect:
			return PlaysConnect, true
		case player.ModeSpotify:
			return PlaysSpotify, true
		}
		return "", false
	}
	if t.Source != media.SourceSpotify {
		return "", false
	}
	switch {
	case st.SpotifyPlayback == settings.SpotifyPlaybackConnect:
		return PlaysConnect, true
	case st.SpotifyPlayback == settings.SpotifyPlaybackHere && spotifyPlaysHere:
		return PlaysSpotify, true
	}
	return "", false
}

// recordingOf returns the track of YouTube Music that plays
// for t, and the key its audio is known by (streamKey), when MixYun
// knows it: the one that plays, as now
// tells, else the one its download holds, else of a Spotify track, the
// one found for it before.
func recordingOf(a *App, t media.Track, now *player.Source) (media.Track, string) {
	rec := t
	switch k, ok := a.downloads.Lookup(t.ID); {
	case now != nil && now.Track.ID != "":
		rec = now.Track
	case ok:
		rec = k.Track
	case t.Source == media.SourceSpotify:
		found, ok := a.matcher.Matched(t)
		if !ok {
			return media.Track{}, ""
		}
		rec = found
	}
	source, _, err := media.ParseID(rec.ID)
	if err != nil || source.Info().Playback != media.NativeStream {
		return media.Track{}, ""
	}
	video, err := streamKey(rec)
	if err != nil || source == media.SourceYouTube && !stream.ValidVideoID(video) {
		return media.Track{}, ""
	}
	return rec, video
}

// SignalPath refreshes playback data without opening the file or querying the provider.
func (p *Player) SignalPath(base TrackInfo, now *player.Source) TrackInfo {
	info := TrackInfo{Playing: true, Plays: base.Plays, File: base.File, Stream: base.Stream,
		Recording: base.Recording, PluginQuality: base.PluginQuality}
	info.engine(p.a, now)
	return info
}

// engine adds what the engine plays of the track playing, as now tells
// it plays: its loudness as the engine plays it too.
func (info *TrackInfo) engine(a *App, now *player.Source) {
	if now == nil || now.Mode != player.ModeStream {
		return
	}
	l, ok := engineLoaded(a)
	if !ok || l.URL == "" {
		return
	}
	if now.LoadedURL != "" {
		if l.URL != now.LoadedURL {
			return // The engine is still reporting the previous load.
		}
		info.Surround = now.LoadedSurround
	} else {
		if l.URL != now.URL && l.URL != now.SurroundURL {
			return
		}
		info.Surround = now.SurroundURL != "" && l.URL == now.SurroundURL
	}
	info.Engine = &l
	info.EvenLoudness, info.Levelling = l.EvenLoudness, l.Levelling
	info.LKFS, info.Measured, info.Trim = l.LKFS, l.Measured, l.Trim
	info.Output = a.playingOutput()
	if eq := a.settings.Get().Equalizer; eq.Enabled && (eq.Preamp != 0 || slices.ContainsFunc(eq.Gains, func(g float64) bool { return g != 0 })) {
		info.Equalizer, info.Preamp = true, eq.Preamp
	}
	if l.ReplayGain != nil {
		info.ReplayGain = l.ReplayGain
	}
}

// readTrackFile reads a file a track plays from: its size, what it holds,
// and its tags, when withTags.
func readTrackFile(kind FileKind, path string, withTags bool) *TrackFile {
	tf := &TrackFile{Kind: kind, Path: path}
	f, err := os.Open(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		tf.Problem = "File not found"
		return tf
	case err != nil:
		tf.Problem = "Can't read the file"
		return tf
	}
	defer f.Close()
	if fi, err := f.Stat(); err == nil {
		tf.Size = fi.Size()
	}
	if tf.Format, err = audio.Inspect(f); err != nil {
		tf.Problem = "MixYun can't play this file"
		if !errors.Is(err, audio.ErrCantPlay) {
			tf.Problem = "Can't read the file"
		}
	}
	if withTags {
		if tg, err := tags.Read(f); err == nil {
			tg.Picture = nil
			tf.Tags = &tg
		}
	}
	return tf
}

// trackStream is what Track info tells of a stream, in the words people
// know its codec and its file by.
func trackStream(s stream.Stream) *TrackStream {
	// A container names the codec where the stream itself doesn't.
	ts := &TrackStream{Codec: cmp.Or(codecName(s.Codec), containerName(s.MimeType)), Container: containerName(s.MimeType), Bitrate: s.Bitrate,
		Size: s.Size, Duration: s.Duration, Live: s.Live, Route: s.Route, AsAccount: s.AsAccount, URL: s.URL}
	if len(s.Args) > 0 {
		ts.Command = shellLine(append([]string{"yt-dlp"}, stream.ShownArgs(s.Args)...))
	}
	if s.Live && ts.Container == "" {
		// The packed audio of HLS.
		ts.Codec, ts.Container = "AAC", "ADTS"
	}
	return ts
}

// shellLine writes words as a command line: those with a space, a
// semicolon or a quote in double quotes.
func shellLine(words []string) string {
	parts := make([]string, len(words))
	for i, w := range words {
		if w == "" || strings.ContainsAny(w, " \t;&|<>\"'") {
			w = `"` + strings.ReplaceAll(w, `"`, `\"`) + `"`
		}
		parts[i] = w
	}
	return strings.Join(parts, " ")
}

// codecName names a codec as yt-dlp and YouTube's player API name it, as
// "opus" or "mp4a.40.2": "Opus" or "AAC".
func codecName(c string) string {
	switch {
	case c == "opus":
		return "Opus"
	case c == "ac-3":
		return "AC-3"
	case c == "ec-3":
		return "E-AC-3"
	case strings.HasPrefix(c, "mp4a"):
		return "AAC"
	}
	return c
}

// containerName names the kind of file of a content type, as
// `audio/webm; codecs="opus"`: "WebM", or "MP4".
func containerName(mime string) string {
	switch {
	case strings.HasPrefix(mime, "audio/webm"):
		return "WebM"
	case strings.HasPrefix(mime, "audio/mp4"):
		return "MP4"
	case strings.HasPrefix(mime, "audio/mpeg"):
		return "MP3"
	case strings.HasPrefix(mime, "audio/flac"):
		return "FLAC"
	}
	return ""
}
