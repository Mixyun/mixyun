# Terminal client (`mixyun`)
<!-- docs: group=using order=76 -->

MixYun ships a pure-Go terminal client (`mixyun`) built from `cmd/mixyun-tui` on the same core packages as the desktop app. It requires no GPU, GTK, or WebView, and shares the desktop app's library, settings, system credential store, lyrics sources, and enabled plugins.

## Three ways to run it

- **Interactive TUI (`mixyun` or `mixyun tui`):** opens a full-screen terminal interface with Lyrics, Queue, Library, Search, and Accounts views.
  - When desktop MixYun is **not running**, `mixyun` acquires the data-folder lock and plays audio directly through MixYun's pure-Go audio engine (with MPRIS D-Bus controls on Linux).
  - When desktop MixYun **is running**, `mixyun` automatically attaches as a local remote controller over MixYun's loopback remote protocol — no pairing required — and syncs playback, queue, search, and lyrics settings with the desktop window.
- **Headless daemon (`mixyun daemon`):** runs the player in the foreground without a terminal UI, exposing the local control socket, MPRIS, and plugin sources. Press `Ctrl+C` to save state and exit cleanly.
- **Scriptable CLI (`mixyun <command>`):** talks to whichever MixYun instance (desktop, TUI, or daemon) owns the data folder over loopback with a per-session token stored in the data folder.

## CLI commands

Pass `--json` to any command for structured JSON output (positions and durations in JSON are in milliseconds; `seek` accepts seconds; queue indices are 0-based).

```sh
mixyun status --json
mixyun watch --json                            # one status per line until Ctrl+C
mixyun sources --json                          # list enabled built-in and plugin sources
mixyun search "晴天" --source spotify --limit 5 --json
mixyun play --id sp:123456                     # replace queue and play a track ID
mixyun play --query "晴天" --source youtube     # play the first search result
mixyun queue --json                            # alias: queue list
mixyun queue add sp:123456                     # append to manual queue
mixyun queue next sp:123456                    # insert right after the current track
mixyun queue next sp:123456 sp:789012          # insert both in argument order
mixyun queue move 5 2                          # move upcoming index 5 to index 2
mixyun queue remove 3                          # remove upcoming index 3
mixyun queue remove @UID                       # address entries stably by uid from queue --json
mixyun queue move @FROM_UID @TO_UID
mixyun lyrics                                  # print the current synced line or lyrics state
mixyun playlists --offset 0 --limit 20 --json
mixyun playlist <id> --offset 0 --limit 50 --json
mixyun liked --json                            # check the current track
mixyun like                                    # save the current track locally
mixyun unlike --id sp:123456
mixyun playlist create "Evening mix" --json    # returns playlist.id
mixyun playlist add mx:abc                     # add the current track
mixyun playlist add mx:abc --id sp:123456
mixyun quality                                 # requested streaming preference
mixyun auto-pause                             # show on or off
mixyun auto-pause on                          # off by default; use off to disable
mixyun quality saver                           # saver or best
mixyun devices --json                          # list local outputs and the selected preference
mixyun device "DEVICE_ID"                      # exact ID from devices
mixyun device default                          # follow the system output
mixyun volume 35
mixyun seek 60
mixyun pause
mixyun play
mixyun next
mixyun previous
```

`watch` prints the initial status (`event: snapshot` in JSON), then the latest
status on track, playback state or queue changes (`event: change`). Bursts can
coalesce. Progress ticks are omitted. Use `queue --json` for full queue details.
Up to four subscriptions can share one running instance. Restart the command
if the instance exits.

`queue add` and `queue next` accept up to 50 IDs, including repeats. The player
checks all IDs and resolves all tracks before editing the queue once. A failed
lookup leaves the queue untouched. If the connection drops, check `queue`
before retrying to avoid inserting duplicates.

`like`, `liked`, `unlike` and `playlist add` accept `--id TRACK_ID` or use
the current track, including while paused. Writes stay in MixYun's local
library. Adding the same track twice keeps one copy. Use the `mx:` ID
returned by `playlist create` or `playlists`.

`auto-pause` controls [automatic pauses for other apps](playing-music.md#when-another-app-plays-audio) in the instance playing the music, including the standalone TUI and daemon. Use `mixyun pause` during an automatic pause to keep the music paused. `mixyun auto-pause --json` returns `auto_pause` as a boolean.

`quality` applies to subsequent stream resolutions. Metered-network settings
and source availability can affect playback. `device` selects the local
player's output and leaves Spotify Connect and the system default unchanged.
Both the CLI and the running instance must support these commands.

### Source values (`--source`)

`--source` accepts any enabled searchable built-in source (`youtube`, `spotify`, `jellyfin`, `file`, `navidrome`, `nas`) as well as enabled plugin music sources (`plugin:<plugin>/<source>`). Run `mixyun sources` to list every currently available source. Omitting `--source` searches all enabled playable sources.

Exit codes: `0` on success, `1` on execution or connection failure, `2` on invalid arguments.

## Keyboard and mouse controls (TUI)

### Keyboard

| Keys | Action |
|---|---|
| `1`–`5` | Switch views: Lyrics, Queue, Library, Search, Accounts |
| `Space` | Play / pause |
| `n` / `p` | Next / previous track |
| `←` / `→` | Seek backward / forward |
| `+` / `-`, `m` | Volume up / down, mute |
| `s` / `r` | Toggle shuffle / repeat |
| `l` | Like / unlike current track |
| `/` | Focus search input (`Enter` submit, `Esc` cancel) |
| `f` | Cycle source filter in Search |
| `R` | Retry failed search source |
| `j` / `k` or `↑` / `↓` | Move selection (`PgUp`/`PgDn`, `Home`/`End` jump) |
| `Tab` / `⇧Tab` | Switch tabs or categories |
| `Enter` | Play or open selected item |
| `a` | Add selected track to queue |
| `K` / `J` or `⇧↑` / `⇧↓` | Reorder selected queue entry |
| `d` / `x`, `c` | Remove queue entry / clear queue |
| `?` | Show all shortcuts |
| `q` / `Ctrl+C` | Quit |

### Mouse

Click view tabs, category headers, source filter chips, or retry badges; scroll the wheel to move lists; click a track row to select and play it. On the bottom player bar, click the play icon to pause/resume, click the progress bar to seek, and scroll or click the volume indicator to adjust or mute volume.

## Plugin sources and synced lyrics

The Lyrics view shows the current cover in color using `▀` characters. Each cell displays two colors, so no terminal image protocol is required. The cover hides automatically in small windows. Set `NO_COLOR=1` to disable colors and cover loading. Standalone playback supports indexed local covers and public HTTPS artwork; desktop control uses the HTTPS artwork shared by the desktop.

Press `5` to refresh Accounts, select a plugin source and press `Enter` to search just that source. In Search, use `Tab` to reach Playlists, then `Enter` to open a playlist and play a selected track. Standalone Library also lists personal playlists from plugins that provide them.

Sign in or out in the desktop app. When controlling a desktop, update both clients for account status and playlist browsing. Older desktops may show plugin sources with “Status unavailable”; you can still select them for song searches.

Standalone TUI and `daemon` mode load enabled plugins from the shared `addons/plugins` folder, so plugin music sources (`plugin:<plugin>/<source>`) work in `mixyun sources`, `mixyun search`, `mixyun play`, and interactive Search. Synced and word-by-word lyrics use an event-driven clock (zero wakeups while paused or stopped) and automatically refresh when lyrics source settings change on desktop.
