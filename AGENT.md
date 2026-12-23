# AGENT.md — bili-fm 协作约定与项目知识

> 面向 AI 代理（Hermes / pi / Codex 等）的项目内记忆。项目相关的事实、教训、流程都记这里，不要记到代理的个人记忆里。

## 开发准则：模块与文件划分（长期有效，用户明确要求）

- **新功能按职责拆文件，不许全堆进已有大文件**（`main.go` / `state.go` / `modal.go` / `playlist.go` 等）。一个文件只负责一个清晰主题；已有大文件只放必要的接线和状态字段。
- **纯逻辑 / 数据格式 / 文件与平台差异**优先抽成独立 `internal/<feature>` 包（例如导入导出放 `internal/playlistio`：格式解析 `format.go`、文件读写 `file.go`、下载目录 `downloads.go`）。
- **平台差异用 `_windows.go` / `_darwin.go` / `_linux.go` / `_other.go` + build tag 分文件**，公共流程只写一份，不要在业务函数里堆 `if runtime.GOOS == ...`（除非只是极短的显示差异，且沿用现有 `viewGOOS` 测试桩模式）。
- **视图渲染**放 `internal/view/<feature>_*.go`，**控制器与系统能力装配**放根包 `<feature>*.go`；不要把文件对话框 / 文件系统操作写进 `view` 包。
- **可测试的判据、状态转换、选择/反选逻辑抽纯函数**，与界面渲染分开；同目录写测试。跨平台文件系统行为（路径、目录解析、非法字符、大小上限、BOM 等）也拆出来单测。
- 新增交互弹窗优先复用现有 `Modal` / `ui.DialogBase` / `PopoverBase` 机制，把内容画成独立文件并只把 `Modal` 接线放进 `modal.go`。

## 项目现状（2026-10 起：纯 mygo 原生版）

- **依赖官方 mygo 1.0 beta + fork 1.0 补丁线**（`app/go.mod` require 官方
  `v1.0.0-beta.15`，replace 固定 `github.com/vst93/mygo v1.0.0-beta.15-bili.2`，
  分支 `bili-fm-patches-1.0-b15`；0.11 线历史见 `app/MYGO_PATCHES.md`）。核对证据与
  维护步骤在 `app/MYGO_PATCHES.md`。不要为补丁打上游同名 `v*` 标签（fork 自己的
  `v1.0.0-beta.15-bili.N` 标签是 release 线惯例）。每次升级都写一份「逐 PR 能不能用上」的
  评估表到 `app/PLAN.md`（v0.4.6 / v0.4.7 / v0.6.3 / v0.7.0 / v0.7.1 /
  v0.7.2+v0.7.3 / v0.7.4 / v0.8.0 / v0.8.1–v0.8.3 / v0.9.0 / v0.9.1 / v0.9.2 /
  v0.10.0 / v0.11.0–v0.11.1 / v1.0.0-beta.15 各一节），当轮的坑与门槛写进
  `.pending-bugs.md`。**先读这两处再动依赖。**
- **附着式弹层（`PopoverBase` / 裸 `AttachTo`）在 v0.10.0 #1958 之后自己负责滚动**：
  框架把外框夹进窗口（`attachTo` 的 `h = min(h, roomAlong(...))` 对**所有**
  AttachTo 元素生效，不再只对滚动容器），但**只夹外框、不替你滚**。面板里若
  没有滚动容器，被夹掉的内容就是直接裁掉 —— 看不见也点不到。所以每个弹层都要
  走「面板 `MaxHeight(...)` + 内容 `ui.Scroll(c).FillWidth().Shrink(1)`」
  （`Shrink(1)` 是硬需求，列里子元素默认 shrink 1 但滚动区不显式写就不跟着缩）。
  设置菜单就是这么修的（`settingsMenuMaxH`）；视频设置面板与合作 UP 主下拉本来
  就是这个形状，外观弹层自然高 253 也放得下。
- **升级后 `Tester.AccessAll` 的 Bounds 也是裁剪后的矩形**（main #1999）：
  不要沿用 v0.10.0 的“AccessAll 可取未裁剪尺寸”假设。判断条目完全可见要同时
  检查正常行高、非空尺寸与面板内边界；`h=0` 不能算可见。`tt.Wheel()` 只发给
  **指针下面**的滚动容器，矮窗测试先 Move 到可见滚动区再发滚轮。
- **mygo 1.0 信号纪律（开发期日志）**：保留式/每帧重建桥在构建体里同步镜像
  状态时，桥自己的信号用 `.OwnedWrite()` 显式声明（`sliderBridge`、`boolBridge`、
  `cardHoverSigs`、`drawerOffset`、`querySig`/`partSearchSig`）；普通组件状态
  写信号放事件处理器或 `Watch` apply（`Effect` 计算体只读）。构建体里只读快照
  用 `Peek()`，有意的一次性响应式快照读用 `ui.Untrack`。视频窗 `report()` 的
  `onState` 不在构建体里同步调主窗回调（会写进度信号），由 `viewAll` 注册的
  常驻 `AfterFrame` 在帧末交付。**帧外的 `app10()` 必须落回窗口真正的 App**：
  `Shell` / 带 owner 的 `PerFrameBodyOwner` 挂载时用 `registerBridgeOwner` 登记
  `ui.WindowKey()`（weak.Pointer），否则 Watch apply / 事件处理器会写进回退
  App 的动画表，渲染端读不到（悬停显隐/过渡不动，要点击重建才更新）。已知
  框架误报：`AnimatedColor.Animate` 内部的 `colors` 信号缺 `OwnedWrite()`
  （见 `.pending-bugs.md` 2026-12-23）。
- **单实例锁由框架持有到进程退出**（v0.9.2 #1909）：更新后的「立即重启」只能走
  `mygo.App.Relaunch()`，别自己拼 `os.StartProcess` / `exec.Command` —— 新进程会
  等旧进程真正退出再接手，自拼启动撞上仍持锁的旧进程就表现为「点了重启没反应」。
  `app/single_instance_test.go` 用 go/parser 扫 prefs/update_*/main 的 AST 拦下来。
- **列表行的「来去」用框架的 `ListState.MoveAnimation`**（v0.9.2 #1904）：删一条 /
  拖一条换位置后，其余行滑到新位置而不是一帧跳过去。前提是行键稳定
  （`ListState.Key`），播放列表用记录 ID；滚动与系统「减少动态效果」由框架处理成
  瞬移，不用自己判断。
- **看不见就别渲染**：`Shell` / `MiniShell` 在 `a.Background` **或**
  `a.WindowHidden`（框架的 `Context.WindowHidden`：最小化 / 托盘 / 别的桌面 /
  被别的窗口盖住）时整棵早退；后台周期性更新（播放器进度、视频弹窗状态）一律
  走 `runOnUI(c.app, !c.app.Hidden(), fn)` —— 不可见时用 `mygo.RunOnMain`
  （只改状态、**不请求帧**）。判定读 `App.Hidden()`（`WindowHidden` 的原子镜像，
  `noteHidden` 在 Shell/MiniShell 每帧一起写），别读裸字段（UI 线程写、后台
  goroutine 读 = 数据竞争）。实测：不可见时一帧 1.02ms → 0.015ms。
- **起播不关抽屉**（`keepDrawerOnPlay`）：切歌 / 自动续播 / 播完下一集时，
  用户正在浏览的抽屉（动态 / 历史 / 搜索 / UP 空间 / 合集 / 收藏 / 播放列表 /
  选集…）**一律保留** —— 起播不是「离开浏览」的动作。唯一例外是弹幕 / 评论抽屉
  （内容跟着正在播放的那一集走，`startCurrent` 紧接着就清空 `a.Danmaku`）。
  点卡片换抽屉由 `openCard` / `BrowseTo` 负责；手动从选集点一集仍由 `playIndex`
  起播后 `CloseDrawer()`（issue #37 ①：从列表进来的要回到那个列表）。
  **所有起播路径必须经过 `runStartPlayback(c)`**（`step` / `handleEnded` /
  `playIndex` 两条分支 / `playPlaylist`）—— 它是行为测试唯一的替身入口，
  绕过去就会在测试里真起播（`c.bl` 为 nil → 后台 goroutine panic）。
- **透明窗在 Windows 上要去掉 DWM 的 1px 边框**：Win11 给每个顶层窗口画
  `DWMWA_BORDER_COLOR` 边框并按圆角偏好裁剪，不透明窗的内容能盖住，**透明窗
  盖不住**（深色主题下就是「最外层一圈深色边」）。`tuneWindowFrame(hwnd)`
  （`app/windowframe_windows.go`）把边框色设 `DWMWA_COLOR_NONE`（`0xFFFFFFFE`，
  不是 0）、圆角设 `DoNotRound`；主窗 / 迷你窗 / 桌面字幕窗三个窗口都要在
  `NewWindow` 之后立刻调。Linux 不用管（mygo 的 `useCSD` 排除透明窗，走
  `gtk_window_set_decorated(false)`）。
- **「减少透明度」是系统偏好，不是本应用的开关**：Windows 关闭「透明效果」
  （`Personalize\EnableTransparency == 0`）会让 mygo 报 `ReduceTransparency`。
  正确的兼容方式是「功能照常可用 + 说清为什么暂时看不出效果」，**不是**跟着
  禁用功能（用户 2026-11-11 实测后被这一点坑了三处）。三个已知落点：
  1. **播放栏边缘那层不许用 `glass.ScrollEdge`**：它在 `ReduceTransparency` 下
     会把背景 alpha 拉成 255 并铺满**整块**（mygo `plugins/glass/edge.go`），而
     那块绝对定位、绘制顺序在播放栏之后 —— 整条栏（含按钮）被刷成实色
     （实测 `#475569`、亮度极差 0）。走 `playerBarEdgeLayer` 的自绘渐变分支，
     主窗与迷你窗共用。测试 `TestPlayerBarVisibleUnderReducedTransparency`。
  2. **透明度滑块 / 预设不许 `Disabled(t.ReducedTransparency)`**：值要能先设好，
     系统开关恢复后立即生效；旁边那句提示必须写出「设置 › 个性化 › 颜色」。
  3. **卡片指针光晕不受 `reduceMotion` 限制**：Windows「关闭动画效果」会被读成
     `ReduceMotion`，用户只想少动画、不是想删掉静态高亮。做法是光晕照画、只把
     淡入淡出时长收到 0（`cardGlowLayer`）。
- **窗口圆角与 DWM 边框是两个开关，别一起关**：`tuneWindowFrame(hwnd)` 只去
  Win11 那圈 1px 边框、**保留** DWM 圆角（主窗 / 迷你窗的内容铺满整窗，圆角必须
  由 DWM 裁）；`flatWindowFrame(hwnd)` 才连圆角一起关（桌面字幕窗的内容自己画
  14px 圆角面板）。上一轮把两者合成一个，直接把主窗的圆角干掉了。
- **窗控按钮组只有一套实现，圆角也只有一个来源**（`trayRadius() = 8`）：主窗
  （`titleBarCtrlTray` + `windowControlButtonSized`，30/14）与迷你窗（同函数，
  20/12）**共用**，差异只在尺寸。别按 `viewGOOS` 给圆角分叉 —— 原版那个
  `body.platform-linux #root { --app-window-radius: 0 }` 是 WebView 模型的产物
  （窗口由 GTK 装饰），原生版 Linux 是 Frameless 透明窗，内容自己负责形状。
- **桌面字幕：面板不画任何描边 / 投影**（`TestLyricsPanelHasNoBorder` 用「背景与
  文字全透明 → 整片 alpha 必须 0」做判据）。「窗口在哪儿」的提示由设置键承担：
  指针进字幕区就浮出。齿轮显隐判据是
  `over || a.LyricsHover || a.LyricsGearHot || a.lyricsDragging` ——
  **只有 `LyricsGearHot` 是不够的**（那只是设置键那一小块热区，穿透时用户得去
  猜位置）。`lyricsPollNeeded()` 三平台都返回 true：Linux 的输入区域同样让窗口
  在其余部分收不到 motion 事件，效果与整窗穿透一样。
- **登录过期要能自愈**：接口回 `-101`（账号未登录）时 `bilibili.apiError` 会给
  `ErrNotLoggedIn`，app 侧 `controller.listLoadFailed` 静默调 `expireLogin()`
  （清登录态 + 失效 cookie + KV 里的资料，抽屉空态提示去登录），其余错误才 toast。
  启动时 `verifySessionAsync` 用 nav 校验一次（`SessionValid` / `sessionVerdict`：
  只有 0 / -101 算结论，风控 -352 不登出）。**别再让列表直接吃 -101**。
- **「需要登录才行」的动作一律静默限制**：字幕（字幕轨 + `aisubtitle` 正文）
  与云端进度读写（`x/v2/history/report` / `GetPlayProgress`）都要登录。判据只有
  两处：`controller.subtitlesAvailable()` 与 `controller.cloudProgressOn()`
  （后者 = `LoggedIn && !Incognito`）。未登录时**一个请求都不发**、不记失败日志、
  不写 `SubtitleError`。章节（view_points）不需要登录，别一起挡掉。
- **视频 / 弹幕设置的主入口是视频窗顶栏的齿轮键**（`view.VideoChrome`
  的 `settingsGearKey` → `internal/view/videosettings.go` 的 `ui.PopoverBase`
  面板）。弹幕 5 项（总开关 / 不透明度 / 字号 / 显示区域 / 同屏上限）、播放
  2 项（倍速 / 广告跳过）与「原生视频播放」都在这里。例外是「原生视频播放」
  这一颗：原生起播失败回退 WebView 后没有齿轮面板可切回，所以主窗设置下拉
  与 macOS 原生菜单（`menu.go`）各保留一颗同源复选框（`Act.ToggleNativeVideo`
  → `setNativeVideo`），弹幕 5 项仍不留第二入口。**视频窗没有音量均衡入口**：原生视频的 PCM
  在系统媒体框架内部就送去声卡，`internal/media` 的 `Compressor` 只挂在 oto
  解码后的自己的流水线上，`ui/video` 的导出面也没有音频数据钩子 —— 这一项
  在视频窗里**不生效**，用户 2026-11 裁决直接去掉（控件条不画键、设置面板
  不留项，主窗的均衡键与共享 `PlayerSettings.EQ` 一律不动）。原因与上游待补
  写在 `app/PLAN.md` 的「原生视频里的广告跳过 / 音量均衡」。
  落盘仍是既有入口与既有键：弹幕走 `Act.SetDanmakuStyle`
  （`danmaku*`），原生开关走 `setNativeVideo`（`nativeVideoPlayer`）。面板
  打开期间控件条不自动隐藏（`holdChrome` 里的 `showSettings`）；高度按窗口
  封顶、内部 `ui.Scroll` —— 320×200 最小窗口也能开、能滚、能关（关闭键在
  固定头部）。Esc 在面板开着时只关面板（`do()` 的 `videoKeyExit*`），全屏
  同理。
- **视频窗控件条 == 主窗播放栏 + 全屏键 − 均衡键**（用户 2026-11）：
  控件条的播放/下一集/进度/时间/音量/倍速/跳过/**全屏**全部来自
  `playerbar_shared.go`（绑定目标是视频播放器），视频窗**不许再写第二套控件**：
  `videoPanelKeys`、内联音量条（`volumeSlider`）、自绘全屏键、
  `videoPlaySurface/videoPlayInk` 都已删。键尺寸只有一份
  `playerBarKeyMetrics`（播放 42 / 工具键 32 / 均衡·恰饭 34 / 倍速 40 / 时间列
  56），图标尺寸只有 `playIconSize/nextIconSize/volumeIconSize/eqIconSize`
  （+ 全屏键的 `fullScreenIconSize`）—— 视频窗若再出现一套 16/18 的图标令牌，
  就是用户报的「下一首的图标被改了」。图标本身只有 `state.go` 那一份 icon-park
  定义（全屏键的 `iconFullScreen/iconExitFullScreen` 也在那里），`videochrome.go`
  里**不许**再出现 `iconPark(` / `<path d=`。
  热力条与主窗同一份数据（`App.DanmakuHeat`，同一个 cid 缓存，经
  `video.Options.DanmakuHeat` + `Manager.SetDanmakuHeat` 推过来）、同一个
  `playerHeatPainter`；横向范围永远是**进度条轨道矩形**（两窗都绑
  `TimelineHandle`），不许退回整条栏宽。
  弹出式而非平铺：音量/倍速在任何宽度都只在弹层里（`videoChromeLayout` 没有
  「内联音量条」这一档）。
  悬浮闪烁的根因：视频窗的播放键曾同时画两层图标（玻璃播放栏那层白色
  drop-shadow 副本 + 真图标），全屏键则来自顶栏那套键（hover 才加一层
  `InsetShadow` + 描边），hover 时图标墨色在 140ms 里过渡、另一层不动 →
  看起来在闪。现在控件条按键只画**一层**图标（`PlayerBarBind.OnPanel` 时跳过
  `playerIconShadowFn`），材质层序在 hover 前后不变。
- **「加载中 / 缓冲中」只有播放键上一套指示器**（issue #42）：`App.Buffering`
  仍是**起播初始化**的唯一闸门（`c.seek` 的音频排队只认它，且视频窗占着输出
  时不排队）；播放中的欠载另走 `App.Waiting`，由 `media.Player.Buffering()`
  （oto 在播 + 流水线原子 waiting 位）经 reportLoop 500ms 心跳写回。流水线的
  waiting 在创建、seek 清队列、`Read` 等满 `readWait` 时为真，取到**任意**
  PCM 字节（含全零静音）即为假；EOF/error/close 置原子 `terminal`，seek 在
  `p.mu` 里复位 terminal 并置 waiting。界面读的 `waitingForData` 是**只读
  谓词**：terminal/stopped 时返回 false 但**不回写** waiting（否则并发 seek
  的新信号会被读掉），清位都在 `p.mu` 临界区内完成。
  暂停时 `Player.Buffering()` 恒 false。
  **「点击播放 → 窗口开出来」这段也有忙态**：此刻 `VideoOpen` 还是假、没有
  播放器能回传，靠 `App.VideoOpening`（`playerBusy()` 优先级 VideoOpen >
  VideoOpening > 音频）。开成 / 取地址失败 / Open 失败 / 提前关窗 / 切集五条
  出口都走 `finishVideoOpen()`，漏一条就是播放键永远转圈。同一处的
  `videoOpenID` 代号保证切集后旧的那次取地址不会把上一集开出来；
  `openVideo` 的 goroutine **不许**直接读 `a.Pos/Speed/Muted/Volume/VideoPinned`
  （界面线程写的字段），一律在界面线程取快照。
  播放键的忙态是共享 `PlayerBusy`（`PlayerLoading` / `PlayerBuffering`），
  图标复用 `ringSpinner`（42px 键 18/2、mini 28px 键 16/2），文案分别是
  「加载中…」「缓冲中 · 点击暂停」；主窗/迷你窗/视频窗同一套，不占额外布局。
  视频窗直接读播放器（`VideoChrome.playerBusy`：Playing 且 Buffering / 未
  Ready 才算忙，暂停/片尾不转；`view.VideoPlayer` 没有 Err，原生错误走
  `onFailed` 的失败/回退路径），主窗播放栏用 `video.State.Buffering`
  经 `App.VideoBusy` 回传。视频窗进度条上旧的呼吸描边 `videoBufferingPulse`
  已删。窗口 `WindowHidden` 时 `View` **不能**整棵早退：`Content` 就是生产
  路径的 `ui.Video`，框架要靠它每帧 `advance` 去轮询 State、更新
  Ready/Buffering，并保留框架自己的媒体推进 / hold（遮挡暂停）处理；隐藏分支
  只跳过控件条 / 忙态圆环 / 弹幕 / 点击层，`Content` 照建。这里只保证框架
  的处理照常发生，**不**承诺隐藏后 muted 视频继续播（框架会故意 hold 被遮挡的
  muted 视频）。`App.playerBusy` 先看 `VideoOpen`
  再看音频 `Buffering`（视频占着输出时，后台残留的音频初始化不能把播放键卡在
  「加载中」）；`c.seek` 只在 `Buffering && !VideoOpen` 时排队。起播初始化期间
  播放键直接忽略（不许 Resume 旧/空引擎），起播收尾在界面线程读**当前**
  Speed/EQ/Volume 下发（不能用起播开始时的快照；音量复用 `c.applyVolume`
  以尊重静音）。
- **视频窗进度条 == 主窗进度条（同一份 `progressPlan`）**（2026-11-23）：
  `VideoChrome.seekFrame` 只做「取 pos / 调 `progressPlan` / 记 busy」三件事，
  与 `App.seekFrame` 同一组输入与同一个 `seekSettle`(250ms)。**不许**再加视频窗
  私有的确认窗口 / 最小位移阈值（曾经有 150ms + 2s，用户拖 1 秒松手等于没拖，
  报的就是「拖了没反应」）。busy 的来源不同（视频没有 seek 完成回调）：
  `videoSeek.observe` 在「位置追上目标 1.5s」或「超时 3s」时收掉，然后
  `progressPlan` 的 settle 再挡 250ms。`holdChrome` 与「显示哪个位置」用
  `wasHeld || busy`，与主窗 `App.Seeking()/shownPos()` 同义。
- **视频窗忙态必须迟滞**（2026-11-23）：HLS 的 `Buffering` 位会一两帧地翻。
  `videoBusyState` 进入缓冲要连续 180ms、离开要非缓冲稳定 600ms；**暂停 / 片尾
  立刻放行**（`observe` 的 `playing` 参数）。`internal/video` 回传主窗的
  `State.Buffering` 取 `chrome.Busy()`（迟滞后），否则主窗播放键与 `VideoBusy`
  会跟着闪 —— 用户报的「3 倍速时按钮闪动」。
- **`internal/dashhls` 会预取分片**（2026-11-23）：`Start` 后 `warm()` 头两个
  分片；每回完一个分片 `maybePrefetch` 后台拉后 3 个；缓存按分片起点索引、
  封顶 6MiB、FIFO 淘汰，**只缓存完整分片**（长度不符就走上游），init 不进缓存。
  每条轨道同一时刻只有一个预取 goroutine（CAS），`Close` 通过 `stop` channel
  收掉。分片响应 `Cache-Control: public, max-age=3600`，播放列表仍 `no-store`。
  master 只写**一条** `#EXT-X-STREAM-INF`（两条同 URI 会让播放器当两个清晰度挑）。
- **`openVideo` 并发取两条地址**（2026-11-23）：`GetUrlByCid`（合流 / webview
  兜底）与 `GetDashAVByCid`（DASH 轨道）用 `fetchWait` 并发，`startVideoHLSFrom`
  接收取好的轨道。串行时两次 RTT 全落在「点播放 → 窗口开出来」这段空等里。
  `startVideoHLS(aid,cid,speed)` 仍是兼容入口（测试 / 探针）。
- **视频窗可手动切清晰度（落盘键 `videoQuality`）**：此前 `GetDashAVByCid` 固定 360P
  优先（最低档）；现在 `GetDashAVByCidQn(aid,cid,wantQN)` 带登录 Cookie +
  `fnval=4048&fourk=1&try_look=1` 请求；可选档位只从响应里**实际返回**的 AVC
  轨推（`videoQualities`，不拿 accept_quality / support_formats 当菜单 —— 实测未登录
  也会列出 1080P+）；`PickDashVideoTrack` 精确匹配，拿不到退到不高于请求的最高档。
  一次 playurl 已返回账号有权限的全部轨道，切档位不重请求接口：主窗从缓存的
  `videoTrackSnapshot` 重选轨道、起新的本地 HLS 会话，再经 `video.Manager.SwitchSource`
  在已开着的原生窗原地换源（保留位置 / 暂停态 / 倍速 / 音量），成功后
  `SetVideoQuality` 回写实际档位（权限不足降档时 toast）。设置面板「清晰度」走 3 列
  网格（`view/videoquality.go`），顶栏另有一颗显示当前档位的快捷按钮（「清晰度 360P ▾」，
  点开下拉 2 列菜单）；WebView 路径与 >2 倍速合流不支持切换（提示）。
  `videoQuality=0` 仍是旧默认 360P；音频播放本来就只走 DASH AAC-LC 音轨、不拉视频流。
  **换播放器（切集 / 切清晰度 / >2 倍速换合流）必须调 `nativeWindow.playerChanged()`**
  （推进 `plSig`，`viewAll` 用 `ui.Dynamic` 包住 `PlaceVideo`）：`ui.Video` 元素只认
  创建时绑定的那个 `*ui.VideoPlayer`，不重建画面层的话新播放器不挂进渲染树，表现为画面
  冻住 / 像卡死（用户实测切清晰度卡住、关窗重开才生效）。
- **>2 倍速在 darwin 与 windows 都改用合流 MP4**（2026-11-23）：
  `PreferProgressive = rate > 2 && progressivePlatform(platform)`，后者是
  darwin || windows。Windows 的理由是 MF 的流式源不保证 `SetPlaybackRate` >2
  （mygo 的 `mfEngine.SetRate` 不检查 HRESULT，表现就是「点了没反应」）；
  Linux 保持分片源（GStreamer 实测正常）。开窗选源与播放中提速（`wireNativeSource`
  的 `openProgressive`）必须同一条判据。
- **音频起播先取 DASH AAC-LC**（issue #42 后续，2026-11-17）：`startCurrent`
  不再先取 360P 合流、等 HE-AAC 才换轨。`startAudioSource`（app/audio_start.go）
  先 `GetDashAudioByCid`，没有可用 URL 或首次 Play 失败才回退**一次**
  `GetUrlByCid`；同一 URL 不重播，`ErrSuperseded` / stale 在每次查找/Play
  前后立即退出。两条都空只报本地空地址哨兵（沿用「暂时无法播放」warning），
  有实际 Play 错误则报最后一条；合流报 HE-AAC 时不再重复查 DASH。实测
  BV1BFsA6TERt（aid 117624373577490 / cid 43646192976）：合流 MP4
  179,509,885B、moov 6,546,892B，首块 PCM 9.72s / 203 次 Range / 26.3MB；
  DASH 30280 54,383,143B，首块 PCM 0.26s / 3 次 Range（第 3 次为预取）/ 131KB。Range 预取、
  块大小、sidx、WSOLA/EQ/重采样/200ms 队列与分段均未改；视频源仍是合流。
- **视频源优先 DASH 分片（本地 HLS）**（issue #42 视频那一半，2026-11-17）：
  视频窗不再直接播 360P 合流 MP4。合流的长视频 `moov` 在文件头且有几 MB
  （BV1BFsA6TERt 是 6,546,892B），解第一帧前必须先读完 —— 实测首帧前 6.88MB，
  1MiB/s 下 6.57s。`internal/dashhls` 把 DASH 的 `moof+mdat` 分片**原样**当
  本地 HLS 播：sidx 给精确字节区间，编进分片 URL 查询串，音画同步 / 拖动 /
  倍速交给平台媒体框架。**不改写任何字节**（没有 muxer）。
  三条硬规矩：
  1. **不能用 `#EXT-X-BYTERANGE`**：GStreamer 的 `hlsdemux` 忽略它，请求回来
     是不带 Range 的整条流，等于把文件下完（实测首帧 11s）。区间放查询串。
  2. **分片必须复用 keep-alive 连接**：每个分片新建 TLS 时握手成本直接进首帧
     （实测某台 CDN 主机握手 3.5s → 首帧 11s，比旧路径还慢）。
     `newClient` 的 `MaxIdleConnsPerHost` 与测试里的连接计数就是钉这条。
  3. **`#EXT-X-MAP`（init 段）在 media 区间之前**，分片越界检查要放行它，
     否则 hlsdemux 取 init 就 416，整份列表起不来。
  实测（Linux GStreamer，音频 fakesink 无窗口）：首帧中位 569ms（旧路径 1380ms），
  首帧前 476–593KB（旧 12.3MB）；时长 / seek / 2 倍速正常。**Windows 与 macOS
  未实测**。
  自动降级：`video.Options.SrcFallback` 在分片源起播失败时用合流地址重开一次，
  仍失败才问用户要不要 WebView；`ErrUnsupported` 不重试（换地址救不了）。
  **换播放器必须重新挂 `onFailed`**（`wireNativeFail`）：`report` 触发后会把它
  置 nil，`switchNative` 换了播放器不重挂，降级后再失败就没人接手。
  webview 回退路径拿的是合流地址（页面里的 `<video>` 播不了 m3u8）。
  视频窗的其余视觉取值在 `view.videotokens.go`：网格（`videoStep`/
  `videoStep2`）、两栏共用的 `videoInset`/`videoPadX`、顶栏 5 颗键的
  `videoKeySize`(30)/`videoKeyRadius`(6)/`videoIconSize`(16)、字号 13/600、12、
  11、面板行高与内边距、hairline 与两条栏的厚玻璃材质（`videoTitleBar` /
  `videoControlBar` / `videoBarFill`）。**控件条的键与时间码不在这里**（它们走
  共享播放栏）。视频窗两条栏各在对着画面的那条边补一条 1px 低对比 hairline
  （`videoHairline`），弹幕区固定夹在两条栏之间（`videoDanmakuArea`）。
  口径在 `videotokens_test.go`（顶栏网格 / 中心线 / hairline / 四尺度两态不
  重叠）与 `videobar_sync_test.go`（控件集合 == 主窗 + 全屏 / 尺寸一致 / 图标
  同源 / 单层图标 / 热力几何 / 弹出式 / 拖动）。
- **视频窗上下两条栏是「厚玻璃」**（`view.videoTitleBar` / `videoControlBar` +
  `videoBarFill`）：底色 = `Panel` 令牌 + 不透明度下限（浅 .93 / 深 .95，原
  .88 / .92）。只抬 alpha、不动 RGB —— 色相层次与 1px 线 + 顶沿内高光 + 投影
  都得在，抬到 1.0 就成了把画面切成三条的纯色块。**别让它跟窗口透明度设置变
  薄**：主窗玻璃背后是应用自己的背景，这两条背后是视频画面。可读性口径在
  `videobar_material_test.go`（深浅 × 黑/白画面：`Ink`/`Muted` ≥ 4.5:1，
  图标与 `Blue` ≥ 3:1；并钉「渲染像素 = 材质叠画面」而不是纯色块）。
- **桌面字幕窗的文本/设置键显隐必须是响应式的**：字幕窗是停帧的
  `PerFrameBodyOwner`，`syncLyricsAt` 改普字段不会触发重建；当前/下一句用
  `SetLyricsLines` 推信号 + `ui.Text(func() string)` / `ui.Show`（只重排文字），
  穿透轮询用 `SetLyricsHoverState` 推信号显隐设置键（见 `.pending-bugs.md`
  2026-12-23（二））。
- **控件条自动隐藏的规则只在 `videoChromeIdle` 里**：指针坐标每帧从
  `ui.Pointer()` 读（`pointerIn` + 窗口边界为「在窗内」，**不要**拿
  `root.OnHover` 维护在窗内信号：每帧重建按下时悬停链会被清空，会把在窗内错翻
  成 false，点击音量/倍速时上下栏闪一下）；指针一动 root 的 `OnPointerMove` 只
  负责 `requestRebuild()` 唤醒本窗；静止 2.5s **且** `holdChrome` 为假才淡出
  （不在栏上、不在拖进度、不暂停/缓冲、面板弹层都关着）；指针离开窗口（`over`
  真→假）跳过静置立即淡出；键盘焦点由 `watchBarFocus` 的 Watch 跟踪
  `FocusWithin`（构建时焦点还没接回时不能只读一次）；键盘与点画面/播放键都走
  `idle.touch` 重置计时。收起后 33ms 采样是给「坐标变了没人重画」的平台兜底 —
  **别在亮着（等静置）时也排采样定时器**：mygo 一个窗口只有一个 `After`
  （先到先得），16ms 采样会把双击窗口之类的定时器全量化掉。浮出 110ms
  （80~120ms 区间）、淡出 220ms。
- **双击的第二下会在松开帧再报一次 `Clicked`**（mygo 的 quietClick）：
  `videoClickArbiter.quiet` 必须吞掉它，否则双击之后挂着一个幽灵单击，300ms 后
  顺带切一次播放/暂停。
- **隐身模式 = 不续播**：`resolveResume` 在隐身时返回 0（云端不读、本地断点也
  不跳）。本地断点仍然照写，关掉隐身后能续上。用户 2026-11-10 明确要求。
- **`--liquid-chromatic` 色散边（下暖 / 上冷）**（`paintPlayerChromatic`）：
  带只画到圆角**切点**（`[x+radius, x+W-radius]`），裁剪矩形只向两端各外 1px
  且半径不变（外扩 1px + 半径 +1 的写法会让带在圆角处多探出 ~2.5px 的直线）；
  alpha = 令牌 × `chromaticHalfPixel`(0.5，补「框架画不出 0.5px」) × **宿主
  `::after` 的 opacity**（工具键 .52 / 抽屉选集搜索框 .5 / 主搜索药丸与播放键
  1.0）。三样缺一样都会被用户看出来（2026-11-10 两轮反馈都是这条）。
- **主窗的 `TitleBarStyle` 只在 Windows/macOS 给 `TitleBarHidden`，Linux 给
  default**（`titleBarStyleFor`）：Linux 上那是「隐藏标题栏但保留 GTK 自己的
  窗口按钮」，与两颗自绘键冲突。窗框剩下的部分由 mygo 对 `Frameless` /
  透明窗的处理决定，应用侧没有别的开关（见 `.pending-bugs.md` 2026-11-10 ⑤）。

- **桌面字幕的「鼠标穿透」是「穿透，但齿轮固定可点」**（`App.LyricsClickThrough`）：
  齿轮的位置/尺寸见 `view.LyricsGearInset` / `LyricsGearSize`（绘制与热区同源），
  热区几何是 `lyricsGearShapeRect`。Linux 把窗口的 **input shape 设成齿轮那一块**
  （`app/lyrics_clickthrough_linux.go`，purego 直调 GDK/cairo；符号缺失时退回
  mygo 的整窗穿透），Windows/macOS 是整窗穿透 + 指针轮询（`lyricsPollNeeded`）。
  设置页（字幕自己的面板）与主窗设置菜单 / macOS 原生菜单里各有一个开关，同源；
  设置页打开时永不穿透。字幕显示页右上角设置键左侧另有一颗快捷关闭键
  （`lyrics-close`，`LyricsCloseGap`），点击走同一个 `ToggleDesktopLyrics`
  关闭显示；穿透输入区域 `lyricsGearShapeRect` 同时覆盖这两颗键。
- **设置键既是按钮又是拖动手柄**（`Act.BeginLyricsDrag` / `MoveLyricsDrag` /
  `EndLyricsDrag`）：mygo 的 `Element.DragWindow()` 只在元素**没有**其它交互标志
  时生效（`ui/input.go` 的 `interactive&^flagDragWindow == 0`），按钮拿不到。
  **`Dragged()` 报的是每帧增量**（`forgetInput` 每帧清零），绝不能拿它累加位移
  —— 只用它判「越过 4 DIP 起步阈值」（累计位移按按下起点算，不能每帧覆盖起点）；
  位置按**指针绝对坐标**算。平台分三路：Linux X11 与 Wayland 普通 toplevel 走
  GDK4 `gdk_toplevel_begin_move`（传**按下点**坐标；X11 时间戳用
  `gdk_x11_get_server_time`，Wayland 0 即可）；Wayland layer surface 由 app 按
  「窗口位置 + 指针窗口内坐标变化」改 layer margin（拖动中在指针事件里当场
  摆，不等下一帧）；Windows / macOS 用屏幕指针坐标逐帧 `SetPosition`（Begin
  记「指针 − 窗口左上角」偏移）。Linux 不要 dlopen GTK3 或调
  `gtk_window_begin_move_drag`（进程是 GTK4，ABI/指针类型不匹配，拖动会漂）；
  `lyricsLayerSurface()` 按运行时 GDK 后端 + `gtk_layer_is_supported()` 判，
  不能只看 `WAYLAND_DISPLAY`。**拖动期间必须临时放开输入区域**（整窗收
  motion，松手再收敛回设置键那一块）：穿透模式下指针一离开齿轮热区就收不到
  motion，窗口会停在原地（用户报的「不跟手」）。拖动生命周期全部在指针事件里
  当场处理，不等下一帧重建。拖动期间不写 KV（逐帧 OnMove 会把中间坐标 /0,0
  写进去），松手统一落盘。
  **拖动后必须吞掉那次 `Clicked()`**：mygo 的 `Released()` 只在元素调过
  `Draggable()` 时才算拖动，用 `Dragged()` 时松手照样给 click —— 判定要写在
  `Clicked()` 之前，且「吞点击」标记只能活到松手后两帧（拖到按钮外松手根本
  没有 click，靠「读到 click 才清」会把键永久点不开）。
- 设置键的显隐条件只能是 `over || a.LyricsGearHot`：**别**写成
  `|| LyricsClickThrough`（那会让它常显，用户 2026-11-11 报过这条回归）。

- **「跳到下一个高能」的选点规则只有一份**（`view.NextHighlightPoint`）：
  控制器真 seek、进度条右键菜单写副标题都从这里取。菜单副标题靠 0.8.1 的
  `MenuItem.Subtitle`（**系统菜单也显示**：macOS 14 第二行，其余平台跟在
  标签后成「标签 — 副标题」）。别再在菜单里抄一份阈值。

- **0.8.3 起应用内更新会删掉「旧版装过、新版没有」的文件**（updater 按
  `mygo build` 写进安装目录的 `.mygo-files` 清单；老安装第一次更新不删任何
  东西）。产物必须由 `go tool mygo build` 生成，别手工拼安装目录。

- **0.8.0 起禁用态用 `DimDisabled(false)`**（`app/internal/view/disabled.go`）：
  框架不再自动给禁用节点乘 0.5，禁用元素的不透明度就是**原版 CSS 的绝对值**
  （.34 / .42 / .55）。此前那套 `disabledDim(target) = target/0.5` 的补偿已删除
  —— 别再写回去。例外只有「原版 disabled 不改不透明度」的搜索提交键（.82），
  它还得靠回调自己挡（见 disabled.go 的总说明）。

- **`Context.WindowHidden` 要在 `Background` 早退之前问**（`Shell` / `MiniShell`
  开头）：框架靠「视图第一次问它」来决定隐藏/重现时各给一帧构建，放在早退之后
  就永远读不到。后台轮询（在线人数）据此暂停，见 `viewers.go`。

- **`internal/view` 单包测试要 `-timeout=30m`**：无头光栅 + 字体度量要 600~760s，
  默认 10m 会在跑完前 panic（不是回归）。

- **窗口键（最小化 / 关闭）一律自绘，不看 `Theme.WindowButtons`**：本仓库窗口是
  `Frameless`，合成器不提供标题栏；平铺合成器（Hyprland / Sway）该 API 返回
  「一个键都没有」，跟着不画就是 2026-10-17 报告 ③ 的回归（关不掉窗口）。

- **「只在某一层有意义」的状态要有每帧兜底**：`App.DrawerBack`（issue #37 ①
  的返回来源）除了各入口显式清，`Shell` 开头还有一条
  `if a.Drawer != DrawerParts { a.DrawerBack = "" }`。关闭抽屉的路径有五条以上，
  漏一条就会长出错误的「返回上一层」。

- **`App.SetDMABUFRenderer` 必须在 `mygo.App.Run()` 之前调**（`main.go` 末尾、
  `setupAppMenu()` 旁）：框架在 `Run → 后端 Init` 里据此设
  `WEBKIT_DISABLE_DMABUF_RENDERER`，之后再改字段没有任何地方会读。写在
  `WhenReady` 里是**静默失效**（编译/测试全绿、能力为零）。护栏见
  `TestDMABUFRendererSetBeforeRun`。

- **`playIndex` 的选集分支必须「先起播、再关面板」**：`startCurrent` 按
  `keepDrawerOnPlay` 决定抽屉去留，先关会把从列表恢复的抽屉再关掉（用户点一集
  播放后落回主区）。回归测试用 `startPlaybackStub` 做行为断言，别改回源码 grep。

- **更新源必须用 `mygo.Updater.SetSource`**（`app/update_source.go`）。0.7.2 起
  mygo 的 updater 走 `netproxy.Transport()`，不再碰 `http.DefaultTransport`：
  往那里塞自定义 RoundTripper 既拦不到请求，还会让 netproxy 的类型断言 panic。

- **本仓库 `main` 分支已经是纯 Go + mygo 原生应用**，Tauri / React / WebView 前端
  已整体删除（`src/`、`src-tauri/`、Node/Vite/Tailwind 配置、`aur/`、MSIX 打包等）。
- 应用代码全在 **`app/`**（Go module `github.com/vst93/bili-fm/app`）：
  - `app/main.go`：应用组装、事件、调试开关
  - `app/internal/bilibili`：B 站 API 客户端（自旧 Wails/Tauri 版移植，零外部依赖）
  - `app/internal/media`：纯 Go 音频引擎（WSOLA 变速不变调 + 均衡 + oto 输出）
  - `app/internal/view`：原生 UI（mygo `ui` 包）：shell / home / playerbar / drawer / mini
  - `app/internal/proxy`、`app/internal/imagecache`、`app/internal/store`、`app/internal/video`
- **`tauri` 分支保留旧 Tauri 版**，只作历史参照 / 紧急维护（`tauri:src/` 是旧前端，
  `tauri:src-tauri/src/bilibili.rs` 是旧接口）。需要对照时用
  `git show tauri:src/...`；不要把旧代码合回 `main`。
- **进度与计划在 `app/PLAN.md`**，接手先读它。

## 协作分工

- 代码改动一律派 pi（`pi --provider mmz --model deepseek-v4.1-flash --thinking high`），Hermes 只做规格、审 diff、独立复验、commit+push。Hermes 不得直接改代码（2026-09-11 用户令，此前三次自改 CSS 均引发回归）。
- pi 不 commit 不 push；Hermes 审查后统一提交。
- 排障时用户报"按钮没反应"先确认哪个窗口（主窗/mini）、哪个界面（player bar / videoInfo 行）；headless 测试通过 ≠ 用户实机正常，注意平台差异。
- 用户无法本地跑 Hermes 端验证，验证靠截图 + 代码推导；验证通过即可 push（用户授权）。

## Git / 发版

- 双远端：origin (GitHub vst93/bili-fm) + gitee。**gitee 不用管版本代码对齐**（用户明确），留给 sync_gitee workflow（手动触发）。
- 原生版发版走 `release-mygo.yml`（推 `mygo-v*` tag 或 `gh workflow run release-mygo.yml -f version=...`）；稳定版会自动附带 Tauri 迁移包，见 `MIGRATION.md`。
- Microsoft Store 包走 `release-store.yml`（只构建；Partner Center 手动提交）。
- 更新签名私钥只在 GitHub secret `MYGO_UPDATER_PRIVATE_KEY`；公钥在 `app/mygo.json`。**不要重新 keygen**。
- Release notes 惯例：更新内容明细 +「下载安装」表格（按平台列文件）+ xattr 提示 + Gitee 镜像说明。

## 平台坑（已踩实）

- **三平台字体已统一**（2026-10，`app/internal/view/font.go` 的 `fontStack`）：
  拉丁用内置 Inter 子集（SIL OFL，`app/internal/view/fonts/`，注册在子包
  `fonts` 的 `init` 里 —— 必须早于 view 的包级变量初始化，那些度量常量在
  var 阶段就算好了；写进 view 自己的 init 会晚一步、冻住系统字体度量）。
  中文按 PingFang SC → Microsoft YaHei UI → Noto Sans CJK SC 回退（macOS 的
  PingFang 是基准）。三条硬规矩：
  1. 量宽 / 自绘成型一律用 `fontOf(size, weight)`，别再写裸 `ui.Font{Size: n}`
     （不带 Family 会悄悄落回系统字体，量出来的和画出来的不是同一个字体）；
  2. 中文行盒 ≠ 拉丁行盒（14px：中文 22、Inter 18）。固定高度容器里放中文
     （桌面字幕窗、多行标题逐行落点）用 `cjkLineBox` / `cjkTextLineBox`，
     按拉丁度量算会裁字；
  3. 改主题字体后，无头测试的 tester 要像生产一样 `c.SetTheme(a.Theme.uiTheme())`，
     否则渲染用系统字体、期望值用 Inter 度量，测试会假红；
  4. 同一行里混排拉丁与中文（标题栏品牌/设置、选集胶囊）要给**共用行盒**：
     `textLineBoxFor(s, size)` 量每段文字，取 `max(自然行盒)` 当盒高、各自补
     半个差值，否则盒顶会差 1.5px。
- **桌面字幕窗必须是 Panel**（`app/lyrics.go`）：只有面板窗保证「压在所有窗口
  之上、跨 Space / 虚拟桌面、全屏应用也压得住」。普通窗口的 `AlwaysOnTop` 各
  平台都只是尽力：macOS 只到 floating level（切 Space 就没了）、Wayland 上
  `keep_above` 是空操作、Windows 上非 topmost 窗口随便盖。副作用：Wayland 上
  有 gtk-layer-shell 的合成器（Sway/Hyprland/KDE/COSMIC）里它是 overlay 层
  surface，`gtk_window_begin_move_drag` 不生效 —— 该环境下拖不动窗口（位置仍
  由 KV 记忆）；GNOME 没有 layer-shell，仍是普通窗口、照常可拖但压不住别人。
- **Windows 桌面字幕的「边框/阴影感」有两个独立来源**，只关一个不够：
  1. **内容层**：字幕面板铺满整个窗口，给它挂外投影 `Shadow(...)` 时，被窗口
     裁掉的那一半会落在窗口内侧，四边各出现一圈暗边。面板一律不画外投影；
  2. **DWM**：Win11 给每个顶层窗口画 1px 边框（`DWMWA_BORDER_COLOR`），mygo 又
     对 Panel 请求了圆角偏好，于是 DWM 按圆角裁剪窗口并沿它描边 —— 与内容的
     14px 圆角不重合。`app/lyrics_windows.go` 用 `NativeHandle()` 直接调
     `DwmSetWindowAttribute`：边框 `DWMWA_COLOR_NONE`(0xFFFFFFFE，**不是 0**)、
     圆角 `DoNotRound`。窗口级 `DisableShadow` 只关掉 mygo 自己开的那层投影。
  系统投影由 `syncLyricsWindowShadow` 按 `LyricsBgOpacity > 0` 实时开关。

- **发布产物命名**：mygo 0.7.0 起磁盘镜像与 Windows 安装器**按 `slug` 命名**
  （`bili-fm-setup-<ver>-<arch>.exe`），0.6.x 是 `bili-FM Setup <ver> <arch>.exe`。
  `release-mygo.yml` 收集时要两代都匹配，且**找不到就 exit 1** —— 静默漏传会
  连带 store / Tauri 迁移 job 硬失败。可执行文件仍按 `name`（`bili-FM.exe`）。
  `mygo.json` 里的 `slug` 已显式钉成 `bili-fm`，别删。
- **Linux Wayland 无边框窗**：0.7.0 起框架给 Frameless 主窗加 GTK CSD
  （投影 + 描边，mygo #727）。透明窗（桌面字幕）、panel、X11 不受影响。
- **B 站音频编码不统一（HE-AAC）**：360P 合流（`platform=html5` 的 durl）在
  部分稿件里是 HE-AAC（`mp4a.40.5`，ASC AOT 5 / SBR），纯 Go 的 go-aac 只做
  AAC-LC，起播必报 `ErrUnsupportedSBR`（别试「当 LC 解」：SBR 在 fill element
  里，库会主动拒绝）。同一集 DASH 通常还有 AAC-LC 音轨（30232/30280，
  `mp4a.40.2`）。`media.ErrHEAAC` → `main.startCurrent` 静默换
  `GetDashAudioByCid` 重试，详见 PLAN 的「HE-AAC 稿件」一节。
- **DASH 音轨是 fMP4，且带 sidx**：`internal/media/fmp4.go` 直接读
  ftyp/moov/sidx，按 sidx 的分片按需拉 moof/mdat（起播只下前几十 KB），
  **不要**在新代码里对 DASH 音轨调 `m4a.NewReader` —— 它会扫完整条音轨的
  moof，1 小时约 75MB，慢网就是「一直起播中 / 解析失败」（2026-11-02 的
  bug）。只有无 sidx 的流才退回 go-m4a；`pipeline.fragmented` 决定 seek 是否
  原地，B 站 DASH 的 ftyp brand 常是 `isom`，只看 brand 会误判成普通 MP4。

- **CSP 已不存在**（原生版没有 webview 安全策略），旧 Tauri 的 CSP/WebView2 坑只作历史参考。
- **SponsorBlock（bsbsb.top）**：免费无 key，`GET /api/skipSegments?videoID=BV..&cid=..`。会话缓存只能存真实服务端结论，abort/超时/网络失败不得写入。
- **mini-mode**：state 是唯一事实源，`Act.SetMini` 是唯一写入口；布局/命中测试都要区分主窗与 mini。
- 原生 UI 画不了 `backdrop-filter`：玻璃用「半透明填充 + 1px 亮边 + 阴影」近似，窗口材质用 mygo `Vibrancy`。

## 硬性约束（每份 spec 都带）

- 禁止启动应用、禁止 GUI 自动化（研究靠读代码 + 无头 `-shot` 截图）。
- **升级依赖时 `GOPROXY=off` 不够**：新版本会带来缓存里没有的新依赖，`go mod tidy`
  会直接失败；给那一条命令临时加代理（如 `GOPROXY=https://proxy.golang.org,direct
  go mod tidy`），**不要全局 export** —— pi 的模型请求走本地网关，全局代理会把它掐死。
- **外观偏好落盘的是档位名**（`light` / `dark` / `auto` / `system`），**永远不落解析后的
  深浅**：落盘 light/dark 等于把「跟随系统」（或按时段）冻结成那一刻的值，重启后系统
  改了界面不再跟（`auto` 就是这么定的，`system` 同一条规矩）。
- **「跟随系统」只读不写**：只用 `mygo.Theme.IsDark()` 读值 + `mygo.Theme.OnUpdated`
  订阅变化，**不调 `SetSource`** —— 那会把 `IsDark()` 变成「本应用自己的选择」，
  「跟随系统」名存实亡。
- **输入区域 / 穿透这类平台实现替换必须保留回退**：新 API 不可用时（库缺失、窗口
  未 realize、后端没实现）要退回旧实现（如 `SetInputRegion` → 整窗 `SetIgnoreMouseEvents`
  + 指针轮询），用纯函数选路（`lyricsClickThroughRouteFor`）把「走哪条」做成可无头断言的两态。
- 不新增依赖需克制；验证 = 仓库根的 **`./check.sh`**（vet + 全包测试 +
  linux/windows/darwin × amd64/arm64 六平台编译，与 CI 门禁同口径；`./check.sh fast`
  只跑 vet+test）。改动 `internal/view` 另用 `-shot` 截图对照。
- `internal/view` 的像素测试以 **Noto Sans CJK SC** 为参考中文字体（见 font.go
  的 fontStack）：缺字会退成豆腐块，几十条行盒/墨迹/量宽断言集体假红。
  `build-check.yml` 因此先装 `fonts-noto-cjk` 再跑测试（ubuntu-26.04 不自带）；
  本机缺这套字体时不要相信那些红。时间/日期格式化的测试**必须自己钉时区**
  （CI 的 runner 是 UTC，本机是 CST），别依赖 `time.Local`。

## 用户裁决记录

- 永久否决：关窗行为选项、主题跟随系统、歌单导入导出。
- SponsorBlock 默认关，mini 模式不显示跳过入口（后台跳过仍生效）。
- 更新记录：`.pending-bugs.md`（每轮 commit 后追加一行）。

## 进度条对齐（2026-10-15）

- 原版 `tauri:src/styles/globals.css`（3067-3277 区间）/ mygo `app/internal/view/rangeslider.go` + `app/internal/view/playerbar.go` 进度条区域。
- 修复 3 项差异：① 禁用态 opacity 从 0.5 对齐到 0.42（`disabledDim` 抵消框架减半）；② 滑块 scale 从瞬时改为 100ms ease 过渡（`AnimateTo`）；③ 滑块高光 alpha 亮色 0.86→0.98、深色 0.78→0.90。
- 已知未对齐：Seek bubble 在触摸设备（`@media (hover:none), (pointer:coarse)`）原版 `display:none`，mygo 无法检测指针类型。
- volume thumb 圆心 1px 偏移（原版 `margin-top:-5px`）在 mygo 中已修正为居中，不回退。

## 保留式组件岛（2026-12-21 起）

主窗外壳已从「整窗每帧重建桥」改成 1.0 保留式组件岛：
`internal/view/shell10.go` 建保留根与各岛（背景 / 标题栏 / 主区 / 播放栏 /
抽屉 / 弹窗 / toast / 迷你窗），`internal/view/islands.go` 是驱动与运行时，
`internal/view/islandkeys.go` 是各岛的 key 快照 hash。**新增 / 修改视图状态时，
凡是岛内构建体读到的 App 字段，都必须进对应岛的 key**（无头测试不再每帧重建
兜底，漏字段会表现为「改了状态界面不动」）；纯点击回调 / 重建期写入的输出
字段除外。悬停 / 按下 / 指针翻转按元素所在岛走本地版本号（`noteInteractionIsland`
/ `notePointerIsland`），不触发全局 rev；滚轮 / 输入 / `Update` 走全局 rev，
只有 key 变了的岛重建。各岛均已收紧为细粒度 key：抽屉拆成外壳岛（遮罩/面板/表头）与内嵌正文岛（列表/可见内容/滚动/跟随播放/对应 tab），滚动与卡片悬停只重建正文；迷你窗按当前曲目/播放设置/布局/弹层与滑块状态。不再有走全局 rev 的岛；卡片网格 / 选集 / 播放列表抽屉的滚动锁、封面预取窗口与到底翻页、评论列表的锚点与到底翻页由布局后的 `observeDrawerScroll`（评论走 `observeRepliesScroll`）观察（滚动不重建正文，虚拟列表自己滚，锁翻转/需下一帧时只请一帧不重建）。
框架侧依赖 `v1.0.0-beta.15-bili.2` 的保留式视图补丁：`ui.FocusEpoch()`（焦点
变化进岛 key）与 `wheelContainerKeyed` 等带 key 容器布局后再落位，以及 nodeExt
回收、跨重建悬停/滚动条/文本输入身份保持等；beta.15 的 Linux 无 hinting 文字度量
另见 `.pending-bugs.md` 2026-12-23 升级节。测试里
换桩全局绘制函数后要 `a.shellForceRebuild()` 再 `tt.Frame()`，保留式视图
不会无缘无故重建。

## mygo 1.0 特性落地（2026-12-22 起）

- **系统播报**：`App.Announce(text)`（`bridge10.go`）把文字投到主窗 Context 的
  `ui.Context.Announce`，可从任意 goroutine 调（无窗口上下文时静默）；起播成功后
  `main.go` 播报「正在播放：<标题>」。Toast 自带播报，不用重复调。
- **后台播放防节流**：控制器 `bgRun` 持有 `mygo.Power.KeepRunning("后台播放音频")`
  （`setBackgroundRun` / `syncBackgroundRun`，测试可换 `powerKeepRunning`）。
  主窗不可见、音频在播、无视频窗时持有；显示窗口 / 暂停 / 开视频窗 / 退出时
  释放。进度心跳、`togglePlay` 起播收尾与视频窗开合都会对齐一次。回归
  `TestBackgroundKeepRunningLifetime`。
- **视频播放防息屏**：控制器 `videoAwake` 持有 `mygo.Power.KeepAwake("播放视频",
  true)`（`setVideoAwake`，经 `powerKeepAwake` 可在测试换桩）。`videoOpened`
  申请；`applyVideoState` 在暂停 / 出错时释放、恢复播放时重新申请；
  `applyVideoClose` / `closeVideo` / `quit` 兜底释放。无窗口（`Win == nil`）不调用。
- **悬停优先用引擎状态 `s.Hover(...)`**：只改底色的悬停（重试按钮、字幕行、
  「查看更多回复」、外观关闭键、桌面字幕设置键 / 色块、选集添加键）直接写进
  `Style`，不再 `elHovered` + 岛重建；`elHovered` 只留给需要和其它状态 / 动画
  组合的复杂场景（卡片迟滞、custom paint）。改悬停后 `TestFind` 语义别顺手加
  `RowLabel` 到会被测试当元素的文本上（行标签会抢 `Find` 命中）。
- **工作预算断言**：保留式优化的回归测试用 `tt.Stats()`（例如进度心跳后
  `Made` 不增长）和 `shellTestBuilds()` 一起钉住。
- **抽屉卡片悬停（整岛重建消除）**：`cardHoverSigs` 每卡持久静默信号；
  `refreshCardHoverIntent` / `cardHovered` 只切信号不 bump 正文岛，卡片材质由
  `Dynamic` + `Watch` 更新 kAnim/k 插值、持久 Pose 提升/按压缩放与页脚洗色；
  光晕层 `cardGlowLayer` 改读 hover/pressed 信号重绘，指针跟踪改
  `attachPointerPassive`（不上报 `notifyPointerChanged`）；迟滞几何/滚动冻结
  语义不变。处理前：旧回归 `TestCardHoverRebuildsDrawerOnlyOnEnterLeave` 明确
  断言卡进入/离开各重建正文岛 1 次（往返 2 次）；处理后：
  `TestCardHoverDoesNotRebuildDrawer` 与 `TestCardHoverDoesNotRebuildBody`
  断言进入/卡内移动/离开均为 0（降幅 100%），
  `TestDrawerCardHoverTransition`、`TestCardGlow*`、`TestScrollHoldFreezesCardHover`
  等视觉/动画回归通过。
- **抽屉卡片按下态**：`renderCard` 按下改 `softPressed` 信号 + `Dynamic` 整组
  按下材质/在播态/悬停插值 + 持久 Pose 动画；`cardSurface` 的按下径向光晕
  改读信号重绘。卡片光晕指针跟踪改 `attachPointerPassive`（不挂 `OnPress`），
  避免按下/松开经 `notifyPointerChanged` 重建正文岛（歌词拖动仍用原
  `attachPointer`）。回归 `TestCardPressDoesNotRebuildBody`；`TestCardPressRendered`
  等既有像素/材质回归通过。
- **task-1 列表常驻化评估（未落地，排除）**：复核发现当前保留式岛内
  `ui.List` 已跨帧常驻（静止/滚动帧不重建正文岛，见
  `TestCardHoverRebuildsDrawerOnlyOnEnterLeave` / `wheelglide_test`），前提
  「每帧重建 List」不成立；2.0 迁移桥的 `ReparentTo` 明确禁止跨 `Show`/
  `Dynamic`/`For` 边界移动，且 List 等自排容器只能整体移动，无法把列表从旧
  正文岛复挂到新岛；把 EndReached/FollowEnd/Reorder 改用内置 API 不能带来
  ≥50% 可测收益且会改变现有滚动锁/闩锁/拖拽交互。稳态抽屉滚帧基准
  `BenchmarkDrawerFrameAllocs`：303µs/op、23.2KB/op、170 allocs/op。
  按目标约束记录为硬性排除项，不落地。
- **计时测试稳健性**：`TestPlayerRimPathConicCost` 改为三种画法 7 轮交错
  取最小值，降低 `go test ./...` 包并行负载下的调度/GC 抖动（连续 3 次单独
  通过，`./check.sh` 全绿）。
- **播放列表行**：`playlistRow` 悬停/按下/拖动状态改静默信号 + `Dynamic`；
  悬停目标用 `ctx.After(1ms)` 在下一帧启动以保持既有 160ms 首帧时序；删除键淡入
  与按压缩放改用持久动画目标。回归 `TestPlaylistRowHoverDoesNotRebuildBody`
  与既有 `TestPlaylistRowHoverTransition` / `TestPlaylistDeleteFadesIn` /
  `TestPlaylistRowDimsWhileDragging` 全过。
- **登录关闭键**：静默 hover/press + `Dynamic` 三态底色/描边/阴影 + 持久按压缩放；
  回归 `TestLoginCloseHoverDoesNotRebuildModal`（模态岛构建增量 0）。
- **首页 top-tool 族**：`topToolSignals` 静默 hover/press；搜索提交与分区入口的
  底色/透明度/图标色用 `Watch` 更新持久动画目标，`topToolPose` 用持久 Pose
  动画，`topToolLighting` 的高光/聚光/内压阴影动态绘制。回归
  `TestTopToolsHoverDoesNotRebuildSearchIsland`（搜索岛构建增量 0）。
- **内容操作 nav 族**：点赞/投币/收藏 statButton、contentIconButton、顺着听、
  工具条 iconButton 改静默信号 + `navIconBgUpdate`/动态高光内压（`navLiveShadowAttr`）；
  `navIconPose` 改持久 Pose 动画目标（保留既有位移/禁用回归）。
- **合作 UP 主选择键 / UP 头像**：选择键底色/透明度/高光/墨色静默化；头像阴影
  `Dynamic` + 缩放持久动画目标。回归 `TestHomeInfoHoverDoesNotRebuildIsland`
  （信息岛悬停构建增量 0）。
- **标题栏 hover-to-reveal**：主窗 `titleBar` 与迷你窗标题栏用 `softHover`
  + `titleBarRevealLayer` / `Watch` 更新 `tb-edge`、`tb-wash`、`tb-brand`、
  `tb-child`、`tb-wc` 的持久 opacity 目标；回归
  `TestTitleBarRevealHoverDoesNotRebuildIslands`（标题栏/迷你岛构建增量 0）。
- **标题栏按钮族**：`titleBarSignals` 统一静默 hover/press；`titleBarBtnHighlight`
  改为信号驱动 `::after` 淡入/置顶内高光，`titleBarBtnHighlightFadeLive` /
  `titleBarBtnFadeLive` 可在 reduceMotion 下 Jump；新增 `titleBarBtnLightLive`
  动态重绘聚光、`pressScale` 改引擎 `Pressed` + Pose 过渡。覆盖设置键、迷你入口、
  隐身开关、主窗/迷你窗窗口控制键、迷你窗置顶/还原键。回归
  `TestTitleBarButtonsHoverDoesNotRebuildIslands`（主窗标题栏岛/迷你岛构建增量 0）。
- **播放栏共享控件族**：主窗/视频窗 `playerToolSurface`、`playerPlaySurface`
  改接收静默 hover/press 信号，`Dynamic` 按当前状态输出底色/描边/阴影，`Watch`
  更新 140ms 墨色/底色动画目标；`playerPressPose` 改引擎 `Pressed` + Pose
  过渡；`playerRimLive` 用 `Draw` + `Effect` 跟随悬停光泽；迷你窗播放/下一集/
  音量、倍速弹层档位、深色静音键同步去 `elHovered/elPressed`。回归
  `TestPlayerControlsHoverDoesNotRebuildIslands`、
  `TestMiniControlsHoverDoesNotRebuildMini`（悬停构建增量 0，原每次悬停重建 1 次）。
- **抽屉 Tab / 收藏夹 Tab 文字色**：`tab/folderTab` 复用 `headerTab` 同一
  静默 hover 信号，`Watch` 更新 `tab-ink` 动画目标；回归
  `TestDrawerTabHoverDoesNotRebuildDrawer`（悬停抽屉 chrome/body 岛增量 0）。
- **稍后再看移除键**：悬停底色/图标用 `Dynamic` 跟随静默信号，缩放交引擎
  `Hover` + Pose 过渡；`TestWatchLaterRemoveHoverDoesNotRebuildBody` 验证卡片
  已悬停后移到移除键不再新增正文岛重建（增量 0）。
- **主区封面岛**：封面/唱片阴影用 `softHover` + `coverShadowUpdate` 更新持久
  动画目标，`coverToggle`/`appearanceButton` 底色 `Watch` 更新、图标 `Dynamic`，
  右下开关组显隐随 shell 悬停信号更新 opacity 目标；回归
  `TestCoverHoverDoesNotRebuildCoverIsland`（`islandHomeCover` 构建增量 0）。
- **表头动作键/Tab 族**：`headerStateSignals` 用 `softHover` + `softPressed`
  静默信号，`headerPaintInto` 的 `Watch` 只更新颜色/投影/按压缩放持久动画目标。
  回归 `TestHeaderActionHoverDoesNotRebuildDrawer`（悬停抽屉岛构建增量 0；
  改造前每次悬停重建 1 次 -> 降幅 100%）。
- **弹幕分组悬停**：`danmakuGroupRow` 用 `softHover` 驱动分隔线/胶囊底色与描边
  动画目标，胶囊内影/投影用 `Dynamic` 当帧跟随；回归
  `TestDanmakuGroupHoverDoesNotRebuildBody`（悬停正文岛构建增量 0）。
- **收藏夹滚动键悬停**：材质走表头族静默信号，图标墨色用 `Dynamic` 跟随
  静默 hover；回归 `TestCollectScrollHoverDoesNotRebuildDrawer`（抽屉 chrome/
  body 岛构建增量 0）。
- **选集搜索框悬停不重建正文**：`partsHeader` 搜索框用 `softHover` + `Watch`
  更新 `partSearchFadeLive` / `partSearchShadowLive` / `partSearchRimLive` /
  `partSearchIconLive` 的持久动画目标（深色走引擎 `Hover`/`Pressed`）；聚焦
  仍走 `partSearchFocus` 进 key 重建。回归
  `TestPartsSearchHoverDoesNotRebuildBody`（悬停时正文岛构建数 0 增量）。
- **设置菜单 / 视频设置面板 / 播放列表小键悬挂**：`settingsItemStateAttrs(t)`
  统一设置菜单条目与开关行的 `Hover` / `Pressed` + 100ms Pose（.97 缩放）；
  视频设置开关行与档位按钮、播放列表删除键改用 `Hover`/`Pressed` 底色。
- **评论卡片 softHover key 按评论唯一**（用户+发送时间+内容），避免多行共用
  同一悬停信号。
- **评论卡片悬停不重建正文**：`App.softHover(el,key)`（'q' 类静默信号，不
  `notifyInteractionChanged`）+ `ui.Watch` 更新 `drawerFadeColorLive` 的持久
  颜色目标，阴影用 `style.Dynamic` 跟随；减少动态效果时退回 `style.Hover`。
  回归仍走 `TestReplyRowTransitionWired`。
- **其余通用悬停/手感转换**：章节行悬停改 `s.Hover`；通用 `pressPoseScale`
  改引擎 `Hover` / `Pressed` + `ui.Animate(120ms Pose)`（Hover 上浮 1px、Pressed
  完整 Pose 覆盖缩放 .94）；对话框内 `dialogLink` 改 `Hover`/`FocusVisible`
  状态（文字色继承父元素）。均不再走 elHovered/elPressed 重建。
- **合作 UP 主 / 播放列表选择器条目**：`collabItemChrome(t)` 统一提供引擎
  `Hover` / `Pressed` / `ui.Animate(Pose)` 样式（悬停玻璃底+内高光、按下
  GlassActive+内压阴影+.98 收缩）；条目 `Group()`，文字用 `GroupHover` 转蓝。
  合作 UP 主条目、播放列表选择器行与「新建列表」共用，不再 `elHovered` /
  `elPressed` 重建弹层所在岛。
- **字幕窗 / 对话框按钮悬停清理**：字幕窗关闭键与设置键、模态框主/次按钮、
  导入导出弹窗主/次按钮都改引擎 `Hover`/`Pressed` 状态（弹窗次按钮文字用
  `Group()` + `GroupHover` 跟悬停墨色），悬停不再重建对应岛。
- **其余悬停清理**：合集胶囊 `seriesChip`、清晰度菜单档位、导入导出弹窗的
  tab / 拖放区 / 复选行 / 小按钮、播放列表选择器重命名 / 删除键都改用
  `s.Hover` / `s.Pressed`，悬停不再重建对应岛。
- **迷你窗进度条拖动不重建迷你岛**：`miniProgress` 同样挂 `OnChange` 写
  `a.SeekValue`、`OnPress` 唤醒、Draw 动态读 `sb.held/changed/sig`、Effect
  重绘；`miniKey` 在 `sliderHeldKey("seek-mini")` 期间跳过 SeekValue /
  SeekStableAt / wasHeld / 该滑杆状态。回归
  `TestMiniProgressDragDoesNotRebuildMiniIsland`。
- **搜索抽屉标题绑定 querySig**：抽屉表头标题改成 `ui.Text(func() string { _ =
  querySig.Get(); return searchDrawerTitle(a.Query) })`，`drawerChromeKey` /
  `drawerKey` 不再哈希 `Query`；搜索框 `OnChange` 只在空/非空翻转时
  `requestRebuild()`。打开搜索抽屉时改关键词不再重建外壳/正文。回归
  `TestSearchDrawerTitleReactiveWithoutRebuild`。
- **滑块悬停只重绘**：`sliderBridge` 新增持久 `hover` 信号（`OnHover` 写入），
  进度 / 音量 / 迷你滑杆的 Draw 与 `Effect` 直接读它；`seekBubble` 的淡入淡出
  改由 `ui.Watch(hover.Get() && dur>0)` 驱动，标签常驻动态跟随指针。`mixSlider`
  不再把 `px` / `ptr` 混进岛 key（否则指针移动逐次换 key）；滑杆悬停与指针移动
  不再重建设置岛 / 时间线岛 / 迷你岛。回归
  `TestProgressDragDoesNotRebuildTimelineIsland`（含悬停断言）。
- **进度条拖动不重建时间线岛**：`playerTimeline` 的滑杆挂 `OnChange` 立即
  把用户值写进绑定 `*b.Value`（主窗即 `App.SeekValue`），并按 / 松手经
  `OnPress` Post 一次唤醒；`ui.Effect(sb.sig/held → Repaint)`，Draw 里动态读
  `sb.held/changed/sig` 算填充比例。`playerTimelineKey` 在
  `sliderHeldKey("timeline:<&a.SeekValue>")` 期间不哈希 SeekValue / wasHeld /
  SeekStableAt / 滑杆状态（只留 Dur / SeekBusy / 章节 / 跳段），按下 / 松手
  各因 `dragSeek` 翻面重建（按下同时获得焦点时最多两次）。回归
  `TestProgressDragDoesNotRebuildTimelineIsland`。
- **音量拖动不重建设置岛**：主窗 / 迷你 / 视频共用的音量滑杆挂 `OnChange`
  立即写回 `PlayerSettings`（迷你窗另调 `Act.SetVolume`），并加
  `ui.Effect(sb.sig.Get(); sb.held.Get(); sl.Repaint())` 与 Draw 里读 `sb.held.Peek()`；
  `playerSettingsKey` / `miniKey` 在 `volumeDragHeld()` 为真时改用
  `hashSettingsNoVolume` 且不哈希音量滑杆，按住 / 松开各因 `dragVol` 翻面重建
  一次，值变化不再重建整个设置岛。回归 `TestVolumeDragDoesNotRebuildSettingsIsland`。
- **搜索药丸 / 头像悬停走引擎状态**：药丸两态投影用 `style.Hover(s.Shadow(...))`
  （`applyShadowsHover`），头像蓝调投影用 `s.Hover`、上浮用
  `ui.Animate(&ui.Transition{Pose:true}) + s.Hover(s.Y(-1))`：悬停只重绘 / 推过渡
  轨道，不重建搜索岛。回归 `TestAvatarHoverDoesNotRebuildSearchIsland`。
- **主搜索框打字不重建岛**：`searchField` 的 `TextInputBase(a.querySig)` 挂
  `OnChange`，用户输入只把值写回 `a.Query` / `queryBound`；`homeSearchKey`
  不再哈希输入值，只在应用侧外部写 `a.Query`（与 `querySig`/`queryBound` 不
  一致）时换 key，`homeInfoKey` 只按关键词空/非空（工具条「搜索结果」入口
  禁用态）。只有空/非空翻转或搜索抽屉开着时才 `requestRebuild()`。回归
  `TestHomeSearchTypingDoesNotRebuildIslands`。

## mygo 1.0 组件化 / 迁移桥约定（2026-12 沉淀）

1.0 是保留式信号引擎；本应用状态仍大量存在 `App` 的普通字段里，所以主窗 /
视频窗 / 字幕窗通过 `internal/view/bridge10.go` 的每帧重建桥兼容 0.11 的
「改字段 → 下一帧可见」语义。组件化优化的目标不是一次重写全部业务状态，而是
把**高频动画 / 指示器 / 弹窗**从整树重建改成 1.0 的局部更新，并把这条边界
固定下来：

- **持久动画值挂在 `App` 上**：`anims` / `animsColor`（body 里读值的动画，
  会进 `needFrames`）、`elAnims` / `elAnimsColor`（带元素 Key 的颜色/数值）、
  `elPoses`（`animatePose` 的缩放/位移，用 `style.Dynamic` 跟随，不进
  `needFrames`）。**绝不在 body 里每帧 `ui.NewAnimated`**——那会每帧从当前
  目标重启动画（唱片曾因此一格一格跳）。
- **只改绘制值的动画走 paint-only**：用 `ui.LivePose(ui.AnimatedPose{…})`、
  `ui.LiveOpacity(anim 或 func() float32)`、`style.Dynamic(func() style.Attr)`、
  `style.ScaleY(func() float32)`，或 `Draw(Peek)` + `ui.Effect(phase.Get;
  el.Repaint())`。它们不进 `needFrames`，框架的 `ui.FrameBuildWork()` 也不
  把它们算作重建理由——中间帧只重绘，不重建整棵树。稳态要撤掉恒等变换
  （`style.Dynamic` 返回 `style.Of()`），否则圆角裁剪会升级成 GPU 遮罩。
- **循环动画（转圈 / 骨架屏 / 均衡器）不再触发整窗重建**：`loop()` 返回
  App 级循环值，消费者用 Live/Dynamic/Effect+Repaint；`needFrames` 不因存在
  loop 而返回 true；不再使用的 loop 由 `scheduleLoopSweep` 在帧后停掉。
- **body 里读值的动画必须能被 `needFrames` 看见**：新增动画值如果是在 body
  里读成普通 float/color 再拼 style，必须存进 `anims` / `elAnims` 等被
  `needFrames` 检查的 map，否则真实窗口（owner.Win != nil）会在第一帧后停住
  不更新（无头测试 owner.Win == nil 每帧重建，测不出来）。用 dummy
  `owner.Win = &mygo.Window{}` 的测试验证「paint-only 动画期间 builds 不涨」。
- **共用 App 的多窗口**：主窗与桌面字幕窗共用同一个 `*view.App`，上下文记在
  `App.contexts`；`App.Update(fn)` 只在第一个（主窗）上下文跑 `fn`，其余
  窗口只 `Post(func(){})` 唤醒，别再用单个 `mainContext`。
- **输入/交互桥**：悬停/按下信号按调用点 key + 元素 `Key`（`AnimKey`）缓存，
  事件处理器闭包按 key 复用；元素重建时由 fork 的 rebuildCompat 按 Key/Label
  接回按压（松手清除，拖出元素外保持捕获）。
- **无障碍**：每帧重建的节点靠 `AccessNode.Match`（父 Match + role +
  Key/Label + 同身份兄弟序号）稳定身份，Linux 端按 Match 复用 GtkAccessible。
  另外 GTK 4.24 会把任何 `RoleTabList` 当成 GtkNotebook 的 tab list 并刷
  `gtk_widget_get_parent` critical，所以抽屉 / 收藏夹 / 导入导出的 tab 排走
  `tabListRole()`：Linux 返回带 Label 的 `RoleGroup`（FocusGroup / RoleTab 选中
  态不变），其余平台保持 `RoleTabList`。
- **播放器弹层不要在 `ui.AttachTo` 前先建占位元素**：`playerSpeedPopover`
  曾先 `ui.Row()` 再在 layer 回调里换成 `p.Style(...)`，那个空 Row 仍留在设置
  岛的 flex 子节点里，会多算一个 8px gap，打开倍速弹层时把进度条挤短 8px。
- **视频窗**：控件条收起（alpha==0）播放中不重建；控件可见时才续帧更新进度；
  弹幕/全屏淡入/点击仲裁/seek 用 `framePending` 或 `Context.After` 定时唤醒。
- **指针移动**：裸 `PointerMove` 不增加 `WakeEpoch`；需要重建的指针逻辑
  （悬停信号翻转、滑块指针位置、视频窗指针移动）调用 `App.requestRebuild()`
  （`localWake`，`OnFrameIdle` 一起比较）。卡片光晕等跟随指针的绘制用
  `Draw(Peek)` + `Effect(Repaint)`，不要靠整窗重建。
- **主窗播放进度心跳已信号化**（`progresslive.go`）：引擎 `OnProgress`（500ms）
  只推进一个**版本信号** `progress.tick`，播放栏两枚时间文本（`numericTextLive`）
  与进度条填充 / 缓冲（`Draw` 里读 `liveFrac/liveBuffered`）订阅它自己局部重绘；
  唱片目标角改由 `Shell` 注册的 `Watch` 在版本信号变化时推一步（`stepDisc`）。
  投递走 `runOnUI(..., liveOnly)` → `App.UpdateLive`（`mygo.RunOnMain`，**不**
  推 `WakeEpoch`，否则逐帧重建桥会整窗重建）。仍会整窗重建的只有两类：
  播放态 / 忙态 / 时长 / Waiting 变了，或弹幕 / 章节 / 字幕抽屉正按播放位置
  高亮（`App.ProgressNeedsRebuild`）。实测一次心跳 2.07ms / 1.06MB / 2102 allocs
  → 115µs / 1.1KB / 32 allocs（`BenchmarkProgressHeartbeat` vs
  `BenchmarkFullRebuildFrame`）。**注意**：心跳里所有会改变视图的写入都必须放进
  `ProgressTick` 的闭包（它前后比较这些字段），否则该重建时不会重建。
- **全局快捷键每窗口只注册一次**（`Shell()` 里、每帧重建体之外）：`ui.Shortcut`
  每挂一次都要新建 shortcut + 清理闭包（实测 ~300 allocs/帧，抽屉滚动时全在
  热点上）。回调捕获 `*App`、读调用时的字段，不需要随重建重挂；`MiniShell` 共用
  同一组（别在 `shellBody`/`MiniShell` 里再调 `a.shortcuts`）。
- **布局阶段也要拿到本帧 App**：虚拟列表的行在 layout 里构建，`bridgeApp`
  那时已清空；`PerFrameBodyOwner` 把 `frameAppActive` 保留到帧末
  （`ui.AfterFrame` 清掉），`app10()` 在布局阶段返回它。行里的
  `attachPointer` / `animatePose` / `elHovered` 才落在真实 App 上
  （否则悬停/动画信号推不动真实窗口的重建循环）。`pointerPos.over` 初值
  为 false：真窗口停帧时首次进入必须真的翻转才会 `requestRebuild`。
- **弹层间距用 `Placement.Offset`**：1.0 的 `AttachTo` 面板不吃 `Margin`。
- **弹层入场不要用 `style.Enter`**：每帧重建的视图每帧重新入场，停在起点
  （opacity 0，弹层永远看不见）。入场用持久 `ui.Animated`（`elPoseAnim`）+
  `LiveOpacity`/`style.Dynamic`；「点外关闭」要跳过刚打开的那一帧
  （`justOpened`）。
- **虚拟列表滚动条**：`scrollBar` 调完 `xe.onScroll` 要立即 `tracks.wrote(id)`，
  否则每帧重建会把列表按旧 `ScrollState` 重造（拖动/点轨道都不生效）。
- **文本输入框跨重建**：框架按 value 信号继承 `textEdit` 的插入点/选区/
  undo/组字（`engine.textEditors`），并复用同一个 `clientEditor` 身份
  （`TextInputState.Client` 跨重建不变；平台发现 client 变了会丢弃输入法组字，
  中文 IME 会组不起来），不要自己重建输入状态。
- **滚动条拖动跨重建**（mygo `bili.14-bili.4`）：`barDrag` 按容器 Key 认回
  重建出来的新节点；新增滚动容器要有 Key。
- **悬停离开跨重建**（2026-12-17，mygo `bili.14-bili.3`）：每帧重建的视图里，
  悬停元素每帧被退休；框架的 `retire`/`moveHover` 现在按元素 Key/Label 跨重建
  认领悬停（`hoverOrphan`），新树里没有同名元素时补 `onHover(false)`。
  **约束**：用 `elHovered` 的元素必须有 Key（`App.hovered()` 会给没有 Key 的
  元素挂上调用点的 key 作为 Key）；匿名（无 Key 无 Label）元素的悬停离开不会
  送达。卡片悬停走 `App.cardBounds`（`ui.AfterFrame` 布局后快照，`Shell()`
  里 `watchCardBounds` 注册一次）+ `cardHoverIntent` 底边迟滞。
  回归：`TestHoverRebuiltLeaves`、`TestHoverClearsWhenDrawerCoversButton`、
  `TestCardHoverClearsAfterPointerLeaves`。
- **滚动 / 虚拟列表布局**（2026-12-17 解决）：滚轮滑行期间不再要求每帧重建的
  视图重建（mygo `bili.14-bili.2`：`FrameBuildWork()` 去掉 `len(e.wheels) > 0`；
  `needsFrame()`/`moves()` 保留，滑行照常逐帧画）。一次滚轮 + 150ms 滑行整窗
  重建 61 → 1 次（往返另一趟 21 次来自 `scrollHold` 140ms 落定窗口 + 悬停信号
  翻转，属语义重建）。预取 / 自动翻页 / 悬停靠各自的信号与 `framePending` 触发。
  回归：`TestWheelGlideDoesNotRebuildShellEveryFrame`、
  `BenchmarkWheelGlideFrame`（`-tags perfmeasure`）。**注意**：以后改滚动相关
  的构建期状态（预取闸门、滚动锁、翻页判定）时要确认它们在「滑行期间不重建」
  下仍会被语义触发（悬停信号翻转 / `framePending` / 列表滚动到底回调）。
- **其余原「逐帧重建」点均已信号化 / 绘制化**：滑块悬停时间气泡
  （`sliderBridge.px` + `style.Dynamic` + `numericTextFunc`）、抽屉入退场/拖拽
  回弹（`drawerAnim` + `style.Dynamic` + Effect 镜像）、视频窗控件可见时进度
  （250ms 节拍唤醒）。
  其余 body 内读值的动画（标题栏/迷你窗/导航/顶部工具/表头/tab/视频键/
  播放栏/卡片/播放列表行/封面投影/分区搜索框/头像玻璃罩/时间气泡/删除键/
  toast/音量弹层/滑块缩放/环境光/时段光场）均已改为 `paintColors`/`elPoses` +
  `LiveOpacity`/`style.Dynamic`/`Draw(Peek)+Effect`，过渡期间只重绘不重建整窗。
  保留旧 `animValue`/`animColorValue` 包装函数供单元测试直接调用，生产路径
  不再调用（`grep -n 'animValue\|animColorValue' internal/view` 只剩定义与
  测试探针）。

主区拆成 `homeStage` 外壳（只按尺寸重建）+ `islandHomeSearch`（搜索/入口/头像）+ `islandHomeInfo`（视频信息）+ `islandHomeCover`（封面/外观弹层）；播放栏拆成外壳（背景/热力/边）+ `islandPlayerTransport`（播放/下一集）+ `islandPlayerTimeline`（时间/进度）+ `islandPlayerSettings`（音量/倍速/均衡/跳过与弹层）。输入搜索、播放暂停、拖进度、调音量只重建对应子岛。

