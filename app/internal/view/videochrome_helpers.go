package view

import (
	"time"

	"github.com/egoist/mygo/ui"
)

// ---------------------------------------------------------------- 动作

func (v *VideoChrome) togglePlay() {
	switch {
	case v.Pl == nil:
	case v.Pl.Playing():
		v.Pl.Pause()
	case v.Pl.Ended():
		v.Pl.Seek(0)
		v.Pl.Play()
		if v.OnReplay != nil {
			v.OnReplay()
		}
	default:
		v.Pl.Play()
	}
}

func (v *VideoChrome) seekTo(sec float64) {
	if v.Pl == nil {
		return
	}
	dur := v.Pl.Duration().Seconds()
	v.Pl.Seek(time.Duration(clampF(sec, 0, maxF64(dur, sec)) * float64(time.Second)))
}

// nudge 按 ← / → 走一步（原版的 10s）。
func (v *VideoChrome) nudge(delta float64) {
	if v.Pl == nil {
		return
	}
	target := v.Pl.Position().Seconds() + delta
	dur := v.Pl.Duration().Seconds()
	if dur > 0 && target > dur {
		target = dur
	}
	v.seek.value = clampF(target, 0, maxF64(dur, 0))
	v.seek.wasHeld = false
	// 键盘 seek 不走滑块：自己把 busy / 落点挂上，否则下一帧滑块会被
	// 旧位置拽回（与拖动松手后的等待同一条）。
	v.seek.target, v.seek.hasTarget = v.seek.value, true
	v.seek.busy, v.seek.seekAt = true, time.Now()
	v.seek.stableAt = time.Now()
	v.seekTo(target)
}

// toggleMute / setVolume 改的是共享设置；本窗口的监听会把新值落到播放器，
// 主窗的监听会把同一个值落到音频引擎 —— 两边不各写一套。
func (v *VideoChrome) toggleMute() { v.settings().ToggleMute() }

func (v *VideoChrome) setVolume(x float64) { v.settings().SetVolume(x) }

func (v *VideoChrome) nudgeVolume(delta float64) {
	v.setVolume(v.settings().Volume + delta)
}

func (v *VideoChrome) toggleFullScreen(now time.Time) {
	v.fs.toggle(now, v.Win)
}

// close 是「退出视频播放」：把动作交给调用方（关视频窗、回主窗、按
// video.RelayOnClose 决定是否续播音频）。这里**不碰** OnQuit：视频窗的任何
// 按钮都不能退出应用，退出应用只能从主窗发起。
func (v *VideoChrome) close() {
	if v.OnClose != nil {
		v.OnClose()
	}
}

func (v *VideoChrome) minimize() {
	if v.OnMinimize != nil {
		v.OnMinimize()
	}
}

// bindKeys 注册视频窗的快捷键。Esc 的语义按全屏状态分层（见 videoKeyFor）。
func (v *VideoChrome) bindKeys(full bool) {
	c := ui.Current()
	for _, b := range VideoKeyBindings {
		mods, key := b.Mods, b.Key
		ui.Shortcut(mods, key, func() {
			a := videoKeyFor(mods, key, full)
			if a == videoKeyNone {
				return
			}
			if c.ShortcutRepeated() && !a.repeats() {
				return
			}
			v.idle.touch(c.Now())
			v.do(a, c.Now())
		})
	}
}

// do 执行一个键位动作。
func (v *VideoChrome) do(a videoKeyAction, now time.Time) {
	switch a {
	case videoKeyPlayPause:
		v.togglePlay()
	case videoKeyBack:
		v.nudge(-videoSeekStep)
	case videoKeyForward:
		v.nudge(videoSeekStep)
	case videoKeyVolumeUp:
		v.nudgeVolume(videoVolumeStep)
	case videoKeyVolumeDown:
		v.nudgeVolume(-videoVolumeStep)
	case videoKeyMute:
		v.toggleMute()
	case videoKeyFullScreen:
		v.toggleFullScreen(now)
	case videoKeyExitFullScreen:
		// 清晰度菜单 / 设置面板开着时 Esc 先关它们（只关面板，不退全屏）。
		if v.showQuality {
			v.showQuality = false
			return
		}
		if v.showSettings {
			v.showSettings = false
			return
		}
		v.fs.exit(now, v.Win)
	case videoKeyExit:
		// 同上：面板 / 菜单开着时 Esc 只关它们 —— 调设置时误关一整集的代价太高。
		if v.showQuality {
			v.showQuality = false
			return
		}
		if v.showSettings {
			v.showSettings = false
			return
		}
		v.close()
	case videoKeyMinimize:
		v.minimize()
	case videoKeyQuit:
		if v.OnQuit != nil {
			go v.OnQuit()
		}
	}
}

// ---------------------------------------------------------------- 纯函数

// maxFloat32 是 float32 的两值取大（theme.go 的 minF 只有取小）。
func maxFloat32(a, b float32) float32 {
	if a > b {
		return a
	}
	return b
}

// maxF64 是 float64 的两值取大（clampF 的 hi 不能小于 lo）。
func maxF64(a, b float64) float64 {
	if a > b {
		return a
	}
	return b
}

// pointerInChrome 判断指针是否落在两条栏或它们的弹层里（窗口坐标）。
//
// 这是「不许淡出」的几何判据，替代 Hovered：Hovered 依赖 alpha（alpha 低于
// 0.01 时栏 IgnoreInput），而 alpha 又依赖 hold —— 两者互相拽会形成正反馈，
// 淡出途中按钮忽然收不到输入、滑块拖不动、整个 UI 闪烁。几何判定只看指针
// 与栏的位置关系，与当前不透明度无关。
//
// 留一圈外扩：栏的边缘是圆角 + 阴影，指针停在边缘上应该算「在里面」，
// 不然贴边悬停会反复进出。
func (v *VideoChrome) pointerInChrome(px, py, w, h float32) bool {
	if w <= 0 || h <= 0 {
		return false
	}
	lo := videoChromeLayoutFor(w)
	const slack float32 = 6
	near := func(x, y, bw, bh float32) bool {
		return px >= x-slack && px <= x+bw+slack && py >= y-slack && py <= y+bh+slack
	}
	// 顶栏
	if near(videoInset, videoInset, w-2*videoInset, videoChromeTitleH) {
		return true
	}
	// 控件条（两行布局更高）
	barH := videoChromeBarH
	if lo.TwoRows {
		barH = videoChromeBarTwoH
	}
	if near(videoInset, h-videoInset-barH, w-2*videoInset, barH) {
		return true
	}
	// 弹层（倍速 / 音量挂在控件条上方，设置面板挂在顶栏下方）的矩形由框架
	// 按 anchor 摆位，这里不去猜：它们开着时由 holdChrome 的 showSpeed /
	// showVolume / showSettings 兜住「不淡出」，本函数只管两条栏本身。
	return false
}
