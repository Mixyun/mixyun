<p align="center"><a href="README.md">简体中文</a> · <strong>English</strong></p>

<p align="center">
  <img src="brand/icon.png" width="104" height="104" alt="Mixyun" />
</p>

<h1 align="center">Mixyun</h1>

<p align="center">
  <strong>Your music is scattered across services. Play it from one queue.</strong>
</p>

<p align="center">Search your local files, streaming services, and self-hosted library together. Open a match to pick the recording you want.</p>

<p align="center">
  <a href="https://github.com/Shizuku11451/mixyun/releases/latest"><img src="https://img.shields.io/github/v/release/Shizuku11451/mixyun?style=flat-square" alt="Latest release" /></a>
  <a href="https://github.com/Shizuku11451/mixyun/actions/workflows/ci.yml"><img src="https://img.shields.io/github/actions/workflow/status/Shizuku11451/mixyun/ci.yml?style=flat-square&label=CI" alt="CI" /></a>
  <img src="https://img.shields.io/badge/macOS%20%7C%20Windows%20%7C%20Linux%20%7C%20Android%20%7C%20CLI-555?style=flat-square" alt="Platforms" />
  <a href="#privacy--license"><img src="https://img.shields.io/badge/license-MIT%20%2F%20GPL--3.0-blue?style=flat-square" alt="License" /></a>
</p>

<p align="center">
  <a href="https://github.com/Shizuku11451/mixyun/releases/latest"><strong>Download</strong></a> ·
  <a href="https://github.com/Shizuku11451/mixyun-plugins">Marketplace</a> ·
  <a href="docs/getting-started.md">Docs</a> ·
  <a href="CHANGELOG.md">Changelog</a> ·
  <a href="https://github.com/Shizuku11451/mixyun/issues">Issues</a>
</p>

<p align="center">
  <img src="docs/mixyun/now-playing.webp" alt="Mixyun Now Playing: cover-tinted backdrop, word-by-word lyrics with translation, and lossless format badge" />
</p>

## Highlights

- **Search once, play from one queue** · Search enabled sources together and play results as they arrive. Matches for the same recording are grouped so you can compare versions and pick a source.
- **Bring your music sources** · Use YouTube Music, Spotify, local files, Navidrome, Jellyfin, and WebDAV. Sources from the <a href="https://github.com/Shizuku11451/mixyun-plugins">plugin marketplace</a> can join Search, Accounts, Home, Library, and Roam.
- **Let Roam find the next track** · Choose Familiar, Balanced, or Explore and let Roam look across sources. Recommendations explain why they were picked, and taste learning is off by default.
- **Follow lyrics word by word** · See translations and floating, macOS notch, or Windows taskbar lyrics. If a match is wrong, pick a different lyrics source or adjust the timing for that track.
- **Native playback and audio** · The pure-Go audio engine supports lossless FLAC, gapless playback, ReplayGain, and a 10-band EQ. Mixyun is available on macOS, Windows, Linux, and Android.
- **Take your queue to another computer** · Sync your library and settings through a private GitHub repo or WebDAV, and enable queue sync to resume playback when you quit on one computer and launch on another. You can also hand off playback manually to a paired device on the local network.

Control playback from the terminal. The TUI and CLI can connect to a running desktop instance, and the headless `daemon` runs on its own. AI assistants can use the local MCP server.

> **Also included**: 4 layouts · 14 themes &amp; cover-derived colors · OBS stream overlay · Chromecast · Last.fm / ListenBrainz / Discord.

## Screenshots

<table>
  <tr>
    <td width="50%"><img src="docs/mixyun/search.webp" alt="Unified search and mixed queue" /></td>
    <td width="50%"><img src="docs/mixyun/lyrics-stage.webp" alt="Full-screen word-by-word lyrics" /></td>
  </tr>
  <tr>
    <td align="center"><sub>Unified Search &amp; Mixed Queue</sub></td>
    <td align="center"><sub>Full-Screen Word-by-Word Lyrics</sub></td>
  </tr>
  <tr>
    <td width="50%"><img src="docs/mixyun/float-lyrics.webp" alt="Floating lyrics window" /></td>
    <td width="50%"><img src="docs/mixyun/notch.webp" alt="macOS notch player and lyrics" /></td>
  </tr>
  <tr>
    <td align="center"><sub>Floating Lyrics (macOS / Windows)</sub></td>
    <td align="center"><sub>Notch Lyrics (macOS)</sub></td>
  </tr>
  <tr>
    <td colspan="2"><img src="docs/mixyun/taskbar-lyrics.webp" alt="Windows taskbar lyrics" /></td>
  </tr>
  <tr>
    <td colspan="2" align="center"><sub>Taskbar Lyrics (Windows)</sub></td>
  </tr>
</table>

## Install

Download from [Releases](https://github.com/Shizuku11451/mixyun/releases/latest) (see [Getting started](docs/getting-started.md) for first-launch notes, Linux dependencies, and Flatpak):

| Platform | Package |
| --- | --- |
| **macOS 12+** (Apple silicon / Intel) | `mixmusic-<version>-macos-universal.dmg` |
| **Windows 10 / 11** (x64 / ARM64) | `mixmusic-<version>-windows-<arch>-setup.exe` or `-portable.zip` |
| **Linux** (x64 / ARM64) | `.deb` · `.rpm` · `.AppImage` · `.flatpak` · `.tar.gz` |
| **Android 8+** | `mixyun-<version>-android.apk` (or `-arm64-v8a` / `-armeabi-v7a` / `-x86_64`) |
| **Terminal client** (macOS / Linux / Windows) | `mixyun-<version>-<os>-<arch>.tar.gz` (`.zip` on Windows) |

> Desktop installers use the `mixmusic-` filename prefix. The installed app is Mixyun.

<details>
<summary><strong>Build from source</strong> (Desktop: Go 1.27.3+ &amp; Bun 1.2+; Terminal client: Go only)</summary>

```sh
git clone https://github.com/Shizuku11451/mixyun
cd mixyun

# Desktop
bun install
bun run dev     # dev mode
bun run build   # package into build/

# Terminal client (CLI / TUI / daemon)
go build -o mixyun ./cmd/mixyun-tui
```

See [Terminal client](docs/terminal.md), [AI assistants (MCP)](docs/ai-assistants.md), [Plugins](docs/plugins.md), [Architecture](docs/architecture/README.md), and [Contributing](CONTRIBUTING.md) for developer guides.

</details>

## Privacy & License

- **Zero telemetry**: no account system or server of its own; sign-ins stay in your system credential store, and your taste profile and local music stay on your machine ([Data and privacy](docs/data-and-privacy.md)).
- **Origin**: Mixyun began as a fork of [MixMusic](https://github.com/fzn0x/mixmusic) and is now developed independently. Thanks to MixMusic's author and contributors.
- **License**: dual-licensed under [MIT](LICENSE-MIT) or [GPL-3.0](LICENSE-GPL).
