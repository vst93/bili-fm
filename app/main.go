// bili-FM 的原生重写（mygo）。
//
// 结构：
//
//	internal/bilibili  B 站 API 客户端（自 Wails 版 service/bl.go 移植 + Rust 版补充）
//	internal/store     本地键值存储（与旧版 dkv 同格式，登录态无缝迁移）
//	internal/media     音频引擎（AAC 解码 + WSOLA 变速 + 均衡 + oto 输出，纯 Go）
//	internal/proxy     本地 http 代理（给视频弹窗用，127.0.0.1:4654）
//	internal/imagecache 封面抓取与缓存（原生界面直连，不走代理）
//	internal/video     视频弹窗（临时的 webview 窗口）
//	internal/view      原生界面（时段背景 + 玻璃令牌 + 主窗口）
//
// 视频为什么单独开 webview：H.264 没有可用的纯 Go 解码器。音频不依赖
// webview，全走纯 Go 引擎，所以只听音频时一个 webview 都不用起（实测
// Windows 上原生主窗 57MB，开媒体窗口 506MB，关掉回落到 69MB）。
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log"
	"os"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/vst93/bili-fm/app/internal/bilibili"
	"github.com/vst93/bili-fm/app/internal/danmaku"
	"github.com/vst93/bili-fm/app/internal/dashhls"
	"github.com/vst93/bili-fm/app/internal/imagecache"
	"github.com/vst93/bili-fm/app/internal/media"
	"github.com/vst93/bili-fm/app/internal/mediactl"
	"github.com/vst93/bili-fm/app/internal/proxy"
	"github.com/vst93/bili-fm/app/internal/store"
	"github.com/vst93/bili-fm/app/internal/video"
	"github.com/vst93/bili-fm/app/internal/view"
)

// powerKeepAwake 是可替换的 Power.KeepAwake 入口（测试注入替身，避免无头
// 测试触发真实平台电源断言）。
var powerKeepAwake = func(reason string, display bool) func() {
	return mygo.Power.KeepAwake(reason, display)
}

// powerKeepRunning 是可替换的 Power.KeepRunning 入口（测试注入替身）。
var powerKeepRunning = func(reason string) func() {
	return mygo.Power.KeepRunning(reason)
}

const audioUA = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"

// 主窗口尺寸。旧版默认就是 800×600（src-tauri/src/lib.rs 的 inner_size），
// 整套布局（搜索药丸 520、封面圆盘 304、播放栏 56）都是按这个宽度调的。
const (
	mainWidth  = 800
	mainHeight = 600
)

var audioHeaders = map[string]string{
	"User-Agent": audioUA,
	"Referer":    "https://www.bilibili.com/",
}

// prefKV 是 controller 用到的 KV 子集：生产是 *store.KV（internal/store），
// 测试可以注入内存替身。只收 String / SetString，够用且不让测试碰磁盘。
type prefKV interface {
	String(key string) string
	SetString(key, value string) error
}

type controller struct {
	bl *bilibili.BL
	// dm 是弹幕的可复用数据层：抽屉 / 热力条 / 视频覆盖层共用同一次请求
	// 与同一份缓存（见 internal/danmaku.Store）。
	dm  *danmaku.Store
	kv  prefKV
	app *view.App
	mp  *media.Player
	vid *video.Manager
	pxy *proxy.Server
	// media 是系统媒体中心（Linux MPRIS；其他平台 no-op）。
	media   mediactl.Controller
	taskbar taskbarState
	// videoAwake 是视频窗播放期间阻止息屏的 Power.KeepAwake 释放函数。
	// 只在界面线程改（经 mutex 保护测试里的并发调用）。
	videoAwakeMu sync.Mutex
	videoAwake   func()
	// bgRun 是窗口隐藏但仍在后台播放时防止系统节流（macOS App Nap / Windows
	// EcoQoS）的 KeepRunning 释放函数。
	bgRunMu sync.Mutex
	bgRun   func()

	// 当前曲目的跳过分段
	sponsor   []bilibili.SponsorSegment
	skipped   map[int]bool
	sponsorOn bool
	lastPos   float64

	// quitting 为真表示真的在退出（而不是关窗到托盘）。
	quitting bool

	// loginGen 是登录轮询的代号：关闭面板/重新登录会让旧的轮询自尽。
	loginGen int

	// 评论请求独立记代号与目标，旧视频的响应不能清掉新视频的加载态。
	commentsRequestID  int
	commentsLoadingAid int64

	// updateGen / updateCancel 是应用内「检查更新」流程的代号与取消函数：
	// 用户关掉面板或重新检查会让旧的检查/下载自尽（与 loginGen 同一手法）。
	updateGen    int
	updateCancel context.CancelFunc

	// 自动检查更新的注入点（nil = 生产实现）：测试用固定时钟 / 假网络结果 /
	// 假的「是否可更新」「是否 Store 版」判断，无头跑门禁与挂起逻辑。
	now            func() time.Time
	checkUpdateFn  func(context.Context) (*mygo.Update, error)
	updaterEnabled func() bool
	storeInstall   func() bool
	// updateManual 表示在途的检查是用户手动发起的：自动检查不能抢它的
	// 代号（否则手动那张「正在检查更新…」会永远转下去，因为结果被代号
	// 丢弃、又没人负责收框）。手动检查结束后由 finishUpdateCheck 清掉，
	// 取消 / 关框由 closeModal 清掉。
	updateManual bool
	// updatePending 是「自动检查发现新版本，但当时有模态框 / 视频窗开着」
	// 挂起的那一份结果：内存里等着回到主窗且没有模态框时再弹，退出即丢弃。
	// 界面线程写、观察循环读，用原子指针避免跨线程读界面字段。
	updatePending atomic.Pointer[mygo.Update]

	// 进度同步的节流时间点（见 progress.go）。
	resumeWroteAt time.Time
	reportedKey   string
	reportedAt    time.Time
	// finishedKey 是刚刚自然播完（已发 -1）的那一集。播完时刻的后续
	// flushProgress/trackResume（handleEnded → step 会先补报一次断点）不得
	// 用「末尾位置」把 -1 覆盖回「已看 98%」（原版靠 onEnded 后不再有后续
	// 上报天然避开；原生版的 step 会补报，所以要显式记住）。换集时清掉。
	finishedKey string

	// lastSponsorToast 是「已跳过恰饭片段」toast 的频控时间点。
	lastSponsorToast time.Time

	// audioRecoverGen 是「暂停 / 挂起后断流 → 自动重取播放地址并续播」的
	// 代号：新起播、打开视频窗、退出都会递增它，旧的恢复 goroutine 据此
	// 立即作废（见 playback_recovery.go）。用原子量因为恢复 goroutine 与
	// 界面线程都会读写。
	audioRecoverGen atomic.Int64

	// danmakuReqID / danmakuInflightCid 是弹幕拉取的请求代号与在途 cid：
	// 起播预取与打开抽屉可能交错，用它们保证只有最新一次的结果落地、同一条
	// 视频的重复请求才挡（见 startDanmakuFetch）。
	danmakuReqID       int
	danmakuInflightCid int64
	// videoDmReqID 保护「给视频窗换这一集弹幕」的异步结果：快速换集时旧
	// 响应不得盖到新一集上。openVideo 在 goroutine 里起播，所以用原子量。
	videoDmReqID atomic.Int64
	// videoOpenID 保护「开视频窗」这次异步准备：取播放地址 + 取 DASH 索引 +
	// 建窗要走几百毫秒到几秒。这期间用户可能切集、又点了一次播放、或者把
	// 窗口关了 —— 旧的那次必须整条作废（不能开上一集、不能清掉新一次的忙态）。
	videoOpenID atomic.Int64
	// videoQualityGen 是清晰度切换的代号：切集 / 关窗 / 新一次切换都会让旧
	// 的在途结果作废，不能把旧档位装到新一轮播放上（见 video_quality.go）。
	videoQualityGen atomic.Int64
	// videoQualityMu 串行化清晰度切换的「换源 + 关旧会话」这一段：连点两档
	// 时后一次的结果不能和先一次交错（先一次进来发现代号过期就直接放弃）。
	videoQualityMu sync.Mutex
	// videoTracks / videoTracksMu 是当前这一集的 DASH 轨道缓存：切清晰度只
	// 从缓存里重选轨道、起新的本地 HLS 会话，不重新请求接口（见
	// video_quality.go）。切集 / 关窗清掉。
	videoTracksMu sync.Mutex
	videoTracks   videoTrackSnapshot
	// hls 是当前视频会话的本地 HLS 服务（见 internal/dashhls）。它跟着视频窗
	// 的生命周期走：关窗 / 切集 / 退出都要 Close，否则监听端口与上游连接
	// 会一直挂着。用互斥保护是因为它在后台 goroutine 里建、在界面线程里关。
	hlsMu sync.Mutex
	hls   *dashhls.Session

	// extrasReqID / subtitleReqID 分别保护章节+字幕轨 / 字幕正文的异步结果：
	// 换集或重新打开抽屉时，旧响应不得覆盖新视频的数据。
	extrasReqID   int
	subtitleReqID int
	// heatReqID 保护弹幕热力结果（切集后旧结果丢弃）。
	heatReqID int
	// onlineReqID 保护「当前观看人数」的异步结果；onlineFails 是连续失败轮数
	// （超过 staleAfterFailures 就不再显示旧数）；onlinePollStop 是 30s 轮询的
	// 停止信号。见 viewers.go。
	onlineReqID    int
	onlineFails    int
	onlinePollStop chan struct{}
	// radioReqID 保护「顺着听」相关推荐请求。
	radioReqID int
	// radioSeen 是电台已经入过队的 bvid；只在当前电台会话里有效。
	radioSeen map[string]bool
	// radioWantNext 表示电台在尾部等一批相关推荐，响应回来要立刻续播。
	radioWantNext bool
	// extrasInflightCid / subtitleInflightCid 防止同一视频的重复拉取。
	extrasInflightCid   int64
	subtitleInflightCid int64
	// subtitleLangPref 是用户选过的字幕语言（如 zh-CN / en-US），下次有同一
	// 语言轨时优先使用；不属于某个视频，跨集保留。
	subtitleLangPref string
	// lyricsWin 是桌面字幕悬浮窗（lazy 创建）；lyricsAutoHide 用于区分
	// 「因为没有字幕自动隐藏」和用户主动关闭，自动隐藏不能改开关状态。
	lyricsWin      *mygo.Window
	lyricsAutoHide bool

	// posPoll 是窗口位置轮询的停止信号（主窗与迷你窗共用同一个轮询器，
	// 落盘的键由 windowPosKey 决定）。mygo 有 OnMove，但 Linux Wayland
	// 的顶层位置由合成器管理，事件和 Position() 都不一定可靠；所以轮询
	// 做跨平台兜底。
	posPoll chan struct{}
	// winGate 是窗口操作（切迷你/切置顶）的在途闸门：兼作原版
	// windowModeChangingRef 的防重入与 isWindowControlPending 的状态源
	// （经 app.WindowControlPending 推给 view，迷你那两颗窗口控制键在期间
	// 按 `button:disabled` 渲染）。
	winGate winGate
	// videoSilent 在「静默关弹窗」（切歌/退出）时置位，让 OnClose 不要接回音频。
	videoSilent bool
	// playingSettle 是「离开视频窗」之后跟随引擎的截止时刻（见
	// applyVideoClose / syncPlayingFromEngine）。零值表示不跟随。
	playingSettle time.Time
	// audioStub 是关视频窗时断言「主窗状态 == 引擎实际状态」的测试替身；
	// nil 时用真的 c.mp（见 audioCtl / video_close_test.go）。
	audioStub audioCtl

	// tray 是系统托盘的强引用。Linux（AppIndicator）的原生托盘不持有
	// mygo 的 TrayHandler，mygo 的 Menu 只被 *Tray 强引用（点击派发走的是
	// menuItems 里的 weak.Pointer）——本字段一旦不存在，*Tray / Menu / 每个
	// MenuItem 都可能被 GC 回收，菜单项点击静默失效（macOS/Windows 的原生
	// 托盘持有 handler，所以只有 Linux 中招）。见 setupTray。
	tray *mygo.Tray
	// macOS 原生「设置」菜单里的三个播放偏好复选框。保存指针是为了让
	// 抽屉 / 标题栏 / 快捷键等其它入口切换状态时，菜单勾选状态不会变旧。
	menuLyrics *mygo.MenuItem
	menuHeat   *mygo.MenuItem
	menuRadio  *mygo.MenuItem
	// 桌面字幕「鼠标穿透」与「原生视频播放」复选框（与上面三个同一套同步）。
	menuLyricsClickThrough *mygo.MenuItem
	menuNativeVideo        *mygo.MenuItem
	// lyricsDragging 表示正在拖动字幕窗（按下设置键后）；lyricsDraggingOwn
	// 表示窗口由我们自己逐帧摆（而不是交给了合成器的原生拖动）。
	// lyricsDragDX / lyricsDragDY 是按下时「指针 − 窗口左上角」的偏移。
	// 见 lyrics.go 的 beginLyricsDrag / moveLyricsDrag / endLyricsDrag。
	lyricsDragging    bool
	lyricsDraggingOwn bool
	// lyricsNativeDrag 表示已把拖动交给 GDK 原生拖动（X11 _NET_WM_MOVERESIZE /
	// Wayland xdg_toplevel.move）。若之后还收到 PointerMove，说明原生拖动没被
	// 窗口管理器接受（事件没被 grab 走），X11 上会当场切回 app 自己摆窗口。
	lyricsNativeDrag bool
	// lyricsDragLastMove 是原生拖动期间最后一次 OnMove 的时间：Wayland 原生
	// 拖动 grab 指针，松手事件可能不回本窗，靠它超时收尾。
	lyricsDragLastMove time.Time
	// lyricsDragLayer 表示 app 自己拖的是 Wayland layer surface（窗口位置
	// 靠 layer margin 摆）：此时不能用屏幕指针坐标（Wayland 拿不到），按
	// 「指针在窗口里的坐标 + 当前窗口位置」算新位置。
	lyricsDragLayer bool
	// lyricsDragSuspended 在逐帧拖动期间为真：此时不要用 OnMove 写 KV
	// （中间坐标 / Wayland 恒返回的 0,0 会覆盖有效坐标）。
	lyricsDragSuspended bool
	lyricsDragDX        int
	lyricsDragDY        int
	// layer 拖动：按下起点时指针在窗口里的坐标与事件序号（避免同一帧/无新
	// 指针事件时重复按旧坐标位移）。
	lyricsDragPX  float32
	lyricsDragPY  float32
	lyricsDragSeq uint64
	// lyricsPollStop 是「指针在不在字幕设置键上」轮询的停止信号。
	lyricsPollStop chan struct{}
	// lyricsIgnoring 是字幕窗**当前**的整窗穿透状态（回退路径用；避免每个
	// tick 重复设同一个值）。
	lyricsIgnoring bool
	// lyricsRegionOn 表示字幕窗此刻走的是**输入区域**那条路径（mygo 的
	// SetInputRegion），而不是整窗穿透 + 轮询的回退路径。
	// lyricsRegionW / lyricsRegionH 是上一次下发区域时的窗口尺寸：尺寸变了要
	// 重算（设置键跟着右上角走）。
	lyricsRegionOn bool
	lyricsRegionW  float32
	lyricsRegionH  float32
}

// titleBarStyleFor 返回主窗该用的 TitleBarStyle。
//
//	macOS    TitleBarHidden：内容铺满窗口，系统红绿灯浮在上面（旧版的 Overlay）
//	Windows  TitleBarHidden：同样隐藏标题栏，但保留 DWM 的圆角 / 投影 / 控件占位
//	Linux    TitleBarDefault：**不要**「隐藏标题栏但留着 GTK 的窗口按钮」——
//	         我们的最小化 / 关闭键是自绘的，多给这一项只会让 GTK 在无边框窗上
//	         仍画它自己的一套（用户 2026-11-10 报「Linux 下出现系统默认标题栏」）。
//	         置空（default）后 mygo 对 Frameless 窗走 CSD：空标题栏 + 投影 + 描边，
//	         没有系统标题栏。
func titleBarStyleFor(goos string) mygo.TitleBarStyle {
	if goos == "linux" {
		return mygo.TitleBarDefault
	}
	return mygo.TitleBarHidden
}

func main() {
	shot := flag.String("shot", "", "启动后截图到该路径并退出")
	shotDelay := flag.Duration("shot-delay", 3*time.Second, "截图前的等待时间")
	searchOnStart := flag.String("search", "", "启动后立刻搜索该关键词")
	sectionOnStart := flag.String("section", "popular", "启动后加载的抽屉（feed/popular/favorite/history，旧名 recommend/watchlater 仍可用）")
	noTray := flag.Bool("no-tray", false, "不装系统托盘（无头调试用）")
	noKeys := flag.Bool("no-keys", false, "不注册全局媒体键（无头调试用）")
	startMini := flag.Bool("mini", false, "以迷你模式启动（无头调试用）")
	loadInfo := flag.Bool("load-info", false, "启动后拉取当前队列第一条的详情（调试主区右栅用）")
	drawerOnStart := flag.String("drawer", "", "启动后直接打开某个抽屉（调试用）")
	winPos := flag.String("window-pos", "", "窗口位置 X,Y（调试用；不填则居中）")
	seriesOnStart := flag.Int64("series", 0, "启动后直接打开这个合集 id（调试用）")
	modalOnStart := flag.String("modal", "", "启动后直接打开某个对话框（调试用：about/shortcuts/login）")
	toastOnStart := flag.String("toast", "", "启动后弹一个 toast（调试用）")
	playOnStart := flag.Int("play", -1, "列表加载后自动播放第 N 条（调试用）")
	addAllOnStart := flag.Bool("addall", false, "加载详情后把全部分集加入播放列表（调试用）")
	videoOnStart := flag.Bool("video", false, "起播后自动打开视频弹窗（调试用）")
	foldersOnStart := flag.Int("folders", 0, "注入 N 个假收藏夹并打开收藏抽屉（调试用）")
	playlistOnStart := flag.Int("playlist", 0, "注入 N 条假播放列表并打开播放列表抽屉（调试用）")
	danmakuOnStart := flag.Int("danmaku", 0, "注入 N 条假弹幕并打开弹幕抽屉（调试用）")
	repliesOnStart := flag.Int("replies", 0, "注入 N 条假评论并打开评论 tab（调试用）")
	memStats = flag.Bool("memstats", false, "每 15 秒打一行内存构成（Go 堆 / 进程足迹 / 位图缓存），排查内存问题用")
	sponsorOnStart := flag.Int("sponsor", 0, "注入 N 段假广告段标记（调试用）")
	popOnStart := flag.String("pop", "", "启动后弹出播放栏弹层（调试用：speed/volume）")
	flag.Parse()

	startHeapDump()

	// 单实例：第二个实例会把参数交给第一个（并自己退出），第一个把主窗调到前台。
	// 与旧版（Tauri 的 single-instance 插件）一致。
	//
	// mygo 0.9.2 起（#1909）锁由框架持有到**进程退出**：本进程退出期间起来的
	// 新实例（更新后的「立即重启」、用户快速再点一次图标）会等旧进程真正退出
	// 再接手，不再出现「两个实例并排跑」。所以重启只能走
	// `mygo.App.Relaunch()`（见 prefs.go 的 updateReadyModal）——自己拼
	// os.StartProcess / exec.Command 会撞上仍持锁的旧进程（见
	// single_instance_test.go 的源码断言）。
	if !mygo.App.RequestSingleInstanceLock() {
		return
	}

	// 使用统计：启动时向 umami.dev 发一条事件（旧版 Wails / Tauri 版本的行为，
	// 见 internal/bilibili.SendAppStats）。必须放在单实例锁**之后**：第二个实例
	// 上面已经 return 了，否则每次「把窗口叫到前台」都会重复计一次。
	// fire-and-forget，不阻塞启动，失败也不提示用户。
	go bilibili.SendAppStats()

	kv, err := store.OpenDefault()
	if err != nil {
		log.Fatalf("打开本地存储失败: %v", err)
	}
	log.Printf("%s", kv.Describe())
	bilibili.UseStore(kv)

	// 更新源兜底：Gitee 优先、GitHub 回落。必须在任何更新检查之前装好
	// （见 update_source.go；mygo 0.7.2 起用 mygo.Updater.SetSource 注册，
	// 不再劫持 http.DefaultTransport —— 那样会让框架的 netproxy 直接 panic）。
	installUpdateSource()

	// 旧版（Wails / Tauri）迁移：键名改了名的配置（sponsor/incognito/播放模式）
	// 与换了位置的收藏（dkv playlist / Tauri playlist.json）在这里一次性转换。
	// 幂等，且不会覆盖新版已有的数据。
	store.Migrate(kv, store.MigrateOptions{Log: log.Printf})

	// 应用内更新：mygo build 用 mygo.json 里 updates 的私钥给每个平台的归档
	// 签名并写 update-<target>.json；应用用内置的公钥验签。
	//
	// 不再使用 mygo 的 updater 插件（它会开一个**独立的原生更新窗**，样式与
	// 应用内的 .liquid-dialog 不一致）。改为在应用内用 `mygo.Updater` 自己走
	// 「检查 → 发现新版本 → 下载 / 重启」流程，弹的是同一套液态玻璃对话框
	//（见 prefs.go 的 runUpdateCheck）。
	//
	// 注意哪些安装方式能自更新：macOS 的 /Applications、Windows 的
	// %LOCALAPPDATA%\Programs、Linux 的 ~/.local/<app>.app 可以；
	// 由包管理器装的（deb/rpm/pacman 装到 /opt）不行 —— Updater.Enabled()
	// 会返回 false，用户点检查更新时会看到原因。

	bl := bilibili.NewBL()
	c := &controller{
		bl:      bl,
		dm:      danmaku.NewStore(bl),
		kv:      kv,
		mp:      media.NewPlayer(),
		vid:     video.New(),
		skipped: map[int]bool{},
	}
	video.SetLog(func(s string) { log.Print(s) })

	// 本地代理：视频弹窗里的 <video> 带不了 Referer，必须经它转发。
	c.pxy = proxy.New()
	if err := c.pxy.Start(); err != nil {
		log.Printf("代理启动失败（视频弹窗可能不可用）: %v", err)
	}

	var app *view.App
	repaint := func() {
		if app.Win != nil {
			app.Update(func() {})
		}
	}
	app = view.NewApp(repaint)
	// 生产环境显式开启图片磁盘缓存：view.NewApp 保持纯 RAM（测试/无头不会
	// 碰用户缓存目录）。NewPersistent 在构造时同步扫一次目录（只读文件头），
	// 所以必须放在原生窗口启动之前；失败自动降级为纯网络，只记一条日志。
	diskImages := imagecache.NewPersistent(repaint)
	app.Images = diskImages
	if info := diskImages.DiskInfo(); info.Err != nil {
		log.Printf("图片磁盘缓存不可用，降级为内存/网络: %v", info.Err)
	}
	c.app = app
	app.UName = kv.String("uname")
	app.Face = kv.String("face")
	app.LoggedIn = bilibili.LoginStatus || app.UName != ""
	app.Speed = 1
	app.Volume = 1
	app.Sponsor = kv.String("sponsor_skip") == "1"
	c.sponsorOn = app.Sponsor
	if app.Sponsor {
		app.SponsorStatus = "loading"
		app.SponsorCount = 0
	} else {
		app.SponsorStatus = "off"
	}
	// 隐身模式（原版 localStorage 的 incognitoMode）：不读也不写云端进度。
	app.Incognito = kv.String("incognito") == "true"
	// 显示偏好（倍速/音量/均衡/封面模式/氛围光/高级质感）。
	c.loadPrefs()
	c.applyVolume()
	// 播放列表与播放模式。
	c.loadPlaylists()

	c.wireActions()
	c.wirePlayer()
	c.wireVideo()
	c.setupMediaCenter()

	// 视频弹窗页面用 Video.* 调这些方法，所以要显式绑定成 Video（类型名默认是 Service）。
	mygo.BindAs("Video", video.NewService(c.vid))

	mygo.App.WhenReady(func() {
		// 内存策略：收紧 GC 目标、选渲染后端、给视频弹窗的 WebView2 加内存向
		// 浏览器参数。都必须赶在第一个窗口 / 第一个 webview 之前（见 memory.go）。
		applyMemoryTuning()
		applyRenderBackend()
		applyWebViewArgs()
		opts := mygo.WindowOptions{
			Title:           "bili-FM",
			Transparent:     true,
			BackgroundColor: "#00000000",
			// 旧版默认窗口就是 800×600（src-tauri/src/lib.rs 的 inner_size）。
			Width:     mainWidth,
			Height:    mainHeight,
			MinWidth:  400,
			MinHeight: 155,
			// 旧版是固定窗口（resizable(false)），布局就是按 800×600 调的；
			// 迷你模式是自己改尺寸，不受这个限制。
			DisableResize: true,
			// 用户 2026-10-18 晚间 ①：浮窗应用不该有放大键。固定尺寸的窗口
			// 本来也放不大，Windows 的标题栏按钮里就不该出现「最大化/还原」
			// —— 只剩缩小 + 关闭，与原版 Tauri 版一致（macOS 仍走系统红绿灯）。
			DisableMaximize: true,
			// macOS 的绿灯键就是全屏：真实的全屏会让固定尺寸的浮窗铺满
			// 整个 Space，与原版（resizable(false)、无全屏入口）不一致。
			// Windows / Linux 是 Frameless 自绘（只有缩小 + 隐藏两颗键），
			// 这条在那边没有可见影响，一并关掉避免后端差异。
			DisableFullScreen: true,
			// 窗口控件：macOS 走系统红绿灯（TitleBarHidden = 旧版的 Overlay），
			// Windows / Linux 走**自绘**（Frameless），与原版 Tauri 版一致。
			//
			// 用户 2026-10-18 晚间 ①：「样式也和原版的不一致」。此前 Windows 留着
			// DWM 画的 caption 键（DisableMaximize 只去掉放大键），它的大小/圆角/
			// 悬停都是系统风格，改不动。原版 titleBar.tsx 在非 macOS 上本来就是
			// `decorations: false` + 自绘 `#wds-handle-group`（30×30、圆角 6、悬停
			// 玻璃底、关闭键暖红），view.titleBar 里那套自绘分支早已逐值对齐。
			// 无边框后 `c.TitleBar()` 不再给原生控件占位（tb.Right == 0），
			// 自绘的两颗键（最小化 / 隐藏窗口）就会画出来，Windows 上不再有
			// 第三颗放大键、也不再是系统样式。
			//
			// 代价只有「原生缩放边框」——主窗本来就是固定尺寸（DisableResize，
			// 原版 resizable(false)），迷你模式走 SetSize，用不到。拖拽仍走
			// 标题栏的 DragWindow（mygo 的 StartDrag 在无边框窗上照常生效）。
			Frameless: runtime.GOOS != "darwin",
			// Linux 只给 Frameless，**不给** TitleBarStyle：后者的语义是「隐藏
			// 标题栏但保留窗口按钮」，在 Linux 上就是「让 GTK 画它自己的按钮
			// / 标题控件」，而我们两颗键全自绘（见 view.shell.go）。用户
			// 2026-11-10 报「Linux 下出现系统默认标题栏」—— 这条去掉后再让
			// mygo 走它给 Frameless 窗准备的 CSD 路径（空标题栏 + 投影 + 描边）。
			TitleBarStyle: titleBarStyleFor(runtime.GOOS),
			Content:       ui.View(app.Shell),
			// 首次显示之前设置窗口外观、行为与任务栏按钮。
			Hidden: true,
		}
		// 创建时即恢复位置，包括显式的 (0, 0)。调试参数优先，无坐标时由框架居中。
		if *winPos != "" {
			if x, y, ok := parseWindowPos(*winPos); ok {
				opts.Position = &mygo.Point{X: x, Y: y}
			}
		} else if x, y, ok := c.savedWindowPos(prefMainPos, mainWidth, mainHeight); ok {
			opts.Position = &mygo.Point{X: x, Y: y}
		}
		app.Win = mygo.NewWindow(opts)

		// Windows：去掉 DWM 给每个顶层窗口画的那圈 1px 边框（与它的圆角
		// 裁剪）。主窗是**透明**窗，内容在四边本来就半透，DWM 那 1px 正好压在
		// 边缘上 —— 深色主题下就是用户 2026-11-11 报的「最外层一圈深色的边」。
		// 无头渲染逐点采过四条边，内容层自己是连续的，所以问题只在窗口层。
		// 见 windowframe_windows.go。
		tuneWindowFrame(app.Win.NativeHandle())

		// 首屏之后把堆还给系统一次：启动时解码封面、建字体图集、编译 Metal
		// 管线都会把堆顶到一个远高于稳态的峰值，而 macOS/Windows 只记得峰值。
		// 这时列表与首屏已经画完，丢掉的是纯垃圾。
		go func() {
			time.Sleep(8 * time.Second)
			trimMemory()
		}()

		// 桌面的「减少透明度」偏好（原版 CSS 的
		// `@media (prefers-reduced-transparency: reduce)`）。mygo 的
		// ui.Preferences 没有这一项，只在根包的 mygo.Theme.Preferences()
		// 里（v0.5.0 起）；启动时读一次，之后靠 OnUpdated 跟进。
		app.SetReduceTransparency(mygo.Theme.Preferences().ReduceTransparency)
		// 桌面外观（深色模式 / 系统外观 / 桌面主题）：外观偏好的「跟随系统」
		// 靠它解析。只**读** mygo.Theme.IsDark() + 订阅 OnUpdated，故意不调
		// mygo.Theme.SetSource：那会把 IsDark() 变成我们自己选的值，
		// 「跟随系统」就失去意义了。没读到之前（已知为假）主题退回按时间。
		app.SetSystemDark(mygo.Theme.IsDark())
		// 注意：这里**故意不读** mygo 0.8.0 的 `Theme.WindowButtons` 来决定
		// 「要不要自绘最小化 / 关闭」。那个 API 描述的是**桌面自己标题栏**里有
		// 哪些键，而本仓库的窗口是 Frameless（合成器不提供标题栏）：Linux 平铺
		// 合成器（Hyprland / Sway）会返回「一个键都没有」，跟着不画就是用户
		// 2026-10-17 报告 ③ 的回归（关闭/最小化消失）。评估见 app/PLAN.md。
		mygo.Theme.OnUpdated(func() {
			changed := app.SetReduceTransparency(mygo.Theme.Preferences().ReduceTransparency)
			// 桌面深浅变了：重推主题（外观为 system 时才真正换档，其余档位
			// 只是把读数记下）。窗口不可见时不必额外请求帧：Shell 本来就会
			// 早退，恢复显示时框架会重建一次。
			if app.SetSystemDark(mygo.Theme.IsDark()) {
				c.syncTaskbar()
				changed = true
			}
			if changed {
				app.Update(func() {})
			}
		})

		// 第二个实例启动时把主窗显示并聚焦。
		mygo.App.OnSecondInstance(func(args []string, workingDir string) {
			c.setBackground(false)
			app.Win.Show()
			app.Win.Focus()
		})

		// 关窗 = 隐藏到后台（见下面 OnClose），所以必须有路回来：
		// 点 Dock 图标 / 从别的 app 切回来时，只要一个可见窗口都没有，就把
		// 主窗显示并聚焦。没有这条时窗口关掉后 app 仍在跑、Dock 图标也在，
		// 但点它什么都不发生 —— 看起来就像「真的退出了」。
		mygo.App.OnActivate(func(_ bool) {
			if app.Win == nil {
				return
			}
			// 不能只看 hasVisibleWindows：桌面上可能还有桌面字幕 / 视频弹窗
			// 这类独立窗口，主窗关闭后它仍让系统认为“有可见窗口”，于是
			// Dock 点击被直接 return，主窗永远回不来。主窗自己的可见性才是
			// 这里的判断依据。
			if app.Win.IsVisible() {
				return
			}
			c.setBackground(false)
			app.Win.Show()
			app.Win.Focus()
		})

		// 托盘应用：**窗口被真正关掉**（而不是隐藏）时也不退出。mygo 在没有
		// OnWindowAllClosed 监听时会直接 Quit（app.go 的 lastWindowClosed），
		// 那会让「关窗」在个别路径上变成真退出。注册一个空监听把这条兜住；
		// 真正的退出只走菜单 / 托盘 / ⌘Q 的 c.quit()（它自己调 App.Quit）。
		mygo.App.OnWindowAllClosed(func() {})

		// 默认进「热门与推荐」的热门 tab：未登录时推荐/动态/收藏/历史都是空的。
		// 旧版的「推荐」「稍后再看」现在是抽屉里的 tab，这里保留旧写法做兼容。
		start := *sectionOnStart
		switch start {
		case "recommend":
			start = "popular"
			app.RecTab = view.RecRecommend
		case "watchlater":
			start = "history"
			app.HistTab = view.HistWatchLater
		}
		app.Section = sectionIndex(start)
		if *startMini {
			c.setMini(true)
		}
		if *searchOnStart != "" {
			app.Query = *searchOnStart
			c.search(*searchOnStart)
		} else if start == "favorite" {
			// 收藏要先拉收藏夹列表，再拉第一个收藏夹的内容。
			c.loadFolders()
		} else {
			c.loadSection(start, 1)
		}

		// 调试用：注入假收藏夹，检查收藏抽屉表头的横向滚动。
		if *foldersOnStart > 0 {
			list := make([]view.Folder, *foldersOnStart)
			for i := range list {
				list[i] = view.Folder{ID: int64(i + 1), Title: fmt.Sprintf("收藏夹 %d", i+1), Count: int64(i*7 + 3)}
			}
			app.Folders = list
			app.FolderID = list[0].ID
			app.Section = sectionIndex("favorite")
			app.Drawer = "favorite"
			app.Update(func() {})
		}

		// 调试用：注入假播放列表，检查拖拽排序的行布局。
		if *playlistOnStart > 0 {
			items := make([]view.PlayItem, *playlistOnStart)
			for i := range items {
				items[i] = view.PlayItem{
					ID:    fmt.Sprintf("fake-%d", i),
					Bvid:  "BVfake",
					Part:  fmt.Sprintf("第 %d 集", i+1),
					Title: fmt.Sprintf("假视频标题 %d", i+1),
				}
			}
			app.Playlists = []view.Playlist{{ID: view.DefaultPlaylistID, Name: view.DefaultPlaylistFallback, Items: items}}
			app.PlaylistTab = view.DefaultPlaylistID
			app.PlaylistAddTarget = view.DefaultPlaylistID
			app.Drawer = view.DrawerPlaylist
			// 让某一条成为「当前播放」以检查选中项布局（-play 指定下标）。
			if *playOnStart >= 0 && *playOnStart < len(items) {
				app.PlayingPlaylist = view.DefaultPlaylistID
				app.Index = *playOnStart
				app.Playing = true
			}
			app.Update(func() {})
		}

		// 调试用：注入假弹幕，检查虚拟化列表。
		if *danmakuOnStart > 0 {
			dms := make([]view.Danmaku, *danmakuOnStart)
			for i := range dms {
				dms[i] = view.Danmaku{Time: float64(i) * 1.5, Text: fmt.Sprintf("这是一条弹幕 %d", i+1), Color: 0xff0000}
			}
			app.Danmaku = dms
			app.DanmakuTab = view.TabDanmaku
			app.Drawer = view.DrawerDanmaku
			app.Update(func() {})
		}

		// 调试用：注入假广告段，检查进度条上的分段标记。
		if *sponsorOnStart > 0 {
			list := make([]view.Segment, *sponsorOnStart)
			for i := range list {
				start := float64(i)*97 + 40
				list[i] = view.Segment{Start: start, End: start + 55}
			}
			app.SponsorSegments = list
			app.Sponsor = true
			app.SponsorStatus = "ok"
			app.SponsorCount = len(list)
			app.SponsorReason = ""
			// 无头环境里媒体不会真的加载，Dur 一直是 0 —— 标记按比例画，
			// 所以给个假总时长才能看到效果。
			app.Dur = 600
			app.Update(func() {})
		}

		// 调试用：注入假评论，检查评论 tab 的排版。
		if *repliesOnStart > 0 {
			cms := make([]view.Comment, *repliesOnStart)
			for i := range cms {
				cms[i] = view.Comment{
					User:     fmt.Sprintf("用户%d", i+1),
					Content:  fmt.Sprintf("这是第 %d 条评论的内容，用来检查排版与换行是否正常。", i+1),
					Likes:    int64(i * 7),
					Level:    (i % 6) + 1,
					SendTime: int64(1700000000 - i*3600),
					Time:     fmt.Sprintf("2026-10-%02d 12:%02d", (i%28)+1, i%60),
				}
				if i%3 == 0 {
					cms[i].Replies = []view.Comment{
						{User: "回复者A", Content: "楼中楼第一条回复。", SendTime: cms[i].SendTime + 60},
						{User: "回复者B", Content: "楼中楼第二条回复，稍微长一点看看换行。", SendTime: cms[i].SendTime + 120},
					}
				}
			}
			app.Comments = cms
			app.RepliesHasMore = true
			app.DanmakuTab = view.TabReply
			app.Drawer = view.DrawerDanmaku
			app.Update(func() {})
		}

		// 调试用：把队列第一条的详情拉下来填主区右栏（不真的播放）。
		// 打开抽屉要等详情回来（要知道 UP 的 mid），所以放在一起。
		if *loadInfo && app.Track != nil {
			t := *app.Track
			go func() {
				info := c.videoInfoOf(t.Bvid, &t)
				if info == nil {
					return
				}
				// 抽屉要在 Info 已经写进去之后再开（Win.Update 是排队到
				// 主线程执行的，放在同一个回调里才有顺序保证）。
				app.Update(func() {
					app.Info = info
					if *addAllOnStart {
						c.addAllToPlaylist()
					}
					if *drawerOnStart != "" {
						c.debugOpenDrawer(*drawerOnStart, *seriesOnStart)
					}
				})
			}()
		} else if *drawerOnStart != "" {
			c.debugOpenDrawer(*drawerOnStart, *seriesOnStart)
		}

		// 调试用：直接弹一个对话框 / toast（截图对照用）。
		if *modalOnStart != "" {
			switch *modalOnStart {
			case "about":
				c.showAbout()
			case "shortcuts":
				c.showShortcuts()
			case "login":
				c.login()
			}
		}
		if *toastOnStart != "" {
			app.Notify(*toastOnStart)
		}
		switch *popOnStart {
		case "speed":
			app.ShowSpeed = true
		case "volume":
			app.ShowVolume = true
		}
		if *popOnStart != "" {
			app.Update(func() {})
		}

		// 调试用：列表加载后自动播放第 N 条（等列表就绪）。
		if *playOnStart >= 0 {
			done := make(chan struct{}, 1)
			go func() {
				t := time.NewTicker(200 * time.Millisecond)
				defer t.Stop()
				for i := 0; i < 60; i++ {
					<-t.C
					app.Update(func() {
						key := app.Drawer
						if key == "" {
							key = app.CurrentSection().Key
						}
						if len(app.ListFor(key).Cards) > *playOnStart {
							c.playIndex(*playOnStart)
							if *videoOnStart {
								time.AfterFunc(6*time.Second, func() {
									app.Update(func() { c.openVideo() })
								})
							}
							select {
							case done <- struct{}{}:
							default:
							}
						}
					})
					select {
					case <-done:
						return
					default:
					}
				}
			}()
		}

		// 关闭窗口 = 隐藏到托盘（与旧版一致），从托盘或 Dock 恢复。
		//
		// 真正退出时不能拦：App.Quit() 的流程是「先问每个窗口能不能关，
		// 都同意才退」，而这里把「用户点关闭键」解释成隐藏并 PreventDefault，
		// 于是退出会被取消 —— 之前设置菜单的「退出应用」和托盘的
		// RoleQuit 都因此无效。
		//
		// 统一在 OnBeforeQuit 置位：它在「问窗口」**之前**触发，所以
		// 不管退出是谁发起的（菜单、托盘 Role、Cmd+Q、系统关机）都能生效。
		mygo.App.OnBeforeQuit(func(*mygo.QuitEvent) { c.quitting = true })
		app.Win.OnClose(func(e *mygo.CloseEvent) {
			if c.quitting {
				return
			}
			e.PreventDefault()
			app.Win.Hide()
			trimMemory()
		})
		// 窗口失焦（用户切到别的程序 / 最小化）：界面这一屏的封面位图、抽屉里
		// 那几页列表在用户回来之前都不会再被看，正是「已经没人引用、但还没还给
		// 系统」的那份页 —— 用户 2026-10-19 ① 明确要求的关键清理时刻之一
		// （关闭视频 / 切换视频 / 翻页 / 抽屉开关 / **窗口失焦**）。
		//
		// 与其它回收点同一条路：异步 + 400ms 冷却（memory.go 的 trimMemory），
		// 反复 alt-tab 不会把界面线程拖住；OnBlur 在 mygo 里跑在主线程上。
		app.Win.OnBlur(trimMemory)

		// 隐藏到托盘 / 最小化 = 真正没人看界面：停掉整棵视图的构建（唱片旋转、
		// 氛围光、卡片动画都不再跑），清掉界面持有的封面位图与图片缓存，再
		// FreeOSMemory。用户报「后台内存不降、旋转封面也有影响」就是这里收口。
		app.Win.OnHide(func() { c.setBackground(true) })
		app.Win.OnMinimize(func() { c.setBackground(true) })
		app.Win.OnShow(func() { c.setBackground(false) })
		app.Win.OnRestore(func() { c.setBackground(false) })

		if !*noTray {
			c.setupTray()
		}
		c.syncTaskbar()
		// 换抽屉时回收上一屏的封面位图：由视图在 Shell 里发现 Drawer 变化后
		// 回调（不是在后台每秒轮询界面状态，那会不断请求帧、挡住 idle trim）。
		// 必须在 Show 之前接上，首帧之后的每一次抽屉切换都算数。
		app.OnDrawerChange = trimMemory
		app.Win.Show()
		// 窗口位置落盘轮询（现在开始：隐藏 / 最小化时停，恢复时再启）。
		c.startWindowPosPoll()
		// Windows SMTC 需要窗口句柄；Linux/macOS 的媒体中心不实现该接口。
		c.attachMediaCenter()
		// 换抽屉 / -memstats 的内存观察（见 memory.go）。
		c.memoryWatch()
		if !*noKeys {
			c.setupMediaKeys()
		}

		// 当前观看人数的 30s 轮询（右栏 UP 主行行尾那行字，见 viewers.go）。
		// 起播那一枪另打在 startCurrent 里，这里只负责后续的周期刷新。
		c.startOnlineViewersPoll()

		// 启动时校验一次登录态：本地只用 KV 里的 uname 当「已登录」的证据，
		// SESSDATA 过期后会一直错着（每个列表各自撞一次 -101、用户看到一串
		// 「加载失败」，见 .pending-bugs.md 2026-11-11 的「动态列表报错」）。
		// 只把确定的结论当结论（网络不通不登出，见 SessionValid）。
		c.verifySessionAsync()

		// 后台自动检查更新（原版每日一次）：启动约 10s 后静默检查，只在
		// 发现新版本时弹应用内对话框（是最新版 / 检查失败都不打扰）。
		// 不能自更新的构建（开发构建 / 包管理器安装）直接跳过。
		// Microsoft Store 版本由商店负责更新：既不能自更新（WindowsApps 不可写），
		// 也不符合 Store 政策。后台检查直接跳过；用户主动点「检查更新」时由
		// prefs.go 给出 Store 专用提示。
		if mygo.Updater.Enabled() && !isStoreInstall() {
			go func() {
				time.Sleep(10 * time.Second)
				// 检查流程读写界面状态，放回主线程跑（与用户点菜单同一条路径）。
				// 每日一次的门禁在 runUpdateCheck 里（updateCheckedOn）。
				app.Update(func() { c.runUpdateCheck(false) })
			}()
			// 自动检查命中新版本但当时有模态框 / 视频窗开着时，结果挂在
			// updatePending；这个循环等回到主窗且没有模态框时再弹一次。
			go c.watchPendingUpdate()
		}

		// 时段变化时换主题（原版也按小时切背景）。
		go func() {
			for range time.Tick(time.Minute) {
				app.Update(func() { app.RefreshTheme() })
			}
		}()

		if *shot != "" {
			go func() {
				time.Sleep(*shotDelay)
				png, err := app.Win.CapturePage()
				if err != nil {
					log.Printf("截图失败: %v", err)
				} else if err := os.WriteFile(*shot, png, 0o644); err != nil {
					log.Printf("写截图失败: %v", err)
				} else {
					log.Printf("截图已写入 %s (%d 字节)", *shot, len(png))
				}
				c.quit()
			}()
		}
	})

	// macOS 原生菜单栏（编辑 / 设置），对齐 Tauri 原版；其他平台是 no-op。
	// 在 Run 之前装：这样 mygo 就不会先装上它自带的英文默认菜单
	// （App / File / Edit / View / Window）。
	c.setupAppMenu()

	// Linux：把视频弹窗的 WebKitGTK DMA-BUF 渲染器交给框架判断
	// （mygo 0.8.0，见 memory.go 的 applyDMABUFRenderer）。
	//
	// **必须在 Run 之前**：框架把这项设置随 AppOptions 交给后端，Linux 后端在
	// Init 里据此决定要不要设 WEBKIT_DISABLE_DMABUF_RENDERER=1（GTK 初始化前后的
	// 事），之后再改这个字段就没有任何地方读了。放在 WhenReady 里是个静默失效
	// 的坑 —— 代码看着在、实际一点效果没有（第一版就是这么写错的）。
	applyDMABUFRenderer()

	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}

// debugOpenDrawer 打开一个抽屉（只给 -drawer / -series 用）。
func (c *controller) debugOpenDrawer(kind string, seriesID int64) {
	a := c.app
	switch {
	case kind == view.DrawerUp, kind == view.DrawerSeries:
		if a.Info == nil || a.Info.OwnerMid == 0 {
			log.Printf("调试：没有 UP mid，打不开 %q", kind)
			return
		}
		if kind == view.DrawerSeries {
			a.UpTab = view.UpTabSeries
		}
		c.openUp(a.Info.OwnerMid, a.Info.OwnerName)
		if seriesID != 0 {
			a.Drawer = view.DrawerSeries
			c.selectSeries(seriesID)
		}
	case func() bool { i := view.SectionIndex(kind); return view.Sections[i].Key == kind }():
		a.Section = view.SectionIndex(kind)
		a.Drawer = kind
		c.reload()
	default:
		a.Drawer = kind
	}
	a.Update(func() {})
}

// ---------------------------------------------------------------- 界面动作

func (c *controller) wireActions() {
	a := c.app
	a.Act = view.Actions{
		LoadSection:         c.loadSection,
		Reload:              c.reload,
		SelectFolder:        c.selectFolder,
		OpenUp:              c.openUp,
		SelectSeries:        c.selectSeries,
		ToggleFollow:        c.follow,
		ToggleIncognito:     c.toggleIncognito,
		Search:              c.search,
		UrlJump:             c.urlJump,
		OpenCard:            c.openCard,
		OpenBrowser:         c.openBrowser,
		CopyLink:            c.copyLink,
		Play:                c.playIndex,
		TogglePlay:          func() { dbgSlow("togglePlay", c.togglePlay) },
		Next:                func() { dbgSlow("next", func() { c.step(1) }) },
		Prev:                func() { dbgSlow("prev", func() { c.step(-1) }) },
		Seek:                func(v float64) { dbgSlow("seek", func() { c.seek(v) }) },
		SetSpeed:            c.setSpeed,
		ToggleEQ:            func() { dbgSlow("toggleEQ", c.toggleEQ) },
		ToggleSponsor:       c.toggleSponsor,
		SetVolume:           c.setVolume,
		PersistVolume:       c.persistVolume,
		ToggleMute:          c.toggleMute,
		OpenVideo:           c.openVideo,
		CloseVideo:          c.closeVideo,
		OpenParts:           c.openParts,
		ToggleDanmaku:       c.toggleDanmaku,
		ToggleRadio:         c.toggleRadio,
		ToggleDesktopLyrics: c.toggleDesktopLyrics,
		// 穿透（mygo 0.8.2 起 Linux 也生效；入口只在主窗，见 lyrics.go）。
		ToggleLyricsClickThrough: c.toggleLyricsClickThrough,
		BeginLyricsDrag:          c.beginLyricsDrag,
		MoveLyricsDrag:           c.moveLyricsDrag,
		EndLyricsDrag:            c.endLyricsDrag,
		ToggleHeat:               c.toggleHeat,
		ToggleNativeVideo:        func() { c.setNativeVideo(!c.app.NativeVideo) },
		SetDanmakuStyle:          c.setDanmakuStyle,
		PersistFollow:            c.persistFollowPrefs,
		ToggleLyricsConfig:       c.toggleLyricsConfig,
		UpdateLyricsConfig:       c.updateLyricsConfig,
		ResetLyricsConfig:        c.resetLyricsConfig,
		SelectSubtitle:           c.selectSubtitle,
		LoadMore:                 c.loadMore,
		Login:                    c.login,
		CloseLogin:               c.closeLogin,
		ShowAbout:                c.showAbout,
		ShowShortcuts:            c.showShortcuts,
		CheckUpdate:              c.checkUpdate,
		CloseModal:               c.closeModal,
		// 主区的点赞 / 投币 / 收藏三个按钮走这里。漏接的话按钮看着能点、
		// 点了却什么都不发生（Act 为 nil，statButton 会静默跳过）。
		Like:              c.like,
		Coin:              c.coin,
		Favorite:          c.favorite,
		SetCoverMode:      c.setCoverMode,
		ToggleAmbient:     c.toggleAmbient,
		TogglePremium:     c.togglePremium,
		PersistAppearance: c.persistAppearance,
		// 从播放列表抽屉里点某一行：播完保持抽屉打开（要接着挑）。
		PlayPlaylist:           func(list string, index int) { c.playPlaylist(list, index, true) },
		DeletePlaylistItem:     c.deletePlaylistItem,
		ReorderPlaylist:        c.reorderPlaylist,
		ClearPlaylist:          c.clearPlaylist,
		CyclePlayMode:          c.cyclePlayMode,
		SelectPlaylist:         c.selectPlaylist,
		SetPlaylistTarget:      c.setPlaylistTarget,
		CreatePlaylist:         c.createPlaylist,
		RenamePlaylist:         c.renamePlaylist,
		DeletePlaylist:         c.deletePlaylist,
		MovePlaylistItem:       c.movePlaylistItem,
		AddToPlaylist:          c.addToPlaylist,
		AddAllToPlaylist:       c.addAllToPlaylist,
		SeriesPlayAll:          c.seriesPlayAll,
		OpenPlaylistIO:         c.openPlaylistIO,
		PlaylistExportSelected: c.playlistExportSelected,
		PlaylistChooseImport:   c.playlistChooseImport,
		PlaylistImportFiles:    c.playlistImportPaths,
		PlaylistImportSelected: c.playlistImportSelected,
		SwitchDanmakuTab:       c.switchDanmakuTab,
		LoadComments:           c.loadComments,
		RemoveWatchLater:       c.removeWatchLater,
		SetMini:                c.setMini,
		TogglePin:              c.togglePin,
		Quit:                   c.quit,
		Minimize:               c.minimizeWindow,
		// 「隐藏窗口」：与关窗的 OnClose（隐藏到托盘）同一条路径。原版标题栏
		// 的隐藏键调 hide_window，等价于这里 Hide()。
		HideWindow: c.hideMainWindow,
	}
}

// runOnUI 把 fn 丢到界面线程执行。visible 为真时走 `App.Update`（1.0 的
// Context.Post：顺带推进 WakeEpoch、恢复暂停的每帧循环并请求一帧），否则走
// `mygo.RunOnMain`：
//
//   - `App.Update` = 「改状态 + 请一帧」。窗口不可见时那一帧的**绘制**会被框架
//     按下去（ui/runtime.go 的 holdFrame），但**构建**照跑 —— 实测不可见时
//     一帧 1.02ms，可见时 21.97ms，那 1ms 纯属白建。
//   - `mygo.RunOnMain` 只跑回调，不请求帧。回到可见时框架会自己再构建一次
//     （它记得视图问过 WindowHidden），所以不会停在旧内容上。
//
// 注意 RunOnMain 是**同步**的（等界面线程跑完），只在不可见时用：那时界面线程
// 本来就闲，而调用方（每 500ms 的上报 goroutine）也没有别的事要做。
// liveOnly 是 runOnUI 的可选第四参数：这次回调只写信号 / 由订阅者局部重绘
// （引擎 500ms 的进度心跳），不请求整窗重建。
const liveOnly = true

func runOnUI(a *view.App, visible bool, fn func(), live ...bool) {
	if a == nil || a.Win == nil {
		return
	}
	if len(live) > 0 && live[0] && visible {
		// 只写信号 / 由订阅者局部重绘（引擎 500ms 进度心跳）：不推进
		// WakeEpoch，逐帧重建桥不会因此重建整棵树。
		a.UpdateLive(fn)
		return
	}
	if visible {
		a.Update(fn)
		return
	}
	mygo.RunOnMain(fn)
}

func (c *controller) wirePlayer() {
	// 这三个回调都跑在播放器的上报 goroutine 上，而它们读写的是界面状态，
	// 所以统一丢到界面线程执行（可见时顺带请求一帧重绘），避免数据竞争。
	c.mp.OnProgress(func(pos, dur float64) {
		runOnUI(c.app, !c.app.Hidden(), func() {
			c.syncBackgroundRun()
			// 视频弹窗打开时进度由 video.OnState 回传；音频引擎虽然暂停，
			// 它的 reportLoop 仍每 500ms 报一次旧位置，会把进度条拽回去，
			// 与视频时间来回跳。这里直接跳过。
			if c.app.VideoOpen {
				return
			}
			// 拖动中：跳过全部进度副作用（原版 handleTimeUpdate 里
			// isSeekingRef 直接 return 的语义）——只记 Pos，
			// 不让 DBus/KV 写和 sponsor 判定挤占拖动的帧。
			seeking := c.app.Seeking()
			// 进度心跳不再整窗重建：位置 / 缓冲写进进度信号，时间文本与进度条
			// 自己局部重绘（见 internal/view/progresslive.go）。播放态 / 忙态 /
			// 时长变了，或弹幕 / 章节 / 字幕抽屉正按进度高亮时，ProgressTick 才
			// 退回整窗重建 —— 所以这一拍里**所有**会改变视图的状态写入都要在
			// 它的闭包里（含下面的 Playing / Waiting 对平）。
			c.app.ProgressTick(func() {
				// 刚离开视频窗：用引擎的这声心跳把主窗 Playing 对平（见
				// applyVideoClose 末尾的跟随窗口 / PLAN 的「接力状态怎么同步」）。
				c.syncPlayingFromEngine()
				// 运行中的等待（起播初始化由 app.Buffering 表示，两者不混用）：
				// 引擎的 Buffering 只看 oto 是否在播 + 流水线原子等待位，暂停时
				// 恒 false。起播尚未收尾时不动它，由 startCurrent 的收尾统一写。
				if !c.app.Buffering {
					c.app.Waiting = c.audioBuffering()
				}
				c.app.Pos, c.app.Dur = pos, dur
				if seeking {
					return
				}
				// 缓冲段（原版 audio.buffered）：只读原子量，不会阻塞主线程。
				c.app.Buffered = c.mp.Buffered()
			})
			if seeking {
				return
			}
			c.syncMediaPosition(pos)
			c.maybeSkipSponsor(pos)
			c.trackResume(pos) // 本地断点 5s 落盘 + 云端 30s 上报
		}, liveOnly)
	})
	c.mp.OnEnded(func() {
		// 播完这一笔必须让界面知道（要续播下一集 / 切歌），所以无条件走
		// Win.Update：它每集只发生一次，不差这一帧。
		c.app.Update(func() {
			// 播完不是缓冲：先收掉忙态，再决定续播（续播会重新置 Buffering）。
			c.app.Waiting = false
			// 自然播完：补一次「已看完」（progress = -1）并清掉本地断点，与
			// 原版 <audio> 的 onEnded 一致。不补这一笔的话每条视频都会停在最后
			// 一点（服务端记成未看完，下次加载又从末端续播）。续播决策在
			// handleEnded 里做，所以先补账再续集。
			c.finishProgress()
			c.handleEnded()
		})
	})
	c.mp.OnError(func(err error) {
		log.Printf("播放错误: %v", err)
		c.app.Update(func() {
			// 先走恢复逻辑：暂停/挂起后签名 URL 过期导致的 403 等网络错误
			// 会重新取播放地址并从当前位置续播；只有不可恢复或重试仍失败
			// 才落回错误提示。
			c.handleAudioPlaybackError(err)
		})
	})
}

// audioErrorMessage 把一次播放失败翻成给用户看的文案，对齐原版 player.tsx
// onError 里按 MediaError.code 选文案的那条 if 链：
//
//	4（MEDIA_ERR_SRC_NOT_SUPPORTED）→ 音频格式不支持或加载失败
//	3（MEDIA_ERR_DECODE）           → 音频解码失败
//	2（MEDIA_ERR_NETWORK）          → 网络错误，音频加载失败
//	其它                            → 音频加载出错
//
// 原生版的分类由 internal/media 的错误种类给出（见 media.Kind），不去猜
// 错误字符串。
func audioErrorMessage(err error) string {
	switch media.KindOf(err) {
	case media.KindNetwork:
		return "网络错误，音频加载失败"
	case media.KindDecode:
		return "音频解码失败"
	case media.KindUnsupported:
		return "音频格式不支持或加载失败"
	default:
		return "音频加载出错"
	}
}

// handleEnded 处理自然播完（主线程）。
func (c *controller) handleEnded() {
	// 单曲循环：直接重播当前曲目（不管选集/列表）。
	if c.app.PlayMode == view.PlayModeSingle {
		runStartPlayback(c)
		return
	}
	// 顺着听：队列里还有下一条就直接走；没有就等一批相关推荐回来再接。
	if c.app.RadioOn {
		if c.app.Index+1 < len(c.app.Queue) {
			c.step(1)
		} else {
			c.radioNext()
		}
		return
	}
	// 播放列表模式：在来源列表里续播。
	if c.app.PlayingPlaylist != "" {
		c.step(1)
		return
	}
	// 普通队列：还有下一条就继续，否则停。若电台已关闭但队列里还残留
	// 推荐（旧版本队列/在途追加），不能继续切过去。
	if len(c.app.Queue) > 1 {
		if next := c.app.Index + 1; next < len(c.app.Queue) && c.app.Queue[next].FromRadio {
			c.app.Playing = false
			c.app.Buffering = false
			c.syncMediaTrack()
			return
		}
		c.step(1)
		return
	}
	c.app.Playing = false
	c.app.Buffering = false
	c.syncMediaTrack()
}

// minimizeWindow 最小化主窗。GTK 的 gtk_window_iconify 在 Wayland 下没有
// 协议支持（窗口不会响应），此时退化为隐藏到托盘；X11 / Windows / macOS
// 仍走系统最小化。macOS 不使用自绘窗口键，原生红绿灯不受影响。
func (c *controller) minimizeWindow() {
	if c.app == nil || c.app.Win == nil {
		return
	}
	if waylandSession() {
		c.hideMainWindow()
		return
	}
	c.app.Win.Minimize()
}

// hideMainWindow 隐藏主窗到托盘，不退出进程。标题栏关闭键与 Wayland 的
// 最小化兜底都走这里，确保 Linux 不会因为隐藏窗口被当成退出。
func (c *controller) hideMainWindow() {
	if c.app == nil || c.app.Win == nil || c.quitting {
		return
	}
	c.app.Win.Hide()
}

// waylandSession 判断当前 Linux 会话是否 Wayland。只在 Linux 生效；其他
// 平台的 WAYLAND_DISPLAY 环境变量不应影响窗口行为。
func waylandSession() bool {
	return waylandSessionFor(runtime.GOOS, os.Getenv("WAYLAND_DISPLAY"), os.Getenv("XDG_SESSION_TYPE"))
}

// waylandSessionFor 是 waylandSession 的纯判断，便于测试三平台差异。
func waylandSessionFor(goos, display, sessionType string) bool {
	if goos != "linux" {
		return false
	}
	return display != "" || strings.EqualFold(sessionType, "wayland")
}

// quit 真正退出应用：先把状态写盘，再关掉弹窗与播放器。
func (c *controller) quit() {
	c.quitting = true
	// 退出时先停掉在线人数的轮询，免得关窗路上还在打接口、回调又踩到已销毁的窗口。
	c.stopOnlineViewersPoll()
	// 退出应用时只隐藏桌面字幕，保留用户的开关偏好；下次启动/播放时继续。
	c.hideDesktopLyrics()
	c.flushProgress(c.app.Pos) // 退出前把断点/进度补齐
	if c.media != nil {
		c.media.Close()
	}
	c.vid.Close()
	c.closeHLSSession()
	c.mp.Close()
	// 退出路径也不允许「关窗后状态还挂着播放中」：两个引擎都已经关了，
	// 主窗状态跟着落地（OnClose 可能已经写过一次，这里幂等收尾）。
	c.app.Playing = false
	c.setVideoAwake(false)
	c.setBackgroundRun(false)
	mygo.App.Quit()
}

// loadInteractionState 拉当前视频的互动状态（点赞 / 投币 / 收藏 / 关注）。
// 起播时调一次，让主区的按钮显示正确的激活态。
func (c *controller) loadInteractionState(info *view.Info) {
	if info == nil || info.Bvid == "" {
		return
	}
	bvid, aid, upMid := info.Bvid, info.Aid, info.OwnerMid
	// 请求代号：切歌后旧响应不得覆盖新视频的状态（原版 favoriteRequestIdRef）。
	c.app.InteractionReqID++
	reqID := c.app.InteractionReqID
	// 原版在 bvid/aid 变化时先把收藏状态置为「请求中」（isFavoriteUpdating），
	// 期间收藏键禁用 —— 否则会用上一条视频的收藏态去点，点到错的方向。
	c.app.FavPending = aid != 0
	c.app.Update(func() {})
	go func() {
		liked, _ := c.bl.HasLiked(bvid)
		coined := false
		if n, err := c.bl.HasCoin(bvid); err == nil && n > 0 {
			coined = true
		}
		faved, _ := c.bl.HasFavorite(aid)
		followed := false
		// 注意是视频的 UP 主（不是登录用户自己）。
		if upMid != 0 {
			if fs, err := c.bl.IsFollowing(int(upMid)); err == nil && fs != nil {
				followed = fs.IsFollowing
			}
		}
		c.app.Update(func() {
			if c.app.InteractionReqID != reqID {
				return // 已经切到下一条了，旧结果丢掉
			}
			c.app.Liked, c.app.Coined, c.app.Faved, c.app.Followed = liked, coined, faved, followed
			c.app.FavPending = false
		})
	}()
}

// loadComments 拉一页评论追加到列表（原版回复分页）。page 从 1 开始。
//
// 目标是**浏览中**的那条视频（原版 loadReplyList 读 videoInfo.aid），不是正在
// 播放的曲目：播放 A 时点列表卡片浏览 B，抽屉里的评论应当换成 B 的。
func (c *controller) loadComments(page int) {
	a := c.app
	t := danmakuTarget(a)
	if t == nil || t.Aid == 0 {
		return
	}
	aid := t.Aid
	requestID, ok := c.beginCommentsLoad(aid, page)
	if !ok {
		return
	}
	c.update(func() {})
	go func() {
		r, err := c.bl.GetReplyList(aid, page)
		c.update(func() { c.finishCommentsLoad(requestID, aid, page, r, err) })
	}()
}

// beginCommentsLoad 只拦住同一目标的重复请求，不能用全局 Loading 挡住换视频。
func (c *controller) beginCommentsLoad(aid int64, page int) (int, bool) {
	a := c.app
	if aid == 0 || (a.RepliesLoading && c.commentsLoadingAid == aid) {
		return c.commentsRequestID, false
	}
	if page > 1 && a.ReplyOid != aid {
		return c.commentsRequestID, false
	}
	c.commentsRequestID++
	c.commentsLoadingAid = aid
	a.RepliesLoading, a.RepliesLoadErr = true, false
	a.RepliesError = ""
	if page <= 1 {
		a.Comments = nil
		a.ReplyOid, a.ReplyPage, a.ReplyTotal = 0, 0, 0
		a.RepliesHasMore = false
	}
	return c.commentsRequestID, true
}

// finishCommentsLoad 在 UI 线程验收结果；首屏失败也保留可见错误与重试入口。
func (c *controller) finishCommentsLoad(requestID int, aid int64, page int, r *bilibili.ReplyList, err error) {
	if requestID != c.commentsRequestID {
		return
	}
	a := c.app
	a.RepliesLoading = false
	if target := danmakuTarget(a); target == nil || target.Aid != aid {
		return
	}
	if err == nil && r == nil {
		err = errors.New("评论接口返回空响应，请重试")
	}
	if err != nil {
		a.RepliesLoadErr = true
		a.RepliesError = actionFailText("评论加载", err)
		return
	}
	list := make([]view.Comment, 0, len(r.Items))
	for _, it := range r.Items {
		// 完整日期时间（原版 formatDate：`toLocaleString("zh-CN")`，
		// 形如 2023/11/15 06:13:20；见 view.FormatCommentTime）。
		timeText := view.FormatCommentTime(it.SendTime)
		cm := view.Comment{
			Content:  it.Content.Message,
			Likes:    int64(it.Like),
			Time:     timeText,
			SendTime: it.SendTime,
		}
		if m := toMap(it.Member); m != nil {
			cm.User = pickStr(m, "uname")
			cm.Avatar = pickStr(m, "avatar")
			cm.Level = int(pickInt(m, "level"))
			if li := subMap(m, "level_info"); li != nil {
				if lv := pickInt(li, "current_level"); lv > 0 {
					cm.Level = int(lv)
				}
			}
		}
		// 楼中楼预览只取前 3 条（原版如此），超出显示「查看更多回复...」。
		for i, rp := range it.Replies {
			sub := view.Comment{Content: rp.Content.Message, SendTime: rp.SendTime}
			if m := toMap(rp.Member); m != nil {
				sub.User = pickStr(m, "uname")
				sub.Level = int(pickInt(m, "level"))
			}
			if i < 3 {
				cm.Replies = append(cm.Replies, sub)
			} else {
				cm.RepliesMore = true
			}
		}
		list = append(list, cm)
	}
	// 上限：评论列表走虚拟化 ui.List（见 view.repliesBody），每帧只建可见
	// 那几行；上限现在主要约束内存驻留。超上限时从**头部**释放已读的那批
	//（见 retainComments）。
	a.Comments = retainComments(a.Comments, list, page, maxComments)
	a.ReplyOid = aid
	a.ReplyPage = page
	a.RepliesHasMore = r.HasMore
	a.ReplyTotal = r.TotalCount
}

// retainComments 把新拉到的一页评论并入已有列表，并裁到上限 limit。
//
// 评论按接口给的顺序排列（第 1 页在最前），翻页只往**尾部**追加更靠后的评论；
// 用户从上往下读，头部那批是已经读过的。所以超上限时要从**头部**释放，做成
// 「有界滑动窗口」：保留最近读到的 limit 条，尾部的新页一定进得来。
//
// 早前这里写反了（`a.Comments = a.Comments[:maxComments]`，截尾）：从第 7 页
// （每页 20 条，上限 120）起，每拉一页都会被立刻整页丢掉 —— 列表看上去
// 「加载不动」，而用户此时正停在底部，内容高度没变，自动翻页的「到底了」判据
// 一直成立，于是不停地重拉下一页（请求量随评论数无界增长，且新数据永远看不见）。
// 保留尾部、丢弃头部还与上限的目的自洽：每帧构建的行数恒为 limit。
//
// 返回值在发生丢弃时一定是**新数组**：直接切尾会共享底层数组，被丢掉的头部
// 评论（Comment 里是 string 与 []Comment，都是指针）仍被那块数组引用着，
// 等于没释放。pageNo <= 1 表示重新拉第一页，整表替换。
func retainComments(prev, page []view.Comment, pageNo, limit int) []view.Comment {
	if pageNo <= 1 {
		prev = nil
	}
	total := len(prev) + len(page)
	if total == 0 {
		return nil
	}
	keep := total
	if limit > 0 && total > limit {
		keep = limit
	}
	all := make([]view.Comment, 0, total)
	all = append(all, prev...)
	all = append(all, page...)
	if keep == total {
		return all
	}
	out := make([]view.Comment, keep)
	copy(out, all[total-keep:])
	return out
}

// switchDanmakuTab 切换「弹幕/评论」tab；切到评论时按需拉第一页。
func (c *controller) switchDanmakuTab(tab string) {
	a := c.app
	switch tab {
	case view.TabReply:
		if needLoadComments(a) {
			c.loadComments(1)
		}
	case view.TabDanmaku:
		// 跟随开关是持久偏好，不在切 tab 时强制打开。
	case view.TabChapters:
		c.ensureExtras()
	case view.TabSubtitle:
		c.ensureExtras()
		c.retrySubtitles()
	}
	a.Update(func() {})
}

// danmakuTarget 是弹幕 / 评论抽屉的数据来源：原版 loadDanmakuList /
// loadReplyList 都读 videoInfo（**浏览中**的那条），不是正在播放的曲目。
// Browse() 在没有浏览信息时回退到正在播放那条，所以「播放 == 浏览」的常见
// 路径不受影响；只有「播放 A、浏览 B」时抽屉才跟着 B（原版行为）。
func danmakuTarget(a *view.App) *view.Info {
	return a.Browse()
}

// needLoadDanmaku 报告弹幕是否需要为当前目标重拉：目标没有 cid、数据属于
// 别的视频、或还没拉过，都要拉（原版 loadDanmakuList 比 danmakuCid）。
func needLoadDanmaku(a *view.App) bool {
	t := danmakuTarget(a)
	return t != nil && t.Cid != 0 && (a.DanmakuCid != t.Cid || len(a.Danmaku) == 0)
}

// needLoadComments 同上（原版 loadReplyList 比 replyOid）。
func needLoadComments(a *view.App) bool {
	t := danmakuTarget(a)
	return t != nil && t.Aid != 0 && (a.ReplyOid != t.Aid || len(a.Comments) == 0)
}

// danmakuPrefetchCid 决定起播预取该拉哪条视频的弹幕。
//
// 抽屉（弹幕 / 评论）的数据来源是「浏览中」那条（danmakuTarget，原版
// videoInfo），所以预取也跟着它走：否则「播放 A、浏览 B」时预取的是 A，
// 用户打开抽屉（要 B）时这份数据会被请求代号随即丢弃，白跑一次请求
// （原版没有预取，不存在这个浪费）。
//
//   - hasBrowse 为假（还没浏览过任何视频，BrowseInfo 为 nil）：抽屉会回退到
//     正在播放那条，用 playingCid；
//   - hasBrowse 为真但 browseCid 为 0：浏览中那条拿不到 cid，抽屉本来也拉
//     不了弹幕，返回 0 表示不预取（退回 playingCid 只会再白拉一次）。
func danmakuPrefetchCid(browseCid int64, hasBrowse bool, playingCid int64) int64 {
	if !hasBrowse {
		return playingCid
	}
	return browseCid
}

// toViewSegments 把 bilibili 的跳过分段转成视图用的标记。
func toViewSegments(segs []bilibili.SponsorSegment) []view.Segment {
	out := make([]view.Segment, 0, len(segs))
	for _, s := range segs {
		out = append(out, view.Segment{Start: s.Start, End: s.End, VideoDuration: s.VideoDuration})
	}
	return out
}

// sponsorReason 把查询错误转成状态点 tooltip 里那段失败原因
// （原版 sponsorStatus.reason）。成功 / 无需查询时是空串。
func sponsorReason(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

// currentMedia 返回互动操作的目标：优先用主区正在展示的视频（a.Info，和原版
// videoInfo 的 bvid/aid 一致），没有就退回正在播放的那条。
func (c *controller) currentMedia() (bvid string, aid int64) {
	if a := c.app.Info; a != nil && a.Bvid != "" {
		return a.Bvid, a.Aid
	}
	if t := c.app.Current(); t != nil {
		return t.Bvid, t.Aid
	}
	return "", 0
}

// 原版 videoInfo / upVideoList 的点赞、投币、收藏、关注在**成功时也会弹一条
// toast**，类型与文案逐字如下：
//
//	点赞  成功  点赞成功 / 取消点赞成功      （videoInfo handleLike）
//	投币  成功  投币成功                     （videoInfo handleCoin）
//	      信息  已经投过币了（已投过再点）
//	收藏  成功  收藏成功 / 取消收藏成功      （videoInfo handleFavorite）
//	关注  成功  已关注 {UP 名} / 取消关注 {UP 名}（upVideoList）
//
// 原生版此前这些**成功路径全是静默的**（只翻图标 / 改状态），用户点完看不出
// 有没有生效；投币已投过时甚至一声不响（`coin` 直接 return）。失败提示里同样
// 静默的是关注：原来只 log。这里把文案集中成纯函数（同 upFollowSpec /
// followBlocked），便于无头测试钉住，也避免四处硬编码后再跑偏。
const (
	toastLikeOK      = "点赞成功"
	toastUnlikeOK    = "取消点赞成功"
	toastCoinOK      = "投币成功"
	toastCoinAlready = "已经投过币了"
	toastFavOK       = "收藏成功"
	toastUnfavOK     = "取消收藏成功"
)

// likeToastText 按「本次点击之前是否已点过赞」选文案。
func likeToastText(wasLiked bool) string {
	if wasLiked {
		return toastUnlikeOK
	}
	return toastLikeOK
}

// favToastText 按「本次点击之前是否已收藏」选文案。
func favToastText(wasFaved bool) string {
	if wasFaved {
		return toastUnfavOK
	}
	return toastFavOK
}

// followToastText 拼关注 / 取关的成功文案（原版带 UP 名）。
func followToastText(followed bool, name string) string {
	if followed {
		return "已关注 " + name
	}
	return "取消关注 " + name
}

// actionFailText 拼「X失败：原因」的失败提示。mygo 的用户可见失败提示统一用
// 全角冒号（原版是半角 + 空格），这里保持与本工程其余提示一致。
//
// 原因一律过 failReason：原始错误串只进日志，不进 toast（见那里的说明）。
func actionFailText(action string, err error) string {
	log.Printf("%s失败（原始错误：%v）", action, err)
	if r := failReason(err); r != "" {
		return action + "失败：" + r
	}
	return action + "失败"
}

// failReason 把一次请求失败翻成给用户看的一小段中文原因。
//
// 为什么需要它：原版（Tauri 版）前端只把 error 打进 console.error，toast 与
// 对话框里永远是固定中文文案（`src/pages/index.tsx` 里所有 `toast({content})`
// 都是常量）。原生版此前把 `err.Error()` 直接拼进 toast，于是网络一抖，用户
// 看到的是 `加载失败：Get "https://api.bilibili.com/x/...": dial tcp: lookup
// api.bilibili.com: no such host` 这种英文原始报错 —— 用户 2026-10-18 晚间③
// 明确要求「不要直接把英文类型的提示放出来」，这条现在统一在这里收口。
//
// 规矩（按顺序）：
//
//  1. 错误串本身已经是中文（我们自己的 API 层文案，如「未登录」「未找到相关视频」）
//     → 原样用：它本来就是写给用户看的，比任何归类都准；
//  2. 网络类特征（dial / timeout / EOF / TLS / 5xx …）→ 网络提示；
//  3. 登录类特征（unauthorized / 401 / 403）→ 登录提示；
//  4. 其余（JSON 解析、HTTP 状态、框架英文串）→ 通用「请稍后重试」。
//
// 返回值不带「失败」二字，由调用方拼；空错误返回空串。
func failReason(err error) string {
	if err == nil {
		return ""
	}
	raw := err.Error()
	if isUserFacingReason(raw) {
		return raw
	}
	lower := strings.ToLower(raw)
	for _, s := range []string{
		"dial ", "no such host", "timeout", "deadline", "connection", "connect",
		"eof", "tls", "network", "proxy", "unreachable", "reset by peer",
		"502", "503", "504", "i/o",
	} {
		if strings.Contains(lower, s) {
			return "网络连接异常，请检查网络后重试"
		}
	}
	for _, s := range []string{"unauthorized", "forbidden", "401", "403", "-101", "not login"} {
		if strings.Contains(lower, s) {
			return "请先登录后再试"
		}
	}
	return "请稍后重试"
}

// isUserFacingReason 判断一段错误文案是不是「我们自己的中文原因」：含 CJK 字符
// 且不含 ASCII 字母（数字/标点无所谓，如「上游返回 403」这种混排仍算我们自己的）。
// 含 "://" 的一律不算 —— 那是 URL，属于要藏起来的原始错误。
func isUserFacingReason(msg string) bool {
	if msg == "" || strings.Contains(msg, "://") {
		return false
	}
	hasCJK := false
	for _, r := range msg {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z':
			return false
		case unicode.Is(unicode.Han, r):
			hasCJK = true
		}
	}
	return hasCJK
}

func (c *controller) like() {
	bvid, _ := c.currentMedia()
	if bvid == "" {
		return
	}
	// 记下点击前的状态：请求回来时 a.Liked 可能已被别的路径改过。
	liked := c.app.Liked
	want := 1
	if liked {
		want = 2 // 2 表示取消点赞
	}
	go func() {
		if _, err := c.bl.LikeVideo(bvid, want); err != nil {
			c.app.NotifyType("error", actionFailText("点赞", err))
			return
		}
		c.app.Update(func() {
			c.app.Liked = !liked
			c.app.NotifyType("success", likeToastText(liked))
		})
	}()
}

// coinOutcome 是点投币键的三种归宿（见 coinOutcomeFor）。
type coinOutcome int

const (
	coinNoop    coinOutcome = iota // 没视频可投：什么都不做
	coinAlready                    // 已经投过币了：弹一条信息提示
	coinRequest                    // 正常投币（一次两币）
)

// coinOutcomeFor 决定点投币键该干什么。原版投币键只按「有没有视频」禁用，
// 已投过币时**仍可点**，点一下弹「已经投过币了」；原生版此前是静默 return，
// 键看着能点却毫无反应。抽出来便于无头测试。
func coinOutcomeFor(bvid string, coined bool) coinOutcome {
	if bvid == "" {
		return coinNoop
	}
	if coined {
		return coinAlready
	}
	return coinRequest
}

func (c *controller) coin() {
	bvid, _ := c.currentMedia()
	switch coinOutcomeFor(bvid, c.app.Coined) {
	case coinNoop:
		return
	case coinAlready:
		c.app.NotifyType("info", toastCoinAlready)
		return
	}
	go func() {
		// 原版投的是一次两币（handleCoin 传 multiply: 2），不是一币。
		if _, err := c.bl.CoinVideo(bvid, 2); err != nil {
			c.app.NotifyType("error", actionFailText("投币", err))
			return
		}
		c.app.Update(func() {
			c.app.Coined = true
			c.app.NotifyType("success", toastCoinOK)
		})
	}()
}

func (c *controller) favorite() {
	_, aid := c.currentMedia()
	// 请求中的连点直接用正在查/正在提交的状态拦掉（原版 isFavoriteUpdating）。
	if aid == 0 || c.app.FavPending {
		return
	}
	reqID := c.app.InteractionReqID
	c.app.FavPending = true
	c.app.Update(func() {})
	// 记下点击前的状态，成功文案与失败动作名都按它定向。
	wasFaved := c.app.Faved
	want := !wasFaved
	go func() {
		err := c.bl.SetFavorite(aid, want)
		c.app.Update(func() {
			// 提交期间切了歌：这次提交属于上一条，别把结果写过来。
			if c.app.InteractionReqID != reqID {
				return
			}
			c.app.FavPending = false
			if err == nil {
				c.app.Faved = want
				c.app.NotifyType("success", favToastText(wasFaved))
			}
		})
		if err != nil {
			c.app.NotifyType("error", actionFailText(eitherText(wasFaved, "取消收藏", "收藏"), err))
		}
	}()
}

// eitherText 是三元表达式的字符串版（cond 为真取 a，否则取 b）。名字避开
// cards.go 里已有的 pickStr（那是 map 取值）。
func eitherText(cond bool, a, b string) string {
	if cond {
		return a
	}
	return b
}

// followBlocked 报告这次关注请求是否应该被忽略：在 UP 空间里已经有一次
// 关注/取关在途时（UpFollowPending），连点忽略 —— 对应原版 upVideoList 的
// 关注键在 isCheckingFollow / isFollowingLoading 时禁用。抽成纯函数便于单测。
func followBlocked(up, pending bool) bool { return up && pending }

// follow 关注 / 取关。
//
// 注意 mid 是**被关注的人**：UP 空间抽屉里是那个 UP 主，否则是当前视频的
// UP 主（a.Info.OwnerMid）。原来这里读的是本地存的 mid —— 那是我自己的
// mid，等于在关注自己。
func (c *controller) follow() {
	a := c.app
	var mid int64
	up := false
	if a.Drawer == view.DrawerUp && a.UpMid != 0 {
		mid, up = a.UpMid, true
	} else if a.Info != nil {
		mid = a.Info.OwnerMid
	}
	// 关注方向要在 mid 判空之前定下来，才能给出原版那种「无法关注 / 无法
	// 取消关注该UP主」的定向提示。
	want := !a.Followed
	if up {
		want = !a.UpFollowed
	}
	if mid == 0 {
		a.NotifyType("error", eitherText(want, "无法关注该UP主", "无法取消关注该UP主"))
		return
	}
	// 已经有一次关注/取关在途：连点忽略（原版关注键在 isFollowingLoading 时禁用，
	// 否则 follow + unfollow 会各发一次请求，状态来回跳）。
	if followBlocked(up, a.UpFollowPending) {
		return
	}
	// 成功提示里的 UP 名：UP 空间抽屉里是抽屉那个，否则是当前视频的 UP 主。
	name := a.UpName
	if !up && a.Info != nil {
		name = a.Info.OwnerName
	}
	if up {
		a.UpFollowPending = true
	}
	go func() {
		var err error
		if want {
			_, err = c.bl.Follow(int(mid))
		} else {
			_, err = c.bl.Unfollow(int(mid))
		}
		fail := eitherText(want, "关注", "取消关注")
		c.app.Update(func() {
			if up {
				c.app.UpFollowPending = false
			}
			if err != nil {
				// 此前只 log，用户点了关注却看不到任何反馈。
				c.app.NotifyType("error", actionFailText(fail, err))
				return
			}
			c.app.Followed = want
			c.app.UpFollowed = want
			c.app.NotifyType("success", followToastText(want, name))
		})
	}()
}

// ---------------------------------------------------------------- UP 空间 / 合集

// openUp 打开某个 UP 主的空间：拉视频列表、合集列表和关注状态。
// 同一个 UP 的同一 tab 再次打开（或上次请求仍在途）时复用现有列表；
// 换 UP / 换 tab / 换账号则重新拉第一页。
func (c *controller) openUp(mid int64, name string) {
	a := c.app
	a.UpMid, a.UpName = mid, name
	a.Drawer = view.DrawerUp
	ctx := a.ListContext(view.DrawerUp)
	upList := a.ListFor(view.DrawerUp)
	if !upList.NeedsLoad(ctx) {
		return
	}
	a.UpOffset = ""
	a.SeriesList = nil
	browseGen := a.BrowseGeneration
	// 先让列表 loader 发起首页（会推进 List.Gen），辅助信息必须带着同一个
	// 上下文 / 代号回来；否则 A→B→A 或刷新后旧关注/合集响应会覆盖新数据。
	fetchSeries := a.UpTab != view.UpTabSeries
	if a.UpTab == view.UpTabSeries {
		c.loadUpSeries(mid)
	} else {
		c.loadUpVideos(mid, "", true)
	}
	listGen := upList.Gen
	c.update(func() {})
	c.loadUpFollow(mid, upList, ctx, listGen, browseGen)
	if fetchSeries {
		c.loadUpSeriesAux(mid, upList, ctx, listGen, browseGen)
	}
}

// loadUpFollow 查 UP 关注状态。发起时捕获列表上下文 / 代号与账号代号；
// pending 由这里置位，只有仍然属于当前列表的响应才能清除（旧响应被拒时
// 新请求的响应会负责收尾）。
func (c *controller) loadUpFollow(mid int64, list *view.List, ctx string, gen, browseGen int) {
	c.app.UpFollowPending = true
	go func() {
		st, err := c.bl.IsFollowing(int(mid))
		c.update(func() { c.completeUpFollow(mid, list, ctx, gen, browseGen, st, err) })
	}()
}

// completeUpFollow 是关注状态响应的生产落地逻辑，抽出来便于在无窗口测试里
// 直接验证陈旧代号的拒绝与 pending 清理。
func (c *controller) completeUpFollow(mid int64, list *view.List, ctx string, gen, browseGen int, st *bilibili.FollowStatus, err error) bool {
	if !c.upAuxCurrent(mid, list, ctx, gen, browseGen) {
		return false
	}
	a := c.app
	a.UpFollowPending = false
	if err == nil && st != nil {
		a.UpFollowed = st.IsFollowing
		a.UpFans = st.Follower
	}
	return true
}

// loadUpSeriesAux 是「视频 tab 也顺手拉合集列表」的辅助请求（合集 tab 自己
// 走 loadUpSeries）。它和 tab 切换共用同一份 List.Gen 验收。
func (c *controller) loadUpSeriesAux(mid int64, list *view.List, ctx string, gen, browseGen int) {
	go func() {
		series, _ := c.bl.GetSeriesList(int(mid))
		out := make([]view.Series, 0, len(series))
		for _, it := range series {
			m := toMap(it)
			out = append(out, view.Series{
				ID:    pickInt(m, "season_id", "id"),
				Title: pickStr(m, "name", "title"),
				Count: pickInt(m, "total"),
			})
		}
		c.update(func() { c.completeUpSeries(mid, list, ctx, gen, browseGen, out) })
	}()
}

// completeUpSeries 落地合集列表；与视频 tab 的辅助请求、合集 tab 的 loader
// 共用同一套新鲜度校验。
func (c *controller) completeUpSeries(mid int64, list *view.List, ctx string, gen, browseGen int, series []view.Series) bool {
	if !c.upAuxCurrent(mid, list, ctx, gen, browseGen) {
		return false
	}
	c.app.SeriesList = series
	return true
}

// upHasMore 判定 UP 空间视频列表这一页之后还能不能续。
//
// 原版 upVideoList 的滚动到底判据是 `bottom && upVideoList.offset`（不看
// has_more）：接口在某些账号 / UP 主下把 has_more 报成 false，但 offset 仍是
// 有效游标 —— 只信 has_more 会让列表永远停在第 1 页（用户 2026-10-18 报
// 「UP 主空间视频列表只加载了第 1 页」）。同时防「游标原地踏步」的请求风暴：
// 续页游标没前进就当到底了。
func upHasMore(apiHasMore bool, nextOffset, askedOffset string) bool {
	if apiHasMore {
		return true
	}
	return nextOffset != "" && nextOffset != askedOffset
}

// upPageReplaces 报告这一批 UP 视频卡片是「首屏整批替换」还是「翻页追加」。
//
// 不能只看 offset 是否为空：游标为空时接口仍可能报 has_more（或我们为首屏
// 兜底再试一页），第二次请求的 offset 同样是空 —— 若继续按首屏替换，旧的
// 卡片会被换掉、added 重新变成满页，HasMore 永远真，滚到底就会无限请求。
// 列表已经有卡片时一律追加，重复项由 setCards 的 Bvid 去重挡掉，added=0
// 自然把 HasMore 关掉。
func upPageReplaces(offset string, existing int) bool {
	return offset == "" && existing == 0
}

// loadUpVideos 拉 UP 空间「视频」tab 的一页（旧版用 offset 翻页，不是页码）。
// mid 由调用方在主线程取好传进来，不在网络 goroutine 里读界面状态。
// fresh 表示这次是首页（打开 / 刷新），即使 offset 为空也不是「续页」：
// 续页在游标为空时仍可能发生，不能靠 offset 判首页。
func (c *controller) loadUpVideos(mid int64, offset string, fresh bool) {
	a := c.app
	list := a.ListFor(view.DrawerUp)
	ctx := a.ListContext(view.DrawerUp)
	var gen int
	if fresh {
		gen = list.BeginFirstPage(ctx)
	} else {
		var ok bool
		gen, ok = list.BeginNextPage(ctx)
		if !ok {
			return
		}
	}
	browseGen := a.BrowseGeneration
	c.update(func() {})

	go func() {
		l, err := c.bl.GetUpVideoList(int(mid), offset)
		c.update(func() {
			if !c.acceptListResult(list, ctx, gen, browseGen, fresh, err == nil) {
				return
			}
			if err != nil {
				c.listLoadFailed(list, !fresh, "加载", err)
				return
			}
			cards := toUpCards(l.Items)
			replace := upPageReplaces(offset, len(list.Cards))
			added := setCards(list, cards, replace)
			// 原版 upVideoList 的续页判据只看「还有没有 offset」，我们的
			// upHasMore 已覆盖 has_more=false 但游标前进的情况。这里再加一条
			// 首屏兜底：第一页确实带来了新卡就先允许再试一页 —— 用户报的
			// 「UP 空间不自动加载」可能是首屏 has_more/offset 恰好都为空；
			// 下一次仍取到同一页时 added=0 会立刻停住，不会无限循环。
			more := upHasMore(l.HasMore, l.Offset, offset)
			if offset == "" && added > 0 {
				more = true
			}
			if added == 0 || len(cards) == 0 {
				more = false
			}
			list.HasMore = more
			a.UpOffset = l.Offset
			list.LoadErr = false
			a.Status = fmt.Sprintf("%d 条", len(list.Cards))
		})
	}()
}

// loadUpSeries 拉 UP 主的合集列表（UP 空间的「合集」tab）。
func (c *controller) loadUpSeries(mid int64) {
	a := c.app
	list := a.ListFor(view.DrawerUp)
	ctx := a.ListContext(view.DrawerUp)
	gen := list.BeginFirstPage(ctx)
	a.SeriesList = nil
	browseGen := a.BrowseGeneration
	c.update(func() {})

	go func() {
		series, err := c.bl.GetSeriesList(int(mid))
		out := make([]view.Series, 0, len(series))
		for _, it := range series {
			m := toMap(it)
			out = append(out, view.Series{
				ID:    pickInt(m, "season_id", "id"),
				Title: pickStr(m, "name", "title"),
				Count: pickInt(m, "total"),
			})
		}
		c.update(func() {
			if !c.acceptListResult(list, ctx, gen, browseGen, true, err == nil) {
				return
			}
			if err != nil {
				c.listLoadFailed(list, false, "加载", err)
				return
			}
			c.completeUpSeries(mid, list, ctx, gen, browseGen, out)
		})
	}()
}

// selectSeries 选一个合集：拉它的视频列表（旧版 selectSeries 走的就是这个）。
// 同一个合集已在加载 / 已有内容时不再重拉；换 id 才显式回第一页。
func (c *controller) selectSeries(id int64) {
	a := c.app
	a.SeriesID = id
	list := a.ListFor(view.DrawerSeries)
	if list.NeedsLoad(a.ListContext(view.DrawerSeries)) {
		c.loadSeriesVideos(id, 1)
	}
}

// loadSeriesVideos 拉某个合集的视频列表。id / upName 显式传入或提前取好，
// 不在网络 goroutine 里读界面状态。
func (c *controller) loadSeriesVideos(id int64, page int) {
	a := c.app
	list := a.ListFor(view.DrawerSeries)
	ctx := a.ListContext(view.DrawerSeries)
	firstPage := page <= 1
	var gen int
	if firstPage {
		gen = list.BeginFirstPage(ctx)
	} else {
		var ok bool
		gen, ok = list.BeginNextPage(ctx)
		if !ok {
			return
		}
	}
	browseGen := a.BrowseGeneration
	mid, upName := a.UpMid, a.UpName
	c.update(func() {})

	go func() {
		archives, err := c.bl.GetSeriesVideos(int(mid), int(id), page)
		c.update(func() {
			if !c.acceptListResult(list, ctx, gen, browseGen, firstPage, err == nil) {
				return
			}
			if err != nil {
				c.listLoadFailed(list, page > 1, "加载", err)
				return
			}
			cards := make([]view.Card, 0, len(archives))
			for _, ar := range archives {
				cards = append(cards, seriesCard(ar, upName))
			}
			// setCards 返回的是**裁头前**实际新增数；不能用
			// len(list.Cards)-before：封顶后每页一边追加一边裁头，总长度
			// 不变，added 会被算成 0，于是第 7 页左右把 HasMore 永久关掉
			//（用户报的「加载到一定页码后停止自动加载」）。
			added := setCards(list, cards, page <= 1)
			list.Page = page
			// 合集接口 page_size=30，但**不能**用「不足 30 条就到底」判定：
			// 接口偶尔忽略 page_size（返回更少）或某页刚好被过滤掉几条，会
			// 让列表永远停在第 1 页（用户 2026-10-18 报「合集同样检查」）。
			// 与原版 seriesList 一致：只要这一页还带回视频就允许再翻一页；
			// 同时用「本页没追加任何新卡片」兜住接口重复返回同一页的死循环。
			list.HasMore = added > 0 && len(archives) > 0
			list.LoadErr = false
			a.Status = fmt.Sprintf("%d 条", len(list.Cards))
		})
	}()
}

// seriesCard 把合集接口的一条 archive 转成卡片（原版 seriesList 的 ListCard）。
//
// 原版 fields 是 `[views, pubdate]`：**没有作者列**（合集里的视频都属同一个
// UP，作者冗余），此前这里只填了 Views / Duration，漏了 Pubdate —— 合集卡片
// 的 meta 行因此只剩播放量，发布时间空着。补上 relTime（原版对 pubdate 走
// formatRelativeTime）。Up 留空让 meta 行自动隐去作者列。
func seriesCard(ar bilibili.SeriesVideosResponse_Archive, upName string) view.Card {
	return view.Card{
		Bvid:     ar.Bvid,
		Cover:    ar.Pic,
		Title:    ar.Title,
		Duration: fmtDur(int64(ar.Duration)),
		Views:    fmtViews(int64(ar.Stat.View)),
		Pubdate:  relTime(int64(ar.Pubdate)),
		Track: view.Track{
			Aid: int64(ar.Aid), Bvid: ar.Bvid, Title: ar.Title,
			Up: upName, Cover: ar.Pic, Duration: int64(ar.Duration),
		},
	}
}

// removeWatchLater 把一条从「稍后再看」移除，然后刷新列表。
// 请求中的 aid 置灰防连点（原版 pendingAids）。
func (c *controller) removeWatchLater(aid int64) {
	if aid == 0 || c.app.WLRemovePending[aid] {
		return
	}
	if c.app.WLRemovePending == nil {
		c.app.WLRemovePending = map[int64]bool{}
	}
	c.app.WLRemovePending[aid] = true
	c.app.Update(func() {})

	go func() {
		err := c.bl.RemoveFromWatchLater(aid)
		c.app.Update(func() {
			delete(c.app.WLRemovePending, aid)
			if err != nil {
				c.app.NotifyType("error", actionFailText("移除", err))
				return
			}
			c.app.Notify("已从稍后再看移除")
			c.reload()
		})
	}()
}

// toggleIncognito 切换隐身模式并落盘（原版 localStorage 的 incognitoMode）。
// 打开后不读也不写云端播放记录与进度，只用本地断点。
func (c *controller) toggleIncognito() {
	c.app.Incognito = !c.app.Incognito
	_ = c.kv.SetString("incognito", map[bool]string{true: "true", false: "false"}[c.app.Incognito])
	c.app.Update(func() {})
}

// setMainWindowCentered 把主窗一次性设为 800×600 并在当前显示器工作区居中。
// 返回 false 表示拿不到窗口/显示器信息，调用方退回 SetSize + Center。
func (c *controller) setMainWindowCentered() bool {
	if c.app == nil || c.app.Win == nil {
		return false
	}
	displays := mygo.Screen.Displays()
	areas := make([]screenArea, 0, len(displays))
	for _, d := range displays {
		areas = append(areas, screenArea{d.WorkArea.X, d.WorkArea.Y, d.WorkArea.Width, d.WorkArea.Height})
	}
	b, ok := centeredBounds(c.app.Win.Bounds(), mainWidth, mainHeight, areas)
	if !ok {
		return false
	}
	c.app.Win.SetBounds(b)
	return true
}

// centeredBounds 是 setMainWindowCentered 的纯逻辑：在当前窗口所在显示器
// （与窗口重叠面积最大；没有重叠就取中心点最近）的工作区里居中 target 尺寸。
// 输出一次带上位置和尺寸，供 Win.SetBounds 单次提交。
func centeredBounds(cur mygo.Rectangle, width, height int, areas []screenArea) (mygo.Rectangle, bool) {
	if len(areas) == 0 {
		return mygo.Rectangle{}, false
	}
	best, bestOverlap := 0, -1
	cx, cy := cur.X+cur.Width/2, cur.Y+cur.Height/2
	for i, a := range areas {
		ox := min(cur.X+cur.Width, a.X+a.W) - max(cur.X, a.X)
		oy := min(cur.Y+cur.Height, a.Y+a.H) - max(cur.Y, a.Y)
		overlap := 0
		if ox > 0 && oy > 0 {
			overlap = ox * oy
		}
		if overlap > bestOverlap {
			best, bestOverlap = i, overlap
		}
	}
	if bestOverlap <= 0 {
		// 没有重叠（例如迷你窗在屏幕外）：取中心点最近的可用区。
		bestDist := int(^uint(0) >> 1)
		for i, a := range areas {
			x := min(max(cx, a.X), a.X+a.W)
			y := min(max(cy, a.Y), a.Y+a.H)
			d := (cx-x)*(cx-x) + (cy-y)*(cy-y)
			if d < bestDist {
				best, bestDist = i, d
			}
		}
	}
	a := areas[best]
	return mygo.Rectangle{
		X:     a.X + max(0, (a.W-width)/2),
		Y:     a.Y + max(0, (a.H-height)/2),
		Width: width, Height: height,
	}, true
}

// setMini 切换迷你模式：换界面 + 调整窗口尺寸与置顶，并记忆迷你窗位置。
//
// 进入时先置在途闸门兼作防重入（原版 `setIsWindowControlPending(true)` +
// `windowModeChangingRef`）：mygo 的 `Win.SetSize/SetPosition/Update` 都是
// `onMain` 排队投递（Update 立即返回，不等帧），所以「在途」= 从本函数返回到
// 排队的那一帧真正跑完这段期间。期间再来的点击直接忽略，迷你窗那两颗窗口
// 控制键也按原版 `button:disabled` 渲染。
func (c *controller) setMini(on bool) {
	if !c.winGate.begin() {
		return
	}
	c.app.WindowControlPending = true
	a := c.app
	a.Mini = on
	// 窗口不存在（无头测试）时只切状态，不碰窗口与轮询：真机上窗口一定在。
	if a.Win == nil {
		if !on {
			a.Pinned = false
		}
		c.finishWinControl()
		return
	}
	if on {
		// 进迷你前先把主窗位置存一次：轮询最多慢 1 秒，刚拖完就切模式时
		// 不能把最后这段位移丢掉（它决定退出迷你后回到哪）。窗口还没
		// 显示（如 -mini 启动）时不存：那时读到的是平台的初始摆放，
		// 不是用户的选择。
		if a.Win.IsVisible() {
			c.saveWindowPos(prefMainPos)
		}
		c.stopWindowPosPoll()
		w, h := view.MiniSize()
		a.Win.SetSize(w, h)
		// 恢复上次的迷你窗位置（原版 miniWindowPosition）；不在任何屏幕里就夹回来。
		if x, y, ok := c.savedWindowPos(prefMiniPos, w, h); ok {
			a.Win.SetPosition(x, y)
		}
		// 迷你窗默认**不**置顶（原版 isMiniPinned 初始 false，进迷你模式
		// 也不调 set_window_always_on_top）；置顶由窗口上那颗图钉控制。
		a.Win.SetAlwaysOnTop(a.Pinned)
		c.startWindowPosPoll()
	} else {
		c.stopWindowPosPoll()
		// 退出迷你模式：尺寸和位置必须在**一次** SetBounds 里提交。此前是先
		// SetSize 再 Center，两次 SetWindowPos 之间 DWM 可能先呈现「变大的旧位置」，
		// 用户看到的就是「先切换再居中」（Tauri issue #35 同源）。拿不到屏幕
		// 信息（无头/远程）时才退回两次调用。
		//
		// 落点是上次主窗的位置（浮窗用户已经把它摆好了），没有记录才居中。
		if !c.restoreMainWindow() {
			a.Win.SetSize(mainWidth, mainHeight)
			a.Win.Center()
		}
		a.Win.SetAlwaysOnTop(false)
		a.Pinned = false
		c.startWindowPosPoll()
	}
	c.finishWinControl()
}

// restoreMainWindow 把主窗恢复到上次的位置与尺寸（一次 SetBounds 提交，
// 避免「先变大、再挪位」的闪烁）；没有记录或拿不到屏幕信息时退回居中。
func (c *controller) restoreMainWindow() bool {
	if c.app == nil || c.app.Win == nil {
		return false
	}
	if x, y, ok := c.savedWindowPos(prefMainPos, mainWidth, mainHeight); ok {
		c.app.Win.SetBounds(mygo.Rectangle{X: x, Y: y, Width: mainWidth, Height: mainHeight})
		return true
	}
	return c.setMainWindowCentered()
}

// windowPosKey 返回当前模式该用的位置记忆键（主窗 / 迷你窗各一份）。
func (c *controller) windowPosKey() string {
	if c.app != nil && c.app.Mini {
		return prefMiniPos
	}
	return prefMainPos
}

// saveWindowPos 把窗口当前位置写进 key（轮询与切迷你前的手动存点共用）。
func (c *controller) saveWindowPos(key string) {
	if c.app == nil || c.app.Win == nil || c.kv == nil || key == "" {
		return
	}
	x, y := c.app.Win.Position()
	_ = c.kv.SetString(key, fmt.Sprintf("%d,%d", x, y))
}

// savedWindowPos 读出存盘的窗口位置，并夹到已连接屏幕的可用区内；
// 没有记录 / 格式坏掉时 ok=false，由调用方决定居中还是留在原地。
func (c *controller) savedWindowPos(key string, w, h int) (x, y int, ok bool) {
	if c.kv == nil {
		return 0, 0, false
	}
	x, y, ok = parseWindowPos(c.kv.String(key))
	if !ok {
		return 0, 0, false
	}
	x, y = clampToDisplays(x, y, w, h)
	return x, y, true
}

// parseWindowPos 解析存盘的 "x,y"（允许负坐标），拆成纯函数便于单测。
func parseWindowPos(s string) (x, y int, ok bool) {
	xs, ys, found := strings.Cut(strings.TrimSpace(s), ",")
	if !found {
		return 0, 0, false
	}
	xi, err := strconv.Atoi(strings.TrimSpace(xs))
	if err != nil {
		return 0, 0, false
	}
	yi, err := strconv.Atoi(strings.TrimSpace(ys))
	if err != nil {
		return 0, 0, false
	}
	return xi, yi, true
}

// clampToDisplays 把窗口位置夹到连接的屏幕里（原版多屏救援逻辑的简化版）：
// 目标点还在某块屏的可用区里就原样保留（含用户刻意放在边上的情况），
// 否则夹到最近那块屏，并保证整个 w×h 窗口在屏内。
func clampToDisplays(x, y, w, h int) (int, int) {
	displays := mygo.Screen.Displays()
	areas := make([]screenArea, 0, len(displays))
	for _, d := range displays {
		areas = append(areas, screenArea{d.WorkArea.X, d.WorkArea.Y, d.WorkArea.Width, d.WorkArea.Height})
	}
	return clampToAreas(x, y, w, h, areas)
}

// screenArea 是一块屏幕的可用区（抽出来是为了能单测夹取逻辑）。
type screenArea struct{ X, Y, W, H int }

// clampToAreas 是 clampToDisplays 的纯逻辑版。
func clampToAreas(x, y, w, h int, areas []screenArea) (int, int) {
	if len(areas) == 0 {
		return x, y
	}
	clamp := func(v, lo, hi int) int {
		if hi < lo {
			hi = lo
		}
		if v < lo {
			return lo
		}
		if v > hi {
			return hi
		}
		return v
	}
	for _, a := range areas {
		// 左上角在可用区内就原样恢复（保留用户刻意挂在屏幕边缘的姿势）。
		if x >= a.X && x < a.X+a.W && y >= a.Y && y < a.Y+a.H {
			return x, y
		}
	}
	best := areas[0]
	bestDist := int(^uint(0) >> 1)
	for _, a := range areas {
		cx := clamp(x, a.X, a.X+a.W)
		cy := clamp(y, a.Y, a.Y+a.H)
		dx, dy := x-cx, y-cy
		if dist := dx*dx + dy*dy; dist < bestDist {
			bestDist, best = dist, a
		}
	}
	return clamp(x, best.X, best.X+max(0, best.W-w)), clamp(y, best.Y, best.Y+max(0, best.H-h))
}

// startWindowPosPoll 每秒读一次窗口位置，变了就落盘。mygo 的 OnMove 在
// Wayland 上不一定触发（顶层位置由合成器管理），所以这里保留轮询兜底；
// 只在该窗口可见时跑（最小化 / 隐藏到托盘时停，避免把 -32000 之类
// 的占位坐标当成用户选择存下来）。
func (c *controller) startWindowPosPoll() {
	// 没有窗口（无头测试）就没有位置可轮询 —— 而且轮询体里会调 Window.Position()。
	if c.app == nil || c.app.Win == nil || c.kv == nil {
		return
	}
	c.stopWindowPosPoll()
	key := c.windowPosKey()
	stop := make(chan struct{})
	c.posPoll = stop
	go func() {
		t := time.NewTicker(time.Second)
		defer t.Stop()
		last := c.kv.String(key)
		for {
			select {
			case <-stop:
				return
			case <-t.C:
			}
			x, y := c.app.Win.Position()
			p := fmt.Sprintf("%d,%d", x, y)
			if p != last {
				last = p
				_ = c.kv.SetString(key, p)
			}
		}
	}()
}

func (c *controller) stopWindowPosPoll() {
	if c.posPoll != nil {
		close(c.posPoll)
		c.posPoll = nil
	}
}

// togglePin 切换迷你窗的置顶。与 setMini 同一套在途标志（原版
// toggleMiniAlwaysOnTop 同样用 isWindowControlPending + ref 防重入）。
func (c *controller) togglePin() {
	if !c.winGate.begin() {
		return
	}
	c.app.WindowControlPending = true
	c.app.Pinned = !c.app.Pinned
	if c.app.Win != nil {
		c.app.Win.SetAlwaysOnTop(c.app.Pinned)
	}
	c.finishWinControl()
}

// setVideoPinned 记下视频窗的置顶状态并落盘（键 videoPinned）。
//
// 视频窗里的图钉已经在窗口侧把 always-on-top 改掉了（view.VideoChrome 的
// togglePin），这里是同一个事实源的**主窗一侧**：与迷你模式的 Pinned 不同，
// 视频窗的置顶要跟着用户走（下次开视频仍是置顶），所以它落盘；迷你模式那颗
// 退出迷你模式就复位（主窗正常尺寸不该常驻置顶），不落盘，两套语义各记各的。
func (c *controller) setVideoPinned(on bool) {
	if c.app != nil {
		c.app.VideoPinned = on
	}
	if c.kv != nil {
		_ = c.kv.SetString(prefVideoPinned, strconv.FormatBool(on))
	}
}

// winGate 是窗口操作的**在途闸门**：它一个东西干两件事，对应原版的两个状态——
//
//	防重入（原版 windowModeChangingRef）：已在途时再来的点击／第二次调用直接忽略
//	禁用态源（原版 isWindowControlPending）：闸门置位期间迷你窗那两颗窗口控制键
//	    按 `button:disabled` 渲染（opacity .34、没有按压缩放/悬停高光/焦点环）
//
// 它只在主线程（帧里）读写，所以不需要锁。
type winGate struct{ pending bool }

// begin 尝试进入一次窗口操作：已在途时返回 false（调用点直接放弃这次操作），
// 否则置位并返回 true。
func (g *winGate) begin() bool {
	if g.pending {
		return false
	}
	g.pending = true
	return true
}

// end 复位闸门（原版 finally 里的 setIsWindowControlPending(false)）。
func (g *winGate) end() {
	g.pending = false
}

// finishWinControl 退出一次窗口操作：有窗口时把闸门与禁用态的复位排进下一帧
// （排在本次操作已经投递的所有窗口调用之后，原版 await + finally 的同效果），
// 没有窗口（无头测试）时当帧复位，免得标志永远挂着。
//
// 事件循环已经停掉时那一条 Update 会被丢弃（postMain 返回 false），标志就留在
// 置位态 —— 但那时应用正在退出，没有下一次点击，与原来「Update 丢掉、这一帧
// 不刷」是同一类无害情形。
func (c *controller) finishWinControl() {
	reset := func() {
		c.winGate.end()
		c.app.WindowControlPending = false
	}
	if c.app.Win == nil {
		reset()
		return
	}
	c.app.Update(reset)
}

// 播放队列的落盘与启动恢复已移除：用户明确要求去掉「启动时恢复上次
// 播放项」（原版也不在启动时自动恢复播放）。

// ---------------------------------------------------------------- 列表

// maxRetainedCards 是单个列表在内存里保留的卡片上限：超出后从头部释放
// （有界滑动窗口），避免长列表无限增长（原版 listRetention.ts 的同名上限）。
//
// 取值与原版逐值一致：`LIST_RETENTION_CAP = 128`（main:src/lib/listRetention.ts:21，
// 原版轮 25 把它从 160 收到 128，理由「头部释放配合下长期滚动不受影响，但单个
// 列表驻留的条目 / 解码封面位图更少」）。原生版此前停在 160 —— 每个列表比原版
// 多留 25% 的卡片（每张带封面/头像地址、标题与元信息字符串、Track 结构）。
// 用户 2026-10-18 晚间 ⑥ 的第一诉求是内存，这里没有理由比原版更松。
//
// 头部释放不会让视口跳动：抽屉网格的 ListState 都设了 Key（drawer.go:1557 /
// :2640、playlist.go:148），框架按 key 认锚点行，行数在上方增减时会把已量
// 行高整体平移（mygo ui/list.go:sync 的 heights.shift(j-anchor)）。
const maxRetainedCards = 128

// cardRetentionAlign 是封顶裁头时的对齐粒度。卡片网格按窗口宽度是 2 列
// （<640）或 3 列（≥640），6 是两者的最小公倍数：一次裁掉 6 的整数倍，
// 旧的首行卡片在新列表里仍然落在**行首**，虚拟列表按 Bvid 找锚点才能命中，
// 视口不会因为裁头而钉在底部。只裁 2/3 的非整行会让旧行首落到新行的中间，
// 行键找不到，autoLoadLatched 就永远松不开（用户报的「加载一页后立即又停」）。
const cardRetentionAlign = 6

// retentionDrop 返回从头部释放多少条卡片：至少溢出 maxRetainedCards 的部分，
// 再向上取整到 cardRetentionAlign 的倍数。返回 0 表示不用裁。
func retentionDrop(n, cap int) int {
	over := n - cap
	if over <= 0 {
		return 0
	}
	if r := over % cardRetentionAlign; r != 0 {
		over += cardRetentionAlign - r
	}
	return min(over, n)
}

// setSectionCards 对一次性返回全集的稍后再看不裁头：它没有下一页，
// 超过 128 条时套用滑动窗口会直接丢掉用户还没看过的条目。
// 封面仍由虚拟网格按可见范围加载，其余分页分区保持原有内存上限。
func setSectionCards(list *view.List, cards []view.Card, replace bool, section, histTab string) int {
	if section != "watchlater" && !(section == "history" && histTab == view.HistWatchLater) {
		return setCards(list, cards, replace)
	}
	list.Cards = dedupeCards(nil, cards)
	list.ResetGrid()
	list.Trimmed, list.Dropped = 0, false
	return len(list.Cards)
}

// setCards 写入列表卡片：replace 为真时替换，否则追加；无论哪种都保持上限。
// 返回**实际新增**的卡片数（append 时按 Bvid 去重；重复页/接口同一页返回
// 两次时调用方据此停住翻页，避免「滚到底 → 追加重复项 → 永远还有更多」）。
func setCards(list *view.List, cards []view.Card, replace bool) int {
	added := 0
	if replace {
		list.Cards = dedupeCards(nil, cards)
		added = len(list.Cards)
		// 整批替换（换关键词 / 刷新 / 换抽屉）时把虚拟网格的滚动复位到顶；
		// 追加翻页不动它，锚点跟着旧内容。新的一批是完整首页，Dropped
		// 不再成立（除非下面这一批自己又超了上限）。
		list.ResetGrid()
		list.Trimmed = 0
		list.Dropped = false
	} else {
		before := len(list.Cards)
		list.Cards = dedupeCards(list.Cards, cards)
		added = len(list.Cards) - before
	}
	if drop := retentionDrop(len(list.Cards), maxRetainedCards); drop > 0 {
		// 复制保留的尾部到一个新底层数组：直接 `Cards = Cards[drop:]` 会让
		// 旧底层数组继续挂着被裁掉那批卡片的封面 / 标题 / Track 字符串。
		// 只差 128 条的量级，不差这一次拷贝。
		kept := make([]view.Card, len(list.Cards)-drop)
		copy(kept, list.Cards[drop:])
		list.Cards = kept
		// 记下「头部被释放过」：合集「播放全部」会据此判断能不能拿这份
		// 卡片当「已加载的全集」用（丢了头部就只能从第 1 页重拉）。
		list.Dropped = true
		// 让视图下一帧把滚动位置同步上移。累计（同一帧内可能连加两次）。
		list.Trimmed += drop
	}
	return added
}

// dedupeCards 把 extra 追加到 base，跳过 Bvid 已存在的卡片（Bvid 为空时
// 无法判重，照常追加）。替换与追加走同一条去重规则，避免接口重试/翻页把
// 同一张卡塞两次。
func dedupeCards(base, extra []view.Card) []view.Card {
	seen := make(map[string]struct{}, len(base)+len(extra))
	for _, c := range base {
		if c.Bvid != "" {
			seen[c.Bvid] = struct{}{}
		}
	}
	out := make([]view.Card, 0, len(base)+len(extra))
	out = append(out, base...)
	for _, c := range extra {
		if c.Bvid != "" {
			if _, ok := seen[c.Bvid]; ok {
				continue
			}
			seen[c.Bvid] = struct{}{}
		}
		out = append(out, c)
	}
	return out
}

// update 把状态变更送回界面线程。调用方必须是已经完成窗口装配的生产路径；
// 单测不要靠它直接跑网络 loader（没有窗口时现在会直接 panic，暴露误用）。
// 列表请求的代号必须在调用它之前、在界面线程上取好，异步结果回来时只做
// 校验与落地，不在 goroutine 里读界面状态。
func (c *controller) update(fn func()) {
	c.app.Update(fn)
}

// acceptListResult 是列表异步结果的统一验收：账号代号 + 列表上下文 + 请求
// 代号三者都必须是发起时那一份。抽出来供测试直接验证生产回调逻辑，不需要
// 真窗口或网络。
func (c *controller) acceptListResult(list *view.List, ctx string, gen, browseGen int, firstPage, ok bool) bool {
	return c.app.BrowseGeneration == browseGen && list.FinishLoad(ctx, gen, firstPage, ok)
}

// verifySessionAsync 在启动后台校验一次登录态：cookie 已失效就收起登录态并
// 提示重新扫码（见 expireLogin / bilibili.SessionValid）。
//
// 异步：nav 是一次网络请求，不能拖住启动；结论回落到界面线程再改状态。
func (c *controller) verifySessionAsync() {
	a := c.app
	if a == nil || !a.LoggedIn || c.bl == nil {
		return
	}
	go func() {
		valid, checked := c.bl.SessionValid()
		if !checked || valid {
			return
		}
		c.update(func() { c.expireLogin() })
	}()
}

// listLoadFailed 统一处理「列表加载失败」。
//
// 登录态过期（bilibili.ErrNotLoggedIn，即 B 站 code -101）单独一路：**静默**
// 把本地登录态收起来（见 expireLogin），tap 失败提示就不弹了 —— 用户看到的
// 是抽屉空态里的「这个分区需要登录，点右上角头像扫码登录」，比「加载失败：请
// 稍后重试」准确得多（用户 2026-11-11 报「动态列表加载报错，登录了也还是
// 报错」：SESSDATA 早就过期了，本地却因为 KV 里有 uname 而一直认为已登录）。
//
// 其它错误照旧：retryable 决定要不要进「加载失败，点击重试」态（首屏失败走
// 空态，翻页失败才可重试），并给一条 toast。
func (c *controller) listLoadFailed(list *view.List, retryable bool, action string, err error) {
	if errors.Is(err, bilibili.ErrNotLoggedIn) {
		list.LoadErr = false
		c.expireLogin()
		return
	}
	list.LoadErr = retryable
	c.app.NotifyType("error", actionFailText(action, err))
}

// expireLogin 把本地登录态收起来：SESSDATA 已经无效（接口回了 -101），继续
// 装作已登录只会让每个需要登录的列表都失败一次。
//
// 清掉的是**已经失效的** cookie 与 KV 里的用户资料：之后 GetSESSDATA() 为空，
// 各接口直接走「未登录」的静默分支（feed 等返回空列表 → 空态提示去登录），
// 字幕与云端进度也自动进入静默模式（cloudProgressOn / subtitlesAvailable 都
// 看 LoggedIn）。
func (c *controller) expireLogin() {
	a := c.app
	if a == nil || !a.LoggedIn {
		return
	}
	a.LoggedIn = false
	a.UName, a.Face = "", ""
	c.bl.SetSESSDATA("")
	c.bl.SetLoginStatus(false)
	if c.kv != nil {
		_ = c.kv.SetString("uname", "")
		_ = c.kv.SetString("face", "")
		_ = c.kv.SetString("mid", "")
	}
	// 旧账号的浏览数据全部作废，并按新（未登录）状态重拉当前列表。
	c.invalidateBrowsingForAccount()
	c.reloadBrowsingAfterAccountChange()
	a.NotifyType("warning", "登录已过期，请重新扫码登录")
	if a.Win != nil {
		a.Update(func() {})
	}
}

// acceptSearchResult 是搜索结果的验收：在列表代号之外还要确认 SearchRequestID
// 没被新的搜索 / 清空 / 换账号推进。抽屉是否还开着不影响在途页落地（见
// searchMore），所以这里不看 Drawer。
func (c *controller) acceptSearchResult(reqID int, list *view.List, ctx string, gen int, firstPage, ok bool) bool {
	if c.app.SearchRequestID != reqID {
		return false
	}
	return list.FinishLoad(ctx, gen, firstPage, ok)
}

// upAuxCurrent 验收 UP 空间的辅助信息（关注状态 / 合集列表）：除了 mid 与
// 账号代号，还必须与发起时捕获的 UP 列表上下文 / 代号一致。A→B→A、刷新或
// 切 tab 都会推进列表代号，旧辅助响应不得再覆盖新数据。
func (c *controller) upAuxCurrent(mid int64, list *view.List, ctx string, gen, browseGen int) bool {
	a := c.app
	return a.UpMid == mid && a.BrowseGeneration == browseGen && list.Fresh(ctx, gen)
}

func (c *controller) loadSection(section string, page int) {
	a := c.app
	list := a.ListFor(section)
	ctx := a.ListContext(section)
	firstPage := page <= 1
	var gen int
	if firstPage {
		gen = list.BeginFirstPage(ctx)
	} else {
		var ok bool
		gen, ok = list.BeginNextPage(ctx)
		if !ok {
			return
		}
	}
	browseGen := a.BrowseGeneration
	a.Status = "加载中…"
	c.update(func() {})

	// 在起 goroutine 之前把这一帧的取值固定下来，避免和界面线程争。
	folderID, recTab, histTab := a.FolderID, a.RecTab, a.HistTab

	// 动态用 offset 游标翻页（不是页码）。
	if section == "feed" {
		offset := ""
		if page > 1 {
			offset = a.FeedOffset
		}
		go func() {
			l, err := c.bl.GetBLFeedList(offset)
			c.update(func() {
				if !c.acceptListResult(list, ctx, gen, browseGen, firstPage, err == nil) {
					return
				}
				if err != nil {
					// 只有「翻页」失败才进入可重试的错误态；首屏失败仍走空态。
					c.listLoadFailed(list, page > 1, "加载", err)
					return
				}
				added := setCards(list, toFeedCards(l.Items), page <= 1)
				list.Page = page
				// 接口重复返回同一 offset 的页时 added=0，必须停住，否则
				// 滚到底会带着同一个游标反复请求。
				list.HasMore = l.HasMore && added > 0
				list.LoadErr = false
				a.FeedOffset = l.Offset
				a.Status = fmt.Sprintf("%d 条", len(list.Cards))
			})
		}()
		return
	}

	// 观看历史用游标翻页（不是页码）：原版 historyList 的 historyCursor。
	// 第一页从零游标起，续页带上一页返回的 cursor；「到底了」由游标是否
	// 前进 / 是否还有更早的记录判定（原版则是一直拉到 list 为空）。
	if section == "history" && histTab == view.HistHistory {
		cur := view.HistCursor{}
		if page > 1 {
			cur = a.HistCursor
		}
		go func() {
			l, err := c.bl.GetBLHistoryList(cur.Max, cur.ViewAt, cur.Business, 30)
			c.update(func() {
				if !c.acceptListResult(list, ctx, gen, browseGen, firstPage, err == nil) {
					return
				}
				if err != nil {
					list.LoadErr = page > 1
					a.NotifyType("error", actionFailText("加载", err))
					return
				}
				added := setCards(list, toCards(jsonToAny(l.List), false), page <= 1)
				list.Page = page
				list.HasMore = added > 0 && historyHasMore(len(l.List), cur, view.HistCursor{
					Max: l.Cursor.Max, ViewAt: l.Cursor.ViewAt, Business: l.Cursor.Business,
				})
				list.LoadErr = false
				a.HistCursor = view.HistCursor{
					Max: l.Cursor.Max, ViewAt: l.Cursor.ViewAt, Business: l.Cursor.Business,
				}
				a.Status = fmt.Sprintf("%d 条", len(list.Cards))
			})
		}()
		return
	}

	go func() {
		cards, more, err := c.fetchSection(section, page, folderID, recTab, histTab)
		c.update(func() {
			if !c.acceptListResult(list, ctx, gen, browseGen, firstPage, err == nil) {
				return
			}
			if err != nil {
				c.listLoadFailed(list, page > 1, "加载", err)
				return
			}
			added := setSectionCards(list, cards, page <= 1, section, histTab)
			list.Page = page
			// 封顶后 setCards 会裁头，必须用它的返回值（裁头前新增数）
			// 判断有没有新内容；接口重复返回同一页时停住。
			list.HasMore = more && added > 0
			list.LoadErr = false
			a.Status = fmt.Sprintf("%d 条", len(list.Cards))
		})
	}()
}

// historyHasMore 判定观看历史这一页之后还有没有更早的记录（原版就是一直
// 滚到 list 为空）。接口用游标分页：若本页返回了记录、且**游标比请求时的
// 值前进了**（max/view_at 至少一个变了，且 view_at 仍有效），就说明还能续页；
// 否则到底了（空页、游标原地踏步、或 view_at 退化成 0）。抽成纯函数便于单测。
func historyHasMore(pageLen int, asked, got view.HistCursor) bool {
	if pageLen == 0 {
		return false
	}
	if got.ViewAt <= 0 {
		return false
	}
	return got.Max != asked.Max || got.ViewAt != asked.ViewAt
}

// fetchSection 拉一个抽屉的第一页/下一页。
//
// 旧版把「热门与推荐」「历史」做成一个抽屉里两个 tab，所以这里要按 tab
// （recTab / histTab）选数据源，不能只看抽屉 key。
func (c *controller) fetchSection(section string, page int, folderID int64, recTab, histTab string) ([]view.Card, bool, error) {
	switch section {
	case "recommend": // 旧 key，等价于「热门与推荐」抽屉的推荐 tab
		l, err := c.bl.GetBLRCMDList(page)
		if err != nil {
			return nil, false, err
		}
		return toCardsFromRaw(l.Items), l.HasMore, nil
	case "popular":
		if recTab == view.RecRecommend {
			l, err := c.bl.GetBLRCMDList(page)
			if err != nil {
				return nil, false, err
			}
			return toCardsFromRaw(l.Items), l.HasMore, nil
		}
		l, err := c.bl.GetBLPopularList(page)
		if err != nil {
			return nil, false, err
		}
		return toCardsFromRaw(l.Items), l.HasMore, nil
	case "feed":
		// 动态走 loadSection 的 offset 分支，这里不会走到。
		return nil, false, fmt.Errorf("feed 请用 loadSection")
	case "favorite":
		if folderID == 0 {
			return nil, false, nil
		}
		items, more, err := c.bl.GetBLFavFolderListDetail(int(folderID), page)
		if err != nil {
			return nil, false, err
		}
		// 服务端可能返回不足请求数量的一页，是否到底必须以 has_more 为准。
		return toCardsFromRaw(items), more, nil
	case "history":
		// 观看历史（HistHistory）走 loadSection 的游标分支，这里只处理稍后再看 tab。
		l, err := c.bl.GetWatchLaterList()
		if err != nil {
			return nil, false, err
		}
		return toCards(jsonToAny(l.List), false), false, nil
	case "watchlater": // 旧 key，等价于「历史」抽屉的稍后再看 tab
		l, err := c.bl.GetWatchLaterList()
		if err != nil {
			return nil, false, err
		}
		return toCards(jsonToAny(l.List), false), false, nil
	}
	return nil, false, fmt.Errorf("未知分区 %s", section)
}

// reload 是抽屉表头的刷新键、切 tab、切收藏夹的统一入口：重拉第一页。
func (c *controller) reload() {
	a := c.app
	// 顺手记住表头的 tab（原版把这两个 tab 存在 localStorage）。
	_ = c.kv.SetString("recommendTab", a.RecTab)
	_ = c.kv.SetString("historyTab", a.HistTab)
	// 手动刷新 / 切 tab / 切收藏夹都回到第一页顶部：先复位滚动，再拉第一页。
	// 只清 Cards 不够——虚拟列表的 GridScroll / RowsScroll 会把新内容按旧偏移
	// 拽回去（用户报「点刷新后还停在原来的位置」）。
	if a.Drawer != "" {
		a.ListFor(a.Drawer).ResetScroll()
	}
	switch a.Drawer {
	case view.DrawerSearch:
		c.search(a.Query)
	case view.DrawerUp:
		a.UpOffset = ""
		mid := a.UpMid
		ctx := a.ListContext(view.DrawerUp)
		list := a.ListFor(view.DrawerUp)
		browseGen := a.BrowseGeneration
		if a.UpTab == view.UpTabSeries {
			c.loadUpSeries(mid)
		} else {
			c.loadUpVideos(mid, "", true)
		}
		// 刷新时同时重查关注状态和粉丝数（原版 handleRefresh）。关注状态
		// 也带这次列表的代号，旧刷新 / 切 tab 的响应不能再落到新表头；
		// 新请求会置 pending，当前响应负责清掉，避免旧响应被拒后卡住。
		if mid != 0 {
			c.loadUpFollow(mid, list, ctx, list.Gen, browseGen)
		}
	case view.DrawerSeries:
		c.loadSeriesVideos(a.SeriesID, 1)
	case view.DrawerDanmaku:
		// 弹幕 / 评论 / 章节 / 字幕共用抽屉，但刷新目标不同。
		a.ResetDanmakuScroll()
		switch a.DanmakuTab {
		case view.TabReply:
			a.Comments = nil
			a.ReplyPage = 0
			a.RepliesHasMore = false
			c.loadComments(1)
		case view.TabChapters:
			c.reloadPlaybackExtras()
		case view.TabSubtitle:
			c.reloadPlaybackExtras()
			c.ensureSubtitles()
		default:
			a.Danmaku = nil
			c.toggleDanmaku()
		}
	case "favorite":
		// 收藏夹列表还没拉过（或换账号了）就先拉它，再拉内容。
		if len(a.Folders) == 0 {
			c.loadFolders()
			return
		}
		c.loadFolderDetail(a.FolderID, 1)
	default:
		key := a.CurrentSection().Key
		switch a.Drawer {
		case "feed", "popular", "history":
			key = a.Drawer
		}
		c.loadSection(key, 1)
	}
}

// invalidateBrowsingForAccount 在登录 / 切换账号成功时作废所有浏览数据：
// 列表内容、文件夹元数据、分页游标和在途请求的代号都换掉，旧账号的响应
// 回来时会被 List.Gen / BrowseGeneration 挡住。播放列表与播放状态不动。
func (c *controller) invalidateBrowsingForAccount() {
	c.app.InvalidateBrowsing()
}

// reloadBrowsingAfterAccountChange 在界面线程上把当前正打开的浏览列表按新
// 账号重拉一次。其它抽屉（选集 / 弹幕 / 播放列表）不碰；关着抽屉时也不用
// 预取，下次打开会因为列表已作废而自动加载。
func (c *controller) reloadBrowsingAfterAccountChange() {
	a := c.app
	switch a.Drawer {
	case "":
		return
	case view.DrawerSearch:
		if strings.TrimSpace(a.Query) != "" {
			c.search(a.Query)
		}
	case "favorite":
		c.loadFolders()
	case "feed", "popular", "history", view.DrawerUp, view.DrawerSeries:
		c.reload()
	}
}

// loadFolders 拉收藏夹列表（收藏抽屉的表头 tab），并选中第一个。
// 旧版也是默认取第一个收藏夹（默认收藏夹在最前）。
func (c *controller) loadFolders() {
	a := c.app
	fav := a.ListFor("favorite")
	ctx := a.ListContext("favorite")
	gen := fav.BeginFirstPage(ctx)
	browseGen := a.BrowseGeneration
	c.update(func() {})

	go func() {
		folders, err := c.bl.GetBLFavFolderList()
		if err != nil {
			c.update(func() {
				if !c.acceptListResult(fav, ctx, gen, browseGen, true, false) {
					return
				}
				c.listLoadFailed(fav, false, "收藏夹加载", err)
			})
			return
		}
		list := make([]view.Folder, 0, len(folders))
		for _, f := range folders {
			m := toMap(f)
			list = append(list, view.Folder{
				ID:    pickInt(m, "id", "fid", "media_id"),
				Title: pickStr(m, "title", "name"),
				Count: pickInt(m, "media_count"),
			})
		}
		var fid int64
		if len(list) > 0 {
			fid = list[0].ID
		}
		c.update(func() {
			if !c.acceptListResult(fav, ctx, gen, browseGen, true, true) {
				return
			}
			a.Folders = list
			a.FolderID = fid
			if fid == 0 {
				return
			}
			// 这里已经在界面线程：收藏夹 id 显式传下去，收藏内容请求的代号
			// 也在 loadFolderDetail 里按新 FolderID 重新取。
			c.loadFolderDetail(fid, 1)
		})
	}()
}

// loadFolderDetail 拉某个收藏夹的内容。fid 显式传入，不读 app.FolderID。
func (c *controller) loadFolderDetail(fid int64, page int) {
	a := c.app
	list := a.ListFor("favorite")
	ctx := a.ListContext("favorite")
	firstPage := page <= 1
	var gen int
	if firstPage {
		gen = list.BeginFirstPage(ctx)
	} else {
		var ok bool
		gen, ok = list.BeginNextPage(ctx)
		if !ok {
			return
		}
	}
	browseGen := a.BrowseGeneration
	c.update(func() {})

	go func() {
		cards, more, err := c.fetchSection("favorite", page, fid, "", "")
		c.update(func() {
			if !c.acceptListResult(list, ctx, gen, browseGen, firstPage, err == nil) {
				return
			}
			if err != nil {
				c.listLoadFailed(list, page > 1, "加载", err)
				return
			}
			added := setCards(list, cards, page <= 1)
			list.Page = page
			// 首屏与续页都沿用接口 has_more；重复页仍停住，避免请求风暴。
			list.HasMore = more && added > 0
			list.LoadErr = false
			a.Status = fmt.Sprintf("%d 条", len(list.Cards))
		})
	}()
}

// selectFolder 切收藏夹：只重拉列表，不重新拉收藏夹列表。
func (c *controller) selectFolder(id int64) {
	c.app.FolderID = id
	c.reload()
}

func (c *controller) loadMore() {
	a := c.app
	switch a.Drawer {
	case view.DrawerSearch:
		// 搜索是页码翻页，不能落到 default 的分区加载（那会把抽屉内容
		// 换成当前分区的列表）。
		c.searchMore(a.ListFor(view.DrawerSearch).Page + 1)
	case view.DrawerUp:
		if a.UpTab == view.UpTabSeries {
			return
		}
		c.loadUpVideos(a.UpMid, a.UpOffset, false)
	case view.DrawerSeries:
		c.loadSeriesVideos(a.SeriesID, a.ListFor(view.DrawerSeries).Page+1)
	default:
		key := a.CurrentSection().Key
		c.loadSection(key, a.ListFor(key).Page+1)
	}
}

// copyLink 复制当前视频的 B 站链接到剪贴板。
//
// 目标跟原版 videoInfo（浏览中优先）：分享键在详情面板里，原版
// handleShareClick 用的就是 videoInfo 而不是 displayVideoInfo。
func (c *controller) copyLink() {
	bvid := ""
	if bi := c.app.Browse(); bi != nil {
		bvid = bi.Bvid
	}
	if bvid == "" && c.app.Track != nil {
		bvid = c.app.Track.Bvid
	}
	if bvid == "" {
		c.app.NotifyType("warning", "还没有在播放的视频")
		return
	}
	url := "https://www.bilibili.com/video/" + bvid
	mygo.Clipboard.WriteText(url)
	c.app.Notify("链接已复制：" + url)
}

// urlJump 直接打开一个 B 站视频链接：拉详情、填主区、打开选集抽屉。
// （原版 handleUrlJump：不自动播放，让用户自己在选集里选。）
func (c *controller) urlJump(url string) {
	a := c.app
	// 原版 index.tsx:1291 对空串单独弹「请输入 B 站视频链接」（和「认不出 bvid」
	// 分开）：原生版的调用点虽然都会先拼好链接，但空串分支不能缺，否则用户
	// 看到的是「未识别出有效的 B 站视频地址」这种答非所问的提示。
	if url == "" {
		a.NotifyType("error", "请输入 B 站视频链接")
		return
	}
	bvid := bvidFromURL(url)
	if bvid == "" {
		a.NotifyType("error", "未识别出有效的 B 站视频地址")
		return
	}
	go func() {
		info := c.videoInfoOf(bvid, nil)
		if info == nil || info.Bvid == "" {
			a.NotifyType("error", "获取视频信息失败")
			return
		}
		a.Update(func() {
			// 只记「浏览中」的视频 + 开选集面板，**不动** a.Info：主区显示
			// 跟正在播放的那条（原版 displayVideoInfo），浏览另一条视频不该
			// 把主区信息改掉。互动状态也不在这里拉（原版 handleUrlJump
			// 不拉）——它属于正在展示的视频，起播时由 startCurrent 拉，
			// 否则会把浏览那条的状态盖到主区按钮上。
			a.BrowseTo(info)
		})
	}()
}

// openCard 点列表卡片：取这条的 bvid 走 urlJump（打开选集面板）。
func (c *controller) openCard(index int) {
	a := c.app
	cards := a.ListFor(a.Drawer).Cards
	if index < 0 || index >= len(cards) {
		return
	}
	if bvid := cards[index].Bvid; bvid != "" {
		c.urlJump("https://www.bilibili.com/video/" + bvid)
	}
}

// openBrowser 用系统浏览器打开当前视频。
// 目标跟原版 videoInfo（浏览中优先，见 copyLink）。
func (c *controller) openBrowser() {
	bvid := ""
	if bi := c.app.Browse(); bi != nil {
		bvid = bi.Bvid
	}
	if bvid == "" && c.app.Track != nil {
		bvid = c.app.Track.Bvid
	}
	if bvid == "" {
		return
	}
	if err := mygo.Shell.OpenExternal("https://www.bilibili.com/video/" + bvid); err != nil {
		log.Printf("打开浏览器失败: %v", err)
	}
}

// bvidFromURL 从一段文本里取 BV 号（原版 urlToBVID）。
func bvidFromURL(s string) string {
	m := bvRe.FindString(s)
	return m
}

var bvRe = regexp.MustCompile(`BV[a-zA-Z0-9]+`)

func (c *controller) search(query string) {
	a := c.app
	q := strings.TrimSpace(query)
	// 空关键词：清结果并关抽屉（原版 handleSearch 的空值分支）。
	// 这里必须同时让在途搜索作废，否则上一个词的慢响应会把结果塞回来，
	// 抽屉关着却留下 Loading / 旧卡片。
	if q == "" {
		a.Query = ""
		a.SearchRequestID++
		a.ListFor(view.DrawerSearch).Invalidate()
		// 走统一入口：清搜索时若正停在选集（从搜索列表点进来的），
		// 也一并把 DrawerBack 收干净（issue #37 ①）。
		a.CloseDrawer()
		c.update(func() {})
		return
	}
	a.Query = q
	// 请求代号：慢的旧响应不得覆盖新的（原版 searchRequestIdRef）。翻页请求
	// 也带着同一个代号，换关键词后旧的第 N 页响应会被丢掉。
	a.SearchRequestID++
	reqID := a.SearchRequestID

	list := a.ListFor(view.DrawerSearch)
	list.ResetScroll()
	ctx := a.ListContext(view.DrawerSearch)
	gen := list.BeginFirstPage(ctx)
	list.LoadErr = false
	a.Drawer = view.DrawerSearch
	c.update(func() {})

	// 搜索排序（表头的「综合 / 最多播放 / 最新发布」）。
	order := a.SortOrder
	if order == "" {
		order = view.SortTotal
	}

	go func() {
		results, hasMore, err := c.bl.SearchVideoPage(q, order, 1)
		c.update(func() {
			// 已经发起了更新的搜索 / 换账号：旧响应连 Loading 都不能碰。
			if !c.acceptSearchResult(reqID, list, ctx, gen, true, err == nil) {
				return
			}
			if err != nil {
				list.LoadErr = false // 首屏失败仍走空态，不显示翻页重试行
				list.HasMore = false
				a.NotifyType("error", actionFailText("搜索", err))
				return
			}
			// 搜到一半换了排序 / 又搜了一次时，reqID 已挡住旧响应；这里只
			// 处理当前这一次。整批替换会顺带把虚拟网格的滚动复位到顶部。
			setCards(list, searchResultCards(results), true)
			list.Page = 1
			list.HasMore = hasMore && len(results) > 0
			list.LoadErr = false
			a.Status = fmt.Sprintf("搜索「%s」：%d 条", q, len(list.Cards))
		})
	}()
}

// searchResultCards 把搜索接口结果转成卡片（搜索卡片的播放量原版直出
// String(views)，不做万/亿缩写，所以 toCards 的 rawViews 参数为 true）。
func searchResultCards(results []bilibili.SearchResult) []view.Card {
	items := make([]any, 0, len(results))
	for _, r := range results {
		items = append(items, map[string]any{
			"bvid":     r.Bvid,
			"aid":      float64(r.Aid),
			"pic":      r.PictureURL,
			"title":    r.Title,
			"duration": parseDurText(r.Length),
			"owner":    map[string]any{"name": r.Author},
			// 播放量用接口给好的文案（"665.2万"）：解析成数字再直出会被窄列
			// 截成「6652…」，读不出多少播放量（见 toCards 的 views_text）。
			"views_text": r.Views,
			// 原版搜索卡片的 meta 三列：作者/播放量/发布时间。
			// toCards 的 pubdate 只认 Unix 秒（日期串会被 pickInt 当成秒数，
			// 渲染成 1970-01-01），所以这里给数值；没有日期就不填这一格。
			"pubdate": metaDateUnixValue(r.Date),
		})
	}
	return toCards(items, true)
}

// metaDateUnixValue 把搜索返回的日期串变成 toCards 认的 Unix 秒（int64）；
// 空串 / 1970 占位 / 解析不了都返回 nil，让 meta 行直接少一列。
func metaDateUnixValue(raw string) any {
	ts, ok := metaDateUnix(raw)
	if !ok || ts <= 0 {
		return nil
	}
	return ts
}

// searchMore 拉搜索结果的下一页（滚到底自动翻页）。
//
// 之前搜索固定只请求第 1 页、并把 HasMore 写死为 false —— 用户报
// 「搜索页面滚到底没有自动加载」的直接原因。这里与其它列表同一个
// canvas：追加、失败可重试、换关键词/排序后旧响应作废。
func (c *controller) searchMore(page int) {
	a := c.app
	if page < 2 {
		return
	}
	q := a.Query
	if q == "" {
		return
	}
	list := a.ListFor(view.DrawerSearch)
	ctx := a.ListContext(view.DrawerSearch)
	if !list.HasMore {
		return
	}
	// 注意：不能因为抽屉已经关掉就丢弃这一页。用户关掉搜索抽屉去做别的，
	// 在途的翻页仍属于这次搜索，回来后应该已经加载好；旧实现直接 return，
	// 结果 Loading 永远停在 true，再打开搜索就再也不会翻页。
	if list.Context != ctx {
		return
	}
	gen, ok := list.BeginNextPage(ctx)
	if !ok {
		return
	}
	reqID := a.SearchRequestID
	order := a.SortOrder
	if order == "" {
		order = view.SortTotal
	}
	list.LoadErr = false

	go func() {
		results, hasMore, err := c.bl.SearchVideoPage(q, order, page)
		c.update(func() {
			// 期间换了关键词 / 排序 / 账号：list.Gen + reqID 挡住旧响应。
			// Drawer 是否还开着与这一页是否仍然有效无关。
			if !c.acceptSearchResult(reqID, list, ctx, gen, false, err == nil) {
				return
			}
			if err != nil {
				c.listLoadFailed(list, true, "加载", err)
				return
			}
			added := setCards(list, searchResultCards(results), false)
			list.Page = page
			// 接口重复返回同一页（或最后一页只剩重复项）时 added=0，
			// 立刻停住，避免「滚到底每帧再请求一次」的风暴。
			list.HasMore = hasMore && added > 0
			list.LoadErr = false
			a.Status = fmt.Sprintf("搜索「%s」：%d 条", q, len(list.Cards))
		})
	}()
}

// ---------------------------------------------------------------- 播放

// playIndex 播放当前列表里的第 index 条。
func (c *controller) playIndex(index int) {
	// 选集抽屉：队列就是当前浏览视频的分集（以 BrowseInfo 为准，而不是
	// 可能过期的旧队列）；点哪个分集就播哪个。
	if c.app.Drawer == view.DrawerParts {
		info := c.app.Browse()
		if info == nil || index < 0 || index >= len(info.Parts) {
			return
		}
		part := info.Parts[index]
		c.buildPartsQueue(info, part.Cid)
		c.app.Index = index
		// 手动从选集面板点一集：原版 PageList.handleVideoSelect 在
		// onVideoSelect 后调 handleOpenChange(false)，面板会关掉；
		// 自动续播/播完切集走 startCurrent 另一条路径，仍由
		// keepDrawerOnPlay 保留面板。
		//
		// **顺序不能反：先起播、再关面板。** startCurrent 自己也会按
		// keepDrawerOnPlay 决定抽屉去留，而它只把「选集 / 播放列表」当成要保留的
		// —— 如果先 CloseDrawer（从列表进来的选集会恢复成 history），startCurrent
		// 随后看不到 DrawerParts，就会把刚恢复的历史列表再关掉，用户点一集播放后
		// 落回主区。这正是 issue #37 ① 要消除的行为。
		//
		// 所以：让 startCurrent 在「仍停在选集」时起播（它保留面板），起播之后再走
		// closeDrawer —— 有来源就回到那个列表（并把 DrawerBack 清干净），没有来源
		// （从主区进来的选集）就真的关掉。
		runStartPlayback(c)
		c.app.CloseDrawer()
		return
	}
	cards := c.app.ListFor(c.app.Drawer).Cards
	if index < 0 || index >= len(cards) {
		return
	}
	// 把整个列表作为播放队列，这样上一首/下一首能连续播放。
	queue := make([]view.Track, 0, len(cards))
	for _, card := range cards {
		queue = append(queue, card.Track)
	}
	c.app.Queue = queue
	c.app.Index = index
	// 从普通列表进入：退出「播放列表模式」。
	c.app.PlayingPlaylist = ""
	runStartPlayback(c)
}

// openParts 打开选集抽屉时把分集当作播放队列（旧版：进详情后上一首/下一首
// 就在分 P 之间走）。已经拉过详情就直接用，否则补拉一次。
func (c *controller) openParts(t view.Track) {
	a := c.app
	if a.Drawer != view.DrawerParts || t.Bvid == "" {
		return
	}
	// 已经拉过（浏览中那条就是它，或浏览信息缺失时回退到正在播放的 a.Info）
	// 就直接用，不再发一次网络请求。
	if bi := a.Browse(); bi != nil && bi.Bvid == t.Bvid && len(bi.Parts) > 0 {
		c.buildPartsQueue(bi, t.Cid)
		return
	}
	go func() {
		info := c.videoInfoOf(t.Bvid, &t)
		if info == nil || len(info.Parts) == 0 {
			return
		}
		a.Update(func() {
			// 打开的是「这条视频的选集」，属于浏览：写 BrowseInfo，
			// 主区显示（a.Info，正在播放的那条）保持不变。
			a.BrowseInfo = info
			c.buildPartsQueue(info, t.Cid)
		})
	}()
}

// buildPartsQueue 把详情的分集变成播放队列，并把当前位置指到 cid。
func (c *controller) buildPartsQueue(info *view.Info, cid int64) {
	a := c.app
	queue := make([]view.Track, 0, len(info.Parts))
	for _, p := range info.Parts {
		queue = append(queue, view.Track{
			Aid: info.Aid, Bvid: info.Bvid, Cid: p.Cid,
			Title: info.Title, Up: info.OwnerName, Cover: info.Pic,
			Part: p.Part, FirstFrame: p.FirstFrame,
		})
	}
	a.Queue = queue
	a.PlayingPlaylist = ""
	for i, q := range queue {
		if q.Cid == cid {
			a.Index = i
		}
	}
	a.Update(func() {})
}

// videoInfoOf 拉取视频详情（标题 / 简介 / UP 主 / 分集 / 互动数）。
// 主区右栏和「详情」抽屉都用它，所以拿不到时用列表卡片的字段兜底。
func (c *controller) videoInfoOf(bvid string, fallback *view.Track) *view.Info {
	vi := c.bl.GetCList(bvid)
	if vi.Bvid == "" && fallback == nil {
		return nil
	}
	info := &view.Info{
		Aid:       int64(vi.Aid),
		Bvid:      vi.Bvid,
		Title:     vi.Title,
		Desc:      vi.Desc,
		Pic:       vi.Pic,
		OwnerMid:  int64(vi.OwnerMid),
		OwnerName: vi.OwnerName,
		OwnerFace: vi.OwnerFace,
		Like:      vi.Stat.Like,
		Coin:      vi.Stat.Coin,
		Favorite:  vi.Stat.Favorite,
		View:      vi.Stat.View,
	}
	for _, p := range vi.Pages {
		info.Parts = append(info.Parts, view.Part{
			Cid: int64(p.Cid), Page: p.Page, Part: p.Part,
			Duration: int64(p.Duration), FirstFrame: p.FirstFrame,
		})
	}
	// 参与者 = 主 UP + staff（按 mid 去重），和原版 videoInfo 的 creators 一致。
	seenMid := map[int64]bool{int64(vi.OwnerMid): true}
	if vi.OwnerMid != 0 {
		info.Staff = append(info.Staff, view.Collaborator{
			Mid:  int64(vi.OwnerMid),
			Name: vi.OwnerName,
			Face: vi.OwnerFace,
		})
	}
	for _, st := range vi.Staff {
		mid := int64(st.Mid)
		if mid == 0 || seenMid[mid] {
			continue
		}
		seenMid[mid] = true
		info.Staff = append(info.Staff, view.Collaborator{Mid: mid, Name: st.Name, Title: st.Title, Face: st.Face})
	}
	if len(vi.Pages) > 0 {
		info.Cid = int64(vi.Pages[0].Cid)
	}
	if fallback != nil {
		if info.Title == "" {
			info.Title = fallback.Title
		}
		if info.Pic == "" {
			info.Pic = fallback.Cover
		}
		if info.OwnerName == "" {
			info.OwnerName = fallback.Up
		}
	}
	return info
}

// backfillTrackPart 用详情里的分集表补上队列条目的分集标题 / 首帧。
//
// 「顺着听」追加的推荐只有 related 接口给的字段（没有 Part），列表卡片也
// 不带 Part；startCurrent 拉到 Info 后不补的话，当前曲目的 Part 永远是空，
// partPillShown 判空省略整颗「当前选集」胶囊 —— 表现为切到新推荐内容时这一
// 行模块突然消失。从选集抽屉起播（buildPartsQueue）本来就带 Part，这里把
// 其它入口补齐，三条路径显示一致。
func backfillTrackPart(info *view.Info, t *view.Track, cid int64) {
	if info == nil || t == nil {
		return
	}
	for _, p := range info.Parts {
		if p.Cid != cid {
			continue
		}
		if p.Part != "" {
			t.Part = p.Part
		}
		if p.FirstFrame != "" {
			t.FirstFrame = p.FirstFrame
		}
		return
	}
}

// resolvePlaybackCid 用 bvid 对应的 Info 校验队列里的 cid：cid 为 0 或
// 不属于当前视频的任何分 P 时，退回该视频的第一个分 P。切换来源（搜索 →
// 历史 → 播放列表）时，卡片上的 cid 可能过期；章节/字幕/播放地址都必须用
// 这一份实时校验后的 cid。
func resolvePlaybackCid(info *view.Info, cid int64) int64 {
	if info == nil {
		return cid
	}
	if cid == 0 || !info.HasPartCid(cid) {
		if info.Cid != 0 {
			return info.Cid
		}
	}
	return cid
}

// keepDrawerOnPlay 报告 startCurrent 起播时该保留哪个抽屉。
//
// 用户 2026-11-11：**「我在抽屉里翻东西，按一下下一首，整个抽屉就没了」**。
// 起播本身不该是「离开浏览」的动作 —— 切歌、自动续播、播完下一集，用户眼睛
// 还停在那个列表上（动态 / 历史 / 搜索 / UP 空间 / 合集 / 播放列表 / 选集），
// 把抽屉收掉等于强行打断他正在做的事。所以判据从「只保留选集和播放列表」
// 放宽成「**开着就留着**」。
//
// 例外只有两条，都不是「起播」引起的：
//   - 空抽屉（本来就没开）：无抽屉可留；
//   - 弹幕 / 评论抽屉：它的内容跟着**正在播放**的那一集走，换集后旧弹幕、旧
//     评论已经不是这一集的，留着就是错的（起播会清空 a.Danmaku，见下面）。
//
// 点卡片换抽屉（搜索 → 选集）由 openCard / BrowseTo 负责，与起播无关；
// 手动从选集面板点一集由 playIndex 先起播再 CloseDrawer（issue #37 ①，
// 从列表进来的要回到那个列表），也不经过这里的判断。
func keepDrawerOnPlay(drawer string) bool {
	return drawer != "" && drawer != view.DrawerDanmaku
}

// startCurrent 起播当前队列项：取播放地址 → 起播 → 拉弹幕与跳过分段。
func (c *controller) startCurrent() {
	t := c.app.Current()
	if t == nil {
		return
	}
	// 新一次起播要作废在途的「暂停后断流自动重连」，避免旧曲目的重连
	// 把新曲目顶掉（旧重连 goroutine 用 audioRecoverGen 判定 stale）。
	c.cancelAudioRecovery()
	// 旧视频的章节 / 字幕 / 热力 / 桌面字幕文本先清空；新视频的数据在 cid
	// 确定后异步加载，慢响应不会落到新曲目上。
	c.clearPlaybackExtras()
	c.ensureLyricsForTrack()
	// 切歌时静默关掉视频弹窗（不要它再跳回来接音频）。
	if c.app.VideoOpen {
		c.videoSilent = true
		c.vid.Close()
		c.app.VideoOpen = false
		c.app.VideoBusy = view.PlayerIdle
	}
	// 切集也要作废「正在开窗」的那一次：否则旧一集的地址回来之后会把窗口
	// 开成上一集（用户点的是下一集）。代号一变，后台那次自己就退出了。
	c.videoOpenID.Add(1)
	c.finishVideoOpen()
	c.closeHLSSession()
	c.app.Buffering = true
	c.app.Waiting = false
	c.app.Buffered = 0
	c.app.Status = "起播中…"
	// 起播时**不关抽屉**（用户 2026-11-11：在抽屉里翻东西时按下一首，整个抽屉
	// 被收掉）。例外只有弹幕 / 评论抽屉：它的内容跟着正在播放的那一集走，
	// 下面会把 a.Danmaku 清空，留着旧内容反而错。判据见 keepDrawerOnPlay。
	if !keepDrawerOnPlay(c.app.Drawer) {
		c.app.Drawer = ""
	}
	c.app.Danmaku = nil
	c.sponsor, c.skipped = nil, map[int]bool{}
	c.app.SponsorSegments = nil
	// 状态点的段数/原因属于上一条视频，换歌时清掉（开关重开后会重新查）。
	c.app.SponsorCount, c.app.SponsorReason = 0, ""
	// seek 状态机复位（换歌后跟随新进度）；丢弃起播期间排队的 seek。
	c.app.ResetSeek()
	c.app.HasPendingSeek = false
	c.app.Update(func() {})

	// 主区右栅要立刻换成这条视频的信息，所以先把列表卡片里的字段填上，
	// 等 GetCList 回来再补简介、UP 主头像和分集。
	c.app.Info = &view.Info{
		Aid: t.Aid, Bvid: t.Bvid, Cid: t.Cid,
		Title: t.Title, Pic: t.Cover, OwnerName: t.Up,
	}
	c.syncMediaTrack()
	// 弹幕预取该拉哪条 videoInfo：抽屉跟的是「浏览中」那条（danmakuTarget），
	// 预取也跟着它走（见 danmakuPrefetchCid）。同样在主线程取好，goroutine
	// 里不读界面状态。
	prefetchBrowseCid, prefetchHasBrowse := int64(0), false
	if bi := c.app.BrowseInfo; bi != nil {
		prefetchBrowseCid, prefetchHasBrowse = bi.Cid, true
	}
	// 请求代号：用户快速连点时，慢的旧起播响应不得覆盖新的
	// （原版 playbackRequestIdRef）。
	c.app.PlaybackRequestID++
	reqID := c.app.PlaybackRequestID
	stale := func() bool { return c.app.PlaybackRequestID != reqID }
	// 启动时 loadPrefs 只把音量下发到引擎（c.applyVolume），倍速 / 均衡要等
	// 用户第一次改才进 Player。Play 会用 Player 里**当前**的倍速/均衡建流水线，
	// 所以这里先在 UI 线程把保存的设置补齐，第一声就是对的。起播期间用户改了
	// 设置仍由收尾的 applyCurrentPlaybackSettings 覆盖（两次用途不同）。
	c.applyCurrentPlaybackSettings()

	go func() {
		cid := t.Cid
		info := c.videoInfoOf(t.Bvid, t)
		if stale() {
			return
		}
		if info != nil {
			// 队列卡片里的 cid 可能来自旧视频/旧分 P；以 bvid 重新拉到的
			// Info.Parts 为准。只有确实属于当前视频的分 P 才保留。
			cid = resolvePlaybackCid(info, cid)
			c.app.Update(func() {
				if stale() {
					return
				}
				// 「顺着听」追加的相关推荐只带 related 接口的字段（没有分集
				// 标题），列表卡片也一样；Info 回来后把当前分集的标题补进
				// 队列条目，主区选集胶囊才不会整块消失。
				backfillTrackPart(info, t, cid)
				c.app.Info = info
				c.syncMediaTrack()
			})
			// 互动状态（点赞/投币/收藏/关注）异步拉一次，填主区按钮的激活态。
			c.loadInteractionState(info)
		}
		if cid == 0 {
			c.app.Update(func() {
				if !c.finishPlaybackInit(stale) {
					return
				}
				c.app.NotifyType("warning", "取分集失败")
			})
			return
		}
		// 以按 bvid 重新拉到的 Info 校正 aid：搜索/动态卡片的 aid 可能缺失
		// 或过期，而章节/字幕接口必须用「视频 + 分 P」这一组可信参数。
		playAid := t.Aid
		playBvid := t.Bvid
		if info != nil {
			if info.Aid > 0 {
				playAid = info.Aid
			}
			if info.Bvid != "" {
				playBvid = info.Bvid
			}
		}
		// 续播点要在起播前定好：media.Player.Seek 会重建解码器，起播后再跳
		// 会卡一下。云端最多等 800ms，超时用本地断点。
		resume := c.resolveResume(playAid, cid)
		if stale() {
			return
		}

		// 音轨优先 DASH 的 AAC-LC：合流 MP4 的 moov 可能有几 MB，起播要先
		// 把整块读下来（随后 go-m4a 还会再读一遍）；DASH 是独立音轨，只读
		// ftyp/moov/sidx 与第一个分片。DASH 不可用或 Play 失败时由
		// startAudioSource 回退一次到既有合流地址。
		//
		// 曲目信息在第一次真正 Play 之前回填：章节 / 字幕 / 热力 / 观看人数
		// 都要用新的 cid，且它们的请求闭包必须在同一个主线程更新里发出。
		announced := false
		play := func(url string, refresh audioURLRefresh) error {
			if !announced {
				announced = true
				c.app.Update(func() {
					if stale() {
						return
					}
					t.Aid = playAid
					t.Bvid = playBvid
					t.Cid = cid
					c.app.Track = t
					c.app.Pos, c.app.Dur = 0, 0
					c.loadPlaybackExtras(playAid, cid, playBvid)
					c.startDanmakuHeat(cid)
					// 当前观看人数：起播先拉一次（不等 30s 轮询），之后由 viewers.go
					// 的定时器接着刷。Track 已回填，同一个更新回合里跑。
					c.refreshOnlineViewers()
				})
				// 回填期间用户可能已经切走：不要把旧请求的 Play 发出去。
				if stale() {
					return media.ErrSuperseded
				}
			}
			return c.mp.PlayWithRefresh(url, audioHeaders, refresh)
		}
		res := startAudioSource(int(playAid), int(cid),
			func(aid, cid int) bilibili.PlayURLInfo { return c.bl.GetDashAudioByCid(aid, cid) },
			func(aid, cid int) bilibili.PlayURLInfo { return c.bl.GetUrlByCid(aid, cid) },
			play, stale)
		if res.Err != nil {
			err := res.Err
			// 起播被更新的起播取代不是失败：弹「起播失败」是误报，而且会把
			// 新那一次正在进行的缓冲状态抹掉。
			if errors.Is(err, media.ErrSuperseded) {
				log.Printf("起播被取代，忽略: %v", err)
				return
			}
			// 起播期间用户已经切到别的曲目：错误属于旧那一集，不能拿它去
			// 弹提示、更不能把新那一集的「起播中」状态抹掉。
			if stale() {
				log.Printf("起播失败（已切到别的曲目，忽略）: %v", err)
				return
			}
			log.Printf("起播失败: %v", err)
			c.app.Update(func() {
				// 闭包里再查一次：取地址/Play 可能跑了几秒，期间用户已经切到
				// 新的一集（新请求的 Buffering 不能被旧失败清掉）。
				if !c.finishPlaybackInit(stale) {
					return
				}
				if errors.Is(err, errNoAudioSource) {
					c.app.NotifyType("warning", "该视频暂时无法播放，可能已失效或受限")
					return
				}
				// 文案对齐原版 <audio> 的分类（此前直接把 Go 的错误串贴给用户：
				// 「起播失败：media: 上游返回 403」）。
				c.app.NotifyType("error", audioErrorMessage(err))
			})
			return
		}
		// 上一首的 pipeline 刚被 Player.Play 换掉：它的解码缓冲、512KB 取块
		// 与 WSOLA 队列都已在 media.close 里主动清空。这里再把 Go 已经不再
		// 引用的页还给系统（异步、有 400ms 冷却），避免连续切歌时旧缓冲
		// 一直算在 Windows 私有工作集里。
		trimMemory()

		c.app.Update(func() {
			// 旧请求的成功收尾不能清掉新请求的「起播中」：Play 的代号只能
			// 拦住更新的 Play，拦不住「新请求还在取地址」这一段。
			if !c.finishPlaybackInit(stale) {
				return
			}
			// 起播期间用户可能调过倍速 / 均衡 / 音量：在界面线程上读**当前**
			// 值再下发。不能沿用起播开始时抓的快照（那会把加载中做的改动
			// 覆盖掉），也不能在后台 goroutine 里读 App 的界面字段。
			c.applyCurrentPlaybackSettings()
			// 第一块 PCM 可能还没到声卡（Play 先返回、oto 后取数）：把引擎
			// 的运行中等待接上，别让「起播中」刚消失就显示成在播。
			c.app.Waiting = c.audioBuffering()
			// 视频窗在这一枪里被打开了：音频引擎不该出声。openVideo 的 Pause
			// 可能落在 oto player 装上之前（那时是空操作），这一抢结束后引擎
			// 才真正开始放 —— 所以这里看 VideoOpen 再钉一次，并把 Playing
			// 从引擎读回来。否则主窗会显示「在播」而视频窗其实占着声音。
			if c.app.VideoOpen {
				c.audio().Pause()
			}
			// Playing 一律从引擎读回来，不手写：引擎真在放才是「播放中」。
			c.app.Playing = c.audioPlaying()
			c.app.Dur = c.mp.Duration()
			c.app.Status = ""
			c.syncMediaTrack()
			c.syncBackgroundRun()
			if t := c.app.Track; t != nil && t.Title != "" {
				c.app.Announce("正在播放：" + t.Title)
			}
			c.normalizeChapterEnds()
			// 起播刚返回就断流（例如恢复瞬间网络尚未就绪 / 地址立即失效）：
			// OnError 可能在 Buffering 还没清掉时到达而被忽略，这里补一次
			// 当前引擎错误检查，交给统一的恢复逻辑，不把界面停在坏流水线上。
			if err := c.mp.Err(); err != nil {
				c.handleAudioPlaybackError(err)
				return
			}
			// 起播期间用户请求过的跳转，现在执行（safeSeek 的排队语义）。
			if c.app.HasPendingSeek {
				c.app.HasPendingSeek = false
				go c.seek(c.app.PendingSeek)
			}
			if c.app.RadioOn {
				c.maybeExtendRadio()
			}
		})

		// 续播：断点经 resumeTarget 修正（太靠前 / 太靠后都回到开头），
		// 修正后 > 0 才真跳。「已听完的视频从历史里点开」因此从头播。
		if target := resumeTarget(resume, c.mp.Duration()); target > 0 {
			if err := c.mp.Seek(target); err != nil {
				log.Printf("续播跳转失败: %v", err)
			} else {
				c.app.Update(func() {
					c.app.Pos, c.app.SeekValue = target, target
				})
			}
		}
		// 换集后第一笔上报要立刻发（不要等 30 秒的节流窗口）；上一条的
		// 「已完」标记也随之作废。
		c.reportedKey, c.reportedAt = "", time.Time{}
		c.finishedKey = ""

		// 弹幕与跳过分段：可选增强，失败不影响播放。弹幕预取同样置
		// isLoadingDanmaku —— 若此时用户打开弹幕抽屉，表头刷新键会转圈，
		// 且同一条视频的抽屉拉取不会重复发。预取的是抽屉的数据来源
		// （「浏览中」那条，danmakuPrefetchCid），不是正在播放这条：
		// 「播放 A、浏览 B」时若预取 A，这份数据会被 B 的请求代号随即丢弃，
		// 白跑一次请求。
		if pcid := danmakuPrefetchCid(prefetchBrowseCid, prefetchHasBrowse, cid); pcid != 0 {
			c.startDanmakuFetch(pcid)
		}
		if c.sponsorOn {
			c.app.Update(func() {
				c.app.SponsorStatus = "loading"
				c.app.SponsorCount = 0
				c.app.SponsorReason = ""
			})
			segs, err := c.bl.FetchSponsorSegments(t.Bvid, cid)
			status := "empty"
			switch {
			case err != nil:
				status = "error"
			case len(segs) > 0:
				status = "ok"
			}
			c.app.Update(func() {
				c.sponsor = segs
				c.app.SponsorSegments = toViewSegments(segs)
				c.app.SponsorStatus = status
				c.app.SponsorCount = len(segs)
				c.app.SponsorReason = sponsorReason(err)
				// 视频窗可能同时开着这一集：把分段同步过去（标记 + 跳过）。
				c.vid.SetSponsorSegments(c.app.SponsorSegments)
			})
		}
	}()
}

// startPlaybackStub 是起点播这一步的测试替身：非 nil 时 runStartPlayback 走它。
//
// 为什么需要这个缝：startCurrent 要真播放器 / 真网络（取播放地址、开 oto、拉
// 弹幕），单测里跑不起来，但它对抽屉的副作用（keepDrawerOnPlay）正是
// issue #37 ① 的关键 —— 「在选集里点一集播放之后，用户最终落在哪个抽屉」必须
// 能被行为测试钉住，而不是只 grep 源码字符串。
//
// 只声明不初始化：给它写默认实现（引用 startCurrent）会构成包级初始化环
// （startCurrent → maybeExtendRadio → step → playPlaylist → 这里）。
var startPlaybackStub func(*controller)

// runStartPlayback 起播当前队列项：测试设了替身就走替身，否则走真的 startCurrent。
func runStartPlayback(c *controller) {
	if startPlaybackStub != nil {
		startPlaybackStub(c)
		return
	}
	c.startCurrent()
}

// resumePlaylist 是播放键在「还没选过任何视频」时的新行为（用户 issue #37 ②）：
// 播放列表里已有条目就直接从第一条开始放，不需要先点开播放列表选一条。
//
// 优先当前 tab（用户眼前就是这个列表），空则退到另一个非空的。
// 两个列表都空时什么也不做（播放键那时本来就是禁用态）。
func (c *controller) resumePlaylist() {
	a := c.app
	c.ensurePlaylists()
	list, index, ok := view.PlaylistStart(a.PlaylistTab, a.Playlists)
	if !ok {
		return
	}
	// keepDrawer=false：起播不弹抽屉（用户没点抽屉，只是按了播放键）。
	c.playPlaylist(list, index, false)
}

func (c *controller) togglePlay() {
	defer c.syncBackgroundRun()
	// 视频弹窗开着时，空格控制的是弹窗里的视频（音频引擎此刻是暂停的，
	// 否则会双声）。
	if c.app.VideoOpen {
		st := c.vid.State()
		// 自然播完后页面处于 ended（它不再每秒回传状态，Paused 可能是旧值）。
		// 这时再点播放必须从 0 开始，而不是对已结束的 <video> 调 pause/play。
		if c.vid.Ended() || (st.Duration > 0 && st.Time >= st.Duration-0.5) {
			c.vid.Replay()
			c.rewindProgress()
			c.app.Pos, c.app.SeekValue = 0, 0
			c.app.Playing = true
			c.app.Update(func() {})
			return
		}
		if st.Paused {
			c.vid.Resume()
		} else {
			c.vid.Pause()
		}
		return
	}
	if c.app.Current() == nil {
		// 用户 issue #37 ②：播放列表里有东西时，播放键直接可用，不必先点开
		// 播放列表选一条。这里从当前 tab（空则另一个非空的列表）的第一条开始。
		c.resumePlaylist()
		return
	}
	// 起播初始化期间不碰音频引擎：新流水线还没装上，Resume 只会去恢复
	// 旧/空的 oto player（旧实现会把「起播中」误变成「已暂停」）。初始化
	// 的排队 seek 也不受影响（c.seek 只看 Buffering）。
	if c.app.Buffering {
		return
	}
	// 流水线已因网络/地址过期而终止：此刻对错误流水线 Resume（或按末尾
	// 判 Replay）都不可能出声。按当前断点重新取播放地址、重建流水线继续。
	if err := c.mp.Err(); err != nil {
		if isRecoverableAudioError(err) {
			c.startAudioRecovery(c.audioRecoveryPosition(), c.app.PlaybackRequestID, err)
		} else {
			c.failAudioPlayback(err)
		}
		return
	}
	// 主音频引擎自然播完后 oto 已经 EOF：直接 Resume 会被 oto 的 mux 拒绝
	//（eof 且缓冲为空），进度条卡在末尾、状态却显示在播放。此时重建解码位置
	//并换一个新的 oto player，从头播。
	if c.mp.Ended() || (c.app.Dur > 0 && c.app.Pos >= c.app.Dur-0.5 && !c.mp.Playing()) {
		if err := c.mp.Replay(); err != nil {
			c.app.NotifyType("error", audioErrorMessage(err))
			c.app.Update(func() {})
			return
		}
		c.rewindProgress()
		c.app.Pos, c.app.SeekValue = 0, 0
		c.app.Playing = true
		c.syncMediaTrack()
		c.app.Update(func() {})
		return
	}
	if c.mp.Playing() {
		c.mp.Pause()
		c.app.Playing = false
		// 暂停时立刻补写本地断点并补报云端（原版 force=true）。
		c.flushProgress(c.app.Pos)
	} else {
		c.mp.Resume()
		c.app.Playing = true
	}
	c.syncMediaTrack()
	c.app.Update(func() {})
}

func (c *controller) step(delta int) {
	if len(c.app.Queue) == 0 {
		return
	}
	// 普通队列只有一条（单集视频）时，上一首/下一首无意义（原版 pages<=1 直接返回）。
	if c.app.PlayingPlaylist == "" && len(c.app.Queue) <= 1 && !c.app.RadioOn {
		return
	}
	// 切歌前把当前这条的断点补写 / 补报（原版在切歌时 force 上报）。
	c.flushProgress(c.app.Pos)

	// 播放列表模式：在来源列表里按播放模式选下一条。
	if c.app.PlayingPlaylist != "" && delta != 0 {
		items := c.playlistOf(c.app.PlayingPlaylist)
		n := len(items)
		if n == 0 {
			return
		}
		var next int
		if delta > 0 && c.app.PlayMode == view.PlayModeShuffle {
			next = randomOtherIndex(n, c.app.Index)
		} else {
			next = c.app.Index + delta
			if next < 0 {
				next = n - 1
			}
			if next >= n {
				next = 0
			}
		}
		// 自动切下一首：静默切换，不要把播放列表抽屉弹出来。
		c.playPlaylist(c.app.PlayingPlaylist, next, false)
		return
	}

	next := c.app.Index + delta
	if next < 0 {
		next = len(c.app.Queue) - 1
	}
	// 关闭电台后，当前项之后残留的推荐不允许再被手动/自动切到。
	if delta > 0 && !c.app.RadioOn && next < len(c.app.Queue) && c.app.Queue[next].FromRadio {
		return
	}
	if next >= len(c.app.Queue) {
		if delta > 0 && c.app.RadioOn {
			c.radioNext()
			return
		}
		next = 0
	}
	c.app.Index = next
	runStartPlayback(c)
}

func (c *controller) seek(seconds float64) {
	// 起播中（Buffering）不立即 seek：解码器还在初始化，与 safeSeek 的
	// readyState 保护同理——记下目标，等起播完成后执行（排队不丢弃）。
	// 只认「起播初始化」这一个闸门：运行中的欠载（app.Waiting）不排队，
	// 否则正常缓冲期间用户一拖进度条就会把 seek 永久卡住。视频窗占着输出
	// 时也不排队：这时 seek 必须发给视频（runSeek 的 VideoOpen 分支），
	// 后台残留的音频初始化与它无关。
	if seekWaitsForInit(c.app.Buffering, c.app.VideoOpen) {
		c.app.PendingSeek = seconds
		c.app.HasPendingSeek = true
		c.app.SeekValue = seconds
		return
	}
	// 上一次 seek 还在跑：只更新目标（滑块已停在手上），跑完补一次。
	if c.app.SeekBusy {
		c.app.PendingSeek = seconds
		c.app.HasPendingSeek = true
		return
	}
	c.app.SeekBusy = true
	c.runSeek(seconds)
}

// seekWaitsForInit 是 seek 的排队判据：只有「音频起播初始化」且输出不在
// 视频窗时才排队。视频窗占着声音时，seek 归视频；运行中欠载从不排队。
func seekWaitsForInit(buffering, videoOpen bool) bool {
	return buffering && !videoOpen
}

// runSeek 真正执行一次 seek；完成后若有排队的/期间新来的目标，补一次。
func (c *controller) runSeek(seconds float64) {
	// 跳转等于改了断点，立刻补写 + 补报（原版把 seek 当关键事件）。
	// 拖回开头（≤ 0.5 秒）是另一回事：断点要**归零**（本地 + 云端），否则
	// 下次打开这条视频又从中间续播（原版 onSeeked 的 allowZero 分支）。
	if seconds <= rewindThresholdSeconds {
		c.rewindProgress()
	}
	c.flushProgress(seconds)
	c.syncMediaPosition(seconds)
	// 视频弹窗打开时，主窗进度条控制的是视频，不是已暂停的音频引擎；
	// 否则 seek 只改了音频位置，画面不动，关窗后还会把音频拽到别处。
	if c.app.VideoOpen {
		c.vid.Seek(seconds)
		c.app.Pos, c.app.SeekValue = seconds, seconds
		c.app.SeekBusy = false
		c.app.SeekStableAt = time.Now()
		c.app.Update(func() {})
		return
	}
	if c.mp == nil {
		// 没有音频引擎（测试替身 / 启动极早期）：不 seek，状态机也不能停在
		// SeekBusy 上（否则后续 seek 永远只会排队）。
		c.app.SeekBusy = false
		c.app.SeekStableAt = time.Now()
		return
	}
	go func() {
		err := c.mp.Seek(seconds)
		c.app.Update(func() {
			c.app.SeekBusy = false
			c.app.SeekStableAt = time.Now() // seek 完成，可以恢复跟随
			// seek 会清空就绪队列：在下一块真正的 PCM 被取走前显示等待。
			c.app.Waiting = c.audioBuffering()
			if err != nil {
				log.Printf("跳转失败: %v", err)
				return
			}
			c.app.Pos = seconds
			c.skipped = map[int]bool{}
			// 期间用户又拖了：补一次到最新目标。
			if c.app.HasPendingSeek {
				c.app.HasPendingSeek = false
				next := c.app.PendingSeek
				go c.runSeek(next)
			}
		})
	}()
}

func (c *controller) toggleEQ() {
	c.app.PlayerSettings.SetEQ(!c.app.EQ)
}

func (c *controller) toggleSponsor() {
	c.app.PlayerSettings.SetSponsor(!c.app.Sponsor)
}

// applyCurrentPlaybackSettings 把**此刻**的共享设置下发到音频引擎。
// 只允许在界面线程调用：App.Speed/EQ/Volume 是 UI 状态，后台 goroutine
// 直接读就是数据竞争。起播成功收尾用它，覆盖「加载中改了设置」的情况。
func (c *controller) applyCurrentPlaybackSettings() {
	if c.mp == nil {
		return
	}
	c.mp.SetSpeed(c.app.Speed)
	c.mp.SetEQ(c.app.EQ)
	// 音量走共享的落点，静音时由它统一折成 0（不能直接下发 app.Volume，
	// 否则启动时记住的非零音量会在静音状态下出声）。
	c.applyVolume()
}

// applyPlayerSetting 是共享设置（主窗播放栏 / 视频窗控件条）的落点。
//
// 两个窗口改的是同一份 PlayerSettings；这里把它落到音频引擎、媒体中心、
// KV 与 webview 回退路径上。视频窗自己的播放器由 view.VideoChrome 注册的
// 监听落（同一个设置对象），所以这里对原生窗不再重复下发。
func (c *controller) applyPlayerSetting(k view.PlayerSettingKind) {
	a := c.app
	switch k {
	case view.SettingVolume:
		c.applyVolume()
		if c.media != nil {
			c.media.SetVolume(a.Volume)
		}
		// webview 回退路径页面自己管音量，主窗静音时要显式同步过去；
		// 原生窗共享同一份设置，不需要。
		if a.VideoOpen && !c.vid.NativeActive() {
			c.vid.SetMuted(a.Muted)
		}
		a.Update(func() {})
	case view.SettingSpeed:
		dbgSlow("setSpeed", func() { c.mp.SetSpeed(a.Speed) })
		if c.media != nil {
			dbgSlow("media.SetRate", func() { c.media.SetRate(a.Speed) })
		}
		if a.VideoOpen && !c.vid.NativeActive() {
			dbgSlow("vid.SetSpeed", func() { c.vid.SetSpeed(a.Speed) })
		}
		_ = c.kv.SetString(prefSpeed, strconv.FormatFloat(a.Speed, 'f', -1, 64))
		a.Update(func() {})
	case view.SettingEQ:
		c.mp.SetEQ(a.EQ)
		_ = c.kv.SetString(prefEQ, strconv.FormatBool(a.EQ))
		a.Update(func() {})
	case view.SettingSponsor:
		c.sponsorChanged(a.Sponsor)
	}
	// 视频窗可能正暂停、没有自己的动画帧：主窗改了共享设置后叫它重画一帧，
	// 音量/倍速/均衡/跳过广告的视觉状态（含 SponsorStatus 状态点）才立刻
	// 同步。放在 switch 之后，状态已经写完。
	if a.VideoOpen && c.vid.NativeActive() {
		c.vid.Invalidate()
	}
}

// sponsorChanged 是广告跳过开关的副作用（查询 / 清空 / 落盘 / 状态点）。
// 开关本身已经由 PlayerSettings.SetSponsor 翻好，这里不再翻转。
func (c *controller) sponsorChanged(on bool) {
	a := c.app
	c.sponsorOn = on
	if on {
		_ = c.kv.SetString("sponsor_skip", "1")
		a.SponsorStatus = "loading"
		a.SponsorCount = 0
		a.SponsorReason = ""
		if t := a.Current(); t != nil && t.Cid != 0 {
			bvid, cid := t.Bvid, t.Cid
			go func() {
				segs, err := c.bl.FetchSponsorSegments(bvid, cid)
				status := "empty"
				switch {
				case err != nil:
					status = "error"
				case len(segs) > 0:
					status = "ok"
				}
				a.Update(func() {
					c.sponsor = segs
					a.SponsorSegments = toViewSegments(segs)
					a.SponsorStatus = status
					a.SponsorCount = len(segs)
					a.SponsorReason = sponsorReason(err)
					// 视频窗的进度条标记与「真的跳过」用同一份分段。
					c.vid.SetSponsorSegments(a.SponsorSegments)
				})
			}()
		}
	} else {
		_ = c.kv.SetString("sponsor_skip", "0")
		c.sponsor, c.skipped = nil, map[int]bool{}
		a.SponsorSegments = nil
		a.SponsorStatus = "off"
		a.SponsorCount = 0
		a.SponsorReason = ""
		c.vid.SetSponsorSegments(nil)
	}
	a.Update(func() {})
}

func (c *controller) toggleDanmaku() {
	a := c.app
	if a.Drawer != view.DrawerDanmaku {
		return
	}
	// 弹幕 / 评论都跟「浏览中」的那条（原版 videoInfo），不是正在播放的曲目。
	t := danmakuTarget(a)
	switch a.DanmakuTab {
	case view.TabReply:
		if needLoadComments(a) {
			c.loadComments(1)
		}
		return
	case view.TabChapters:
		c.ensureExtras()
		return
	case view.TabSubtitle:
		c.ensureExtras()
		c.retrySubtitles()
		return
	}
	if !needLoadDanmaku(a) {
		return
	}
	if t == nil || t.Cid == 0 {
		return
	}
	// 已经有一次**同一条视频**的弹幕拉取在途：连点忽略（原版刷新键 isLoading
	// 期间禁用）。起播预取与打开抽屉共用；目标不同的拉取不互相挡（各起请求，
	// 由请求代号决定谁的结果落地）。
	if danmakuLoadBlocked(c.danmakuInflightCid, t.Cid) {
		return
	}
	c.startDanmakuFetch(t.Cid)
}

// startDanmakuFetch 起一次弹幕拉取（起播预取与打开抽屉都走它）。
//
// 用请求代号保证只有最新一次的结果落地：预取 A 与抽屉 B 可能交错，旧结果
// 不能把用户正在看的那条盖回去。同时维护 DanmakuLoading（表头刷新键的转圈态）
// 与在途 cid（同一条视频的重复请求才挡）。
func (c *controller) startDanmakuFetch(cid int64) {
	a := c.app
	if c.dm == nil {
		return
	}
	c.danmakuReqID++
	reqID := c.danmakuReqID
	c.danmakuInflightCid = cid
	a.Update(func() { a.DanmakuLoading = true })
	go func() {
		// 与热力条 / 视频覆盖层共用 Store：同一条 cid 并发只发一次请求，
		// 切来切去命中缓存。
		items, err := c.dm.Get(cid)
		// 不管成败都要清 loading，否则表头刷新键会永远转圈。
		c.app.Update(func() {
			if c.danmakuReqID != reqID {
				return // 已被更新的请求取代，别清也别写
			}
			c.danmakuInflightCid = 0
			c.app.DanmakuLoading = false
			if err != nil || items == nil {
				return
			}
			c.app.Danmaku = toDanmakuList(items)
			c.app.DanmakuCid = cid
		})
	}()
}

// danmakuLoadBlocked 报告这次弹幕拉取是否该被忽略：已经有一次**同一条 cid**
// 的拉取在途时忽略（原版 isLoadingDanmaku 期间刷新键禁用，同一 cid 实际不会
// 发第二次）。目标不同的在途请求不挡（见 startDanmakuFetch 的请求代号）。
// 抽成纯函数便于单测。
func danmakuLoadBlocked(inflightCid, targetCid int64) bool {
	return inflightCid != 0 && inflightCid == targetCid
}

// maxDanmaku / maxComments 是内存里保留的弹幕/评论条数上限（原版也是这个量级）。
// 两个列表都走虚拟化 ui.List，每帧成本只跟可见行数有关，所以上限现在约束的是
// 内存驻留而非每帧构建；评论上限从 120 提到 240，用户能往回读得更远（超上限仍
// 从头部释放已读那批，见 retainComments）。
const (
	maxDanmaku  = 400
	maxComments = 240
)

// toDanmakuList 把弹幕条目转成视图弹幕，并裁到上限。
func toDanmakuList(items []danmaku.Item) []view.Danmaku {
	n := len(items)
	if n > maxDanmaku {
		n = maxDanmaku
	}
	out := make([]view.Danmaku, 0, n)
	for _, it := range items[:n] {
		out = append(out, view.Danmaku{Time: it.Time, Text: it.Text, Color: it.Color})
	}
	return out
}

// SponsorBlock 跳过的四个常量，逐值取自原版 player.tsx：
const (
	// sponsorLeadSeconds 是跳过的提前量：pos 落入 [start - lead, end) 即触发。
	// 原版 SPONSOR_SEGMENT_LEAD_SECONDS = 0.25。
	sponsorLeadSeconds = 0.25
	// sponsorSeekPadSeconds 是跳过后的落点 padding：seek 到 end + pad，
	// 避免正好落在段尾被再次触发（死循环）。原版 SPONSOR_SEEK_PAD_SECONDS = 0.05。
	sponsorSeekPadSeconds = 0.05
	// sponsorDurationTolerance 是视频时长容差：分段对应的 videoDuration 与
	// 实际 mediaDuration 相差超过该值则丢弃该分段。
	// 原版 SPONSOR_DURATION_TOLERANCE_SECONDS = 2。
	sponsorDurationTolerance = 2.0
	// sponsorToastMinInterval 是「已跳过恰饭片段」toast 的最短间隔。
	// 原版 SPONSOR_TOAST_MIN_INTERVAL_MS = 10_000。
	sponsorToastMinInterval = 10 * time.Second
)

// maybeSkipSponsor 在播放到跳过分段时自动跳过去。
// 逐值对齐原版 player.tsx 的 maybeSkipSponsor：
//   - 提前量 lead（pos >= start - lead 即触发）
//   - 落点 padding（seek 到 end + pad）
//   - 时长容差校验（videoDuration 与 mediaDuration 偏差 > 2s 则丢弃）
//   - 起点越界跳过（start >= mediaDuration 时不处理）
//   - toast 频控 10s
func (c *controller) maybeSkipSponsor(pos float64) {
	if !c.sponsorOn || len(c.sponsor) == 0 {
		return
	}
	for i, s := range c.sponsor {
		if c.skipped[i] {
			continue
		}
		// 时长容差校验：分段属于另一版视频则丢弃（原版同一条规则）。
		if s.VideoDuration > 0 && c.app.Dur > 0 {
			if diff := s.VideoDuration - c.app.Dur; diff < -sponsorDurationTolerance || diff > sponsorDurationTolerance {
				c.skipped[i] = true
				continue
			}
		}
		// 分段起点已在媒体时长之外：本帧的 pos 到不了它（原版
		// `if (start >= mediaDuration && hasDuration) continue`）。
		// 注意不标记 skipped：这不是「丢掉」，只是这一帧不处理。
		if c.app.Dur > 0 && s.Start >= c.app.Dur {
			continue
		}
		// 提前量：pos 落入 [start - lead, end) 即触发跳过。
		if pos >= s.Start-sponsorLeadSeconds && pos < s.End {
			c.skipped[i] = true
			log.Printf("跳过赞助分段 %.1f-%.1f (%s)", s.Start, s.End, s.Category)
			// 与原版一致：跳过时弹一条 toast，但频控（同一段只弹一次）。
			if time.Since(c.lastSponsorToast) > sponsorToastMinInterval {
				c.lastSponsorToast = time.Now()
				c.app.Notify("已跳过恰饭片段")
			}
			c.seek(s.End + sponsorSeekPadSeconds)
			return
		}
	}
}

// ---------------------------------------------------------------- 视频弹窗

// audioCtl 是「关掉视频窗之后把音频引擎摆到哪个状态」需要的最小面：
// *media.Player 满足它。抽出来是为了让关窗路径能无头断言「主窗 Playing
// 与引擎实际状态一致」（测试注入桩替身，不依赖声卡）。
type audioCtl interface {
	Pause()
	Resume()
	Playing() bool
	Buffering() bool
}

// silentAudio 在 c.mp 未初始化时兜底（测试 / 启动极早期）。
type silentAudio struct{}

func (silentAudio) Pause()          {}
func (silentAudio) Resume()         {}
func (silentAudio) Playing() bool   { return false }
func (silentAudio) Buffering() bool { return false }

// audio 返回音频引擎。测试可以用 audioStub 换掉。
func (c *controller) audio() audioCtl {
	if c.audioStub != nil {
		return c.audioStub
	}
	if c.mp == nil {
		return silentAudio{}
	}
	return c.mp
}

// audioPlaying 读引擎的实际播放状态。主窗的 Playing 是它在界面上的镜像，
// 任何「离开视频窗」的路径都要从它读回来，而不是手写 true / false。
func (c *controller) audioPlaying() bool { return c.audio().Playing() }

// audioBuffering 读引擎的运行中等待（暂停时恒 false，见 media.Player.Buffering）。
// 与 audioPlaying 一样只读状态，不碰网络/解码锁。
func (c *controller) audioBuffering() bool { return c.audio().Buffering() }

// finishPlaybackInit 收尾一次起播初始化，并再次核对请求代号。返回 false 表示
// 这次起播已经被更新的请求取代 —— 调用方必须原样退出，不能把新请求刚置上的
// Buffering 清掉（旧代码有 stale 检查只在闭包外，慢闭包会误清新状态）。
//
// 只改「初始化」这一组状态：运行中的 Waiting 在这里一并清零，成功路径随后
// 用 audioBuffering() 按引擎重新判定。
func (c *controller) finishPlaybackInit(stale func() bool) bool {
	if stale != nil && stale() {
		return false
	}
	c.app.Buffering = false
	c.app.Waiting = false
	return true
}

// videoBusyFor 把弹窗回传的状态翻成播放键忙态。Ready 的语义两条路径不同
// （原生 0/1，webview 是 readyState 0..4），所以这里只把 Ready==0 当作
// 「还没开始」；运行中的缓冲只看 State.Buffering（原生才有）。暂停、出错、
// 片尾一律不忙，避免错误/播完留下一个永远转的圆环。
func videoBusyFor(st video.State) view.PlayerBusy {
	if st.Err != "" || st.Paused {
		return view.PlayerIdle
	}
	if st.Buffering {
		return view.PlayerBuffering
	}
	if st.Ready == 0 {
		return view.PlayerLoading
	}
	return view.PlayerIdle
}

// applyVideoState 把弹窗状态落到主窗（OnState 的界面线程部分）。视频占着
// 声音时，主窗/迷你窗播放栏的播放键、进度与忙态都以这里为准；音频引擎虽然
// 暂停，它的 reportLoop 心跳在 OnProgress 里已被 VideoOpen 挡掉，不会覆盖。
func (c *controller) applyVideoState(st video.State) {
	if !c.app.VideoOpen {
		c.setVideoAwake(false)
		c.trackResume(st.Time)
		return
	}
	// 视频在播放/缓冲时保持屏幕常亮；暂停或出错后不再拦着息屏。
	c.setVideoAwake(!st.Paused && st.Err == "")
	if st.Duration > 0 {
		c.app.Dur = st.Duration
	}
	// 拖动进度条期间不要用回传的旧时间覆盖滑块绑定值；恢复后跟随视频时间，
	// 并同步系统媒体中心的 Position。
	if !c.app.Seeking() {
		c.app.Pos = st.Time
		c.syncMediaPosition(st.Time)
		c.trackResume(st.Time)
	} else {
		c.app.Pos = st.Time
	}
	c.app.Playing = !st.Paused && st.Err == ""
	c.app.VideoBusy = videoBusyFor(st)
}

// videoPlayingSettle 是「离开视频窗」之后跟随引擎的时长。
//
// 为什么要跟、不是只采一次：Resume() / Pause() 只是**请求**。音频引擎
// 重建流水线时 p.op 还是 nil（与 openVideo 那次起播竞态同一个窗口），这一枪
// 是空操作，而引擎会在几十~几百毫秒后自己开始出声；只采一次就会把「引擎
// 已经在放、按钮还是暂停」写死在界面上（用户报的接力那条路）。2s 覆盖两次
// 引擎心跳（reportLoop 每 500ms 一次），之后彻底退出跟随。
const videoPlayingSettle = 2 * time.Second

// applyVideoClose 收尾一次「离开视频窗」。调用方在界面线程上执行。
//
// 不变式：执行完之后主窗的 Playing 必须等于音频引擎的实际状态。所以这里
// **先决定引擎状态、再从引擎读回 Playing**，绝不手写 Playing 而让两边各说
// 各话（用户报的「有声音在放、界面却显示暂停」就是这一步分叉造成的）。
//
// 覆盖的路径：
//   - 暂停时关闭 / 播放中关闭 → video.RelayOnClose 判定（暂停不续播）；
//   - 切歌时的静默关闭（videoSilent）→ 不接力，引擎归新起播管；
//   - 弹窗里 Ctrl/Cmd+Q 退出（quitting）→ 引擎停在暂停；
//   - 自然播完（位置停在片尾）→ 不接力；
//   - 没有当前曲目 → 引擎停在暂停。
func (c *controller) applyVideoClose(st video.State) {
	a := c.app
	a.VideoOpen = false
	c.setVideoAwake(false)
	c.setBackgroundRun(false)
	defer c.syncBackgroundRun()
	// 视频窗的忙态与音频的运行中等待都不是「离开视频窗」之后的持久状态；
	// Playing 马上按引擎重读，Waiting 由下一次引擎心跳重新判定。
	a.VideoBusy = view.PlayerIdle
	a.Waiting = false
	// 分片源只服务这个窗口：窗口关了，本地服务与上游连接一起收掉。
	c.finishVideoOpen()
	c.closeHLSSession()
	c.clearVideoTracks()
	// 退出与切歌都不做音视接力：前者进程要没了，后者这一集马上被换掉。
	// 但两者的引擎归属不一样，不能一起 Pause：
	//
	//   - 退出：两个引擎都要停，不留声音。
	//   - 切歌：新一集已经在起播（甚至已经在放），这时 Pause 会把刚起来的
	//     新曲目按停。引擎归新起播管，这里只把 Playing 与它对平。
	if c.quitting {
		c.videoSilent = false
		c.audio().Pause()
		a.Playing = c.audioPlaying()
		return
	}
	if c.videoSilent {
		c.videoSilent = false
		a.Playing = c.audioPlaying()
		return
	}
	if a.Current() == nil {
		c.audio().Pause()
		a.Playing = c.audioPlaying()
		return
	}
	// 位置先接回来：即使不续播也要接（用户在暂停态关窗，再点播放应该从
	// 视频停下的地方继续，而不是回到 0）。
	c.flushProgress(st.Time)
	if st.Time > 0 {
		c.seek(st.Time)
	}
	if video.RelayOnClose(st) {
		c.audio().Resume()
	} else {
		// 不接力时**显式**停引擎：视频占着出声的那段时间里，音频引擎可能
		// 因为起播竞态（openVideo 的 Pause 落在 oto player 装上之前，是空
		// 操作）已经在放。只「不 Resume」会留下 UI 暂停、声音还在的残留。
		c.audio().Pause()
	}
	a.Playing = c.audioPlaying()
	a.Waiting = c.audioBuffering()
	// 接力这条路上，上面那一次采样可能读到过渡态（引擎流水线还在重建 /
	// oto player 还没装上）：记一段跟随窗口，接下来几次引擎心跳把 Playing
	// 继续往引擎上对（见 syncPlayingFromEngine）。
	c.playingSettle = time.Now().Add(videoPlayingSettle)
}

// syncPlayingFromEngine 在「刚离开视频窗」的过渡窗口里把主窗 Playing 与
// 音频引擎对平。只在 applyVideoClose 之后的 videoPlayingSettle 内生效；
// 窗口期过了就什么也不做（平时 Playing 由播放键 / 起播收尾各自维护）。
//
// 调用点：音频引擎的 reportLoop 心跳（wirePlayer 的 OnProgress，500ms 一次）。
// 选择这条心跳而不是另起一个定时器：它只在引擎活着的时候跑，也不会在测试里
// 留下后台 goroutine。
func (c *controller) syncPlayingFromEngine() {
	if c.app == nil || c.playingSettle.IsZero() {
		return
	}
	if time.Now().After(c.playingSettle) {
		c.playingSettle = time.Time{}
		return
	}
	// 又开了一集：视频占着声音，Playing 归 videoOpened 钉。
	if c.app.VideoOpen {
		return
	}
	if p := c.audioPlaying(); p != c.app.Playing {
		c.app.Playing = p
		if c.app.Win != nil {
			c.app.Update(func() {})
		}
	}
}

// wireVideo 把视频弹窗的回调接回来：
//   - 弹窗播放时主区进度跟随它，并持续记断点/上报；
//   - 弹窗关掉后把位置接回来；**播放中**关窗才把音频接着放（音视接力），
//     暂停/播完/退出都不续播（语义见 video.RelayOnClose）；
//   - 弹窗自然播完按播放模式续播。
func (c *controller) wireVideo() {
	// 主题令牌变化 → 视频窗。视频窗是独立窗口，不跑主窗的 Shell，读不到
	// a.Theme；不推这一手，主窗切浅色 / 深色 / 按时间 / 跟随系统（含跟随
	// 系统时桌面变档）之后它就停在开窗那一刻的深浅上，要关掉重开才生效
	// （用户 2026-11 报的那条回归）。四种外观档位都经 App.setTheme 汇到
	// 这一个回调里，高对比 / 减少透明度也走同一条路。
	//
	// 先推一次当前值：视频窗建窗时优先用 Manager 手里的主题（见
	// video.Manager.SetTheme / tryNative），这样「快照—建窗」之间主窗
	// 刚好换了档也不会让新窗带着旧令牌开出来。
	c.app.OnThemeChange = func(t view.Theme) { c.vid.SetTheme(t) }
	c.vid.SetTheme(c.app.Theme)

	// 共享设置（主窗播放栏 / 视频窗控件条同一份）的唯一落点：音频引擎、
	// 媒体中心、落盘、webview 回退路径。视频窗自己的播放器由它注册的
	// 监听落到（见 view.VideoChrome.init）。
	c.app.PlayerSettings.OnChange(c.applyPlayerSetting)
	c.app.PlayerSettings.SetPersist(func(k view.PlayerSettingKind) {
		if k == view.SettingVolume {
			_ = c.kv.SetString(prefVolume, strconv.FormatFloat(c.app.Volume, 'f', -1, 64))
		}
	})

	// 弹窗回调跑在窗口事件 goroutine 上，而它们读写界面状态，所以统一
	// 丢到 Win.Update（主线程）执行。
	c.vid.OnState(func(st video.State) {
		// 与音频进度同一套：主窗不可见时只更新状态、不请求重绘（视频弹窗
		// 每秒回传一次，主窗在后台时那些重绘都是白建）。
		// 视频时间每秒回传一次：与音频心跳同一条路，只刷进度信号（整窗重建
		// 只在播放态 / 忙态 / 时长变了或弹幕抽屉跟着进度高亮时发生）。
		runOnUI(c.app, !c.app.Hidden(), func() {
			c.app.ProgressTick(func() { c.applyVideoState(st) })
		}, liveOnly)
	})
	c.vid.OnClose(func(st video.State) {
		// 关窗回调跑在窗口事件 goroutine 上，界面状态的收尾统一回主线程。
		//
		// 这里的「关窗」是**退出视频播放**（关视频窗回主窗），不是退出应用：
		// 视频窗里没有任何一颗按钮能走到 c.quit()（退出应用只能从主窗发起）。
		c.app.Update(func() { c.applyVideoClose(st) })
	})
	c.vid.OnEnded(func() {
		// 看完：同主窗音频引擎，补一次「已看完」并清掉本地断点（见 finishProgress）。
		// 弹窗是独立页面，它的 onEnded 只回调到这里，所以这里就是它唯一的上报点。
		c.finishProgress()
		c.app.Update(func() { c.handleEnded() })
	})
	// 弹窗里按 Ctrl/Cmd+Q 退出整个应用。原版单窗下视频浮层与主窗共用同一个
	// keydown listener，这条在视频模式下也生效；原生版弹窗是独立窗口，所以由
	// 弹窗页面调 Video.Quit 回到这里。回调跑在窗口事件 goroutine 上，丢回主线程。
	c.vid.OnQuit(func() {
		c.app.Update(func() { c.quit() })
	})
	// 原生视频（ui/video）不可用：**不再自动回退**，而是弹一个应用内对话框
	// 问用户要不要改用 WebView 播放（开关归用户，见 video_fallback.go）。
	// 回调跑在窗口事件 goroutine 上，丢回界面线程。
	c.vid.OnFallback(func(p *video.FallbackPrompt) {
		runOnUI(c.app, !c.app.Hidden(), func() { c.showVideoFallbackPrompt(p) })
	})
	// 视频窗内点弹幕键：落盘并同步回所有入口（主窗设置菜单 / macOS 菜单）。
	// 回调跑在窗口事件 goroutine 上，统一丢到界面线程。
	c.vid.OnDanmakuToggle(func(on bool) {
		runOnUI(c.app, !c.app.Hidden(), func() {
			s := c.app.DanmakuStyle
			s.On = on
			c.setDanmakuStyle(s)
		})
	})
	// 视频窗设置面板里改弹幕基本设置（不透明度 / 字号 / 显示区域 / 同屏上限）：
	// 与顶栏那颗总开关走同一个落盘入口（setDanmakuStyle），已开着的窗口下一帧
	// 就按新值排版。回调跑在窗口事件 goroutine 上，丢回界面线程。
	c.vid.OnDanmakuStyle(func(s danmaku.Settings) {
		runOnUI(c.app, !c.app.Hidden(), func() { c.setDanmakuStyle(s) })
	})
	// 视频窗设置面板里的「原生视频播放」：这个开关的**唯一入口**在视频窗
	// （用户要求，主窗菜单里已移除）。落盘键仍是既有的 nativeVideoPlayer。
	c.vid.OnNativeToggle(func(on bool) {
		runOnUI(c.app, !c.app.Hidden(), func() { c.setNativeVideo(on) })
	})
	// 视频窗顶栏「置顶」键：落盘到新键 videoPinned（KV 只增不改）。
	// 与主窗迷你模式的固定一致，默认 false；迷你模式那颗本身不落盘（退出
	// 迷你模式就复位），所以这里不共用一个值，各记各的。回调跑在窗口
	// 事件 goroutine 上，状态与落盘统一回主线程。
	c.vid.OnPinToggle(func(on bool) {
		runOnUI(c.app, !c.app.Hidden(), func() { c.setVideoPinned(on) })
	})
	// 视频窗设置面板里的「清晰度」：点击按 B 站 qn 回主窗；主窗从缓存的
	// DASH 轨道里重选这一档、起新的本地 HLS 会话、让原生窗原地换源。
	c.vid.OnQualityPick(func(qn int) {
		runOnUI(c.app, !c.app.Hidden(), func() { c.switchVideoQuality(qn) })
	})
}

func (c *controller) openVideo() {
	// 打开视频窗要占住输出：先作废音频的自动重连，避免重连回来的音频
	// 在视频播放中突然出声。
	c.cancelAudioRecovery()
	t := c.app.Current()
	if t == nil || t.Cid == 0 {
		c.app.NotifyType("warning", "请先选择一个视频")
		c.app.Update(func() {})
		return
	}
	// 马上要多背一整套 WebView2：先把原生侧的闲页还给系统（见 memory.go）。
	trimMemory()
	// 弹窗自带声音：先把音频引擎停下来，避免双声。失败时再恢复。
	//
	// wasPlaying 取引擎的**实际**状态而不是 app.Playing：两者可能隔着一次
	// 没落地的映射（见 applyVideoClose 的不变式），以引擎为准才能原样还原。
	wasPlaying := c.audioPlaying()
	c.audio().Pause()
	c.app.Playing = c.audioPlaying()
	// 音频已停：它的运行中等待不能继续挂在主窗播放键上（视频窗自己的忙态
	// 由 OnState 回传；开窗失败时 restoreAudioAfterVideo 会清掉）。
	c.app.Waiting = false
	c.app.VideoBusy = view.PlayerIdle
	// 从这里到窗口真正开出来（videoOpened）是一段没有播放器的等待：取地址、
	// 取 DASH 索引、建窗。播放键靠这个位转圈，否则用户看到的是「点了没反应」。
	c.app.VideoOpening = true
	c.app.Update(func() {})
	// 下面这几项都是**界面线程**写的字段（a.Theme / c.sponsor / 热力 /
	// 播放位置与设置）：必须在起 goroutine 之前取好快照。以前 Pos / Speed /
	// Muted / Volume / VideoPinned 是在 goroutine 里直接读的，那是数据竞争
	// （用户切歌或拖进度条时后台正在读同一块内存）。
	theme := c.app.Theme
	sponsorSegs := toViewSegments(c.sponsor)
	heat, heatOn := c.app.DanmakuHeat, c.app.HeatOn
	startAt, speed := c.app.Pos, c.app.Speed
	muted := c.app.Muted || c.app.Volume <= 0
	pinned := c.app.VideoPinned
	// 清晰度偏好（落盘值）：0 = 旧默认（360P 优先）；>0 = 请求这一档，服务端
	// 按账号权限下发并在拿不到时降档（见 bilibili.GetDashAVByCidQn）。
	videoQuality := c.app.VideoQuality
	// 新的一次开窗：旧的轨道缓存与在途切换立刻作废。
	c.clearVideoTracks()
	// 打开代号：用户切集 / 关窗 / 再点一次之后，旧的这次取地址结果必须作废，
	// 不能把上一集开出来（也不能清掉新一次的状态）。
	c.videoOpenID.Add(1)
	openID := c.videoOpenID.Load()
	stale := func() bool { return c.videoOpenID.Load() != openID }
	aid, cid := int(t.Aid), int(t.Cid)
	cid64 := t.Cid
	title, cover := t.Title, t.Cover
	go func() {
		// 合流地址与 DASH 轨道是同一个接口的**两个不同参数**（platform=html5
		// 与 fnval=16），谁也不能省。它们过去是串行的：先等合流回来、再等
		// DASH 索引回来，两次 RTT 全部落在「点了播放到窗口开出来」这段空等里。
		// 现在并发取，起播只等较慢的那一个。
		var (
			u         bilibili.PlayURLInfo
			dash      bilibili.DashAVInfo
			fetchWait sync.WaitGroup
		)
		fetchWait.Add(2)
		go func() {
			defer fetchWait.Done()
			u = c.bl.GetUrlByCid(aid, cid)
		}()
		go func() {
			defer fetchWait.Done()
			dash = c.bl.GetDashAVByCidQn(aid, cid, videoQuality)
		}()
		fetchWait.Wait()
		if stale() {
			return
		}
		if u.URL == "" {
			runOnUI(c.app, !c.app.Hidden(), func() {
				if stale() {
					return
				}
				c.finishVideoOpen()
				c.app.NotifyType("error", "取播放地址失败")
				c.restoreAudioAfterVideo(wasPlaying)
			})
			return
		}
		combined := proxy.AudioURL(u.URL)

		// 视频源优先 DASH 分片（见 internal/dashhls）：旧合流 MP4 的 moov
		// 索引有几 MB 且在文件头，长视频起播要先读完才出第一帧。分片方案
		// 首帧前只读 init + sidx + 头几个分片。
		//
		// 任何一步不成立（接口没给 DASH、索引坏了、端口起不来）都静默退回
		// 合流，不打扰用户 —— 画质相同，没有功能差别。
		src, fallback := combined, ""
		session := c.startVideoHLSFrom(dash.Video, dash.Audio, dash.Duration, dash.OK, speed)
		if stale() {
			if session != nil {
				_ = session.Close()
			}
			return
		}
		if session != nil {
			src, fallback = session.URL(), combined
		}
		// 记下这一集的全部候选轨道：之后设置面板里切清晰度只在本机重选，
		// 不再请求接口（账号权限已经在这一份响应里体现过了）。
		if dash.OK {
			c.rememberVideoTracks(videoTrackSnapshot{
				aid:      aid,
				cid:      cid,
				duration: dash.Duration,
				audio:    dash.Audio,
				videos:   dash.VideoCandidates,
				combined: combined,
				quality:  dash.Quality,
			})
		}
		opts := video.Options{
			Src:         src,
			SrcFallback: fallback,
			Title:       title,
			Poster:      proxy.ImageURL(cover),
			StartAt:     startAt,
			Speed:       speed,
			// 弹窗起播就跟随主窗的静音状态；主窗有声音时弹窗也应有声音
			// （无手势时引擎只放行静音起播，页面在第一次交互时再取消静音，
			// 见 frontend/video.html 的起播策略）。
			Muted:  muted,
			Parent: c.app.Win,
			// 原生窗的标题栏与控件条按主窗这一帧的令牌画（深浅两态、高对比、
			// 减少透明度都跟着主窗走），见 internal/view/videochrome.go。
			Theme: theme,
			// 视频窗知道自己是哪一集：弹幕条目随后由 startVideoDanmaku
			// 从 Store 取（可能与抽屉 / 热力共用缓存）。
			DanmakuCid: cid64,
			// 设置类状态与主窗**同一份内存**：视频窗里调音量/倍速/均衡/
			// 广告跳过，主窗立刻看见；反之亦然。
			Shared: &c.app.PlayerSettings,
			// 恰饭分段：视频窗进度条画标记，开关打开时也按它跳过。
			SponsorSegments: sponsorSegs,
			// 弹幕热力：与主窗同一份（同一个 cid 缓存），控件条上那条热力带
			// 与主窗同一个 painter、同一段轨道宽度。
			DanmakuHeat: heat,
			HeatOn:      heatOn,
			// 视频窗置顶：开窗时用主窗落盘的值（默认 false，与迷你模式的
			// 固定一致），窗口里点图钉会经 OnPinToggle 落回同一键。
			VideoPinned: pinned,
			// 清晰度：只列这一次响应里实际给出的 AVC 档位（服务端按账号权限
			// 下发），当前选中档位报的是实际选中的轨道 qn。
			Qualities: toQualityOptions(dash.Qualities),
			Quality:   dash.Quality,
		}
		if err := c.vid.Open(opts); err != nil {
			// 原生不可用（Linux 缺 GStreamer 等）：不替用户回退，问他要不要
			// 改用 WebView。视频没开成，音频先接回主窗（用户还在听）。
			if prompt := videoOpenErrorPrompt(err); prompt != nil {
				runOnUI(c.app, !c.app.Hidden(), func() {
					if stale() {
						return
					}
					c.finishVideoOpen()
					c.restoreAudioAfterVideo(wasPlaying)
					c.showVideoFallbackPrompt(prompt)
				})
				return
			}
			runOnUI(c.app, !c.app.Hidden(), func() {
				if stale() {
					return
				}
				c.finishVideoOpen()
				c.app.NotifyType("error", actionFailText("打开视频窗口", err))
				c.restoreAudioAfterVideo(wasPlaying)
			})
			return
		}
		c.startVideoDanmaku(cid64)
		runOnUI(c.app, !c.app.Hidden(), func() {
			if stale() {
				// 窗口已经开出来了但这次请求已作废（用户在这期间切了集 /
				// 又点了一次）：关掉它，别让上一集顶掉新一集。
				c.vid.Close()
				return
			}
			c.videoOpened()
		})
	}()
}

// finishVideoOpen 收掉「正在开窗」这个忙态。
//
// 单独一个函数是为了每条出口都走同一句：开成、取地址失败、Open 失败、
// 用户提前关窗、切集。漏一条的表现是播放键永远转圈（用户会以为卡死了）。
func (c *controller) finishVideoOpen() {
	c.app.VideoOpening = false
}

// setVideoAwake 在视频窗播放期间阻止显示器休眠（KeepAwake），暂停 / 出错 /
// 关窗 / 退出时释放。真实窗口才调用 Power（无头测试没有运行中的 App）。
func (c *controller) setVideoAwake(on bool) {
	c.videoAwakeMu.Lock()
	defer c.videoAwakeMu.Unlock()
	if on {
		if c.videoAwake == nil && c.app != nil && c.app.Win != nil {
			c.videoAwake = powerKeepAwake("播放视频", true)
		}
		return
	}
	if c.videoAwake != nil {
		c.videoAwake()
		c.videoAwake = nil
	}
}

// setBackgroundRun 在窗口不可见且仍在后台播放时申请 KeepRunning，避免系统
// 把后台播放的应用降频 / App Nap；显示窗口、暂停、开视频窗或退出时释放。
func (c *controller) setBackgroundRun(on bool) {
	c.bgRunMu.Lock()
	defer c.bgRunMu.Unlock()
	if on {
		if c.bgRun == nil && c.app != nil && c.app.Win != nil {
			c.bgRun = powerKeepRunning("后台播放音频")
		}
		return
	}
	if c.bgRun != nil {
		c.bgRun()
		c.bgRun = nil
	}
}

// syncBackgroundRun 按当前状态对齐 KeepRunning：只有主窗不可见、音频在播、
// 且没有占着声音的视频窗时才持有。
func (c *controller) syncBackgroundRun() {
	on := c.app != nil && c.app.Playing && c.app.Hidden() && !c.app.VideoOpen
	c.setBackgroundRun(on)
}

// videoOpened 把「视频窗已经开着」这段时间的状态钉住：音频引擎暂停，主窗
// Playing 从引擎读回。
//
// 三条路径落到同一个状态：原生窗开成、原生不可用回退到 webview
// （ErrUnsupported / 起播失败 / 地址不合法），以及 webview 弹窗新建。
// 弹窗落定前可能有一次起播在后台把引擎拉起来了（openVideo 的 Pause 落在
// oto player 装上之前是空操作）：这里再钉一次，让「视频窗开着」和「引擎不出声」
// 保持一致而不靠运气。
func (c *controller) videoOpened() {
	if c.vid != nil && !c.vid.IsOpen() {
		// 开窗结果落定之前用户已经把它关掉了（关窗回调可能已经跑过）：
		// 不能再把 VideoOpen 置真，否则主窗永远以为视频还开着，
		// 空格 / 进度条都会一直发给一个不存在的弹窗。
		c.finishVideoOpen()
		c.closeHLSSession()
		c.app.Playing = c.audioPlaying()
		return
	}
	c.app.VideoOpen = true
	c.setVideoAwake(true)
	c.setBackgroundRun(false)
	// 窗口已经开出来：「正在开」这一段结束，忙态交给 OnState 回传的
	// VideoBusy（首帧之前先按空闲，避免没有依据的转圈）。
	c.finishVideoOpen()
	// 视频占着声音：音频引擎的等待位不再代表播放栏，清掉残留；视频的忙态
	// 由 OnState 每秒回传（首帧之前先按空闲，避免没有依据的转圈）。
	c.app.Waiting = false
	c.app.VideoBusy = view.PlayerIdle
	// 新的一次视频会话：上一次「离开视频窗」的跟随窗口到此为止。
	c.playingSettle = time.Time{}
	c.audio().Pause()
	c.app.Playing = c.audioPlaying()
}

// restoreAudioAfterVideo 弹窗没开成时把音频恢复回来。调用方在界面线程上。
// 恢复之后同样从引擎读回 Playing，不手写。
func (c *controller) restoreAudioAfterVideo(wasPlaying bool) {
	if wasPlaying {
		c.audio().Resume()
	}
	c.app.Playing = c.audioPlaying()
	c.app.VideoBusy = view.PlayerIdle
	c.app.Waiting = c.audioBuffering()
}

func (c *controller) closeVideo() {
	c.vid.Close()
	c.app.VideoOpen = false
	c.setVideoAwake(false)
	c.app.VideoBusy = view.PlayerIdle
	c.app.Waiting = false
	c.finishVideoOpen()
	c.closeHLSSession()
	c.clearVideoTracks()
	c.app.Update(func() {})
	trimMemory()
}

// ---------------------------------------------------------------- 小工具

func toMap(v any) map[string]any {
	if m, ok := v.(map[string]any); ok {
		return m
	}
	b, err := json.Marshal(v)
	if err != nil {
		return nil
	}
	var m map[string]any
	_ = json.Unmarshal(b, &m)
	return m
}

// parseDurText 把 "12:34" 或 "1:02:03" 转成秒。
func parseDurText(s string) int64 {
	if s == "" {
		return 0
	}
	parts := strings.Split(s, ":")
	var total int64
	for _, p := range parts {
		var n int64
		if _, err := fmt.Sscanf(p, "%d", &n); err != nil {
			return 0
		}
		total = total*60 + n
	}
	return total
}

// parseCountText 把 "1.2万" 转回数字。
func parseCountText(s string) int64 {
	if s == "" {
		return 0
	}
	mult := int64(1)
	switch {
	case strings.HasSuffix(s, "亿"):
		mult, s = 1e8, strings.TrimSuffix(s, "亿")
	case strings.HasSuffix(s, "万"):
		mult, s = 1e4, strings.TrimSuffix(s, "万")
	}
	var f float64
	if _, err := fmt.Sscanf(s, "%f", &f); err != nil {
		return 0
	}
	return int64(f * float64(mult))
}

// sectionIndex 返回分区在导航里的下标。
func sectionIndex(key string) int {
	for i, s := range view.Sections {
		if s.Key == key {
			return i
		}
	}
	return 0
}

// startVideoHLS 给这一集起一个本地 HLS 服务（见 internal/dashhls）。
//
// 返回 nil 表示「这次没有分片源」：接口没给 DASH、轨道缺 SegmentBase、索引
// 取不下来、端口起不来…… 任何一种都静默退回旧的合流 MP4。这里**不**报错
// 也不 toast：用户要的是「看视频」，走哪条取流路径是内部实现。
//
// 起出来的服务由 c.hls 持有，随视频窗关闭 / 切集 / 退出一起关掉。
func (c *controller) startVideoHLS(aid, cid int, speed float64) *dashhls.Session {
	// 兼容入口（测试 / 命令行探针）：自己取一次 DASH 轨道。
	wantQN := 0
	if c.app != nil {
		wantQN = c.app.VideoQuality
	}
	dash := c.bl.GetDashAVByCidQn(aid, cid, wantQN)
	return c.startVideoHLSFrom(dash.Video, dash.Audio, dash.Duration, dash.OK, speed)
}

// startVideoHLSFrom 用已经取好的 DASH 轨道起本地 HLS 服务。openVideo 把
// GetUrlByCid 与 GetDashAVByCidQn 并发跑，结果在这里落地 —— 起播延迟只等
// 较慢的那一个接口，而不是两次串行的 RTT。
func (c *controller) startVideoHLSFrom(v, a bilibili.DashTrack, dur float64, ok bool, speed float64) *dashhls.Session {
	session := c.newVideoHLSSession(v, a, dur, ok, speed)
	if session != nil {
		c.setHLSSession(session)
	}
	return session
}

// newVideoHLSSession 只建本地 HLS 会话、不接管 c.hls（清晰度切换要先起新
// 会话、换源成功后才 setHLSSession 关旧的，中间失败不能把旧会话关掉）。
func (c *controller) newVideoHLSSession(v, a bilibili.DashTrack, dur float64, ok bool, speed float64) *dashhls.Session {
	if video.PreferProgressive(runtime.GOOS, speed) {
		return nil
	}
	if !ok {
		return nil
	}
	session, err := dashhls.Start(
		dashhls.Track{
			BaseURL:    v.BaseURL,
			BackupURLs: v.BackupURL,
			InitRange:  v.SegmentBase.Initialization,
			IndexRange: v.SegmentBase.IndexRange,
			Codecs:     v.Codecs,
			MimeType:   v.MimeType,
			Bandwidth:  v.Bandwidth,
			Width:      v.Width,
			Height:     v.Height,
		},
		dashhls.Track{
			BaseURL:    a.BaseURL,
			BackupURLs: a.BackupURL,
			InitRange:  a.SegmentBase.Initialization,
			IndexRange: a.SegmentBase.IndexRange,
			Codecs:     a.Codecs,
			MimeType:   a.MimeType,
			Bandwidth:  a.Bandwidth,
		},
		dur,
	)
	if err != nil {
		// 只记一行、不带地址：签名 URL 会过期，进日志就是泄漏。
		log.Printf("视频分片源不可用，改用合流 MP4: %v", err)
		return nil
	}
	return session
}

// setHLSSession 换上一份新的 HLS 会话，并关掉上一份（切集时）。
func (c *controller) setHLSSession(s *dashhls.Session) {
	c.hlsMu.Lock()
	old := c.hls
	c.hls = s
	c.hlsMu.Unlock()
	if old != nil {
		_ = old.Close()
	}
}

// closeHLSSession 关掉当前的 HLS 会话（关窗 / 切集 / 退出）。可重复调用。
func (c *controller) closeHLSSession() {
	c.setHLSSession(nil)
}
