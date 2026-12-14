package main

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// nasShell is a shell whose NAS index holds one song, and whose search
// found a song of NetEase Cloud Music too.
func nasShell(t *testing.T) (*shell, app.NASAccount, media.Track) {
	t.Helper()
	s := newTestShell(t)
	account := app.NASAccount{Folder: "https://nas.example/music/", Username: "user"}
	track := account.Track("Albums", "Snowfall.flac")
	s.loads["nas-index"] = &loaded[*app.NASLibrary]{done: true, value: app.NewNASLibrary(account, []media.Track{track})}
	s.loads["search:snow"] = &loaded[app.SearchResponse]{done: true, value: app.SearchResponse{
		NetEase: media.SearchResults{Tracks: []media.Track{{ID: "ne:1", Source: media.SourceNetEase, Title: "Snow NetEase"}}},
	}}
	return s, account, track
}

// TestNASSourceSwitch turns NAS off in the music sources: its songs leave
// Search, its index isn't read, and the other services still answer; on
// again, the index it had comes back.
func TestNASSourceSwitch(t *testing.T) {
	s, account, track := nasShell(t)
	tt := testerOf(t, s, 1280, 1400)
	show(s, tt, searchPath("snow"))
	if !tt.HasText(track.Title) || !tt.HasText("Snow NetEase") {
		t.Fatalf("with NAS on, Search shows %q", tt.Texts())
	}

	s.set.SourcesOff = []string{settings.SourceNAS}
	delete(s.loads, "nas-index")
	show(s, tt, searchPath("snow"))
	if tt.HasText(track.Title) {
		t.Errorf("with NAS off, Search still shows %q", tt.Texts())
	}
	if !tt.HasText("Snow NetEase") {
		t.Errorf("with NAS off, the other services are gone: %q", tt.Texts())
	}
	if _, ok := s.loads["nas-index"]; ok {
		t.Error("with NAS off, Search read the NAS index")
	}

	// The index was never cleared: turning NAS on shows it again, with no
	// scan or request.
	s.loads["nas-index"] = &loaded[*app.NASLibrary]{done: true, value: app.NewNASLibrary(account, []media.Track{track})}
	s.set.SourcesOff = nil
	show(s, tt, searchPath("snow"))
	if !tt.HasText(track.Title) {
		t.Fatalf("with NAS on again, Search shows %q", tt.Texts())
	}
}

// TestNASLibraryPivotSwitch keeps the NAS pivot of the Library off while
// NAS is off, without reading its index.
func TestNASLibraryPivotSwitch(t *testing.T) {
	s, _, track := nasShell(t)
	tt := testerOf(t, s, 1280, 1400)
	s.set.SourcesOff = []string{settings.SourceNAS}
	delete(s.loads, "nas-index")
	show(s, tt, "/library/nas")
	if s.librarySectionOn("nas") || tt.HasText(track.Title) {
		t.Errorf("with NAS off, the Library lists it: %q", tt.Texts())
	}
	if _, ok := s.loads["nas-index"]; ok {
		t.Error("with NAS off, the Library read the NAS index")
	}

	s.set.SourcesOff = nil
	s.loads["nas-index"] = &loaded[*app.NASLibrary]{done: true, value: app.NewNASLibrary(app.NASAccount{Folder: "https://nas.example/music/", Username: "user"}, []media.Track{track})}
	show(s, tt, "/library/nas")
	if !s.librarySectionOn("nas") || !tt.HasText(track.Title) {
		t.Fatalf("with NAS on, the Library shows %q", tt.Texts())
	}
}

// TestNASAccountSettingsHiddenWhenOff checks that Settings › Accounts does
// not read the saved NAS account or its directory while NAS is off, and
// shows the saved account again when NAS is back on.
func TestNASAccountSettingsHiddenWhenOff(t *testing.T) {
	s, account, track := nasShell(t)
	tt := testerOf(t, s, 1280, 3000)
	s.nas.expanded = true
	s.set.SourcesOff = []string{settings.SourceNAS}
	delete(s.loads, "nas-account")
	show(s, tt, "/settings/accounts")
	if _, ok := s.loads["nas-account"]; ok {
		t.Error("with NAS off, Accounts read the NAS account")
	}
	if slices.Contains(tt.Texts(), account.Username) {
		t.Errorf("with NAS off, Accounts shows the saved user %q", account.Username)
	}
	for _, text := range []string{locales.SyncDavFolder(), locales.AccountSettingsNasBrowse(), account.Folder, track.Title} {
		if tt.HasText(text) {
			t.Errorf("with NAS off, Accounts shows %q: %q", text, tt.Texts())
		}
	}

	s.set.SourcesOff = nil
	s.nas.expanded = true
	s.nas.account = account
	s.loads["nas-account"] = &loaded[app.NASAccount]{done: true, value: account}
	s.loads["nas-index"] = &loaded[*app.NASLibrary]{done: true, value: app.NewNASLibrary(account, []media.Track{track})}
	show(s, tt, "/settings/accounts")
	if !tt.HasText(account.Folder) {
		t.Fatalf("with NAS on again, Accounts does not show the saved account folder: %q", tt.Texts())
	}
}

// waitNAS drains UI callbacks until ok is true.
func waitNAS(t *testing.T, s *shell, what string, ok func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		s.drain()
		if ok() {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("%s didn't happen", what)
		}
		time.Sleep(time.Millisecond)
	}
}

// settleNASFor gives a released worker time to queue and drain its callback.
func settleNASFor(s *shell, d time.Duration) {
	deadline := time.Now().Add(d)
	for time.Now().Before(deadline) {
		s.drain()
		time.Sleep(time.Millisecond)
	}
	s.drain()
}

// TestNASDisableFromSourcesCancelsRequests turns NAS off from Settings ›
// Music sources and checks that in-flight listing and scan requests are
// cancelled and a directory refresh cannot start a new request.
func TestNASDisableFromSourcesCancelsRequests(t *testing.T) {
	s := newTestShell(t)
	tt := testerOf(t, s, 1280, 1800)
	var listingCanceled, scanCanceled bool
	s.nas.cancel = func() { listingCanceled = true }
	s.nasScanCancel = func() { scanCanceled = true }
	show(s, tt, "/settings/sources")
	clickSwitch(t, s, tt, "NAS")
	if !slices.Contains(s.set.SourcesOff, settings.SourceNAS) {
		t.Fatalf("clicking NAS did not switch it off: %v", s.set.SourcesOff)
	}
	if !listingCanceled || !scanCanceled {
		t.Errorf("cancelled listing=%v scan=%v, want both", listingCanceled, scanCanceled)
	}
	if s.nas.cancel != nil || s.nas.cancelToken != nil || s.nasScanCancel != nil || s.nasScanToken != nil {
		t.Error("disabled source left request handles or tokens set")
	}
	s.openNASDirectory("")
	if s.nas.cancel != nil || s.nas.cancelToken != nil {
		t.Error("directory refresh started a request with NAS off")
	}
}

// TestNASOldListingLateResultIgnored keeps an old listing's late success or
// error from clearing a newer handle, changing NAS state, or adding a notice.
func TestNASOldListingLateResultIgnored(t *testing.T) {
	oldAccount := app.NASAccount{Folder: "https://old.example/music/", Username: "old"}
	newAccount := app.NASAccount{Folder: "https://new.example/music/", Username: "new"}
	for _, tc := range []struct {
		name    string
		entries []app.NASEntry
		err     error
	}{
		{"success", []app.NASEntry{{Name: "old.flac"}}, nil},
		{"error", nil, errors.New("old listing failed")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newTestShell(t)
			oldStarted, oldRelease := make(chan struct{}), make(chan struct{})
			s.nasRequest(oldAccount, "old", func(context.Context) ([]app.NASEntry, error) {
				close(oldStarted)
				<-oldRelease
				return tc.entries, tc.err
			})
			<-oldStarted
			s.stopNASRequests()
			if s.nas.cancel != nil || s.nas.cancelToken != nil {
				t.Fatal("stop did not clear the listing handle and token")
			}
			newStarted, newRelease := make(chan struct{}), make(chan struct{})
			s.nasRequest(newAccount, "new", func(context.Context) ([]app.NASEntry, error) {
				close(newStarted)
				<-newRelease
				return []app.NASEntry{{Name: "new.flac"}}, nil
			})
			<-newStarted
			notes := len(s.notes)
			close(oldRelease)
			settleNASFor(s, 20*time.Millisecond)
			if s.nas.cancel == nil {
				t.Fatal("old completion cleared the new listing handle")
			}
			if s.nas.account == oldAccount || s.nas.directory == "old" {
				t.Errorf("old completion replaced current NAS state: %+v", s.nas)
			}
			if len(s.notes) != notes {
				t.Errorf("old completion added notices: %v", s.notes[notes:])
			}
			close(newRelease)
			waitNAS(t, s, "new listing completion", func() bool { return s.nas.cancel == nil && s.nas.account == newAccount && s.nas.directory == "new" })
			if len(s.notes) != notes {
				t.Errorf("new listing added notices: %v", s.notes[notes:])
			}
		})
	}
}

// TestNASOffOnOffCancelsSecondListing switches NAS off, on and off while a
// first old listing is still outstanding: the second listing must still be
// cancellable and its handle must not be confused with the old one.
func TestNASOffOnOffCancelsSecondListing(t *testing.T) {
	s := newTestShell(t)
	account := app.NASAccount{Folder: "https://nas.example/music/", Username: "user"}
	oldStarted, oldRelease := make(chan struct{}), make(chan struct{})
	s.nasRequest(account, "old", func(context.Context) ([]app.NASEntry, error) {
		close(oldStarted)
		<-oldRelease
		return []app.NASEntry{{Name: "old.flac"}}, nil
	})
	<-oldStarted
	s.stopNASRequests()
	newStarted, secondCanceled := make(chan struct{}), make(chan struct{})
	s.nasRequest(account, "new", func(ctx context.Context) ([]app.NASEntry, error) {
		close(newStarted)
		<-ctx.Done()
		close(secondCanceled)
		return nil, ctx.Err()
	})
	<-newStarted
	s.stopNASRequests()
	waitNAS(t, s, "second listing cancellation", func() bool {
		select {
		case <-secondCanceled:
			return true
		default:
			return false
		}
	})
	close(oldRelease)
	settleNASFor(s, 20*time.Millisecond)
	if s.nas.cancel != nil || s.nas.account != (app.NASAccount{}) {
		t.Errorf("off-on-off left state from an old listing: %+v", s.nas)
	}
}

// TestNASOldScanLateResultIgnored keeps an old scan's late success or error
// from clearing a newer scan's handle or publishing its result/notice.
func TestNASOldScanLateResultIgnored(t *testing.T) {
	oldAccount := app.NASAccount{Folder: "https://old.example/music/", Username: "old"}
	newAccount := app.NASAccount{Folder: "https://new.example/music/", Username: "new"}
	oldTrack := oldAccount.Track("", "old.flac")
	newTrack := newAccount.Track("", "new.flac")
	oldIndex := app.NewNASLibrary(oldAccount, []media.Track{oldTrack})
	newIndex := app.NewNASLibrary(newAccount, []media.Track{newTrack})
	for _, tc := range []struct {
		name  string
		index *app.NASLibrary
		err   error
	}{
		{"success", oldIndex, nil},
		{"error", nil, errors.New("old scan failed")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newTestShell(t)
			delete(s.loads, "nas-index")
			oldStarted, oldRelease := make(chan struct{}), make(chan struct{})
			s.startNASScan(oldAccount, func(context.Context, app.NASAccount) (*app.NASLibrary, error) {
				close(oldStarted)
				<-oldRelease
				return tc.index, tc.err
			})
			<-oldStarted
			s.stopNASRequests()
			if s.nasScanCancel != nil || s.nasScanToken != nil {
				t.Fatal("stop did not clear the scan handle and token")
			}
			newStarted, newRelease := make(chan struct{}), make(chan struct{})
			s.startNASScan(newAccount, func(context.Context, app.NASAccount) (*app.NASLibrary, error) {
				close(newStarted)
				<-newRelease
				return newIndex, nil
			})
			<-newStarted
			notes := len(s.notes)
			close(oldRelease)
			settleNASFor(s, 20*time.Millisecond)
			if s.nasScanCancel == nil {
				t.Fatal("old scan completion cleared the new scan handle")
			}
			if raw, ok := s.loads["nas-index"]; ok {
				if got, ok := raw.(*loaded[*app.NASLibrary]); ok && got.value == tc.index {
					t.Error("old scan published its index")
				}
			}
			if len(s.notes) != notes {
				t.Errorf("old scan added notices: %v", s.notes[notes:])
			}
			close(newRelease)
			waitNAS(t, s, "new scan completion", func() bool {
				l, ok := s.loads["nas-index"].(*loaded[*app.NASLibrary])
				return s.nasScanCancel == nil && ok && l.value == newIndex
			})
			if len(s.notes) != notes {
				t.Errorf("new scan added notices: %v", s.notes[notes:])
			}
		})
	}
}

// TestNASOffOnOffCancelsSecondScan ensures an old scan completing after
// re-enable cannot leave the second scan uncancellable.
func TestNASOffOnOffCancelsSecondScan(t *testing.T) {
	s := newTestShell(t)
	account := app.NASAccount{Folder: "https://nas.example/music/", Username: "user"}
	oldStarted, oldRelease := make(chan struct{}), make(chan struct{})
	s.startNASScan(account, func(context.Context, app.NASAccount) (*app.NASLibrary, error) {
		close(oldStarted)
		<-oldRelease
		return nil, nil
	})
	<-oldStarted
	s.stopNASRequests()
	newStarted, secondCanceled := make(chan struct{}), make(chan struct{})
	s.startNASScan(account, func(ctx context.Context, _ app.NASAccount) (*app.NASLibrary, error) {
		close(newStarted)
		<-ctx.Done()
		close(secondCanceled)
		return nil, ctx.Err()
	})
	<-newStarted
	s.stopNASRequests()
	waitNAS(t, s, "second scan cancellation", func() bool {
		select {
		case <-secondCanceled:
			return true
		default:
			return false
		}
	})
	close(oldRelease)
	settleNASFor(s, 20*time.Millisecond)
	if s.nasScanCancel != nil || s.nasScanToken != nil {
		t.Error("off-on-off left a scan handle set")
	}
}

// TestNASDisableOnRefreshCancelsRequests checks the settings reload path
// also cancels in-flight NAS requests when NAS is switched off outside the
// source switch itself.
func TestNASDisableOnRefreshCancelsRequests(t *testing.T) {
	s := newTestShell(t)
	var listingCanceled, scanCanceled bool
	s.nas.cancel = func() { listingCanceled = true }
	s.nasScanCancel = func() { scanCanceled = true }
	customize(t, s, func(c *settings.Customize) {
		c.SourcesOff = []string{settings.SourceNAS}
	})
	if !listingCanceled || !scanCanceled {
		t.Errorf("cancelled listing=%v scan=%v, want both", listingCanceled, scanCanceled)
	}
	if s.nas.cancel != nil || s.nas.cancelToken != nil || s.nasScanCancel != nil || s.nasScanToken != nil {
		t.Error("refresh left request handles or tokens set with NAS off")
	}
}

// delayedNASKeeper is a fake credential store whose Delete waits for
// release, reproducing a slow NASDisconnect while the UI changes source.
type delayedNASKeeper struct {
	mu            sync.Mutex
	kept          map[string][]byte
	deleteErr     error
	deleteStart   chan struct{}
	deleteRelease chan struct{}
}

func newDelayedNASKeeper() *delayedNASKeeper {
	return &delayedNASKeeper{kept: map[string][]byte{}}
}

func (k *delayedNASKeeper) Get(key string) ([]byte, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	value, ok := k.kept[key]
	if !ok {
		return nil, mygo.ErrSecretNotFound
	}
	return slices.Clone(value), nil
}

func (k *delayedNASKeeper) Set(key string, value []byte) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.kept[key] = slices.Clone(value)
	return nil
}

func (k *delayedNASKeeper) Delete(key string) error {
	k.mu.Lock()
	start := k.deleteStart
	release := k.deleteRelease
	err := k.deleteErr
	k.mu.Unlock()
	if start != nil {
		close(start)
	}
	if release != nil {
		<-release
	}
	if err != nil {
		return err
	}
	k.mu.Lock()
	delete(k.kept, key)
	k.mu.Unlock()
	return nil
}

func newDelayedNASShell(t *testing.T, keeper *delayedNASKeeper, account app.NASAccount, track media.Track) *shell {
	t.Helper()
	shell := newTestShellOf(t, func(o *app.Options) { o.NASSecretKeeper = keeper })
	shell.nas.expanded = true
	shell.nas.account = account
	shell.nas.directory = "Albums"
	shell.nas.entries = []app.NASEntry{{Name: "Old Song.flac"}}
	shell.loads["nas-account"] = &loaded[app.NASAccount]{done: true, value: account}
	index := app.NewNASLibrary(account, []media.Track{track})
	shell.loads["nas-index"] = &loaded[*app.NASLibrary]{done: true, value: index}
	shell.nasResults = nasSearchResults{index: index, query: "old", tracks: []media.Track{track}}
	return shell
}

func seedNASKeeper(t *testing.T, keeper *delayedNASKeeper, account app.NASAccount) {
	t.Helper()
	data := []byte(`{"Folder":` + strconv.Quote(account.Folder) + `,"Username":` + strconv.Quote(account.Username) + `,"Password":"secret"}`)
	if err := keeper.Set("webdav-music", data); err != nil {
		t.Fatal(err)
	}
}

// TestNASDelayedDisconnectStaleSuccessRefreshesAccount reproduces a
// disconnect whose credential clear finishes after NAS was turned off:
// even though its token is stale, the derived account/index caches are
// forgotten, and re-enabling shows the actual empty store, not old songs.
func TestNASDelayedDisconnectStaleSuccessRefreshesAccount(t *testing.T) {
	keeper := newDelayedNASKeeper()
	keeper.deleteStart = make(chan struct{})
	keeper.deleteRelease = make(chan struct{})
	account := app.NASAccount{Folder: "https://nas.example/music/", Username: "user"}
	seedNASKeeper(t, keeper, account)
	track := account.Track("", "Old Song.flac")
	s := newDelayedNASShell(t, keeper, account, track)
	tt := testerOf(t, s, 1280, 3000)
	show(s, tt, "/settings/accounts")
	click(t, s, tt, locales.AccountSettingsDisconnect())
	select {
	case <-keeper.deleteStart:
	case <-time.After(5 * time.Second):
		t.Fatal("disconnect never reached the delayed store")
	}
	// Turn NAS off while the credential clear is still in flight.
	s.set.SourcesOff = []string{settings.SourceNAS}
	s.stopNASRequests()
	close(keeper.deleteRelease)
	waitNAS(t, s, "stale disconnect reconciliation", func() bool {
		_, accountCached := s.loads["nas-account"]
		_, indexCached := s.loads["nas-index"]
		return !accountCached && !indexCached
	})
	if len(s.nasResults.tracks) != 0 {
		t.Errorf("stale disconnect left search results: %+v", s.nasResults)
	}
	if got, err := s.svc.Accounts.NASAccount(t.Context()); err != nil || got.Folder != "" {
		t.Fatalf("store after disconnect = %+v, %v", got, err)
	}
	// Re-enable: the next fetch reads the actual empty store and shows the form.
	s.set.SourcesOff = nil
	s.nas.expanded = true
	show(s, tt, "/settings/accounts")
	waitNAS(t, s, "account reload", func() bool {
		l, ok := s.loads["nas-account"].(*loaded[app.NASAccount])
		return ok && l.done && l.value.Folder == ""
	})
	tt.Frame()
	if tt.HasText(account.Folder) || tt.HasText(track.Title) {
		t.Errorf("re-enabled Accounts still shows the disconnected account/song: %q", tt.Texts())
	}
	if !tt.HasText(locales.SyncDavFolder()) {
		t.Errorf("re-enabled Accounts does not show the connect form: %q", tt.Texts())
	}
}

// TestNASDelayedDisconnectStaleFailureKeepsAccount checks a failed delayed
// clear still reconciles caches from the actual store, without stale state
// or a stale notice replacing a newer disabled-source view.
func TestNASDelayedDisconnectStaleFailureKeepsAccount(t *testing.T) {
	keeper := newDelayedNASKeeper()
	keeper.deleteStart = make(chan struct{})
	keeper.deleteRelease = make(chan struct{})
	keeper.deleteErr = errors.New("store refused")
	account := app.NASAccount{Folder: "https://nas.example/music/", Username: "user"}
	seedNASKeeper(t, keeper, account)
	track := account.Track("", "Old Song.flac")
	s := newDelayedNASShell(t, keeper, account, track)
	notes := len(s.notes)
	s.nasAccountRequest(app.NASAccount{}, func(context.Context) ([]app.NASEntry, error) {
		return nil, s.svc.Accounts.NASDisconnect()
	})
	select {
	case <-keeper.deleteStart:
	case <-time.After(5 * time.Second):
		t.Fatal("disconnect never reached the delayed store")
	}
	s.set.SourcesOff = []string{settings.SourceNAS}
	s.stopNASRequests()
	close(keeper.deleteRelease)
	waitNAS(t, s, "stale disconnect failure reconciliation", func() bool {
		_, accountCached := s.loads["nas-account"]
		_, indexCached := s.loads["nas-index"]
		return !accountCached && !indexCached
	})
	if got, err := s.svc.Accounts.NASAccount(t.Context()); err != nil || got != account {
		t.Fatalf("store after failed disconnect = %+v, %v", got, err)
	}
	if len(s.notes) != notes {
		t.Errorf("stale disconnect failure added notices: %v", s.notes[notes:])
	}
	if s.nas.account != account {
		t.Errorf("stale disconnect failure changed UI account: %+v", s.nas.account)
	}
}

// TestNASDelayedDisconnectOldCallbackProtectsNewerAccount keeps an old
// disconnect completion from clearing a newer account request's handle or
// state while still reconciling the caches.
func TestNASDelayedDisconnectOldCallbackProtectsNewerAccount(t *testing.T) {
	keeper := newDelayedNASKeeper()
	keeper.deleteStart = make(chan struct{})
	keeper.deleteRelease = make(chan struct{})
	oldAccount := app.NASAccount{Folder: "https://old.example/music/", Username: "old"}
	seedNASKeeper(t, keeper, oldAccount)
	newAccount := app.NASAccount{Folder: "https://new.example/music/", Username: "new"}
	s := newDelayedNASShell(t, keeper, oldAccount, oldAccount.Track("", "Old Song.flac"))
	s.nasAccountRequest(app.NASAccount{}, func(context.Context) ([]app.NASEntry, error) {
		return nil, s.svc.Accounts.NASDisconnect()
	})
	select {
	case <-keeper.deleteStart:
	case <-time.After(5 * time.Second):
		t.Fatal("old disconnect never reached the delayed store")
	}
	s.stopNASRequests()
	newStarted, newRelease := make(chan struct{}), make(chan struct{})
	s.nasAccountRequest(newAccount, func(context.Context) ([]app.NASEntry, error) {
		close(newStarted)
		<-newRelease
		_ = keeper.Set("webdav-music", []byte(`{"Folder":"https://new.example/music/","Username":"new","Password":"secret"}`))
		return []app.NASEntry{{Name: "New Song.flac"}}, nil
	})
	<-newStarted
	close(keeper.deleteRelease)
	waitNAS(t, s, "old disconnect cache reconciliation", func() bool {
		_, accountCached := s.loads["nas-account"]
		_, indexCached := s.loads["nas-index"]
		return !accountCached && !indexCached
	})
	if s.nas.cancel == nil {
		t.Fatal("old disconnect cleared the newer account request handle")
	}
	if s.nas.account != oldAccount {
		t.Errorf("old disconnect changed current account state: %+v", s.nas.account)
	}
	close(newRelease)
	waitNAS(t, s, "new account completion", func() bool {
		return s.nas.cancel == nil && s.nas.account == newAccount &&
			len(s.nas.entries) == 1 && s.nas.entries[0].Name == "New Song.flac"
	})
	if s.loads["nas-index"] != nil {
		t.Error("new account mutation did not invalidate cached index")
	}
}
