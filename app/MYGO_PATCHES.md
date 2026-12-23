# mygo 补丁维护

唯一业务补丁分支（0.11 线）：[vst93/mygo:bili-fm-patches](https://github.com/vst93/mygo/tree/bili-fm-patches)。
`app/go.mod` 固定该分支提交对应的 Go 伪版本；不发布 `v*` 标签，避免触发框架的
完整 release、npm 和网站发布流程。旧版本标签保留，保证历史应用版本可复现。
伪版本名称里的 `avf.8` 来自历史祖先标签，并不表示依赖旧的 AVF 分支；实际固定的
是 `bili-fm-patches` 提交 `1b858dcfc88f`。

1.0 线的新补丁分支：[vst93/mygo:bili-fm-patches-1.0](https://github.com/vst93/mygo/tree/bili-fm-patches-1.0)，
基线为官方 `v1.0.0-beta.12`（`72c2188ea9563fe1d226d68a096395be4a1d74c9`）。
迁移方案与调研见 [MYGO_1.0_MIGRATION.md](MYGO_1.0_MIGRATION.md)。

## 2026-12-21 `v1.0.0-beta.14-bili.8`（保留式视图的两个小补丁）

应用侧把主窗外壳从每帧重建改成 1.0 保留式「组件岛」（`internal/view/islands.go`、
`islandkeys.go`、`shell10.go`）后，框架只加了两处极小改动：

- `ui.FocusEpoch()`（`engine.go` / `focusring.go` / `hooks.go`）：窗口焦点或
  `:focus-visible` 可见性变化时推进一个 epoch 信号，保留式组件把焦点状态放进
  自己的岛 key。重建同一 Key/Label 的焦点节点不推进；帧内 / 替换中的焦点
  变化也不推进，避免重建再次触发自己。
- `ui/wheel.go` 的 `wheelContainerKeyed`：按 Key 找到了尚未布局的滚轮容器时
  等布局后的那一趟（返回 0），不要退回指针命中——保留式视图的其他区域仍有
  上一帧布局，退回命中会抓到一个非滚动节点并丢掉 glide。

提交 `df97d27`（分支 `bili-fm-patches-1.0-b14`，标签 `v1.0.0-beta.14-bili.8`）。

## 2026-12-21 `v1.0.0-beta.14-bili.9`（回收退休节点的 nodeExt）

保留式组件重建（抽屉滚动等）每帧退休一批节点、新建一批节点，`engine.x(id)`
给每个新节点 `&nodeExt{}`；`recycle()` 丢弃旧扩展记录 → 无头抽屉滚动帧的分配
约 21% 来自这里。`engine.extPool` 在 recycle 时清空并回收 nodeExt，新的节点
扩展从池里复用（提交 `945e45c4`，标签 `v1.0.0-beta.14-bili.9`）。

## 2026-12-13 官方 1.0 调研与补丁覆盖核对

官方 1.0 当前最新标签为 `v1.0.0-beta.12`（2026-12-12 发布），稳定版 `v1.0.0`
尚未打 tag，`@latest` 仍为 v0.11.1。1.0 把 `ui` 引擎从即时模式重写为保留模式
+ 信号（上游 PR #2764），新增 `style` 包取代链式样式方法与 `ui.Style`，
Linux 平台栈换为 GTK 4 / WebKitGTK 6.0 / Vulkan；官方提供 `mygo migrate-ui`
迁移工具与 `mygo vet`。根包 API（Window/Menu/Tray/Theme/Updater/UpdateSource/
BindAs 等）与 `mygo.json` 配置格式实测兼容。

三条在用补丁在 `v1.0.0-beta.12` 中的覆盖情况（逐行核对源码）：

| 补丁 | 1.0 覆盖情况 | 依据 |
| --- | --- | --- |
| Windows `fix/windows-seek-buffering` | **未覆盖**：`ui/video/mf_windows.go` 的 `Frame()` 成功传入新帧后仍只有 `media.Loading → Ready`，fork 的 `Loading || Buffering → Ready` 未进入 1.0。`pollFirst` 与暂停 seek 的 `reseek`/`engineExFrameStep` 在上游 0.11.1 本已存在，非 fork 独有 | 三版本 `Frame()` 状态块对比 |
| macOS `avf-fast-rate` | **未覆盖，且无法直接移植**：`ui/video/avf_darwin.go` 被完全重写（+735/-954 行），`SetRate` 直接把目标值传给 AVPlayer，`timelineFor/retime/factor/noRetime/rebase/seekSlack` 机制在 1.0 中不存在 | 1.0 源码检索无 retime 相关实现 |
| macOS `fix/mac-fast-start` | **未覆盖**：1.0 的 AVF 状态机为全新实现（item status/ends/buf 驱动），没有元数据延迟期间保留倍速/位置/播放意图后自动继续的等价逻辑 | 1.0 `poll()`/`Frame()` 审查 |
| 回归测试 `ui/video_seek_test.go` | 1.0 只剩 `TestVideoSeeker`；fork 的 `TestEngineVideoBufferingByFrame`/`TestEngineVideoReadyByFrame` 与 macOS 的 `TestRetimedItemEnds`/`TestFastStartWaitsForMetadata` 等需按 1.0 架构重写 | 测试文件对比 |

**结论：原“切回官方版的切回条件”（正式版同时覆盖三条在用补丁）在 1.0 中不成立。**
1.0 迁移须在新补丁分支 `bili-fm-patches-1.0` 上按新架构重建三条补丁，
迁移步骤、验证矩阵与风险见 MYGO_1.0_MIGRATION.md。旧 0.11 补丁分支与本节
之前的历史记录保留，不删除、不改写已发布提交。

## 2026-12-02 上游核对

官方 v0.11.0 为 `cb40805b`，v0.11.1 为 `a6b14439`。沿用同步 main 的维护方式，fork/main 快进至 `8c4d40af`，再正常合入原补丁分支。与该基点相比，补丁范围仍是三个运行时文件、四个测试文件。[fork 差异](https://github.com/vst93/mygo/compare/8c4d40af..1b858dcf)

| 历史补丁 | 上游行为与结论 |
| --- | --- |
| macOS `avf-fast-rate` | 上游 `avEngine.SetRate` 仍将目标值直接传给 AVPlayer。保留 >2× 压缩时间轴、原片坐标换算及 seek 容差。采用 #2349 后，片尾观察者跟随每次更换的 `AVPlayerItem`。`TestRetimedItemEnds` 检查 3× 片尾。 |
| macOS `fix/mac-fast-start` | #2368 / #2377 / #2381 识别无画面或解码失败。有限视频元数据延迟时，保留速率、音频接力位置和播放 / 暂停意图仍依赖 fork。 |
| Windows `fix/windows-seek-buffering` | #2445 补了首帧唤醒和暂停后 seek。上游 `mfEngine.Frame` 成功传入共享纹理时只处理 Loading，`ui/engine_video.go` 相对上轮基点无变化。继续保留成功传入新帧后退出 Buffering，以及 UI 同帧重读状态。 |
| autoplay、bitmap rotate、protocol-media、WebView2 环境释放 | 复核 `PageOptions.Autoplay`、`ui/svg.go` 的通用变换、`docs/frontend.md` 的 loopback 指引、Windows `window.cleanup` 和隐藏 cookie view 的空闲清理。四项沿用上次结论，详见下表。 |

在干净的官方 v0.11.1 工作树中只带入 fork 的 `ui/video_seek_test.go`，运行 `go test -count=1 -run '^TestEngineVideoBufferingByFrame$' ./ui`，恢复帧仍返回 `buffering true, ready true, playing true`。同一测试在合并版通过。Windows 原生 seek / 缓冲、两种 Mac 的 3× 音频接力与换项片尾、Linux 全包测试及六目标构建均通过。[应用 CI 记录](https://github.com/vst93/bili-fm/actions/runs/46807565080)

## 2026-12-13 1.0 补丁重建（`bili-fm-patches-1.0`）

三条补丁已按 1.0 架构重建，提交 `5f81db66`（基于 `v1.0.0-beta.12` / `72c2188`）：

| 补丁 | 1.0 重建结果 | 落点 |
| --- | --- | --- |
| Windows `fix/windows-seek-buffering` | ✅ 重建：`Frame()` 成功传入新帧时 `media.Loading \|\| media.Buffering → media.Ready`（缓存帧/传输失败不算） | `ui/video/mf_windows.go` |
| macOS `avf-fast-rate` | ✅ 重建：>2× 用压缩时间轴（`AVMutableComposition` + `insertTimeRange`/`scaleTimeRange`，频谱保调），`timelineFor`/`factor`/`retime`/`realPosition`/`seekSlack`（容差按 factor 缩放）/`noRetime` 兜底 | `ui/video/avf_darwin.go` |
| macOS `fix/mac-fast-start` | ✅ 重建：元数据未到时 `pending` 保留倍速意图（`poll` 每 25ms 重试，直播流无有限时长才放弃），`rebase` 保住位置，播放/暂停意图随 retime 保留 | `ui/video/avf_darwin.go` |

回归测试按 1.0 重写/移植，**已在真实平台实测通过**（见下节）：

- Windows：`ui/video/mf_windows_test.go`（`TestMFSeekBufferingRecoversByFrame`、`TestMFFramePreservesTerminalState`）
- macOS：`ui/video/avf_darwin_test.go` 的 `TestTimelineFor`、`TestFastStartWaitsForMetadata`（play / pause / cancel fast rate）、`TestSeekSlackScalesWithTimeline`、`TestRetimedItemEnds`，以及钉住组合时间轴构造的 `TestRetimeBuildsACompositionFromTrackRanges`

**已推送**：`bili-fm-patches-1.0` 推送到 `vst93/mygo`，最终标签
**`v1.0.0-beta.12-bili.7`**（HEAD `4cf94767` 之后的位置回跳/零除修复）。

应用侧 `go.mod`：官方 `v1.0.0-beta.12` +
`replace github.com/egoist/mygo => github.com/vst93/mygo v1.0.0-beta.12-bili.7`。
**用 fork 自己的版本标签消费，不再用本地路径 replace**：`go tool mygo dev` 会校验
replace 目录存在，本地路径在别的机器/CI 上直接报 `replacement directory does not
exist`。给补丁分支打 `v1.0.0-beta.12-bili.N` 形式的标签（不打上游同名标签，避免
与官方版本混淆），每次补丁改动递增 N。

## 2026-12-14 原生实测：补丁重建里发现的四个真实缺陷

三条补丁在真实平台上跑出来四个缺陷，全部在 `bili-fm-patches-1.0` 上修复。
这轮之前补丁只在本地做过编译检查，**没有在真实 AVFoundation / Media Foundation
下执行过回归测试**。

| 标签 | 缺陷 | 表现 |
| --- | --- | --- |
| `bili.3` | `poll` 持锁再取锁：`outputHasPicture` 加了 `e.mu.Lock()`，而 `poll` 已持锁 | watch goroutine 自死锁；Intel Mac 上 `TestFastStartWaitsForMetadata/play` 卡死 10 分钟 |
| `bili.4` | retimed item 起播前 rate 为 0，`poll` 当成用户暂停，清掉 `e.playing` | 3× 视频永远看不到片尾（`TestRetimedItemEnds` 超时） |
| `bili.5` | 组合的插入范围取自 item 的 duration，而它在 item 未 ready 时是 indefinite | `insertTimeRange` 失败、组合为空、3× 完全黑屏（`the system played the video to its end without a picture`） |
| `bili.7` | `Position()` 的 `rebase` 兜底只在 `factor == 1` 分支；`realPosition()` 在 `factor == 0` 时除零 | 提速后位置回跳到 0；起播前 position 报 `MinInt64` |

`bili.5` 的根因值得记住：AVFoundation 在 2.5× 以上**不给画面**（上游
`maxFullRate` 注释有实测记录），3× 完全依赖压缩时间轴产出画面；而时间轴压缩的
插入范围必须来自 `AVAssetTrack.timeRange`（轨道加载后即有值），不能从 item 或
asset 的 duration 读——前者已被压缩且未 ready 时是 indefinite，后者是异步加载的。

三条补丁的原生实测结果（CI run `49367356604`）：

- Windows（`windows-latest`）：MF 缓冲恢复、原生 seek、任务栏按钮全绿
- macOS arm64（`macos-15`）：`FastStartWaitsForMetadata` play 1.47s / pause 0.08s /
  cancel 0.50s、`RetimedItemEnds` 0.71s、`SeekSlackScalesWithTimeline`、
  `FailedStays`、`StreamEnds`、`StreamLoops` 全绿
- macOS amd64（`macos-15-intel`）：同上 + `ThreeTimesAudioHandoff`（3× 音频接力）、
  `ProgressiveThreeTimesPlayback`、`ProgressiveRateChangeKeepsFrames`、
  `SpeedChangeDoesNotBlockUI` 全绿

**切回条件**是正式版同时覆盖上述三条在用补丁的行为。届时移除 `replace`，用现有应用接力 / 画面测试和 Windows 缓冲场景核验官方实现。框架内部测试来自 fork，切回时须确认相应场景确实被执行，`go test -run` 零匹配也会成功。

## 2026-12-15 原生实测：抽屉列表滚轮只能往下滚（框架两处）

用户在 1.0 版实机报「各个抽屉列表只能往下滚无法往上滚」。根因全在框架的
`ui/wheel.go` / `ui/virtual.go`，**应用侧只能靠给滚动容器加稳定 Key 缓解**：

| 缺陷 | 位置 | 表现 |
| --- | --- | --- |
| 滚轮滑行按 Key 找容器时，找的是这一帧**刚建、还没布局**的元素（`w/h == 0`），滑行发现它没有尺寸就等下一帧，而视图每帧又重建一次 —— 永远等不到 | `ui/wheel.go` 的 `wheelContainerKeyed` | 容器带 Key 时，滚轮一档都滚不动 |
| 没有 Key 时按指针位置找容器，但重建那一帧的容器还没布局、指针下面是窗口自己的树（不滚动），`scrollContainerAt` 返回 0 | 同文件的 `scrollContainerAt`（`deepHit` 返回 0） | 滚轮往下滚一档就停，往上滚完全不动 |
| `virtual.setRowPlace` 把 `off` 夹到 `>= 0`，而 `scrollBy` 特意留下负的 `off`（「滚过锚点」时由下一帧 layout 去量上方各行）。触摸板逐帧直接滚，一上滚就被夹回去 | `ui/virtual.go` 的 `setRowPlace` | 触摸板往上滚 1~2 档就卡在行首 |

三处修复都在 `bili-fm-patches-1.0` 上（标签 **`v1.0.0-beta.12-bili.10`**，
提交 `c130a720`，只动 `ui/wheel.go` 与 `ui/virtual.go` 加一个测试文件）。
应用侧同时给**每一个** `TrackScroll` 容器加了稳定 Key（`view.scrollKey`：
抽屉里可能有多个滚动容器，Key 带用途 + 所属列表地址）。框架侧回归是
`ui/wheel_rebuilt_test.go`（三条：带 Key 的滚轮、不带 Key 的滚轮、触摸板），
未打补丁时前两条与触摸板那条都红。

回归：`app/internal/view/wheelscroll_test.go`
（`TestDrawerGridScrollsBothWays` 滚轮 / 触摸板两条路都必须能上滚；
`TestDrawerScrollContainersAreKeyed` 五个卡片网格抽屉逐个上下滚一遍）。
框架侧未打补丁时这两条都红。

## 2026-11-24 上游核对

已将 fork / upstream 的 `main`（两者相同）
`49fb992c3ae2de5b9484b5089bba945a884abc35` 合入补丁分支，保留已发布历史，
没有 force push。上游自 v0.10.0 以来的升级评估见 [PLAN.md](PLAN.md)。

| 旧分支 | 判断与处理 | 核对依据 |
| --- | --- | --- |
| `avf-fast-rate` | 已收进补丁分支，删除旧分支 | macOS >2 倍速压缩时间轴、异步 retime、位置与 seek 容差修复仍需要 |
| `fix/windows-seek-buffering` | 已收进补丁分支，删除旧分支 | Windows 成功传入新帧后退出 Buffering；共享 UI 同帧重读状态 |
| `fix/mac-fast-start` | 已收进补丁分支，删除旧分支 | 元数据延迟时保留倍速、seek 与播放意图，加载后自动继续 |
| `feat/autoplay-policy` | 上游已覆盖，删除旧分支 | 上游 `03ac0702` / #856 明确基于 vst93 的两个补丁；Windows 参数改为环境选项，三平台均有实现与测试 |
| `feat/bitmap-rotate` | 上游通用变换已替代，删除旧分支 | 上游 `a28ff74b` / #110 的 `ui/svg.go:Rotate` 对非 Icon 使用 `Rotation` 变换，CPU / GPU 共用；不恢复旧的 CPU 专用采样。其父提交中的 autoplay 同上 |
| `docs/protocol-media` | 上游文档已覆盖，删除旧分支 | 上游 `d054a1f0` / #161；`docs/frontend.md` 与 `protocol.go:FileServer` 说明 Linux 自定义 scheme 媒体限制及 loopback HTTP 方案。保留上游当前的平台描述 |
| `fix/webview2-env-release` | 旧修法不再需要，删除旧分支 | 当前 `internal/windows/window.go:cleanup` 调用 controller.Close 并 release；`826384a5` / #1111 管理隐藏 Cookie WebView 的空闲关闭与会话保留，旧补丁只按页面窗口判断会遗漏这些使用者 |

WebView2 的判断还参考了微软 [ICoreWebView2Controller.Close 文档](https://learn.microsoft.com/en-us/microsoft-edge/webview2/reference/win32/icorewebview2controller#close)：
最后一个 WebView 关闭后浏览器实例退出。文档示例甚至保留 environment，等待
`BrowserProcessExited` 后再释放它，故 environment 的 COM 引用本身不是阻止
浏览器退出的依据。不再照搬旧补丁“释放 environment 才退出浏览器”的假设。
隐藏 Cookie WebView 在含会话 Cookie / InPrivate 数据时有意保留，不能误删。
旧补丁的 [PR #168 关闭说明](https://github.com/egoist/mygo/pull/168)
也记录了 vst93 当时的实测：关闭最后一个页面后 WebView2 进程数为 0，内存从
506 MB 回到 69 MB，`b.env` 仍持有。该 PR 因原先假设已被实测推翻而主动关闭。

上游在 `49fb992c` 中的 `ui/video/avf_darwin.go`、`ui/video/mf_windows.go`、
`ui/engine_video.go` 与 v0.10.0 基点逐字节相同，视频修复尚未被覆盖。
补丁分支相对最新 `main` 只多这三个运行时文件和四个测试文件。

### 体积核对（Linux amd64，release 参数）

| 示例 | 更新前补丁分支 | 最新 main + 补丁 | 最新 main |
| --- | ---: | ---: | ---: |
| counter-native | 10,223,328 B | 10,297,376 B | 10,297,344 B |
| hello | 9,854,752 B | 9,887,616 B | 9,887,616 B |

本次增量来自上游更新。counter-native 的额外 32 B 来自 VCS / 版本信息的
长度与对齐：用 `-buildvcs=false` 复测，补丁版和上游均为 10,297,184 B。
`-dumpdep` 也确认未使用视频的 counter-native 没有链接 `videoEngine.advance`
及原生解码器；没有因补丁将 opt-in 解码功能带入普通应用。

### 验证边界

- 框架根包、`ui/video`、`internal/raster`、`internal/scene` 及共享视频状态
  恢复测试通过。`ui` 完整测试中仅 `TestPainterRichTextKeepsSpans` 失败：40 个
  RichText 稳态分配 43 次，测试门槛为 2。干净的 upstream `49fb992c` 单独运行
  同一测试也得到 43 次；已确认是上游现有问题，不新增业务补丁掩盖。
- 本机已交叉编译 macOS amd64 / arm64 的原生视频测试。Mac 实际帧输出由
  GitHub Actions 两种 Mac runner 验证，Linux 本机编译不能代替原生执行。
- 上游 #1999 将 `AccessAll().Bounds` 改为裁剪后的几何，原矮窗菜单测试在
  h=340 时把只露出 8px 的条目误认为完整可见。已改成“可见高度等于自然行高
  34px + 完全位于面板内 + 点击回调实际触发”。两个相关测试通过；在隔离副本
  去掉 `ui.Scroll` 后测试按预期失败，保留了原来的滚动回归保护。
- 音频转视频测试保留 2.5–3.5 倍速与至少 5 个画面的断言；改为先观察画面实际
  更新再测稳态，并增加三点 RGB 采样和失败时的完整状态，避免只凭粘性的
  `Ready()` / 前进的时钟判断新时间轴已有画面。旧采样点经无头探针确认没有
  被控件条完全挡住，因此不能直接将历史 ARM 失败归因于遮挡或标为 flaky。

fork 另有与上游同名同提交的历史功能分支，以及 `benchmarks` / `website`
自动化分支。它们不是 bili-fm 的额外补丁线，不混入业务补丁或批量删除。
`website` 当前指向旧 AVF 提交是过去版本标签触发网站工作流的结果；其中全部
视频改动已在补丁分支内。日后只维护 `bili-fm-patches`，不再使用网站分支放补丁。

## 后续更新

1. fetch 并核对 upstream/main，与 fork/main 对齐。
2. 将 main 正常 merge 到 `bili-fm-patches`，避免改写已发布提交。
3. 按实际行为核对每项补丁是否已被上游覆盖；覆盖后在补丁分支提交撤除。
   squash 合并后提交哈希不同，不能只用 `git cherry` / 祖先关系判断。
4. 跑应用完整门禁、平台原生视频测试，更新应用的伪版本和本表。
5. 不再创建按平台拆分的长期补丁分支。

## 2026-12-16 bili.11：每帧重建下的按压身份与无障碍复用

标签 `v1.0.0-beta.12-bili.11`（分支 `bili-fm-patches-1.0`，提交 `764fde36`）。

1. **按压身份跨帧保持**（`ui/node.go`、`ui/input.go`）：0.11 即时式视图每帧
   重建元素，原来的 compat 只在被按节点退休时记一次 Key/Label，且移动时
   只清 `orphanPress`、不清身份；松手后下一帧又被重建出来的同 Label 元素
   「认领」成按下态，导致滑轨松手后继续跟鼠标、按钮/抽屉拖动抽搐。现在按下
   时记录 Key/Label，重建元素在 `setNodeKey` / `restoresPressLabel` 时每帧
   接回按压（拖出元素外仍保持指针捕获），松手/新按下时统一清掉身份。无
   Key/Label 的元素仍退回按指针命中接管。回归：应用侧
   `TestAppearanceSliderStopsAfterRelease`，框架侧原有 press/rebuild 测试。
2. **无障碍元素按 Match 复用**（`internal/platform/access.go`、`ui/access.go`、
   `internal/linux/surface_access.go`）：每帧重建的节点 ID 每帧都变，Linux
   原来每帧重建整棵 GtkAccessible 对象树；带 `RoleTabList` 的抽屉表头每帧
   触发 GTK 的 `gtk_widget_get_parent` critical（打开列表时刷屏），同时造成
   明显卡顿。`AccessNode.Match` 由父节点 Match + role + Key/Label + 同身份
   兄弟序号哈希出稳定身份；Linux 端按 Match 复用元素，只在下一位兄弟变化时
   才调 `gtk_accessible_set_accessible_parent`，焦点对象未变时不重复上报。
   回归：`ui/access_retained_test.go` 的 `TestAccessMatchStableAcrossRebuilds`。

## 2026-12-16 bili.12：只重绘动画不重建整窗

标签 `v1.0.0-beta.12-bili.12`（分支 `bili-fm-patches-1.0`，提交 `e99d1696`）。

`ui.FrameBuildWork()` 与 `FrameWork()` 分开：只把布局 / 窗口内容 / 滚动 /
移动算作「每帧重建的视图必须再建一次」的工作；纯绘制工作（改色、LivePose、
LiveOpacity、`Repaint`）不算。应用侧逐帧重建桥改用它，于是唱片旋转、播放
列表行滑动、弹窗入场这类只更新 paint-time 值的动画期间不再 60fps 重跑整棵
主窗（框架的动画循环照常请求帧并绘制）。回归：应用侧
`TestPaintOnlyAnimationDoesNotRebuildShell`。

## 2026-12-16 bili.13：普通指针移动不唤醒重建视图

标签 `v1.0.0-beta.12-bili.13`（分支 `bili-fm-patches-1.0`，提交 `fb391386`）。

`event()` 不再为裸 `PointerMove` 增加 `WakeEpoch`；只有按下 / 拖动 / 手势 /
滚动条拖动时 `pointerMoved` 才补记唤醒。应用侧需要重建的指针逻辑显式调用
`App.requestRebuild()`（悬停信号翻转、指针位置信号、视频窗指针移动等），
卡片光晕改用 `Draw(Peek)+Effect(Repaint)` 自己重绘。于是鼠标在静态界面上
移动不再每帧重跑整棵主窗。回归：应用侧
`TestPointerMoveOnlyRebuildsOnHoverChange`。

## 2026-12-17 bili.14-bili.2：跟上官方 v1.0.0-beta.14；滚轮滑行不重建整窗

标签 `v1.0.0-beta.14-bili.2`（分支 `bili-fm-patches-1.0-b14`，提交 `5bc00ed2`；
`bili.14-bili.1` 是同一基线的滚动补丁 `087421b4`，`-bili.2` 只是补上下面
那条合并修复），基于官方 `v1.0.0-beta.14` = `de401c21`。

- **重放**：从官方 `v1.0.0-beta.12` 到 `v1.0.0-beta.14` 上游改了 `ui/input.go`、
  `ui/virtual.go`、`ui/wheel.go`、`ui/engine.go` 等 16 个与补丁重叠的文件。
  以 `git diff beta.12..bili.13` 做三方重放到 beta.14，只有 `ui/dragdrop.go`
  与 `ui/input.go` 三处冲突。`dragSource` 的 `disabledIn(id, 0)` 祖上级禁用
  判断在 `-bili.1` 里被 fork 的按键收养路径提前 return 吞掉了（框架测试
  `TestDisabledDragSource` 不过），`-bili.2` 把它提到函数开头：
  `if d.e.disabledIn(id, 0) { return nil }`；`scroll()` 保留上游新引入的
  `aroundDisabled(deepHit)`（我们原来那处正好被上游收了）；`scrollBy` 保留
  上游新加的 `flashBars(id)` 同时保留 compat 的 `tracks.wrote(id)`。其余补丁
  （1.0 的三条视频补丁、重建兼容、按键/悬停跨重建、FrameBuildWork、
  `Pointer()` 等）原样落地。
- **本轮唯一新补丁**（`ui/engine.go`）：`FrameBuildWork()` 不再把
  `len(e.wheels) > 0` 算作「每帧重建的视图必须再建一次」的工作。滚轮滑行滚的
  是这一帧已经持有的容器（框架自己驱动 scroll offset），视图体不需要为滑行
  的每一帧重跑；需要跟着新偏移做事的（封面预取 / 自动翻页 / 悬停）由它们
  自身的语义触发（悬停信号翻转、`framePending`、预取闸门）。
  实测 bili-fm 的抽屉卡片网格一次滚轮（150ms 滑行）：整窗重建
  **61 次 → 1 次**（往返滚动的「往上」那一趟是 21 次，来自 `scrollHold` 的
  140ms 落定窗口 + 悬停信号翻转，属于语义重建）。
  `needsFrame()`/`moves()` 里的 `len(e.wheels) > 0` **保留**（滑行期间框架仍要
  逐帧画，只是不再要求重建）。
  回归：应用侧 `TestWheelGlideDoesNotRebuildShellEveryFrame`（真窗口语义下
  一次滚轮 + 40 帧滑行重建次数 ≤ 8，且确实滚到位）；
  `BenchmarkWheelGlideFrame`（`-tags perfmeasure`）。

## 2026-12-17 bili.14-bili.3：每帧重建视图的悬停离开

标签 `v1.0.0-beta.14-bili.3`（分支 `bili-fm-patches-1.0-b14`，提交 `632d2d7f`）。

**问题**（macOS 实机）：主页功能键（搜索药丸里的「动态 / 热门 / 收藏 / 历史」）
悬停时有白底 + 上浮 1px，点击打开抽屉（遮罩盖住按钮）再关闭后，按钮的悬停态
卡住不消失；有时上浮后指针移开也不下沉。

**根因**：每帧重建的视图里，指针悬停的元素每帧被退休、重建。`moveHover`
的离开循环只对「还活着」的旧节点调 `onHover(false)`，已退休的直接跳过 ——
应用侧按 key 持久化的悬停信号（`App.interactions`）因此永远收不到 false。

**补丁**（`ui/node.go`、`ui/input.go`、`ui/engine.go`）：
- `retire()`：`rebuildCompat` 下，退休的节点若在悬停链里且有 `onHover` 且带
  Key 或 Label，把它的 handler 记为 `hoverOrphan`（同 Key/Label 只留一条，
  上限 64 条）。
- `moveHover()`：解析新的悬停链后，对每条 orphan 查新链里有没有同名元素
  （Key 或 Label）：有就跳过（新节点自己的 handler 会在 enter 循环里收到
  true），没有就给它补一个 `onHover(false)`。
- 没有 Key/Label 的匿名元素不记 orphan（无法跨重建认人）；应用侧
  `App.hovered()` 对没 Key 的元素把调用点的 key 挂成 `el.Key(key)`，让它有
  名字可认（`internal/view/bridge10.go`）。

**应用侧同时修的两处**：
- `App.hovered()` 补 `el.Key(key)`（上面的匿名元素问题）。
- 卡片悬停的几何判定（`drawer_list.go` 的 `cardHovered`）在 1.0 迁移时把
  `cardHoverIntent` 的底边迟滞丢了，而且读的是**当帧刚造出来的元素**
  （`Bounds()` 为 0，退回按悬停信号）—— 于是卡片底边悬停会反复上浮/回落。
  现在每帧用 `ui.AfterFrame` 把布局后的矩形快照到 `App.cardBounds`
  （`watchCardBounds`，在 `Shell()` 注册一次），下一帧读快照 + `cardHoverIntent`
  迟滞；没注册时退回上一帧元素的 `Bounds()`。

**回归**：框架 `ui/wheel_rebuilt_test.go` `TestHoverRebuiltLeaves`（遮罩盖住 →
收到 false → 撤掉恢复 true）；应用
`TestHoverClearsWhenDrawerCoversButton`、`TestCardHoverClearsAfterPointerLeaves`
（`internal/view/hoverstuck_test.go`）。全量 1777 项通过。

## 2026-12-17 bili.14-bili.4：滚动条拇指跨重建续拖

标签 `v1.0.0-beta.14-bili.4`（分支 `bili-fm-patches-1.0-b14`）。

**问题**（macOS 实机）：所有滚动条都不能用鼠标拖动拇指；一按下去就停住。
每帧重建的视图里滚动容器每帧换新节点，`barPress` 记的 `barDrag.id` 在下一帧
`retire()` 里被清空（`if e.barDrag.id == id { e.barDrag = barDrag{} }`），
拖动只活一帧。

**补丁**（`ui/scrollbar.go`、`ui/node.go`、`ui/input.go`）：
- `barDrag` 多存容器元素的 Key（`key: e.nodeKey(id)`）。
- `retire()`：`rebuildCompat` 下旧节点退休时不清拖动，改为把 id 指向同 Key 的
  新节点（新树先建后退休时就在 `e.keys` 里找活的同 Key 节点）；`setNodeKey()`
  里也在建出同 Key 节点时认回（与 press orphan 同一手法）。
- `dragBar()`：`id == 0` 时等重建（有 Key）或结束（无 Key）。
- `endBarDrag` / `barDragging` 统一处理「有 Key 等重建」的状态；`input.go`
  的几处 `barDrag.id != 0` 改走 `barDragging()`。
- 应用侧补 Key：`home_nowplaying.go` 的 `scroll:nowplaying`、
  `collabpicker.go` 的 `scroll:collab`（其余滚动容器早就有 `scrollKey`）。

回归：框架 `ui/wheel_rebuilt_test.go::TestScrollbarDragInRebuiltView`。

## 2026-12-17 bili.14-bili.5：虚拟列表滚动条与输入法组字跨重建

标签 `v1.0.0-beta.14-bili.5`（分支 `bili-fm-patches-1.0-b14`）。

1. **虚拟列表（ui.List）的滚动条拖动与轨道翻页**（`ui/scrollbar.go`）：
   `scrollBar` 对 virtual 列表调 `xe.onScroll` 后没有把新位置写回 `ScrollState`，
   而每帧重建的视图下一帧就按旧状态重造列表 —— 拇指拖了不动、点轨道也不翻页
   （`ScrollView` 走 `scrollBy` 有 `tracks.wrote`，所以之前只有普通滚动容器能拖）。
   现在 virtual 分支在 `e.handle` 里也调 `tracks.wrote(id)`。
   回归：`ui/wheel_rebuilt_test.go::TestListScrollbarDragInRebuiltView`（拖动 + 点轨道）。
2. **文本输入框跨重建保留编辑状态**（`ui/textedit.go`、`ui/engine.go`、`ui/node.go`）：
   每帧重建的视图每帧新建 `textEdit`，插入点被设回末尾、输入法的 marked text
   （`composing`）清零 —— 中文 IME 组字被每帧丢掉，字会倒着插入（用户 2026-12 报
   「搜索框中文输入法文字从右往左键入」）。`engine.textEditors` 按 value 信号
   记住上一个 `textEdit`，新的一帧继承插入点、选区、undo 历史与组字状态；
   节点退休且没被新节点接替时清掉记录。
   回归：`ui/wheel_rebuilt_test.go::TestTextInputKeepsCompositionAcrossRebuilds`。

## 2026-12-21 bili.14-bili.6：文本输入框的 client 身份跨重建

标签 `v1.0.0-beta.14-bili.6`（分支 `bili-fm-patches-1.0-b14`，提交 `ae4c6d24`）。

**问题**（用户 2026-12 报）：主页搜索框、抽屉里的选集搜索框与播放列表名称
输入框都无法正常输入中文，像输入法不兼容。bili.5 已经跨重建保留了
`composing`，但每帧新建的 `textEdit` 会新建一个 `clientEditor`，`inputState()`
交给平台的 `TextInputState.Client` 每帧都换指针；macOS 的
`SetTextInput`（`s.input.Client != t.Client` → `discardComposition`）、
Linux 的 `gtkIMContextReset`、Windows 的 `ImmNotifyIME(cancel)` 都认为换了输入
框，每一帧都把输入法的 marked text 丢掉 —— 中文拼音永远组不起来。

**补丁**（`ui/textedit.go`）：`newTextEdit` 从旧编辑器继承编辑状态时，也把旧的
`clientEditor` 复用到新编辑器上（把 `e/id/gen/c` 指向新编辑器），并把
`tx` / `txStep`（组字的历史步骤归属）一并继承。平台看到的 client 指针跨重建
不变，「client 变了就丢弃组字」的分支不再触发，`tellTextInput` 的
`TextInputState` 相等判断也稳定下来。

**回归**：框架 `TestTextInputKeepsCompositionAcrossRebuilds` 增断言
`TextInputState().Client` 跨帧指针相同；应用 `TestHomeSearchIMECompositionAcrossRebuilds`
（主搜索框）与 `TestAddTargetChipOpensPickerAndCreatesList`（播放列表名称输入框）
实测 Compose 组字跨帧保留并提交。

## 2026-12-21 bili.14-bili.7：可打印键交还给平台文本输入

标签 `v1.0.0-beta.14-bili.7`（分支 `bili-fm-patches-1.0-b14`，提交 `93a7f004`）。

**问题**（用户 2026-12 报）：输入框还是不行，中英文新字符都会插到输入框最开头。
根因是 bili.14 合并上游时在 `ui/textedit_input.go` 的 `editKey` 里塞了一条
`rebuildCompat` 兜底：可打印键直接 `ed.insert(string(r), true, 0, 0)` 并返回
已处理。真实平台上按键先到内容层，这条分支先把字符插到 `(0,0)`（所以永远在
最前面），同时把 `Handled` 置真，macOS `keyDown:` / GTK 输入法再也收不到这个
键 —— 中文 IME 完全无法组字。它本来只是为了测试器只发 KeyPressed 不发文本事件。

**补丁**：删掉该分支，可打印键在 `editKey` 里返回 false，由平台输入法/文本事件
按当前光标送来。应用里 `TestSpaceInSearchField` 改为按真实平台顺序发
`Key(Space)` + `Type(" ")`。

**回归**：框架 `TestRebuiltTextInputLeavesTypingToPlatform`（可打印键不得被
`Handled`、不得自己改文本，平台文本到来后按光标追加）；应用
`TestHomeSearchIMECompositionAcrossRebuilds` 增英文键序列断言（单独按 B 键不
插入，平台文本 `b` 追加成 `中ab`）。


## 2026-12-23 `v1.0.0-beta.15-bili.2`（1.0 线跟进 beta.15）

官方 `v1.0.0-beta.15`（`646d637b8`）到 `v1.0.0-beta.14`（`dc3f81cf0` 的上一官方基线）
共 244 个提交，包含 `ui.VideoEngine` 公开接口、`ui/video` 播放器重构、`Tester.Access`
移除、自定义协议迁到 `protocol` 包、滚轮滑行与无障碍等变化。补丁分支
`bili-fm-patches-1.0-b15` 以 `v1.0.0-beta.15` 为新基线，重放原 `bili-fm-patches-1.0`
全部补丁，最终标签 **`v1.0.0-beta.15-bili.2`**（提交 `8b283a0c5`）：

- 先合入旧线 `e108415b9`（beta.14 合并提交），再逐个 cherry-pick `e108415b9..dc3f81cf0`
  的 11 个补丁提交：滚轮滑行 / 拖动源禁用 / 按 Key 悬停 / 滚动条拇指 / 滚动条翻页与 IME /
  TextInputClient 身份 / 按键兜底 / FocusEpoch / nodeExt 回收 / ClearFocus / 重新显示键盘。
- 冲突处理：`ui/dragdrop.go` 保留 `srcKey` 与 beta.15 的 `start`；`ui/wheel.go`
  同时保留 `wheelIn` 目标夹取与 `key`；`ui/scrollstate.go` 保留 `ScrollTo` 的
  `target.Set` 与 `rebuildCompat` 布局窥视；`ui/input.go` 保留 `liftFocus` 与
  `barDragging()`；`ui/textedit_input.go` 合并 `NoInputMethod`（fork）与
  `ShowKeyboard`（beta.15）。
- `ui/video/avf_darwin.go` 以 beta.15 的 `ui.Video*` 接口为基，重放 macOS fast-rate /
  retime / fast-start 补丁（`asset`、`factor/pending/seekTo/seeking/noRetime/rebase/retired`、
  `maxFullRate`、`timelineFor`、`setItem`、`retime`、`seekExact`、`seekSlack`、
  `Duration/Position` 换算、`SetRate/Play/Seek/Close/Frame` 与 CoreMedia 的
  `insertTimeRange/scaleTimeRange` selector）；`Duration()` 与 `Position()` 继续按
  `e.factor` 换算，fast-start 在元数据就绪前保持暂停，`SetRate` 在 `pending` 时不提前
  `setRate:`。对应测试保留 fork 的 `TestTimelineFor`、`TestFastStartWaitsForMetadata`、
  `TestSeekSlackScalesWithTimeline`、`TestRetimedItemEnds`、
  `TestRetimeBuildsACompositionFromTrackRanges`，类型同步为 `ui.Video*`。
- `ui/video/mf_windows.go` 采用 beta.15 的 `VideoLoading || VideoBuffering → VideoReady`
  行为并用 `ui.*` 类型；`mf_windows_test.go` 保留 fork 的 `mfFrameStub` 终端状态回归。
- `ui/access_retained_test.go` 跟随 beta.15 把 `tt.Access()` 改为 `tt.accessTree()`
  （`AccessText` / `AccessChildren` 取代 `Element.Access`）。
- 本地干净 `v1.0.0-beta.15` 上 `./ui` 全量测试已有 4 个上游既有失败
  （`TestDragSelectShortListScrollsTowardThePointer`、`TestSpanPaddingAndRadius`、
  `TestTableRowHeight`、`TestTableRows`）；补丁分支的 `ui/video` 在
  linux/windows/darwin × amd64/arm64 均可编译。

应用侧 `go.mod` 改为官方 `github.com/egoist/mygo v1.0.0-beta.15` +
`replace github.com/egoist/mygo => github.com/vst93/mygo v1.0.0-beta.15-bili.2`。
beta.15 的 Linux GTK4 文字度量改为无 hinting 后，14px 自然行盒从 22 变为
20.27，应用视图做三处像素适配：`drawer_list.go` 徽标文字补偿 1px→2px（`badgeShift`）、
`shell.go` 标题栏设置齿轮微调从 0.75 改为 0.125、`home_nowplaying.go` 简介文本加
`LineHeight(1.55)` 与 `MaxHeight(60)` 保持两行裁切。`./check.sh fast` 全绿。


## 2026-12-23 `v1.0.0-beta.15-bili.3`（封面悬停显隐的键盘焦点限定）

主页封面右下角三个开关按 `shell.FocusWithin()` 保持可见，本意是键盘 Tab 聚焦时
不隐藏；但鼠标点封面或开关后按钮拿到键盘焦点（`FocusVisible` 为假），指针移开
后 `FocusWithin` 仍为真，整组开关被钉在屏幕上不淡出。新增框架方法
`ui.Element.FocusVisibleWithin()`（`ui/focusring.go`，与 `FocusWithin` 同样的祖先链
判断，但要求当前焦点是键盘可见的 `focusVisible`），应用两处显隐判断改用
`shell.FocusVisibleWithin()`。回归 `TestCoverToggleHidesAfterClickAndPointerLeave`
（点小开关 / 点封面本身后移开鼠标，300ms 内 opacity 回到 0）；框架回归
`TestFocusVisibleWithin`。提交 `6717a8f69`，标签 **`v1.0.0-beta.15-bili.3`**。
