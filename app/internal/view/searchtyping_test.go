package view

import (
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// TestHomeSearchTypingDoesNotRebuildIslands 钉住搜索框输入走信号绑定：
// 真实窗口语义下打字不应重建搜索岛；只有空/非空翻转时主区工具条的
// 「搜索结果」入口状态需要一次语义重建。
func TestHomeSearchTypingDoesNotRebuildIslands(t *testing.T) {
	a := NewApp(func() {})
	a.Win = &mygo.Window{}
	a.Info = &Info{Bvid: "BV1", Title: "标题", OwnerName: "UP主"}
	tt := ui.NewTester(func() { a.Shell() }, 800, 600)
	settleTester(tt)
	focused := false
	for i := 0; i < 10; i++ {
		tt.Key(0, ui.KeyTab)
		tt.Advance(16 * time.Millisecond)
		if _, ok := tt.TextCaret(); ok {
			focused = true
			break
		}
	}
	if !focused {
		t.Fatal("Tab 后搜索输入框未获得焦点")
	}
	search0 := a.shellTestIslandBuilds(islandHomeSearch)
	// 空 → 非空：只允许信息岛为工具条入口翻转重建一次；搜索岛不该重建。
	tt.Type("a")
	tt.Advance(16 * time.Millisecond)
	if a.Query != "a" {
		t.Fatalf("输入后 Query=%q，想 a", a.Query)
	}
	if got := a.shellTestIslandBuilds(islandHomeSearch); got != search0 {
		t.Errorf("首个字符重建了搜索岛：%d -> %d", search0, got)
	}
	searchBefore, infoBefore := a.shellTestIslandBuilds(islandHomeSearch), a.shellTestIslandBuilds(islandHomeInfo)
	// 非空 → 非空：两个岛都不该重建（输入框自己更新绑定）。
	tt.Type("b")
	tt.Advance(16 * time.Millisecond)
	if a.Query != "ab" {
		t.Fatalf("继续输入后 Query=%q，想 ab", a.Query)
	}
	if got := a.shellTestIslandBuilds(islandHomeSearch); got != searchBefore {
		t.Errorf("打字重建了搜索岛：%d -> %d", searchBefore, got)
	}
	if got := a.shellTestIslandBuilds(islandHomeInfo); got != infoBefore {
		t.Errorf("打字重建了信息岛：%d -> %d", infoBefore, got)
	}
	// 清空：空/非空翻转应恢复工具条入口的禁用态（一次）。
	tt.Key(0, ui.KeyBackspace)
	tt.Key(0, ui.KeyBackspace)
	tt.Advance(16 * time.Millisecond)
	if a.Query != "" {
		t.Fatalf("清空后 Query=%q，想空", a.Query)
	}
	if a.shellTestIslandBuilds(islandHomeInfo) == infoBefore {
		t.Error("清空关键词后信息岛没有重建，工具条「搜索结果」入口不会变灰")
	}
}

// TestAvatarHoverDoesNotRebuildSearchIsland 钉住头像悬停（蓝调投影 + 上浮）
// 走引擎状态/过渡，不再因 elHovered 请搜索岛重建。
func TestAvatarHoverDoesNotRebuildSearchIsland(t *testing.T) {
	a := NewApp(func() {})
	a.Win = &mygo.Window{}
	tt := ui.NewTester(func() { a.Shell() }, 800, 600)
	settleTester(tt)
	r, ok := tt.Find("登录账号")
	if !ok {
		t.Fatal("找不到登录头像键")
	}
	before := a.shellTestIslandBuilds(islandHomeSearch)
	tt.MoveTo(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
	tt.Advance(100 * time.Millisecond)
	tt.Frame()
	if got := a.shellTestIslandBuilds(islandHomeSearch); got != before {
		t.Errorf("悬停头像重建了搜索岛：%d -> %d", before, got)
	}
}

// TestSearchDrawerTitleReactiveWithoutRebuild 钉住搜索抽屉打开时关键词变化的
// 标题跟随走 querySig 绑定，不把 Query 放进抽屉岛 key 重建外壳/正文。
func TestSearchDrawerTitleReactiveWithoutRebuild(t *testing.T) {
	a := NewApp(func() {})
	a.Win = &mygo.Window{}
	a.Drawer = DrawerSearch
	a.Query = "旧词"
	tt := ui.NewTester(func() { a.Shell() }, 900, 640)
	settleTester(tt)
	if !tt.HasText("搜索「旧词」") {
		t.Fatalf("初始搜索抽屉标题缺失：%v", tt.Texts())
	}
	chrome0 := a.shellTestIslandBuilds(islandDrawer)
	body0 := a.shellTestIslandBuilds(islandDrawerBody)
	if a.querySig == nil {
		t.Fatal("搜索框信号应在构建时创建")
	}
	a.Query = "新词"
	a.querySig.Set("新词")
	tt.Advance(16 * time.Millisecond)
	if !tt.HasText("搜索「新词」") {
		t.Fatalf("关键词变化后标题没跟随：%v", tt.Texts())
	}
	if got := a.shellTestIslandBuilds(islandDrawer); got != chrome0 {
		t.Errorf("关键词变化重建了抽屉外壳：%d -> %d", chrome0, got)
	}
	if got := a.shellTestIslandBuilds(islandDrawerBody); got != body0 {
		t.Errorf("关键词变化重建了抽屉正文：%d -> %d", body0, got)
	}
}
