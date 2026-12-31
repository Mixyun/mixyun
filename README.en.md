<p align="center"><a href="README.md">简体中文</a> · <strong>English</strong></p>

<p align="center"><img src="brand/icon.png" width="84" alt=""></p>
<h1 align="center">MixYun</h1>
<p align="center"><strong>Your music belongs together.</strong></p>
<p align="center">Search local files, your NAS and online services together. Make one playlist and let Roam pick what comes next.<br><sub>Open-source music player · macOS · Windows · Linux · Android · Terminal</sub></p>
<p align="center"><a href="https://github.com/Mixyun/mixyun/releases/latest"><strong>Download</strong></a> · <a href="https://mixyun.cc/">Website</a> · <a href="docs/getting-started.md">Guide</a> · <a href="https://github.com/Mixyun/plugins">Marketplace</a> · <a href="https://github.com/Mixyun/mixyun/issues">Issues</a></p>

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/mixyun/en/mix.webp">
  <img src="docs/mixyun/en/daylight.webp" alt="MixYun Home with Last Ferry playing, recommendations and personal mixes">
</picture>

## Your first mix: On the Way Home

The album is on your laptop, the live recording is on Jellyfin, and a few favorites are on a streaming service. Queue them together without signing up for a MixYun account.

1. **Connect a library.** Open **Marketplace → Plugins** and review the source and permissions. On desktop, install the local music plugin (`files`), then add a folder in **Settings → Storage → Music on this computer**. You can also connect [Navidrome, Jellyfin or WebDAV](docs/accounts.md).
2. **Pick a recording.** Press `Ctrl+F` (`⌘F` on Mac). Results appear as each source responds. In the example below, the studio recording of *Last Ferry* has two sources. The live and piano versions have their own rows. Expand a match to compare sources.
3. **Keep the version you like.** Choose **Add to mix → New mix** on a track and name it *On the Way Home*. A [mix](docs/library.md#mixes) saves references. You'll still need access to the original files or services to play it.

| Search · Compare recordings | Roam · See why a track was picked |
| :---: | :---: |
| [![Last Ferry with two sources for the same recording](docs/mixyun/en/search.webp)](docs/mixyun/en/search.webp) | [![Balanced mode with recommendations and their reasons](docs/mixyun/en/balanced.webp)](docs/mixyun/en/balanced.webp) |

Choose **Familiar** to revisit favorites, **Explore** to discover artists, or **Balanced** for a bit of both. Preview the picks before you start [Roam](docs/playing-music.md). Later, open Stats to see which artists you tend to play together.

## From one track to the next

![Now Playing with a backdrop drawn from the Last Ferry cover and synchronized lyrics](docs/mixyun/en/now.webp)

- **Follow the lyrics.** Show word timing and translations where available. [Adjust the timing](docs/lyrics.md) for a single track or float lyrics above other windows on desktop.
- **Choose the transition.** Automix tries to match beats. To keep the original transitions on a live album, switch off Automix and set crossfade to zero.
- **Continue on another device.** [Sync your library and settings](docs/sync.md) through WebDAV or a private GitHub repository. Connect the sources separately on the other device.

<p align="center">
  <img src="docs/mixyun/en/phone-home.webp" width="29%" alt="Home on a phone">
  <img src="docs/mixyun/en/phone-list.webp" width="29%" alt="On the Way Home on a phone">
  <img src="docs/mixyun/en/phone-now.webp" width="29%" alt="Now Playing on a phone">
</p>
<p align="center"><sub>Desktop and phone layouts rendered from current source with original demo artwork, lyrics and fictional tracks. Released builds may look different.</sub></p>

## Install

[GitHub Releases](https://github.com/Mixyun/mixyun/releases/latest) · [First launch and Linux dependencies](docs/getting-started.md) · [Changelog](CHANGELOG.md)

| Platform | Package |
| --- | --- |
| macOS 12+ | `universal.dmg` for Apple silicon and Intel |
| Windows 10 / 11 | x64 or ARM64 `setup.exe` installer or `portable.zip` |
| Linux | `.deb`, `.rpm`, `.AppImage` or `.flatpak` for your distribution and architecture |
| Android 8+ | Universal `android.apk` if you're unsure of the processor |
| Terminal | Terminal archive for your OS and architecture, or build it below |

Older releases may use `mixmusic-` for desktop packages and `mixyun-tui-` for the terminal. Check the release notes for the build you're installing.

<details>
<summary>Build from source</summary>

See [Contributing](CONTRIBUTING.md) for prerequisites. The terminal client only needs Go.

```sh
git clone https://github.com/Mixyun/mixyun
cd mixyun

# Desktop
bun install
bun run dev

# Terminal
go build -o mixyun ./cmd/mixyun-tui
```

</details>

### Control playback from a terminal or assistant

Run `mixyun` for the interactive [terminal client](docs/terminal.md). It controls the desktop queue when the app is running. For headless playback, start `mixyun daemon`. Try these commands in a second terminal:

```sh
mixyun status --json
mixyun search "ocean" --limit 5 --json
mixyun queue --json
```

To ask a trusted assistant to “queue another track by this artist next,” enable local MCP under **Settings → AI assistants** and [connect your assistant](docs/ai-assistants.md). It's off by default. Your assistant may send track information to its model provider.

## Copyright and disclaimer

MixYun is an independent open-source player. The project distributes source plugins, including a NetEase Cloud Music plugin, through its [marketplace](https://github.com/Mixyun/plugins). A marketplace listing, a successful login or a paid subscription does not establish permission for third-party access. Trademarks belong to their respective owners.

> **Check the service's current terms before connecting.** Section 8.5 of the [NetEase Cloud Music terms](https://y.music.163.com/g/yida/6f6572a0d6cb4254b2d445507158e11f) restricts access through unapproved third-party software and plugins. Section 8.6 describes possible consequences, including suspension of service or an account ban. If you cannot confirm permission, use the official client and avoid signing in or accessing the service through the plugin.

Rights to music, recordings, lyrics and artwork remain with their respective owners. MixYun's software licenses grant no rights to that content. Follow applicable law and service terms. Only access, cache or download material you have permission to use. Do not bypass paywalls, regional restrictions or technical protections, or redistribute, resell or publicly perform content without authorization. Third-party services can change or stop working at any time.

[Report a rights concern](https://github.com/Mixyun/mixyun/issues/new?template=rights.yml) with a link, file or plugin version, the rights involved and the action requested. Reports are public. Keep identity documents, contracts and credentials out of the report. [Data and privacy](docs/data-and-privacy.md) · [Report a security vulnerability privately](SECURITY.md)

## Thanks and contributing

Thank you to [Shizuku11451](https://github.com/Shizuku11451) and everyone maintaining MixYun, its plugins and documentation. [Mynameiskangkang](https://github.com/Mixyun/mixyun/issues/59) supplied a screenshot that helped us confirm why YouTube Music search was missing in an earlier release.

MixYun began as a fork of [fzn0x's MixMusic](https://github.com/fzn0x/mixmusic) and is now developed independently. Thanks to **omvyas77, abuamar142 and NumSeii** for video search, themes and lyrics, and to **fazi-gondal, fdciabdul and amirrezasalimi** for interface ideas, playback debugging and performance reports. We're grateful to the maintainers of [MyGo](https://github.com/egoist/mygo) and the [other projects we rely on](docs/credits.md).

[People and contributions](CONTRIBUTORS.md) · [Contribute to MixYun](CONTRIBUTING.md) · [Write a plugin](docs/plugins.md) · [Improve the website and Chinese guides](https://github.com/Mixyun/website)

MixYun's own code is available under [MIT](LICENSE-MIT) or [GPL-3.0](LICENSE-GPL), at your choice. Third-party components retain [their own licenses](docs/license.md).
