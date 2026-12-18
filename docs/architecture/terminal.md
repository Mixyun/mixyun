# Terminal client (`cmd/mixyun-tui`)

`cmd/mixyun-tui` builds the `mixyun` binary on the same Go core as desktop
Mixyun (`internal/core`, `internal/player`, `internal/audio`,
`internal/plugins`, `internal/pluginsources`) with no GUI dependencies.

- **Single-instance lock (`internal/core/datalock`):** `mixyun` / `mixyun tui`
  acquires the data-folder lock (`KindTUI`). If no instance holds it, it
  starts `StandaloneBackend` with local audio playback, plugin host
  (`cmd/mixyun-tui/plugins.go`), MPRIS D-Bus server (`internal/core/mpris`),
  and the local control server (`internal/core/control`). If desktop Mixyun
  (`KindDesktop`) holds the lock, `cmd/mixyun-tui/remote.go` attaches as a
  `RemoteBackend` over `internal/remote` using the desktop instance's
  ephemeral Ed25519 identity without pairing.
- **Headless daemon (`mixyun daemon`):** runs the standalone backend,
  control server, MPRIS, and plugin sync without initializing a terminal
  screen.
- **CLI (`cmd/mixyun-tui/cli.go`, `internal/core/control`):** sends JSON
  control commands over loopback authenticated by a per-session token in the
  data folder (`status`, `sources`, `search`, `play`, `pause`, `next`,
  `previous`, `volume`, `seek`, `queue`, `lyrics`, `playlists`, `playlist`).
- **Interactive UI (`internal/tui`):** built on `tcell` with an event-driven
  clock (`clock.go` `NextWakeup`) that sleeps with zero wakeups when paused
  or stopped and wakes on exact second, progress-cell, or lyric line/word
  boundaries. Supports full keyboard (`keys.go`) and mouse (`mouse.go`)
  navigation, progressive per-source search with retry, and synced lyrics
  refresh when desktop settings change.
