package view

import (
	"fmt"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// TestWheelGlideDoesNotRebuildShellEveryFrame 钉住「滚轮滑行不再每帧重跑整棵
// 主窗」（mygo bili.14-bili.1：FrameBuildWork 不再把 len(e.wheels)>0 当重建理由）。
//
// 真窗口语义下（Win != nil，静止时停帧），一次滚轮加 150ms 滑行原本要整窗重建
// 约 60 次（滑行的每一帧都被算作「每帧重建的视图必须再建一次」的工作）；现在
// 滑行由框架自己滚动已经持有的容器，视图体只在该重建的语义点重跑（悬停信号
// 翻转、预取窗口变化等）。
func TestWheelGlideDoesNotRebuildShellEveryFrame(t *testing.T) {
	owner := NewApp(func() {})
	owner.Win = &mygo.Window{}
	owner.Theme = ThemeFor(PeriodAt(12))
	cards := make([]Card, 300)
	for i := range cards {
		cards[i] = Card{
			Bvid: fmt.Sprintf("BV%04d", i), Title: fmt.Sprintf("卡片%d", i),
			Up: "UP主", Views: "1万", Pubdate: "09-11",
			Cover: fmt.Sprintf("https://i0.hdslb.com/bfs/archive/%04d.jpg", i),
		}
	}
	l := owner.ListFor("feed")
	l.Cards = cards
	owner.Drawer = "feed"
	// scrollHold 的落定窗口用挂钟：测试里把挂钟钉成测试时钟，行为才与真机
	// 60fps 一致（否则 40 帧在几十毫秒内跑完，锁永远不解除）。
	base := time.Now()
	oldNow := scrollHoldNow
	scrollHoldNow = func() time.Time {
		return base.Add(time.Duration(owner.shellTestBuilds()) * 16 * time.Millisecond)
	}
	defer func() { scrollHoldNow = oldNow }()
	tt := ui.NewTester(func() { owner.Shell() }, 800, 600)
	for i := 0; i < 10; i++ {
		tt.Frame()
	}
	tt.MoveTo(ui.Point{X: 400, Y: 300})
	tt.Frame()
	baseB := owner.shellTestBuilds()
	beforeCounts := owner.shellRT.builds
	tt.Wheel(ui.Point{X: 400, Y: 300}, 0, 400, false, 0)
	for i := 0; i < 40; i++ {
		tt.Advance(16 * time.Millisecond)
	}
	// 滑行确实滚到了目标位置。
	if y := l.GridScroll.Y(); y < 300 {
		t.Fatalf("滚轮滑行没有滚到位：Y=%v", y)
	}
	// 每帧都重建时会到 40+ 次；只允许语义点重建（滚动锁落定 / 预取窗口稳定 /
	// 悬停跨卡翻转）。150ms 滑行 + 140ms 落定窗口 ≈ 18 帧。
	if n := owner.shellTestBuilds() - baseB; n > 24 {
		t.Errorf("一次滚轮的滑行重建了 %d 次整窗（应只在该重建的语义点重建）各岛=%v", n, func() []int64 { var d []int64; for i := range owner.shellRT.builds { d = append(d, owner.shellRT.builds[i]-beforeCounts[i]) }; return d }())
	}
}
