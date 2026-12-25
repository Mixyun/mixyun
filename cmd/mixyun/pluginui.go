package main

import (
	"context"
	"io/fs"
	"sync"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/addons"
	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/plugins"
	"github.com/fzn0x/mixmusic/internal/pluginsources"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
	"github.com/fzn0x/mixmusic/lyrics"
)

// hosts are the plugin hosts of the apps, one each: plugins run as long as
// MixMusic does, whatever windows come and go.
var hosts struct {
	sync.Mutex
	m map[*app.App]*plugins.Host
}

// pluginHost is the host of a's plugins, which play through p.
func pluginHost(a *app.App, p *player.Player) *plugins.Host {
	hosts.Lock()
	defer hosts.Unlock()
	if hosts.m == nil {
		hosts.m = map[*app.App]*plugins.Host{}
	}
	h := hosts.m[a]
	if h == nil {
		h = newAppPluginHost(a, p)
		hosts.m[a] = h
		// The plugins stop as MixMusic quits, so that their stop functions
		// run, before the player keeps the queue and the volume. Close
		// waits for them a few seconds at most.
		a.OnFlush(h.Close)
	}
	return h
}

func newAppPluginHost(a *app.App, p *player.Player) *plugins.Host {
	return plugins.NewHost(appPluginEnv{a}, p)
}

type appPluginEnv struct{ a *app.App }

func (e appPluginEnv) PluginSources() *pluginsources.Registry { return e.a.PluginSources() }
func (e appPluginEnv) AddonFiles(kind addons.Kind, id string) (fs.FS, error) {
	return e.a.AddonFiles(kind, id)
}
func (e appPluginEnv) Version() string                { return e.a.Services().System.Info().Version }
func (e appPluginEnv) Preferences() settings.Settings { return e.a.Services().Preferences.Get() }
func (e appPluginEnv) Storage(pluginID string) (map[string]string, error) {
	return e.a.Services().Addons.Storage(pluginID)
}
func (e appPluginEnv) StorageSet(pluginID, key, value string) error {
	return e.a.Services().Addons.StorageSet(pluginID, key, value)
}
func (e appPluginEnv) StorageDelete(pluginID, key string) error {
	return e.a.Services().Addons.StorageDelete(pluginID, key)
}
func (e appPluginEnv) RegisterLyricsProvider(id, name string, query func(context.Context, media.Track, lyrics.Query) (lyrics.Lyrics, error)) func() {
	return e.a.RegisterLyricsProvider(app.LyricsProvider{ID: id, Name: name, Query: query})
}
func (e appPluginEnv) SearchBuiltin(ctx context.Context, query string) (any, error) {
	return e.a.Services().Catalog.SearchBuiltin(ctx, query)
}
func (e appPluginEnv) Album(ctx context.Context, id string) (any, error) {
	return e.a.Services().Catalog.Album(ctx, id)
}
func (e appPluginEnv) Artist(ctx context.Context, id string) (any, error) {
	return e.a.Services().Catalog.Artist(ctx, id)
}
func (e appPluginEnv) Playlist(ctx context.Context, id string) (any, error) {
	return e.a.Services().Catalog.Playlist(ctx, id)
}
func (e appPluginEnv) Radio(ctx context.Context, track media.Track) (any, error) {
	return e.a.Services().Catalog.Radio(ctx, track)
}
func (e appPluginEnv) Lyrics(ctx context.Context, track media.Track, nativeOnly bool) (any, error) {
	if nativeOnly {
		ctx = app.WithNativeOnlyLyrics(ctx)
	}
	return e.a.Services().Catalog.LyricsMoved(ctx, track)
}
func (e appPluginEnv) IsLiked(id string) bool { return e.a.IsLiked(id) }
func (e appPluginEnv) SetLiked(ctx context.Context, track media.Track, liked bool) error {
	return e.a.Services().Collection.SetLiked(ctx, track, liked)
}
func (e appPluginEnv) IsDisliked(id string) bool { return e.a.IsDisliked(id) }
func (e appPluginEnv) SetDisliked(ctx context.Context, track media.Track, disliked bool) error {
	return e.a.Services().Collection.SetDisliked(ctx, track, disliked)
}
func (e appPluginEnv) Mixes() []media.Playlist { return e.a.Services().Collection.Playlists() }
func (e appPluginEnv) CreateMix(title string, tracks []media.Track) (media.Playlist, error) {
	return e.a.Services().Collection.CreatePlaylist(title, "", tracks)
}
func (e appPluginEnv) Notify(title, body string) error {
	return e.a.Services().System.Notify(title, body)
}
func (e appPluginEnv) OpenExternal(url string) error { return e.a.Services().System.OpenExternal(url) }
func (e appPluginEnv) NativeAnalyser(decibels, waveform bool) plugins.AnalyserData {
	d := e.a.Services().Player.NativeAnalyser(decibels, waveform)
	return plugins.AnalyserData{Bytes: d.Bytes, Decibels: d.Decibels, Waveform: d.Waveform}
}

// pluginUI is the main window, as the plugins show through it.
type pluginUI struct{ s *shell }

func (u pluginUI) Toast(message, tone string) {
	u.s.update(func() {
		n := notice(message)
		n.Error = tone == "error"
		u.s.notes = append(u.s.notes, n)
	})
}

func (u pluginUI) Navigate(path string) { u.s.update(func() { u.s.open(path) }) }

func (u pluginUI) Changed() {
	if u.s.win != nil {
		u.s.win.Invalidate()
	}
}

// usePlugins has the main window show the plugins of its app, until it
// closes.
func (s *shell) usePlugins() {
	s.plugins = pluginHost(s.a, s.p)
	s.plugins.SetUI(pluginUI{s})
	s.restyle()
	s.syncPlugins()
	s.stop = append(s.stop, func() {
		s.plugins.SetUI(nil)
		for v := range s.mountedViews {
			v.Unmount()
		}
		clear(s.mountedViews)
	})
}

// syncPlugins runs the plugins the settings enable.
func (s *shell) syncPlugins() { s.plugins.Sync(s.set.EnabledPlugins, s.inv.Plugins) }

// svgOf is the icon of an SVG a plugin gave, or a puzzle piece.
func (s *shell) svgOf(svg string) *ui.SVG {
	if svg == "" {
		return icon("puzzle")
	}
	if cached, ok := s.svgs[svg]; ok {
		return cached
	}
	parsed, err := ui.ParseSVG([]byte(svg))
	if err != nil {
		parsed = icon("puzzle")
	}
	s.svgs[svg] = parsed
	return parsed
}

// pluginTheme is the look, as plugins draw in it.
func pluginTheme(k *look) plugins.Theme {
	t := plugins.Theme{Accent: hexColor(k.accent), AccentText: hexColor(k.accentText), Text: hexColor(k.text),
		Muted: hexColor(k.muted), Background: hexColor(k.bg), Surface: hexColor(k.surface.Over(k.bg)), TileText: hexColor(k.tileText), Dark: k.dark}
	for i := range t.Tiles {
		t.Tiles[i] = hexColor(k.tile(i))
	}
	return t
}

// showView mounts a view of a plugin the window shows, which the end of
// the frame unmounts unless it shows still.
func (s *shell) showView(v *plugins.View) {
	if !s.mountedViews[v] {
		v.Mount()
		s.mountedViews[v] = true
	}
	s.seenViews[v] = true
}

// sweepViews unmounts the views of plugins the frame no longer showed.
func (s *shell) sweepViews() {
	for v := range s.mountedViews {
		if !s.seenViews[v] {
			v.Unmount()
			delete(s.mountedViews, v)
		}
	}
	clear(s.seenViews)
}

// pluginPage is a page a plugin adds, at path.
func (s *shell) pluginPage(path string) {
	page := s.plugins.Page(path)
	if page == nil {
		s.lost(locales.PluginUILost())
		return
	}
	s.pageScroll(func() {
		s.pageHeader(page.Title, nil, nil)
		s.pluginView("plugin-page", page.View)
	})
}

// pluginWidgets are the widgets plugins add to the now playing page.
func (s *shell) pluginWidgets() {
	// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	for _, w := range s.plugins.Widgets() {
		ui.Column().Key("widget-" + w.ID).Children(func() {
			s.sectionTitle(w.Title)
			s.pluginView("widget-"+w.ID, w.View)
		})
	}
}

// pluginView shows a view of a plugin: the elements it set last, in the
// interface's own styles, which follow the theme.
func (s *shell) pluginView(key string, v *plugins.View) {
	s.showView(v)
	nodes := v.Nodes()
	ui.Column().Style(style.Gap(16), style.Align(style.Start)).Children(func() {
		for i, n := range nodes {
			s.pluginNode(key+"-"+count(i), v, n)
		}
	})
}

func (s *shell) pluginNode(key string, v *plugins.View, n plugins.Node) {
	k := &s.lk
	children := func(nodes []plugins.Node) {
		for i, child := range nodes {
			s.pluginNode(key+"-"+count(i), v, child)
		}
	}
	gap := func(fallback float32) float32 {
		if n.Gap > 0 {
			return n.Gap
		}
		return fallback
	}
	switch n.Kind {
	case "text":
		// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		t := ui.Text(n.Text).Style(style.FontSize(k.bodySize()), style.MaxWidth(720))
		switch n.Size {
		case "small":
			// TODO(mygo 1.0): .FontSize is an attribute now: put s.FontSize(…) in the element's Style, given a signal or a function of the state
			t.FontSize(k.smallSize())
		case "subtitle":
			// TODO(mygo 1.0): .FontWeight is an attribute now: put s.FontWeight(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .FontSize is an attribute now: put s.FontSize(…) in the element's Style, given a signal or a function of the state
			t.FontSize(k.subtitleSize()).FontWeight(k.leadWeight())
		case "title":
			// TODO(mygo 1.0): .Font is an attribute now: put s.Font(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .FontWeight is an attribute now: put s.FontWeight(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .FontSize is an attribute now: put s.FontSize(…) in the element's Style, given a signal or a function of the state
			t.FontSize(k.titleSize()).FontWeight(k.displayWeight()).Font(k.display)
		}
		switch n.Tone {
		case "muted":
			// TODO(mygo 1.0): .TextColor is an attribute now: put s.TextColor(…) in the element's Style, given a signal or a function of the state
			t.TextColor(k.muted)
		case "accent":
			// TODO(mygo 1.0): .TextColor is an attribute now: put s.TextColor(…) in the element's Style, given a signal or a function of the state
			t.TextColor(k.accent)
		case "danger":
			// TODO(mygo 1.0): .TextColor is an attribute now: put s.TextColor(…) in the element's Style, given a signal or a function of the state
			t.TextColor(k.danger)
		}
	case "heading":
		ui.Column().Style(style.AlignSelf(style.Stretch)).Children(func() { s.sectionTitle(n.Text) })
	case "button":
		// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
		if s.button(key, n.Text, n.Primary).Clicked() && n.Handler != 0 {
			v.Click(n.Handler)
		}
	case "link":
		if s.link(key, n.Text) {
			if n.Path != "" {
				s.open(n.Path)
			} else if n.Handler != 0 {
				v.Click(n.Handler)
			}
		}
	case "tiles":
		ui.Row().Style(style.Wrap(true), style.Gap(10)).Children(func() { children(n.Children) })
	case "tile":
		s.pluginTile(key, v, n)
	case "row":
		// TODO(mygo 1.0): .Gap(gap(8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(style.Wrap(true), style.Gap(gap(8)), style.Align(style.Center)).Children(func() { children(n.Children) })
	case "column":
		// TODO(mygo 1.0): .Gap(gap(12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Style(style.Gap(gap(12))).Children(func() { children(n.Children) })
	case "canvas":
		s.pluginCanvas(key, v, n)
	case "image":
		size := n.Width
		if size == 0 {
			size = 160
		}
		// TODO(mygo 1.0): .Size(size) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Radius(k.radiusSm) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Background(k.surface3) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		frame := ui.Box().Key(key).Style(style.Width(size), style.Height(size), style.NoShrink(true), style.Radius(k.radiusSm), style.Overflow(style.Clip), style.Background(k.surface3))
		if n.Round {
			// TODO(mygo 1.0): .Radius is an attribute now: put s.Radius(…) in the element's Style, given a signal or a function of the state
			frame.Radius(size / 2)
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if b := s.art.get(n.URL, s.artPixels(size)); b != nil {
			frame.Children(func() {
				// TODO(mygo 1.0): .Size(size) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Image(b).Fit(ui.Cover).Style(style.Width(size), style.Height(size))
			})
		}
	case "spacer":
		// TODO(mygo 1.0): .Height(n.Height) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(style.Height(n.Height), style.Width(1))
	case "toggle":
		// The plugin holds what it shows: a toggle shows the state the
		// plugin set last, which its onChange sets again.
		on := n.On
		ui.Row().Style(style.Gap(12), style.Align(style.Center)).Children(func() {
			// TODO(mygo 1.0): switchOf no longer takes a context: give the key to the element it makes with .Key
			// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
			if s.switchOf(&on).Label(n.Text).Changed() && n.Handler != 0 {
				v.Toggle(n.Handler, on)
			}
			// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(n.Text).Style(style.FontSize(k.bodySize()))
		})
	case "input":
		draft, ok := s.pluginInputs[key]
		if !ok {
			draft = new(string)
			*draft = n.Value
			s.pluginInputs[key] = draft
		}
		in := ui.TextInput(draft).Placeholder(n.Text).Key(key).Style(style.Width(320)).Label(n.Text)
		// TODO(mygo 1.0): Submitted() is gone: run the code in .OnSubmit(func() { … })
		if in.Submitted() && n.Handler != 0 {
			v.Submit(n.Handler, *draft)
		}
	}
}

// pluginTile is a tile of a plugin: a block of one of the theme's four
// colours, with a title, which does what the plugin says when clicked.
func (s *shell) pluginTile(key string, v *plugins.View, n plugins.Node) {
	k := &s.lk
	tone := 0
	if len(n.Tone) == 1 && n.Tone[0] >= '1' && n.Tone[0] <= '4' {
		tone = int(n.Tone[0] - '1')
	}
	// TODO(mygo 1.0): buttonBase no longer takes a context: give the key to the element it makes with .Key
	// TODO(mygo 1.0): .Background(k.tile(tone)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Radius(k.radius) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	t := s.buttonBase().Style(style.Width(172), style.Height(120), style.Padding(16), style.Direction(style.Vertical), style.Align(style.Start), style.Justify(style.SpaceBetween), style.Background(k.tile(tone)), style.Radius(k.radius), style.Cursor(style.CursorPointer), style.Overflow(style.Clip)).Label(n.Text)
	// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
	if t.Pressed() {
		// TODO(mygo 1.0): transforms are attributes in 1.0 (s.X, s.Y, s.Scale, s.Rotate…, or s.Pose(s.Transform{…})), animated with ui.Animate(…); ui.Transforms([]s.Transform{…}) composes them in the order given, as the calls did
		t.Scale(0.97, 0.97)
	}
	// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
	if t.Clicked() && n.Handler != 0 {
		v.Click(n.Handler)
	}
	t.Children(func() {
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if texture, ink := k.fx.texture, k.tileText; texture != "" {
			ui.Box().Style(style.Position(style.Absolute), style.Top(0), style.Right(0), style.Bottom(0), style.Left(0)).PassThrough(true).
				Draw(func(p *ui.Painter, r ui.Rect) { paintTexture(p, r, texture, ink) })
		}
		// TODO(mygo 1.0): .FontSize(k.size(1.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .FontWeight(k.titleWeight()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontWeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Font(k.display) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Font(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(k.tileText) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(n.Text).Style(style.FontSize(k.size(1.5)), style.FontWeight(style.Weight(k.titleWeight())), style.Font(k.display), style.TextColor(k.tileText), style.LineHeight(0.95))
		if n.Caption != "" {
			// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(k.tileText) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(n.Caption).Style(style.FontSize(k.smallSize()), style.TextColor(k.tileText), style.MaxLines(2))
		}
	})
}

// pluginCanvas is a canvas a plugin draws on: it paints the frame the
// plugin drew last, and asks for another at every frame while it
// animates, unless the computer asks for less motion, or else when its
// size changes.
func (s *shell) pluginCanvas(key string, v *plugins.View, n plugins.Node) {
	c := ui.Current()
	cv := v.Canvas(n.Canvas)
	// TODO(mygo 1.0): .Height(n.Height) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	box := ui.Box().Key(key).Style(style.Height(n.Height), style.Width(style.Fill)).Label(locales.PluginUIDrawing())
	if n.Width > 0 {
		// TODO(mygo 1.0): .MaxWidth is an attribute now: put s.MaxWidth(…) in the element's Style, given a signal or a function of the state
		box.MaxWidth(n.Width)
	}
	animate := n.Animate && !c.Preferences().ReduceMotion
	box.Draw(func(p *ui.Painter, r ui.Rect) {
		if cv == nil {
			return
		}
		size := [2]float32{r.W, r.H}
		if animate || s.canvasSizes[cv] != size {
			s.canvasSizes[cv] = size
			cv.Request(r.W, r.H)
		}
		if animate {
			p.AnimationFrame()
		}
		p.Clip(r, 0, func() {
			for _, op := range cv.Frame() {
				s.paintOp(p, r, op)
			}
		})
	})
}

// paintOp paints what a plugin's canvas drew, at r.
func (s *shell) paintOp(p *ui.Painter, r ui.Rect, op plugins.Op) {
	ink, ok := s.cssColors[op.Color]
	if !ok {
		parsed, valid := parseColor(op.Color)
		if !valid {
			parsed, _ = parseColor("#000")
		}
		ink = col(parsed)
		s.cssColors[op.Color] = ink
	}
	if op.Alpha < 1 {
		ink = ink.Alpha(op.Alpha)
	}
	var path ui.Path
	for _, sp := range op.Path {
		pts := sp.Points
		if len(pts) < 2 {
			continue
		}
		path.MoveTo(r.X+pts[0], r.Y+pts[1])
		for i := 2; i+1 < len(pts); i += 2 {
			path.LineTo(r.X+pts[i], r.Y+pts[i+1])
		}
		if sp.Closed {
			path.Close()
		}
	}
	if op.Fill {
		p.FillPath(&path, ink)
	} else {
		p.StrokePath(&path, op.Width, ink)
	}
}
