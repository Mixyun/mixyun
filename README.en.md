<p align="center"><a href="README.md">简体中文</a> · <strong>English</strong></p>

<p align="center">
  <img src="brand/icon.png" width="104" height="104" alt="Mixyun" />
</p>

<h1 align="center">Mixyun</h1>

<p align="center">
  <strong>All-in-One Sources · Lightweight &amp; Fast · Smarter Roam · Agent-Ready CLI &amp; MCP · Multi-Device Sync</strong>
</p>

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

<table>
  <tr>
    <td width="50%" valign="top">
      <strong>All-in-One Music Sources</strong><br />
      Built-in YouTube Music, Spotify, Navidrome, Jellyfin, WebDAV NAS, and local lossless files (including <code>.cue</code> sheets). Music-source plugins from <a href="https://github.com/Shizuku11451/mixyun-plugins">mixyun-plugins</a> integrate natively into Accounts (QR sign-in), Home, Search, Library, and Roam. Progressive search streams results as each source responds and folds matching recordings across platforms for one-click source picking.
    </td>
    <td width="50%" valign="top">
      <strong>Lightweight &amp; High Performance</strong><br />
      Pure-Go native GPU rendering — no Electron, no FFmpeg. Its built-in audio engine decodes FLAC, Opus, AAC, MP3, WAV, and Vorbis natively with fast startup, low memory, smooth scrolling, gapless playback, ReplayGain, macOS native-sample-rate passthrough, 10-band EQ (AutoEq), and pitch-preserved speed.
    </td>
  </tr>
  <tr>
    <td width="50%" valign="top">
      <strong>Smarter Multi-Source Roam</strong><br />
      Built-in Roam aggregates candidates across local files, self-hosted libraries, and enabled plugins with <strong>Familiar</strong>, <strong>Balanced</strong>, and <strong>Explore</strong> modes. Shows recommendation reasons and undoable "Not interested", backed by a purely local taste profile (learning off by default; inspect, forget, export, or clear anytime).
    </td>
    <td width="50%" valign="top">
      <strong>CLI &amp; MCP — Let Your Agent Manage Your Music</strong><br />
      Ships a pure-Go terminal client <code>mixyun</code> (scriptable <code>--json</code> CLI, interactive TUI, and headless <code>daemon</code> that auto-attaches to desktop Mixyun) plus a local MCP server — so AI agents can search across sources, edit the queue, control playback, read synced lyrics, and browse playlists for you.
    </td>
  </tr>
  <tr>
    <td width="50%" valign="top">
      <strong>Multi-Device Sync &amp; Handoff</strong><br />
      Runs on macOS, Windows, Linux, Android, and the terminal. Sync settings, library, mixed playlists, play history, queue, and plugins via a private GitHub repository or WebDAV, with one-click backup/restore and LAN remote control &amp; handoff.
    </td>
    <td width="50%" valign="top">
      <strong>Word-by-Word Lyrics &amp; Desktop Overlays</strong><br />
      Multi-source lyrics ranking, lyrics plugins, and per-track source picking, recording confirmation, and timing offset; 11 OpenAI-compatible LLM translation presets plus offline romanization for Japanese and 20+ scripts; 6 full-screen styles &amp; share cards, floating lyrics, macOS notch/menu bar, and Windows taskbar lyrics.
    </td>
  </tr>
</table>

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
