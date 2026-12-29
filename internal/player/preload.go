package player

import (
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/settings"
)

// The same engine URL can resolve to different audio after a quality change.
type readyPreload struct {
	item    Item
	src     Source
	quality settings.Quality
}

func (p *Player) playbackQuality() settings.Quality {
	if svc, ok := p.svc.(interface{ PlaybackQuality() settings.Quality }); ok {
		return svc.PlaybackQuality()
	}
	return p.svc.Settings().Quality
}

func (p *Player) pluginValid(src Source) bool {
	if _, _, plugin := media.ParsePluginSource(src.Track.RecordingSource()); plugin {
		if svc, ok := p.svc.(interface{ PluginPreloadValid(Source) bool }); ok {
			return svc.PluginPreloadValid(src)
		}
	}
	return true
}

func (p *Player) discardPreload() {
	p.cancelMix()
	if p.preloadReady != nil {
		if p.following != "" {
			p.stream.Follow("")
			p.following = ""
		}
		p.stream.Preload("")
		p.preloadReady = nil
	}
	p.prefetched, p.prepared = "", ""
}

// CheckPreload also refreshes the active stream on a metered network change.
func (p *Player) CheckPreload() { p.do(p.checkQuality) }

func (p *Player) checkPreload() {
	if p.preloadReady == nil {
		return
	}
	next, ok := p.s.UpNext()
	if cur, has := p.s.Current(); has && !p.loaded && cur.UID == p.preloadReady.item.UID {
		// A normal Load may still be preparing the URL for the idle deck.
		next, ok = cur, true
	}
	if !ok || !p.validPreload(next) {
		p.discardPreload()
	}
}

func (p *Player) validPreload(next Item) bool {
	r := p.preloadReady
	return r != nil && r.item.UID == next.UID && r.item.Track.ID == next.Track.ID &&
		(next.Track.RecordingSource() == media.SourceFile || r.quality == p.playbackQuality()) &&
		p.pluginValid(r.src) && p.sourceEnabled(next.Track)
}

// Consume a valid plugin handle instead of resolving a second URL that
// cannot use the buffered deck. Other services still prepare as usual.
func (p *Player) takePluginPreload(next Item) (Source, bool) {
	if p.preloadReady == nil {
		return Source{}, false
	}
	if !p.validPreload(next) {
		p.discardPreload()
		return Source{}, false
	}
	src := p.preloadReady.src
	_, _, plugin := media.ParsePluginSource(next.Track.RecordingSource())
	if plugin {
		p.preloadReady = nil
		p.prefetched = ""
	}
	return src, plugin
}
