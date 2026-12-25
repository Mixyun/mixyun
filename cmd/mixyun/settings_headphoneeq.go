package main

import (
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/audio"
	"github.com/fzn0x/mixmusic/locales"
)

// peqSignals are the signals of the headphone profile's rows, made on
// first use from the settings.
func (s *shell) peqSignals() (*ui.Signal[string], *ui.Signal[bool], *ui.Signal[string], *ui.Signal[string], *ui.Signal[float64]) {
	f := &s.find
	h := &s.set.HeadphoneEQ
	if f.peqProblem == nil {
		f.peqProblem = ui.NewSignal(s.peqProblem)
		f.peqEnabled = ui.NewSignal(h.Enabled)
		f.peqName = ui.NewSignal(h.Name)
		f.peqProfile = ui.NewSignal(h.Profile)
		f.peqAttenuation = ui.NewSignal(h.Attenuation)
	}
	return f.peqProblem, f.peqEnabled, f.peqName, f.peqProfile, f.peqAttenuation
}

// headphoneEQRows import and show a headphone profile, in the equalizer's
// group of Settings › Audio (#22).
func (s *shell) headphoneEQRows() {
	h := &s.set.HeadphoneEQ
	problem, enabled, name, profile, attenuation := s.peqSignals()
	desc := func() string {
		if profile.Get() == "" {
			return locales.HeadphoneEQNone()
		}
		return name.Get()
	}
	initial := locales.HeadphoneEQNone()
	if h.Profile != "" {
		initial = h.Name
	}
	s.rowLive(locales.HeadphoneEQ(), initial, desc, func() {
		ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
			ui.Show(func() bool { return profile.Get() != "" }, func() {
				sw := s.pointerKeys(ui.Switch(enabled, "").Label(locales.HeadphoneEQ()))
				sw.OnChange(func() {
					h.Enabled = enabled.Peek()
					s.save()
				})
			})
			s.button("peq-import", locales.HeadphoneEQImport(), false).Label(locales.HeadphoneEQImportTitle()).OnClick(func() {
				s.importHeadphoneEQ()
			})
		})
	}, "autoeq", "parametric", "equalizer apo", "headphones", initial)
	ui.Show(func() bool { return problem.Get() != "" }, func() {
		s.found("", problem.Get(), func() {
			ui.Text(problem.Get()+" "+locales.HeadphoneEQKept()).Style(
				style.FontSize(s.lk.smallSize()), style.TextColor(s.lk.danger),
				style.MaxWidth(720), style.Padding(0, 0, 12, 0),
			)
		})
	})
	type peqKey struct {
		profile     string
		name        string
		enabled     bool
		attenuation float64
	}
	key := func() peqKey {
		return peqKey{profile.Get(), name.Get(), enabled.Get(), attenuation.Get()}
	}
	ui.DynamicOn(key, func(k peqKey) {
		if k.profile == "" {
			return
		}
		p, err := audio.ParsePEQ(k.profile)
		if err != nil {
			return
		}
		en := enabled.Peek()
		chain := audio.Chain{EQ: s.set.Equalizer.Enabled, EQPreamp: s.set.Equalizer.Preamp, Attenuation: k.attenuation}
		copy(chain.Gains[:], s.set.Equalizer.Gains)
		if en {
			chain.PEQ = &p
		}
		summary := locales.HeadphoneEQSummary(k.name, signedDB(p.Preamp), fmt.Sprint(len(p.Filters)))
		bands := locales.HeadphoneEQAlone()
		if chain.EQ {
			bands = locales.HeadphoneEQWithBands()
		}
		peak, at := chain.Peak()
		hz := fmt.Sprintf("%.0f Hz", at)
		if at >= 1000 {
			hz = fmt.Sprintf("%.1f kHz", at/1000)
		}
		clips := peak > 0.05
		headroom := locales.HeadphoneEQHeadroom(signedDB(peak), hz)
		if clips {
			headroom = locales.HeadphoneEQClips(signedDB(peak), hz)
		}
		s.showFoundAt("", summary+" "+bands+" "+headroom, "", func() {
			kk := &s.lk
			ui.Column().Style(style.Gap(6), style.MaxWidth(720), style.Padding(0, 0, 14, 0)).Children(func() {
				ui.Text(summary+" "+bands).Style(style.FontSize(kk.smallSize()), style.TextColor(kk.muted))
				ui.Show(func() bool { return en }, func() {
					s.responseCurve(chain)
					ink := kk.muted
					if clips {
						ink = kk.danger
					}
					ui.Text(headroom).Style(style.FontSize(kk.smallSize()), style.TextColor(ink))
				})
				ui.Row().Style(style.Gap(16)).Children(func() {
					ui.Show(func() bool { return en && clips }, func() {
						// Half a dB over the estimate: the curve is sampled.
						by := math.Ceil(peak*2) / 2
						s.settingsLink("peq-attenuate", locales.HeadphoneEQAttenuate(signedDB(-by)), func() {
							h.Attenuation = max(h.Attenuation-by, -24)
							attenuation.Set(h.Attenuation)
							s.save()
						})
					})
					ui.Show(func() bool { return k.attenuation < 0 }, func() {
						ui.Text(locales.HeadphoneEQAttenuation(signedDB(k.attenuation))).Style(style.FontSize(kk.smallSize()), style.TextColor(kk.muted))
						s.settingsLink("peq-unattenuate", locales.HeadphoneEQRemoveAttenuation(), func() {
							h.Attenuation = 0
							attenuation.Set(0)
							s.save()
						})
					})
				})
			})
		})
	})
}

// signedDB is a gain as "+2.5 dB".
func signedDB(db float64) string { return fmt.Sprintf("%+.1f dB", db) }

// responseCurve draws the gain of chain across 20 Hz to 20 kHz, from -12
// to +12 dB, with 0 dB marked.
func (s *shell) responseCurve(chain audio.Chain) {
	t := &s.lk.theme
	const points = 160
	var db [points + 1]float64
	for i := range db {
		db[i] = chain.ResponseDB(20 * math.Pow(1000, float64(i)/points))
	}
	ui.Box().Style(style.Height(96), style.MaxWidth(480)).Label(locales.HeadphoneEQCurve()).Draw(func(p *ui.Painter, r ui.Rect) {
		y := func(v float64) float32 { return r.Y + r.H*float32(0.5-min(max(v, -12), 12)/24) }
		p.Fill(ui.Rect{X: r.X, Y: y(0), W: r.W, H: 1}, t.Border, 0)
		var path ui.Path
		for i, v := range db {
			x := r.X + r.W*float32(i)/points
			if i == 0 {
				path.MoveTo(x, y(v))
			} else {
				path.LineTo(x, y(v))
			}
		}
		p.StrokePath(&path, 2, t.Accent)
	})
}

// importHeadphoneEQ asks for a ParametricEQ.txt file beside the main
// thread, and plays it once it reads whole; one that doesn't leaves the
// profile as it was and tells why.
func (s *shell) importHeadphoneEQ() {
	win := s.win
	go func() {
		paths, err := openFileDialog(mygo.OpenDialogOptions{Parent: win, Title: locales.HeadphoneEQImportTitle(),
			Filters: []mygo.FileFilter{{Name: locales.HeadphoneEQTextFiles(), Extensions: []string{"txt"}}}})
		if err == nil && len(paths) == 0 {
			return
		}
		var text []byte
		if err == nil {
			text, err = readSmall(paths[0], 1<<20)
		}
		problem := ""
		if err != nil {
			problem = locales.HeadphoneEQErrRead(err.Error())
		} else if _, perr := audio.ParsePEQ(string(text)); perr != nil {
			problem = peqProblem(perr)
		}
		s.update(func() {
			s.peqProblem = problem
			probSig, enabled, name, profile, attenuation := s.peqSignals()
			probSig.Set(problem)
			if problem != "" {
				return
			}
			n := strings.TrimSuffix(filepath.Base(paths[0]), filepath.Ext(paths[0]))
			s.set.HeadphoneEQ.Enabled, s.set.HeadphoneEQ.Name, s.set.HeadphoneEQ.Profile = true, n, string(text)
			s.set.HeadphoneEQ.Attenuation = 0
			enabled.Set(true)
			name.Set(n)
			profile.Set(string(text))
			attenuation.Set(0)
			s.save()
		})
	}()
}

// readSmall reads a file of at most limit bytes.
func readSmall(path string, limit int64) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err == nil && int64(len(b)) > limit {
		err = errors.New("over 1 MB")
	}
	return b, err
}

// peqProblem tells why a profile didn't import.
func peqProblem(err error) string {
	var pe *audio.PEQError
	if !errors.As(err, &pe) {
		return err.Error()
	}
	line := fmt.Sprint(pe.Line)
	switch pe.Problem {
	case audio.PEQBadType:
		return locales.HeadphoneEQErrType(line, pe.Text)
	case audio.PEQBadNumber:
		return locales.HeadphoneEQErrNumber(line, pe.Text)
	case audio.PEQTooMany:
		return locales.HeadphoneEQErrMany(line)
	case audio.PEQEmpty:
		return locales.HeadphoneEQErrEmpty()
	}
	return locales.HeadphoneEQErrUnsupported(line, pe.Text)
}
