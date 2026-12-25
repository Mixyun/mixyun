# MyGo 1.0 迁移进度

跟踪 Issue：#276 · 关联 #110。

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
- [ ] Phase 9：性能优化与新旧版本对照（待完成截图/性能实测记录）
- [ ] Phase 10：跨平台 CI、发行验证及最终交付（推送后等待 CI）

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

- `go test -count=1 -timeout=900s ./cmd/mixyun`：通过（约 89s，收尾提交前全量通过；收尾后再次运行记录见 `/tmp/opencode/final-cmd.log`）。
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

1. 推送 `refactor/mygo-v1-migration` 并创建面向 `Mixyun/mixyun:main` 的 PR，等待 GitHub Actions 全平台 CI 与用户审查（不自行合并）。
2. 隔离预览环境下完成视觉截图对照（亮/暗色、宽/窄窗口、130% 字号）并记录差异。
3. 使用迁移前/后实际二进制完成冷启动、内存、流畅度基准实测并记录真实数据。
4. 逐条审阅 `mygo vet` 提示中有无真实响应式遗漏。
5. 安装包/Android/TUI/Nix 等发行验证按 CI 结果补齐。
