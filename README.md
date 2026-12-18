<p align="center"><strong>简体中文</strong> · <a href="README.en.md">English</a></p>

<p align="center">
  <img src="brand/icon.png" width="112" height="112" alt="混云图标，深蓝底上的天蓝耳机和奶白云朵" />
</p>

<h1 align="center">混云 Mixyun</h1>

<p align="center"><strong>多源聚合、个性化漫游、逐字歌词与插件扩展，放进同一个原生音乐播放器。</strong></p>

<p align="center">覆盖 macOS、Windows、Linux、Android 与纯 Go 终端客户端 <code>mixyun</code>：渐进跨源搜索、纯 Go 无损音频引擎、悬浮 / 刘海 / 任务栏歌词、多端同步，以及独立插件市场。</p>

<p align="center">
  <a href="https://github.com/Shizuku11451/mixyun/releases/latest"><img src="https://img.shields.io/github/v/release/Shizuku11451/mixyun" alt="最新版本" /></a>
  <a href="https://github.com/Shizuku11451/mixyun/actions/workflows/ci.yml"><img src="https://github.com/Shizuku11451/mixyun/actions/workflows/ci.yml/badge.svg" alt="CI" /></a>
  <img src="https://img.shields.io/badge/platform-macOS%20%7C%20Windows%20%7C%20Linux%20%7C%20Android%20%7C%20TUI-lightgrey" alt="macOS、Windows、Linux、Android 与 TUI" />
  <a href="#许可证"><img src="https://img.shields.io/badge/license-MIT%20or%20GPL--3.0-blue" alt="MIT 或 GPL-3.0" /></a>
</p>

<p align="center">
  <a href="https://github.com/Shizuku11451/mixyun/releases/latest">下载</a> ·
  <a href="docs/getting-started.md">文档</a> ·
  <a href="https://github.com/Shizuku11451/mixyun-plugins">插件市场</a> ·
  <a href="CHANGELOG.md">更新日志</a> ·
  <a href="https://github.com/Shizuku11451/mixyun/issues">反馈问题</a>
</p>

<p align="center">
  <img src="docs/mixyun/now-playing.webp" alt="混云正在播放页：封面取色背景、逐字歌词与中文翻译、无损音质标记" />
</p>

> 混云源自 [MixMusic](https://github.com/fzn0x/mixmusic)，现已独立开发。感谢 MixMusic 的作者和贡献者。

## 核心功能

- **多源合一与插件音源原生融入**：内置 YouTube Music、Spotify、Navidrome、Jellyfin、WebDAV NAS（如飞牛 fnOS，支持局域网证书指纹固定）与本地音乐（含 `.cue` 分轨、同曲多版本合并、内嵌标签编辑）。通过独立市场 [mixyun-plugins](https://github.com/Shizuku11451/mixyun-plugins) 可一键安装更多音源插件，直接融入「设置 › 账户」扫码登录、首页货架、统一搜索、音乐库顶栏标签与喜欢的歌曲/歌单列表。
- **渐进搜索与跨平台录音分组**：一个搜索框并发查询所有已启用来源，先返回的源立即可播、失败源可单独重试；自动将高置信度的跨平台同录音折叠为可展开分组，标注版本（Live / Remaster / Instrumental / Remix 等）与音质，随时展开手动切源。
- **内置多音源个性化漫游**：提供**熟悉 / 均衡 / 探索**三档模式，聚合本地库、自建服务与已启用插件音源供曲；展示推荐理由与完全本地的品味画像（默认关闭学习，支持逐项遗忘、导出与清除；「不感兴趣」支持一键撤销）。
- **逐字歌词、单曲选源与多形态浮层**：内置 Better Lyrics、Unison、LRCLIB、YouTube Music、YouTube 字幕与本地 / WebDAV `.lrc` 歌词，并支持歌词插件扩展；每首歌可独立切换歌词源、确认匹配录音、微调时间轴偏移；内置 11 种兼容 OpenAI 的大模型翻译预设与本地离线日文罗马音 / 多语言转写；支持 6 种样式的全屏歌词与分享卡片、悬浮歌词（macOS / Windows）、macOS 刘海与菜单栏歌词、Windows 任务栏歌词。
- **纯 Go 自研音频引擎**：无需 FFmpeg，原生解码 Opus、AAC-LC、AC-3 / E-AC-3、FLAC、MP3、WAV、Vorbis；支持无缝播放、ReplayGain、macOS FLAC 原采样率直出、十段均衡器（可导入 AutoEq 参数）、淡入淡出、变速不变调与 Chromecast 投屏。
- **全平台与终端客户端 `mixyun`**：提供 macOS / Windows / Linux 桌面端、Android 手机端，以及纯 Go 终端客户端（支持交互式 TUI、无头 `daemon` 与自动化 CLI，桌面端运行时自动接入遥控，原生支持插件音源与同步歌词）。
- **自定义、多端同步与生态**：4 种桌面布局、14 套内置主题与封面取色；插件 API v2（支持音源、歌词、加密、Cookie 与自定义 HTTPS 市场源 + SHA-256 校验）；GitHub 私有仓库 / WebDAV 多端同步与一键备份；局域网设备互控、OBS 直播浮层、本地 MCP AI 助手，以及 Last.fm / ListenBrainz / Discord 集成。

## 截图

<table>
  <tr>
    <td><img src="docs/mixyun/search.webp" alt="统一搜索与混合队列" /></td>
    <td><img src="docs/mixyun/lyrics-stage.webp" alt="全屏逐字歌词与翻译" /></td>
  </tr>
  <tr>
    <td align="center"><sub>统一搜索与混合队列</sub></td>
    <td align="center"><sub>全屏歌词</sub></td>
  </tr>
  <tr>
    <td><img src="docs/mixyun/float-lyrics.webp" alt="悬浮歌词窗口" /></td>
    <td><img src="docs/mixyun/notch.webp" alt="macOS 刘海歌词" /></td>
  </tr>
  <tr>
    <td align="center"><sub>悬浮歌词窗口</sub></td>
    <td align="center"><sub>刘海歌词（macOS）</sub></td>
  </tr>
  <tr>
    <td colspan="2"><img src="docs/mixyun/taskbar-lyrics.webp" alt="Windows 任务栏歌词" /></td>
  </tr>
  <tr>
    <td colspan="2" align="center"><sub>任务栏歌词（Windows）</sub></td>
  </tr>
</table>

## 安装

到 [Releases 页面](https://github.com/Shizuku11451/mixyun/releases/latest) 下载对应安装包（首次运行、Linux 依赖与 Flatpak 详情见 [快速开始](docs/getting-started.md)）：

| 平台 | 安装包 |
| --- | --- |
| macOS 12+（Apple 芯片 / Intel） | `mixmusic-版本号-macos-universal.dmg` |
| Windows 10 / 11（x64 / ARM64） | `mixmusic-版本号-windows-架构-setup.exe` 或 `-portable.zip` |
| Linux（x64 / ARM64） | `.deb`、`.rpm`、`.AppImage`、`.flatpak` 或 `.tar.gz` |
| Android 8+ | `mixyun-版本号-android.apk`（或按芯片选择 `-arm64-v8a` / `-armeabi-v7a` / `-x86_64`） |
| 终端客户端（Linux / macOS / Windows） | `mixyun-版本号-系统-架构.tar.gz`（Windows 为 `.zip`） |

> 桌面端安装包文件名暂时沿用 `mixmusic-` 前缀，安装后应用名为混云（Mixyun）。

## 从源码构建

桌面端需要 [Go](https://go.dev/dl/) 1.27.3+ 与 [Bun](https://bun.sh) 1.2+；终端客户端仅需 Go：

```sh
git clone https://github.com/Shizuku11451/mixyun
cd mixyun

# 桌面端
bun install
bun run dev     # 开发模式
bun run build   # 打包到 build/

# 终端客户端（交互式 TUI / daemon / CLI）
go build -o mixyun ./cmd/mixyun-tui
```

更多说明见 [使用文档](docs/getting-started.md)、[插件开发](docs/plugins.md)、[架构文档](docs/architecture/README.md) 与 [贡献指南](CONTRIBUTING.md)。

## 隐私与许可证

混云无自建服务器，不做统计和遥测；凭据保存在系统钥匙串，本地品味画像与音乐文件仅留在本机。详见 [数据与隐私](docs/data-and-privacy.md)。

本项目按 [MIT](LICENSE-MIT) 或 [GPL-3.0](LICENSE-GPL) 双许可发布。
