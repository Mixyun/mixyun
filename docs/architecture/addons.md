# Add-ons

- **`internal/addons`** validates theme and plugin manifests (`PluginAPI = 2`,
  `apiMin`/`apiMax`, declared permissions), lists built-in (`builtin/`) and
  installed add-ons, and installs/updates/uninstalls add-ons from an HTTPS
  registry (by default `Shizuku11451/mixyun-plugins`, with custom HTTPS
  registry verification, offline toggle, staged installs, `.registry-sources.json`
  provenance tracking, and SHA-256 checksum verification when supplied).
- **`internal/colorfile`** reads the colours of pywal's `colors.json`,
  matugen's JSON, Mixyun's matugen template and a `theme.json`, telling
  them apart by what they hold; `internal/app/colorfile.go` follows the
  file the settings name with MyGo's file watch, and keeps the colours it
  read last while the file is half written.
- **`internal/plugins`** runs each enabled plugin in an isolated
  [sobek](https://github.com/grafana/sobek) ECMAScript runtime on a
  dedicated goroutine/event loop: ES modules, `console`, timers, `atob`/`btoa`,
  `fetch` (with `headers.getSetCookie()`, redirect handling, and cross-origin
  credential stripping), `api.crypto` (MD5, SHA-256, AES CBC/ECB, RSA,
  `modPow`, `randomBytes`), `api.lyrics.registerProvider`, `api.sources.register`,
  and the UI/player/catalog/storage API built in `api.ts` over Go natives.
  The host enforces declared permissions (`playback`, `network`, `storage`,
  `notifications`) at every API call and stops plugins cleanly on disable or
  quit (`Host.Close`, waiting up to 3 seconds before interrupting).
- **`internal/pluginsources`** owns the runtime registry of plugin music
  sources (`plugin:<plugin>/<source>`), enforces public-HTTPS host
  allowlists, validates resolved audio headers (`Referer`, `Origin`,
  `User-Agent`) and track identity, holds opaque 32-hex stream tokens for
  range-based playback, and exposes native-slot hooks (`Auth`/`QR`,
  `Library`, `Home`, `Roam`/`RoamTags`) to both `cmd/mixyun` and
  `cmd/mixyun-tui`.
