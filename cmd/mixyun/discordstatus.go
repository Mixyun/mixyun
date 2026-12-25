package main

import (
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/discord"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// What the Discord status shows is chosen under Show what plays on Discord
// (#352): a preview of the status as Discord's card has it, its two lines,
// and switches for the cover, the service's badge, the time left, a
// button that opens the track, and keeping it while paused.

func init() { addSettings(desktopRows, 5, (*shell).discordStatusRows) }

// The keys of the inputs of the status's lines, whose drafts the preview
// shows as they are typed.
const (
	discordFirstLineKey  = "discord-first-line"
	discordSecondLineKey = "discord-second-line"
)

// discordStatusRows choose what the Discord status shows, while it shows.
func (s *shell) discordStatusRows() {
	if !s.set.DiscordPresence {
		return
	}
	live := ui.NewSignal(s.discordLook())
	s.found(locales.DiscordPreview(), discordPreviewWords, func() {
		ui.Dynamic(func() { s.discordPreview(live.Get()) })
	})
	s.discordLineRow(live, discordFirstLineKey, locales.DiscordFirstLine(), &s.set.DiscordFirstLine, settings.DefaultDiscordFirstLine, func(d settings.Desktop) string { return d.DiscordFirstLine }, func(d *settings.Desktop, v string) { d.DiscordFirstLine = v })
	s.discordLineRow(live, discordSecondLineKey, locales.DiscordSecondLine(), &s.set.DiscordSecondLine, settings.DefaultDiscordSecondLine, func(d settings.Desktop) string { return d.DiscordSecondLine }, func(d *settings.Desktop, v string) { d.DiscordSecondLine = v })
	toggle := func(key, title, label, description string, v *bool, set func(*settings.Desktop, bool)) {
		s.row(title, description, func() {
			on := ui.NewSignal(*v)
			s.pointerKeys(ui.Switch(on, label)).OnChange(func() {
				value := on.Peek()
				*v = value
				setDiscordDesktop(live, func(d *settings.Desktop) { set(d, value) })
				s.save()
			})
		}, "discord status rich presence")
	}
	toggle("discord-cover", locales.DiscordCover(), locales.DiscordCoverLabel(), locales.DiscordCoverDescription(), &s.set.DiscordCover, func(d *settings.Desktop, v bool) { d.DiscordCover = v })
	toggle("discord-badge", locales.DiscordServiceBadge(), locales.DiscordServiceBadgeLabel(), locales.DiscordServiceBadgeDescription(), &s.set.DiscordServiceBadge, func(d *settings.Desktop, v bool) { d.DiscordServiceBadge = v })
	toggle("discord-time", locales.DiscordTimeLeft(), locales.DiscordTimeLeftLabel(), locales.DiscordTimeLeftDescription(), &s.set.DiscordTimeLeft, func(d *settings.Desktop, v bool) { d.DiscordTimeLeft = v })
	toggle("discord-listen", locales.DiscordListenButton(), locales.DiscordListenButtonLabel(), locales.DiscordListenButtonDescription(), &s.set.DiscordListenButton, func(d *settings.Desktop, v bool) { d.DiscordListenButton = v })
	toggle("discord-paused", locales.DiscordKeepWhilePaused(), locales.DiscordKeepWhilePausedLabel(), locales.DiscordKeepWhilePausedDescription(), &s.set.DiscordKeepWhilePaused, func(d *settings.Desktop, v bool) { d.DiscordKeepWhilePaused = v })
}

// discordPreviewWords find the preview in the search of the settings.
const discordPreviewWords = "What your Discord profile shows of what plays, as you choose it below. discord status rich presence card"

// discordLook is the settings of the Discord status, with the lines as
// they are typed.
func (s *shell) discordLook() settings.Desktop {
	d := s.set.Desktop
	if dr := s.drafts[discordFirstLineKey]; dr != nil && dr.focused {
		d.DiscordFirstLine = dr.text
	}
	if dr := s.drafts[discordSecondLineKey]; dr != nil && dr.focused {
		d.DiscordSecondLine = dr.text
	}
	return d
}

// discordLineRow is the row of a line of the status: a template, which
// tells the placeholders, and those typed that aren't any.
func (s *shell) discordLineRow(live *ui.Signal[settings.Desktop], key, title string, line *string, def string, get func(settings.Desktop) string, set func(*settings.Desktop, string)) {
	k := &s.lk
	text := *line
	if dr := s.drafts[key]; dr != nil && dr.focused {
		text = dr.text
	}
	describe := func() {
		ui.Text(locales.DiscordPlaceholdersLabel())
		for i, name := range app.DiscordPlaceholders {
			if i > 0 {
				ui.Text(", ")
			}
			ui.Text("{" + name + "}").Style(style.TextColor(k.text))
		}
		ui.Text(locales.DiscordPlaceholdersEmpty())
		ui.Show(func() bool { return len(app.UnknownDiscordPlaceholders(get(live.Get()))) > 0 }, func() {
			ui.Text(func() string {
				unknown := app.UnknownDiscordPlaceholders(get(live.Get()))
				if len(unknown) == 0 {
					return ""
				}
				return " " + discordUnknownNote(unknown)
			}).Style(style.TextColor(k.danger))
		})
	}
	lineSig := ui.NewSignal(text)
	saved := *line
	commit := func() {
		v := strings.TrimSpace(lineSig.Peek())
		lineSig.Set(v)
		if v == saved {
			return
		}
		saved = v
		*line = v
		setDiscordDesktop(live, func(d *settings.Desktop) { set(d, v) })
		s.save()
	}
	reset := func() {
		*line = def
		saved = def
		lineSig.Set(def)
		delete(s.drafts, key)
		setDiscordDesktop(live, func(d *settings.Desktop) { set(d, def) })
		s.save()
	}
	s.rowWith(title, describe, func() {
		ui.Show(func() bool { return get(live.Get()) != def }, func() {
			s.linkOf(k.sentence(locales.DiscordLineReset()), "").Key(key + "-reset").Style(style.FontSize(k.smallSize())).OnClick(reset)
		})
		ui.TextInput(lineSig).MaxLength(settings.DiscordLineMax).Placeholder(locales.DiscordLinePlaceholder()).OnChange(func() {
			v := lineSig.Peek()
			setDiscordDesktop(live, func(d *settings.Desktop) { set(d, v) })
		}).OnSubmit(commit).OnFocus(func(in bool) {
			if !in {
				commit()
			}
		}).Key(key).Style(style.Width(260)).Label(locales.DiscordLineLabel(title))
	}, "discord status rich presence template placeholders title artist album service")
}

// setDiscordDesktop edits the preview's settings copy without rebuilding
// the whole signal value in each handler.
func setDiscordDesktop(live *ui.Signal[settings.Desktop], fn func(*settings.Desktop)) {
	live.Update(func(d settings.Desktop) settings.Desktop {
		fn(&d)
		return d
	})
}

// discordUnknownNote tells that names in braces are no placeholders.
func discordUnknownNote(names []string) string {
	braced := make([]string, len(names))
	for i, n := range names {
		braced[i] = "{" + n + "}"
	}
	return locales.DiscordUnknownNote(len(names), strings.Join(braced, ", "))
}

// discordSample is the track the preview shows while nothing plays.
func discordSample() media.Track {
	return media.Track{ID: "sp:sample", Source: media.SourceSpotify, Title: locales.DiscordSampleTitle(),
		Artists: []media.Ref{{Name: locales.DiscordSampleArtist()}}, Album: &media.Ref{Name: locales.DiscordSampleAlbum()}, DurationMs: 214000}
}

// discordPreview shows what Discord shows of what plays, as d chooses, as
// a card of Discord's: the application's name, the cover with its badge,
// the two lines, the time, and the button. While nothing plays, it shows
// a song of the sample's; while a track is paused that the status doesn't
// keep, it shows it as it will once it plays again.
func (s *shell) discordPreview(d settings.Desktop) {
	k := &s.lk
	np, note := s.discordNowPlaying()
	now := time.Now()
	a := app.DiscordActivity(d, np, now)
	if a == nil {
		note = locales.DiscordPreviewPausedNote()
		np.Playing = true
		a = app.DiscordActivity(d, np, now)
	}
	if a == nil {
		return
	}
	name := "Mixyun"
	if d.DiscordAppID != "" {
		name = locales.DiscordYourApplication()
	}
	ui.Column().Style(style.Gap(10), style.Padding(16, 0)).Children(func() {
		// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(locales.DiscordPreview()).Style(style.FontSize(k.bodySize()))
		// TODO(mygo 1.0): .Background(k.surface2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Radius(k.radius) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		card := ui.Column().Key("discord-preview").Style(style.Gap(12), style.Padding(16), style.Width(360), style.MaxWidth(360), style.Shrink(1), style.Background(k.surface2), style.Radius(k.radius)).Label(locales.DiscordPreviewCardLabel())
		card.Children(func() {
			// TODO(mygo 1.0): .FontSize(k.captionSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(locales.DiscordListeningTo(name)).Style(style.FontSize(k.captionSize()), style.FontWeight(600), style.TextColor(k.muted))
			ui.Row().Style(style.Gap(12), style.Align(style.Center)).Children(func() {
				if a.LargeImage != "" {
					s.discordPicture(a)
				}
				ui.Column().Style(style.Gap(3), style.Grow(1), style.MinWidth(0)).Children(func() {
					// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					if a.Details != "" {
						// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(a.Details).Style(style.FontSize(k.bodySize()), style.FontWeight(600), style.SingleLine(true))
					}
					// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					if a.State != "" {
						// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(a.State).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.SingleLine(true))
					}
					s.discordTimes(a, now)
				})
			})
			// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			for i, b := range a.Buttons {
				// TODO(mygo 1.0): .Radius(k.radiusSm) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Background(k.surface3) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Key("discord-button-"+count(i)).Style(style.Width(style.Fill), style.Padding(8, 12), style.Radius(k.radiusSm), style.Background(k.surface3)).Tooltip(b.URL).Children(func() {
					// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(b.Label).Style(style.FontSize(k.smallSize()), style.TextAlign(style.Center), style.Width(style.Fill))
				})
			}
		})
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if note != "" {
			// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(note).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.MaxWidth(520))
		}
	})
}

// discordNowPlaying is what plays, as the app tells Discord of it, or the
// sample while nothing does, with a note that says so.
func (s *shell) discordNowPlaying() (app.NowPlaying, string) {
	cur, ok := s.st.Current()
	if !ok {
		t := discordSample()
		return app.NowPlaying{Track: &t, Playing: true, PositionMs: 72000},
			locales.DiscordNothingPlays()
	}
	t := cur.Track
	return app.NowPlaying{Track: &t, Playing: s.st.Playing, Loading: s.st.Loading,
		PositionMs: int(s.st.Position / time.Millisecond), DurationMs: int(s.st.Duration / time.Millisecond),
		Live: s.st.Live, Speed: s.st.Speed}, ""
}

// discordPicture is the activity's picture, the cover or a badge, with
// the badge at its corner; each tells its text as it is hovered, as on
// Discord.
func (s *shell) discordPicture(a *discord.Activity) {
	k := &s.lk
	const size, small = 72, 26
	frame := ui.Box().Key("discord-picture").Style(style.Width(size+6), style.Height(size+6), style.NoShrink(true))
	frame.Children(func() {
		// TODO(mygo 1.0): .Radius(k.radiusSm) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Background(k.surface3) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		pic := ui.Box().Key("discord-cover").Style(style.Width(size), style.Height(size), style.Radius(k.radiusSm), style.Overflow(style.Clip), style.Background(k.surface3))
		if a.LargeText != "" {
			pic.Tooltip(a.LargeText)
		}
		pic.Children(func() {
			if badge := app.DiscordBadge(a.LargeImage); badge != "" {
				discordBadgeBox("discord-large-badge", badge, a.LargeText, size, false)
				return
			}
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if b := s.art.get(a.LargeImage, s.artPixels(size)); b != nil {
				ui.Image(b).Fit(ui.Cover).Style(style.Width(size), style.Height(size))
			}
		})
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if badge := app.DiscordBadge(a.SmallImage); badge != "" {
			// A ring of the card's colour parts the badge from the cover.
			// TODO(mygo 1.0): .Background(k.surface2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ring := ui.Box().Key("discord-small").Style(style.Position(style.Absolute), style.Right(0), style.Bottom(0), style.Width(small+4), style.Height(small+4), style.Radius((small+4)/2), style.Background(k.surface2), style.Padding(2))
			if a.SmallText != "" {
				ring.Tooltip(a.SmallText)
			}
			ring.Children(func() { discordBadgeBox("discord-small-badge", badge, a.SmallText, small, true) })
		}
	})
}

// The colours of the badges, as tools/discordbadges draws them.
var (
	discordBadgeGround = style.RGB(0x30, 0x30, 0x30)
	discordBadgeInks   = map[string]style.Color{
		app.BadgeSpotify: style.RGB(0x1e, 0xd7, 0x60), app.BadgeYouTube: style.RGB(0xff, 0x40, 0x40),
		app.BadgeComputer: style.RGB(0xff, 0xff, 0xff), app.BadgePaused: style.RGB(0xff, 0xff, 0xff),
	}
)

// discordBadgeBox draws the badge name at size, round as Discord shows a
// small image, labelled with its text.
func discordBadgeBox(key, name, label string, size float32, round bool) {
	radius := float32(0)
	if round {
		radius = size / 2
	}
	ui.Box().Key(key).Style(style.Width(size), style.Height(size)).Label(label).Draw(func(p *ui.Painter, r ui.Rect) {
		p.Fill(r, discordBadgeGround, radius)
		ink := discordBadgeInks[name]
		at := func(x0, y0, x1, y1 float32) ui.Rect {
			return ui.Rect{X: r.X + x0*r.W, Y: r.Y + y0*r.H, W: (x1 - x0) * r.W, H: (y1 - y0) * r.H}
		}
		switch name {
		case app.BadgeSpotify:
			p.Fill(at(0.25, 0.25, 0.75, 0.75), ink, r.W/4)
		case app.BadgeYouTube:
			p.Fill(at(0.29, 0.29, 0.71, 0.71), ink, 0)
		case app.BadgeComputer:
			var ring ui.Path
			ring.Circle(r.X+r.W/2, r.Y+r.H/2, 0.235*r.W)
			p.StrokePath(&ring, 0.09*r.W, ink)
			p.Fill(at(0.44, 0.44, 0.56, 0.56), ink, 0.06*r.W)
		case app.BadgePaused:
			p.Fill(at(0.35, 0.29, 0.45, 0.71), ink, 0)
			p.Fill(at(0.55, 0.29, 0.65, 0.71), ink, 0)
		}
	})
}

// discordTimes is the time of the activity at now, as Discord shows it:
// the time played, a bar and the length, or how long it played, of a
// track of no end; nothing without a start.
func (s *shell) discordTimes(a *discord.Activity, now time.Time) {
	k := &s.lk
	if a.Start.IsZero() {
		return
	}
	played := now.Sub(a.Start)
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if a.End.IsZero() {
		// TODO(mygo 1.0): .FontSize(k.captionSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(locales.DiscordElapsed(clock(played))).Style(style.FontSize(k.captionSize()), style.TextColor(k.muted), style.FontFeatures("tnum"))
		return
	}
	length := a.End.Sub(a.Start)
	f := float32(0)
	if length > 0 {
		f = float32(max(0, min(1, played.Seconds()/length.Seconds())))
	}
	// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
	ui.Row().Style(style.Gap(8), style.Align(style.Center), style.Margin(4, 0, 0)).Children(func() {
		// TODO(mygo 1.0): .FontSize(k.captionSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(clock(played)).Style(style.FontSize(k.captionSize()), style.TextColor(k.muted), style.FontFeatures("tnum"))
		ui.Box().Style(style.Grow(1), style.Height(4)).Label(locales.DiscordTimeBarLabel()).Draw(func(p *ui.Painter, r ui.Rect) {
			p.Fill(r, k.border, r.H/2)
			p.Fill(ui.Rect{X: r.X, Y: r.Y, W: r.W * f, H: r.H}, k.text, r.H/2)
		})
		// TODO(mygo 1.0): .FontSize(k.captionSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(clockLength(length)).Style(style.FontSize(k.captionSize()), style.TextColor(k.muted), style.FontFeatures("tnum"))
	})
}
