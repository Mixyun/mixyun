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

- [x] Phase 0：项目盘点与基准建立（进行中：基线构建与测试样本）
- [x] Phase 1：官方文档、Breaking Changes 和迁移工具分析
- [ ] Phase 2：依赖、构建链、CLI 和代码生成迁移
- [ ] Phase 3：应用生命周期与响应式状态架构
- [ ] Phase 4：公共 UI 组件与样式系统
- [ ] Phase 5：全部普通业务页面
- [ ] Phase 6：播放器、歌词、动画与 GPU 绘制
- [ ] Phase 7：多窗口、系统集成、插件与 Android
- [ ] Phase 8：测试框架和完整回归测试
- [ ] Phase 9：性能优化与新旧版本对照
- [ ] Phase 10：跨平台 CI、发行验证及最终交付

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
