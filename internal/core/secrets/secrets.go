// Package secrets provides MyGo-free access to the same OS credential store
// entries and file fallbacks that Mixyun's desktop app uses via mygo.Secrets.
package secrets

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sync"

	"github.com/fzn0x/mixmusic/internal/core/paths"
	"github.com/fzn0x/mixmusic/internal/store"
)

// DefaultService is the service name under which Mixyun stores credentials,
// matching mygo.config.ts's identifier ("app.mixmusic.desktop").
const DefaultService = paths.AppIdentifier

// Secret keys and fallback filenames matching internal/app.
const (
	KeyNetEase      = "netease-session"
	KeyNavidrome    = "navidrome"
	KeyJellyfin     = "jellyfin"
	KeySpotify      = "spotify-token"
	KeyRemote       = "remote control key"
	KeyYouTube      = "youtube-session-key"
	KeyLastFM       = "lastfm"
	KeyListenBrainz = "listenbrainz"
	KeyLyricsLLM    = "lyrics-llm-key"
)

// ErrNotFound reports that no secret is stored under the requested key.
var ErrNotFound = errors.New("secret not found")

// Keeper is the OS credential store backend (Secret Service on Linux,
// Keychain on macOS, Credential Manager on Windows).
type Keeper interface {
	Get(key string) ([]byte, error)
	Set(key string, value []byte) error
	Delete(key string) error
}

// sealer encrypts/decrypts a secret for the current OS user when the system
// credential store is unavailable (DPAPI on Windows).
type sealer interface {
	protect(data, purpose []byte) ([]byte, error)
	unprotect(sealed, purpose []byte) ([]byte, error)
}

// Store keeps a single secret in the OS credential store with the same file
// fallbacks (DPAPI on Windows, 0600 plain file on Unix without a keyring) and
// migration behavior as internal/app's secretStore.
type Store struct {
	key    string
	plain  string
	sealed string
	keep   Keeper
	seal   sealer

	mu   sync.Mutex
	told map[string]bool
}

// NewStore creates a Store backed by the default OS Keeper for DefaultService.
func NewStore(dir, key, plain, sealed string) *Store {
	return NewStoreWith(dir, key, plain, sealed, SystemKeeper(DefaultService), userSealer)
}

// NewStoreWith creates a Store with an explicit Keeper and sealer (for tests).
func NewStoreWith(dir, key, plain, sealed string, keep Keeper, seal sealer) *Store {
	s := &Store{key: key, keep: keep, seal: seal}
	if plain != "" {
		s.plain = filepath.Join(dir, plain)
	}
	if seal != nil && sealed != "" {
		s.sealed = filepath.Join(dir, sealed)
	}
	return s
}

// NewStoreWithKeeper is NewStore with an explicit Keeper, keeping the
// platform's sealer for its file fallback.
func NewStoreWithKeeper(dir, key, plain, sealed string, keep Keeper) *Store {
	return NewStoreWith(dir, key, plain, sealed, keep, userSealer)
}

func (s *Store) purpose() []byte { return []byte("MixMusic " + s.key) }

// Load returns the secret or ErrNotFound.
func (s *Store) Load() ([]byte, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	kept, err := s.keep.Get(s.key)
	notFound := errors.Is(err, ErrNotFound)
	if err != nil && !notFound && !unavailable(err) {
		return nil, err
	}
	if data, ok := s.readSealed(); ok {
		if err == nil || notFound {
			if serr := s.keep.Set(s.key, data); serr == nil {
				removeFile(s.sealed)
			}
		}
		removeFile(s.plain)
		return data, nil
	}
	if err == nil {
		removeFile(s.plain)
		return kept, nil
	}
	if s.plain != "" {
		data, rerr := os.ReadFile(s.plain)
		switch {
		case rerr == nil:
			if s.seal != nil || notFound {
				if serr := s.save(data); serr != nil {
					log.Printf("mixyun: moving %s: %v", filepath.Base(s.plain), serr)
				}
			}
			return data, nil
		case !errors.Is(rerr, os.ErrNotExist):
			return nil, rerr
		}
	}
	if s.seal != nil || unavailable(err) {
		return nil, ErrNotFound
	}
	return nil, err
}

// Save stores data in the credential store, falling back to sealed or plain
// files when unavailable.
func (s *Store) Save(data []byte) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.save(data)
}

func (s *Store) save(data []byte) error {
	err := s.keep.Set(s.key, data)
	switch {
	case err == nil:
		removeFile(s.sealed)
		removeFile(s.plain)
		return nil
	case !unavailable(err):
		return err
	case s.seal != nil:
		if serr := s.writeSealed(data); serr != nil {
			return fmt.Errorf("secrets: seal %s: %w", s.key, serr)
		}
		removeFile(s.plain)
		return nil
	case s.plain != "":
		return store.WriteFile(s.plain, data)
	}
	return err
}

// Clear removes the secret from the credential store and any fallback files.
func (s *Store) Clear() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	err := s.keep.Delete(s.key)
	if errors.Is(err, ErrNotFound) || unavailable(err) {
		err = nil
	}
	for _, f := range []string{s.sealed, s.plain} {
		if f == "" {
			continue
		}
		if rmErr := os.Remove(f); rmErr != nil && !errors.Is(rmErr, os.ErrNotExist) {
			err = errors.Join(err, rmErr)
		}
	}
	return err
}

func (s *Store) readSealed() ([]byte, bool) {
	if s.seal == nil || s.sealed == "" {
		return nil, false
	}
	sealed, err := os.ReadFile(s.sealed)
	if err != nil {
		return nil, false
	}
	data, err := s.seal.unprotect(sealed, s.purpose())
	if err != nil {
		return nil, false
	}
	return data, true
}

func (s *Store) writeSealed(data []byte) error {
	sealed, err := s.seal.protect(data, s.purpose())
	if err != nil {
		return err
	}
	return store.WriteFile(s.sealed, sealed)
}

func removeFile(f string) {
	if f == "" {
		return
	}
	_ = os.Remove(f)
}

// JSON is a typed JSON secret stored in a Store.
type JSON[T any] struct{ Store *Store }

func (j JSON[T]) Load() (T, error) {
	var v T
	data, err := j.Store.Load()
	if err != nil {
		return v, err
	}
	return v, json.Unmarshal(data, &v)
}

func (j JSON[T]) Save(v T) error {
	data, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return j.Store.Save(data)
}

func (j JSON[T]) Clear() error { return j.Store.Clear() }
