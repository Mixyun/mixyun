# Roam and recommendations

Mixyun's built-in multi-source Roam is split into pure ranking logic,
multi-source candidate aggregation, and UI state:

- **`internal/recommend`** implements the local taste profile (`profile.go`)
  and three-mode ranking (`rank.go`) with no UI or network dependencies:
  - Signals (`like` +2, `favorite` +3, `complete` +1, `skip` -0.8, `dislike` -4)
    accumulate for tracks, artists, and genres using dual exponential decay
    (`ShortHalfLife = 7d`, `LongHalfLife = 180d`, combined as `0.6*Long + 0.4*Short`).
  - Modes (`RoamFamiliar`, `RoamBalanced`, `RoamExplore`) rank candidate
    pools, emit `recommend.Choice` entries with `Score`, `Tier` (`replay`,
    `familiar`, `discovery`, `recent`, `skipped`), and a human-readable
    `Reason`, and diversify artist ordering.
- **`internal/app/roam.go` & `internal/app/roam_catalog.go`** persist the
  local profile in `roam.json` (learning off by default, excluded from cloud
  sync and backups), expose export/forget/clear operations, and gather
  candidates concurrently (`roamSourceTimeout = 8s`) across local files,
  local library, WebDAV NAS, YouTube Music, Spotify, Navidrome, Jellyfin,
  and enabled music-source plugins (`PluginSources().Roam`, `Liked`, or
  search fallback).
- **`cmd/mixyun/roam.go`** renders the Roam page (mode switcher, built-in
  era/language/genre tags, hierarchical styles, plugin-contributed
  `RoamTags`, recommendation reasons, **Not interested** with undo toast,
  and the **Preferences** privacy/profile dialog).
