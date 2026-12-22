package view

import (
	"math"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// TestMiniProgressDragDoesNotRebuildMiniIsland 钉住迷你窗进度条拖动不重建
// 迷你岛：滑杆信号重绘、SeekValue 立即跟手；按下 / 松手各一次语义重建，
// 松手才提交 seek。
func TestMiniProgressDragDoesNotRebuildMiniIsland(t *testing.T) {
	a := NewApp(func() {})
	a.Win = &mygo.Window{}
	a.Mini = true
	a.Theme = ThemeFor(PeriodAt(12))
	a.Track = &Track{Bvid: "BV1", Title: "标题", Up: "UP"}
	a.Queue = []Track{{Bvid: "BV1", Title: "标题", Up: "UP"}}
	a.Playing = true
	a.Dur, a.Pos, a.SeekValue = 200, 100, 100
	a.PlayerSettings.Ensure()
	seeks := 0
	var lastSeek float64
	a.Act.Seek = func(sec float64) {
		seeks++
		lastSeek = sec
	}
	tt := ui.NewTester(func() { a.Shell() }, float32(miniWidth), float32(miniHeight))
	settleTester(tt)

	r, ok := tt.Find("播放进度")
	if !ok {
		t.Fatal("迷你窗找不到进度条")
	}
	tr := rangeTrackRect(r, timelineGeom)
	cy := tr.Y + tr.H/2
	// 先移到滑杆上让悬停稳定。
	tt.MoveTo(ui.Point{X: tr.X + tr.W*0.5, Y: cy})
	tt.Advance(32 * time.Millisecond)
	base := a.shellTestIslandBuilds(islandMini)

	tt.Press(ui.Point{X: tr.X + tr.W*0.3, Y: cy}, 0)
	tt.Advance(16 * time.Millisecond)
	afterPress := a.shellTestIslandBuilds(islandMini)
	// 按下同时可能拿到焦点并翻转 dragSeek，最多两次。
	if afterPress > base+2 {
		t.Fatalf("按下迷你进度条重建迷你岛 %d 次", afterPress-base)
	}
	if math.Abs(a.SeekValue-60) > 3 {
		t.Fatalf("按在 30%% 后 SeekValue=%v，想约 60", a.SeekValue)
	}

	for _, f := range []float32{0.45, 0.6, 0.75} {
		tt.MoveTo(ui.Point{X: tr.X + tr.W*f, Y: cy})
		tt.Advance(16 * time.Millisecond)
		if got := a.shellTestIslandBuilds(islandMini); got != afterPress {
			t.Fatalf("拖动到 %.2f 时重建了迷你岛：%d -> %d", f, afterPress, got)
		}
		if want := float64(f) * 200; math.Abs(a.SeekValue-want) > 3 {
			t.Fatalf("拖动到 %.2f 时 SeekValue=%v，想约 %v", f, a.SeekValue, want)
		}
		if seeks != 0 {
			t.Fatalf("拖动中不应提交 seek：seeks=%d", seeks)
		}
	}

	tt.Release(ui.Point{X: tr.X + tr.W*0.75, Y: cy})
	tt.Advance(32 * time.Millisecond)
	if seeks != 1 {
		t.Fatalf("松手应提交一次 seek：seeks=%d", seeks)
	}
	if math.Abs(lastSeek-150) > 3 {
		t.Errorf("松手提交的 seek=%v，想约 150", lastSeek)
	}
	if a.shellTestIslandBuilds(islandMini) <= afterPress {
		t.Errorf("松手应因 dragSeek 翻面重建迷你岛一次")
	}
}
