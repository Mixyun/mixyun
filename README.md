<p align="center"><strong>简体中文</strong> · <a href="README.en.md">English</a></p>

<p align="center">
  <img src="brand/icon.png" width="104" height="104" alt="混云 Mixyun" />
</p>

<h1 align="center">混云 Mixyun</h1>

<p align="center">
  <strong>常听的歌散在不同平台？放进同一个播放队列。</strong>
</p>

<p align="center">把本地音乐、串流服务和自建音乐库放在一起搜。想听哪个版本，展开就能选。</p>

<p align="center">
  <a href="https://github.com/Shizuku11451/mixyun/releases/latest"><img src="https://img.shields.io/github/v/release/Shizuku11451/mixyun?style=flat-square" alt="最新版本" /></a>
  <a href="https://github.com/Shizuku11451/mixyun/actions/workflows/ci.yml"><img src="https://img.shields.io/github/actions/workflow/status/Shizuku11451/mixyun/ci.yml?style=flat-square&label=CI" alt="CI" /></a>
  <img src="https://img.shields.io/badge/macOS%20%7C%20Windows%20%7C%20Linux%20%7C%20Android%20%7C%20CLI-555?style=flat-square" alt="全平台支持" />
  <a href="#隐私与许可证"><img src="https://img.shields.io/badge/license-MIT%20%2F%20GPL--3.0-blue?style=flat-square" alt="许可证" /></a>
</p>

<p align="center">
  <a href="https://github.com/Shizuku11451/mixyun/releases/latest"><strong>下载安装</strong></a> ·
  <a href="https://github.com/Shizuku11451/mixyun-plugins">插件市场</a> ·
  <a href="docs/getting-started.md">使用文档</a> ·
  <a href="CHANGELOG.md">更新日志</a> ·
  <a href="https://github.com/Shizuku11451/mixyun/issues">反馈问题</a>
</p>

<p align="center">
  <img src="docs/mixyun/now-playing.webp" alt="混云正在播放页：封面取色背景、逐字歌词与中文翻译、无损音质标记" />
</p>

## 核心亮点

- **一个搜索框，一条播放队列** · 同时搜索已启用的音源，哪个先返回就先听哪个。同一录音会折叠成一组，展开就能比较版本和音源。
- **把常用音源接进来** · 内置 YouTube Music、Spotify、本地音乐、Navidrome、Jellyfin 和 WebDAV。<a href="https://github.com/Shizuku11451/mixyun-plugins">插件市场</a>里的音源可接入搜索、账户、首页、音乐库和漫游。
- **想接着听，就打开漫游** · 从多个音源找下一首，按心情选熟悉、均衡或探索。推荐会显示理由，品味学习默认关闭。
- **边听边看逐字歌词** · 支持翻译、悬浮歌词、macOS 刘海和 Windows 任务栏歌词。遇到错版歌词，可以为单曲切换来源、微调时间。
- **原生播放与音质** · 纯 Go 音频引擎支持无损 FLAC、无缝播放、ReplayGain 和十段 EQ。提供 macOS、Windows、Linux 和 Android 客户端。
- **把队列带到另一台电脑** · 通过 GitHub 私有仓库或 WebDAV 同步音乐库和设置，开启队列同步后，退出一台再启动另一台就能接着听。也可在局域网内手动把播放移交给已配对的设备。

还可用终端控制播放：TUI 和命令行可连接正在运行的桌面端，也可单独启动无头 `daemon`。本地 MCP 提供给 AI 助手使用。

> **还有更多**：4 套布局 · 14 套内置主题与封面动态取色 · OBS 直播歌曲浮层 · Chromecast 投屏 · Last.fm / ListenBrainz / Discord 联动。

## 界面预览

<table>
  <tr>
    <td width="50%"><img src="docs/mixyun/search.webp" alt="统一搜索与混合队列" /></td>
    <td width="50%"><img src="docs/mixyun/lyrics-stage.webp" alt="全屏逐字歌词与翻译" /></td>
  </tr>
  <tr>
    <td align="center"><sub>统一搜索与混合队列</sub></td>
    <td align="center"><sub>全屏逐字歌词与翻译</sub></td>
  </tr>
  <tr>
    <td width="50%"><img src="docs/mixyun/float-lyrics.webp" alt="悬浮歌词窗口" /></td>
    <td width="50%"><img src="docs/mixyun/notch.webp" alt="macOS 刘海歌词" /></td>
  </tr>
  <tr>
    <td align="center"><sub>无边框悬浮歌词（macOS / Windows）</sub></td>
    <td align="center"><sub>刘海歌词（macOS）</sub></td>
  </tr>
  <tr>
    <td colspan="2"><img src="docs/mixyun/taskbar-lyrics.webp" alt="Windows 任务栏歌词" /></td>
  </tr>
  <tr>
    <td colspan="2" align="center"><sub>任务栏歌词（Windows）</sub></td>
  </tr>
</table>

## 下载安装

前往 [Releases](https://github.com/Shizuku11451/mixyun/releases/latest) 下载对应版本（首次运行、Linux 依赖与 Flatpak 见 [快速开始](docs/getting-started.md)）：

| 平台 | 文件 |
| --- | --- |
| **macOS 12+**（Apple 芯片 / Intel） | `mixmusic-版本号-macos-universal.dmg` |
| **Windows 10 / 11**（x64 / ARM64） | `mixmusic-版本号-windows-架构-setup.exe` 或 `-portable.zip` |
| **Linux**（x64 / ARM64） | `.deb` · `.rpm` · `.AppImage` · `.flatpak` · `.tar.gz` |
| **Android 8+** | `mixyun-版本号-android.apk`（或 `-arm64-v8a` / `-armeabi-v7a` / `-x86_64`） |
| **终端客户端**（macOS / Linux / Windows） | `mixyun-版本号-系统-架构.tar.gz`（Windows 为 `.zip`） |

> 桌面端安装包沿用 `mixmusic-` 文件名前缀，安装后的应用名为混云（Mixyun）。

<details>
<summary><strong>从源码构建</strong>（桌面端需 Go 1.27.3+ 与 Bun 1.2+，终端客户端仅需 Go）</summary>

```sh
git clone https://github.com/Shizuku11451/mixyun
cd mixyun

# 桌面端
bun install
bun run dev     # 开发模式
bun run build   # 打包到 build/

# 终端客户端（CLI / TUI / daemon）
go build -o mixyun ./cmd/mixyun-tui
```

更多开发与扩展指南见 [终端客户端](docs/terminal.md)、[AI 助手（MCP）](docs/ai-assistants.md)、[插件开发](docs/plugins.md)、[架构文档](docs/architecture/README.md) 与 [贡献指南](CONTRIBUTING.md)。

</details>

## 隐私与许可证

- **零遥测**：无自建账号或服务器，凭据保存在系统钥匙串，本地品味画像与音乐文件仅留在本机（详见 [数据与隐私](docs/data-and-privacy.md)）。
- **开源致谢**：混云源自 [MixMusic](https://github.com/fzn0x/mixmusic)，现已独立开发。感谢 MixMusic 的作者和所有贡献者。
- **双许可**：按 [MIT](LICENSE-MIT) 或 [GPL-3.0](LICENSE-GPL) 发布。
