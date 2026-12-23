//go:build perfmeasure

package view

import (
	"fmt"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// 抽屉开着时点播放键：抽屉不应重建。
func BenchmarkDrawerOpenPlayToggling(b *testing.B) {
	a := NewApp(func() {})
	a.Theme = ThemeFor(PeriodAt(12))
	cards := make([]Card, 300)
	for i := range cards {
		cards[i] = Card{Bvid: fmt.Sprintf("BV%04d", i), Title: fmt.Sprintf("标题%d", i), Up: "UP", Views: "1万", Pubdate: "09-11"}
	}
	a.ListFor("feed").Cards = cards
	a.Drawer = "feed"
	tt := ui.NewTester(func() { a.Shell() }, 800, 600)
	a.Win = &mygo.Window{}
	for i := 0; i < 10; i++ {
		tt.Frame()
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		a.Playing = !a.Playing
		a.contexts[0].Post(func() {})
		tt.Advance(16 * time.Millisecond)
	}
}
