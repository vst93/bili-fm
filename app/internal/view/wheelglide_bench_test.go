//go:build perfmeasure

package view

import (
	"fmt"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// 一次滚轮 + 滑行（10 帧 × 16ms）的主窗重建开销：bili.14-bili.1 之前滑行的
// 每一帧都整窗重建（~55 次 / 一轮滚轮），现在只在语义点重建。
func BenchmarkWheelGlideFrame(b *testing.B) {
	a := NewApp(func() {})
	a.Win = &mygo.Window{}
	a.Theme = ThemeFor(PeriodAt(12))
	cards := make([]Card, 300)
	for i := range cards {
		cards[i] = Card{
			Bvid: fmt.Sprintf("BV%04d", i), Title: fmt.Sprintf("卡片%d", i),
			Up: "UP主", Views: "1万", Pubdate: "09-11",
			Cover: fmt.Sprintf("https://i0.hdslb.com/bfs/archive/%04d.jpg", i),
		}
	}
	a.ListFor("feed").Cards = cards
	a.Drawer = "feed"
	tst := ui.NewTester(func() {
		PerFrameBodyOwner(a, func() { a.shellBody() })
	}, 800, 600)
	for i := 0; i < 10; i++ {
		tst.Frame()
	}
	tst.MoveTo(ui.Point{X: 400, Y: 300})
	tst.Frame()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		dy := float32(400)
		if i%2 == 1 {
			dy = -400
		}
		tst.Wheel(ui.Point{X: 400, Y: 300}, 0, dy, false, 0)
		for k := 0; k < 10; k++ {
			tst.Advance(16 * time.Millisecond)
		}
	}
}
