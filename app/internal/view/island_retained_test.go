package view

import (
	"fmt"
	"testing"

	"github.com/egoist/mygo/ui"
)

// 抽屉岛用细粒度 key 之后：与被看的抽屉无关的全局唤醒（空 Update、播放栏
// 状态变化）不再顺手重建抽屉；抽屉自己的数据变了才重建。否则抽屉开着点
// 播放键会连抽屉一起重建（一次 ~1.2ms / 160KB）。
func TestDrawerIslandSkipsUnrelatedWake(t *testing.T) {
	a := NewApp(func() {})
	a.Theme = ThemeFor(PeriodAt(12))
	l := a.ListFor("feed")
	for i := 0; i < 30; i++ {
		l.Cards = append(l.Cards, Card{Bvid: fmt.Sprintf("BV%02d", i), Title: fmt.Sprintf("卡片%d", i), Up: "UP", Views: "1万", Pubdate: "09-11"})
	}
	a.Drawer = "feed"
	tt := settleTester(ui.NewTester(func() { a.Shell() }, 980, 720)) // settleTester 定义在 responsive_test.go

	bChrome, bBody := a.shellTestIslandBuilds(islandDrawer), a.shellTestIslandBuilds(islandDrawerBody)
	a.Update(func() {})
	tt.Frame()
	if n := a.shellTestIslandBuilds(islandDrawer); n != bChrome {
		t.Fatalf("空 Update 重建了抽屉外壳岛：%d -> %d", bChrome, n)
	}
	if n := a.shellTestIslandBuilds(islandDrawerBody); n != bBody {
		t.Fatalf("空 Update 重建了抽屉正文岛：%d -> %d", bBody, n)
	}

	bChrome, bBody, bPlayer, bTransport := a.shellTestIslandBuilds(islandDrawer), a.shellTestIslandBuilds(islandDrawerBody), a.shellTestIslandBuilds(islandPlayerBar), a.shellTestIslandBuilds(islandPlayerTransport)
	a.Playing = !a.Playing
	tt.Frame()
	if n := a.shellTestIslandBuilds(islandDrawer); n != bChrome {
		t.Errorf("播放态变化重建了抽屉外壳岛：%d -> %d", bChrome, n)
	}
	if n := a.shellTestIslandBuilds(islandDrawerBody); n != bBody {
		t.Errorf("播放态变化重建了抽屉正文岛：%d -> %d", bBody, n)
	}
	if n := a.shellTestIslandBuilds(islandPlayerBar); n != bPlayer {
		t.Errorf("播放态变化重建了播放栏外壳岛：%d -> %d", bPlayer, n)
	}
	if n := a.shellTestIslandBuilds(islandPlayerTransport); n == bTransport {
		t.Error("播放态变化没有重建播放传输岛")
	}

	bChrome, bBody = a.shellTestIslandBuilds(islandDrawer), a.shellTestIslandBuilds(islandDrawerBody)
	l.Cards[0].Title = "新标题"
	tt.Frame()
	if n := a.shellTestIslandBuilds(islandDrawerBody); n == bBody {
		t.Errorf("卡片标题变化没有重建抽屉正文岛")
	}
	if n := a.shellTestIslandBuilds(islandDrawer); n != bChrome {
		t.Errorf("卡片标题变化重建了抽屉外壳岛：%d -> %d", bChrome, n)
	}
	if !tt.HasText("新标题") {
		t.Error("卡片标题变化后界面没更新")
	}
}

// 卡片悬停只该在「指针进出某张卡」时重建抽屉；卡内移动是纯绘制，不该触发
// 每帧重建。几何判定在布局后 / 驱动里按 cardBounds + 指针位置做。
func TestCardHoverRebuildsDrawerOnlyOnEnterLeave(t *testing.T) {
	a := NewApp(func() {})
	a.Theme = ThemeFor(PeriodAt(12))
	l := a.ListFor("feed")
	for i := 0; i < 30; i++ {
		l.Cards = append(l.Cards, Card{Bvid: fmt.Sprintf("BV%02d", i), Title: fmt.Sprintf("卡片%d", i), Up: "UP", Views: "1万", Pubdate: "09-11"})
	}
	a.Drawer = "feed"
	tt := settleTester(ui.NewTester(func() { a.Shell() }, 900, 700))
	chrome := a.shellTestIslandBuilds(islandDrawer)
	key := "card-" + l.Cards[0].Bvid
	r := a.cardRect(key)
	if r.W <= 0 {
		t.Fatal("卡片没有布局矩形")
	}
	p1 := ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2}
	tt.MoveTo(p1)
	tt.Frame()
	if a.cardHoverKey != key {
		t.Fatalf("指针进入卡片后悬停态 = %q，应为 %q", a.cardHoverKey, key)
	}
	// 悬停只该重建抽屉正文岛；外壳（含表头 tablist）不能跟着重建 ——
	// 否则鼠标扫卡时表头的 role=tablist 每张卡重新 realize 一次，Linux
	// GTK 4.24 会持续刷 gtk_widget_get_parent critical。
	if n := a.shellTestIslandBuilds(islandDrawer); n != chrome {
		t.Errorf("卡片悬停重建了抽屉外壳/表头岛：%d -> %d", chrome, n)
	}
	b := a.shellTestIslandBuilds(islandDrawerBody)
	tt.MoveTo(ui.Point{X: p1.X + 3, Y: p1.Y + 3})
	tt.Frame()
	if n := a.shellTestIslandBuilds(islandDrawerBody); n != b {
		t.Errorf("卡内移动重建了抽屉岛：%d -> %d", b, n)
	}
	b = a.shellTestIslandBuilds(islandDrawerBody)
	tt.MoveTo(ui.Point{X: 20, Y: 690})
	tt.Frame()
	tt.Frame()
	if a.cardHoverKey != "" {
		t.Errorf("指针离开卡片后悬停态仍为 %q", a.cardHoverKey)
	}
	if n := a.shellTestIslandBuilds(islandDrawerBody); n == b {
		t.Error("指针离开卡片后抽屉岛没有重建（悬停外观不会回落）")
	}
	if n := a.shellTestIslandBuilds(islandDrawer); n != chrome {
		t.Errorf("指针离开卡片重建了抽屉外壳/表头岛：%d -> %d", chrome, n)
	}
}

// 迷你窗岛同样按自己的 key 重建：改抽屉/隐身等主窗状态不重建迷你窗；
// 改当前曲目 / 播放态才重建。
func TestMiniIslandSkipsUnrelatedWake(t *testing.T) {
	a := NewApp(func() {})
	a.Theme = ThemeFor(PeriodAt(12))
	a.Mini = true
	a.Info = &Info{Bvid: "BV1", Title: "标题", OwnerName: "UP主"}
	a.Track = &Track{Bvid: "BV1", Title: "标题", Up: "UP主", Cover: "https://example.com/a.jpg"}
	tt := settleTester(ui.NewTester(func() { a.Shell() }, 400, 155))
	b := a.shellTestIslandBuilds(islandMini)
	a.Incognito = !a.Incognito
	a.Drawer = "feed"
	tt.Frame()
	if n := a.shellTestIslandBuilds(islandMini); n != b {
		t.Errorf("主窗状态变化重建了迷你窗岛：%d -> %d", b, n)
	}
	b = a.shellTestIslandBuilds(islandMini)
	a.Playing = !a.Playing
	tt.Frame()
	if n := a.shellTestIslandBuilds(islandMini); n == b {
		t.Error("播放态变化没有重建迷你窗岛")
	}
}
