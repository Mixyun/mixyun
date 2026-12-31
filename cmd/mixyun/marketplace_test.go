package main

import (
	"testing"

	"github.com/mixyun/mixyun/internal/addons"
	"github.com/mixyun/mixyun/internal/app"
	"github.com/mixyun/mixyun/locales"
)

func TestThemeCards(t *testing.T) {
	s := newTestShell(t)
	s.loads["registry"] = &loaded[addons.Registry]{done: true, err: app.ErrMarketplaceOff}
	tt := testerOf(t, s, 1280, 1600)
	show(s, tt, "/settings/appearance")
	if tt.HasText("Aurora") || len(s.cardLooks) != 0 {
		t.Fatal("Appearance still builds the theme grid")
	}
	click(t, s, tt, locales.AppearanceThemeMarketplace())
	if s.router.Path() != "/marketplace/themes" || !tt.HasText(locales.MarketplaceOff()) || !tt.HasText("built in") {
		t.Fatalf("offline theme marketplace: %q", tt.Texts())
	}
	click(t, s, tt, "Aurora")
	if got := s.svc.Preferences.Get().ActiveTheme(s.lk.systemDark); got != "aurora" {
		t.Errorf("offline selection saved %q, want aurora", got)
	}
	if card, ok := tt.AccessNamed("Aurora"); !ok || !card.Selected {
		t.Error("the chosen theme should be marked as selected")
	}
}

func TestMarketplaceThemeDuplicates(t *testing.T) {
	s := newTestShell(t)
	s.inv.Themes = []addons.Theme{{ID: "mix", Builtin: true}, {ID: "local"}, {ID: "installed"}}
	local, community := s.marketThemes(addons.Registry{Themes: []addons.Entry{
		{ID: "mix"}, {ID: "installed"}, {ID: "new"}, {ID: "new"},
	}})
	if len(local) != 2 || local[0].ID != "mix" || local[1].ID != "local" {
		t.Errorf("local cards: %v", local)
	}
	if len(community) != 2 || community[0].ID != "installed" || community[1].ID != "new" {
		t.Errorf("registry cards: %v", community)
	}
}

// TestThemeCardLooks makes each theme card's look once, not in every
// frame, until the themes installed change.
func TestThemeCardLooks(t *testing.T) {
	s := newTestShell(t)
	s.loads["registry"] = &loaded[addons.Registry]{done: true}
	tt := testerOf(t, s, 1280, 1600)
	show(s, tt, "/marketplace/themes")
	if len(s.cardLooks) != len(s.inv.Themes) || len(s.cardLooks) == 0 {
		t.Fatalf("%d looks of cards for %d themes", len(s.cardLooks), len(s.inv.Themes))
	}
	first := s.cardLook("aurora")
	tt.Frame()
	if s.cardLook("aurora") != first {
		t.Error("a frame made the card's look again")
	}
	if first.bg == s.cardLook("daylight").bg {
		t.Error("two themes' cards have one ground")
	}
	s.refresh()
	if s.cardLook("aurora") == first {
		t.Error("the themes read again kept the card's look")
	}
}

// TestUseThemeFollowingSystem uses a theme from its card in the
// marketplace while the themes follow the computer's appearance: it
// becomes the theme of the appearance the computer is in, which shows it,
// and the card stops offering it. Theme, which the themes don't show then,
// already names it, as when it was used before the user followed the
// system: the card offers it all the same (#174).
func TestUseThemeFollowingSystem(t *testing.T) {
	for _, dark := range []bool{true, false} {
		name := "light"
		if dark {
			name = "dark"
		}
		t.Run(name, func(t *testing.T) {
			was := isDark
			isDark = func() bool { return dark }
			t.Cleanup(func() { isDark = was })
			s := newTestShell(t)
			st := s.svc.Preferences.Get()
			st.FollowSystem, st.Theme, st.DarkTheme, st.LightTheme = true, "aurora", "midnight", "daylight"
			if _, err := s.svc.Preferences.Set(st); err != nil {
				t.Fatal(err)
			}
			s.refresh()
			// Simulate an installed community theme with a registry card.
			for i, theme := range s.inv.Themes {
				if theme.ID == "aurora" {
					s.inv.Themes[i].Builtin = false
				}
			}
			s.loads["registry"] = &loaded[addons.Registry]{done: true, value: addons.Registry{
				Themes: []addons.Entry{{ID: "aurora", Name: "Aurora", Version: "1.0.0"}},
			}}
			tt := testerOf(t, s, 1280, 1800)
			show(s, tt, "/marketplace/themes")
			if !tt.HasText("use it") {
				t.Fatalf("Aurora's card doesn't offer it, while %s shows: %q", s.set.ActiveTheme(dark), tt.Texts())
			}
			click(t, s, tt, "use it")
			s.drain()
			tt.Frame()

			got := s.svc.Preferences.Get()
			want := settings3{theme: "aurora", dark: "midnight", light: "aurora"}
			if dark {
				want = settings3{theme: "aurora", dark: "aurora", light: "daylight"}
			}
			if have := (settings3{got.Theme, got.DarkTheme, got.LightTheme}); have != want {
				t.Errorf("use it made the themes %+v, want %+v", have, want)
			}
			if active := got.ActiveTheme(dark); active != "aurora" {
				t.Errorf("the theme shown is %q, not aurora", active)
			}
			if tt.HasText("use it") {
				t.Error("the card still offers Aurora, which shows")
			}
		})
	}
}

// settings3 are the three themes of the settings: the one shown when they
// don't follow the system, and the dark and light ones when they do.
type settings3 struct{ theme, dark, light string }
