package view

import (
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// TestPartsSearchHoverDoesNotRebuildBody 钉住选集搜索框悬停不重建抽屉正文岛
// （悬停颜色/阴影由静默信号更新持久动画目标，深色走引擎状态）。
func TestPartsSearchHoverDoesNotRebuildBody(t *testing.T) {
	a := NewApp(func() {})
	a.Win = &mygo.Window{}
	a.Theme = ThemeFor(PeriodAt(12))
	a.Drawer = DrawerParts
	a.BrowseInfo = browseVideo("浏览", 5)
	tt := ui.NewTester(func() { a.Shell() }, 980, 720)
	settleTester(tt)
	r, ok := tt.Find("搜索选集")
	if !ok {
		t.Fatal("找不到选集搜索框")
	}
	base := a.shellTestIslandBuilds(islandDrawerBody)
	tt.MoveTo(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
	tt.Advance(32 * time.Millisecond)
	if got := a.shellTestIslandBuilds(islandDrawerBody); got != base {
		t.Fatalf("悬停选集搜索框重建了抽屉正文岛：%d -> %d", base, got)
	}
}
