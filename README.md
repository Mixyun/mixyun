<p align="center"><strong>简体中文</strong> · <a href="README.en.md">English</a></p>

<p align="center"><img src="brand/icon.png" width="84" alt="混云"></p>
<h1 align="center">混云 Mixyun</h1>
<p align="center"><strong>把散在各处的音乐，放进同一个播放器。</strong></p>
<p align="center">本地、NAS 和在线音乐一起搜，放进同一张歌单，让漫游接着放。<br><sub>开源音乐播放器 · macOS · Windows · Linux · Android · 终端</sub></p>
<p align="center"><a href="https://github.com/Shizuku11451/mixyun/releases/latest"><strong>下载混云</strong></a>　 ·　 <a href="https://github.com/Shizuku11451/mixyun-plugins">插件市场</a>　 ·　 <a href="https://github.com/Shizuku11451/mixyun/blob/main/docs/getting-started.md">使用文档</a>　 ·　 <a href="https://github.com/Shizuku11451/mixyun/issues">反馈问题</a></p>

![《春日影 (MyGO!!!!! ver.)》全屏歌词与播放队列](docs/mixyun/haruhikage/stage.png)

## 搜一次《春日影》，选你想听的版本

想听 MyGO!!!!! 的《春日影》？展开第一条结果，就能在网易云音乐和 Spotify 之间选。往下还有 CRYCHIC 的《春日影》和 THE FIRST TAKE 版，可以把它们排在一起，听听同一首歌的不同演绎。

![MyGO!!!!! 的同一版录音有两个音源，CRYCHIC 的不同版本单独列出](docs/mixyun/haruhikage/search.png)

**边搜边听。** 哪个音源先返回，就先显示它的结果。混云会合并匹配度高的同版录音，现场版和翻唱单独列出。来自不同平台的歌，可以排进同一个队列，也可以存进同一张歌单。

**接上自己的音乐库。** 除了本地文件，还可以连接 Navidrome、Jellyfin 和 WebDAV，把 NAS 上的收藏也纳入搜索。换台电脑时，可以通过 WebDAV 或 GitHub 私有仓库同步音乐库和设置。

## 选好音源，接下来交给漫游

<table>
<tr>
<td width="50%"><a href="docs/mixyun/haruhikage/plugins.png"><img src="docs/mixyun/haruhikage/plugins.png" alt="插件市场中的酷狗、QQ 音乐、哔哩哔哩和网易云音乐"></a></td>
<td width="50%"><a href="docs/mixyun/haruhikage/roam.png"><img src="docs/mixyun/haruhikage/roam.png" alt="漫游模式、本机偏好开关与年代分类"></a></td>
</tr>
<tr><td valign="top"><strong>音源插件</strong><br>在「市场 → 插件」里安装网易云音乐、QQ 音乐、酷狗音乐或哔哩哔哩。各插件按自身能力接入搜索、账户、首页、音乐库和漫游。</td>
<td valign="top"><strong>跨源漫游</strong><br>想重听收藏就选「熟悉」，想发现新歌手就选「探索」，也可以用「均衡」让两者穿插播放。每首歌都能看到推荐理由。</td></tr>
</table>

开启口味学习后，漫游会根据收听记录和反馈，从本地库和已启用的音源里挑选下一首。偏好保存在本机，可以查看、导出、逐条删除或清空。

## 每个版本，配自己的歌词

全屏模式下，歌词随歌声逐字点亮，也可以同时显示翻译。如果现场版的歌词跟着录音室版走，可以单独给这首歌换歌词来源，确认匹配的录音。整首歌都慢半拍时，直接调整它的时间轴。

![《春日影》播放页，背景随专辑封面取色，右侧显示日文歌词](docs/mixyun/haruhikage/playing.png)

<table>
<tr><td width="50%"><img src="docs/mixyun/haruhikage/float.png" alt="悬浮歌词"></td><td width="50%"><img src="docs/mixyun/haruhikage/notch.png" alt="MacBook 刘海歌词与播放控制"></td></tr>
<tr><td align="center">Windows 与 macOS 悬浮歌词</td><td align="center">MacBook 刘海歌词</td></tr>
<tr><td colspan="2" align="center"><img src="docs/mixyun/haruhikage/taskbar.png" width="560" alt="Windows 任务栏歌词布局示意"></td></tr>
</table>

<p align="center"><sub>Windows 任务栏歌词示意 · macOS 也支持在菜单栏显示歌词</sub></p>

## 让 Agent 安排下一首

> 这首歌是谁唱的？找一首同歌手的歌，排到下一首。

在桌面端打开 **设置 → 桌面 → AI 助手**，启用本地 MCP，把混云提供的配置复制到助手中。连接后，助手就能查看当前播放、搜索音乐、读取歌单和安排下一首。[查看接入步骤](https://github.com/Shizuku11451/mixyun/blob/main/docs/ai-assistants.md)

喜欢用键盘点歌，可以运行 `mixyun` 打开终端界面，搜歌、看歌词、管理队列。命令行可以连接正在运行的桌面端，也可以配合服务器上的独立守护进程使用。

~~~sh
mixyun status --json
mixyun search '春日影' --limit 5 --json
mixyun queue --json
~~~

[终端客户端文档](https://github.com/Shizuku11451/mixyun/blob/main/docs/terminal.md) · [插件开发](https://github.com/Shizuku11451/mixyun/blob/main/docs/plugins.md)

## 音频输出与性能

在 macOS 上用 USB DAC 听 FLAC 时，混云可以将兼容设备切换到当前曲目的原采样率。停止播放后，混云会恢复设备设置。

桌面端和终端共用 Go 播放核心，常见音频格式由内置的纯 Go 音频引擎解码。桌面界面使用 MyGo 原生绘制。以下数据来自搭载 M1 Pro 的 Mac。

| 热启动到搜索框就绪 | 万首列表滚动 | 静置常驻内存 |
| :---: | :---: | :---: |
| **0.43 秒** | **12.5 ms** | **163–164 MiB** |

热启动取中位数，滚动取原生窗口呈现间隔 P95 的三轮中位数。[测试条件与原始数据](https://github.com/Shizuku11451/mixyun/blob/main/docs/performance.md)

## 下载与安装

[**下载最新版本**](https://github.com/Shizuku11451/mixyun/releases/latest) · [首次启动与安装说明](https://github.com/Shizuku11451/mixyun/blob/main/docs/getting-started.md) · [更新日志](https://github.com/Shizuku11451/mixyun/blob/main/CHANGELOG.md)

| 平台 | 选择安装包 |
| --- | --- |
| macOS 12+ | Apple 芯片和 Intel 共用 universal.dmg |
| Windows 10 / 11 | 按 x64 或 ARM64 选择安装版 setup.exe 或便携版 portable.zip |
| Linux | x64 或 ARM64，提供 deb、rpm、AppImage、Flatpak 和 tar.gz |
| Android 8+ | 通用 APK 或对应设备架构的 APK |
| 终端客户端 | macOS 和 Linux 选 tar.gz，Windows 选 zip |

桌面安装包沿用 `mixmusic-` 前缀，安装后的应用名为混云（Mixyun）。

## 版权与免责声明

混云是一款开源播放器。通过第三方服务或音源插件访问的音乐、歌词、专辑封面等内容，其权利归各自的权利人所有。第三方服务的内容可用性、账号权限和地区限制由各服务决定。

请遵守适用法律和所接入服务的使用条款，仅访问和使用你有权使用的内容。未经授权，请勿复制、传播或再分发受保护的内容。混云源代码的开源许可仅适用于项目代码，第三方内容的使用权由相应权利人授予。

## 致谢与许可证

混云源自 [MixMusic](https://github.com/fzn0x/mixmusic)，现独立开发。感谢 MixMusic 的作者和贡献者，也感谢 [MyGo](https://github.com/egoist/mygo) 提供桌面与 Android 客户端使用的原生界面框架。

混云按 [MIT](https://github.com/Shizuku11451/mixyun/blob/main/LICENSE-MIT) 或 [GPL-3.0](https://github.com/Shizuku11451/mixyun/blob/main/LICENSE-GPL) 双许可发布。
