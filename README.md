<p align="center"><strong>简体中文</strong> · <a href="README.en.md">English</a></p>

<p align="center">
  <img src="brand/icon.png" width="112" height="112" alt="混云图标，深蓝底上的天蓝耳机和奶白云朵" />
</p>

<h1 align="center">混云 Mixyun</h1>

<p align="center"><strong>网易云音乐、YouTube Music、Spotify、本地音乐和 Navidrome，放进同一个播放器。</strong></p>

<p align="center">适用于 macOS、Windows、Linux 和 Android 的原生音乐播放器，另提供纯 Go 终端客户端 <code>mixyun</code>：中文界面、无损无缝播放、逐字歌词与翻译、多端同步，以及悬浮、刘海和任务栏歌词。</p>

<p align="center">
  <a href="https://github.com/Shizuku11451/mixyun/releases/latest"><img src="https://img.shields.io/github/v/release/Shizuku11451/mixyun" alt="最新版本" /></a>
  <a href="https://github.com/Shizuku11451/mixyun/actions/workflows/ci.yml"><img src="https://github.com/Shizuku11451/mixyun/actions/workflows/ci.yml/badge.svg" alt="CI" /></a>
  <img src="https://img.shields.io/badge/platform-macOS%20%7C%20Windows%20%7C%20Linux%20%7C%20Android-lightgrey" alt="macOS、Windows、Linux 和 Android" />
  <a href="#许可证"><img src="https://img.shields.io/badge/license-MIT%20or%20GPL--3.0-blue" alt="MIT 或 GPL-3.0" /></a>
</p>

<p align="center">
  <a href="https://github.com/Shizuku11451/mixyun/releases/latest">下载</a> ·
  <a href="CHANGELOG.md">更新日志</a> ·
  <a href="https://github.com/Shizuku11451/mixyun/issues">反馈问题</a>
</p>

<p align="center">
  <img src="docs/mixyun/now-playing.webp" alt="混云的正在播放页：播放 secret base，封面的颜色铺满窗口，右边日文歌词逐字亮起，每行下面是中文翻译，封面下标着 FLAC 24 位 44.1 kHz" />
</p>

> 混云源自 [MixMusic](https://github.com/fzn0x/mixmusic)，一个把 YouTube Music 和 Spotify 放在一起的播放器。混云在它的基础上加入网易云音乐、Navidrome、简体中文界面、更多面向中文用户的桌面与全屏歌词功能、GitHub 私有仓库多端同步、Android 手机端与终端客户端 `mixyun`，现已独立开发，不再跟随 MixMusic。感谢 MixMusic 的作者和贡献者。

## 功能

### 多源合一，一个播放器

- **一个搜索框搜遍所有来源**：同时搜索网易云音乐、YouTube Music、Spotify 和本地音乐，并可切换到 **YouTube** 搜索普通视频（Live、翻唱、教程、直播等）直接收听音频；结果标明来源，支持输入联想以及按播放量、最新等排序。
- **一个播放队列，混合歌单**：不同服务的歌曲可以排进同一个队列、存进同一个歌单（混合歌单），也可以导入各服务的歌单；在 `设置 › 音乐来源` 可按需关闭不用的音源，保持界面清爽。
- **网易云音乐**：支持扫码、手机号验证码登录（Android 端可直接唤起网易云音乐 App 授权）；查看每日推荐（跨天自动刷新）和个人歌单，支持将歌单一键同步到混云的"喜欢的歌曲"并关注歌手；按标签/语种/年代/曲风（带代表封面背景的卡片）或心动模式漫游，队列播完自动续上；音质可选，最高无损 FLAC（需要账号有相应权限）。
- **YouTube Music**：不登录也能直接播放；登录后有首页推荐、喜欢的歌曲、歌单和播放记录，以及播客（支持章节和字幕文字稿）。可开启 SponsorBlock 自动跳过非音乐、赞助、前奏等片段并在进度条上高亮标注。
- **Spotify**：在混云里直接播放（需要 Premium，Windows 和 macOS），通过 Spotify Connect 控制手机或音箱，或者自动匹配 YouTube Music 上的同一首录音来播放（不需要 Premium）。
- **Navidrome 自建音乐库**：在 `设置 › 账户` 连接个人 Navidrome（Subsonic API）服务器，浏览专辑和歌手、关注歌手，并以原始音质直接播放。
- **飞牛 NAS（桌面端）**：先在系统中挂载 SMB/NFS 音乐共享，再到设置搜索 `飞牛` 添加目录。推荐使用只读账号；重连后在原路径重新扫描。手机端可连接 NAS 上另行部署的 Navidrome。[挂载说明](docs/local-music.md#feiniu-fnos-and-other-nas-shares)
- **本地音乐与离线收听**：监听电脑文件夹并增量扫描，支持 MP3、FLAC、WAV、M4A（AAC-LC）、Opus 和 Vorbis；支持直接打开 `.cue` 分轨文件无缝播放整轨 FLAC；内置标签与封面编辑器，自动合并同曲多版本（如 FLAC 与 MP3 合并显示并优先播放无损）；网易云音乐可按原格式（MP3 或 FLAC）下载离线收听，YouTube Music 播放过的歌曲自动进入可设容量的离线缓存。

### 歌词

- **逐字歌词与多源排序**：支持逐字时间轴高亮；在 `设置 › 歌词` 自由开关并拖动排序歌词来源（网易云音乐、Better Lyrics、Unison、LRCLIB、YouTube Music、YouTube 字幕），可开启"优先逐字歌词"；本地音乐直接读取文件内嵌歌词或同名 `.lrc`（含增强逐字 LRC），离线也能显示。
- **MV 歌词自动对齐与手动微调**：播放 YouTube MV 时在本机比对原曲与视频音频，自动校准前奏/片尾偏移并缓存；支持单曲和全局歌词时间微调（方便补偿蓝牙耳机延迟）。
- **歌词翻译**：优先使用网易云音乐里听众写的中文翻译；没有时用机器翻译，可选 Unison，或接入任意兼容 OpenAI 接口的大模型服务（内置 OpenAI、OpenRouter、Gemini、DeepSeek、Groq、Mistral、xAI、Together AI、NVIDIA NIM、Ollama、LM Studio 等 11 个预设以及自定义接口），中英混排句仅翻译外语部分。
- **日文罗马音与多语言转写**：日文歌词在本机分词生成罗马音（kagome），同时支持韩文、俄文、泰文、印地语、希腊语等二十余种文字在本机转写为拉丁字母（不上传歌词）。
- **全屏歌词与分享卡片**：内置 6 种排版样式（Spotlight、Glow、Focus、Simple、Bold、Calm）和字号调节，背景为模糊封面，右侧一列显示队列封面；桌面端支持逐字跳动小球与多种换行轨迹；支持勾选多行歌词一键保存为方形或竖版分享图片卡片。
- **悬浮歌词窗口**（macOS 和 Windows）：无边框无背景，纯描边歌词浮在其他应用上面，支持逐字高亮、长句滚动和锁定位置，鼠标移上去才显示底色和播放控制。
- **刘海歌词**（macOS）：围绕屏幕刘海显示播放器和平滑滚动的歌词。
- **任务栏歌词**（Windows）：在任务栏逐字显示歌词和翻译，平滑滚动换行，点封面展开一个小播放器。
- **菜单栏歌词**（macOS）：在菜单栏显示正在唱的那一句。

### 音频引擎与声音

- **纯 Go 自研音频引擎**：内置 Opus、AAC-LC、AC-3 / E-AC-3、FLAC、MP3、WAV、Vorbis 解码与高质量重采样，无需安装 FFmpeg。
- **无损与高阶音频**：本地文件无缝播放（Gapless，含 `.cue` 分轨）、ReplayGain 单曲/专辑响度平衡（防削波），以及 macOS 指定输出设备时的 FLAC 原采样率直出（不重采样）。
- **十段均衡器与耳机校准（AutoEq）**：内置多套音效预设，并支持导入 AutoEq / Equalizer APO 格式的 `ParametricEQ.txt` 参数均衡文件，实时绘制频响曲线并在可能削波时提醒。
- **播放调节与输出**：淡入淡出、响度均衡、音量平滑、0.5×–3× 变速不变调（歌曲与播客分别记忆）、5.1 环绕声（支持多声道直出或按标准下混立体声）；正在播放页显示当前音质、输出设备和音频处理链路，支持封面频谱可视化、动态 GIF 封面、自由切换输出设备以及投屏到 Chromecast / Nest 设备。

### Android 手机端

- **专为触屏设计的界面**：底部悬浮药丸导航栏（**首页、漫游、音乐库、设置**，支持横向拖动和轻滑切页）和悬浮播放条（支持毛玻璃磨砂效果），点播放条滑出正在播放页，左右滑动切换封面 / MV 视频、歌词和队列；搜索栏随结果滚动自动收起。
- **手势与交互**：歌曲行支持左滑/右滑快捷喜欢、下一首播放或加入队列，下拉刷新页面，支持可开关的触觉反馈；全屏歌词支持随手机横屏自动旋转。
- **系统与本地集成**：锁屏、通知栏、蓝牙与耳机线控播放，来电或拔出耳机自动暂停，切到后台自动保存当前页面和队列；授权后直接播放手机 `Music` 文件夹里的本地歌曲；通过系统分享面板分享链接、封面或歌词卡片。
- **省流量与便捷登录**：支持移动数据自动降质（省流量模式）和默认仅 Wi-Fi 下载；网易云音乐支持直接唤起手机 App 授权登录，Spotify 在内置窗口完成授权；外观支持跟随系统或按每日时间段自动切换深浅色。

### 终端客户端（`mixyun`）

- **轻量纯终端运行**：基于同一套 Go 核心构建，不依赖 GPU、GTK 或 WebView，共享电脑版的音乐库、设置、系统钥匙串凭据和歌词来源。
- **独立播放 / 自动联动**：电脑版未运行时可独立解码播放（Linux 支持 MPRIS 媒体控制）；电脑版正在运行时自动作为本地遥控器接入，无需额外配置。
- **终端专属体验**：支持在终端内直接用半块字符渲染网易云音乐登录二维码，提供同步逐字歌词、队列管理、搜索、账户管理和全键盘操作。
- **键盘操作**：按 `/` 编辑搜索词，`Enter` 提交，`Esc` 撤销输入。用 `Tab` 切换分类，`↑` / `↓` 选歌，`PgUp` / `PgDn` 翻页，`Home` / `End` 跳到首尾。按 `Enter` 播放或打开，`a` 加入队列，`?` 查看全部快捷键。
- **鼠标操作**：点击标签切换页面，滚轮移动列表选中行，单击歌曲播放。点击底部播放图标可暂停或继续，点击进度条跳转，音量区支持滚轮调节和单击静音。
- **分来源搜索**：先返回的结果可以直接播放，其他结果依次追加。来源旁的数字是返回的条目数，`…` 表示加载中，`!` 表示失败。点击失败来源可单独重试，按 `R` 重试首个失败来源。

### 多端同步与备份

- **多端同步**：在 `设置 › 云同步` 选择 GitHub 私有仓库或 WebDAV，同步设置、音乐库、混合歌单、播放记录、播客进度、队列和插件。WebDAV 需预先创建私有 HTTPS 目录，支持强 ETag 和条件写入。使用前建议导出本地备份；远端快照不加密，编码后上限 64 MiB，不含音乐文件。
- **一键备份与恢复**：在 `设置 › 云同步 › 备份与恢复` 将设置、音乐库、播放记录、队列和插件打包导出为单个备份文件，换电脑一键恢复（不含登录凭据）。
- **Last.fm、ListenBrainz 与 Discord**：记录听过的歌，离线记录联网后补发，支持自建 ListenBrainz 兼容服务（如 Maloja），喜欢的歌可同步为"喜爱"；在 Discord 个人资料显示正在听的歌。

### 按你的习惯来

- **高度自定义**：4 种桌面布局（Blend、Expressive、Crate、Tiles）、14 套内置主题（深色和浅色分别选择，支持跟随系统/定时切换深浅色、封面取色、正在播放页全窗模糊封面背景、无边框窗口与外部配色文件），支持社区市场一键安装主题和插件。
- **键盘优先与脚本集成**：所有命令均可自定义快捷键，支持全局快捷键、命令面板（<kbd>Ctrl</kbd> <kbd>K</kbd>）和置顶迷你播放器；支持命令行播控参数（如 `Mixyun --next`）和 `mixmusic://` 链接，方便接入 Stream Deck 或快捷键脚本。
- **统计与直播组件**：播放热力图、年度回顾、常听的语言和曲风，以及各服务播放分布；内置仅限本机的 OBS 直播歌曲浮层（HTTP / SSE）服务。
- **局域网远程控制与 AI 助手（MCP）**：同局域网多台设备配对互控与队列接力；开启本地 MCP 服务后，Claude Desktop、Claude Code、Cursor、VS Code 等 AI 助手可直接查询和控制播放。
- **中文界面**：界面完整翻译成简体中文，桌面端设置按 12 个主题分区排列并支持实时搜索。

## 截图

<table>
  <tr>
    <td><img src="docs/mixyun/search.webp" alt="搜索 YOASOBI：网易云音乐、YouTube Music 和 Spotify 的歌混在同一个列表里，每条标着服务；右边的播放队列同样混着三个服务" /></td>
    <td><img src="docs/mixyun/lyrics-stage.webp" alt="全屏歌词：左边是封面和播放按钮，中间逐字歌词和中文翻译，右侧一列是队列里的封面" /></td>
  </tr>
  <tr>
    <td align="center"><sub>一个搜索框搜多个服务</sub></td>
    <td align="center"><sub>全屏歌词</sub></td>
  </tr>
  <tr>
    <td><img src="docs/mixyun/float-lyrics.webp" alt="悬浮歌词窗口：封面、歌名，正在唱的一句和下一句" /></td>
    <td><img src="docs/mixyun/notch.webp" alt="从刘海展开的播放器：封面、进度和播放按钮，右边是歌词" /></td>
  </tr>
  <tr>
    <td align="center"><sub>悬浮歌词窗口</sub></td>
    <td align="center"><sub>刘海歌词（macOS）</sub></td>
  </tr>
  <tr>
    <td colspan="2"><img src="docs/mixyun/taskbar-lyrics.webp" alt="Windows 任务栏上，应用图标右边显示封面和正在唱的歌词" /></td>
  </tr>
  <tr>
    <td colspan="2" align="center"><sub>任务栏歌词（Windows）</sub></td>
  </tr>
</table>

## 安装

到 [Releases 页面](https://github.com/Shizuku11451/mixyun/releases/latest) 下载对应系统的安装包：

| 系统 | 文件 |
| --- | --- |
| macOS 12 及以上（Apple 芯片和 Intel） | `mixmusic-版本号-macos-universal.dmg` |
| Windows 10 / 11（x64 和 ARM64） | `mixmusic-版本号-windows-架构-setup.exe`，或免安装的 `-portable.zip` |
| Debian / Ubuntu（x64 和 ARM64） | `.deb` |
| Fedora / openSUSE（x64 和 ARM64） | `.rpm` |
| 任意 Linux（x64 和 ARM64） | `.AppImage`、`.flatpak`，或 `.tar.gz` 配合 `install.sh` |
| Android 8 及以上（手机和平板） | `mixyun-版本号-android.apk`（全架构通用）；或对应芯片、更小的 APK：`-arm64-v8a.apk`（2017 年以来几乎所有手机）、`-armeabi-v7a.apk`（较旧和低价手机）、`-x86_64.apk`（Chromebook / 模拟器） |
| 终端客户端（Linux / macOS / Windows，x64 和 ARM64） | `mixyun-版本号-系统-架构.tar.gz`（Windows 为 `.zip`） |

> 桌面端安装包文件名暂时沿用 `mixmusic-` 开头，装好后应用名就是混云（Mixyun）。

**终端客户端**：解压后运行 `./mixyun`（Windows 用 `.\mixyun.exe`）。从 v0.9.1 升级时，旧脚本仍可用 `mixyun-tui`，请将包中的两个入口一起放入 `PATH` 所在目录。Linux 上使用 `playerctl -p mixyun` 控制播放。

**macOS 首次打开**：应用还没有经过 Apple 公证，第一次需要在 系统设置 › 隐私与安全性 里点"仍要打开"，或者在终端运行：

```sh
xattr -dr com.apple.quarantine /Applications/Mixyun.app
```

**Windows 首次打开**：安装包还没有签名，如果 SmartScreen 弹出警告，点"更多信息" › "仍要运行"。

**Android 安装**：在手机上用浏览器下载 APK，下载完点开安装。第一次安装时 Android 会提示"出于安全考虑，已禁止安装未知来源的应用"，点"设置"，允许这个浏览器安装应用，再返回继续安装。新版本使用同一签名直接覆盖安装，音乐库和设置都会保留；有新版本时，`设置 › 关于` 会提示并提供对应架构的 APK 下载按钮。

装好后桌面端会自动检查并安装更新（若当前平台的发布包没有自动更新清单，则会提示手动下载）。

## 账户（都是可选的）

在 `设置 › 账户` 登录：

- **网易云音乐**：支持扫码、手机号验证码登录，Android 端支持直接唤起网易云音乐 App 授权；登录后可用自己的歌单、喜欢的音乐和心动模式，VIP 账号可播放更高音质。
- **YouTube Music**：在 Google 官方页面登录，使用自己的首页、喜欢的歌曲、歌单和播放记录。不登录也能搜索和播放。
- **Spotify**：使用自己的音乐库；在混云里直接播放需要 Premium 及自建 Spotify App（配置步骤见 [docs/spotify.md](docs/spotify.md)）。
- **Navidrome**：填入个人服务器地址、用户名和密码，浏览并原品质播放自建音乐库。
- **Last.fm、ListenBrainz**：记录听歌，并可将喜欢的歌曲同步为"喜爱"。

## 从源码构建

### 桌面端

需要 [Go](https://go.dev/dl/) 1.27.3 或更高版本、[Bun](https://bun.sh) 1.2 或更高版本，以及 Git：

```sh
git clone https://github.com/Shizuku11451/mixyun
cd mixyun
bun install
bun run dev     # 开发模式运行
bun run build   # 构建安装包，输出到 build/
```

Linux 运行还需要 GTK 3、PulseAudio（或 PipeWire / ALSA）、WebKitGTK 4.1 等运行库，详见[英文 README](README.en.md#linux)。

### 终端客户端（`mixyun`）

仅需 Go 1.27.3 或更高版本，无需 Bun 或图形库：

```sh
go run ./cmd/mixyun-tui
# 或编译二进制：
go build -o mixyun ./cmd/mixyun-tui
```

直接运行 `./mixyun` 或 `./mixyun tui` 进入交互界面。无桌面环境可在一个终端运行 `./mixyun daemon`，按 Ctrl+C 保存并退出。在另一个终端控制同一数据目录下的桌面、TUI 或后台实例：

```sh
./mixyun status --json
./mixyun search "晴天" --source netease --limit 5 --json
./mixyun search "晴天" --source qqmusic --limit 5 --json
./mixyun check --source qqmusic --id MID --json  # 只诊断一首歌，不播放
./mixyun play --id ne:123456  # 替换为搜索结果中的 ID
./mixyun play --query "晴天" --source netease  # 用首条结果替换播放队列
./mixyun queue --json
./mixyun queue add ne:123456   # 追加到手动队列末尾
./mixyun queue next ne:123456  # 插到当前歌曲之后，空闲时开始播放
./mixyun queue move 5 2        # 将索引 5 移至索引 2
./mixyun queue remove 3        # 移除索引 3
./mixyun volume 35
./mixyun seek 60
./mixyun pause
./mixyun play
./mixyun next
./mixyun previous
```

`queue` 与 `queue list` 等价。移动和移除只作用于待播条目，索引从 0 开始。脚本优先使用 `queue --json` 返回的条目 `uid`，例如 `mixyun queue remove @UID` 或 `mixyun queue move @FROM_UID @TO_UID`。重复歌曲各有独立 UID，队列重建后需重新读取。

`--source qqmusic` 可独立查询 QQ 音乐公开歌曲资料，单次最多返回首屏 50 首。JSON 的 `songs` 包含歌曲 MID、标题、歌手和官方链接。`mode` 为 `search` 时可附带专辑、封面和时长。搜索返回业务码 2001 时，混云会尝试歌曲联想并标记 `mode` 为 `suggestions`。`tracks` 提供可用于播放和入队的 `qq:` ID。`playable` 表示客户端支持该音源，单曲权限由平台决定。

`mixyun check --source qqmusic --id MID --json` 用搜索返回的 14 位歌曲 MID 检查匿名访问权限。`ok` 表示诊断成功。`full` 表示首段解码成功且音频标称时长与曲库相差不超过 2 秒。`preview` 表示疑似试听，`restricted` 表示匿名播放受限，`unavailable` 表示缺少播放地址，其余情况标为 `unknown`。`duration_ms` 和 `audio_ms` 分别记录曲库和音频的时长。

`--source` 可选 `netease`、`youtube`、`spotify`、`bilibili`、`qqmusic`、`kugou`、`navidrome` 或 `file`，可用范围取决于音源开关、登录状态与本地索引。省略时搜索全部可用播放来源。`play --id` 和 `play --query` 会替换当前队列。`seek` 使用秒，JSON 里的位置和时长使用毫秒，队列序号从 0 开始。命令受理返回 0，执行或连接失败返回 1，参数错误返回 2。播放加载期间用 `status --json` 复查 `track.id`、`playing`、`loading` 和 `error`。控制连接使用本机回环地址和数据目录内的临时令牌。

### QQ 音乐

在设置的音乐来源中启用「QQ 音乐」，即可在桌面搜索页选择该来源，或在终端搜索结果中选择歌曲。当前使用 QQ 音乐公开提供的音频。需要账号权益、仅提供试听或缺少播放地址时会提示原因。

终端独立搜索和 `check` 支持直接运行。播放、入队和定位需先启动桌面端、TUI 或 daemon。下面的 `play` 会替换当前队列，`queue add` 用于追加歌曲。

```sh
mixyun search "春日影" --source qqmusic --json
mixyun play --id qq:004Fy3wu3A1gHG
mixyun seek 30
mixyun queue add qq:004Fy3wu3A1gHG
```

### 酷狗音乐

酷狗接入仍为实验性，默认关闭；新安装和旧版本的设置文件都不会自动启用它，在设置 → 插件 → 音乐来源中手动启用「酷狗音乐」后，桌面搜索页和终端才使用它，启用状态在重启后保留；「重置音乐来源」仍保持关闭。酷狗使用匿名公开搜索与旧版公开歌曲信息接口，音频为 128 kbps MP3，临时播放地址每次播放时重新获取，只保存在内存中。

搜索返回的 32 位文件哈希（`FileHash`）是录音标识，终端使用 `kg:HASH` 点播或入队；队列和收藏中的酷狗条目在播放前会通过公开歌曲信息接口重新核对哈希回显、标题、歌手与时长，并读取音频首段核对 MP3 与完整长度。酷狗明确拒绝的付费/受限录音（例如「需要付费」）会显示原因且不会替换当前队列；接口未签名或需要登录的播放网关不会实现，也不做签名绕过。所有接口与临时音频地址的重定向只允许停留在酷狗自有 HTTPS 主机。

酷狗没有公开的音频指纹校验之外的替换检测能力：同一哈希的录音若被服务端换成另一段长度相同的音频，仅靠公开元数据无法区分；另外旧版播放接口属于遗留路径，可能随时变化。酷狗暂不提供歌词、歌单或账号同步。

```sh
mixyun search "春日影" --source kugou --json
mixyun play --id kg:8E83BF91E143C3574FCF3F5716F249E5
```

### Bilibili 音频

在「设置 → 账号 → Bilibili」打开二维码，用哔哩哔哩客户端扫码并确认。登录后在「音乐库 → Bilibili」查看自己创建的收藏夹，点击收藏夹可分页读取并播放其中的公开视频。收藏夹为只读，登录凭据由系统凭据存储保管。会话失效后重新扫码，退出时清除本机保存的 B 站会话。

在搜索页选择 Bilibili，输入关键词搜索公开视频，或输入完整 BV 号列出分 P。歌曲列表显示视频标题和 UP 主。关键词结果默认播放第一 P，指定分 P 的条目按 CID 保存。设置中的音乐来源开关控制聚合搜索。高音质和节省流量分别选择可用 AAC-LC 音轨中的最高和最低码率。可用内容取决于 B 站公开接口的响应。

```sh
mixyun search '春日影' --source bilibili --json
mixyun search BV1Yiz3YxEJM --source bilibili --limit 50 --json
mixyun queue next bv:BV1Yiz3YxEJM.27041205413
```

### Android

需要 Android SDK、NDK 和 JDK 17+，构建方式详见 [docs/architecture/phones.md](docs/architecture/phones.md)：

```sh
bun run build -- -platform android/arm64
```

## 隐私

混云没有自己的账号体系和服务器，也不做统计和遥测。登录凭据和同步令牌保存在系统钥匙串里，只发给对应的服务；本地音乐文件不会上传。多端同步只连接你指定的 GitHub 私有仓库或 WebDAV 服务器；局域网远程控制为点对点直连；OBS 直播浮层与 MCP AI 助手仅监听本机 `127.0.0.1`。歌词翻译选了大模型时，歌词会发给你填写的服务，API 密钥只通过 HTTPS 发送（本机地址除外）。

## 许可证

可任选 [MIT](LICENSE-MIT) 或 [GPL-3.0](LICENSE-GPL) 使用，与原项目 MixMusic 相同。
