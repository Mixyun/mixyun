package gitsync

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/mixyun/mixyun/internal/store"
)

// The folders a sync keeps in the data folder, which neither sync nor go
// into backups: the copy of the last sync, and the copies a merge
// couldn't keep in place.
const (
	BaseDir      = "sync-base"
	ConflictsDir = "sync-conflicts"
	stateFile    = ".sync-state.json"
)

// maxTries is how many times a sync reads the repository again, as other
// computers push meanwhile, before it gives up until the next.
const maxTries = 5

// Syncer syncs a data folder through a repository.
type Syncer struct {
	// Dir is the data folder.
	Dir    string
	Remote Remote
	// Queue syncs the queue, which some carry from computer to computer
	// and some keep on each.
	Queue bool
	// Computer names this computer in the commits.
	Computer string
	// Now is time.Now: tests replace it.
	Now func() time.Time
	// Hold, when set, tells the files this sync leaves as they are, here
	// and in the repository, as the queue and the add-ons while the app,
	// which loaded them, runs: the copy of the last sync keeps them, for
	// a later sync to merge.
	Hold func(p string) bool
	// Prepare, when set, runs before each try reads the data folder: the
	// app saves what it holds back.
	Prepare func() error
	// Write, when set, puts data in place of the file p of the data
	// folder, or removes it for nil, unless the file no longer holds was,
	// nil for none, which fails with ErrChanged: the app writes through
	// the stores that hold the files, which take them in. WriteFile when
	// nil.
	Write func(p string, was, data []byte) error
}

// ErrChanged is a file the app changed while a sync merged it: the sync
// merges again.
var ErrChanged = errors.New("gitsync: the file changed meanwhile")

// Result is what a sync did.
type Result struct {
	// Commit is the commit the repository and the data folder are at.
	Commit string
	// Pulled are the files the sync changed here, and Pushed those it
	// changed in the repository, by their paths in the data folder.
	Pulled, Pushed []string
	// Conflicts are the files that changed on both sides and couldn't
	// merge: the repository's or this computer's copy won, and the other
	// is kept in the data folder's sync-conflicts.
	Conflicts []Conflict
	// Skipped are the files too big to sync.
	Skipped []string
	// First tells that this computer synced through the repository for the
	// first time, which merges both sides whole.
	First bool
}

// Conflict is a file that changed on both sides and couldn't merge.
type Conflict struct {
	Path string
	// Kept is where the copy that lost is kept, a path in the data
	// folder.
	Kept string
}

// state is what the copy of the last sync tells of itself.
type state struct {
	Remote string    `json:"remote"`
	Commit string    `json:"commit"`
	Synced time.Time `json:"synced"`
}

// Preview returns what a sync would do now, writing nothing: for a first
// sync, to show what each side adds.
func (s *Syncer) Preview(ctx context.Context) (Result, error) {
	res, _, err := s.plan(ctx)
	return res, err
}

// Sync syncs the data folder through the repository. It writes the data
// folder only once the repository took the merge: a sync that fails
// leaves it as it was.
func (s *Syncer) Sync(ctx context.Context) (Result, error) {
	for try := 0; ; try++ {
		res, p, err := s.plan(ctx)
		if err != nil {
			return res, err
		}
		if p.push {
			head, err := s.Remote.Push(ctx, p.head, p.tree, p.blobs, s.message(res.Pushed))
			if errors.Is(err, ErrMoved) && try+1 < maxTries {
				continue
			}
			if err != nil {
				return res, err
			}
			p.head = head
		}
		res.Commit = p.head.SHA
		err = s.apply(p, res)
		if errors.Is(err, ErrChanged) && try+1 < maxTries {
			// The repository holds this computer's files as they were
			// read: the next try merges what changed since.
			continue
		}
		if err != nil {
			return res, err
		}
		return res, nil
	}
}

// plan is a sync merged, before anything is written.
type plan struct {
	head  Head
	push  bool
	tree  []Entry
	blobs map[string][]byte
	// merged are the synced files as they are after the sync; local and
	// rawSettings this computer's, before; losers the copies that lost;
	// held the copy of the last sync of the files held.
	merged map[string][]byte
	held   map[string][]byte
	// empty are the files of the app's that were empty, read as none.
	empty       map[string]bool
	local       map[string]File
	rawSettings []byte
	losers      map[string][]byte
}

func (s *Syncer) plan(ctx context.Context) (Result, plan, error) {
	var res Result
	if s.Prepare != nil {
		if err := s.Prepare(); err != nil {
			return res, plan{}, err
		}
	}
	head, err := s.Remote.Head(ctx)
	if err != nil {
		return res, plan{}, err
	}
	local, rawSettings, skipped, empty, err := s.readLocal()
	if err != nil {
		return res, plan{}, err
	}
	res.Skipped = skipped
	base, st, err := s.readBase()
	if err != nil {
		return res, plan{}, err
	}
	res.First = st.Commit == ""
	if _, dav := s.Remote.(*WebDAV); dav && !res.First && head.SHA == "" {
		return res, plan{}, ErrDAVVersion
	}
	held := map[string][]byte{}
	for p, data := range base {
		if !s.synced(p) {
			held[p] = data
			delete(base, p)
		}
	}
	// The repository's files, read where they aren't those of the last
	// sync, and its others, which the sync leaves as they are.
	entries, err := s.Remote.Tree(ctx, head)
	if err != nil {
		return res, plan{}, err
	}
	remote := map[string][]byte{}
	var foreign []Entry
	known := map[string][]byte{}
	for _, data := range base {
		known[blobSHA(data)] = data
	}
	for _, f := range local {
		known[blobSHA(f.Data)] = f.Data
	}
	for _, e := range entries {
		if e.Type != "blob" || !s.synced(e.Path) || slices.Contains(skipped, e.Path) {
			foreign = append(foreign, e)
			continue
		}
		data, ok := known[e.SHA]
		if !ok {
			if data, err = s.Remote.Blob(ctx, e.SHA); err != nil {
				return res, plan{}, err
			}
		}
		if e.Path == SettingsFile {
			data = stripSettings(data)
		}
		remote[e.Path] = data
	}
	m := merger{}
	paths := map[string]bool{}
	for _, side := range []map[string][]byte{base, remote} {
		for p := range side {
			paths[p] = true
		}
	}
	for p := range local {
		paths[p] = true
	}
	p := plan{head: head, held: held, empty: empty, merged: map[string][]byte{}, local: local, rawSettings: rawSettings, losers: map[string][]byte{}, blobs: map[string][]byte{}}
	for _, path := range sortedKeys(paths) {
		b, l, r := maybe(base, path), version{}, maybe(remote, path)
		if f, ok := local[path]; ok {
			l = have(f.Data)
		}
		here := l
		if !l.ok && core(path) {
			// The app's own files go missing as one that didn't read is
			// kept aside, never as the user removes them: the repository's
			// comes back, rather than the file going on every computer.
			l = b
		}
		// Without a copy of the last sync, a computer joins what the
		// repository holds: where both sides have a file and nothing
		// merges it, the repository's wins.
		m.localNewer = !res.First && local[path].Mod.After(head.Time)
		out, loser, err := m.file(path, b, l, r)
		if err != nil {
			return res, plan{}, fmt.Errorf("gitsync: merging %s: %w", path, err)
		}
		if out.ok {
			p.merged[path] = out.data
		}
		if loser != nil && loser.ok {
			p.losers[path] = loser.data
		}
		if !sameVersion(path, out, r) {
			res.Pushed = append(res.Pushed, path)
		}
		if !sameVersion(path, out, here) {
			res.Pulled = append(res.Pulled, path)
		}
	}
	p.push = head.SHA == "" || len(res.Pushed) > 0
	if p.push {
		p.tree = foreign
		if !slices.ContainsFunc(foreign, func(e Entry) bool { return e.Path == ReadmeFile }) {
			p.tree = append(p.tree, Entry{Path: ReadmeFile, SHA: blobSHA([]byte(readme))})
			p.blobs[blobSHA([]byte(readme))] = []byte(readme)
		}
		inRemote := map[string]bool{}
		for _, e := range entries {
			inRemote[e.SHA] = true
		}
		for _, path := range sortedKeys(p.merged) {
			data := p.merged[path]
			sha := blobSHA(data)
			p.tree = append(p.tree, Entry{Path: path, SHA: sha})
			if !inRemote[sha] {
				p.blobs[sha] = data
			}
		}
		if head.SHA == "" {
			// GitHub starts the repository with the README itself.
			delete(p.blobs, blobSHA([]byte(readme)))
		}
	}
	for _, path := range sortedKeys(p.losers) {
		res.Conflicts = append(res.Conflicts, Conflict{Path: path, Kept: s.keptPath(path)})
	}
	return res, p, nil
}

// core tells whether p is one of the app's own files, rather than one of
// the add-ons' or the covers'.
func core(p string) bool { return !strings.Contains(p, "/") }

// maybe is side's version of the file p.
func maybe(side map[string][]byte, p string) version {
	if data, ok := side[p]; ok {
		return have(data)
	}
	return version{}
}

// sameVersion tells whether a and b are the same version of the file p.
func sameVersion(p string, a, b version) bool {
	return a.ok == b.ok && (!a.ok || sameFile(p, a.data, b.data))
}

// synced tells whether the file p syncs, by this computer's choices.
func (s *Syncer) synced(p string) bool {
	return Synced(p, s.Queue) && (s.Hold == nil || !s.Hold(p))
}

// message is the commit message of a sync that changed the files pushed.
func (s *Syncer) message(pushed []string) string {
	who := s.Computer
	if who == "" {
		who = "a computer"
	}
	msg := "Sync from " + who
	if len(pushed) == 0 {
		return msg
	}
	parts := []string{}
	for _, p := range pushed {
		part, _, _ := strings.Cut(p, "/")
		if !slices.Contains(parts, part) {
			parts = append(parts, part)
		}
	}
	return msg + "\n\n" + strings.Join(parts, ", ")
}

// now is the time of the sync.
func (s *Syncer) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

// keptPath is where the copy of the file p that lost is kept, in the data
// folder.
func (s *Syncer) keptPath(p string) string {
	return path.Join(ConflictsDir, s.now().UTC().Format("2006-01-02T150405Z"), p)
}

// apply writes the sync to the data folder: the files it changed, the
// copies that lost aside, and the copy of the sync, the next one's base.
func (s *Syncer) apply(p plan, res Result) error {
	for _, c := range res.Conflicts {
		if err := store.WriteFile(s.abs(c.Kept), p.losers[c.Path]); err != nil {
			return err
		}
	}
	write := s.Write
	if write == nil {
		write = s.WriteFile
	}
	for _, path := range res.Pulled {
		var was []byte
		if p.empty[path] {
			was = []byte{}
		}
		if f, ok := p.local[path]; ok {
			was = f.Data
			if path == SettingsFile {
				was = p.rawSettings
			}
		}
		data, ok := p.merged[path]
		if ok && path == SettingsFile {
			data = withLocalSettings(data, p.rawSettings)
		}
		if !ok {
			data = nil
		} else if data == nil {
			data = []byte{}
		}
		if err := write(path, was, data); err != nil {
			return err
		}
	}
	base := p.merged
	for path, data := range p.held {
		base[path] = data
	}
	return s.writeBase(base, state{Remote: s.Remote.ID(), Commit: res.Commit, Synced: s.now()})
}

// WriteFile puts data in place of the file p of the data folder, or
// removes it for nil, unless it no longer holds was, nil for none, which
// fails with ErrChanged.
func (s *Syncer) WriteFile(p string, was, data []byte) error {
	abs := s.abs(p)
	now, err := store.ReadFile(abs)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		if was != nil {
			return ErrChanged
		}
	case err != nil:
		return err
	case was == nil || !bytes.Equal(now, was):
		return ErrChanged
	}
	if data == nil {
		if err := os.Remove(abs); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		return nil
	}
	return store.WriteFile(abs, data)
}

// abs is the file p of the data folder.
func (s *Syncer) abs(p string) string { return filepath.Join(s.Dir, filepath.FromSlash(p)) }

// readLocal reads the files of the data folder that sync, settings.json
// without this computer's own settings, which raw keeps as they are.
func (s *Syncer) readLocal() (files map[string]File, raw []byte, skipped []string, empty map[string]bool, err error) {
	files, empty = map[string]File{}, map[string]bool{}
	for _, part := range Parts {
		root := s.abs(part)
		err := filepath.WalkDir(root, func(abs string, d fs.DirEntry, err error) error {
			if errors.Is(err, fs.ErrNotExist) && abs == root {
				return nil
			}
			if err != nil {
				return err
			}
			if !d.Type().IsRegular() {
				return nil
			}
			rel, err := filepath.Rel(s.Dir, abs)
			if err != nil {
				return err
			}
			p := filepath.ToSlash(rel)
			if !s.synced(p) {
				return nil
			}
			info, err := d.Info()
			if err != nil {
				return err
			}
			if info.Size() > MaxFileSize {
				skipped = append(skipped, p)
				return nil
			}
			if info.Size() == 0 && core(p) {
				// An empty file of the app's, as the play log of a new
				// install, holds nothing: it is as good as none.
				empty[p] = true
				return nil
			}
			data, err := store.ReadFile(abs)
			if err != nil {
				return err
			}
			if p == SettingsFile {
				raw = data
				data = stripSettings(data)
			}
			files[p] = File{Data: data, Mod: info.ModTime()}
			return nil
		})
		if err != nil {
			return nil, nil, nil, nil, err
		}
	}
	return files, raw, skipped, empty, nil
}

// readBase reads the copy of the last sync, none where it was of another
// repository.
func (s *Syncer) readBase() (map[string][]byte, state, error) {
	root := s.abs(BaseDir)
	var st state
	data, err := os.ReadFile(filepath.Join(root, stateFile))
	if errors.Is(err, fs.ErrNotExist) {
		return map[string][]byte{}, st, nil
	}
	if err != nil {
		return nil, st, err
	}
	if json.Unmarshal(data, &st) != nil || st.Remote != s.Remote.ID() {
		return map[string][]byte{}, state{}, nil
	}
	files := map[string][]byte{}
	err = filepath.WalkDir(root, func(abs string, d fs.DirEntry, err error) error {
		if err != nil || !d.Type().IsRegular() {
			return err
		}
		rel, err := filepath.Rel(root, abs)
		if err != nil {
			return err
		}
		p := filepath.ToSlash(rel)
		if p == stateFile || !Synced(p, true) {
			return nil
		}
		data, err := os.ReadFile(abs)
		if err != nil {
			return err
		}
		files[p] = data
		return nil
	})
	if err != nil {
		return nil, state{}, err
	}
	return files, st, nil
}

// writeBase keeps files as the copy of the sync st: written beside the
// last, then put in its place.
func (s *Syncer) writeBase(files map[string][]byte, st state) error {
	root := s.abs(BaseDir)
	next, err := os.MkdirTemp(s.Dir, "."+BaseDir+"-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(next)
	for p, data := range files {
		dst := filepath.Join(next, filepath.FromSlash(p))
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(dst, data, 0o600); err != nil {
			return err
		}
	}
	data, err := json.Marshal(st)
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(next, stateFile), data, 0o600); err != nil {
		return err
	}
	if err := os.RemoveAll(root); err != nil {
		return err
	}
	return os.Rename(next, root)
}

// stripSettings is settings.json without the settings of one computer, as
// the repository keeps it. Settings that don't read stay as they are.
func stripSettings(data []byte) []byte {
	m, err := object(data)
	if err != nil {
		return data
	}
	changed := false
	for _, k := range LocalSettings {
		if _, ok := m[k]; ok {
			delete(m, k)
			changed = true
		}
	}
	if !changed {
		return data
	}
	out, err := encode(m)
	if err != nil {
		return data
	}
	return out
}

// withLocalSettings is the merged settings.json, with this computer's own
// settings from raw, its settings.json before the sync.
func withLocalSettings(merged, raw []byte) []byte {
	m, err := object(merged)
	if err != nil {
		return merged
	}
	own, err := object(raw)
	if err != nil {
		return merged
	}
	for _, k := range LocalSettings {
		if v, ok := own[k]; ok {
			m[k] = v
		}
	}
	out, err := encode(m)
	if err != nil {
		return merged
	}
	return out
}
