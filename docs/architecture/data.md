# Data

Everything lives in the user's data folder (`%AppData%\Mixyun` on
Windows, `~/Library/Application Support/Mixyun` on macOS,
`~/.config/Mixyun` on Linux — defined in `internal/core/paths`): `settings.json`, `library.json`,
`roam.json` (local Roam mode and taste profile, excluded from sync and backups),
`plays.jsonl` (every play, for the stats, [library.md](library.md)),
`mix-covers/` (the covers the user chose for mixes),
`queue.json`, `positions.json` (where the user left podcasts' episodes),
`local-files.json` (the index of the music on the computer),
`local-copies.json` (the copies of one song among its files, [copies.md](copies.md)),
`lyrics-offsets/` (how far the user moved a track's lyrics, a file each,
10,000 at most),
`addons/`, `bin/` (yt-dlp), the YouTube session
(`youtube-session.bin`, encrypted with a key of the system's credential
store, which also keeps the Spotify token and the Last.fm connection), the
scrobbles still to send, and `updater.json`, the update preferences. On
Windows, a secret the Credential Manager can't keep, as in a logon session
without credentials, is sealed for the user with DPAPI in
`spotify-token.dpapi`, `lastfm.dpapi` or `youtube-session-key.dpapi`; on
Linux without a Secret Service, the secrets and the session are in plain
files only the user can read (`spotify-token.json`, `lastfm.json`,
`youtube-session.json`). `secretStore` (`internal/app/secrets.go`) moves a
secret found in a file into the credential store once it can keep it.
`settings.json` may be edited while Mixyun runs: `App.watchSettings`
watches it (`mygo.WatchFiles`, or a look every two seconds where it can't),
and `App.ReloadSettings` applies an edit as Settings applies a change, then
tells the windows (`App.Watch`). A file with a mistake is told of after a
second, and kept as `settings.json.broken` if Mixyun quits before it is
fixed; a `settings.json` that is a link stays one. The
cache folder holds audio, the covers shown (`artwork/`), the clips of
albums' moving covers and each album's match (`moving-covers/`,
`internal/clips`), the covers of
the music on the computer (`local-art/`), cached WebDAV NAS metadata and
covers (`nas/`), on Linux the
cover the desktop's media controls show (`now-playing/`), matches, how loud
YouTube measured the tracks played (`loudness.json`), the videos YouTube
labels as made with AI, for 30 days (`ai-labels.json`), where the songs
of music videos start in them (`lyrics-timing.json`), the releases of
the artists followed (`releases.json`), the dictionary of
the readings of kanji romaji downloads (`romaji/`), and yt-dlp's cache,
and the logs folder the log and the crash reports. The downloads are in a
folder of their own, which the user can move in Settings › Storage › Downloads
(`downloadsFolder` in `settings.json`): by default
`%LocalAppData%\Mixyun\downloads` on Windows,
`~/Library/Application Support/Mixyun/downloads` on macOS, and
`$XDG_DATA_HOME/Mixyun/downloads` (`~/.local/share/Mixyun/downloads`)
on Linux: never a folder the system treats as a cache (`~/Library/Caches`,
`~/.cache`), whose files cleaning tools delete, nor the Windows folder
that roams. `MIXMUSIC_DATA_DIR` moves all four into one folder,
for a portable copy or a test run.
Cloud sync ([sync.md](../sync.md)) lives in `internal/gitsync` (both GitHub
private repositories via the Git Data API and HTTPS WebDAV snapshots in
`internal/gitsync/webdav.go` with strong `ETag` optimistic locking) and
`internal/app/sync*.go`, which knows no windows: it merges the parts a
backup holds three ways, from the copy of the last sync in `sync-base/`,
and writes through the stores (`store.File.Swap`, `Library.Swap`,
`Library.SwapPlays`, `Positions.Swap`). The queue and `addons/`, loaded
once, sync only as it starts and quits. `roam.json` is intentionally kept
local and excluded from sync and backup bundles. `sync.json` keeps the
target and how the last sync went; tokens and server credentials (including
Navidrome, Jellyfin, and WebDAV NAS) stay in the credential store.
`MIXMUSIC_YTDLP_ONLY=1` has yt-dlp find every stream, as before Mixyun
asked YouTube's player API, to time one against the other or tell which
fails: the log tells which streams took over a second to find, and which
tracks over two to start.
