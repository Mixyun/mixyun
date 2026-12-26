# MyGo 1.0 迁移进度

跟踪 Issue：#276 · 关联 #110 · 迁移 PR：#277。

## 版本

| 项目 | 迁移前 | 目标 |
| --- | --- | --- |
| `github.com/egoist/mygo` | v0.11.1 | v1.0.0-beta.16 |
| `mygo-cli` | 0.11.0 | 1.0.0-beta.16 |
| Go | 1.27.3 | 1.27.3（不变） |

目标版本在执行开始时固定为 `v1.0.0-beta.16`（2026-12-25 的官方最新 release，npm `latest` 同为 `1.0.0-beta.16`）。

## 基线

- 产品基线：`origin/main` `0f67dd1a`（PR #269 合并后）。
- 开放 PR 整合参考：`/tmp/opencode/mixyun-all-prs` `0c841c94`（含 #270–#275，共领先 main 30 个提交）。
- 迁移分支：`refactor/mygo-v1-migration`，独立 worktree `/home/taffy/coding/mix/wt/mygo-v1-migration`。
- 迁移前工作区 / `/tmp/opencode/mixyun-all-prs` 未修改。
- #270–#275 未混入迁移 PR；需要时按 stacked PR / 本地整合分支验证。

## 阶段状态

- [x] Phase 0：项目盘点与基准建立
- [x] Phase 1：官方文档、Breaking Changes 和迁移工具分析
- [x] Phase 2：依赖、构建链、CLI 和代码生成迁移
- [x] Phase 3：应用生命周期与响应式状态架构
- [x] Phase 4：公共 UI 组件与样式系统
- [x] Phase 5：全部普通业务页面
- [x] Phase 6：播放器、歌词、动画与 GPU 绘制
- [x] Phase 7：多窗口、系统集成、插件与 Android
- [x] Phase 8：测试框架和完整回归测试
- [x] Phase 9：性能优化与新旧版本对照
- [x] Phase 10：跨平台 CI、发行验证及最终交付

## Phase 1 工具统计（`mygo migrate-ui` dry-run）

- 待迁移文件：206 个 Go 文件。
- 自动迁移后遗留 TODO：3054 条。
- 首次 `go build -gcflags=-e ./cmd/mixyun`：约 1171 行编译错误（待逐文件处理）。
- TODO 主要类别：样式因视图只执行一次而需改为信号/函数/Dynamic（约 1900 条），`Clicked/Changed/Submitted/Chosen` 事件轮询（约 230 条），`Hovered/Pressed`（约 85 条），指针字段改信号（约 47 条），条件/循环只执行一次（约 270 条），动画/尺寸/滚动/焦点等生命周期 API。

已确认的 MyGo 1.0 静默行为变化：
- 视图只运行一次；普通字段初始读取会成为静态值，必须用 Signal/Memo/Dynamic/Show/For。
- `c.Size()`、`c.WindowActive()`、`el.InView()`、`el.Truncated()` 返回 Reader。
- `ui.Matrix` 零值压扁；颜色必须用 `s.RGB/Hex/...` 构造。
- `p.Stroke` → `p.Border` 参数顺序变化；`p.Transform` 使用 Matrix。
- `Draw` 不跟踪信号，需 Peek + Repaint。
- 自定义协议处理迁移到 `github.com/egoist/mygo/protocol`。
- `mygo.Secrets.Set` 增加可变参数（已用适配器保持 lifespan 兼容）。

## Phase 2 进度

- 已升级 `go.mod` / `go.sum` 到 `github.com/egoist/mygo v1.0.0-beta.16`，`package.json` / `bun.lock` 固定 `mygo-cli 1.0.0-beta.16`。
- 已修复 `internal/app`：`secrets.go` 适配新 Secrets.Set 签名；`video.go` 改用 `protocol.Handle`。
- 已运行 `mygo migrate-ui -write .`（206 文件，机械改写已提交到工作区，等待逐模块人工修复）。
- 剩余：`cmd/mixyun` 保留式重构、配置/CI/打包校验、测试框架迁移。

## 当前阻塞

- `cmd/mixyun` 仍为旧即时模式架构（约 4.7 万行 UI 代码、175 个文件含 `c *ui.Context`），需要逐模块改造为保留式 + Signals；当前分支不构建。
- 迁移 PR 尚未创建；须在代码可构建、测试通过后再提交审阅。

## 交接状态（上下文续接用）

### 当前提交

- `71acf4d9` build: upgrade MyGo to v1.0.0-beta.16
- `2b9e4138` docs(migration): record MyGo 1.0 migration baseline and plan（含 internal/app 适配）
- `ac1a685e` wip(migration): apply mygo migrate-ui mechanical rewrite（206 文件，自动迁移 + 遗留 TODO，当前不构建）

### 已验证

- `go build -o /tmp/opencode/baseline/mixyun-main ./cmd/mixyun`（基线 worktree `/home/taffy/coding/mix/wt/mygo-v1-baseline`）：通过。
- `go build -o /tmp/opencode/baseline/mixyun-all-prs ./cmd/mixyun`（整合工作树 `/tmp/opencode/mixyun-all-prs` 0c841c94）：通过。
- 迁移分支上 `go test ./internal/app/...`：通过（34.95s）。
- `bun run typecheck`：通过；`bunx mygo i18n check .`：通过（en, zh-Hans 2408 条）。
- 迁移分支 `go build -gcflags=-e ./cmd/mixyun`：失败，1171 行错误，集中 `cmd/mixyun`。
- 基线全量 `go test ./...` 在后台运行，结果日志：`/tmp/opencode/baseline/test-all.log`（退出码文件 `test-all.exit`）。

### 续接命令

```sh
cd /home/taffy/coding/mix/wt/mygo-v1-migration
go build -gcflags=-e -o /tmp/opencode/migrate-test ./cmd/mixyun 2>&1 | tee /tmp/opencode/migrate-build-all.log
bunx mygo vet .
bunx mygo migrate-ui .            # 只列出剩余 TODO，不写入
```

参考文档：`/home/taffy/go/pkg/mod/github.com/egoist/mygo@v1.0.0-beta.16/docs-zh/ui/migration.md`；参考实现：`/tmp/opencode/mygo-music-src/internal/app/ui_*.go`。

### 关键入口与设计约束

- `cmd/mixyun/native.go`：`newShell`、`start`、`follow`、`update`、`refresh`、`restyle`、`fetch`、`attach`、`shell` 结构体（约 400 行，所有 UI 状态都在此或各页 struct 中）。
- `cmd/mixyun/shell.go`：`view(c)` 每帧构建全窗（rail / topBar / mainPane / playerBar / overlay / dialogs，phoneShell）；迁移后必须改成只运行一次的保留式视图 + 信号绑定。
- `cmd/mixyun/widgets.go`、`layout.go`、`theme.go`、`effects.go`、`dialog.go`：公共组件与样式系统（Phase 4 优先）。
- 现有两次/每帧读取状态的模式：`s.update(fn)`（主线程写状态 + `win.Update`/`win.Invalidate`）、`fetch`（异步加载 + 计数保护）、`s.p.Subscribe/Watch`、`s.a.Watch`。迁移时保留并发保护和请求代际逻辑，只把 UI 读取改为信号/绑定。
- 高频状态（播放进度、歌词行、频谱、波浪进度条、逐字进度）必须独立信号，不能放入整页/整窗重建的依赖；低频状态用 `ui.NewSignal` / `NewSignalFunc`，派生值用 `ui.NewMemo`。
- 禁止全局 revision + `ui.Dynamic` 整窗/整页重建、禁止轮询定时器、禁止兼容层模拟即时模式。
- 列表/队列/搜索结果/歌词/音乐库使用 `ui.List` / `ui.For` / 虚拟化组件，稳定唯一 key（重复歌曲按队列条目身份）。
- 生命周期：`ui.Effect` / `ui.OnCleanup` 管理订阅、goroutine、取消、定时器、位图/纹理；移除 `ui.Handle`/`ui.ListState`/`ui.ScrollState` 旧用法。
- `internal/app` 不依赖 UI 框架，保持 Signal 不侵入核心/插件/TUI/CLI/MCP；本次仅改 `secrets.go`、`video.go` 以适配 1.0。
- 协议 handler 已用 `github.com/egoist/mygo/protocol.Handle`。

### 编译错误主要类别（迁移分支首轮）

1. 元素变量上的旧链式样式（`Background/Hovered/Pressed/Border/Margin/Padding/Gap/Width/Height/Radius/TextColor/InsetShadow/Clip` 等，约 400+）：改为 `.Style(s.X(…))`，动态值改 `s.Dynamic`/函数属性/状态样式 `s.Hover`/`s.Pressed`。
2. 旧事件轮询（`Clicked/Changed/Submitted/Chosen/Dragged/Dragging/HandleInput/Shortcut`）：改 `OnClick/OnChange/OnSubmit/OnPointer/OnKey/ui.Shortcut` 回调。
3. 输入控件指针（`TextInput(&field)` 等）：改 `*ui.Signal`。
4. 列表/滚动废弃 API（`ListState`、`ScrollState`、`ui.Local`、`ui.Handle`）：改新 API 与 `Element`/`Scroll` 新签名。
5. `c.Size()`/`c.WindowActive()`/`c.TitleBar()` 返回 Reader；`c.After(d)` 改 `c.After(d, fn)`；`w.Invalidate()` / `c.Invalidate()` / `c.AnimationFrame()` 改信号驱动+`Repaint`；`c.MeasureText` 等旧 API 替换。
6. 动画/过渡/姿态（`AnimateTo/Animate/AnimateColor/AnimatePose/Translate/Scale/Loop/Jump/ElementTransition/Motion/Drop/DragOver`）：改 `ui.Animate/AnimateTo/Transition/Spring/Keyframes` + `s.Transform/s.Pose/s.Enter/s.Exit`/`ui.LivePose`、`OnDrop/OnDragOver`。
7. 绘制 API（`InputScroll/DY/Momentum/Time/Draw` 等）与测试框架（`ui.NewTester`/`Tester` 签名变化，229 个测试文件待迁移）。
8. 约 270 处只运行一次的 `if/for/switch` 依赖状态：改 `ui.Show/ui.For/ui.Dynamic` 或信号绑定。

### 建议续接顺序

1. Phase 3：先设计并落地 `shell` 的信号状态层（播放/队列/设置/路由/下载/媒体源快照/页面数据请求），保留现有 `update/fetch` 线程与代际保护；把 `s.view` 拆成只运行一次的外壳与各区域组件。
2. Phase 4：`widgets.go/dialog.go/effects.go/theme.go` 公共组件与主题/样式 token 适配，确定统一 `s.Of` 包与 `s.Dynamic` 模式。
3. Phase 5–7：按页面模块逐批迁移（可用子 Agent 分文件所有权并行，先约定核心 API 与 signal 接口，禁止并发改同文件）。
4. Phase 8–10：测试框架、截图、性能、跨平台 CI；当前不要创建 PR，不要合并远端 PR。

## Phase 3 进展（2026-12-25 续接）

### 第一批：可独立验证的播放状态

- 新包 `cmd/mixyun/internal/playbackui`，只依赖 `internal/player`、`internal/media` 与 MyGo 公开的 `ui.Signal` API，不依赖 main 包。
- `playbackui.Model`：
  - 先 `p.Subscribe`，再读取初始 `p.State()`，避免初始快照与订阅之间的事件丢失。
  - 播放器回调只置位事件 bit 并请求一次 UI dispatch；进度事件合并，非进度事件保持到 flush 读取最新 `p.State()`。
  - 信号分离：`Current`（Present/UID）、`Track`（元数据，同 UID retag 也更新）、`Queue`（共享只读队列快照 + Index/Shuffle/Repeat）、`Playing`、`Loading`、`Buffering`、`Waiting`、`Error`、`Position`、`SeekRevision`、`Duration`、`Volume`、`Source`。
  - 仅进度更新时不读取/复制/遍历队列，不触碰 Track/Queue/Current；`Queue` 以播放器发布的只读 slice 头和元数据比较，不复制队列。
  - `Close` 幂等；取消订阅、清空挂起事件，已投递的迟到任务检查 closed 后 no-op。
  - 命令方法 `Play/Pause/Toggle/Next/Previous/Seek/SetVolume/ToggleMute/ToggleShuffle/CycleRepeat` 调用真实 player。
- 测试 `cmd/mixyun/internal/playbackui/playbackui_test.go` 使用真实 `player.New` 与 MyGo Signal，覆盖初始化、播放暂停、快速切歌、同曲不同 UID、同 UID 元数据更新、拖动 seek、队列更新、100 次进度合并（UI dispatch 仅 1 次且 track/queue/entry consumer 不重跑）、错误、Close 后迟到任务、重复挂载卸载。
- 验证结果：
  - `go test -count=1 ./cmd/mixyun/internal/playbackui`：通过
  - `go test -race -count=1 ./cmd/mixyun/internal/playbackui`：通过

### 第二批：真实窗口与底栏接入

- 新增 `cmd/mixyun/playbackstate.go`：窗口在 view 创建时通过公开的 `c.Post` 调度建立 Model，`ui.OnCleanup` 与窗口 `OnClosed` 关闭并取消订阅。
- `cmd/mixyun/native.go`：移除播放器订阅中的纯 `win.Invalidate()`；`shell` 持有每窗口独立的 `*playbackui.Model`。
- `cmd/mixyun/shell.go`、`mini.go`、`float.go`、`notch.go`、`taskbarplayer.go`：移除 view 中的静态 `s.st = s.p.State()` 一次性读取，改为在 view 中通过 `usePlayback(c)` 建立模型。旧模块中对 `s.st` 的其余按帧读取仍待后续 Phase 5–7 迁移。
- 生产组件 `cmd/mixyun/internal/playbackui/components.go`：
  - `Title`、`Artists`、`Elapsed`、`Length`、`ToggleButton`、`PreviousButton`、`NextButton`、`PlaybackBar`。
  - 底栏 `cmd/mixyun/playerbar.go` 的 `nowPlayingInfo` 曲目标题/艺术家/Up Next、`transportRow` 播放暂停按钮、`progressRow` 时间显示已接到 `s.playback` 信号和真实播放器命令；标题点击在事件执行时读取当前曲目。
  - 缓冲区脉冲动画暂时移除（TODO Phase 6 用 Show 作用域动画恢复，避免静止按钮持续请求帧）；seek 拖动与其余底栏控件仍待 Phase 6 信号化。
- 组件测试 `cmd/mixyun/internal/playbackui/components_test.go` 用新版 `ui.NewTester` 验证：
  - 标题/时间/按钮文字随真实 player 状态和元数据更新；
  - 进度更新仅更新绑定、`Stats().Made` 不增加、组件挂载次数保持 1；
  - 点击、Space、Enter 按键触发真实播放暂停；
  - 图标版本保留可访问 Label；
  - `Untracked/OwnedWrites/StaticEffects` 均为空。
- 验证结果：
  - `go test -count=1 ./cmd/mixyun/internal/playbackui`：通过
  - `go test -race -count=1 ./cmd/mixyun/internal/playbackui`：通过
  - `go vet ./cmd/mixyun/internal/playbackui`：通过
  - `go build -gcflags=-e ./cmd/mixyun`：仍失败（1171 行错误，日志 `/tmp/opencode/phase3-build-1798180367.log`）；本次接入未增加触达文件的新错误。
- 尚未验证：完整 `cmd/mixyun` 构建与整窗运行（其他页面/系统集成仍为 1.0 迁移中状态）。

### 下一批

1. 继续 Phase 3 剩余响应式状态：设置、下载、本地文件、插件源、路由、页面请求缓存/取消、歌词时间轴。
2. 迁移主窗口外壳与公共组件（Phase 4），按页面迁移消除其余 1171 行编译错误。
3. 测试框架 229 个测试文件适配；每批记录命令与真实退出码。



## 当前进度（2026-12-25 收尾）

### 已完成

- `cmd/mixyun` 完整迁移到 MyGo v1.0.0-beta.16 保留式视图 + Signals；编译错误 0。
- 自动迁移遗留 `TODO(mygo 1.0)`：从 3054 条清理到 0 条。
- 响应式状态架构：
  - 新增 `cmd/mixyun/internal/playbackui`（真实 player 契约、Signal 拆分、进度合并、Close 幂等、race 测试）。
  - `shell` 持有播放状态信号；`s.st` 兼容快照仅由 `bindLegacyState`/WatchFunc 同步。
  - 页面/设置/对话框/Toast/顶栏/窗口 chrome/面板/队列/歌词时间轴/输出设备/插件市场/远程控制均接入细粒度 signal 或按 key 的 revision；页面刷新经 `s.post` 合并到下一帧。
  - 列表、队列、歌词、搜索结果、音乐库、歌单使用虚拟化/键控组件；播放进度/歌词/频谱/波浪保持高频独立更新，未通过整窗 revision 或降低刷新率换实现。
  - 多窗口（mini/float/notch）、系统集成、插件、手机/Android 相关视图与测试随 1.0 API 完成适配。
- 测试框架迁移：`ui.NewTester`、帧驱动等待、保留式刷新时序适配；未删测试、未跳过、未移除断言、未放宽超时阈值。

### 验证结果

- `go test -count=1 -timeout=900s ./cmd/mixyun`：通过（95.377s，`/tmp/opencode/final-cmd3.log`）。
- `go test -count=1 ./internal/app ./locales`：通过。
- `go test -race -count=1 ./cmd/mixyun/internal/playbackui`：通过。
- `go vet ./...`：通过。
- `bun run typecheck`：通过。
- `bunx mygo i18n check .`：通过（en, zh-Hans 2408 条）。
- `go build ./cmd/mixyun ./cmd/mixyun-tui`：通过；`bun run build`：通过（产出 Linux deb/rpm/tar.gz 包）。
- `go test ./...` 其余包通过；4 个本机环境相关既有失败不在迁移改动范围：
  - `internal/nowplaying TestMPRIS` / `internal/portal TestBackgroundPortal`：稳定安装版应用正在同一 D-Bus 会话占用 MPRIS/portal 名称。
  - `internal/audio TestDeckPlaysLocalFiles` / `mp4 TestFFmpegLayouts`：系统 ffmpeg 版本对测试样本帧数/末包时间判定差异（这些包无迁移改动）。
- `bunx mygo vet .` 仍有 78 条静态提示（主要是单次视图体中故意读取/同步信号的误报与待逐一审阅点），`go vet ./...` 已通过。

### 当前分支提交

- `71acf4d9` build: upgrade MyGo to v1.0.0-beta.16
- `2b9e4138` docs(migration): record MyGo 1.0 migration baseline and plan
- `ac1a685e` wip(migration): apply mygo migrate-ui mechanical rewrite
- `406309be` docs(migration): record handoff state and remaining errors
- `2e7cd2fc` feat(playbackui): reactive playback state from player events
- `e5bd9f50` feat(playbackui): wire playback state into window and player bar
- `b57ec5d6` docs(migration): record phase 3 playback state and component results
- `46b8ead6` feat(ui): migrate native UI to MyGo 1.0 retained mode
- `1d655a05` test: migrate cmd/mixyun tests to MyGo 1.0 APIs
- `025d57f1` fix(ui): reactivity and retained runtime fixes for notices, artwork, dialogs
- `8a25933b` fix(ui): wire retained-mode reactivity for pages, settings, dialogs and toasts
- `e7307223` fix(ui): complete MyGo 1.0 retained-mode reactivity and cleanup
- `0decbf44` test: stabilize retained-mode UI tests

### 待完成 / 下一步

1. 分支已推送并创建 PR #277：https://github.com/Mixyun/mixyun/pull/277 ，等待 GitHub Actions 全平台 CI 与用户审查（不自行合并）。
2. 隔离预览环境下完成视觉截图对照（亮/暗色、宽/窄窗口、130% 字号）并记录差异。
3. 使用迁移前/后实际二进制完成冷启动、内存、流畅度基准实测并记录真实数据。
4. 逐条审阅 `mygo vet` 提示中有无真实响应式遗漏。
5. 安装包/Android/TUI/Nix 等发行验证按 CI 结果补齐。

## Phase 9–10 最终验收（2026-12-26）

### 上游 #270–#275 与迁移分支整合

`origin/main` `4337c02b` 已包含 #270–#275 的合并提交（`fab40887`、`fa0020e7`、`373dbc53`、`f89b1c86`、`fa230570`、`4337c02b`），迁移分支 `dfee1431` 已手工合并该主线，保留全部功能并在 MyGo 1.0 保留式架构下重新验证：

| PR | 功能 | 迁移分支状态与实测 |
| --- | --- | --- |
| #270 | 外部 MCP 助手分别授权播放、队列、歌单；助手设置页 | 功能保留，MCP 权限/设置测试随 `go test ./cmd/mixyun` 与 `internal/mcp` CI 通过 |
| #271 | 拖动歌词重新居中、两种动效绘制开销对照 | 保留；`TestStage*`、歌词交互测试通过；`BenchmarkLyricsStage` 对照见下表 |
| #272 | 从底栏封面展开进入全屏歌词页（360 ms 弹簧、减少动效/中途返回清理） | 已移植到 v1：窗口级 `coverAnim`/`coverRise`、页面退出 `leaving`、仅从底栏进入时走封面 `Match` 过渡；相关动效/歌词测试通过 |
| #273 | 播放/装饰高频重绘按显示刷新率节奏，减少每帧分配 | 保留并验证：逐帧歌词/滚动/波浪仅重绘小区域；`MYGO_FRAME_STATS=all` 实测每帧分配中位数 1104 → 129，歌词基准 5320 → 0 allocs/op |
| #274 | 查询与封面缓存上限、Linux 空闲内存回收 | 保留并补全 v1 帧钩子：`frameTick` 现每帧调用 `art.startFrame()`、更新 `moving.frameAt`、`followArtwork()`；相关缓存/回收测试通过；20 次进出 Now Playing 内存见下表 |
| #275 | 4 步首次启动向导、Linux 字体注册与启动重叠 | 保留；预览隔离首次启动截图确认「欢迎使用混云 · 第 1 步，共 4 步 · 语言」，`main.go` Linux 并行 `go registerFonts()` 保留；`TestWelcome*` 通过 |

本轮额外修复（保留式迁移收尾）：
- 视频状态回报改用 `updateNoPage`，避免非失败的播放状态回报重建页面、关闭已打开的选择器/弹层；失败时才刷新封面。
- 曲目标题 Tooltip 从文本节点移到整行（行本身可点击），修复 Windows 触摸 `nearestPressable` 将点击目标瞄到相邻艺人链接的问题；保留行点击/拖拽/选择。
- 补齐 GTK4 数字键盘 Ctrl+KP_Add 处理（`GtkEventControllerKey`，capture 阶段），更新 `linux-app.py` 托盘 `IconPixmap` 校验。
- 输出设备查询仅在设置首页/音频页刷新；accounts 等刷新结果与上次相同（`reflect.DeepEqual`）时不再重建页面；Romaji 测试在打开页面前注入已有结果；歌词逐字高亮在绘制时读取 `Painter.ReduceMotion()`。

### 本地验证

- `go test ./cmd/mixyun -count=1`：**通过**（96.039s；包含下载 IPA 字典后的全部 romaji/romanize 测试，不跳过）。
- `go test ./cmd/mixyun -run '^(TestPhoneSearchFilters|TestComputerPages|TestLLMCustom|TestSortByPlays|TestLyricsRomajiOnceReady)$' -count=20`：通过。
- `go test ./cmd/mixyun -run '^TestSungWordsStill$' -count=50`：通过。
- `go vet ./...`：通过。
- `bunx mygo vet .`：**0 条提示**（无忽略、无批量屏蔽）。
- `bun run typecheck`：通过。
- `bunx mygo i18n check .`：通过（en, zh-Hans 2417 条）。
- 既有本机环境基线问题仍记录但不属于迁移改动：系统 ffmpeg 9.1 对测试样本帧数/结束时间判定差异；同一 D-Bus 会话中运行正式版时 MPRIS/portal 名称冲突（`dbus-run-session` 隔离下 `internal/portal`、`internal/nowplaying` 通过）。
- 说明：`go test ./cmd/mixyun` 在其测试环境将代理指向黑洞端口，网络请求日志为预期失败，不影响本地数据夹具。

### 最终提交与 CI

- 最终代码提交：`670a6c58`（合并主线提交 `dfee1431`，基于 `origin/main` `4337c02b`）；PR：#277 https://github.com/Mixyun/mixyun/pull/277 。
- CI run `51819305407`（2026-12-26）：Go Ubuntu、Go Windows、Go macOS、Nix and desktop checks、The release build on Ubuntu、Flatpak、Flatpak (Arm64)、Android、Audio output、linux/windows/mac/linux-arm packaging、Plugin SDK、Visual comparison、Website 全部通过；文档更新提交后再次运行完整 CI 校验（最新运行见 PR checks）。
- 合并待用户审查与明确批准；本轮未执行合并。

### 性能实测（真实二进制 / 同机对照）

#### 1. 无头帧基准（Go benchmark，旧 main 4337c02b vs 新迁移 670a6c58，中位数）

| 基准 | 旧基线 | 新迁移 | 对比 |
| --- | ---: | ---: | ---: |
| `BenchmarkFrameInputs` | 8,287 ns/op, 0 B, 0 allocs | 8,102 ns/op, 0 B, 0 allocs | 0.98× |
| `BenchmarkLyricsStage/1280/reduce=false` | 5.638 ms/op, 320,653 B, 5,320 allocs | 4.590 µs/op, 0 B, 0 allocs | 约 1,228× 快 |
| `BenchmarkLyricsStage/1280/reduce=true` | 271.472 µs/op, 14,880 B, 236 allocs | 4.558 µs/op, 0 B, 0 allocs | 约 60× 快 |
| `BenchmarkLyricsStage/1920/reduce=false` | 5.875 ms/op, 334,412 B, 5,540 allocs | 4.764 µs/op, 0 B, 0 allocs | 约 1,233× 快 |
| `BenchmarkLyricsStage/1920/reduce=true` | 343.330 µs/op, 17,129 B, 247 allocs | 4.587 µs/op, 0 B, 0 allocs | 约 75× 快 |
| `BenchmarkScroll/home` | 11.956 ms/op, 1,029,333 B, 21,803 allocs | 2.912 ms/op, 1,478,304 B, 13,477 allocs | 4.1× 快 |
| `BenchmarkScroll/liked-1000` | 17.821 ms/op, 750,986 B, 20,637 allocs | 2.814 ms/op, 1,192,021 B, 8,410 allocs | 6.3× 快 |
| `BenchmarkScroll/settings` | 4.310 ms/op, 115,354 B, 4,929 allocs | 0.086 ms/op, 5,237 B, 49 allocs | 49.8× 快 |
| `BenchmarkScroll/settings-find` | 75.646 ms/op, 4,032,755 B, 68,841 allocs | 0.123 ms/op, 7,681 B, 69 allocs | 615× 快 |
| `BenchmarkGround`（8 个主题） | 12.24–27.67 ms/op | 2.81–3.16 ms/op | 4–9× 快 |
| `BenchmarkNASScroll10000` | 11.107 ms/op，p95 15.92 ms，940,701 B，18,096 allocs | 1.998 ms/op，p95 3.05 ms，855,484 B，7,228 allocs | 5.6× 快，p95 5.2× 快 |
| `BenchmarkMovingCover` | 475.1 µs/frame，decode 190 ms，held 22.01 MB，128 B/1 alloc | 401.4 µs/frame，decode 180 ms，held 22.01 MB，128 B/1 alloc | 帧 15.5% 快，decode 5% 快 |

#### 2. 真实窗口冷启动（隔离环境、空白 profile、niri Wayland、DP-3 280 Hz）

- 保留 OS/驱动缓存、连续 10 次启动到窗口出现：
  - 旧：中位数 **294.9 ms**（均值 386.1，范围 271.2–1184.2）
  - 新：中位数 **432.4 ms**（均值 951.9，范围 367.4–5671.9；首个样本为首次编译 GPU pipeline）
- 首次无 GPU pipeline 缓存启动：旧约 1.1 s（10 次中位数 1130.9 ms），新约 4.5–5.7 s；新迁移日志显示第 2 帧 `present` 约 4.1–4.3 s，原因为 GTK4/Vulkan 首次编译 `awaiting specialized pipelines`，随后启动稳定在约 0.37–0.53 s。
- 结论：新架构 warm-cold 启动中位数较旧版慢约 46%，首次冷缓存有 GTK4/Vulkan pipeline 编译尖峰，列为已知待优化项；测量在不覆盖正式安装版/用户数据的前提下完成；预览隔离环境不注册 URL scheme、不抢 MPRIS/媒体键。

#### 3. 内存、CPU、GPU、VRAM（隔离环境、`MIXMUSIC_SILENT=1`、60 s 本地音频播放）

| 状态 | 指标 | 旧基线 | 新迁移 |
| --- | --- | ---: | ---: |
| 空闲 | Go heap（in use / Sys / GCs） | 33 MB / 71 MB / 13 | 21 MB / 64 MB / 14 |
| 空闲 | RSS / PSS / USS | 450.7 / 286.7 / 234.9 MB | 429.7 / 317.8 / 280.3 MB |
| 空闲 | CPU（单核%） | 6.48% | 1.62% |
| 空闲 | GPU 总利用率 / 总 VRAM / 应用 fb | 4.0% / 1605 MB / 99 MB | 4.3% / 1556 MB / 74 MB |
| 播放中 | Go heap（in use / Sys / GCs） | 54 MB / 72 MB / 13 | 23 MB / 64 MB / 15 |
| 播放中 | RSS / PSS / USS | 479.3 / 315.4 / 263.6 MB | 419.3 / 307.3 / 269.9 MB |
| 播放中 | CPU（单核%） | 2.14% | 1.75% |
| 播放中 | GPU 总利用率 / 总 VRAM / 应用 fb | 5.0% / 1605.6 MB / 99 MB | 5.0% / 1556 MB / 74 MB |

（`nvidia-smi pmon` 应用 fb：旧 99 MB，新 74 MB；GPU 总利用率为桌面整体读数，空载桌面约 4%。“空闲”取样在启动 8 s 后，“播放中”在开始播放 3 s 后；同一运行内取样，单次样本存在 GC/调度波动。）

#### 4. 重复进出 Now Playing（20 次，PSS / Go heap）

- 旧基线：PSS 316.4 → 515.5 MB（+199.1），等待 5 s 后 495.7 MB；Go heap 40 → 103 → 109 MB。
- 新迁移：PSS 307.0 → 330.5 MB（+23.5），等待 5 s 后 **305.4 MB**（回落到基线以下）；Go heap 47 → 53 → 55 MB。新实现重复进出后未保留页面级内存增长。

#### 5. 实际重绘/帧统计（`MYGO_FRAME_STATS=all`，约 8 s 空闲 + 12 s 播放，含 60 s 本地音轨）

- 旧基线：共 261 条帧日志（播放后 230），中位帧耗时 1.0 ms，p95 1.6 ms，中位每帧分配 1,104 次，播放后累计分配 20.55 MB。
- 新迁移：共 179 条帧日志（播放后 155），中位帧耗时 0.3 ms，p95 0.9 ms，中位每帧分配 129 次，播放后累计分配 7.27 MB。
- 新 MyGo `Tester.Stats()` 场景统计：滚动 60 步（180 帧）`made=44600 / measured=33442 / arranged=26451 / shaped=7450 / painted=36739 / reused=1077 / bindings=24552`（虚拟列表随视口补行）；逐字歌词 60 帧 `made=0 / measured=0 / arranged=0 / shaped=0 / painted=487 / reused=457 / bindings=0`；动图封面 60 帧 `made=0 / measured=0 / arranged=2 / painted=415 / reused=111 / bindings=0`；波浪进度 60 帧 `made=0 / measured=0 / arranged=0 / shaped=0 / painted=600 / reused=480 / bindings=0`。旧基线为即时模式每帧整窗构建，无对应的保留式节点计数；其 `BenchmarkLyricsStage` 每帧分配 5,320 次与上述结果对照。

### 视觉对照

- 本轮 PR CI `visual-comparison` 工作流（run `51819305407`）对 42 张旧/新截图执行像素对比（advisory）：精确像素变化均值 **3.235%**，通道差值 >16/255 均值 **2.787%**；Now Playing/Lyrics 1280 约 **1.00%**，10 张分享卡片 **0%**，最大为 `stats-overview-360` **19.23%**。本地另用 `TestRenderDesignLanguages` 生成 4 布局 × 2 主题 × 17 页面共 136 张旧/新截图，精确像素变化均值 **6.70%**（最大 34.19%，Now Playing 约 2.1%），通道差值 >16/255 的变化均值 **4.49%**。
- 人工查看关键对照：`blend-mix-now-playing`（旧/新封面、标题、歌词舞台与底栏布局一致；新发现并修复了动态封面主色未跟随的问题）、`blend-mix-mini`（小窗布局/图标/进度一致）、`tiles-mix-home`（首页卡片布局一致，渐变/抗锯齿存在细微差异）。视觉回归不阻断主流程；完整旧/新/差分图在 `/tmp/opencode/visual-670a`、设计语言截图在 `/tmp/opencode/design/{old,new}`。

### 隔离预览版交付

- 应用目录：`~/.local/mixyun-mygo1-preview.app/`（二进制 `~/.local/mixyun-mygo1-preview.app/mixyun`）
- 启动命令：`~/.local/bin/mixyun-preview`（设置 `MIXMUSIC_PREVIEW=1`、`MIXMUSIC_DATA_DIR=~/.local/mixyun-mygo1-preview.app/state`）
- 已验证：首次启动显示 4 步欢迎向导；数据/配置/缓存/日志/锁全部在预览目录；第二次启动直接退出（单实例，窗口数保持 1）；无 preview 进程 MPRIS 名称；`xdg-mime` 的 `x-scheme-handler/mixmusic` 保持 `mixmusic.desktop`；预览运行后已清理 `state` 以便用户首次打开仍见向导；正式版 `~/.local/mixmusic.app` 未覆盖、PID 2827 未受干扰；测量使用空工作区 4 后已恢复工作区 1。

### 已知问题与合并就绪

- 新迁移首次无 GPU pipeline 缓存启动较慢（~4.5–5.7 s），warm-cache 中位数 432 ms（旧 295 ms）；建议后续在首启预编译/缓存 pipeline 或减少首帧 GPU batch。
- 旧/新设计语言截图的精确像素差异主要来自动画进度、抗锯齿、渐变/封面主色与少量布局时序；无阻断性视觉缺失；CI visual 为 advisory。
- 本机 FFmpeg 9.1 与同 D-Bus 会话正式版的既存环境测试问题不属于迁移回归；隔离后相关包测试通过；不以此弱化测试。
- 所有 #270–#275 功能、MyGo 1.0 保留式实现、测试、构建与打包校验在最新提交上通过；`bunx mygo vet .` 0 条。PR #277 等待用户审查与明确批准后合并，**未自行合并**。

### 2026-12-26：保留式界面与 Linux 首帧复测

- 封面按 URL、尺寸和变体订阅。最后一个视图释放引用时取消重试，仍有消费者的图片不参与空闲回收。临时错误按退避定时重试，同主机恢复仍遵守 `Retry-After`。图片完成后单独通知订阅者，避免刷新整个页面、弹窗和搜索建议。GIF 在可见时解码，隐藏窗口停止请求动画帧。
- 每帧只比较控件所需的两个指针状态，去掉歌词设置复制、菜单数据预取和 GIF 缓存遍历。账号结果和页面构建触发菜单预取。定时主题、封面主色和视频仍保留帧钩子。
- 手机深链和返回同步底部选中项；统计页艺术家行恢复透明常态背景，头像按可见性请求。复核原差异最大的十张截图，Crate 迷你窗的主要差异是旧图缺封面。截图测试等待布局发布可见性、异步封面和过渡完成；重新渲染 136 张设计图，四布局两主题的播放页均显示封面。尚未复算最终整套与旧版的差分均值。
- `TestRetainedNavigationAndSkips` 使用静音测试流连续切歌和换页 100 次。Linux 完整 CI 记录三轮基准到 `ui-benchmarks`，供对照，暂不按机器耗时阻断。本机三轮各 120 次：万条 NAS 滚动 p95 为 3.50–3.58 ms，换页 8.61–9.51 ms/次、约 3.8 MB 分配/次，GIF 解码后 0.39–0.42 ms/帧。换页包括测试工具主动刷新和模拟过渡；这些数值不含最终 GPU 合成、屏幕扫描和输入设备延迟。280 Hz 的单帧预算为 3.57 ms，尚不能据此认定稳定满帧。

#### 首次启动

Linux 桌面打包入口 `bash .github/scripts/build.sh linux/amd64` 在临时副本上修补 MyGo beta.16 的 `Prepare`，让已有 CPU 路径先绘制，后台准备通用 Vulkan 管线。模块缓存和仓库的 go.mod 不变。版本变化或已有 replace 时跳过；升级时重验并移除补丁。`MIXYUN_STOCK_MYGO=1` 可关闭。直接 `go build`、`bun run build` 和未经过该脚本的打包路径仍用原版框架。可如下复测（当前桌面需显式加 `--allow-desktop`，会打开窗口）：

```sh
python3 tools/wayland-bench.py --display /path/to/test-socket --rounds 10 ./stock ./candidate
```

每对样本用独立 XDG 目录，第二次复用 XDG 缓存，应用 profile 重新创建。记录进程创建到首次 Wayland 客户端 `attach(wl_buffer)`，约 2 ms 采样；未清系统页缓存和驱动的其他缓存。该指标不保证窗口已可交互。GTX 1660、Wayland：

| 环境 | 空缓存 | 复用缓存 |
| --- | ---: | ---: |
| Weston 1280×820，原版，10 轮中位数 | 4184 ms | 393.5 ms |
| 同条件，后台准备，10 轮中位数 | 402.5 ms | 385.5 ms |
| niri 280 Hz，打包候选，默认 GTK，两次 | 3820、920 ms | 550、443 ms |
| niri，候选，GTK GL，单次 | 889 ms | 421 ms |
| niri，GL + NVIDIA EGL 限定 + 两个 glibc arena，两次 | 667、645 ms | 398、415 ms |
| niri，候选，GTK Cairo，单次 | 372 ms | 361 ms |

Weston 的 GTK Vulkan 初始化失败并回退；MyGo 日志确认每轮最终使用 GPU，初期最大 present 中位数从 3821 降至 3.45 ms。niri 复测通过 `GSK_DEBUG=renderer` 确认 GskVulkanRenderer、GskGLRenderer 和 GskCairoRenderer，三者均有 MyGo GPU 帧。真实桌面首次样本波动大，部分测试与 Go 验证并行；GL 作为本机预览选择，未对发行包强制切换。Cairo 的合成开销仍需在连续动画中评估。空缓存 1.5 s 尚不能普遍保证，复用缓存 300 ms 未达到。

#### 内存与负载

Weston 隔离实验里，空缓存启动 60 s 时 USS 约 275 MiB，其中匿名映射约 138 MiB、NVIDIA 映射约 56 MiB。第 12 秒手动 trim 没有明显改善；限制 glibc arena 为 2 后单次约 229 MiB。复用缓存、同一静音本地 WAV 的另一组测试，默认空闲/播放 USS 为 214/220 MiB，两个 arena 时 209/215 MiB。Go 堆只占其中一部分，未全局修改分配器和 GC。桌面测量须与 Weston 分开看。

niri、GTX 1660、驱动 620.85.02、GTK GL、MyGo GPU、静音本地 WAV，正式打包的候选使用独立数据目录，未调分配器。复用缓存后第 13 秒空闲 RSS/PSS/USS 为 455.3/365.8/341.0 MiB，第 32 秒播放为 443.9/354.2/329.6 MiB；相邻 Go 堆日志为 39/26 MB。空缓存相同时点 USS 为 433.8/421.1 MiB。第 8 秒进程显存空缓存 68 MiB、复用缓存 59 MiB。复用缓存的单核 CPU（/proc 进程 ticks）空闲 8–13 秒约 0.40%，播放 20–32 秒约 1.58%。播放中取 8 秒共 32 个 MyGo 帧，中位数 0.3 ms、最大 0.6 ms；静态界面按需绘制，不能当作高频滚动的帧率。只测了短时前台窗口，未完成长时间浸泡、后台功耗或端到端交互延迟验收。

#### 验证环境

隔离 D-Bus 并禁用系统服务自动启动，原提交 ae5458c5 和候选均复现 TestPhoneSearchFilters、TestSortByPlays 的菜单提前消失。UI 测试改用已有内存凭据存储，保留各用例显式覆盖。系统 FFmpeg n9.1 仍触发 TestDeckPlaysLocalFiles、TestFFmpegLayouts 的样本时长/解码差异；单独通过 PATH 指定 imageio-ffmpeg 提供的 n9.0.2 后两项均通过，无系统包或断言改动。
