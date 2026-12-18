<p align="center"><a href="README.md">简体中文</a> · <strong>English</strong></p>

<p align="center">
  <img src="brand/icon.png" width="112" height="112" alt="Mixyun icon with sky-blue headphones and an ivory cloud on navy" />
</p>

<h1 align="center">Mixyun</h1>

<p align="center"><strong>Multi-source music, personalized roam, word-by-word lyrics, and plugins — in one native player.</strong></p>

<p align="center">Native player for macOS, Windows, Linux, and Android, plus a pure-Go terminal client (<code>mixyun</code>): progressive cross-source search, lossless pure-Go audio engine, floating / notch / taskbar lyrics, multi-device sync, and an independent plugin marketplace.</p>

<p align="center">
  <a href="https://github.com/Shizuku11451/mixyun/releases/latest"><img src="https://img.shields.io/github/v/release/Shizuku11451/mixyun" alt="Latest release" /></a>
  <a href="https://github.com/Shizuku11451/mixyun/actions/workflows/ci.yml"><img src="https://github.com/Shizuku11451/mixyun/actions/workflows/ci.yml/badge.svg" alt="CI" /></a>
  <img src="https://img.shields.io/badge/platform-macOS%20%7C%20Windows%20%7C%20Linux%20%7C%20Android%20%7C%20TUI-lightgrey" alt="macOS, Windows, Linux, Android and TUI" />
  <a href="#license"><img src="https://img.shields.io/badge/license-MIT%20or%20GPL--3.0-blue" alt="MIT or GPL-3.0" /></a>
</p>

<p align="center">
  <a href="https://github.com/Shizuku11451/mixyun/releases/latest">Download</a> ·
  <a href="docs/getting-started.md">Docs</a> ·
  <a href="https://github.com/Shizuku11451/mixyun-plugins">Marketplace</a> ·
  <a href="CHANGELOG.md">Changelog</a> ·
  <a href="https://github.com/Shizuku11451/mixyun/issues">Issues</a>
</p>

<p align="center">
  <img src="docs/mixyun/now-playing.webp" alt="Mixyun Now Playing: cover-tinted backdrop, word-by-word lyrics with translation, and lossless format badge" />
</p>

> Mixyun began as a fork of [MixMusic](https://github.com/fzn0x/mixmusic) and is now developed independently. Thanks to MixMusic's author and contributors.

## Highlights

- **Built-in & Plugin Music Sources in Native Slots**: Built-in YouTube Music, Spotify, Navidrome, Jellyfin, WebDAV NAS (with LAN TLS certificate pinning), and local files (with `.cue` sheets, copy grouping, and tag editing). Install extra music-source plugins from [mixyun-plugins](https://github.com/Shizuku11451/mixyun-plugins) — they integrate natively into Accounts (including QR sign-in), Home shelves, unified Search, Library source tabs & shared favorites/playlists, and Roam.
- **Progressive Search & Recording Groups**: One search queries every enabled source concurrently so fast results play immediately and failed sources retry individually. High-confidence cross-platform matches collapse into expandable recording groups with version tags (Live, Remaster, Instrumental, Remix, etc.) and manual source picking.
- **Built-in Multi-Source Roam**: Switch between **Familiar**, **Balanced**, and **Explore** modes across local files, self-hosted libraries, built-in services, and plugin sources. Shows recommendation reasons and a purely local taste profile (learning is off by default; supports per-item forget, export, clear, and undoable "Not interested").
- **Word-by-Word Lyrics, Per-Track Picking & Overlays**: Built-in Better Lyrics, Unison, LRCLIB, YouTube Music, YouTube captions, local/WebDAV `.lrc`, plus lyrics provider plugins. Pick sources, confirm matched recordings, and fine-tune timing offsets per track; translate with Unison or 11 OpenAI-compatible LLM presets; romanize Japanese and 20+ scripts offline. Includes full-screen lyrics (6 styles + share cards), floating lyrics (macOS/Windows), macOS notch & menu bar lyrics, and Windows taskbar lyrics.
- **Pure-Go Audio Engine**: Decodes Opus, AAC-LC, AC-3 / E-AC-3, FLAC, MP3, WAV, and Vorbis without FFmpeg. Supports gapless playback, ReplayGain, macOS native-sample-rate FLAC passthrough, 10-band EQ (with AutoEq import), crossfade, pitch-preserved speed, and Chromecast.
- **Desktop, Android & Terminal (`mixyun`)**: Native apps for macOS, Windows, Linux, and Android, plus a pure-Go terminal client supporting interactive TUI, headless `daemon`, and scriptable CLI (auto-attaching as a remote controller when desktop Mixyun is running, with full plugin-source and synced-lyrics support).
- **Customizable, Syncable & Extensible**: 4 layouts, 14 themes with cover-derived colors, Plugin API v2 (music sources, lyrics, crypto, cookies, custom HTTPS registries with SHA-256 verification), GitHub private repo / WebDAV sync & one-click backup, LAN remote control, OBS stream overlay, local MCP server for AI assistants, and Last.fm / ListenBrainz / Discord integration.

## Screenshots

<table>
  <tr>
    <td><img src="docs/mixyun/search.webp" alt="Unified cross-source search and mixed queue" /></td>
    <td><img src="docs/mixyun/lyrics-stage.webp" alt="Full-screen word-by-word lyrics with translation" /></td>
  </tr>
  <tr>
    <td align="center"><sub>Unified Search &amp; Mixed Queue</sub></td>
    <td align="center"><sub>Full-Screen Lyrics</sub></td>
  </tr>
  <tr>
    <td><img src="docs/mixyun/float-lyrics.webp" alt="Floating lyrics window" /></td>
    <td><img src="docs/mixyun/notch.webp" alt="macOS notch player and lyrics" /></td>
  </tr>
  <tr>
    <td align="center"><sub>Floating Lyrics</sub></td>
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

Download from the [latest release](https://github.com/Shizuku11451/mixyun/releases/latest) (see [Getting started](docs/getting-started.md) for first-launch notes, Linux dependencies, and Flatpak details):

| Platform | Package |
| --- | --- |
| macOS 12+ (Apple silicon / Intel) | `mixmusic-<version>-macos-universal.dmg` |
| Windows 10 / 11 (x64 / ARM64) | `mixmusic-<version>-windows-<arch>-setup.exe` or `-portable.zip` |
| Linux (x64 / ARM64) | `.deb`, `.rpm`, `.AppImage`, `.flatpak`, or `.tar.gz` |
| Android 8+ | `mixyun-<version>-android.apk` (or per-ABI `-arm64-v8a` / `-armeabi-v7a` / `-x86_64`) |
| Terminal client (Linux / macOS / Windows) | `mixyun-<version>-<os>-<arch>.tar.gz` (`.zip` on Windows) |

> Desktop packages currently keep the `mixmusic-` filename prefix; the installed app is Mixyun.

## Build from source

Desktop builds require [Go](https://go.dev/dl/) 1.27.3+ and [Bun](https://bun.sh) 1.2+; the terminal client requires only Go:

```sh
git clone https://github.com/Shizuku11451/mixyun
cd mixyun

# Desktop
bun install
bun run dev     # run in dev mode
bun run build   # package into build/

# Terminal client (TUI / daemon / CLI)
go build -o mixyun ./cmd/mixyun-tui
```

See [Docs](docs/getting-started.md), [Plugins](docs/plugins.md), [Architecture](docs/architecture/README.md), and [Contributing](CONTRIBUTING.md) for full guides.

## Privacy & License

Mixyun has no account system, server, analytics, or telemetry of its own. Sign-ins live in your system credential store, and your taste profile and local files stay on your machine. See [Data and privacy](docs/data-and-privacy.md).

Dual-licensed under [MIT](LICENSE-MIT) or [GPL-3.0](LICENSE-GPL).
