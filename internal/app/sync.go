package app

// Sync through a private GitHub repository (#62): internal/gitsync merges
// and pushes, and this file runs it as the app needs. A sync runs as
// Mixyun starts, before anything opens the files, for a few seconds at
// most; a few seconds after the library, the settings or the covers
// change, and every quarter of an hour, while it runs; and as it quits,
// once what waits to be saved is. While it runs, the queue and the
// add-ons, which it loaded as it started, are held: they sync as it starts
// and quits. What the app holds in memory takes in what a sync wrote
// through its stores, which take it only while it is what the sync read.

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo/netproxy"

	"github.com/fzn0x/mixmusic/internal/gitsync"
	"github.com/fzn0x/mixmusic/internal/store"
)

const (
	// syncSecret is the token's key in the credential store.
	syncSecret = "github-sync"
	// syncFile keeps the repository, this computer's choices and how the
	// last sync went: it doesn't sync.
	syncFile = "sync.json"
)

// When syncs run.
var (
	// syncStartWait is how long Mixyun waits for the sync as it starts,
	// and syncQuitWait as it quits: a slow network doesn't hold it longer.
	syncStartWait = 4 * time.Second
	syncQuitWait  = 5 * time.Second
	// syncLook is how often the files are looked at while Mixyun runs: a
	// change syncs once they rested that long. syncEvery is how often a
	// sync runs anyway, for what the other computers pushed.
	syncLook  = 5 * time.Second
	syncEvery = 15 * time.Minute
	// syncRetry is how long a sync that failed waits to try again.
	syncRetry = time.Minute
)

// syncConfig is what sync.json keeps.
type syncConfig struct {
	// Repo is the repository, owner/name: none while nothing syncs.
	Repo    string `json:"repo,omitempty"`
	DAVUser string `json:"davUser,omitempty"`
	// Queue syncs the queue.
	Queue bool `json:"queue"`
	// Synced is when the last sync went through.
	Synced time.Time `json:"synced,omitzero"`
	// Failure is why the last sync didn't go through, when it didn't, and
	// Failed when.
	Failure SyncFailure `json:"failure,omitempty"`
	Failed  time.Time   `json:"failed,omitzero"`
	// Conflicts are the files the last sync couldn't merge, where it kept
	// the copy that lost.
	Conflicts []gitsync.Conflict `json:"conflicts,omitempty"`
}

// SyncFailure tells why a sync didn't go through, for the windows to say
// in their words.
type SyncFailure string

// The failures of a sync.
const (
	SyncOK        SyncFailure = ""
	SyncPublic    SyncFailure = "public"
	SyncBadToken  SyncFailure = "token"
	SyncNoRepo    SyncFailure = "repo"
	SyncForbidden SyncFailure = "forbidden"
	SyncOffline   SyncFailure = "offline"
	SyncTooBig    SyncFailure = "too-big"
	SyncOther     SyncFailure = "other"
)

// failureOf tells the failure err is.
func failureOf(err error) SyncFailure {
	var ne net.Error
	switch {
	case err == nil:
		return SyncOK
	case errors.Is(err, gitsync.ErrPublic):
		return SyncPublic
	case errors.Is(err, gitsync.ErrBadToken):
		return SyncBadToken
	case errors.Is(err, gitsync.ErrNoRepo):
		return SyncNoRepo
	case errors.Is(err, gitsync.ErrForbidden):
		return SyncForbidden
	case errors.Is(err, gitsync.ErrTooBig):
		return SyncTooBig
	case errors.As(err, &ne), errors.Is(err, context.DeadlineExceeded):
		return SyncOffline
	}
	return SyncOther
}

// SyncError is a sync that didn't go through: Failure tells why.
type SyncError struct {
	Failure SyncFailure
	Err     error
}

func (e *SyncError) Error() string { return e.Err.Error() }
func (e *SyncError) Unwrap() error { return e.Err }

// syncer runs the syncs of the app.
type syncer struct {
	cfg   *store.File[syncConfig]
	token jsonSecret[string]
	dav   jsonSecret[davCredential]
	// remote makes the repository of a token: tests fake GitHub.
	remote func(owner, name, token string) gitsync.Remote

	// run lets one sync run at a time.
	run sync.Mutex
	// mu guards what follows: running tells that a sync runs, and seen
	// and synced are the files that start a sync as they last looked
	// and as the last sync left them; rest the files that sync but the
	// queue and the add-ons, as the last sync left them, and held those,
	// as the last sync that didn't hold them did; last is when the last
	// sync ran, or as good as.
	mu      sync.Mutex
	running bool
	seen    string
	synced  string
	rest    string
	held    string
	last    time.Time
	stop    context.CancelFunc
	quit    sync.Once
}

// openSync opens what the sync keeps, and syncs before anything else
// opens the files, for syncStartWait at most.
func (a *App) openSync() error {
	cfg, err := store.Open(filepath.Join(a.opts.DataDir, syncFile), syncConfig{Queue: true})
	if err != nil {
		return err
	}
	token := a.secretStore(a.opts.DataDir, syncSecret, "github-sync.json", "github-sync.dpapi")
	if a.opts.SyncKeeper != nil {
		token.keep = a.opts.SyncKeeper
	}
	remote := a.opts.SyncRemote
	if remote == nil {
		remote = githubRemote
	}
	dav := a.secretStore(a.opts.DataDir, "webdav-sync", "", "webdav-sync.dpapi")
	dav.keep = token.keep
	a.sync = &syncer{cfg: cfg, token: jsonSecret[string]{token}, dav: jsonSecret[davCredential]{dav}, remote: remote}
	if cfg.Get().Repo == "" {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), syncStartWait)
	defer cancel()
	if _, err := a.syncOnce(ctx, syncStart); err != nil {
		log.Printf("mixyun: syncing at startup: %v", err)
	}
	return nil
}

// githubRemote is the repository owner/name on GitHub, through the
// system's proxy.
func githubRemote(owner, name, token string) gitsync.Remote {
	return &gitsync.GitHub{Owner: owner, Name: name, Token: token,
		Client: &http.Client{Transport: netproxy.Transport(), Timeout: 2 * time.Minute}}
}

// syncWhen is when a sync runs, which tells what it holds and how it
// writes.
type syncWhen int

const (
	// syncStart runs before the app opens the files: it writes them
	// itself, and holds nothing.
	syncStart syncWhen = iota
	// syncLive runs while the app runs: it writes through the stores, and
	// holds the queue and the add-ons.
	syncLive
	// syncQuit runs once the app saved what waits: through the stores,
	// holding nothing.
	syncQuit
)

// syncOnce syncs now, once the sync that runs, if one does, is done.
func (a *App) syncOnce(ctx context.Context, when syncWhen) (gitsync.Result, error) {
	sy := a.sync
	sy.run.Lock()
	defer sy.run.Unlock()
	cfg := sy.cfg.Get()
	if cfg.Repo == "" {
		return gitsync.Result{}, nil
	}
	s, err := a.syncerOf(cfg, "", when)
	if err != nil {
		return gitsync.Result{}, a.syncFailed(err)
	}
	sy.setRunning(true)
	defer sy.setRunning(false)
	res, err := s.Sync(ctx)
	if err != nil {
		return res, a.syncFailed(err)
	}
	if err := sy.cfg.Update(func(c *syncConfig) error {
		c.Synced, c.Failure, c.Failed = time.Now(), SyncOK, time.Time{}
		if len(res.Conflicts) > 0 {
			c.Conflicts = res.Conflicts
		}
		return nil
	}); err != nil {
		log.Printf("mixmusic: keeping how the sync went: %v", err)
	}
	if len(res.Conflicts) > 0 {
		log.Printf("mixmusic: the sync couldn't merge %d files, and kept the copies that lost in %s", len(res.Conflicts), gitsync.ConflictsDir)
	}
	sy.mu.Lock()
	sy.synced = a.syncPrint(syncTriggers)
	sy.seen, sy.rest, sy.last = sy.synced, a.syncPrint(syncRest), time.Now()
	if when != syncLive {
		sy.held = a.syncPrint(syncHeld)
	}
	sy.mu.Unlock()
	notify()
	return res, nil
}

// syncFailed keeps why a sync didn't go through, and returns it as a
// SyncError.
func (a *App) syncFailed(err error) error {
	f := failureOf(err)
	if uerr := a.sync.cfg.Update(func(c *syncConfig) error {
		c.Failure, c.Failed = f, time.Now()
		return nil
	}); uerr != nil {
		log.Printf("mixmusic: keeping how the sync went: %v", uerr)
	}
	a.sync.mu.Lock()
	a.sync.last = time.Now().Add(syncRetry - syncEvery)
	a.sync.mu.Unlock()
	notify()
	return &SyncError{Failure: f, Err: err}
}

func (sy *syncer) setRunning(on bool) {
	sy.mu.Lock()
	sy.running = on
	sy.mu.Unlock()
	notify()
}

// syncerOf makes the sync of cfg, with token, or the one kept when it is
// "".
func (a *App) syncRemote(cfg syncConfig, token string) (gitsync.Remote, error) {
	if cfg.DAVUser != "" {
		if token == "" {
			kept, err := a.sync.dav.Load()
			if err != nil || kept.Folder != cfg.Repo || kept.Username != cfg.DAVUser || kept.Password == "" {
				return nil, gitsync.ErrBadToken
			}
			token = kept.Password
		}
		return gitsync.NewWebDAV(cfg.Repo, cfg.DAVUser, token, netproxy.Transport())
	}
	owner, name, ok := gitsync.ParseRepo(cfg.Repo)
	if !ok {
		return nil, fmt.Errorf("%w: %q", gitsync.ErrNoRepo, cfg.Repo)
	}
	if token == "" {
		var err error
		if token, err = a.sync.token.Load(); err != nil || token == "" {
			return nil, fmt.Errorf("%w: no token is kept (%v)", gitsync.ErrBadToken, err)
		}
	}
	return a.sync.remote(owner, name, token), nil
}

func (a *App) syncerOf(cfg syncConfig, token string, when syncWhen) (*gitsync.Syncer, error) {
	remote, err := a.syncRemote(cfg, token)
	if err != nil {
		return nil, err
	}
	computer, _ := os.Hostname()
	s := &gitsync.Syncer{Dir: a.opts.DataDir, Remote: remote, Queue: cfg.Queue, Computer: computer}
	if when == syncStart {
		return s, nil
	}
	s.Prepare = a.positions.Flush
	s.Write = func(p string, was, data []byte) error { return a.syncWrite(s, p, was, data) }
	if when == syncLive {
		s.Hold = func(p string) bool { return p == gitsync.QueueFile || strings.HasPrefix(p, gitsync.AddonsDir+"/") }
	}
	return s, nil
}

// syncWrite writes the file p a sync merged through the store that holds
// it, unless it no longer holds was: the stores' files are never removed.
func (a *App) syncWrite(s *gitsync.Syncer, p string, was, data []byte) error {
	var swap func(was, data []byte) (bool, error)
	switch p {
	case gitsync.LibraryFile:
		swap = a.library.Swap
	case gitsync.PlaysFile:
		swap = a.library.SwapPlays
	case gitsync.PositionsFile:
		swap = a.positions.Swap
	case gitsync.SettingsFile:
		swap = func(was, data []byte) (bool, error) {
			prev := a.settings.Get()
			ok, err := a.settings.Swap(was, data)
			if ok {
				a.settingsChanged(prev.Clean(), a.settings.Get().Clean(), true)
			}
			return ok, err
		}
	default:
		return s.WriteFile(p, was, data)
	}
	if data == nil {
		return nil
	}
	ok, err := swap(was, data)
	if err == nil && !ok {
		err = gitsync.ErrChanged
	}
	return err
}

// The parts of the data folder: those whose change starts a sync while
// Mixyun runs (the play log and the places of episodes, which change as
// it plays, go with the next), those such a sync holds, and the others.
var (
	syncTriggers = []string{gitsync.LibraryFile, gitsync.SettingsFile, gitsync.CoversDir}
	syncHeld     = []string{gitsync.QueueFile, gitsync.AddonsDir}
	syncRest     = []string{gitsync.SettingsFile, gitsync.LibraryFile, gitsync.PlaysFile, gitsync.PositionsFile, gitsync.CoversDir}
)

// syncPrint tells how the files of parts look: their sizes and times.
func (a *App) syncPrint(parts []string) string {
	var b strings.Builder
	for _, part := range parts {
		root := filepath.Join(a.opts.DataDir, part)
		filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
			if err != nil || !d.Type().IsRegular() {
				return nil
			}
			if info, err := d.Info(); err == nil {
				fmt.Fprintf(&b, "%s %d %d\n", p, info.Size(), info.ModTime().UnixNano())
			}
			return nil
		})
	}
	return b.String()
}

// watchSync syncs while Mixyun runs: a change once the files rested
// syncLook, and every syncEvery.
func (a *App) watchSync() {
	ctx, stop := context.WithCancel(context.Background())
	a.sync.mu.Lock()
	a.sync.stop = stop
	a.sync.mu.Unlock()
	go func() {
		tick := time.NewTicker(syncLook)
		defer tick.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-tick.C:
			}
			if a.sync.cfg.Get().Repo == "" || a.quitting.Load() {
				continue
			}
			now := a.syncPrint(syncTriggers)
			sy := a.sync
			sy.mu.Lock()
			rested := now != sy.synced && now == sy.seen
			due := time.Since(sy.last) >= syncEvery
			sy.seen = now
			sy.mu.Unlock()
			if rested || due {
				sctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
				if _, err := a.syncOnce(sctx, syncLive); err != nil {
					log.Printf("mixyun: syncing: %v", err)
				}
				cancel()
			}
		}
	}()
}

// stopSync stops the syncs while Mixyun runs, and waits for the one that
// runs, if one does.
func (a *App) stopSync() {
	sy := a.sync
	sy.mu.Lock()
	if sy.stop != nil {
		sy.stop()
	}
	sy.mu.Unlock()
	sy.run.Lock()
	sy.run.Unlock()
}

// syncOnQuit syncs as Mixyun quits, once what waits to be saved is, when
// anything changed since the last sync: for syncQuitWait at most.
func (a *App) syncOnQuit() {
	a.sync.quit.Do(func() {
		sy := a.sync
		sy.mu.Lock()
		if sy.stop != nil {
			sy.stop()
		}
		unchanged := a.syncPrint(syncRest) == sy.rest && a.syncPrint(syncHeld) == sy.held
		sy.mu.Unlock()
		if sy.cfg.Get().Repo == "" || unchanged {
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), syncQuitWait)
		defer cancel()
		if _, err := a.syncOnce(ctx, syncQuit); err != nil {
			log.Printf("mixyun: syncing at shutdown: %v", err)
		}
	})
}

// Sync is the sync through a private GitHub repository, for the windows.
type Sync struct{ a *App }

// SyncStatus is how the sync stands.
type SyncStatus struct {
	WebDAV bool
	// Repo is the repository, owner/name, "" while nothing syncs.
	Repo string
	// Queue tells that the queue syncs.
	Queue bool
	// Running tells that a sync runs.
	Running bool
	// Synced is when the last sync went through.
	Synced time.Time
	// Failure is why the last sync didn't go through, when the last try
	// failed, and Failed when.
	Failure SyncFailure
	Failed  time.Time
	// Conflicts are the files a sync couldn't merge, since the user last
	// looked.
	Conflicts []gitsync.Conflict
}

// Status tells how the sync stands.
func (s *Sync) Status() SyncStatus {
	sy := s.a.sync
	cfg := sy.cfg.Get()
	sy.mu.Lock()
	running := sy.running
	sy.mu.Unlock()
	return SyncStatus{Repo: cfg.Repo, WebDAV: cfg.DAVUser != "", Queue: cfg.Queue, Running: running, Synced: cfg.Synced, Failure: cfg.Failure, Failed: cfg.Failed, Conflicts: cfg.Conflicts}
}

// SyncPreview is what a first sync would do: the parts of the data each
// side gives the other.
type SyncPreview struct {
	// First tells that this computer never synced through the repository.
	First bool
	// FromRepo are the files the sync changes here, and ToRepo those it
	// changes in the repository.
	FromRepo, ToRepo []string
}

// Check checks that repo, owner/name or its address, can sync with token,
// and tells what a first sync would do, writing nothing.
func (s *Sync) Check(ctx context.Context, repo, token string) (SyncPreview, error) {
	a := s.a
	owner, name, ok := gitsync.ParseRepo(repo)
	if !ok {
		return SyncPreview{}, &SyncError{Failure: SyncNoRepo, Err: fmt.Errorf("%w: %q", gitsync.ErrNoRepo, repo)}
	}
	cfg := a.sync.cfg.Get()
	cfg.Repo, cfg.DAVUser = owner+"/"+name, ""
	return s.preview(ctx, cfg, strings.TrimSpace(token))
}

func (s *Sync) preview(ctx context.Context, cfg syncConfig, token string) (SyncPreview, error) {
	sy, err := s.a.syncerOf(cfg, token, syncLive)
	if err != nil {
		return SyncPreview{}, &SyncError{Failure: failureOf(err), Err: err}
	}
	res, err := sy.Preview(ctx)
	if err != nil {
		return SyncPreview{}, &SyncError{Failure: failureOf(err), Err: err}
	}
	return SyncPreview{First: res.First, FromRepo: res.Pulled, ToRepo: res.Pushed}, nil
}

// Begin keeps token, and syncs through repo from now on, at once.
func (s *Sync) Begin(ctx context.Context, repo, token string) error {
	a := s.a
	owner, name, ok := gitsync.ParseRepo(repo)
	if !ok {
		return &SyncError{Failure: SyncNoRepo, Err: fmt.Errorf("%w: %q", gitsync.ErrNoRepo, repo)}
	}
	if err := a.sync.token.Save(strings.TrimSpace(token)); err != nil {
		return err
	}
	if err := a.sync.cfg.Update(func(c *syncConfig) error {
		*c = syncConfig{Repo: owner + "/" + name, Queue: c.Queue}
		return nil
	}); err != nil {
		return err
	}
	_, err := a.syncOnce(ctx, syncLive)
	return err
}

// Now syncs at once.
func (s *Sync) Now(ctx context.Context) error {
	_, err := s.a.syncOnce(ctx, syncLive)
	return err
}

// SetQueue syncs the queue, or keeps it on this computer.
func (s *Sync) SetQueue(on bool) error {
	return s.a.sync.cfg.Update(func(c *syncConfig) error { c.Queue = on; return nil })
}

// Seen forgets the conflicts the windows told of.
func (s *Sync) Seen() error {
	return s.a.sync.cfg.Update(func(c *syncConfig) error { c.Conflicts = nil; return nil })
}

// Stop stops syncing: the token is forgotten, and the copy of the last
// sync removed. The repository and the data folder stay as they are.
func (s *Sync) Stop() error {
	a := s.a
	a.sync.run.Lock()
	defer a.sync.run.Unlock()
	cfg := a.sync.cfg.Get()
	err := a.sync.cfg.Set(syncConfig{Queue: cfg.Queue})
	clearSecret := a.sync.token.Clear
	if cfg.DAVUser != "" {
		clearSecret = a.sync.dav.Clear
	}
	if cerr := clearSecret(); cerr != nil && !errors.Is(cerr, fs.ErrNotExist) {
		err = errors.Join(err, cerr)
	}
	err = errors.Join(err, os.RemoveAll(filepath.Join(a.opts.DataDir, gitsync.BaseDir)))
	notify()
	return err
}
