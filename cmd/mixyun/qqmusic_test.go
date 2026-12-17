package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/netease"
	"github.com/fzn0x/mixmusic/internal/qqmusic"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

func testQRPNG(t *testing.T) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, 8, 8))
	for y := 0; y < 8; y++ {
		for x := 0; x < 8; x++ {
			if (x+y)%2 == 0 {
				img.Set(x, y, color.Black)
			} else {
				img.Set(x, y, color.White)
			}
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

type qqFakeServer struct {
	server *httptest.Server
	png    []byte

	mu       sync.Mutex
	qrErr    bool
	badImage bool
	polls    []qqmusic.QRStatus
	pollIdx  int
	vip      bool
	guest    bool
	qrHits   int
}

func newQQFakeServer(t *testing.T) *qqFakeServer {
	t.Helper()
	fs := &qqFakeServer{png: testQRPNG(t), vip: true}
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/ptqrshow":
			fs.mu.Lock()
			fs.qrHits++
			qrErr, badImg, hits := fs.qrErr, fs.badImage, fs.qrHits
			fs.mu.Unlock()
			if qrErr {
				http.Error(w, "qr error", http.StatusInternalServerError)
				return
			}
			http.SetCookie(w, &http.Cookie{Name: "qrsig", Value: fmt.Sprintf("sig-%d", hits)})
			if badImg {
				_, _ = w.Write([]byte("not-a-png"))
				return
			}
			_, _ = w.Write(fs.png)
		case "/ptqrlogin":
			fs.mu.Lock()
			status := qqmusic.QRWaiting
			if fs.pollIdx < len(fs.polls) {
				status = fs.polls[fs.pollIdx]
				fs.pollIdx++
			} else if len(fs.polls) > 0 {
				status = fs.polls[len(fs.polls)-1]
			}
			fs.mu.Unlock()
			if status == qqmusic.QRSigned {
				http.SetCookie(w, &http.Cookie{Name: "uin", Value: "o12345"})
				_, _ = fmt.Fprintf(w, "ptuiCB('0','0','%s/oauth/jump','0','登录成功！','昵称')", srv.URL)
				return
			}
			_, _ = fmt.Fprintf(w, "ptuiCB('%d','0','','0','status','')", status)
		case "/oauth/jump":
			http.SetCookie(w, &http.Cookie{Name: "qm_keyst", Value: "KEY-NEW"})
			_, _ = w.Write([]byte("ok"))
		default:
			fs.mu.Lock()
			vip, guest := fs.vip, fs.guest
			fs.mu.Unlock()
			uin, vipFlag := 12345, 0
			if guest {
				uin = 0
			}
			if vip {
				vipFlag = 1
			}
			_, _ = fmt.Fprintf(w, `{"code":0,"req_0":{"code":0,"data":{"uin":%d,"vip":%d}}}`, uin, vipFlag)
		}
	}))
	t.Cleanup(srv.Close)
	fs.server = srv
	return fs
}

func qqUIShell(t *testing.T, fs *qqFakeServer, keeper *memKeeper) *shell {
	t.Helper()
	s := newTestShellOf(t, func(o *app.Options) {
		o.SecretKeeper = keeper
		o.QQMusicBaseURL = fs.server.URL
		o.QQMusicQRBaseURL = fs.server.URL
	})
	s.forget("accounts")
	return s
}

func clickControlNear(t *testing.T, s *shell, tt *ui.Tester, anchorText string, role ui.Role, name string, belowOnly bool) {
	t.Helper()
	anchor, ok := tt.Find(anchorText)
	if !ok {
		t.Fatalf("missing anchor %q: %q", anchorText, tt.Texts())
	}
	var best ui.Rect
	bestDist := float32(math.MaxFloat32)
	found := false
	for _, a := range tt.AccessAll() {
		if a.Role != role || a.Name != name {
			continue
		}
		if belowOnly && a.Bounds.Y < anchor.Y {
			continue
		}
		dist := float32(math.Abs(float64(a.Bounds.Y - anchor.Y)))
		if !found || dist < bestDist {
			best, bestDist, found = a.Bounds, dist, true
		}
	}
	if !found {
		t.Fatalf("no %v named %q near %q", role, name, anchorText)
	}
	tt.ClickAt(best.X+best.W/2, best.Y+best.H/2)
	s.drain()
	tt.Frame()
}

func TestQQMusicSourceAccountLink(t *testing.T) {
	if !sourceAccount(settings.SourceQQMusic) {
		t.Fatal("sourceAccount(SourceQQMusic) = false, want true")
	}
	fs := newQQFakeServer(t)
	keeper := &memKeeper{kept: map[string][]byte{}}
	s := qqUIShell(t, fs, keeper)
	tt := testerOf(t, s, 1280, 2200)

	show(s, tt, "/settings/sources")
	if !tt.HasText("QQ 音乐") {
		t.Fatalf("Sources missing QQ 音乐: %q", tt.Texts())
	}
	clickControlNear(t, s, tt, "QQ 音乐", ui.RoleLink, locales.SettingsTabAccounts(), false)
	if got := s.router.Location(); got != "/settings/accounts" {
		t.Fatalf("location = %q, want /settings/accounts", got)
	}
	waitText(t, s, tt, locales.AccountSettingsQQMusicTitle())

	// Turning QQ Music off hides its account section while preserving saved state.
	customize(t, s, func(c *settings.Customize) {
		c.SourcesOff = []string{settings.SourceQQMusic}
	})
	show(s, tt, "/settings/accounts")
	if tt.HasText(locales.AccountsQQMusicGroup()) {
		t.Fatalf("disabled QQ Music source still visible in accounts: %q", tt.Texts())
	}
}

func TestQQMusicQRSignInAndSignOutUI(t *testing.T) {
	fs := newQQFakeServer(t)
	fs.polls = []qqmusic.QRStatus{qqmusic.QRConfirm, qqmusic.QRSigned}
	keeper := &memKeeper{kept: map[string][]byte{}}
	s := qqUIShell(t, fs, keeper)
	tt := testerOf(t, s, 1280, 2400)

	show(s, tt, "/settings/accounts")
	waitText(t, s, tt, locales.AccountSettingsQQMusicTitle())

	clickControlNear(t, s, tt, locales.AccountSettingsQQMusicTitle(), ui.RoleButton, locales.AccountSettingsQQMusicTitle(), true)
	if !s.neteaseQR.open || !s.neteaseQR.qqmusic {
		t.Fatalf("QQ Music QR dialog did not open: %+v", s.neteaseQR)
	}
	waitText(t, s, tt, locales.AccountSettingsQQMusicQRWaiting())
	if s.neteaseQR.image == nil {
		t.Fatal("QR image bitmap was not decoded")
	}

	waitText(t, s, tt, locales.AccountSettingsQQMusicQRConfirm())
	waitText(t, s, tt, locales.AccountSettingsSignedInAs("12345"))
	if s.neteaseQR.open {
		t.Fatal("QR dialog remained open after sign-in")
	}
	if !tt.HasText("VIP") {
		t.Fatalf("VIP badge missing: %q", tt.Texts())
	}
	if _, ok := keeper.kept["qqmusic-session"]; !ok {
		t.Fatal("session was not saved to credential store")
	}

	// A restarted shell restores the kept QQ Music session and shows it.
	restarted := qqUIShell(t, fs, keeper)
	rt := testerOf(t, restarted, 1280, 2400)
	show(restarted, rt, "/settings/accounts")
	waitText(t, restarted, rt, locales.AccountSettingsSignedInAs("12345"))
	if !rt.HasText("VIP") {
		t.Fatalf("VIP badge missing after restart: %q", rt.Texts())
	}

	// Signing out clears the session and returns to the sign-in row.
	clickControlNear(t, restarted, rt, locales.AccountSettingsSignedInAs("12345"), ui.RoleButton, locales.AccountSettingsSignOut(), false)
	waitText(t, restarted, rt, locales.AccountSettingsQQMusicTitle())
	if _, ok := keeper.kept["qqmusic-session"]; ok {
		t.Fatal("session remained in credential store after sign out")
	}
	if st := restarted.svc.Accounts.Status(context.Background()).QQMusic; st.SignedIn || st.Expired {
		t.Fatalf("account status after sign out = %+v", st)
	}
}

func TestQQMusicQRExpiredAndRefreshUI(t *testing.T) {
	fs := newQQFakeServer(t)
	fs.polls = []qqmusic.QRStatus{qqmusic.QRExpired}
	keeper := &memKeeper{kept: map[string][]byte{}}
	s := qqUIShell(t, fs, keeper)
	tt := testerOf(t, s, 1280, 2400)

	show(s, tt, "/settings/accounts")
	waitText(t, s, tt, locales.AccountSettingsQQMusicTitle())
	clickControlNear(t, s, tt, locales.AccountSettingsQQMusicTitle(), ui.RoleButton, locales.AccountSettingsQQMusicTitle(), true)

	waitText(t, s, tt, locales.AccountSettingsNetEaseQRExpired())
	if s.neteaseQR.image != nil {
		t.Fatal("expired challenge kept QR image")
	}
	if !tt.HasText(locales.AccountSettingsNetEaseQRRefresh()) {
		t.Fatalf("expired dialog missing refresh button: %q", tt.Texts())
	}

	fs.mu.Lock()
	fs.polls = []qqmusic.QRStatus{qqmusic.QRWaiting}
	fs.pollIdx = 0
	fs.mu.Unlock()

	click(t, s, tt, locales.AccountSettingsNetEaseQRRefresh())
	waitText(t, s, tt, locales.AccountSettingsQQMusicQRWaiting())
	if s.neteaseQR.image == nil {
		t.Fatal("refresh did not load new QR image")
	}

	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if s.neteaseQR.open {
		t.Fatal("Escape did not dismiss QQ Music QR dialog")
	}
}

func TestQQMusicQRErrorAndCancelUI(t *testing.T) {
	fs := newQQFakeServer(t)
	keeper := &memKeeper{kept: map[string][]byte{}}
	s := qqUIShell(t, fs, keeper)
	tt := testerOf(t, s, 1280, 2400)

	// 1. Server error fetching QR image.
	fs.mu.Lock()
	fs.qrErr = true
	fs.mu.Unlock()
	show(s, tt, "/settings/accounts")
	waitText(t, s, tt, locales.AccountSettingsQQMusicTitle())
	clickControlNear(t, s, tt, locales.AccountSettingsQQMusicTitle(), ui.RoleButton, locales.AccountSettingsQQMusicTitle(), true)
	waitText(t, s, tt, locales.AccountSettingsNetEaseQRProblem())
	if !tt.HasText(locales.AccountSettingsNetEaseQRRefresh()) {
		t.Fatalf("error dialog missing refresh button: %q", tt.Texts())
	}
	click(t, s, tt, locales.ShortcutsCancel())
	if s.neteaseQR.open {
		t.Fatal("cancel button did not close QR dialog")
	}

	// 2. Corrupt image bytes fail cleanly without crashing.
	fs.mu.Lock()
	fs.qrErr = false
	fs.badImage = true
	fs.mu.Unlock()
	clickControlNear(t, s, tt, locales.AccountSettingsQQMusicTitle(), ui.RoleButton, locales.AccountSettingsQQMusicTitle(), true)
	waitText(t, s, tt, locales.AccountSettingsNetEaseQRProblem())
	click(t, s, tt, locales.ShortcutsCancel())

	// 3. Unknown refusal status code shows QQ Music refusal message.
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	s.neteaseQR = neteaseQRState{open: true, seq: 7, cancel: cancel, qqmusic: true, image: ui.NewBitmap(image.NewNRGBA(image.Rect(0, 0, 2, 2)))}
	s.netEaseLoginResult(7, netease.QRStatus(68), nil)
	tt.Frame()
	if !tt.HasText(locales.AccountSettingsQQMusicRefused()) || !tt.HasText(locales.AccountSettingsNetEaseQRRefresh()) {
		t.Fatalf("refusal dialog = %q", tt.Texts())
	}

	// 4. Cancel aborts context and ignores stale results.
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if ctx.Err() == nil || s.neteaseQR.open {
		t.Fatal("Escape did not cancel QR login")
	}
	s.neteaseQR.open = true
	s.netEaseLoginResult(7, netease.QRSigned, nil)
	if !s.neteaseQR.open {
		t.Fatal("stale sign-in result closed newer dialog")
	}

	// 5. Status mapping covers all ptuiCB states.
	for in, want := range map[qqmusic.QRStatus]netease.QRStatus{
		qqmusic.QRSigned:     netease.QRSigned,
		qqmusic.QRConfirm:    netease.QRConfirm,
		qqmusic.QRWaiting:    netease.QRWaiting,
		qqmusic.QRExpired:    netease.QRExpired,
		qqmusic.QRStatus(68): netease.QRStatus(68),
	} {
		if got := mapQQMusicQRStatus(in); got != want {
			t.Errorf("mapQQMusicQRStatus(%d) = %d, want %d", in, got, want)
		}
	}
}

func TestQQMusicExpiredSessionRescanUI(t *testing.T) {
	fs := newQQFakeServer(t)
	fs.guest = true
	keeper := &memKeeper{kept: map[string][]byte{
		"qqmusic-session": []byte(`{"uin":"12345","key":"OLDKEY","cookies":{"uin":"o12345","qm_keyst":"OLDKEY"}}`),
	}}
	s := qqUIShell(t, fs, keeper)
	tt := testerOf(t, s, 1280, 2400)

	if _, err := s.svc.Accounts.QQMusicVerify(context.Background()); !errors.Is(err, qqmusic.ErrSignedOut) {
		t.Fatalf("QQMusicVerify err = %v, want ErrSignedOut", err)
	}
	if _, ok := keeper.kept["qqmusic-session"]; ok {
		t.Fatal("expired session stayed in credential store")
	}

	s.forget("accounts")
	show(s, tt, "/settings/accounts")
	waitText(t, s, tt, locales.AccountSettingsQQMusicExpiredTitle())
	if !tt.HasText(locales.AccountSettingsQQMusicExpiredBody()) || !tt.HasText(locales.AccountSettingsQQMusicScanAgain()) {
		t.Fatalf("expired UI missing rescan prompt: %q", tt.Texts())
	}

	// Re-scanning restores the session and removes the expired banner.
	fs.mu.Lock()
	fs.guest = false
	fs.vip = true
	fs.polls = []qqmusic.QRStatus{qqmusic.QRSigned}
	fs.pollIdx = 0
	fs.mu.Unlock()

	click(t, s, tt, locales.AccountSettingsQQMusicScanAgain())
	waitText(t, s, tt, locales.AccountSettingsSignedInAs("12345"))
	if tt.HasText(locales.AccountSettingsQQMusicExpiredTitle()) {
		t.Fatalf("expired alert remained after rescan: %q", tt.Texts())
	}
	if !tt.HasText("VIP") {
		t.Fatalf("VIP badge missing after rescan: %q", tt.Texts())
	}

	// SignedIn + Expired (e.g. cached state) shows both rescan and sign out.
	s.loads["accounts"] = &loaded[app.AccountsStatus]{done: true, value: app.AccountsStatus{
		QQMusic: app.QQMusicAccount{SignedIn: true, UIN: "12345", Expired: true},
	}}
	tt.Frame()
	if !tt.HasText(locales.AccountSettingsQQMusicScanAgain()) || !tt.HasText(locales.AccountSettingsSignOut()) {
		t.Fatalf("expired signed-in state missing actions: %q", tt.Texts())
	}
}

func TestSettingsFindQQMusic(t *testing.T) {
	s := newTestShell(t)
	tt := testerOf(t, s, 1280, 6000)

	show(s, tt, settingsPath("", "qq"))
	showsOnly(t, tt, "searching qq", []string{locales.AccountsQQMusicGroup(), locales.AccountSettingsQQMusicTitle()}, nil)

	show(s, tt, settingsPath("", "crossfade"))
	showsOnly(t, tt, "searching crossfade", nil, []string{locales.AccountSettingsQQMusicTitle()})
}

func TestQQMusicWaitingStatusTimeoutDoesNotHang(t *testing.T) {
	fs := newQQFakeServer(t)
	fs.polls = []qqmusic.QRStatus{qqmusic.QRWaiting}
	keeper := &memKeeper{kept: map[string][]byte{}}
	s := qqUIShell(t, fs, keeper)
	tt := testerOf(t, s, 1280, 2400)
	show(s, tt, "/settings/accounts")
	waitText(t, s, tt, locales.AccountSettingsQQMusicTitle())
	clickControlNear(t, s, tt, locales.AccountSettingsQQMusicTitle(), ui.RoleButton, locales.AccountSettingsQQMusicTitle(), true)
	waitText(t, s, tt, locales.AccountSettingsQQMusicQRWaiting())
	s.cancelNetEaseLogin()
	tt.Frame()
	if s.neteaseQR.open || strings.TrimSpace(s.neteaseQR.err) != "" {
		t.Fatalf("unexpected dialog state after cancel: %+v", s.neteaseQR)
	}
	time.Sleep(10 * time.Millisecond)
}
