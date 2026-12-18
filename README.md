<p align="center"><strong>简体中文</strong> · <a href="README.en.md">English</a></p>

<p align="center">
  <img src="brand/icon.png" width="104" height="104" alt="混云 Mixyun" />
</p>

<h1 align="center">混云 Mixyun</h1>

<p align="center">
  <strong>多源合一 · 轻量高性能 · 更懂你的漫游 · CLI &amp; MCP 让 Agent 帮你管音乐 · 多端同步</strong>
</p>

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

<table>
  <tr>
    <td width="50%" valign="top">
      <strong>多源合一</strong><br />
      内置 YouTube Music、Spotify、Navidrome、Jellyfin、WebDAV NAS 与本地无损（支持 <code>.cue</code> 分轨），通过 <a href="https://github.com/Shizuku11451/mixyun-plugins">mixyun-plugins</a> 安装的音源插件原生融入账户扫码、首页、搜索、音乐库与漫游。统一搜索按源渐进返回，自动折叠跨平台同录音分组，随时展开切源。
    </td>
    <td width="50%" valign="top">
      <strong>轻量化、高性能</strong><br />
      纯 Go 原生 GPU 绘制，不套 Electron、不依赖 FFmpeg。自研音频引擎原生解码 FLAC / Opus / AAC / MP3 / WAV / Vorbis，低内存、启动快、滚动顺滑，支持无缝播放、ReplayGain、macOS 原采样率直出、十段 EQ（AutoEq）与变速不变调。
    </td>
  </tr>
  <tr>
    <td width="50%" valign="top">
      <strong>更懂你的漫游与推荐</strong><br />
      内置多音源漫游，提供<strong>熟悉 / 均衡 / 探索</strong>三档模式，跨本地、自建库与插件音源自动发现下一首。每首歌展示推荐理由，「不感兴趣」一键撤销；品味画像纯本地保存且默认关闭学习，随时查看、遗忘、导出或清除。
    </td>
    <td width="50%" valign="top">
      <strong>CLI &amp; MCP，让你的 Agent 帮你管音乐</strong><br />
      提供纯 Go 终端客户端 <code>mixyun</code>（支持 <code>--json</code> CLI、交互式 TUI 与无头 <code>daemon</code>，桌面端运行时自动无缝遥控）以及本地 MCP 服务——让 AI Agent 直接帮你跨源搜歌、编排播放队列、切歌、读歌词与管理歌单。
    </td>
  </tr>
  <tr>
    <td width="50%" valign="top">
      <strong>多端同步，无缝接力</strong><br />
      覆盖 macOS、Windows、Linux、Android 与终端。支持通过 GitHub 私有仓库或 WebDAV 同步设置、音乐库、混合歌单、播放记录、队列与插件；另支持一键打包备份恢复、局域网设备互控与播放接力。
    </td>
    <td width="50%" valign="top">
      <strong>逐字歌词与桌面多形态浮层</strong><br />
      多源歌词排序 + 歌词插件，单曲独立选源、确认录音与时间轴微调；内置 11 种兼容 OpenAI 的大模型翻译预设与本地离线罗马音/多语言转写；配齐 6 套全屏样式与分享卡片、悬浮歌词、macOS 刘海/菜单栏与 Windows 任务栏歌词。
    </td>
  </tr>
</table>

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
