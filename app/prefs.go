package main

import (
	"context"
	"fmt"
	"log"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	qrcode "github.com/skip2/go-qrcode"

	"github.com/vst93/bili-fm/app/internal/view"
)

// 显示偏好的存储键（与原版 localStorage 的同名键对齐，方便用户迁移）。
const (
	prefSpeed                = "playbackRate"
	prefVolume               = "volume"
	prefEQ                   = "loudnessEqEnabled"
	prefCover                = "coverMode"
	prefAmbient              = "ambientBackgroundEnabled"
	prefPremium              = "premiumTexture"
	prefLowMemory            = "lowMemoryMode"
	prefTheme                = "appearanceTheme"
	prefTransparency         = "backgroundTransparency"
	prefRecTab               = "recommendTab"
	prefHistTab              = "historyTab"
	prefMiniPos              = "miniWindowPosition"
	prefLyricsColor          = "lyricsColor"
	prefLyricsSize           = "lyricsFontSize"
	prefLyricsOffset         = "lyricsOffset"
	prefLyricsOffsetRemember = "lyricsOffsetRemember"
	prefLyricsWidthRatio     = "lyricsWidthRatio"
	prefHeatOn               = "danmakuHeat"
	// 视频窗弹幕的基本设置（只增不改）：总开关 / 不透明度 / 字号档 / 显示
	// 区域 / 同屏上限。字号存档位 0~2、区域存 full|half，都是可读的稳定值，
	// 不存像素或布尔，换档位时旧值仍能退回默认。
	prefDanmakuOn          = "danmakuOn"
	prefDanmakuOpacity     = "danmakuOpacity"
	prefDanmakuFontSize    = "danmakuFontSize"
	prefDanmakuArea        = "danmakuArea"
	prefDanmakuMaxOnScreen = "danmakuMaxOnScreen"
	// prefNativeVideo 是「视频弹窗走系统媒体框架（ui/video）」的开关，默认开。
	// 关掉即固定走 webview（见 internal/video 的 SetNativeEnabled）。
	prefNativeVideo         = "nativeVideoPlayer"
	prefLyricsBgColor       = "lyricsBgColor"
	prefLyricsBgOpacity     = "lyricsBgOpacity"
	prefLyricsTextOpacity   = "lyricsTextOpacity"
	prefLyricsEnabled       = "desktopSubtitles"
	prefLyricsClickThrough  = "desktopSubtitlesClickThrough"
	prefLyricsX             = "desktopSubtitlesX"
	prefLyricsY             = "desktopSubtitlesY"
	prefLyricsPosValid      = "desktopSubtitlesPosValid"
	prefLyricsOpacityLegacy = "lyricsOpacity"
	prefSubtitleLang        = "subtitleLanguage"
	prefSubtitleFollow      = "subtitleFollow"
	prefDanmakuFollow       = "danmakuFollow"
	// prefMainPos 是主窗位置（浮窗应用：用户把它摆到哪，下次启动 / 从迷你窗
	// 回来就回到哪）。此前只记住迷你窗位置，主窗每次都居中。
	prefMainPos = "mainWindowPosition"
)

// prefVideoPinned 是视频窗「置顶」键（顶栏最左那颗图钉）的落盘值：**新键，
// 只增不改**。默认 false —— 与主窗迷你模式的固定一致（迷你模式默认不置顶）；
// 迷你模式那颗本身不落盘（退出迷你模式就复位），视频窗是独立窗口、值应当
// 跟用户走，所以两套语义各记各的，不复用同一个值。
const prefVideoPinned = "videoPinned"

// prefVideoQuality 是视频窗「清晰度」的落盘偏好（B 站 qn，整数）。**新键，
// 只增不改**；缺省 / 解析失败按 0 处理（0 = 旧默认：360P 优先，否则最小 AVC，
// 与加这个设置之前的行为一致）。
const prefVideoQuality = "videoQuality"

// loadPrefs 启动时读回显示偏好（原版把这些存在 localStorage，这里存本地 KV）。
func (c *controller) loadPrefs() {
	a := c.app
	transparency, err := strconv.ParseFloat(c.kv.String(prefTransparency), 64)
	if err != nil {
		transparency = 0
	}
	// 外观偏好四档：light / dark / auto / system。空值或未知值由 SetAppearance
	// （normalizeAppearance）归一成 light，所以老版本写的键、或将来新增的档位
	// 删掉，都只会退回默认，不会报错。system 落盘的仍是 "system"，不是
	// 解析后的 light/dark。
	a.SetAppearance(c.kv.String(prefTheme), transparency)
	if v := parseFloat(c.kv.String(prefSpeed)); v > 0 {
		a.Speed = v
	}
	if v := parseFloat(c.kv.String(prefVolume)); v >= 0 && c.kv.String(prefVolume) != "" {
		a.Volume = v
	}
	// 原版把「静音」也当成音量 0 持久化：重启后仍是静音（滑杆在 0、图标是
	// 静音图标）。所以读到 0 时把 Muted 也标上。
	a.Muted = a.Volume <= 0
	a.EQ = c.kv.String(prefEQ) == "true"
	if m := c.kv.String(prefCover); m == "square" {
		a.CoverMode = "square"
	}
	// 没有记录时用默认 true（原版默认开）。
	if c.kv.String(prefAmbient) == "false" {
		a.Ambient = false
	}
	if c.kv.String(prefPremium) == "false" {
		a.Premium = false
	}
	// 低内存模式（新键，只增不改）：默认关，显式写过 "true" 才开。渲染
	// 后端在首帧前选定，切换后要重启才生效（见 memory.go）。
	a.LowMemory = c.kv.String(prefLowMemory) == "true"
	// 抽屉表头的 tab 记忆（原版 recommendList / historyList 各自持久化）。
	if v := c.kv.String(prefRecTab); v == view.RecRecommend {
		a.RecTab = v
	}
	if v := c.kv.String(prefHistTab); v == view.HistWatchLater {
		a.HistTab = v
	}
	// 桌面字幕：颜色必须是 #rrggbb；数值做范围夹取，防止旧配置/手改把
	// 字号或透明度弄成不可读的值。
	if v := c.kv.String(prefLyricsColor); validHexColor(v) {
		a.LyricsColor = v
	}
	if v := c.kv.String(prefLyricsBgColor); validHexColor(v) {
		a.LyricsBgColor = v
	}
	// 微调默认不记住：只有显式勾选“记住”才读回上次的值，否则从 0 开始。
	a.LyricsOffsetRemember = c.kv.String(prefLyricsOffsetRemember) == "true"
	if a.LyricsOffsetRemember {
		if v := parseFloat(c.kv.String(prefLyricsOffset)); v >= -10 && v <= 10 {
			a.LyricsOffset = v
		}
	}
	if v := parseFloat(c.kv.String(prefLyricsSize)); v >= 14 && v <= 30 {
		a.LyricsFontSize = v
	}
	if v := parseFloat(c.kv.String(prefLyricsWidthRatio)); v >= 0.2 && v <= 0.8 {
		a.LyricsWidthRatio = v
	}
	// 旧版只有一个透明度：迁移为背景透明度，文字保持 1。
	if v := parseFloat(c.kv.String(prefLyricsOpacityLegacy)); v >= 0 && v <= 1 {
		a.LyricsBgOpacity = v
	}
	if v := parseFloat(c.kv.String(prefLyricsBgOpacity)); v >= 0 && v <= 1 {
		a.LyricsBgOpacity = v
	}
	if v := parseFloat(c.kv.String(prefLyricsTextOpacity)); v >= 0 && v <= 1 {
		a.LyricsTextOpacity = v
	}
	if v := c.kv.String(prefSubtitleFollow); v != "" {
		a.SubtitleFollow = v != "false"
	}
	if v := c.kv.String(prefDanmakuFollow); v != "" {
		a.DanmakuAutoScroll = v != "false"
	}
	if c.kv.String(prefLyricsEnabled) == "true" {
		a.LyricsEnabled = true
	}
	if c.kv.String(prefLyricsClickThrough) == "true" {
		a.LyricsClickThrough = true
	}
	if v := c.kv.String(prefHeatOn); v != "" {
		a.HeatOn = v != "false"
	}
	// 原生视频默认开：只有明确写过 "false" 才关（老版本没有这个键）。
	a.NativeVideo = c.kv.String(prefNativeVideo) != "false"
	// 视频窗置顶：键不存在（老版本）时默认 false —— 与主窗迷你模式的固定
	// 一致（迷你模式默认不置顶，那份状态本身也不落盘）。只有明确写过 "true"
	// 才置顶，与 NativeVideo 同一个读法（布尔值只认字面量，不认其它字符串）。
	a.VideoPinned = c.kv.String(prefVideoPinned) == "true"
	if v, err := strconv.Atoi(c.kv.String(prefVideoQuality)); err == nil && v >= 0 {
		a.VideoQuality = v
	}
	// 视频窗弹幕：键不存在（老版本）时用默认值（开 / 100% / 中 / 整屏 / 60）。
	c.loadDanmakuPrefs()
	// c.vid 在部分单测里没有（只构造 controller 的子集），与 c.media 一样
	// 判空后再下发。
	if c.vid != nil {
		c.vid.SetNativeEnabled(a.NativeVideo)
	}
	c.subtitleLangPref = c.kv.String(prefSubtitleLang)
}

func (c *controller) persistAppearance() {
	_ = c.kv.SetString(prefTheme, c.app.AppearancePref())
	_ = c.kv.SetString(prefTransparency, strconv.FormatFloat(c.app.Theme.Transparency, 'f', -1, 64))
}

// validHexColor 接受 #rrggbb（桌面字幕配置只开放这一种格式）。
func validHexColor(s string) bool {
	if len(s) != 7 || s[0] != '#' {
		return false
	}
	for _, r := range s[1:] {
		if (r < '0' || r > '9') && (r < 'a' || r > 'f') && (r < 'A' || r > 'F') {
			return false
		}
	}
	return true
}

func parseFloat(s string) float64 {
	f, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0
	}
	return f
}

// setSpeed 设置倍速并落盘。
func (c *controller) setSpeed(v float64) {
	// 只改共享设置：引擎 / 媒体中心 / 落盘 / 视频窗都在 applyPlayerSetting
	// （以及视频窗自己的监听）里，一处落点。
	c.app.PlayerSettings.SetSpeed(v)
}

// dbgSlow 打印耗时超过 30ms 的步骤（排查界面卡顿用）。
func dbgSlow(name string, fn func()) {
	t0 := time.Now()
	fn()
	if d := time.Since(t0); d > 30*time.Millisecond {
		log.Printf("[slow] %s 用了 %v", name, d)
	}
}

// setVolume 设置音量（按原版语义：音量与静音是同一个事实）。实际下发见
// applyPlayerSetting：主窗引擎、媒体中心、视频窗、webview 回退都在那里。
func (c *controller) setVolume(v float64) {
	c.app.PlayerSettings.SetVolume(v)
}

// persistVolume 只把音量写盘。单独拆出来是因为拖滑杆时每帧都会调
// setVolume，而落盘只在松手时做一次（原版同样的分工）。
func (c *controller) persistVolume(v float64) {
	_ = c.kv.SetString(prefVolume, strconv.FormatFloat(v, 'f', -1, 64))
}

// toggleMute 切换静音（原版音量弹层的静音键；主窗/mini 的音量键也走这里）。
//
// 原版的静音键不是「翻一个布尔」，而是把音量写成 0 / 写回上次音量：
//
//	if (volume === 0) { handleVolumeChange(lastVolumeRef.current || 1); persistVolume(restored); }
//	else             { handleVolumeChange(0); persistVolume(0); }
//
// 于是点静音时音量滑杆会一起归零、图标转静音，解除时回到之前的音量；静音态
// 也随音量一起落盘（重启后仍是静音）。此前原生版用独立的 Muted 布尔：静音时
// 音量/滑杆停在原值，且不落盘 —— 两处都与原版对不上。
func (c *controller) toggleMute() {
	// ToggleMute 内部走 SetVolume（0 ↔ 上次音量），并调用共享设置的落盘钩子；
	// 这里再显式写一次：单元测试直接构造 controller 时没有 wireVideo 注册的
	// 钩子，静音仍要落盘（原版 persistVolume(0)）。
	c.app.PlayerSettings.ToggleMute()
	c.persistVolume(c.app.Volume)
}

// muteToggleState 计算点一次静音键之后的（音量, 记住的上次音量）。纯函数，
// 便于单测逐值钉住原版的两条分支：
//
//	volume > 0  → (0, volume)          归零并记住当前音量
//	volume == 0 → (last || 1, 该值)     恢复到记住的音量，没记录就回到 1
func muteToggleState(volume, lastVolume float64) (float64, float64) {
	if volume > 0 {
		return 0, volume
	}
	if lastVolume <= 0 {
		return 1, 1
	}
	return lastVolume, lastVolume
}

// applyVolume 把当前音量/静音真正下发到引擎。
func (c *controller) applyVolume() {
	if c.mp == nil {
		return
	}
	v := c.app.Volume
	if c.app.Muted {
		v = 0
	}
	c.mp.SetVolume(v)
}

// setCoverMode 切换碟片/封面模式并落盘。
func (c *controller) setCoverMode(mode string) {
	c.app.CoverMode = mode
	_ = c.kv.SetString(prefCover, mode)
	c.app.Update(func() {})
}

// toggleAmbient 切换封面背景（氛围光）并落盘。
func (c *controller) toggleAmbient() {
	c.app.Ambient = !c.app.Ambient
	_ = c.kv.SetString(prefAmbient, strconv.FormatBool(c.app.Ambient))
	c.app.Update(func() {})
}

// togglePremium 切换高级质感并落盘。
func (c *controller) togglePremium() {
	c.app.Premium = !c.app.Premium
	_ = c.kv.SetString(prefPremium, strconv.FormatBool(c.app.Premium))
	c.app.Update(func() {})
}

// lowMemoryRestartModal 是切换低内存模式后的重启确认框。
func lowMemoryRestartModal(on bool) *view.Modal {
	msg := "低内存模式将在重启应用后开启：改用 CPU 渲染，内存占用更低，但动画流畅度会下降。"
	if !on {
		msg = "低内存模式将在重启应用后关闭：恢复 GPU 渲染，内存占用会升高，动画恢复流畅。"
	}
	return &view.Modal{
		Kind:    "message",
		Type:    "info",
		Title:   "低内存模式",
		Message: msg,
		Buttons: []view.ModalButton{
			{Label: "立即重启", Primary: true, OnClick: func() { mygo.App.Relaunch() }},
			{Label: "稍后"},
		},
	}
}

// setLowMemory 设置低内存模式偏好并落盘，供设置菜单与 macOS 原生菜单共用。
// 渲染后端在首帧前选定，所以这里只保存偏好并弹「重启生效」确认框。
func (c *controller) setLowMemory(on bool) {
	if c.app == nil {
		return
	}
	changed := c.app.LowMemory != on
	c.app.LowMemory = on
	if c.kv != nil {
		_ = c.kv.SetString(prefLowMemory, strconv.FormatBool(on))
	}
	c.syncMenuToggles()
	if changed && c.app.Win != nil {
		c.app.Modal = lowMemoryRestartModal(on)
	}
	c.app.Update(func() {})
}

// toggleLowMemory 切换低内存模式。
func (c *controller) toggleLowMemory() {
	c.setLowMemory(!c.app.LowMemory)
}

// showAbout 打开「关于应用」对话框（原版菜单里的关于）。
func (c *controller) showAbout() {
	v := mygo.App.Version()
	if v == "" {
		v = c.bl.GetAppVersion().Version
	}
	c.app.Modal = &view.Modal{
		Kind:      "message",
		Type:      "info",
		Title:     "关于 bili-FM",
		Message:   fmt.Sprintf("用音频收听 B 站内容：既是播放器，也是学习工具。\n\n版本 v%s", v),
		LinkLabel: "项目地址：github.com/vst93/bili-fm",
		LinkURL:   "https://github.com/vst93/bili-fm",
		Buttons:   []view.ModalButton{{Label: "好的", Primary: true}},
	}
	c.app.Update(func() {})
}

// showShortcuts 打开「快捷键」对话框。
func (c *controller) showShortcuts() {
	c.app.Modal = &view.Modal{
		Kind:  "message",
		Type:  "info",
		Title: "快捷键",
		Message: "播放 / 暂停：空格键\n" +
			"上一首：←\n" +
			"下一首：→\n" +
			"音量：↑ / ↓\n" +
			"最小化：Ctrl/Cmd + W\n" +
			"退出：Ctrl/Cmd + Q",
		// 原版这一条主按钮文案是「知道了」。
		Buttons: []view.ModalButton{{Label: "知道了", Primary: true}},
	}
	c.app.Update(func() {})
}

// checkUpdate 检查更新：与原版的「设置 → 检查更新」一致，弹的是应用内的液态
// 玻璃对话框（同「关于应用」「快捷键」），而不是 updater 插件的独立原生窗口。
//
// 流程照抄原版 titleBar.tsx 的 handleCheckUpdate / handleDownloadUpdate：
//
//	检查更新中 →（已是最新 | 检查失败 | 发现新版本）
//	发现新版本 →「立即更新」→ 下载中 → 更新完成（重启）
//
// 每一步都在同一套对话框里原地切换内容。
func (c *controller) checkUpdate() {
	c.runUpdateCheck(true)
}

// runUpdateCheck 是检查更新流程的共同入口。user 为真时（用户主动点）先弹
// 「正在检查更新…」的加载框，并在结果是最新版 / 失败时也给反馈；user 为假时
// （后台自动检查）静默跑，只在真的发现新版本、且不打断用户时才弹框（见
// update_auto.go 的每日门禁 / 只提示一次 / 挂起逻辑）。
func (c *controller) runUpdateCheck(user bool) {
	a := c.app
	if a == nil {
		return
	}
	// Store 版只能由 Microsoft Store 更新；不要再碰 GitHub 更新包。整条自动
	// 链路（含两个门禁 KV 键）都不走。
	if c.storeBuild() {
		if user {
			a.Modal = updateStoreModal()
			c.repaint()
		}
		return
	}
	// 不能自更新的构建（开发构建 / 包管理器安装）连自动检查都不发起 —— 与
	// main.go 启动处的门禁同一个判断，放在这里让无头测试也能覆盖。
	if !user && !c.updaterOn() {
		return
	}
	today := c.updateDay()
	// 每日一次：自动检查当天已查过就跳过。手动检查不受这道门禁限制。
	if !user && c.updatePref(prefUpdateCheckedOn) == today {
		return
	}
	// 新一轮检查取代所有旧的检查与挂起结果（旧结果不再有资格弹框）。
	c.updatePending.Store(nil)
	c.updateGen++
	gen := c.updateGen
	c.cancelUpdateCtx()
	ctx, cancel := context.WithCancel(context.Background())
	c.updateCancel = cancel

	if user {
		a.Modal = updateCheckingModal(func() { c.cancelUpdate(gen) })
		c.repaint()
	}

	check := c.updateCheck()
	go func() {
		up, err := check(ctx)
		// 结果落到界面线程（与用户点菜单同一条路径），界面线程从不等待网络。
		c.onUI(func() { c.finishUpdateCheck(user, gen, today, up, err) })
	}()
}

// installUpdate 下载并安装找到的新版本，全程在同一个对话框里显示进度。
func (c *controller) installUpdate(up *mygo.Update) {
	a := c.app
	if a == nil || a.Win == nil {
		return
	}
	c.updateGen++
	gen := c.updateGen
	c.cancelUpdateCtx()
	ctx, cancel := context.WithCancel(context.Background())
	c.updateCancel = cancel

	a.Modal = updateDownloadingModal(up.Version, 0, 0, func() { c.cancelUpdate(gen) })
	a.Update(func() {})

	go func() {
		err := up.Install(ctx, func(downloaded, total int64) {
			a.Update(func() {
				if c.updateGen != gen {
					return
				}
				a.Modal = updateDownloadingModal(up.Version, downloaded, total,
					func() { c.cancelUpdate(gen) })
			})
		})
		a.Update(func() {
			if c.updateGen != gen {
				return
			}
			c.updateCancel = nil
			if err != nil {
				a.Modal = updateFailedModal(updateFailText(err, false), "更新失败")
				return
			}
			// 重启交回框架：mygo 0.9.2 起单实例锁持有到进程退出，Relaunch 起的
			// 新进程会等这次退出完成再接手（旧版本可能在旧进程还没退干净时就
			// 抢到了锁，变成两个实例）。不要换成自拼启动命令。
			a.Modal = updateReadyModal(func() { mygo.App.Relaunch() })
		})
	}()
}

// cancelUpdate 取消当前更新流程并关掉面板（用户点「取消」/「稍后再说」或
// 关掉对话框）。换代让在途的检查 / 下载回调失效。
func (c *controller) cancelUpdate(gen int) {
	if c.updateGen != gen {
		return
	}
	c.updateGen++
	c.cancelUpdateCtx()
	c.closeModal()
}

func (c *controller) cancelUpdateCtx() {
	if c.updateCancel != nil {
		c.updateCancel()
		c.updateCancel = nil
	}
}

// closeModal 关闭当前对话框（登录框走 closeLogin）。同时让在途的更新检查 /
// 下载失效（Esc / 点背景关闭也要真的取消，而不只是隐藏面板）。
func (c *controller) closeModal() {
	c.updateGen++
	c.cancelUpdateCtx()
	c.updateManual = false
	c.app.Modal = nil
	c.repaint()
}

// ---------------------------------------------------------------- 更新对话框
//
// 这几个构造函数把更新流程的每个阶段包成应用内的 Modal（Kind == "message"，
// 复用 dialogTypeStyleFor 的图标 / 强调色 / Spinner）。拆成纯函数便于单测
// 逐字段断言（见 main_test.go 的 TestUpdateModals）。

func updateCheckingModal(onCancel func()) *view.Modal {
	return &view.Modal{
		Kind:    "message",
		Type:    "loading",
		Title:   "检查更新",
		Message: "正在检查更新…",
		Buttons: []view.ModalButton{{Label: "取消", OnClick: onCancel}},
	}
}

func updateUpToDateModal() *view.Modal {
	return &view.Modal{
		Kind:    "message",
		Type:    "success",
		Title:   "检查更新",
		Message: "当前已是最新版本",
		Buttons: []view.ModalButton{{Label: "好的", Primary: true}},
	}
}

// updateStoreModal 是 Microsoft Store 安装版本的「检查更新」结果：商店负责
// 更新，应用内不提供 GitHub 下载入口（Store 政策也不允许）。
func updateStoreModal() *view.Modal {
	return &view.Modal{
		Kind:    "message",
		Type:    "info",
		Title:   "检查更新",
		Message: "Microsoft Store 版本会随商店自动更新。\n如需立即检查，请打开 Microsoft Store → 库 → 获取更新。",
		Buttons: []view.ModalButton{{Label: "好的", Primary: true}},
	}
}

func updateDisabledModal() *view.Modal {
	return &view.Modal{
		Kind:      "message",
		Type:      "info",
		Title:     "检查更新",
		Message:   "当前构建不支持应用内更新（开发构建，或由包管理器安装）。\n可前往下载页面获取最新版本。",
		LinkLabel: "下载页面：github.com/vst93/bili-fm/releases",
		LinkURL:   "https://github.com/vst93/bili-fm/releases/latest",
		Buttons:   []view.ModalButton{{Label: "好的", Primary: true}},
	}
}

// updateFailText 把更新流程的底层错误翻成用户能看懂的中文。
//
// 背景（用户 2026-10-18 晚间 ③）：检查更新失败时，对话框直接把 mygo 的英文
// 报错贴出来（清单缺失 / 没有发行版本 / 网络错误的原文都是英文），用户看到
// 一串英文一头雾水。这里按种类分区给中文提示，原文只进日志：
//
//   - 网络/服务异常（超时、DNS、连接、TLS、EOF、5xx）→ 提示检查网络；
//   - 确实没有可用的发行版本（清单缺失 / 404 / 没有 release）→ 提示稍后再试；
//   - 其它 → 检查失败 / 更新失败，请稍后重试。
//
// checking 区分「检查」与「下载安装」两个阶段，只说用户当时在等的那件事。
func updateFailText(err error, checking bool) string {
	if err == nil {
		return ""
	}
	raw := err.Error()
	stage := "下载安装"
	if checking {
		stage = "检查"
	}
	log.Printf("更新：%s失败（原始错误：%s）", stage, raw)
	lower := strings.ToLower(raw)
	for _, s := range []string{"timeout", "deadline", "no such host", "connection", "tls", "eof", "network", "proxy", "unreachable", "502", "503", "504"} {
		if strings.Contains(lower, s) {
			return "网络连接失败，请检查网络后重试"
		}
	}
	for _, s := range []string{"manifest", "release", "not found", "no such", "404", "incomplete", "empty"} {
		if strings.Contains(lower, s) {
			return "暂时没有可用的发行版本，请稍后再试"
		}
	}
	if checking {
		return "检查更新失败，请稍后重试"
	}
	return "更新下载或安装失败，请稍后重试"
}

func updateFailedModal(msg, title string) *view.Modal {
	return &view.Modal{
		Kind:    "message",
		Type:    "error",
		Title:   title,
		Message: msg,
		Buttons: []view.ModalButton{{Label: "确定", Primary: true}},
	}
}

func updateAvailableModal(version string, onInstall, onLater func()) *view.Modal {
	return &view.Modal{
		Kind:    "message",
		Type:    "question",
		Title:   "发现新版本",
		Message: fmt.Sprintf("新版本 v%s 已发布\n是否立即下载并安装更新？", version),
		Buttons: []view.ModalButton{
			{Label: "立即更新", Primary: true, OnClick: onInstall},
			{Label: "稍后再说", OnClick: onLater},
		},
	}
}

// updateDownloadingModal 描述下载中的进度框。total 为 0（尚未收到总长）时
// 只报已下载字节数，与原版一致。
func updateDownloadingModal(version string, downloaded, total int64, onCancel func()) *view.Modal {
	var msg string
	if total > 0 {
		pct := downloaded * 100 / total
		msg = fmt.Sprintf("正在下载 v%s… %d%%\n%s / %s",
			version, pct, formatBytes(downloaded), formatBytes(total))
	} else {
		msg = fmt.Sprintf("正在下载 v%s… %s", version, formatBytes(downloaded))
	}
	return &view.Modal{
		Kind:    "message",
		Type:    "loading",
		Title:   "正在下载更新",
		Message: msg,
		Buttons: []view.ModalButton{{Label: "取消", OnClick: onCancel}},
	}
}

func updateReadyModal(onRelaunch func()) *view.Modal {
	return &view.Modal{
		Kind:    "message",
		Type:    "success",
		Title:   "更新完成",
		Message: "新版本已安装，重启应用即可使用。",
		Buttons: []view.ModalButton{{Label: "立即重启", Primary: true, OnClick: onRelaunch}},
	}
}

// formatBytes 把字节数格式化成人类可读的 KB / MB / GB（原版 titleBar.tsx 的
// formatBytes）。
func formatBytes(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%.0f B", float64(n))
	}
	val := float64(n)
	for _, u := range []string{"KB", "MB", "GB"} {
		val /= unit
		if val < unit {
			return fmt.Sprintf("%.1f %s", val, u)
		}
	}
	return fmt.Sprintf("%.1f TB", val/unit)
}

// ---------------------------------------------------------------- 扫码登录

// login 打开登录面板：取二维码、生成位图、后台轮询扫码状态。
//
// 轮询在用户关闭面板或扫码成功后停止（loginGen 换代）。
func (c *controller) login() {
	a := c.app
	c.loginGen++
	gen := c.loginGen
	a.Modal = &view.Modal{Kind: "login", Title: "使用 B站 App 扫码登录"}
	a.Update(func() {})

	go func() {
		url, err := c.bl.GetLoginQRCode()
		if err != nil {
			log.Printf("取二维码失败（原始错误：%v）", err)
			a.Update(func() {
				// 原始错误只进日志：对话框里给中文原因（同 toast 的策略，见 main.go
				// 的 failReason）。
				a.Modal = &view.Modal{Kind: "message", Type: "error", Title: "登录失败", Message: "取二维码失败：" + failReason(err)}
			})
			return
		}
		bmp := qrBitmap(url)
		a.Update(func() {
			if c.loginGen == gen && a.Modal != nil && a.Modal.Kind == "login" {
				a.Modal.QR = bmp
			}
		})

		// 轮询扫码状态：每 2 秒一次，最多 90 次（3 分钟）。
		for i := 0; i < 90; i++ {
			time.Sleep(2 * time.Second)
			if c.loginGen != gen {
				return // 面板被关掉 / 重新发起登录
			}
			if c.bl.GetLoginQRCodeStatus() {
				info := c.bl.GetBLUserInfo()
				a.Update(func() {
					if c.loginGen != gen {
						return
					}
					a.LoggedIn = true
					if info != nil {
						a.UName = info.Uname
						a.Face = info.Face
						_ = c.kv.SetString("uname", info.Uname)
						_ = c.kv.SetString("face", info.Face)
						_ = c.kv.SetString("mid", strconv.Itoa(info.Mid))
					}
					c.bl.SetLoginStatus(true)
					a.Modal = nil
					// 登录成功 = 换账号：旧账号的浏览列表 / 收藏夹 / 游标全部
					// 作废，再在当前界面线程上重拉当前列表。不能放在 sleep
					// 后的 goroutine 里读 c.app.Drawer —— 那时用户可能已经切走。
					c.invalidateBrowsingForAccount()
					c.reloadBrowsingAfterAccountChange()
					// 字幕要登录才可用（见 player_extras.go 的 subtitlesAvailable）：
					// 起播那一刻还没登录时整块是空的，这里补拉一次。
					c.retrySubtitles()
					a.Notify("登录成功")
				})
				return
			}
		}
		a.Update(func() {
			if c.loginGen != gen {
				return
			}
			a.Modal = &view.Modal{Kind: "message", Type: "warning", Title: "登录超时", Message: "二维码已过期，请重新登录。"}
		})
	}()
}

// closeLogin 关闭登录面板并停止轮询。
func (c *controller) closeLogin() {
	c.loginGen++
	c.app.Modal = nil
	c.app.Update(func() {})
}

// qrBitmap 把一段文本编成二维码位图。
func qrBitmap(text string) *ui.Bitmap {
	q, err := qrcode.New(text, qrcode.Medium)
	if err != nil {
		log.Printf("生成二维码失败: %v", err)
		return nil
	}
	png, err := q.PNG(320)
	if err != nil {
		log.Printf("编码二维码 PNG 失败: %v", err)
		return nil
	}
	bmp, err := ui.DecodeBitmap(png)
	if err != nil {
		log.Printf("解码二维码位图失败: %v", err)
		return nil
	}
	return bmp
}
