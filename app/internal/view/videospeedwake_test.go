package view

import (
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// TestVideoSpeedChangeWakesChrome 钉住：从主窗改倍速（共享 PlayerSettings）
// 时，视频窗即使停着（控件条收起、逐帧循环空闲）也要被唤醒重建，才会跑
// n.view() 里的 prepareFastPlayback —— 否则 3 倍速留在 HLS 源上做时间轴
// 压缩，画面变成幻灯片（用户 2026-12 报）。
func TestVideoSpeedChangeWakesChrome(t *testing.T) {
	a := NewApp(func() {})
	a.Theme = ThemeFor(PeriodAt(12))
	a.PlayerSettings.Ensure()
	ch, pl, _ := playerBindVideo(t, &a.PlayerSettings)
	ch.Win = newVideoStubWindow()
	ch.Bridge().Win = &mygo.Window{}
	ch.ChromeOnly = true
	builds := 0
	tt := ui.NewTester(func() {
		ch.PlaceVideo()
		PerFrameBodyOwner(ch.Bridge(), func() {
			builds++
			ch.View()
		})
	}, 960, 600)
	tt.Frame()
	tt.Advance(300 * time.Millisecond)
	base := builds
	// 主窗改倍速（共享设置）——视频窗的空闲循环要被叫回来重建一次。
	a.PlayerSettings.SetSpeed(3)
	tt.Advance(32 * time.Millisecond)
	if builds == base {
		t.Errorf("改倍速没有唤醒视频窗重建（builds %d 未变），prepareFastPlayback 不会跑", base)
	}
	if pl.rate != 3 {
		t.Errorf("视频播放器倍速 = %v，应为 3", pl.rate)
	}
}
