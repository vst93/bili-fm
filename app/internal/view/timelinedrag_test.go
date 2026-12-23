package view

import (
	"math"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// TestProgressDragDoesNotRebuildTimelineIsland 钉住拖动主播放进度条时时间线
// 岛不重建：滑杆信号经 Effect 重绘、SeekValue 由 OnChange 立即跟手；按下 /
// 松手各因 dragSeek 翻面重建一次，松手才提交 seek。
func TestProgressDragDoesNotRebuildTimelineIsland(t *testing.T) {
	a := NewApp(func() {})
	a.Win = &mygo.Window{}
	a.Theme = ThemeFor(PeriodAt(12))
	a.Track = &Track{Bvid: "BV1", Title: "标题", Up: "UP"}
	a.Dur, a.Pos, a.SeekValue = 200, 100, 100
	seeks := 0
	var lastSeek float64
	a.Act.Seek = func(sec float64) {
		seeks++
		lastSeek = sec
	}
	tt := ui.NewTester(func() { a.Shell() }, 1000, 700)
	settleTester(tt)

	r, ok := tt.Find("播放进度")
	if !ok {
		t.Fatal("播放栏里找不到进度条")
	}
	tr := rangeTrackRect(r, timelineGeom)
	cy := tr.Y + tr.H/2
	// 悬停本身只应重绘滑杆，不重建时间线岛。
	hoverBase := a.shellTestIslandBuilds(islandPlayerTimeline)
	tt.MoveTo(ui.Point{X: tr.X + tr.W*0.5, Y: cy})
	tt.Advance(32 * time.Millisecond)
	if got := a.shellTestIslandBuilds(islandPlayerTimeline); got != hoverBase {
		t.Fatalf("悬停进度条重建了时间线岛：%d -> %d", hoverBase, got)
	}
	base := a.shellTestIslandBuilds(islandPlayerTimeline)

	tt.Press(ui.Point{X: tr.X + tr.W*0.3, Y: cy}, 0)
	tt.Advance(16 * time.Millisecond)
	afterPress := a.shellTestIslandBuilds(islandPlayerTimeline)
	// 按下同时会拿到键盘焦点（FocusEpoch 进岛 key）并翻转 dragSeek，最多两次。
	if afterPress > base+2 {
		t.Fatalf("按下进度条重建时间线岛 %d 次（焦点 + dragSeek 翻面最多 2 次）", afterPress-base)
	}
	if math.Abs(a.SeekValue-60) > 3 {
		t.Fatalf("按在 30%% 后 SeekValue=%v，想约 60", a.SeekValue)
	}

	for _, f := range []float32{0.4, 0.55, 0.7} {
		tt.MoveTo(ui.Point{X: tr.X + tr.W*f, Y: cy})
		tt.Advance(16 * time.Millisecond)
		if got := a.shellTestIslandBuilds(islandPlayerTimeline); got != afterPress {
			t.Fatalf("拖动到 %.2f 时重建了时间线岛：%d -> %d", f, afterPress, got)
		}
		if want := float64(f) * 200; math.Abs(a.SeekValue-want) > 3 {
			t.Fatalf("拖动到 %.2f 时 SeekValue=%v，想约 %v", f, a.SeekValue, want)
		}
		if seeks != 0 {
			t.Fatalf("拖动中不应提交 seek：seeks=%d", seeks)
		}
	}

	tt.Release(ui.Point{X: tr.X + tr.W*0.7, Y: cy})
	tt.Advance(32 * time.Millisecond)
	if seeks != 1 {
		t.Fatalf("松手应提交一次 seek：seeks=%d", seeks)
	}
	if math.Abs(lastSeek-140) > 3 {
		t.Errorf("松手提交的 seek=%v，想约 140", lastSeek)
	}
	if got := a.shellTestIslandBuilds(islandPlayerTimeline); got <= afterPress {
		t.Errorf("松手应结束拖动状态（时间线岛 key 翻面重建一次）：press=%d now=%d", afterPress, got)
	}
}
