# mygo 1.0 迁移方案

> 调研基准：官方 `v1.0.0-beta.12`（2026-12-12 发布，当前最新标签；稳定版 `v1.0.0` 尚未打 tag）。
> 当前项目依赖：`github.com/egoist/mygo v0.11.1` + `replace` 到 `vst93/mygo` fork 伪版本
> `v0.10.1-avf.8.0.20261202040111-1b858dcfc88f`（`bili-fm-patches` 分支）。

## 一、官方 1.0 更新了什么

### 1. 核心变化：`ui` 引擎从即时模式重写为保留模式 + 信号

1.0 不是常规大版本升级，而是 UI 引擎的架构重写（上游 PR #2764 "MyGo 1.0: retained
native UI with signals"）：

| 0.11（即时模式） | 1.0（保留 + 信号） |
|---|---|
| 视图函数 `func(c *ui.Context)` 每帧重跑、整树重建 | `func()` **只运行一次**，元素挂载期间持续存在，只有绑定信号的属性更新/重排/重绘 |
| 普通结构体字段 / `ui.Local` | `ui.NewSignal` / `ui.NewSignalFunc` / `ui.NewMemo` |
| `if ui.Button(c,"x").Clicked() { … }` | `ui.Button("x").OnClick(func(){ … })` |
| 视图体里的 `if` / `for` | `ui.Show` / `ui.For` / `ui.Dynamic` |
| 链式样式 `.Padding(16).Gap(8).Bold()` | **新增 `style` 包**：类型化样式属性 `s.Padding(16)`、`s.Gap(8)`、`s.FontWeight(s.Bold)`，经 `.Style(...)` 传入 |
| `ui.Style` 结构体 | 被样式属性取代 |
| `ui.Handle` + `.Bind(&h)` | `ui.Element` 本身持久存在（`.Ref(&el)`） |
| 逐帧动画方法（`.AnimateTo` 等） | `ui.Animate` / `ui.AnimateTo` / `ui.Spring`，动画值一次创建 |

这是**语义级破坏**：即使代码能编译，"视图每帧重跑"的隐含假设也不复存在。所有依赖
"视图重跑时重新读取状态"的代码必须改为信号驱动。

### 2. 名称与含义变化（编译器指向新事物，容易误判）

- `ui.Effect`（shader 效果）→ `ui.ElementEffect`；`ui.Effect(fn)` 现在是信号变化时重跑函数
- `ui.Current`（aria 语义）→ `ui.AccessCurrent`；`ui.Current()` 现在是取窗口 `*ui.Context`
- `ui.Transition`（路由切换动画）→ `ui.PageTransition`（`ui.PageFade` 等）；`ui.Transition` 现在是元素样式动画
- `ui.Placement` → `ui.TweenPlacement`
- `ui.Selector`（List 选择）→ `*ui.Set[K]`
- `ui.Transform` → `ui.Matrix`（**零值 `ui.Matrix` 会折叠平面，必须从 `ui.Identity` 等构造**）
- `style.Color{R,G,B,A}` 字面量被样式属性忽略，必须用 `s.RGB`/`s.RGBA`（有隐藏的 set 标志）
- `Each` 改名 `ForStore`

### 3. 平台层

- **Linux：GTK 4 + WebKitGTK 6.0 + Vulkan 渲染器**（#2785），平台栈整体更换，是破坏性变化
- macOS / Windows：原生视频引擎重写（见下），多平台触感、画中画等大量新特性
- beta.5–beta.12 连续多个"稳定性版本"，修复 1.0 相对 0.11 的回归、恢复 0.11 行为，
  兼容性正在快速收敛，但 beta 节奏是**每天发版**，尚未稳定

### 4. 工具链

- **新增 `mygo migrate-ui`**：把 0.11 的原生 UI 代码自动改写为 1.0（`-write` 落盘），
  无法自动处理的就地插入 `TODO(mygo 1.0)` 注释并给出改法提示
- 新增 `mygo vet`；原 CLI（init/dev/build/generate/i18n/native/keygen/doctor/version）
  **全部保留**，向后兼容
- `mygo.json` 配置格式兼容（`updates.github/tagPrefix/publicKey/deltas` 等不变）

### 5. 兼容的部分（实测确认）

根包 API 全部保留且签名一致：`Window`/`NewWindow`/`WindowOptions`（Title/URL/Width/
Height/MinWidth/MinHeight/Frameless/Page 等字段不变）、`Window` 方法（Close/Show/
Minimize/Center/SetTitle/Bounds/SetBounds/SetAlwaysOnTop/OnClose/Update）、`Menu`/
`MenuItem`/`Separator`、`Tray`/`TrayOptions`（ID/Icon/IconIsTemplate/ToolTip）及
OnClick/OnRightClick/SetMenu/PopUpMenu、`ThumbButton`（ToolTip/Disabled/Click）、
`GlobalShortcut`、`RunOnMain`、`Theme`（IsDark/OnUpdated/Preferences）、`Updater`/
`UpdateSource`（接口逐字相同）、`App.Version`、`BindAs`/`Bind`、`Rectangle`。
前端 `mygo.ts` 的 `bind<>("Service.Method", …)` 桥接机制不变。

## 二、三个 fork 补丁在 1.0 中的覆盖情况（逐项核对源码）

| fork 补丁 | 1.0 覆盖情况 | 依据 |
|---|---|---|
| Windows `fix/windows-seek-buffering`（新帧退出 Buffering + UI 同帧重读状态） | **未覆盖**。1.0 `mf_windows.go` 的 `Frame()` 在成功传入新帧后仍只有 `media.Loading → Ready`，fork 的 `Loading \|\| Buffering → Ready` 没有进入 1.0。`pollFirst`（首帧唤醒）、暂停后 seek 的 `reseek`/`engineExFrameStep` 在上游 0.11.1 本来就有，不是 fork 独有 | 三版本 `Frame()` 状态块逐行对比 |
| macOS `avf-fast-rate`（>2× 压缩时间轴、异步 retime、位置与 seek 容差） | **未覆盖，且无法直接移植**。1.0 `avf_darwin.go` 被完全重写（+735/-954 行），`SetRate` 直接把目标值传给 AVPlayer，fork 的 `timelineFor/retime/factor/maxFullRate/noRetime/rebase/seekSlack` 机制在 1.0 中不存在 | 1.0 源码 grep 无任何 retime 相关实现 |
| macOS `fix/mac-fast-start`（元数据延迟时保留倍速、音频接力位置与播放意图） | **未覆盖**。1.0 的 AVF 状态机是全新实现（item status/ends/buf 驱动），没有"元数据延迟期间保留意图、加载后自动继续"的等价逻辑 | 1.0 `poll()`/`Frame()` 源码审查 |
| fork 测试 `ui/video_seek_test.go`（TestEngineVideoBufferingByFrame 等） | 1.0 的 `video_seek_test.go` 只剩 `TestVideoSeeker`，fork 专属测试已随架构消失，需按 1.0 重写 | 测试文件对比 |

**结论：MYGO_PATCHES.md 中约定的"切回条件"（正式版同时覆盖三条在用补丁）不成立，
不能直接由当前 fork 切到官方版。** 直接切换会丢失：Windows seek 后的缓冲退出、
macOS >2× 倍速的压缩时间轴（本项目实测用 3× 速）、macOS 元数据延迟时的快速启动。

## 三、总体判断与路线选择

**不建议直接切换，也不建议留在旧 fork。** 推荐路线：

**切到官方 1.0，同时把三条补丁以新架构的补丁形式重建（新补丁分支），走"自动迁移 +
人工迁移 + 补丁重建 + 平台实测"四段式。**

理由：
1. 1.0 的 ui 重写带来性能与架构收益，官方已投入大量精力恢复 0.11 行为，
   继续维护基于 0.11 的旧 fork 会与上游永久分叉；
2. 三条补丁中 Windows 补丁改动极小、macOS 补丁需要按新架构重做，但这是切官方版
   的必要成本，且补丁面可以继续控制在少量运行时文件内；
3. 1.0 目前仍是 beta（日更节奏），需要建立 fast-follow 机制，等稳定版发布后收口。

## 四、迁移方案（分阶段）

### 阶段 0：准备（0.5 天）

1. 在 `vst93/mygo` 建新分支 `bili-fm-patches-1.0`，基线为 `v1.0.0-beta.12`；
   旧 `bili-fm-patches` 分支保留，历史补丁与 MYGO_PATCHES.md 不删除。
2. 应用侧新建迁移分支，确认基线可编译、测试全绿（当前 main 状态）。
3. 在 `app/MYGO_PATCHES.md` 追加 1.0 调研结论（即本文第一、二节），更新"切回条件"状态。

### 阶段 1：依赖切换 + 自动迁移（1 天）

1. `go.mod`：`github.com/egoist/mygo` 升到 `v1.0.0-beta.12`，移除 `replace` 旧 fork；
   `tool github.com/egoist/mygo/cmd/mygo` 同步升级（已验证可用）。
2. 运行 `go tool mygo migrate-ui -write .`。
   **实测效果（已在 /tmp 副本验证）**：自动改写 **179 个文件**，编译错误从 3914 行
   降到 673 行，剩余 **1232 处 TODO** 就地标注。
3. 运行 `go tool mygo vet ./...`，输出人工清单。

### 阶段 2：人工迁移（主体工作量，按类别分批）

TODO 类别分布（实测统计）：

| 类别 | 数量 | 处理模式 |
|---|---|---|
| "runs once"（视图只跑一次，状态需信号化） | ~387 | 核心模式：可变状态改 `ui.NewSignal`/`ui.NewMemo`；条件渲染改 `ui.Show`/`ui.For`/`ui.Dynamic` |
| 样式属性化（`.Background/.Padding/.Border/.Shadow/.Margin/.Gap/.Width/.Radius/.TextColor/.FontSize…`） | ~150 | 链式样式调用改 `s.XXX(...)` 属性，传入 `.Style(...)`；动态值给信号或 `func()` |
| `Hovered()` 消失 | ~121 | 样式化用 `s.Hover(...)`；需要行为用 `.OnHover(func(bool))` |
| `Pressed()` / `Clicked()` 消失 | 54 + 46 | `s.Pressed(...)` / `.OnClick(...)` 等事件回调 |
| 动画（`.AnimateTo` 等元素方法） | ~30 | `ui.Animate`/`ui.AnimateTo`/`ui.Spring`，动画值一次创建、多处复用 |
| `ui.ListState` 消失 | ~19 | 1.0 的 `List` 改为 items + key + row 函数签名；`drawer.go` 的滚动锚点/预取逻辑需要重写（这是最复杂的一块） |
| `ui.Handle` / `ui.ElementTransition` / `ui.Motion` / `ui.ToastBase` / `ui.GridState` / `ui.Drop` / `ui.DragOver` | 少量 | 逐个查 migration.md 对应章节：Handle→`.Ref(&el)`；ElementTransition→样式动画；其余找 1.0 等价组件或按新 API 实现 |
| `w.Invalidate()` 只重绘不重跑视图 | 少量 | 需要重算的状态放进信号，在 `c.Post`/`w.Update` 中写信号（`native.go` 等处） |

建议顺序：
1. 先修 `internal/view` 包的编译错误（673 行，集中在 drawer/home/playerbar/shell/
   lyrics/playlist 等文件），让包能编译；
2. 再处理 `ui.ListState` 相关的列表滚动/预取重写（drawer.go 是大头）；
3. 处理其余包（internal/video、main、taskbar、lyrics 等）——它们的错误多为
   internal/view 的级联，view 修好后单独编译确认；
4. **测试文件**：migrate-ui 已改写测试，但测试断言大多基于旧的每帧重跑语义，
   需要逐个复核（main_test.go、internal/view 各 _test、internal/video 各 _test）。

### 阶段 3：三条补丁重建（补丁分支上做，与应用迁移并行）

1. **Windows 补丁（低风险，改动小）**：在 1.0 `ui/video/mf_windows.go` 的 `Frame()`
   中同样加入 `media.Buffering → Ready`（与 fork 同一位置、同一逻辑）；核对
   `ui/video.go` 的保留式状态消费是否还需要"同帧重读"（1.0 是信号驱动，大概率
   自然满足，需实测）。
2. **macOS fast-rate（中高风险，需重新设计）**：1.0 AVF 已重写，压缩时间轴无法
   照搬。两个选项：
   - a. 在 1.0 `avf_darwin.go` 上重新实现 retime：`SetRate` 时按 `timelineFor`
     逻辑重建 item/output、保留 seek 容差换算——工作量相当于重做一遍 fork 补丁；
   - b. 先切官方版接受直传速率，实测 3× 速在 macOS 上的音频接力/片尾表现，
     若可接受则放弃该补丁（需产品决策）。
3. **macOS fast-start（中风险）**：实测 1.0 新状态机在元数据延迟场景下的表现
   （倍速、位置、播放意图是否保留）；不足处按 1.0 的 poll/Frame 结构补等价逻辑。
4. 补丁重建后，把 fork 的回归测试改写到 1.0 架构：
   - `TestEngineVideoBufferingByFrame` 按 1.0 `ui/video.go` 的信号状态重写；
   - `TestRetimedItemEnds`（3× 片尾观察者）随 fast-rate 补丁重建。

### 阶段 4：验证与收口（平台实测）

1. 全量单测：`go test ./...`（Linux 本机），修复所有测试迁移问题。
2. 框架层：新补丁分支跑官方 `ui`、`ui/video`、`internal/scene` 相关测试；
   **注意**：MYGO_PATCHES.md 提醒过"`go test -run` 零匹配也会成功"，必须确认
   目标测试真实执行。
3. 平台原生实测（CI，沿用现有 GitHub Actions 矩阵）：
   - **Windows**：seek 后缓冲退出、暂停后 seek、首帧唤醒场景；
   - **macOS（amd64 + arm64 两种 runner）**：3× 倍速音频接力与换项片尾、
     元数据延迟快速启动；
   - **Linux**：GTK 4/Vulkan 新渲染栈下的全功能冒烟（这是 1.0 平台栈更换的
     独立验证项）。
4. 端到端：真实 B 站视频 1.0× 与 3.0× + 均衡器出声（沿用 PLAN.md 既有实测项）。
5. 体积核对：`-buildvcs=false` 下对比补丁引入的二进制增量，确认没有把 opt-in
   解码功能带入普通构建。

### 关于遗留的 1096 处 `TODO(mygo 1.0)` 注释（执行结果）

`migrate-ui` 的 TODO 是**按 1.0「视图只跑一次」的保留式模型**写的建议。本次迁移
没有逐条改成信号，而是选了另一条同样成立的路径：**每帧 Dynamic 重建桥**
（`internal/view/bridge10.go`）让 body 每帧重建，保留 0.11 的即时模式语义。
在这个模型下，绝大多数 TODO 提示的「值只会被读一次」并不成立——值每帧都重读，
所以注释留作「若将来改成保留式模型，这里是需要信号化的地方」的索引，而不是
未完成的迁移项。

例外是那些**语义确实变了**的地方，已逐条真改：阴影单属性（多次 `Style(Shadow)`
互相覆盖）、`OnPointer` 单赋值（挂它会覆盖 `SliderBase` 自带处理）、`Draw`
单赋值、内影落背景层被 Material 玻璃盖掉、`PlayerSettings` 是 App 嵌入字段、
`Transform.Scale` 未设置是 0、`Find` 按无障碍名、`FocusWithin` 读不到重建祖先。
这些改动在 `migration-1.0/PROGRESS.md` 的轮次记录里有对应条目。

### 阶段 2–4 执行结果（2026-12-14）

- **阶段 1（依赖切换）**：完成。`go.mod` 指向官方 `v1.0.0-beta.12`，移除旧
  fork replace；`tool github.com/egoist/mygo/cmd/mygo` 同步升级。三条补丁在
  fork 分支 `bili-fm-patches-1.0` 重建后，以 fork 自己的版本标签
  `replace => github.com/vst93/mygo v1.0.0-beta.12-bili.7` 消费（不打上游同名
  标签；本地路径 replace 会让 `go tool mygo dev` 在别的机器上报
  `replacement directory does not exist`）。
- **阶段 2（人工迁移）**：完成主体。`migrate-ui -write` 改写 179 文件、遗留 1232
  处 TODO；`go build ./...`、`go vet ./...` 零错误；每帧 Dynamic 重建桥保留
  0.11 即时模式语义，兼容补丁全部收进 `ui.EnableRebuildCompat()` 开关。测试
  代码同步迁移，`internal/video` 与除 `internal/view` 外全包绿。
- **阶段 3（补丁重建）**：完成。Windows 新帧退出 `Buffering`、macOS fast-rate
  （压缩时间轴 + 异步 retime + 容差缩放）、fast-start（`pending` 保留倍速/
  位置/播放意图）在 `bili-fm-patches-1.0` 重建并推送（`bd2d80e8`），回归测试
  按 1.0 架构重写/移植，六目标交叉构建全过。
- **阶段 4（平台验证）**：完成。CI run `49367356604` 九目标全绿（`linux/amd64`
  按授权豁免 `-skip` 一项）：

  | job | 覆盖 |
  | --- | --- |
  | `windows-video` | MF 缓冲恢复、原生 seek、任务栏按钮 |
  | `macos-15`（arm64） | `FastStartWaitsForMetadata` play 1.47s / pause 0.08s / cancel 0.50s、`RetimedItemEnds` 0.71s、`SeekSlackScalesWithTimeline`、`FailedStays`、`StreamEnds/Loops` |
  | `macos-15-intel`（amd64） | 同上 + `ThreeTimesAudioHandoff`（3× 音频接力）、`ProgressiveThreeTimesPlayback`、`ProgressiveRateChangeKeepsFrames`、`SpeedChangeDoesNotBlockUI` |
  | 六个交叉构建目标 | `go build ./...` 全 0 |
  | `linux/amd64` | 全量 `go test ./...` 全绿 |

  原生实测在补丁重建里发现并修掉**四个真实缺陷**（`poll` 自死锁、retime 覆盖
  播放意图、组合插入范围取错导致 3× 黑屏、位置回跳与零除），详见
  `MYGO_PATCHES.md` 的「原生实测」一节。Linux GTK4/Vulkan 冒烟见平台实测记录。
- **已知豁免（1 个）**：`internal/view` 的 `TestPlaylistRowMoveGlides`——框架
  `ui.List.MoveAnimation` 在每帧重建下的已知限制（滑移按「节点在旧位置」算，
  重建后节点总在新位置，第一帧就到位；应用侧无法绕过，需 `ui.List` 跨帧稳定）。
  经用户授权豁免，CI 与本地门禁都用 `-skip '^TestPlaylistRowMoveGlides$'`。

### 阶段 5：发布与长期维护

1. 更新 `app/MYGO_PATCHES.md`：已记录新补丁分支 `bili-fm-patches-1.0`（HEAD
   `bd2d80e8`）、三条补丁在 1.0 上的重建状态与覆盖核对依据；旧的"切回条件"
   表述改为"1.0 补丁分支的覆盖条件"：官方 beta 后续发版覆盖三条补丁行为后，
   才可移除本地 replace。
2. **fast-follow 机制**：1.0 仍是 beta 日更节奏。补丁分支保持"上游 main 快进 +
   合入补丁"的维护方式（沿用现有 5 步流程）；每次上游 beta 发版后核对：
   补丁是否被上游覆盖、是否引入新回归（beta.5–beta.12 均修复过 0.11 回归，
   合入时务必跑应用门禁）。
3. **稳定版收口**：等官方打 `v1.0.0` 稳定 tag 后，把 go.mod 从 beta 切到稳定版，
   做一次完整回归再发布应用版本。若稳定版迟迟不发，则按 beta 系列逐版验证、
   选择稳定度最高的一个 pin 死。

## 五、风险与注意事项

1. **beta 不稳定**：1.0 beta 每天发版，API/行为仍可能变化；方案必须包含版本 pin
   与 fast-follow，不能"一次切完不管"。
2. **语义重写 > 版本升级**：本次迁移的主体不是改依赖声明，而是把约 3.8 万行非测试
   UI 代码从即时模式改造成信号驱动，1232 处 TODO + 列表语义重写，预计需要
   数个迭代的人工投入，不要按"小版本升级"排期。
3. **测试即语义**：现有测试大量依赖"每帧重跑"，迁移后断言需重写，
   这是最容易低估的工作量。
4. **Linux 平台栈更换**：GTK4/Vulkan 是独立验证项，不因视频补丁而忽略。
5. **补丁重建成本**：macOS 压缩时间轴在 1.0 新架构上重做是最大不确定项，
   建议阶段 3 先做 Windows 补丁 + 实测评估，再决定 fast-rate 选方案 a 还是 b。
6. **旧分支保留**：旧 `bili-fm-patches`（基于 0.11.1）与 MYGO_PATCHES.md 历史
   记录保留，保证历史应用版本可复现、补丁判定有依据。
