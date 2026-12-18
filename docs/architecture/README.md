# Architecture
<!-- docs: group=project order=60 -->

Mixyun is built from two Go binaries sharing one core: `cmd/mixyun` (desktop
and Android, drawn on the GPU with [MyGo](https://github.com/egoist/mygo)
without an embedded browser engine) and `cmd/mixyun-tui` (interactive TUI,
headless daemon, and scriptable CLI). Both run on top of `internal/core`,
`internal/player`, `internal/audio`, `internal/plugins`, and
`internal/pluginsources`.

```
┌───────────── cmd/mixyun (Desktop & Android) ──────────────┐  ┌── cmd/mixyun-tui ──┐
│ MyGo views: Home, Search, Roam, Library, Lyrics,          │  │ internal/tui       │
│ Float/Notch/Taskbar lyrics, Settings, Marketplace         │  │ daemon + CLI       │
└──────────────────────────┬────────────────────────────────┘  └─────────┬──────────┘
                           │                                             │
┌──────────────────────────┴─────────────────────────────────────────────┴──────────┐
│ internal/app (desktop/mobile orchestration) & internal/core (catalog, control,    │
│ datalock, engine, lyricssources, mpris, paths, secrets)                           │
├────────────────────┬────────────────────┬────────────────────┬────────────────────┤
│ internal/player    │ internal/plugins   │ internal/recommend │ internal/library   │
│ ├ internal/audio   │ ├ sobek JS runtime │ └ local taste      │ ├ internal/gitsync │
│ └ Spotify devices  │ └ pluginsources    │   profile & modes  │ └ internal/export  │
├─────────┬──────────┼──────────┬─────────┼──────────┬─────────┼──────────┬─────────┤
│ youtube │ spotify  │ subsonic │ jellyfin│ local/nas│ match   │ lyrics   │ addons  │
└─────────┴──────────┴──────────┴─────────┴──────────┴─────────┴──────────┴─────────┘
```

Each part has a file of its own in this folder, named after it, such as
`player.md`, `audio.md`, `roam.md`, or `terminal.md`. Nothing lists them by
hand, so that two changes never add a line at the same place: GitHub shows
the folder's files above this page, and the site shows each part after it,
by name, with their headings in the page's contents.

A new part gets a file of its own here, and needs a line nowhere else.
