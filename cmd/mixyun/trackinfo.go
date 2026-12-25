package main

// Track info (#342): the item of every track's menu that tells, in a
// dialog, what a track is and how it plays: where it comes from, its codec
// and file, its bitrate, sample rate, bit depth, channels and length, and
// of a file on this computer, its path, size and tags; of the track that
// plays, what MixMusic's audio engine plays and how loud. What it tells
// comes from internal/app's TrackInfo.

import (
	"context"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/audio"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/pluginsources"
	"github.com/fzn0x/mixmusic/locales"
)

// trackInfoView is the dialog of Track info: whether it shows, the track
// it tells of, and when it opened and last asked for what it shows.
type trackInfoView struct {
	playback      playbackIdentity
	open          bool
	openSig       *ui.Signal[bool]
	track         media.Track
	opened, asked time.Time
}

// A source is replaced when audio is reloaded, even when the queue item
// and both candidate URLs stay the same. Progress ticks reuse the pointer.
type playbackIdentity struct {
	uid    string
	source *player.Source
	remote bool
}

func (s *shell) playbackOf(t media.Track) playbackIdentity {
	cur, ok := s.st.Current()
	if !ok || cur.Track.ID != t.ID {
		return playbackIdentity{}
	}
	return playbackIdentity{uid: cur.UID, source: s.st.Source, remote: s.st.Remote}
}

// trackInfoWait is how long the dialog of the track playing asks again,
// once a second, for what the engine plays of it, until the engine opened
// it.
const trackInfoWait = 10 * time.Second

// showInFolder shows a file in the system's file manager; tests replace
// it.
var showInFolder = func(path string) { mygo.Shell.ShowItemInFolder(path) }

// trackInfoOf tells what MixMusic knows of t, which plays as now tells
// when it's the track playing; tests replace it.
var trackInfoOf = func(s *shell, ctx context.Context, t media.Track, now *player.Source) (app.TrackInfo, error) {
	return s.svc.Player.TrackInfo(ctx, t, now)
}

// trackInfoItem is the item of a track's menu that shows its Track info.
func (s *shell) trackInfoItem(m *ui.Menu, t media.Track) {
	m.Item(locales.TrackInfoMenuItem()).OnClick(func() {
		s.showTrackInfo(t)
	})
}

// showTrackInfo shows the Track info of t, read anew.
func (s *shell) showTrackInfo(t media.Track) {
	sig := s.trackInfo.openSig
	s.trackInfo = trackInfoView{open: true, openSig: sig, track: t}
	if sig != nil {
		sig.Set(true)
	}
	s.forget(trackInfoKey(t))
}

func trackInfoKey(t media.Track) string { return "track-info:" + t.ID }

// playingSource is how t plays, while it's the track that plays: nil
// otherwise, and until the player knows.
func (s *shell) playingSource(t media.Track) *player.Source {
	cur, ok := s.st.Current()
	if !ok || cur.Track.ID != t.ID || s.st.Source == nil {
		return nil
	}
	src := *s.st.Source
	return &src
}

// trackInfoDialog shows the Track info of the track the dialog tells of,
// over the window, with Close, and Show in Explorer or Finder for a file.
func (s *shell) trackInfoDialog() {
	c := ui.Current()
	v := &s.trackInfo
	if v.openSig == nil {
		v.openSig = ui.NewSignal(v.open)
	}
	open := v.openSig
	ui.Watch(open.Get, func(on, _ bool) { v.open = on })
	s.dialog(open, dialogOptions{key: "track-info", title: locales.TrackInfoTitle(), width: 560}, func() {
		t := v.track
		key := trackInfoKey(t)
		if playback := s.playbackOf(t); v.playback != playback {
			v.playback = playback
			v.opened = time.Time{}
			s.forget(key)
		}
		now := s.playingSource(t)
		l := fetch(s, key, func(ctx context.Context) (app.TrackInfo, error) { return trackInfoOf(s, ctx, t, now) })
		at := c.Now()
		if v.opened.IsZero() {
			v.opened, v.asked = at, at
		}
		// The track started or stopped playing, or the engine opens it a
		// moment after it's asked to: what the dialog shows is asked again.
		// TODO(mygo 1.0): fetch's loaded result is not a signal yet; once it
		// is, watch it (and the wait below through c.After) so the dialog
		// follows the engine's readiness.
		if l.done && l.err == nil && (l.value.Playing != (now != nil) || waitsForEngine(l.value, now)) &&
			at.Sub(v.asked) >= time.Second && at.Sub(v.opened) < trackInfoWait {
			v.asked = at
			s.refetch(key)
		}
		s.trackInfoBody(t, l)
	}, func() {
		t := v.track
		key := trackInfoKey(t)
		now := s.playingSource(t)
		l := fetch(s, key, func(ctx context.Context) (app.TrackInfo, error) { return trackInfoOf(s, ctx, t, now) })
		if f := l.value.File; l.done && f != nil && f.Kind != app.FileCache && f.Problem != "File not found" {
			s.dialogButton("track-info-show", strings.ToLower(showInFolderLabel()), false).OnClick(func() {
				showInFolder(f.Path)
			})
		}
		s.dialogButton("track-info-close", locales.TrackInfoClose(), true).AutoFocus().OnClick(func() {
			v.open = false
			open.Set(false)
		})
	})
}

// waitsForEngine reports whether info, of the track playing as now
// tells, waits for the engine to open it.
func waitsForEngine(info app.TrackInfo, now *player.Source) bool {
	return now != nil && now.Mode == player.ModeStream && info.Plays == app.PlaysEngine &&
		(info.Engine == nil || !info.Engine.Ready)
}

// showInFolderLabel names the action that shows a file in the system's
// file manager: on a phone, which has none, Share, as the share sheet
// opens then.
func showInFolderLabel() string {
	if onPhone {
		return locales.ShareMenu()
	}
	switch runtime.GOOS {
	case "darwin":
		return locales.TrackInfoShowInFinder()
	case "linux":
		return locales.TrackInfoShowInFolder()
	}
	return locales.TrackInfoShowInExplorer()
}

// trackInfoBody is what the dialog of Track info tells of t: its title
// and artists, then the facts of l, its tags, and its copies.
func (s *shell) trackInfoBody(t media.Track, l *loaded[app.TrackInfo]) {
	k := &s.lk
	ui.Column().Style(style.Gap(4)).Children(func() {
		// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .FontWeight(k.leadWeight()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontWeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(t.Title).Style(style.FontSize(k.bodySize()), style.FontWeight(style.Weight(k.leadWeight()))).Selectable()
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if line := trackByline(t); line != "" {
			// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(line).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted)).Selectable()
		}
	})
	// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	switch {
	case !l.done:
		// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(locales.TrackInfoReading()).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
		return
	case l.err != nil:
		// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(k.danger) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(l.err.Error()).Style(style.FontSize(k.smallSize()), style.TextColor(k.danger))
		return
	}
	s.infoRows(trackFacts(t, l.value))
	s.streamCopy(l.value.Stream)
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if rows := tagRows(l.value); len(rows) > 0 {
		// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .FontWeight(k.leadWeight()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontWeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
		ui.Text(k.sentence(locales.TrackInfoTags())).Style(style.FontSize(k.smallSize()), style.FontWeight(style.Weight(k.leadWeight())), style.Margin(8, 0, 0))
		s.infoRows(rows)
	}
	s.trackCopies(t, l.value)
}

// trackByline is the artists and the album of t, as "M83 · Hurry Up,
// We're Dreaming".
func trackByline(t media.Track) string {
	parts := []string{}
	if a := names(t.Artists); a != "" {
		parts = append(parts, a)
	}
	if t.Album != nil && t.Album.Name != "" {
		parts = append(parts, t.Album.Name)
	}
	return strings.Join(parts, " · ")
}

// infoRow is a fact of Track info: its label, and its value, which a
// problem shows in the danger colour.
type infoRow struct {
	label, value string
	problem      bool
}

// infoRows shows rows of facts, each label beside its value, which can be
// selected and copied.
func (s *shell) infoRows(rows []infoRow) {
	k := &s.lk
	ui.Column().Style(style.Gap(8)).Children(func() {
		for _, r := range rows {
			ui.Row().Style(style.Gap(16), style.Align(style.Start)).Children(func() {
				// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(r.label).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.Width(112), style.NoShrink(true))
				// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				v := ui.Text(r.value).Style(style.FontSize(k.smallSize()), style.Grow(1), style.Shrink(1), style.MinWidth(0)).Selectable()
				if r.problem {
					v.Style(style.TextColor(k.danger))
				}
			})
		}
	})
}

// trackFacts are the rows of Track info of t: where it comes from, what
// plays it, what its audio is, the file it plays from, what the engine
// plays of it while it plays, and how loud.
func trackFacts(t media.Track, info app.TrackInfo) []infoRow {
	rows := []infoRow{{locales.TrackInfoSource(), sourceLine(t, info), false}}
	if r := info.Recording; r != nil {
		rows = append(rows, infoRow{locales.TrackInfoPlaysAs(), locales.TrackInfoRecording(r.Title, names(r.Artists)), false})
	}
	switch info.Plays {
	case app.PlaysSpotify, app.PlaysConnect:
		where := locales.TrackInfoPlaysSpotify()
		if info.Plays == app.PlaysConnect {
			where = locales.TrackInfoPlaysConnect()
		}
		rows = append(rows, infoRow{locales.TrackInfoPlays(), where, false},
			infoRow{locales.PlaybackQuality(), locales.TrackInfoQualitySpotify(), false})
		if t.DurationMs > 0 {
			rows = append(rows, infoRow{locales.TrackInfoLength(), clockLength(ms(t.DurationMs)), false})
		}
		return append(rows, infoRow{locales.TrackInfoLoudness(), locales.TrackInfoLoudnessSpotify(), false})
	}
	rows = appendPluginQuality(rows, info.PluginQuality)
	f, ok := formatOf(info)
	st := info.Stream
	switch {
	case ok:
		rows = append(rows, infoRow{locales.TrackInfoFormat(), formatName(f.Codec, f.Container), false})
	case st != nil:
		rows = append(rows, infoRow{locales.TrackInfoFormat(), formatName(st.Codec, st.Container), false})
	case info.File == nil && t.Source == media.SourceSpotify && info.Recording == nil:
		rows = append(rows, infoRow{locales.TrackInfoFormat(), locales.TrackInfoFormatSpotify(), false})
	case info.File == nil:
		rows = append(rows, infoRow{locales.TrackInfoFormat(), locales.TrackInfoFormatStream(), false})
	}
	switch file := info.File; {
	case st != nil && st.Bitrate > 0:
		rows = append(rows, infoRow{locales.TrackInfoBitrate(), locales.TrackInfoBitrateValue(int(st.Bitrate + 0.5)), false})
	case file != nil && file.Bitrate() > 0:
		rows = append(rows, infoRow{locales.TrackInfoBitrate(), locales.TrackInfoBitrateAverage(int(file.Bitrate() + 0.5)), false})
	}
	if ok && f.SampleRate > 0 {
		rows = append(rows, infoRow{locales.TrackInfoSampleRate(), kilohertz(f.SampleRate), false})
	}
	if ok && f.BitDepth > 0 {
		depth := locales.TrackInfoBitDepth(f.BitDepth)
		if f.Float {
			depth = locales.TrackInfoBitDepthFloat(f.BitDepth)
		}
		rows = append(rows, infoRow{locales.TrackInfoBitDepthLabel(), depth, false})
	}
	if ok && f.Channels > 0 {
		rows = append(rows, infoRow{locales.TrackInfoChannelsLabel(), channelsName(f.Channels), false})
	}
	if length := lengthOf(t, info, f); length != "" {
		rows = append(rows, infoRow{locales.TrackInfoLength(), length, false})
	}
	if file := info.File; file != nil {
		value := file.Path
		if file.Problem != "" {
			value = locales.TrackInfoFileProblem(file.Path, file.Problem)
		}
		rows = append(rows, infoRow{fileLabel(file.Kind), value, file.Problem != ""})
		if file.Size > 0 {
			rows = append(rows, infoRow{locales.CacheSettingsSize(), byteSize(file.Size), false})
		}
	} else if st != nil && st.Size > 0 {
		rows = append(rows, infoRow{locales.CacheSettingsSize(), byteSize(st.Size), false})
	}
	rows = append(rows, streamRows(st)...)
	if info.Playing {
		rows = append(rows, infoRow{locales.TrackInfoPlaying(), playingLine(info), false})
		if info.Engine != nil && info.Engine.Ready {
			rows = append(rows, infoRow{locales.TrackInfoProcessing(), processingLine(info), false})
		}
	}
	return append(rows, infoRow{locales.TrackInfoLoudness(), loudnessLine(t, info), false})
}

// formatOf is what a track's audio is: what the engine plays of the track
// playing, once it opened it, else what its file holds.
func formatOf(info app.TrackInfo) (audio.Format, bool) {
	if e := info.Engine; e != nil && e.Ready {
		return e.Format, true
	}
	if f := info.File; f != nil && f.Problem == "" {
		return f.Format, true
	}
	return audio.Format{}, false
}

// Keep a plugin's report distinct from the decoder's measured format.
func appendPluginQuality(rows []infoRow, q pluginsources.QualityReport) []infoRow {
	var requested, tier, reason string
	switch q.Requested {
	case pluginsources.QualityBest:
		requested = locales.PlaybackQualityBest()
	case pluginsources.QualitySaver:
		requested = locales.PlaybackQualitySaver()
		if q.Metered {
			requested = locales.TrackInfoQualityMetered()
		}
	}
	switch q.Tier {
	case "standard":
		tier = locales.TrackInfoQualityStandard()
	case "high":
		tier = locales.TrackInfoQualityHigh()
	case "lossless":
		tier = locales.TrackInfoQualityLossless()
	case "hires":
		tier = locales.TrackInfoQualityHires()
	}
	if q.Kbps > 0 {
		if tier != "" {
			tier += " · "
		}
		tier += locales.TrackInfoBitrateValue(q.Kbps)
	}
	switch q.Reason {
	case "account":
		reason = locales.TrackInfoQualityAccount()
	case "region":
		reason = locales.TrackInfoQualityRegion()
	case "unavailable":
		reason = locales.TrackInfoQualityUnavailable()
	}
	if requested != "" {
		rows = append(rows, infoRow{locales.TrackInfoQualityRequested(), requested, false})
	}
	if tier != "" {
		rows = append(rows, infoRow{locales.TrackInfoQualityReported(), tier, false})
	}
	if reason != "" {
		rows = append(rows, infoRow{locales.TrackInfoQualityLimit(), reason, false})
	}
	return rows
}

// sourceLine tells where t comes from: its service, and whether it plays
// from its download, or this computer.
func sourceLine(t media.Track, info app.TrackInfo) string {
	if t.Source == media.SourceFile {
		return locales.TrackInfoFileSource()
	}
	line := sourceName(t.Source)
	if f := info.File; f != nil && f.Kind == app.FileDownload {
		line = locales.TrackInfoDownloaded(line)
	}
	return line
}

// formatName names a codec in its kind of file, as "Opus in WebM", or
// "FLAC" alone, which is both.
func formatName(codec, container string) string {
	switch container {
	case "", codec:
		return codec
	case "ADTS":
		container = locales.TrackInfoHLSPacked()
	}
	return locales.TrackInfoCodecIn(codec, container)
}

// kilohertz writes a sample rate as "44.1 kHz".
func kilohertz(hz int) string {
	return strconv.FormatFloat(float64(hz)/1000, 'f', -1, 64) + " kHz"
}

// channelsName names a count of channels: "Mono", "Stereo", "5.1
// surround", or "4 channels".
func channelsName(n int) string {
	switch n {
	case 1:
		return locales.TrackInfoMono()
	case 2:
		return locales.TrackInfoStereo()
	case 6:
		return locales.TrackInfoSurround()
	}
	return locales.TrackInfoChannels(n)
}

// lengthOf is how long t plays: as its audio tells, else its stream, else
// its service; "Live" for a live stream.
func lengthOf(t media.Track, info app.TrackInfo, f audio.Format) string {
	switch st := info.Stream; {
	case st != nil && st.Live:
		return locales.TrackInfoLive()
	case f.Duration > 0:
		return clockLength(f.Duration)
	case st != nil && st.Duration > 0:
		return clockLength(st.Duration)
	case t.DurationMs > 0:
		return clockLength(ms(t.DurationMs))
	}
	return ""
}

// fileLabel labels the file a track plays from, of its kind.
func fileLabel(kind app.FileKind) string {
	switch kind {
	case app.FileDownload:
		return locales.TrackInfoDownload()
	case app.FileCache:
		return locales.TrackInfoOfflineCopy()
	}
	return locales.TrackInfoFile()
}

// playingLine tells what MixMusic's audio engine plays of the track
// playing, and from where, once it opened it.
func playingLine(info app.TrackInfo) string {
	e := info.Engine
	if e == nil || !e.Ready {
		return locales.TrackInfoEngineOpening()
	}
	how := locales.TrackInfoEngineStreamed()
	switch f := info.File; {
	case f != nil && f.Kind == app.FileMusic:
		how = locales.TrackInfoEngineFile()
	case f != nil && f.Kind == app.FileDownload:
		how = locales.TrackInfoEngineDownload()
	case f != nil && f.Kind == app.FileCache:
		how = locales.TrackInfoEngineCache()
	case info.Stream != nil && info.Stream.Live:
		how = locales.TrackInfoEngineLive()
	}
	if info.Surround {
		how = locales.TrackInfoEngineSurround(how)
	}
	line := locales.TrackInfoEngineLine(how)
	rate := e.Rate
	if rate == 0 {
		rate = audio.Rate
	}
	if r := e.Format.SampleRate; r > 0 && r != rate {
		line = locales.TrackInfoEngineConverted(line, kilohertz(rate))
	}
	if e.Fallback != nil {
		line = locales.TrackInfoEngineNativeFailed(line, e.Fallback.Error())
	}
	if o := info.Output; o != nil {
		device := o.Name
		if device == "" {
			device = locales.TrackInfoDefaultDevice()
		}
		if o.Rate > 0 {
			device = locales.TrackInfoDeviceRate(device, kilohertz(int(o.Rate)))
		}
		line = locales.TrackInfoEngineDevice(line, device)
	}
	return line
}

// processingLine tells what MixMusic's engine does to the sound of the
// track playing, past what the Loudness row tells: the equalizer, the
// speed, and mixing more channels down to stereo.
func processingLine(info app.TrackInfo) string {
	var stages []string
	switch {
	case info.Equalizer && info.Preamp != 0:
		stages = append(stages, locales.TrackInfoProcessingPreamp(decibels(info.Preamp)))
	case info.Equalizer:
		stages = append(stages, locales.TrackInfoProcessingEqualizer())
	}
	if sp := info.Engine.Speed; sp != 0 && sp != 1 {
		stages = append(stages, locales.TrackInfoProcessingSpeed(strconv.FormatFloat(sp, 'f', -1, 64)+"×"))
	}
	if info.Engine.Format.Channels > 2 && !info.Surround {
		stages = append(stages, locales.TrackInfoProcessingDownmix())
	}
	if len(stages) == 0 {
		return locales.TrackInfoProcessingNone()
	}
	list := stages[0]
	for _, next := range stages[1:] {
		list = locales.TrackInfoProcessingJoin(list, next)
	}
	return locales.TrackInfoProcessingLine(list)
}

// decibels writes a gain as "+2 dB" or "−3.5 dB", with a minus sign.
func decibels(v float64) string {
	s := strconv.FormatFloat(v, 'f', -1, 64)
	if v > 0 {
		s = "+" + s
	}
	return strings.Replace(s, "-", "−", 1) + " dB"
}

// loudnessLine tells how loud t plays: as YouTube measured it, and what
// Even loudness and Volume levelling make of it.
func loudnessLine(t media.Track, info app.TrackInfo) string {
	var line string
	switch {
	case info.Measured && !info.EvenLoudness:
		line = locales.TrackInfoMeasuredOff(lkfs(info.LKFS))
	case info.Measured && info.Trim < -0.05:
		line = locales.TrackInfoMeasuredTurnDown(lkfs(info.LKFS), strconv.FormatFloat(-info.Trim, 'f', 1, 64))
	case info.Measured:
		line = locales.TrackInfoMeasuredLeave(lkfs(info.LKFS), lkfs(-14))
	case info.ReplayGain != nil:
		line = replayGainLine(*info.ReplayGain)
	case t.Source == media.SourceFile:
		line = locales.TrackInfoFileLoudness()
	default:
		line = locales.TrackInfoNoMeasure()
	}
	if info.Levelling {
		line = locales.TrackInfoLevelling(line)
	}
	return line
}

// replayGainLine tells what a file's ReplayGain tags make of it.
func replayGainLine(g audio.Gain) string {
	kind := locales.TrackInfoReplayGainTrack()
	if g.Mode == audio.ReplayGainAlbum {
		kind = locales.TrackInfoReplayGainAlbum()
	}
	switch {
	case g.Problem == audio.GainMissing:
		return locales.TrackInfoReplayGainMissing(kind)
	case g.Problem != "":
		return locales.TrackInfoReplayGainInvalid(kind)
	case g.NoPeak:
		return locales.TrackInfoReplayGainNoPeak(gainDB(g.Tagged), kind)
	case g.Limited:
		return locales.TrackInfoReplayGainLimited(gainDB(g.DB), gainDB(g.Tagged), kind)
	}
	return locales.TrackInfoReplayGainApplied(gainDB(g.DB), kind)
}

// gainDB writes a gain as "+3.0 dB" or "−6.2 dB", with a minus sign.
func gainDB(v float64) string {
	s := strconv.FormatFloat(v, 'f', 1, 64)
	if s == "-0.0" {
		s = "0.0"
	}
	if v > 0 {
		s = "+" + s
	}
	return strings.Replace(s, "-", "−", 1) + " dB"
}

// lkfs writes a loudness as "−9.2 LKFS", with a minus sign.
func lkfs(v float64) string {
	return strings.Replace(strconv.FormatFloat(v, 'f', 1, 64), "-", "−", 1) + " LKFS"
}

// tagRows are the rows of the tags of a file on this computer: those it
// has.
func tagRows(info app.TrackInfo) []infoRow {
	f := info.File
	if f == nil || f.Tags == nil {
		return nil
	}
	tg := f.Tags
	var rows []infoRow
	add := func(label, value string) {
		if value != "" {
			rows = append(rows, infoRow{label, value, false})
		}
	}
	number := func(n int) string {
		if n <= 0 {
			return ""
		}
		return strconv.Itoa(n)
	}
	add(locales.TrackInfoTagTitle(), tg.Title)
	add(locales.TrackInfoTagArtist(), strings.Join(tg.Artists, ", "))
	add(locales.TrackInfoTagAlbum(), tg.Album)
	add(locales.TrackInfoTagAlbumArtist(), strings.Join(tg.AlbumArtists, ", "))
	add(locales.TrackInfoTagTrack(), number(tg.Track))
	add(locales.TrackInfoTagDisc(), number(tg.Disc))
	add(locales.TrackInfoTagYear(), number(tg.Year))
	return rows
}
