<p align="center"><strong>简体中文</strong> · <a href="README.en.md">English</a></p>

<p align="center"><img src="brand/icon.png" width="84" alt=""></p>
<h1 align="center">混云 MixYun</h1>
<p align="center"><strong>你的音乐，不该被平台分开。</strong></p>
<p align="center">一起搜本地、NAS 和在线音乐，放进同一张歌单。下一首，交给漫游。<br><sub>开源音乐播放器 · macOS · Windows · Linux · Android · 终端</sub></p>
<p align="center"><a href="https://mixyun.cc/#download"><strong>下载混云</strong></a> · <a href="https://mixyun.cc/">官网演示</a> · <a href="https://mixyun.cc/docs/">中文文档</a> · <a href="https://github.com/Mixyun/plugins">插件市场</a> · <a href="https://github.com/Mixyun/mixyun/issues">反馈问题</a></p>

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/mixyun/zh-Hans/mix.webp">
  <img src="docs/mixyun/zh-Hans/daylight.webp" alt="混云的混合首页，展示正在播放的《末班渡船》、混云推荐和自己的歌单">
</picture>

## 第一张歌单：下班路上

电脑里有一张珍藏的 FLAC 专辑，家里的 Jellyfin 存着现场录音，还有几首歌收藏在在线平台。打开混云，把它们排在一起听。无需注册混云账号。

1. **接入曲库。** 在「市场 → 插件」查看来源和权限。桌面端安装「本地音乐」后，到「设置 → 存储 → 此电脑上的音乐」添加文件夹。家里的曲库可以通过 [Navidrome、Jellyfin 或 WebDAV](https://mixyun.cc/docs/#/servers) 连接。
2. **搜一次，挑版本。** 按 `Ctrl+F`（macOS 用 `⌘F`），已启用的音源会陆续返回结果。下图里，《末班渡船》的录音室版有两个来源，现场版和钢琴版各占一行。展开同一录音可以[比较和切换来源](https://mixyun.cc/docs/#/search)。
3. **把喜欢的版本留下。** 在曲目菜单选「添加到歌单 → 新建歌单」，取名「下班路上」。[混合歌单](https://mixyun.cc/docs/#/library)保存曲目引用，播放时仍需能访问原文件或服务。

| 统一搜索 · 选想听的版本 | 漫游 · 看看为什么推荐这首 |
| :---: | :---: |
| [![同名曲目和可展开的两个音源](docs/mixyun/zh-Hans/search.webp)](docs/mixyun/zh-Hans/search.webp) | [![均衡漫游的候选曲目与推荐理由](docs/mixyun/zh-Hans/balanced.webp)](docs/mixyun/zh-Hans/balanced.webp) |

想重听收藏，选「熟悉」；想认识新艺人，选「探索」。[漫游](https://mixyun.cc/docs/#/roam)的「均衡」模式会穿插两者。开始前可以预览曲目和推荐理由，听完还可以在统计页看看自己的艺人星图。

## 从一首歌听到下一首

![《末班渡船》播放页，封面取色背景与同步歌词](docs/mixyun/zh-Hans/now.webp)

- **跟着歌词听。** 有逐字时间和翻译时可以一起显示。歌词快了半拍，给这首歌单独[调整时间](https://mixyun.cc/docs/#/lyrics)。桌面端也可以把歌词浮在其他窗口上。
- **决定两首歌怎么衔接。** [智能混音](https://mixyun.cc/docs/#/mix)会尝试对齐节拍。想保留现场专辑原本的衔接，关闭智能混音，把交叉淡化调到 0。
- **换个地方接着听。** 可以通过 WebDAV 或 GitHub 私有仓库[同步音乐库和设置](https://mixyun.cc/docs/#/sync)。同步歌单后，另一台设备仍需单独接入音源。

<p align="center">
  <img src="docs/mixyun/zh-Hans/phone-home.webp" width="29%" alt="手机首页">
  <img src="docs/mixyun/zh-Hans/phone-list.webp" width="29%" alt="手机上的下班路上歌单">
  <img src="docs/mixyun/zh-Hans/phone-now.webp" width="29%" alt="手机播放页">
</p>
<p align="center"><sub>桌面与手机布局均由当前源码渲染。曲目、封面和歌词为演示而作，正式版界面可能略有不同。</sub></p>

## 下载与安装

[官网下载](https://mixyun.cc/#download) · [GitHub Releases](https://github.com/Mixyun/mixyun/releases/latest) · [首次启动](https://mixyun.cc/docs/#/install) · [最近更新](https://mixyun.cc/docs/#/whats-new)

| 平台 | 选择安装包 |
| --- | --- |
| macOS 12+ | Apple 芯片和 Intel 共用 `universal.dmg` |
| Windows 10 / 11 | 按 x64 或 ARM64 选 `setup.exe` 安装版或 `portable.zip` 便携版 |
| Linux | 按发行版和架构选 `.deb`、`.rpm`、`.AppImage` 或 `.flatpak` |
| Android 8+ | 不确定处理器架构时选通用 `android.apk` |
| 终端客户端 | 选择对应系统和架构的终端压缩包；也可[从源码构建](README.en.md#install) |

旧版桌面包可能以 `mixmusic-` 开头，终端包可能以 `mixyun-tui-` 开头。以对应版本的发布说明为准。

### 用终端或 AI 助手点歌

运行 `mixyun` 打开终端界面。桌面端正在运行时，它可以直接控制同一条队列。也可以用 `mixyun daemon` 启动无界面播放器。在另一个终端试试：

```sh
mixyun status --json
mixyun search "海边" --limit 5 --json
mixyun queue --json
```

想让助手「找一首同歌手的歌，排到下一首」，在桌面端「设置 → AI 助手」开启默认关闭的本地 MCP，按[接入说明](https://mixyun.cc/docs/#/automation)连接受信任的助手。助手可能会把返回的曲目信息发送到它使用的模型服务。

## 版权与免责声明

混云是独立开发的开源播放器。项目通过[插件市场](https://github.com/Mixyun/plugins)分发音源插件，包括网易云音乐插件。插件上架、能够登录或持有会员资格，均不代表平台已授权第三方接入。第三方商标归各自权利人所有。

> **连接在线平台前请先确认授权。** [网易云音乐《音乐服务条款》](https://y.music.163.com/g/yida/6f6572a0d6cb4254b2d445507158e11f)第 8.5 条限制通过未经认可的第三方软件或插件使用其服务；第 8.6 条列明了暂停服务、封禁账号等后果。请以平台现行条款为准。无法确认接入获准时，请使用官方客户端，勿通过相关插件登录或访问。

音乐、录音、歌词和封面等内容的权利归各自权利人。混云的开源许可不授予这些内容的使用权。请遵守适用法律和各服务条款，仅访问、缓存或下载有权使用的内容。请勿绕过付费、地区或技术保护措施，或擅自传播、转售和公开播放。第三方服务可能变更或停止，混云无法保证持续可用。

[权利反馈](https://github.com/Mixyun/mixyun/issues/new?template=rights.yml)为公开表单，请提供相关页面、文件或插件版本、权利说明及处理诉求。请勿公开身份证件、合同、账号凭据等敏感信息。[数据与隐私](https://mixyun.cc/docs/#/privacy) · [私下报告安全漏洞](SECURITY.md)

## 致谢与参与

感谢 [Shizuku11451](https://github.com/Shizuku11451) 和每一位参与混云客户端、插件与文档维护的贡献者。感谢 [Mynameiskangkang](https://github.com/Mixyun/mixyun/issues/59) 附上截图，帮我们确认了旧版 YouTube Music 搜索缺失的问题。

混云源自 [fzn0x 的 MixMusic](https://github.com/fzn0x/mixmusic)，现独立开发。感谢 **omvyas77、abuamar142、NumSeii** 对视频搜索、主题和歌词的贡献，感谢 **fazi-gondal、fdciabdul、amirrezasalimi** 的界面建议、播放排查与性能反馈。也感谢 [MyGo](https://github.com/egoist/mygo) 和[其他开源项目](docs/credits.md)的维护者。

[贡献者与具体贡献](CONTRIBUTORS.md) · [参与主程序开发](CONTRIBUTING.md) · [编写插件](https://mixyun.cc/docs/#/open) · [改进官网与中文文档](https://github.com/Mixyun/website)

混云自有代码可选择 [MIT](LICENSE-MIT) 或 [GPL-3.0](LICENSE-GPL) 许可。第三方组件保留[各自的许可](docs/license.md)。
