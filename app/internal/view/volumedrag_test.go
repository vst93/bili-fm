package view

import (
	"math"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// TestVolumeDragDoesNotRebuildSettingsIsland 钉住拖动音量滑块时设置岛不重建：
// 滑块信号自己触发重绘，值通过 OnChange 立即写进共享设置；按下 / 松手各一次
// 语义重建（dragVol 翻面），拖动过程中岛构建数不变，松手落盘一次。
func TestVolumeDragDoesNotRebuildSettingsIsland(t *testing.T) {
	a := NewApp(func() {})
	a.Win = &mygo.Window{}
	a.Theme = ThemeFor(PeriodAt(12))
	a.Track = &Track{Bvid: "BV1", Title: "标题", Up: "UP"}
	a.Dur, a.Pos, a.SeekValue = 200, 100, 100
	a.Volume = 0.5
	a.ShowVolume = true
	persisted := 0
	a.Act.PersistVolume = func(float64) { persisted++ }
	tt := ui.NewTester(func() { a.Shell() }, 1000, 700)
	settleTester(tt)

	r, ok := tt.Find("音量滑块")
	if !ok {
		t.Fatal("音量弹层里找不到音量滑块")
	}
	tr := rangeTrackRect(r, volumeGeom)
	cy := tr.Y + tr.H/2
	// 先把指针移到滑杆上让悬停态稳定（悬停本身可能触发一次岛重建），再取基线。
	tt.MoveTo(ui.Point{X: tr.X + tr.W*0.5, Y: cy})
	tt.Advance(32 * time.Millisecond)
	base := a.shellTestIslandBuilds(islandPlayerSettings)

	tt.Press(ui.Point{X: tr.X + tr.W*0.25, Y: cy}, 0)
	tt.Advance(16 * time.Millisecond)
	afterPress := a.shellTestIslandBuilds(islandPlayerSettings)
	if afterPress > base+1 {
		t.Fatalf("按下音量滑杆重建了设置岛 %d 次（只该因 dragVol 翻面重建一次）", afterPress-base)
	}
	if math.Abs(a.Volume-0.25) > 0.03 {
		t.Fatalf("按下滑杆后 Volume=%v，想约 0.25", a.Volume)
	}

	for _, f := range []float32{0.35, 0.5, 0.75} {
		tt.MoveTo(ui.Point{X: tr.X + tr.W*f, Y: cy})
		tt.Advance(16 * time.Millisecond)
		if got := a.shellTestIslandBuilds(islandPlayerSettings); got != afterPress {
			t.Fatalf("拖动到 %.2f 时重建了设置岛：%d -> %d", f, afterPress, got)
		}
		if math.Abs(a.Volume-float64(f)) > 0.04 {
			t.Fatalf("拖动到 %.2f 时 Volume=%v", f, a.Volume)
		}
	}
	if persisted != 0 {
		t.Fatalf("拖动中不应落盘：persisted=%d", persisted)
	}

	tt.Release(ui.Point{X: tr.X + tr.W*0.75, Y: cy})
	tt.Advance(32 * time.Millisecond)
	if persisted != 1 {
		t.Errorf("松手应落盘一次：persisted=%d", persisted)
	}
	if a.shellTestIslandBuilds(islandPlayerSettings) <= afterPress {
		t.Errorf("松手应结束拖动状态（设置岛 key 翻面重建一次）：press=%d now=%d",
			afterPress, a.shellTestIslandBuilds(islandPlayerSettings))
	}
}
