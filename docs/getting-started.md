# Getting started
<!-- docs: group=start order=10 -->

Mixyun is a free native music player for macOS, Windows, Linux, and Android, plus a pure-Go terminal client (`mixyun`). This page installs it and shows you around.

Mixyun brings YouTube Music, Spotify, Navidrome, Jellyfin, WebDAV NAS, local music files, and installable music-source plugins into one window: one progressive search queries every enabled source at once and groups matching recordings across platforms, one queue plays tracks from any source, and built-in multi-source Roam finds what to play next. YouTube Music plays as soon as you open it, with no account. Mixyun has no account, server, analytics or telemetry of its own, and it is open source, under the MIT license or the GPL 3.0.

## Install

Download the file for your system from the
[latest release](https://github.com/Mixyun/mixyun/releases/latest):

- **macOS 12 and later**, on Apple silicon or Intel: `mixmusic-<version>-macos-universal.dmg`. Open it and move Mixyun into your Applications folder.
- **Windows 10 and 11**, on x64 or Arm: the installer, `mixmusic-<version>-windows-<arch>-setup.exe`, or the portable zip, `mixmusic-<version>-windows-<arch>-portable.zip`, which you unpack anywhere and start with `Mixyun.exe` (or `MixMusic.exe` on older packages).
- **Linux**, on x64 or Arm64: the `.deb` for Debian, Ubuntu and their derivatives, the `.rpm` for Fedora and openSUSE, the AppImage for any Linux (make it executable with `chmod +x`, then open it), the Flatpak for any Linux, or the `.tar.gz` archive with its `install.sh`, which installs Mixyun in your home folder.
- **Android 8 and later**, phones and tablets: `mixyun-<version>-android.apk`, for every chip. Or the smaller APK of your device's chip: `-arm64-v8a.apk` for nearly every phone and tablet since 2017, `-armeabi-v7a.apk` for older and low-cost ones, `-x86_64.apk` for Chromebooks. Open it on the device, and let your browser install apps when Android asks.
- **Terminal client (`mixyun`)**, on Linux, macOS and Windows (x64 or Arm64): `mixyun-<version>-<os>-<arch>.tar.gz` (`.zip` on Windows). Runs as an interactive TUI, a headless daemon, or a scriptable CLI — see [Terminal client](terminal.md).

`<arch>` is `amd64` for x64 and `arm64` for Arm. Desktop archives currently keep the `mixmusic-` filename prefix; the installed application is Mixyun. Each release lists `SHA256SUMS` to check the downloads with, and update files you don't need manually. The [README](../README.en.md#install) has the full table of downloads.

The installers, the portable zip and the Linux archive update themselves: Mixyun looks for a new version at start and every few hours, and asks before it installs one, unless you let it install updates by itself. The `.deb`, the `.rpm`, the AppImage and the Flatpak can't replace their own files, so Mixyun tells you when a new version is out and downloads its file for you. The Android APK tells you when a new version is out too, and offers its APK: the button opens its address on the release in your browser, and it installs over your copy once downloaded. [Settings › About](settings.md#about) shows your version and the newest one.

## The first launch

- **macOS.** The app isn't notarized by Apple yet, so the first time you open it, macOS says it can't check it. Open it anyway from System Settings › Privacy & Security › Open Anyway, or run this once in Terminal:

  ```sh
  xattr -dr com.apple.quarantine /Applications/Mixyun.app
  ```

- **Windows.** The installer isn't signed yet, so SmartScreen may warn about it: choose More info, then Run anyway. Signing in to YouTube Music and playing Spotify in Mixyun itself need the WebView2 Runtime, which Windows 11 includes. On Windows 10, install it from [Microsoft](https://developer.microsoft.com/microsoft-edge/webview2/).
- **Linux.** Mixyun needs GTK 4.14 or later, and PulseAudio (which PipeWire serves too) or ALSA. Signing in to YouTube Music needs WebKitGTK 6.0, and keeping your sign-ins in the system's keyring needs `libsecret`. The tray icon needs no library: it speaks StatusNotifierItem over D-Bus. The `.deb` and the `.rpm` install these and the Flatpak brings them; for the AppImage and the archive:

  ```sh
  # Debian and Ubuntu
  sudo apt install libgtk-4-1 libpulse0 libwebkitgtk-6.0-4 libsecret-1-0
  # Fedora
  sudo dnf install gtk4 pulseaudio-libs webkitgtk6.0 libsecret
  ```

- **yt-dlp, on every system.** Mixyun finds the audio of most YouTube Music tracks itself. For the rest, such as tracks made for children, it runs [yt-dlp](https://github.com/yt-dlp/yt-dlp). You can install it from Settings › Storage › Tools. Mixyun keeps that copy up to date. yt-dlp needs a JavaScript runtime: [Deno](https://deno.com), Node.js, Bun or QuickJS, which Mixyun finds once you install one. The Flatpak has Node.js. [Where the audio streams come from](streams.md#when-yt-dlp-is-needed) tells which tracks need it.

Mixyun opens on Home in the [Blend layout](look-and-feel.md#layouts). Your settings and library stay in a [data folder](data-and-privacy.md#the-data-folder) of your own: `%AppData%\Mixyun` on Windows, `~/Library/Application Support/Mixyun` on macOS and `~/.config/Mixyun` on Linux.

### The Flatpak

The Flatpak runs Mixyun in a sandbox, which sees the network, the sound server, the display and the GPU, and none of your home folder. It keeps its settings and library in `~/.var/app/io.github.fzn0x.mixmusic`, apart from a `.deb`, `.rpm`, AppImage or archive copy, and both can run at once.

In the Flatpak, start at login goes through your desktop, which may ask you first, and a yt-dlp of your own must be in `~/.var/app/io.github.fzn0x.mixmusic`, as the sandbox sees no other folder. A Discord app that isn't a Flatpak shows what plays only if it was running when Mixyun started.

## The window

![Mixyun's window on Home, in its default look: the sidebar on the left with the search field, its pages and Your mixes under them, Home's Jump back in, Add Spotify, Liked songs and Your mixes tiles over its Recently played shelf, the top bar above, and the player bar along the foot](shots/home.webp)

### On a phone

Use the floating tabs for **Home**, **Roam**, **Library** and **Settings**. Each tab remembers the page you left. Tap the selected tab again to return to its start.

Tap the search field on Home or the empty player bar to search. Swipe through result categories. **Explore** appears before you type when YouTube Music is enabled. In Library, tap **+** to create a mix or scroll down to Stats, Marketplace and plugin pages.

### The sidebar

The sidebar on the left has the search field above Mixyun's pages: Home, Explore, Roam, Library, Stats, [Marketplace](marketplace.md), then any custom pages plugins add, with [Settings](settings.md) at the foot. Under them, Your mixes lists your liked songs, your downloads once you have some, and each [mix](library.md#mixes) you made, with how many tracks each holds; its + button makes a new mix. The button beside Mixyun's name folds the sidebar to its icons, as Ctrl+B (⌘B on macOS) does; in a narrow window it folds by itself. When the sidebar is folded, the search field shows as a magnifier that opens over the page when clicked or focused with Ctrl+F (⌘F on macOS).

- **Home** has your own tiles first (Jump back in, Liked songs, Your mixes), then your shelves (Recently played, [New from artists you follow](library.md#new-releases)), and shelves from YouTube Music, Spotify, and enabled music-source plugins. The pivots at the top filter by source, and [Edit home](home.md#arrange-home) moves, hides and adds shelves.
- **Roam** is Mixyun's built-in multi-source recommendation player: pick **Familiar**, **Balanced**, or **Explore** mode, browse era/language/genre tags and plugin tags, see recommendation reasons, and manage your local taste profile — see [Roam](playing-music.md#roam).
- **Explore** has YouTube Music's new albums, singles and trending songs, its charts, and its moods and genres, each with playlists of its own.
- **Library** has your liked songs, mixes, podcasts, downloads and history, plus source tabs for Spotify, YouTube Music, Navidrome, Jellyfin, WebDAV NAS, local files, and enabled music-source plugins: see [Your library](library.md).
- **Stats** shows what you listened to, day by day: see [Stats](library.md#stats).

### The top bar

The top bar holds the back and forward arrows, and [Refresh this page](settings.md#refresh-a-page), which asks the services again for what the page shows (F5, or ⇧⌘R on macOS). [Pulling a page down](settings.md#pull-to-refresh) past its top refreshes it too. Once you scroll down a playlist, an album, an artist or your liked songs, the top bar shows its cover and name, with Play, Shuffle and Download. The button at the right of the top bar, which shows its key, opens the [command palette](settings.md#the-command-palette). The search field is in the sidebar above its pages; Ctrl+F (⌘F on macOS) focuses it, and it suggests searches, songs, albums, artists and playlists as you type: see [Playing music](playing-music.md#search).

### The player bar

The player bar runs along the foot of the window. In the Expressive layout it floats over it.

- **On the left,** what plays: its cover, which opens the now playing page (and its menu, on a right click), its title, which opens its album, and its artists. The line under the title says "via YouTube Music" for a Spotify track that plays from YouTube Music, "on Spotify" for one on Spotify Connect (see [How Spotify tracks play](playing-music.md#how-spotify-tracks-play)), the [speed](playing-music.md#speed) when it isn't 1×, and "waiting for the network" when the [network dropped](playing-music.md#without-the-network). In a wide window, the track that plays next shows under it. The heart [likes](library.md#liked-songs) the track and the thumbs-down [dislikes](playing-music.md#dislikes-and-skipping) it.
- **In the middle,** Shuffle, Previous, Play or Pause, Next and Repeat, and the seek bar with the time and the length.
- **On the right,** the 5.1 button for a track that has a 5.1 surround mix, Queue, the [cast button](casting.md) while a Chromecast, a Google Home or Nest speaker, or a TV with Chromecast built in is on your network, the Spotify Connect devices when Spotify tracks play on Spotify Connect, Speed, the [output device](playing-music.md#the-output-device) where the window has room for it, the volume, and the [mini player](desktop.md#the-mini-player).

### Up next, lyrics and now playing

- **Up next,** the queue, opens at the right of the window from the Queue button, or with Ctrl+J (⌘J): the track playing, then what plays after it. See [The queue and Up next](playing-music.md#the-queue-and-up-next).
- Open Now Playing to see [lyrics](lyrics.md) or [episode details](podcasts.md#episode-details-and-chapters).
- **Now Playing** opens from the cover in the player bar or Alt+4 (⌥4). On desktop, the heart, seek bar and playback controls sit under the cover or [music video](playing-music.md#the-picture-of-music-videos). Hover over the volume button for the slider. The queue opens over the lyrics and leaves the library's queue setting alone. On the Now Playing page, move the pointer anywhere to show the sidebar and top bar with the search field, dislike, speed and output controls and the lyrics tools; they hide again when the pointer leaves or stays still for three seconds.

![The now playing page of アイドル by YOASOBI: its cover with the visualizer over its foot, the seek bar, play, next, like and dislike, and its synced lyrics under the Synced, Plain text, Translate and Romaji switches, with Up next open at the right of the window](shots/now-playing.webp)

### The command palette and shortcuts

The command palette, Ctrl+K (⌘K on macOS), finds every command by its name, plugins' commands too, with its key beside it. Type anything and it also offers to search for it, and to search the settings for it. These keys work from the start; [Settings › Shortcuts](settings.md#change-a-shortcut) changes any of them, and gives keys to the commands that have none:

| Keys | What they do |
|---|---|
| Space | Play or pause |
| ← and → | Back or forward 10 seconds |
| ↑ and ↓ | Volume up or down |
| M | Mute |
| Ctrl+← and Ctrl+→ (⌘ on macOS) | Previous and next track |
| Ctrl+S, Ctrl+R | Shuffle, and Repeat |
| Ctrl+L, Ctrl+D | Like or dislike what plays |
| Ctrl+F | Search |
| Ctrl+J | Show or hide the queue |
| Alt+1 to Alt+5 (⌥ on macOS) | Home, Library, Liked songs, Now playing, Explore |
| Ctrl+M | Mini player |
| Ctrl+B | Fold or unfold the sidebar |
| Ctrl+, | Settings |
| Ctrl+= and Ctrl+-, Ctrl+0 | Zoom in and out, back to 100% |
| F5 (⇧⌘R on macOS) | Refresh this page |

On macOS, ⌘ takes the place of Ctrl in every one of them. The [media keys](desktop.md) of your keyboard and headphones work too, and Settings › Shortcuts can set [keys that control the music from any app](desktop.md#global-shortcuts).

## What works without an account

With no account at all, Mixyun:

- searches YouTube Music (and local files) and plays them, with Home shelves, Roam, Explore, artists, albums, playlists, [podcasts](podcasts.md) and [radios](playing-music.md#autoplay-and-radios);
- keeps your liked songs, dislikes, mixes, history and stats on your computer, in [your library](library.md);
- shows [lyrics](lyrics.md), [downloads tracks](library.md#downloads) to play without the network, and keeps the tracks you played in its [offline cache](library.md#the-offline-cache);
- shows what plays on your [Discord profile](desktop.md#discord), from the Discord app on your computer, with nothing to set up (Settings › Desktop turns it off).

Every account is optional, and you add them in Settings › Accounts: [Accounts](accounts.md) tells each step.

### What each account adds

- **YouTube Music.** Sign in with [Google's own page](accounts.md#the-sign-in-window) in a window Mixyun opens, or [import the session of a browser](accounts.md#import-from-a-browser) you signed in with. You get your home feed, your library (playlists, albums, artists you follow and liked songs), likes and dislikes that reach YouTube Music, saving albums and playlists, making and deleting playlists, and a [brand channel](accounts.md#several-google-accounts-and-brand-channels) of your account if you have one. What you play joins your YouTube Music history, so its home and radios learn from it, and podcast episodes [go on where you left them](podcasts.md#with-youtube-music) on your phone. Tracks play the same signed in or out, unless you turn on [Play audio as your account](playing-music.md#play-audio-as-your-account), which asks as you first.
- **Spotify.** Spotify lets an app serve up to five accounts, and only while the app's owner has Premium, so you sign in with a Spotify app of your own: [Spotify](spotify.md) walks you through it. You can then search Spotify too, see your Spotify library, and like, save and follow there. Spotify tracks play in Mixyun itself (with Premium, on Windows and macOS), on Spotify Connect (with Premium), or from their recording on YouTube Music, which needs no Premium.
- **Navidrome, Jellyfin & WebDAV NAS.** Connect your self-hosted Subsonic/Navidrome server, Jellyfin music library (with read-only user playlists when signed in with a user token), or WebDAV NAS folder (such as fnOS, with LAN TLS certificate pinning) directly in Settings › Accounts.
- **Plugin music sources.** Music-source plugins installed from the [Marketplace](marketplace.md) that declare account support appear right in Settings › Accounts (including native QR code sign-in) and integrate into Home, Search, Library, and Roam.
- **Last.fm & ListenBrainz.** Scrobble what you play to Last.fm or ListenBrainz (or a self-hosted server such as Maloja), with offline queueing and optional like syncing.

## Next

- [Playing music](playing-music.md): progressive search, recording groups, Roam, the queue, radios, and sound.
- [Your library](library.md): liked songs, mixes, self-hosted & plugin libraries, downloads, history and stats.
- [Lyrics](lyrics.md): word-by-word lyrics, per-track source picking, LLM translation, and floating/notch/taskbar overlays.
- [Terminal client](terminal.md): interactive TUI, headless `daemon`, and scriptable CLI.
- [Marketplace](marketplace.md) and [Plugins](plugins.md): install themes, music sources, and lyrics providers.
- [Troubleshooting](troubleshooting.md), when something doesn't work.
