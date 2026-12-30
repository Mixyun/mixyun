package secrets

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

// YouTubeSession holds the cookies and Google account index stored by the desktop app.
type YouTubeSession struct {
	Cookies  []*http.Cookie
	AuthUser int
}

type ytCookie struct {
	Name     string    `json:"name"`
	Value    string    `json:"value"`
	Domain   string    `json:"domain"`
	Path     string    `json:"path"`
	Expires  time.Time `json:"expires,omitzero"`
	Secure   bool      `json:"secure"`
	HTTPOnly bool      `json:"httpOnly"`
}

type ytSessionFile struct {
	Cookies  []ytCookie `json:"cookies"`
	AuthUser int        `json:"authUser,omitempty"`
}

// LoadYouTubeSession reads the YouTube Music cookies stored by MixYun (either
// AES-GCM encrypted youtube-session.bin with key in the OS credential store,
// or plain youtube-session.json).
func LoadYouTubeSession(dir string, keep Keeper) (YouTubeSession, error) {
	if keep == nil {
		keep = SystemKeeper(DefaultService)
	}
	keyStore := NewStoreWith(dir, KeyYouTube, "", "youtube-session-key.dpapi", keep, userSealer)
	data, err := readYouTubeBytes(dir, keyStore)
	if err != nil {
		return YouTubeSession{}, err
	}
	var kept ytSessionFile
	if trimmed := bytes.TrimSpace(data); len(trimmed) > 0 && trimmed[0] == '[' {
		err = json.Unmarshal(data, &kept.Cookies)
	} else {
		err = json.Unmarshal(data, &kept)
	}
	if err != nil {
		return YouTubeSession{}, err
	}
	cookies := make([]*http.Cookie, len(kept.Cookies))
	for i, c := range kept.Cookies {
		cookies[i] = &http.Cookie{
			Name:     c.Name,
			Value:    c.Value,
			Domain:   c.Domain,
			Path:     c.Path,
			Expires:  c.Expires,
			Secure:   c.Secure,
			HttpOnly: c.HTTPOnly,
		}
	}
	return YouTubeSession{Cookies: cookies, AuthUser: max(kept.AuthUser, 0)}, nil
}

func readYouTubeBytes(dir string, keyStore *Store) ([]byte, error) {
	if key, err := keyStore.Load(); err == nil {
		if sealed, err := os.ReadFile(filepath.Join(dir, "youtube-session.bin")); err == nil {
			return openAESGCM(key, sealed)
		} else if !errors.Is(err, os.ErrNotExist) {
			return nil, err
		}
	} else if !errors.Is(err, ErrNotFound) && !unavailable(err) {
		return nil, err
	}
	data, err := os.ReadFile(filepath.Join(dir, "youtube-session.json"))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return data, nil
}

func openAESGCM(key, sealed []byte) ([]byte, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	if len(sealed) < gcm.NonceSize() {
		return nil, errors.New("youtube session file is damaged")
	}
	return gcm.Open(nil, sealed[:gcm.NonceSize()], sealed[gcm.NonceSize():], nil)
}
