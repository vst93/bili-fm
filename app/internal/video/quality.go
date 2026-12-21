package video

// 视频窗的清晰度切换（画质手动切换）：主窗在设置面板点档位后重新取 DASH
// 轨道、起一份新的本地 HLS 会话，再用 SwitchSource 在当前窗口里原地换源，
// 保留播放位置 / 暂停态 / 倍速 / 音量 —— 不重建窗口，也不重开这一集。

import (
	"errors"
	"runtime"
	"time"

	"github.com/egoist/mygo"

	"github.com/vst93/bili-fm/app/internal/view"
)

// ErrNoNativeWindow 表示当前没有可换源的原生视频窗（webview 回退路径不支持
// 清晰度切换：页面里的 <video> 播不了本地 HLS 分片）。
var ErrNoNativeWindow = errors.New("video: 没有原生视频窗")

// SetVideoQuality 更新已开着的视频窗里的清晰度档位与当前选中 qn。主窗在换源
// 成功后调用：服务端可能按账号权限把请求档位降下来，所以回写的是**实际**选
// 中的轨道 qn 与当前可用的档位列表。
func (m *Manager) SetVideoQuality(qn int, qualities []view.QualityOption) {
	m.mu.Lock()
	n := m.native
	m.mu.Unlock()
	if n == nil {
		return
	}
	n.apply(func() {
		n.quality = qn
		if qualities != nil {
			n.qualities = qualities
		}
		if n.chrome != nil {
			n.chrome.Quality = n.quality
			n.chrome.Qualities = n.qualities
		}
	})
}

// SwitchSource 在已开着的原生窗里原地换源（清晰度切换用）：保留播放位置、
// 暂停态、倍速、静音与音量；成功后关闭旧播放器，失败（打不开新源）时保留
// 旧源不动。
//
// 为什么不走 Manager.Open：Open 会把这次当成新一集（重置标题、弹幕、恰饭
// 与进度），切清晰度只换视频轨道，画面的其余状态都该接上。
func (m *Manager) SwitchSource(src, fallback string) error {
	m.mu.Lock()
	n := m.native
	m.mu.Unlock()
	if n == nil {
		return ErrNoNativeWindow
	}
	if n.win != nil && n.win.IsDestroyed() {
		return errors.New("video: 原生视频窗已消失")
	}
	next, err := m.openNativePlayer(src)
	if err != nil {
		return err
	}
	swapped := false
	swap := func() {
		old := n.pl
		if old == nil {
			next.Close()
			return
		}
		pos := old.Position()
		if !old.Ready() && pos == 0 && n.startAt > 0 {
			pos = time.Duration(n.startAt * float64(time.Second))
		}
		paused := !old.Playing()
		next.SetRate(n.settings.Speed)
		next.SetMuted(n.settings.Muted)
		next.SetVolume(n.settings.Volume)
		if pos > 0 {
			next.Seek(pos)
		}
		if paused {
			next.Pause()
		} else {
			next.Play()
		}
		n.pl = next
		n.haveState = false
		n.reported = time.Time{}
		n.endedFired = false
		// 新的一路源有它自己的自动降级机会（上一路源用掉的不能顺延）。
		n.fallbackTried = false
		n.playerChanged()
		old.Close()
		// 换源后失败处理按新地址重新挂（退回合流 / 问用户换 WebView）。
		o := n.opts
		o.Src, o.SrcFallback = src, fallback
		m.wireNativeSource(n, o, runtime.GOOS)
		swapped = true
	}
	// 有真窗口时必须同步跑在主线程上（Window.Update 只是往主线程队列里投，
	// 不等它执行完就返回 —— 那样读 swapped 会永远读到 false，而且会在换源
	// 完成前把旧会话关掉）。无头测试的桩窗没有 win，直接执行。
	if n.win == nil {
		swap()
	} else {
		mygo.RunOnMain(swap)
	}
	if !swapped {
		return errors.New("video: 旧播放器已不存在")
	}
	return nil
}
