package view

import (
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// TestMiniVolumePopoverAppears 钉住迷你窗点音量键会弹出音量弹层（用户
// 2026-12 报「迷你模式下点音量按钮没反应、没弹出滑轨」）。
//
// 根因：volumePopoverAt 用 style.Enter 做入场过渡，而每帧重建的视图每帧都
// 重新入场，停在 opacity 0 —— 弹层节点在树里但永远看不见。改成跨帧动画值
// 驱动入场（同主窗 playerVolumePopover）后首帧就可见。
func TestMiniVolumePopoverAppears(t *testing.T) {
	a := NewApp(func() {})
	a.Win = &mygo.Window{}
	a.Theme = ThemeFor(PeriodAt(12))
	a.Mini = true
	a.Track = &Track{Bvid: "BV1", Title: "标题", Up: "UP"}
	a.Queue = []Track{{Bvid: "BV1", Title: "标题", Up: "UP"}}
	a.Playing = true
	a.Volume = .5
	a.PlayerSettings.Ensure()
	tt := settleTester(ui.NewTester(func() { a.Shell() }, 400, 155))
	tt.Frame()
	r, ok := tt.Find("音量")
	if !ok {
		t.Fatal("迷你窗找不到音量键")
	}
	before := tt.Image()
	tt.ClickAt(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
	tt.Frame()
	if !a.ShowVolume {
		t.Fatal("点音量键没有打开弹层状态")
	}
	if _, ok := tt.Find("音量滑块"); !ok {
		t.Fatal("弹层里找不到音量滑块")
	}
	after := tt.Image()
	diff := 0
	for i := range before.Pix {
		if before.Pix[i] != after.Pix[i] {
			diff++
		}
	}
	if diff < 500 {
		t.Errorf("点音量键后画面只变了 %d 字节（弹层不可见，多半停在 opacity 0）", diff)
	}
	// 再点一次应关闭弹层。
	tt.ClickAt(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
	tt.Frame()
	if a.ShowVolume {
		t.Error("再点一次音量键没有关闭弹层")
	}
}

// TestSettingsMenuTogglesNativeVideo 钉住主窗设置菜单有「原生视频播放」开关：
// 回退到 WebView 后视频窗没有齿轮面板，这里是切回原生播放的入口。
func TestSettingsMenuTogglesNativeVideo(t *testing.T) {
	a, tst := settingsProbe(t, 12)
	a.NativeVideo = false
	if err := tst.Click("设置"); err != nil {
		t.Fatalf("点设置键失败：%v", err)
	}
	tst.Frame()
	if _, ok := tst.Find("设置：原生视频播放"); !ok {
		t.Fatalf("主窗设置菜单里没有原生视频播放开关：%v", tst.Texts())
	}
	clicks := 0
	a.Act.ToggleNativeVideo = func() { clicks++; a.NativeVideo = !a.NativeVideo }
	if err := tst.Click("设置：原生视频播放"); err != nil {
		t.Fatalf("点原生视频播放开关失败：%v", err)
	}
	tst.Frame()
	if clicks != 1 || !a.NativeVideo {
		t.Errorf("点原生视频播放开关：回调 %d 次，NativeVideo=%v", clicks, a.NativeVideo)
	}
}
