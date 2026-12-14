// Package datalock coordinates exclusive ownership of Mixyun's data folder
// between the desktop app and mixyun-tui using OS file locks (flock on Unix,
// LockFileEx on Windows) plus an instance metadata file.
package datalock

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/fzn0x/mixmusic/internal/store"
)

const (
	// KindDesktop identifies the desktop GUI application.
	KindDesktop = "desktop"
	// KindTUI identifies the terminal client.
	KindTUI = "tui"

	lockFileName = "mixyun.lock"
	infoFileName = "instance.json"
)

// ErrLocked is returned by Acquire when another process already holds the data
// directory lock.
var ErrLocked = errors.New("data directory is already in use by another Mixyun process")

// Info describes the running process that holds the data directory lock.
type Info struct {
	Kind       string    `json:"kind"`
	PID        int       `json:"pid"`
	RemoteAddr string    `json:"remoteAddr,omitempty"`
	StartedAt  time.Time `json:"startedAt,omitempty"`
}

// Lock represents an active exclusive lock on a Mixyun data directory.
type Lock struct {
	mu       sync.Mutex
	dir      string
	file     *os.File
	info     Info
	closed   bool
	infoPath string
}

// Acquire takes a non-blocking exclusive lock on dataDir for a process of kind
// (KindDesktop or KindTUI). If another process holds the lock, Acquire returns
// ErrLocked along with the current holder's Info (if readable).
func Acquire(dataDir, kind string) (*Lock, Info, error) {
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return nil, Info{}, fmt.Errorf("datalock: create dir: %w", err)
	}
	lockPath := filepath.Join(dataDir, lockFileName)
	f, err := os.OpenFile(lockPath, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, Info{}, fmt.Errorf("datalock: open %s: %w", lockPath, err)
	}
	locked, err := tryLockFile(f)
	if err != nil {
		f.Close()
		return nil, Info{}, fmt.Errorf("datalock: lock %s: %w", lockPath, err)
	}
	if !locked {
		f.Close()
		holder, _ := ReadInfo(dataDir)
		return nil, holder, ErrLocked
	}
	info := Info{
		Kind:      kind,
		PID:       os.Getpid(),
		StartedAt: time.Now().UTC(),
	}
	l := &Lock{
		dir:      dataDir,
		file:     f,
		info:     info,
		infoPath: filepath.Join(dataDir, infoFileName),
	}
	if err := l.writeInfoLocked(); err != nil {
		_ = unlockFile(f)
		_ = f.Close()
		return nil, Info{}, fmt.Errorf("datalock: write info: %w", err)
	}
	return l, info, nil
}

// Info returns a copy of this lock's metadata.
func (l *Lock) Info() Info {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.info
}

// SetRemoteAddr publishes the local internal/remote server address (for
// example "127.0.0.1:54321") so mixyun-tui can attach as a remote controller.
func (l *Lock) SetRemoteAddr(addr string) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.closed {
		return errors.New("datalock: lock is closed")
	}
	l.info.RemoteAddr = addr
	return l.writeInfoLocked()
}

// Close removes the instance metadata and releases the OS file lock.
func (l *Lock) Close() error {
	if l == nil {
		return nil
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.closed {
		return nil
	}
	l.closed = true
	if cur, err := ReadInfo(l.dir); err == nil && cur.PID == l.info.PID && cur.Kind == l.info.Kind {
		_ = os.Remove(l.infoPath)
	}
	err1 := unlockFile(l.file)
	err2 := l.file.Close()
	return errors.Join(err1, err2)
}

func (l *Lock) writeInfoLocked() error {
	data, err := json.Marshal(l.info)
	if err != nil {
		return err
	}
	return store.WriteFile(l.infoPath, data)
}

// ReadInfo reads the holder metadata file from dataDir.
func ReadInfo(dataDir string) (Info, error) {
	b, err := os.ReadFile(filepath.Join(dataDir, infoFileName))
	if err != nil {
		return Info{}, err
	}
	var info Info
	if err := json.Unmarshal(b, &info); err != nil {
		return Info{}, err
	}
	return info, nil
}

// Active checks the OS lock, since instance.json can survive a crash. Never
// create a directory or rewrite the holder's metadata while probing it.
func Active(dir string) (bool, error) {
	if _, err := os.Stat(filepath.Join(dir, infoFileName)); err != nil {
		if os.IsNotExist(err) {
			return false, nil
		}
		return false, err
	}
	f, err := os.OpenFile(filepath.Join(dir, lockFileName), os.O_RDWR, 0)
	if os.IsNotExist(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	defer f.Close()
	free, err := tryLockFile(f)
	if err != nil {
		return false, err
	}
	if free {
		return false, unlockFile(f)
	}
	return true, nil
}
