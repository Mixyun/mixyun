package secrets

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

type memKeeper struct {
	data        map[string][]byte
	unavailable bool
}

func (m *memKeeper) Get(key string) ([]byte, error) {
	if m.unavailable {
		return nil, errors.ErrUnsupported
	}
	v, ok := m.data[key]
	if !ok {
		return nil, ErrNotFound
	}
	return append([]byte(nil), v...), nil
}

func (m *memKeeper) Set(key string, value []byte) error {
	if m.unavailable {
		return errors.ErrUnsupported
	}
	if m.data == nil {
		m.data = map[string][]byte{}
	}
	m.data[key] = append([]byte(nil), value...)
	return nil
}

func (m *memKeeper) Delete(key string) error {
	if m.unavailable {
		return errors.ErrUnsupported
	}
	delete(m.data, key)
	return nil
}

type xorSealer struct{}

func (xorSealer) protect(data, purpose []byte) ([]byte, error) {
	out := make([]byte, len(data))
	for i := range data {
		out[i] = data[i] ^ purpose[i%len(purpose)]
	}
	return out, nil
}

func (xorSealer) unprotect(sealed, purpose []byte) ([]byte, error) {
	return (xorSealer{}).protect(sealed, purpose)
}

func TestStoreFallbackAndMigration(t *testing.T) {
	dir := t.TempDir()
	k := &memKeeper{unavailable: true}
	st := NewStoreWith(dir, KeySpotify, "spotify-token.json", "spotify-token.dpapi", k, nil)

	// Save while keyring is unavailable -> writes plain file.
	if err := st.Save([]byte(`"cookie-123"`)); err != nil {
		t.Fatalf("Save fallback failed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "spotify-token.json")); err != nil {
		t.Fatalf("expected plain fallback file: %v", err)
	}
	got, err := st.Load()
	if err != nil || string(got) != `"cookie-123"` {
		t.Fatalf("Load fallback = %q, %v", got, err)
	}

	// Keyring comes back -> Load migrates plain file into keyring and deletes plain file.
	k.unavailable = false
	got, err = st.Load()
	if err != nil || string(got) != `"cookie-123"` {
		t.Fatalf("Load after keyring recovery = %q, %v", got, err)
	}
	if _, err := os.Stat(filepath.Join(dir, "spotify-token.json")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected plain file removed after migration, err=%v", err)
	}
	if string(k.data[KeySpotify]) != `"cookie-123"` {
		t.Fatalf("expected value in keeper, got %q", k.data[KeySpotify])
	}

	// Clear removes from keeper.
	if err := st.Clear(); err != nil {
		t.Fatalf("Clear failed: %v", err)
	}
	if _, err := st.Load(); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound after Clear, got %v", err)
	}
}

func TestStoreSealedFallback(t *testing.T) {
	dir := t.TempDir()
	k := &memKeeper{unavailable: true}
	st := NewStoreWith(dir, KeySpotify, "spotify-token.json", "spotify-token.dpapi", k, xorSealer{})

	if err := st.Save([]byte(`{"access_token":"abc"}`)); err != nil {
		t.Fatalf("Save sealed failed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "spotify-token.dpapi")); err != nil {
		t.Fatalf("expected sealed file: %v", err)
	}
	got, err := st.Load()
	if err != nil || string(got) != `{"access_token":"abc"}` {
		t.Fatalf("Load sealed = %q, %v", got, err)
	}
}

func TestLoadYouTubeSessionEncryptedAndPlain(t *testing.T) {
	dir := t.TempDir()
	k := &memKeeper{data: map[string][]byte{}}

	// Encrypted youtube-session.bin with AES-GCM key in keeper.
	key := make([]byte, 32)
	_, _ = rand.Read(key)
	k.data[KeyYouTube] = key

	payload, _ := json.Marshal(ytSessionFile{
		Cookies:  []ytCookie{{Name: "SAPISID", Value: "secret-val", Domain: ".youtube.com"}},
		AuthUser: 1,
	})
	block, _ := aes.NewCipher(key)
	gcm, _ := cipher.NewGCM(block)
	nonce := make([]byte, gcm.NonceSize())
	_, _ = rand.Read(nonce)
	sealed := gcm.Seal(nonce, nonce, payload, nil)
	if err := os.WriteFile(filepath.Join(dir, "youtube-session.bin"), sealed, 0o600); err != nil {
		t.Fatal(err)
	}

	sess, err := LoadYouTubeSession(dir, k)
	if err != nil {
		t.Fatalf("LoadYouTubeSession encrypted failed: %v", err)
	}
	if sess.AuthUser != 1 || len(sess.Cookies) != 1 || sess.Cookies[0].Name != "SAPISID" || sess.Cookies[0].Value != "secret-val" {
		t.Fatalf("unexpected YouTube session: %+v", sess)
	}

	// Plain array fallback youtube-session.json.
	dir2 := t.TempDir()
	plain, _ := json.Marshal([]ytCookie{{Name: "__Secure-3PAPISID", Value: "plain-val"}})
	if err := os.WriteFile(filepath.Join(dir2, "youtube-session.json"), plain, 0o600); err != nil {
		t.Fatal(err)
	}
	sess2, err := LoadYouTubeSession(dir2, &memKeeper{unavailable: true})
	if err != nil || len(sess2.Cookies) != 1 || !bytes.Equal([]byte(sess2.Cookies[0].Value), []byte("plain-val")) {
		t.Fatalf("LoadYouTubeSession plain failed: %+v, %v", sess2, err)
	}
}
