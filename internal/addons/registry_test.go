package addons

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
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
