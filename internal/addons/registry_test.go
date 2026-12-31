package addons

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mixyun/mixyun/internal/settings"
)

// registryServer serves a registry listing the theme "ocean" and the
// plugin "hello", whose files are those of files.
func registryServer(t *testing.T, files map[string]string) *httptest.Server {
	t.Helper()
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/community/registry.json" {
			w.Write([]byte(`{"version": 1,
				"themes": [
					{"id": "ocean", "name": "Ocean", "version": "1.0.0", "author": "A", "path": "themes/ocean", "files": ["theme.json", "theme.css"]},
					{"id": "bad", "name": "Bad", "version": "1.0.0", "author": "A", "path": "../../etc", "files": ["theme.json"]}
				],
				"plugins": [{"id": "hello", "name": "Hello", "version": "1.0.0", "author": "A", "path": "plugins/hello", "files": ["plugin.json", "index.js"]}]}`))
			return
		}
		data, ok := files[strings.TrimPrefix(r.URL.Path, "/community/")]
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Write([]byte(data))
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestInstallFromRegistry(t *testing.T) {
	srv := registryServer(t, map[string]string{
		"themes/ocean/theme.json":   themeJSON("ocean"),
		"themes/ocean/theme.css":    "body{}",
		"plugins/hello/plugin.json": strings.Replace(pluginJSON, `"main"`, `"files": ["plugin.json", "index.js"], "main"`, 1),
		"plugins/hello/index.js":    "export default () => {}",
	})
	m := NewManager(t.TempDir(), nil)
	m.HTTP = srv.Client()
	r, err := m.FetchRegistry(context.Background(), srv.URL+"/community/registry.json")
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Themes) != 1 || r.BaseURL != srv.URL+"/community/" {
		t.Fatalf("registry = %+v", r)
	}
	if err := m.Install(context.Background(), r, KindTheme, "ocean"); err != nil {
		t.Fatal(err)
	}
	if err := m.Install(context.Background(), r, KindPlugin, "hello"); err != nil {
		t.Fatal(err)
	}
	c := m.List()
	if len(c.Themes) != 1 || len(c.Plugins) != 1 || len(c.Problems) != 0 {
		t.Errorf("installed = %+v", c)
	}
	// Installing again replaces the installed version.
	if err := m.Install(context.Background(), r, KindTheme, "ocean"); err != nil {
		t.Fatal(err)
	}
	entries, _ := os.ReadDir(filepath.Join(m.Dir, "themes"))
	if len(entries) != 1 {
		t.Errorf("leftovers: %v", entries)
	}
}

func TestInstallRejectsMismatchedManifest(t *testing.T) {
	srv := registryServer(t, map[string]string{
		"themes/ocean/theme.json": themeJSON("someone-else"),
		"themes/ocean/theme.css":  "body{}",
	})
	m := NewManager(t.TempDir(), nil)
	m.HTTP = srv.Client()
	r, err := m.FetchRegistry(context.Background(), srv.URL+"/community/registry.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := m.Install(context.Background(), r, KindTheme, "ocean"); err == nil {
		t.Fatal("installed a theme whose manifest names another")
	}
	if entries, _ := os.ReadDir(filepath.Join(m.Dir, "themes")); len(entries) != 0 {
		t.Errorf("a failed install left %v", entries)
	}
}

func TestFetchRegistryNeedsHTTPS(t *testing.T) {
	m := NewManager(t.TempDir(), nil)
	if _, err := m.FetchRegistry(context.Background(), "http://example.com/registry.json"); err == nil {
		t.Error("fetched a registry over plain HTTP")
	}
}

// TestInstallDoesNotSilentlyReplaceOtherSource keeps an add-on installed
// from one registry when another registry offers the same ID, while the
// same registry may still update it.
func TestInstallDoesNotSilentlyReplaceOtherSource(t *testing.T) {
	files := map[string]string{
		"themes/ocean/theme.json": themeJSON("ocean"),
		"themes/ocean/theme.css":  "body{}",
	}
	a := registryServer(t, files)
	b := registryServer(t, files)
	m := NewManager(t.TempDir(), nil)
	m.HTTP = a.Client()
	ra, err := m.FetchRegistry(context.Background(), a.URL+"/community/registry.json")
	if err != nil {
		t.Fatal(err)
	}
	rb, err := m.FetchRegistry(context.Background(), b.URL+"/community/registry.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := m.Install(context.Background(), ra, KindTheme, "ocean"); err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(m.Dir, "themes", "ocean", "marker")
	if err := os.WriteFile(marker, []byte("from A"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := m.Install(context.Background(), ra, KindTheme, "ocean"); err != nil {
		t.Fatalf("updating from the same registry: %v", err)
	}
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatal("a same-source update didn't replace the installed folder")
	}
	if err := os.WriteFile(marker, []byte("from A again"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := m.Install(context.Background(), rb, KindTheme, "ocean"); !errors.Is(err, ErrOtherSource) {
		t.Fatalf("installing from another registry = %v, want ErrOtherSource", err)
	}
	if data, err := os.ReadFile(marker); err != nil || string(data) != "from A again" {
		t.Fatalf("the other source replaced the installed add-on: %q, %v", data, err)
	}

	// An add-on placed in the folder by hand is never replaced silently.
	manual := NewManager(t.TempDir(), nil)
	manual.HTTP = a.Client()
	dir := filepath.Join(manual.Dir, "themes", "ocean")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "theme.json"), []byte(themeJSON("ocean")), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := manual.Install(context.Background(), ra, KindTheme, "ocean"); !errors.Is(err, ErrAlreadyInstalled) {
		t.Fatalf("installing over a hand-placed add-on = %v, want ErrAlreadyInstalled", err)
	}

	if err := m.Uninstall(KindTheme, "ocean"); err != nil {
		t.Fatal(err)
	}
	if err := m.Install(context.Background(), rb, KindTheme, "ocean"); err != nil {
		t.Fatalf("installing from another registry after removal: %v", err)
	}
}

func sha256Hex(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

// customRegistryServer serves the given registry JSON at
// /community/registry.json and files under /community/. The registry and
// file maps may be changed between requests.
func customRegistryServer(t *testing.T, registry *string, files map[string]string) *httptest.Server {
	t.Helper()
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/community/registry.json" {
			w.Write([]byte(*registry))
			return
		}
		data, ok := files[strings.TrimPrefix(r.URL.Path, "/community/")]
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Write([]byte(data))
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestFetchRegistryChecksums(t *testing.T) {
	themeJSONText := themeJSON("ocean")
	themeCSS := "body{}"
	cssSum := sha256Hex(themeCSS)
	// checksumEntries builds a registry with one valid entry whose
	// checksums cover both files, plus a legacy entry without checksums.
	valid := `{"version": 2,
		"themes": [
			{"id": "ocean", "name": "Ocean", "version": "1.0.0", "author": "A", "path": "themes/ocean",
			 "files": ["theme.json", "theme.css"], "checksums": {"theme.json": "` + sha256Hex(themeJSONText) + `", "theme.css": "` + cssSum + `"}},
			{"id": "legacy", "name": "Legacy", "version": "1.0.0", "author": "A", "path": "themes/legacy",
			 "files": ["theme.json"]}
		]}`

	badEntries := map[string]string{
		"missing checksum": `{"id": "bad", "name": "Bad", "version": "1.0.0", "author": "A", "path": "themes/bad", "files": ["theme.json", "theme.css"], "checksums": {"theme.json": "` + sha256Hex(themeJSONText) + `"}}`,
		"extra checksum":   `{"id": "bad", "name": "Bad", "version": "1.0.0", "author": "A", "path": "themes/bad", "files": ["theme.json"], "checksums": {"theme.json": "` + sha256Hex(themeJSONText) + `", "theme.css": "` + cssSum + `"}}`,
		"bad digest":       `{"id": "bad", "name": "Bad", "version": "1.0.0", "author": "A", "path": "themes/bad", "files": ["theme.json"], "checksums": {"theme.json": "abc"}}`,
		"uppercase digest": `{"id": "bad", "name": "Bad", "version": "1.0.0", "author": "A", "path": "themes/bad", "files": ["theme.json"], "checksums": {"theme.json": "` + strings.ToUpper(sha256Hex(themeJSONText)) + `"}}`,
		"unlisted file":    `{"id": "bad", "name": "Bad", "version": "1.0.0", "author": "A", "path": "themes/bad", "files": ["theme.json"], "checksums": {"theme.json": "` + sha256Hex(themeJSONText) + `", "../evil": "` + cssSum + `"}}`,
	}
	for name, entry := range badEntries {
		regJSON := `{"version": 2, "themes": [` + entry + `]}`
		srv := customRegistryServer(t, &regJSON, nil)
		m := NewManager(t.TempDir(), nil)
		m.HTTP = srv.Client()
		r, err := m.FetchRegistry(context.Background(), srv.URL+"/community/registry.json")
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if len(r.Themes) != 0 {
			t.Errorf("%s: kept invalid entry %+v", name, r.Themes)
		}
		var parsed Registry
		if err := json.Unmarshal([]byte(regJSON), &parsed); err != nil {
			t.Fatal(err)
		}
		if err := parsed.Validate(); err == nil {
			t.Errorf("%s: registry validation accepted the entry", name)
		}
	}

	srv := customRegistryServer(t, &valid, map[string]string{})
	m := NewManager(t.TempDir(), nil)
	m.HTTP = srv.Client()
	r, err := m.FetchRegistry(context.Background(), srv.URL+"/community/registry.json")
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Themes) != 2 {
		t.Fatalf("themes = %+v", r.Themes)
	}
	if got := r.Themes[0].Checksums["theme.css"]; got != cssSum {
		t.Errorf("theme.css checksum = %q, want %q", got, cssSum)
	}
	if len(r.Themes[1].Checksums) != 0 {
		t.Errorf("legacy entry got checksums: %+v", r.Themes[1].Checksums)
	}
}

func TestInstallVerifiesChecksumsAndKeepsOldVersion(t *testing.T) {
	v1Manifest := themeJSON("ocean")
	v1CSS := "body { color: red; }"
	v2Manifest := strings.Replace(themeJSON("ocean"), `"1.0.0"`, `"2.0.0"`, 1)
	v2CSS := "body { color: blue; }"
	files := map[string]string{
		"themes/ocean/theme.json": v1Manifest,
		"themes/ocean/theme.css":  v1CSS,
	}
	regJSON := fmt.Sprintf(`{"version": 2,
		"themes": [
			{"id": "ocean", "name": "Ocean", "version": "1.0.0", "author": "A", "path": "themes/ocean",
			 "files": ["theme.json", "theme.css"],
			 "checksums": {"theme.json": %q, "theme.css": %q}}
		]}`, sha256Hex(v1Manifest), sha256Hex(v1CSS))
	srv := customRegistryServer(t, &regJSON, files)
	m := NewManager(t.TempDir(), nil)
	m.HTTP = srv.Client()
	r1, err := m.FetchRegistry(context.Background(), srv.URL+"/community/registry.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := m.Install(context.Background(), r1, KindTheme, "ocean"); err != nil {
		t.Fatal(err)
	}

	// A corrupt update fails its checksum and leaves version 1 running.
	r2 := r1
	r2.Themes = append([]Entry(nil), r1.Themes...)
	r2.Themes[0].Version = "2.0.0"
	r2.Themes[0].Checksums = map[string]string{
		"theme.json": sha256Hex(v2Manifest),
		"theme.css":  sha256Hex(v2CSS),
	}
	files["themes/ocean/theme.json"] = v2Manifest
	files["themes/ocean/theme.css"] = "corrupted"
	if err := m.Install(context.Background(), r2, KindTheme, "ocean"); err == nil {
		t.Fatal("installed a theme with a corrupted file")
	} else if !strings.Contains(err.Error(), "checksum") {
		t.Fatalf("unexpected error: %v", err)
	}
	if data, err := os.ReadFile(filepath.Join(m.Dir, "themes", "ocean", "theme.css")); err != nil || string(data) != v1CSS {
		t.Fatalf("old theme.css = %q, %v", data, err)
	}
	if data, err := os.ReadFile(filepath.Join(m.Dir, "themes", "ocean", "theme.json")); err != nil || string(data) != v1Manifest {
		t.Fatalf("old theme.json = %q, %v", data, err)
	}
	c := m.List()
	if len(c.Themes) != 1 || c.Themes[0].Version != "1.0.0" || len(c.Problems) != 0 {
		t.Fatalf("installed after failed update = %+v", c)
	}
	entries, err := os.ReadDir(filepath.Join(m.Dir, "themes"))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != "ocean" {
		t.Errorf("failed update left leftovers: %v", entries)
	}

	// A corrupt fresh install leaves nothing behind.
	fresh := NewManager(t.TempDir(), nil)
	fresh.HTTP = srv.Client()
	if err := fresh.Install(context.Background(), r2, KindTheme, "ocean"); err == nil {
		t.Fatal("installed a corrupted theme")
	}
	if entries, err := os.ReadDir(filepath.Join(fresh.Dir, "themes")); err == nil && len(entries) != 0 {
		t.Errorf("failed install left %v", entries)
	}

	// The same registry entry with matching checksums updates in place.
	files["themes/ocean/theme.css"] = v2CSS
	if err := m.Install(context.Background(), r2, KindTheme, "ocean"); err != nil {
		t.Fatalf("valid update: %v", err)
	}
	if data, err := os.ReadFile(filepath.Join(m.Dir, "themes", "ocean", "theme.css")); err != nil || string(data) != v2CSS {
		t.Fatalf("updated theme.css = %q, %v", data, err)
	}

	// A legacy registry without checksums still installs.
	legacyManifest := themeJSON("legacy")
	legacyJSON := fmt.Sprintf(`{"version": 2,
		"themes": [
			{"id": "legacy", "name": "Legacy", "version": "1.0.0", "author": "A", "path": "themes/legacy",
			 "files": ["theme.json"]}
		]}`)
	legacySrv := customRegistryServer(t, &legacyJSON, map[string]string{"themes/legacy/theme.json": legacyManifest})
	legacy := NewManager(t.TempDir(), nil)
	legacy.HTTP = legacySrv.Client()
	lr, err := legacy.FetchRegistry(context.Background(), legacySrv.URL+"/community/registry.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := legacy.Install(context.Background(), lr, KindTheme, "legacy"); err != nil {
		t.Fatalf("legacy registry: %v", err)
	}
	if _, err := os.Stat(filepath.Join(legacy.Dir, "themes", "legacy", "theme.json")); err != nil {
		t.Fatalf("legacy theme not installed: %v", err)
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// TestDefaultRegistryDoesNotFallBackToUpstream keeps a failed fetch of the
// independent default registry from trying the old upstream address.
func TestDefaultRegistryDoesNotFallBackToUpstream(t *testing.T) {
	if strings.Contains(settings.DefaultRegistryURL, "fzn0x") || strings.Contains(CommunityFilesURL, "fzn0x") {
		t.Fatalf("default marketplace still uses upstream: %q %q", settings.DefaultRegistryURL, CommunityFilesURL)
	}
	if !strings.HasPrefix(settings.DefaultRegistryURL, CommunityFilesURL) {
		t.Fatalf("default registry %q is not under static base %q", settings.DefaultRegistryURL, CommunityFilesURL)
	}
	var asked []string
	m := NewManager(t.TempDir(), nil)
	m.HTTP = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		asked = append(asked, r.URL.String())
		return nil, errors.New("offline")
	})}
	if _, err := m.FetchRegistry(context.Background(), settings.DefaultRegistryURL); err == nil {
		t.Fatal("offline default registry fetched")
	}
	if len(asked) != 1 || asked[0] != settings.DefaultRegistryURL {
		t.Fatalf("requests = %v, want only the independent default registry", asked)
	}
}

// TestInstallRollsBackWhenSourceRecordWriteFails keeps the installed version
// when the source record cannot be written, and lets a retry succeed. The
// record file stays readable while its folder refuses writes, as when the
// disk or the record file is read-only.
func TestInstallRollsBackWhenSourceRecordWriteFails(t *testing.T) {
	manifest := themeJSON("ocean")
	css := "body{}"
	regJSON := fmt.Sprintf(`{"version":2,"themes":[{"id":"ocean","name":"Ocean","version":"1.0.0","author":"A","path":"themes/ocean","files":["theme.json","theme.css"],"checksums":{"theme.json":%q,"theme.css":%q}}]}`, sha256Hex(manifest), sha256Hex(css))
	files := map[string]string{"themes/ocean/theme.json": manifest, "themes/ocean/theme.css": css}
	srv := customRegistryServer(t, &regJSON, files)
	m := NewManager(t.TempDir(), nil)
	m.HTTP = srv.Client()
	r, err := m.FetchRegistry(context.Background(), srv.URL+"/community/registry.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := m.Install(context.Background(), r, KindTheme, "ocean"); err != nil {
		t.Fatal(err)
	}

	v2 := strings.Replace(manifest, `"1.0.0"`, `"2.0.0"`, 1)
	files["themes/ocean/theme.json"] = v2
	r2 := r
	r2.Themes = append([]Entry(nil), r.Themes...)
	r2.Themes[0].Version = "2.0.0"
	r2.Themes[0].Checksums = map[string]string{"theme.json": sha256Hex(v2), "theme.css": sha256Hex(css)}

	// Fail the source-record write deterministically, on every platform
	// and even when tests run as root.
	m.sourceWriteErr = errors.New("disk full")
	if err := m.Install(context.Background(), r2, KindTheme, "ocean"); err == nil {
		t.Fatal("install succeeded though the source record could not be written")
	}

	if data, err := os.ReadFile(filepath.Join(m.Dir, "themes", "ocean", "theme.json")); err != nil || string(data) != manifest {
		t.Fatalf("old version not kept: %q, %v", data, err)
	}
	if _, err := os.Stat(filepath.Join(m.Dir, "themes", "ocean.old")); !os.IsNotExist(err) {
		t.Errorf("left an .old folder: %v", err)
	}
	entries, _ := os.ReadDir(filepath.Join(m.Dir, "themes"))
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".") {
			t.Errorf("left a temporary folder %q", e.Name())
		}
	}

	m.sourceWriteErr = nil
	if err := m.Install(context.Background(), r2, KindTheme, "ocean"); err != nil {
		t.Fatalf("retry after the write failure: %v", err)
	}
	if data, err := os.ReadFile(filepath.Join(m.Dir, "themes", "ocean", "theme.json")); err != nil || string(data) != v2 {
		t.Fatalf("updated version = %q, %v", data, err)
	}
}

// gateTransport holds requests until released, then lets them reach the
// server. It makes a download block deterministically on every platform.
type gateTransport struct {
	started chan struct{}
	release chan struct{}
	base    http.RoundTripper
}

func (g *gateTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	select {
	case <-g.started:
	default:
		close(g.started)
	}
	<-g.release
	return g.base.RoundTrip(r)
}

func newGateClient(base http.RoundTripper) (*http.Client, *gateTransport) {
	g := &gateTransport{started: make(chan struct{}), release: make(chan struct{}), base: base}
	return &http.Client{Transport: g}, g
}

// TestInstallDoesNotBlockUninstallWhileDownloading installs A with a slow
// download and uninstalls B meanwhile: the uninstall, done on the UI thread,
// must not wait for the download's per-request timeout.
func TestInstallDoesNotBlockUninstallWhileDownloading(t *testing.T) {
	betaJSON := `{"version":2,"themes":[{"id":"beta","name":"Beta","version":"1.0.0","author":"A","path":"themes/beta","files":["theme.json"]}]}`
	oceanJSON := `{"version":2,"themes":[{"id":"ocean","name":"Ocean","version":"1.0.0","author":"A","path":"themes/ocean","files":["theme.json"]}]}`
	files := map[string]string{
		"themes/beta/theme.json":  themeJSON("beta"),
		"themes/ocean/theme.json": themeJSON("ocean"),
	}
	reg := betaJSON
	srv := customRegistryServer(t, &reg, files)
	m := NewManager(t.TempDir(), nil)
	m.HTTP = srv.Client()
	br, err := m.FetchRegistry(context.Background(), srv.URL+"/community/registry.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := m.Install(context.Background(), br, KindTheme, "beta"); err != nil {
		t.Fatal(err)
	}
	reg = oceanJSON
	or, err := m.FetchRegistry(context.Background(), srv.URL+"/community/registry.json")
	if err != nil {
		t.Fatal(err)
	}

	client, gate := newGateClient(srv.Client().Transport)
	m.HTTP = client
	installed := make(chan error, 1)
	go func() { installed <- m.Install(context.Background(), or, KindTheme, "ocean") }()
	<-gate.started

	uninstalled := make(chan error, 1)
	go func() { uninstalled <- m.Uninstall(KindTheme, "beta") }()
	select {
	case err := <-uninstalled:
		if err != nil {
			t.Fatalf("uninstall beta: %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("Uninstall blocked on the in-flight download")
	}

	close(gate.release)
	if err := <-installed; err != nil {
		t.Fatalf("install ocean: %v", err)
	}
	if _, err := os.Stat(filepath.Join(m.Dir, "themes", "beta")); !os.IsNotExist(err) {
		t.Errorf("beta not removed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(m.Dir, "themes", "ocean")); err != nil {
		t.Errorf("ocean not installed: %v", err)
	}
}

// TestInstallRechecksAfterDownload catches a folder placed by hand while
// the files are downloading: the commit must refuse it instead of replacing
// it after the download finishes.
func TestInstallRechecksAfterDownload(t *testing.T) {
	manifest := themeJSON("ocean")
	regJSON := fmt.Sprintf(`{"version":2,"themes":[{"id":"ocean","name":"Ocean","version":"1.0.0","author":"A","path":"themes/ocean","files":["theme.json"]}]}`)
	srv := customRegistryServer(t, &regJSON, map[string]string{"themes/ocean/theme.json": manifest})
	m := NewManager(t.TempDir(), nil)
	m.HTTP = srv.Client()
	r, err := m.FetchRegistry(context.Background(), srv.URL+"/community/registry.json")
	if err != nil {
		t.Fatal(err)
	}

	client, gate := newGateClient(srv.Client().Transport)
	m.HTTP = client
	installed := make(chan error, 1)
	go func() { installed <- m.Install(context.Background(), r, KindTheme, "ocean") }()
	<-gate.started

	dir := filepath.Join(m.Dir, "themes", "ocean")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "theme.json"), []byte("hand placed"), 0o644); err != nil {
		t.Fatal(err)
	}
	close(gate.release)
	if err := <-installed; !errors.Is(err, ErrAlreadyInstalled) {
		t.Fatalf("install = %v, want ErrAlreadyInstalled", err)
	}
	if data, _ := os.ReadFile(filepath.Join(dir, "theme.json")); string(data) != "hand placed" {
		t.Fatalf("overwrote the hand-placed add-on: %q", data)
	}
}

// TestUninstallRestoresFolderWhenSourceWriteFails stages the folder before
// dropping its record, and puts it back if the record cannot be written,
// so the disk and the UI stay consistent.
func TestUninstallRestoresFolderWhenSourceWriteFails(t *testing.T) {
	manifest := themeJSON("ocean")
	regJSON := fmt.Sprintf(`{"version":2,"themes":[{"id":"ocean","name":"Ocean","version":"1.0.0","author":"A","path":"themes/ocean","files":["theme.json"]}]}`)
	srv := customRegistryServer(t, &regJSON, map[string]string{"themes/ocean/theme.json": manifest})
	m := NewManager(t.TempDir(), nil)
	m.HTTP = srv.Client()
	r, err := m.FetchRegistry(context.Background(), srv.URL+"/community/registry.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := m.Install(context.Background(), r, KindTheme, "ocean"); err != nil {
		t.Fatal(err)
	}

	m.sourceWriteErr = errors.New("disk full")
	if err := m.Uninstall(KindTheme, "ocean"); err == nil {
		t.Fatal("uninstall succeeded though the source record could not be written")
	}
	if data, err := os.ReadFile(filepath.Join(m.Dir, "themes", "ocean", "theme.json")); err != nil || string(data) != manifest {
		t.Fatalf("folder not restored: %q, %v", data, err)
	}
	uninstalls, err := m.readUninstalls()
	if err != nil {
		t.Fatal(err)
	}
	if len(uninstalls) != 0 {
		t.Errorf("pending uninstalls left behind: %v", uninstalls)
	}
	sources, err := m.readSources()
	if err != nil {
		t.Fatal(err)
	}
	if sources["themes/ocean"] != r.SourceURL {
		t.Errorf("source record dropped: %v", sources)
	}

	m.sourceWriteErr = nil
	if err := m.Uninstall(KindTheme, "ocean"); err != nil {
		t.Fatalf("retry: %v", err)
	}
	if _, err := os.Stat(filepath.Join(m.Dir, "themes", "ocean")); !os.IsNotExist(err) {
		t.Errorf("folder not removed: %v", err)
	}
}

// TestUninstallKeepsUserBackupFolder leaves a sibling folder the user made
// alone: uninstall must not delete a fixed-name backup that may hold the
// only copy of an add-on.
func TestUninstallKeepsUserBackupFolder(t *testing.T) {
	manifest := themeJSON("ocean")
	regJSON := fmt.Sprintf(`{"version":2,"themes":[{"id":"ocean","name":"Ocean","version":"1.0.0","author":"A","path":"themes/ocean","files":["theme.json"]}]}`)
	srv := customRegistryServer(t, &regJSON, map[string]string{"themes/ocean/theme.json": manifest})
	m := NewManager(t.TempDir(), nil)
	m.HTTP = srv.Client()
	r, err := m.FetchRegistry(context.Background(), srv.URL+"/community/registry.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := m.Install(context.Background(), r, KindTheme, "ocean"); err != nil {
		t.Fatal(err)
	}
	backup := filepath.Join(m.Dir, "themes", "ocean.uninstall")
	if err := os.MkdirAll(backup, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(backup, "theme.json"), []byte("user backup"), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := m.Uninstall(KindTheme, "ocean"); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(filepath.Join(backup, "theme.json")); err != nil || string(data) != "user backup" {
		t.Fatalf("user backup was changed: %q, %v", data, err)
	}
	if _, err := os.Stat(filepath.Join(m.Dir, "themes", "ocean")); !os.IsNotExist(err) {
		t.Errorf("ocean not removed: %v", err)
	}
}

// TestUninstallAbsentAddonSucceeds removes nothing gracefully when both the
// folder and the source record are already gone.
func TestUninstallAbsentAddonSucceeds(t *testing.T) {
	m := NewManager(t.TempDir(), nil)
	if err := m.Uninstall(KindTheme, "ocean"); err != nil {
		t.Fatalf("uninstalling an absent add-on: %v", err)
	}
}

// TestUninstallReportsCleanupFailureAndRetries fails loudly when the staged
// folder cannot be removed, and a retry clears it so disk and UI agree.
func TestUninstallReportsCleanupFailureAndRetries(t *testing.T) {
	manifest := themeJSON("ocean")
	regJSON := fmt.Sprintf(`{"version":2,"themes":[{"id":"ocean","name":"Ocean","version":"1.0.0","author":"A","path":"themes/ocean","files":["theme.json"]}]}`)
	srv := customRegistryServer(t, &regJSON, map[string]string{"themes/ocean/theme.json": manifest})
	m := NewManager(t.TempDir(), nil)
	m.HTTP = srv.Client()
	r, err := m.FetchRegistry(context.Background(), srv.URL+"/community/registry.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := m.Install(context.Background(), r, KindTheme, "ocean"); err != nil {
		t.Fatal(err)
	}
	// Sibling folders sharing the staging prefix: a user's backup and an
	// in-progress install's temporary files. Neither may be removed.
	parent := filepath.Join(m.Dir, "themes")
	backup := filepath.Join(parent, ".ocean-uninstall-backup")
	inprogress := filepath.Join(parent, ".ocean-uninstall-inprogress")
	for _, d := range []string{backup, inprogress} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(d, "theme.json"), []byte("keep me"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	m.cleanupErr = errors.New("cannot remove staged folder")
	if err := m.Uninstall(KindTheme, "ocean"); err == nil {
		t.Fatal("uninstall claimed success though the staged folder remains")
	}
	sources, err := m.readSources()
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := sources["themes/ocean"]; ok {
		t.Error("source record kept after a reported uninstall")
	}
	uninstalls, err := m.readUninstalls()
	if err != nil {
		t.Fatal(err)
	}
	name, ok := uninstalls["themes/ocean"]
	if !ok || !validStagingName(name, "ocean") {
		t.Fatalf("a valid staging name wasn't recorded: %v", uninstalls)
	}
	if name != filepath.Base(name) {
		t.Fatalf("recorded a path instead of a basename: %q", name)
	}
	staged := filepath.Join(m.Dir, "themes", name)
	if _, err := os.Stat(staged); err != nil {
		t.Fatalf("recorded staging folder missing: %v", err)
	}
	kept := func(path string) {
		t.Helper()
		if data, err := os.ReadFile(filepath.Join(path, "theme.json")); err != nil || string(data) != "keep me" {
			t.Errorf("%s was removed or changed: %q, %v", path, data, err)
		}
	}
	kept(backup)
	kept(inprogress)

	m.cleanupErr = nil
	if err := m.Uninstall(KindTheme, "ocean"); err != nil {
		t.Fatalf("retry: %v", err)
	}
	uninstalls, err = m.readUninstalls()
	if err != nil {
		t.Fatal(err)
	}
	if len(uninstalls) != 0 {
		t.Errorf("pending uninstalls left after retry: %v", uninstalls)
	}
	if _, err := os.Stat(staged); !os.IsNotExist(err) {
		t.Errorf("recorded staging folder not cleared: %v", err)
	}
	kept(backup)
	kept(inprogress)
}

// TestUninstallPendingPathStaysInDataDir copies the pending-uninstall record
// into another data dir: its retry must only touch the copy's own folders,
// never the original data dir the absolute path used to name.
func TestUninstallPendingPathStaysInDataDir(t *testing.T) {
	manifest := themeJSON("ocean")
	regJSON := fmt.Sprintf(`{"version":2,"themes":[{"id":"ocean","name":"Ocean","version":"1.0.0","author":"A","path":"themes/ocean","files":["theme.json"]}]}`)
	srv := customRegistryServer(t, &regJSON, map[string]string{"themes/ocean/theme.json": manifest})
	a := NewManager(t.TempDir(), nil)
	a.HTTP = srv.Client()
	r, err := a.FetchRegistry(context.Background(), srv.URL+"/community/registry.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := a.Install(context.Background(), r, KindTheme, "ocean"); err != nil {
		t.Fatal(err)
	}
	a.cleanupErr = errors.New("cleanup failed")
	if err := a.Uninstall(KindTheme, "ocean"); err == nil {
		t.Fatal("expected the cleanup failure to be reported")
	}
	au, err := a.readUninstalls()
	if err != nil {
		t.Fatal(err)
	}
	name := au["themes/ocean"]
	if !validStagingName(name, "ocean") || name != filepath.Base(name) {
		t.Fatalf("recorded path must be a staging basename: %q", name)
	}
	stagedA := filepath.Join(a.Dir, "themes", name)
	if _, err := os.Stat(stagedA); err != nil {
		t.Fatalf("original staging folder missing: %v", err)
	}

	// Duplicate just the record into another data dir.
	bDir := t.TempDir()
	data, err := os.ReadFile(filepath.Join(a.Dir, ".registry-uninstalls.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bDir, ".registry-uninstalls.json"), data, 0o644); err != nil {
		t.Fatal(err)
	}
	b := NewManager(bDir, nil)
	b.HTTP = srv.Client()
	if err := b.Uninstall(KindTheme, "ocean"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(stagedA); err != nil {
		t.Errorf("retry in the copy deleted the original folder: %v", err)
	}
	bu, _ := b.readUninstalls()
	if len(bu) != 0 {
		t.Errorf("copy's pending record not cleared: %v", bu)
	}
}

// TestUninstallRejectsOutOfScopePendingPath refuses recorded paths that are
// absolute, escape the add-ons folder, or merely share the staging prefix.
func TestUninstallRejectsOutOfScopePendingPath(t *testing.T) {
	for _, bad := range []string{
		"/absolute/elsewhere",
		"../escape",
		"themes/other",
		".ocean-uninstall-backup",
	} {
		t.Run(bad, func(t *testing.T) {
			m := NewManager(t.TempDir(), nil)
			if err := m.writeUninstalls(map[string]string{"themes/ocean": bad}); err != nil {
				t.Fatal(err)
			}
			if err := m.Uninstall(KindTheme, "ocean"); err == nil {
				t.Fatalf("accepted out-of-scope pending path %q", bad)
			}
		})
	}
}

func TestOfficialRegistryMigration(t *testing.T) {
	m := NewManager(t.TempDir(), nil)
	const key = "plugins/hello"
	for _, old := range []string{settings.GitHubRegistryURL, settings.PersonalRegistryURL, settings.WorkersRegistryURL} {
		sources := map[string]string{key: old}
		if err := m.checkInstallable(m.Dir, sources, key, settings.DefaultRegistryURL); err != nil {
			t.Errorf("migrating %s: %v", old, err)
		}
		if err := m.checkInstallable(m.Dir, sources, key, "https://example.org/registry.json"); !errors.Is(err, ErrOtherSource) {
			t.Errorf("moving %s to a custom registry: %v", old, err)
		}
		sources[key] = old + "?custom"
		if err := m.checkInstallable(m.Dir, sources, key, settings.DefaultRegistryURL); !errors.Is(err, ErrOtherSource) {
			t.Errorf("custom registry %s: %v", sources[key], err)
		}
	}
}

func TestPluginPermissionReview(t *testing.T) {
	old := []string{"network", "storage"}
	for _, tt := range []struct {
		requested []string
		added     bool
	}{
		{nil, false},
		{[]string{"storage"}, false},
		{[]string{"storage", "network", "storage"}, false},
		{[]string{"network", "playback"}, true},
	} {
		if got := (Entry{Permissions: tt.requested}).AddsPermissions(old); got != tt.added {
			t.Errorf("permissions %v: added = %v", tt.requested, got)
		}
	}
}

func TestInstallRejectsUnlistedPermissionBeforeReplacingPlugin(t *testing.T) {
	manifest := strings.Replace(pluginJSON, `"main"`, `"permissions":["network"],"main"`, 1)
	srv := registryServer(t, map[string]string{"plugins/hello/plugin.json": manifest, "plugins/hello/index.js": "export default () => {}"})
	m := NewManager(t.TempDir(), nil)
	m.HTTP = srv.Client()
	ctx := context.Background()
	r, err := m.FetchRegistry(ctx, srv.URL+"/community/registry.json")
	if err != nil {
		t.Fatal(err)
	}
	r.Plugins[0].Permissions = []string{"network"}
	if err := m.Install(ctx, r, KindPlugin, "hello"); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(m.Dir, "plugins", "hello", "index.js")
	if err := os.WriteFile(file, []byte("installed"), 0o644); err != nil {
		t.Fatal(err)
	}
	r.Plugins[0].Permissions = nil
	if err := m.Install(ctx, r, KindPlugin, "hello"); err == nil || !strings.Contains(err.Error(), "network") {
		t.Fatalf("unlisted permission: %v", err)
	}
	if got, err := os.ReadFile(file); err != nil || string(got) != "installed" {
		t.Fatalf("previous install lost: %q, %v", got, err)
	}
}
