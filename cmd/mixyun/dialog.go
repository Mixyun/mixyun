package main

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/mixyun/mixyun/locales"
)

// dialogMargin is the least room a dialog leaves to each edge of the
// window.
const dialogMargin = 24

// dialogOptions tell what a dialog is. key keeps its elements, and where
// its body is scrolled, apart from another dialog's; title heads it, and
// names it to assistive technology; width is its panel's, or 0 for as
// wide as what it holds. An alert, as a question asked before an action,
// is one to assistive technology too, which reads message after the
// title; a click outside it does nothing.
type dialogOptions struct {
	key, title string
	width      float32
	alert      bool
	message    string
}

// dialogScroll is where the body of a dialog is scrolled; how tall its
// title and its actions were, as a frame before laid them out; and shown,
// whether the frame showed the dialog.
type dialogScroll struct {
	state       *ui.ScrollState
	title, foot *ui.Signal[float32]
	shown       bool
}

// dialogFrame shows a dialog's panel over the dimmed window while open is
// true, fn building what it holds. The panel is never wider or taller than
// the window less dialogMargin at each edge, and cuts what it holds there.
// Escape closes it, setting open to false, and so does a click outside
// it, but for an alert's.
func (s *shell) dialogFrame(open *ui.Signal[bool], o dialogOptions, fn func(panel ui.Element)) {
	c := ui.Current()
	k := &s.lk
	size := c.Size()
	shown := open
	if o.alert {
		// DialogBase closes on Escape or a press outside; an alert ignores
		// the press outside, so a close that did not come from Escape is
		// refused by setting the layer back while the app's open stays true.
		shown = ui.NewSignal(open.Peek())
		ui.Watch(open.Get, func(on, _ bool) {
			if shown.Peek() != on {
				shown.Set(on)
			}
		})
		ui.Watch(shown.Get, func(on, _ bool) {
			if !on && open.Peek() {
				shown.Set(true)
			}
		})
	}
	ui.DialogBase(shown, func(back, panel ui.Element) {
		back.Style(style.Background(style.RGBA(0, 0, 0, 0.4)))
		if o.width > 0 {
			panel.Style(style.Width(o.width))
		}
		radius := float32(10)
		if k.tonal {
			radius = k.radius
		}
		width := func() float32 { return max(size.Get().Width-2*dialogMargin, 0) }
		height := func() float32 { return max(size.Get().Height-2*dialogMargin, 0) }
		if s.phone.on {
			safe := c.SafeArea()
			back.Style(style.Dynamic(func() style.Attr { in := safe.Get(); return style.Padding(in.Top, in.Right, in.Bottom, in.Left) }))
			width = func() float32 { in := safe.Get(); return max(0, size.Get().Width-in.Left-in.Right-24) }
			height = func() float32 { in := safe.Get(); return max(0, size.Get().Height-in.Top-in.Bottom-24) }
			panel.Style(style.Width(width))
			radius = k.radii.card
		}
		s.frosted(panel).Style(
			style.MaxWidth(width),
			style.MaxHeight(height),
			style.Radius(radius),
			style.BorderWidth(1),
			style.BorderColor(k.border),
			style.Shadow(style.BoxShadow{X: 0, Y: 10, Blur: 30, Spread: 0, Color: style.RGBA(0, 0, 0, 0.3)}),
			style.Overflow(style.Clip),
		).Label(o.title)
		if k.fx.litomore {
			panel.Style(style.Radius(10), style.BorderWidth(2), style.BorderColor(k.text), style.Shadow(style.BoxShadow{X: 4, Y: 4, Color: k.text}))
		}
		if o.alert {
			panel.Role(ui.RoleAlertDialog).Description(o.message)
			panel.OnKey(func(ev ui.KeyEvent) bool {
				if ev.Key == ui.KeyEscape && ev.Mods == 0 {
					open.Set(false)
					return true
				}
				return false
			})
		}
		fn(panel)
	})
}

// dialog shows a dialog over the window while open is true: its title at
// the top, its actions, if any, at its foot, and its body between them.
// In a window too short for all of it, the actions stay in view and the
// body scrolls, under the title, which stays in view too unless it would
// leave the body less than a third of the room: a long title in a short
// window scrolls with the body. A hairline then parts the body from the
// title or the actions where it hides some of itself, and the body takes
// the focus with Tab, for the arrows, Page Up, Page Down, Home and End to
// scroll it. What should have the focus as the dialog opens asks for it,
// with AutoFocus: else the body could take it.
func (s *shell) dialog(open *ui.Signal[bool], o dialogOptions, body, actions func()) {
	c := ui.Current()
	k := &s.lk
	size := c.Size()
	pad := float32(32)
	if s.phone.on {
		pad = 16
	}
	s.dialogFrame(open, o, func(panel ui.Element) {
		ds := &dialogScroll{
			state: ui.NewScrollState(),
			title: ui.NewSignal(float32(0)),
			foot:  ui.NewSignal(float32(0)),
			shown: true,
		}
		s.dialogScrolls[o.key] = ds
		ui.OnCleanup(func() {
			if s.dialogScrolls[o.key] == ds {
				delete(s.dialogScrolls, o.key)
			}
		})
		sc := ds.state
		over := ui.NewMemo(func() bool { return sc.MaxY() > 0.5 })
		pinned := ui.NewMemo(func() bool {
			h := max(size.Get().Height-2*dialogMargin, 0)
			if s.phone.on {
				in := c.SafeArea().Get()
				h = max(size.Get().Height-in.Top-in.Bottom-24, 0)
			}
			return ds.title.Get()+48+ds.foot.Get() <= h*2/3
		})
		measure := func(e ui.Element, at *ui.Signal[float32]) {
			ui.Watch(func() float32 { return e.Size().Get().Height }, func(v, _ float32) {
				if v > 0 && v != at.Get() {
					at.Set(v)
				}
			})
		}
		// The title is as tall in the head as in the body, which are as wide.
		title := func() {
			size := k.titleSize()
			if s.phone.on {
				size = k.size(1.25)
			} else if k.headings != headingsLight {
				// Material's headline small: a dialog's title.
				size = k.size(1.5)
			}
			var el ui.Element
			el = ui.Text(k.sentence(o.title)).Key(o.key+"-title").Style(
				style.FontSize(size),
				style.FontWeight(style.Weight(k.titleWeight())),
				style.Font(k.display),
			)
			measure(el, ds.title)
		}
		ui.Show(pinned, func() {
			ui.Column().Style(
				style.NoShrink(true),
				style.BorderWidth(0, 0, 1, 0),
				style.BorderColor(style.Transparent),
				style.When(func() bool { return over.Get() && sc.Y() > 0.5 }, style.BorderColor(k.border)),
				style.Padding(pad, pad, 15),
			).Children(title)
		})
		// The body keeps room for the focus ring, drawn outside it, which
		// the panel would cut.
		bottom := pad
		if actions != nil {
			bottom = 0
		}
		ui.DynamicOn(over.Get, func(scrolls bool) {
			b := ui.ScrollView().Key(o.key + "-body").Style(style.Margin(0, 4, 0, 4)).TrackScroll(sc)
			if scrolls {
				b.Focusable().Label(locales.DialogMoreOf(o.title))
			}
			b.Children(func() {
				ui.Column().Style(
					style.Gap(16),
					style.Dynamic(func() style.Attr {
						if pinned.Get() {
							return style.Padding(0, pad-4, bottom)
						}
						return style.Padding(pad, pad-4, bottom)
					}),
				).Children(func() {
					ui.Show(func() bool { return !pinned.Get() }, title)
					body()
				})
			})
		})
		if actions != nil {
			var footEl ui.Element
			footEl = ui.Row().Key(o.key+"-foot").Style(
				style.NoShrink(true), style.Gap(8), style.Justify(style.End), style.Wrap(true),
				style.BorderWidth(1, 0, 0, 0),
				style.BorderColor(style.Transparent),
				style.When(func() bool { return over.Get() && sc.Y() < sc.MaxY()-0.5 }, style.BorderColor(k.border)),
				style.Padding(15, pad, pad),
			).Children(actions)
			measure(footEl, ds.foot)
		}
	})
}

// confirm asks before an action while open is true, in a dialog that is
// an alert: title, message, cancel, and ok, which has the focus as the
// dialog opens, for Enter to press it. Choosing ok runs onOK; choosing
// cancel or Escape closes the dialog, setting open to false; a click
// outside it does nothing.
func (s *shell) confirm(key string, open *ui.Signal[bool], title, message, ok string, onOK func()) {
	s.dialog(open, dialogOptions{key: key, title: title, width: 480, alert: true, message: message}, func() {
		ui.Text(message).Style(style.FontSize(s.lk.bodySize()))
	}, func() {
		s.dialogButton(key+"-cancel", locales.ShortcutsCancel(), false).OnClick(func() {
			open.Set(false)
		})
		s.dialogButton(key+"-ok", ok, true).AutoFocus().OnClick(func() {
			open.Set(false)
			if onOK != nil {
				onOK()
			}
		})
	})
}

// sweepDialogs forgets where the bodies of dialogs that are no longer shown
// were scrolled: a dialog opens again at the top of its body. Dialogs
// remove their own entry when their layer unmounts; this keeps the old
// call site harmless.
func (s *shell) sweepDialogs() {
	for key, ds := range s.dialogScrolls {
		if !ds.shown {
			delete(s.dialogScrolls, key)
		}
		ds.shown = false
	}
}
