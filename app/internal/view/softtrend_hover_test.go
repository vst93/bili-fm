package view

import (
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// TestDanmakuGroupHoverDoesNotRebuildBody 钉住弹幕分组悬停走静默信号：
// 分隔线与胶囊色值用持久动画目标更新、阴影用 Dynamic，不重建抽屉正文岛。
func TestDanmakuGroupHoverDoesNotRebuildBody(t *testing.T) {
	a := NewApp(func() {})
	a.Win = &mygo.Window{}
	a.Theme = ThemeFor(PeriodAt(12))
	a.Drawer = DrawerDanmaku
	a.DanmakuTab = TabDanmaku
	a.Pos = 0
	a.Danmaku = []Danmaku{{Time: 0, Text: "哈哈"}, {Time: 1, Text: "高能"}}
	tt := ui.NewTester(func() { a.Shell() }, 980, 720)
	settleTester(tt)
	r, ok := tt.Find("哈哈")
	if !ok {
		t.Fatal("找不到弹幕胶囊文字")
	}
	base := a.shellTestIslandBuilds(islandDrawerBody)
	tt.MoveTo(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
	tt.Advance(200 * time.Millisecond)
	if got := a.shellTestIslandBuilds(islandDrawerBody); got != base {
		t.Fatalf("悬停弹幕分组重建了抽屉正文岛：%d -> %d", base, got)
	}
}

// TestCollectScrollHoverDoesNotRebuildDrawer 钉住收藏夹左右滚动键悬停不重建抽屉岛。
func TestCollectScrollHoverDoesNotRebuildDrawer(t *testing.T) {
	a := NewApp(func() {})
	a.Win = &mygo.Window{}
	a.Theme = ThemeFor(PeriodAt(12))
	a.Drawer = "favorite"
	a.Folders = []Folder{{ID: 1, Title: "默认收藏夹", Count: 3}, {ID: 2, Title: "音乐", Count: 8}}
	a.FolderID = 1
	tt := ui.NewTester(func() { a.Shell() }, 980, 720)
	settleTester(tt)
	r, ok := tt.Find("向右滚动")
	if !ok {
		t.Fatal("找不到收藏夹向右滚动键")
	}
	baseChrome, baseBody := a.shellTestIslandBuilds(islandDrawer), a.shellTestIslandBuilds(islandDrawerBody)
	tt.MoveTo(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
	tt.Advance(32 * time.Millisecond)
	if a.shellTestIslandBuilds(islandDrawer) != baseChrome || a.shellTestIslandBuilds(islandDrawerBody) != baseBody {
		t.Fatalf("悬停收藏夹滚动键重建了抽屉岛：chrome %d->%d body %d->%d",
			baseChrome, a.shellTestIslandBuilds(islandDrawer), baseBody, a.shellTestIslandBuilds(islandDrawerBody))
	}
}

// TestHeaderActionHoverDoesNotRebuildDrawer 钉住表头动作键族走静默
// hover 信号：材质只更新持久动画目标，悬停不重建抽屉岛（按下/聚焦若改变
// 搜索框聚焦态仍走既有语义重建，不在本断言内）。
func TestHeaderActionHoverDoesNotRebuildDrawer(t *testing.T) {
	a := NewApp(func() {})
	a.Win = &mygo.Window{}
	a.Theme = ThemeFor(PeriodAt(12))
	a.Info = &Info{Bvid: "BV1", Aid: 1, Title: "标题", Parts: []Part{
		{Cid: 11, Page: 1, Part: "第一集"}, {Cid: 12, Page: 2, Part: "第二集"},
	}}
	a.Track = &Track{Bvid: "BV1", Cid: 11, Title: "标题"}
	a.Drawer = DrawerParts
	tt := ui.NewTester(func() { a.Shell() }, 1000, 700)
	settleTester(tt)
	r, ok := tt.Find("全部添加")
	if !ok {
		t.Fatal("找不到「全部添加」")
	}
	baseChrome, baseBody := a.shellTestIslandBuilds(islandDrawer), a.shellTestIslandBuilds(islandDrawerBody)
	tt.MoveTo(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
	tt.Advance(150 * time.Millisecond)
	if a.shellTestIslandBuilds(islandDrawer) != baseChrome || a.shellTestIslandBuilds(islandDrawerBody) != baseBody {
		t.Fatalf("悬停表头动作键重建了抽屉岛：chrome %d->%d body %d->%d",
			baseChrome, a.shellTestIslandBuilds(islandDrawer), baseBody, a.shellTestIslandBuilds(islandDrawerBody))
	}
}

// TestWatchLaterRemoveHoverDoesNotRebuildBody 钉住稍后再看移除键悬停不重建抽屉正文岛。
func TestWatchLaterRemoveHoverDoesNotRebuildBody(t *testing.T) {
	a := NewApp(func() {})
	a.Win = &mygo.Window{}
	a.Theme = ThemeFor(PeriodAt(12))
	l := a.ListFor("history")
	l.Cards = []Card{{Bvid: "BV1", Title: "稍后再看视频", Track: Track{Aid: 42, Bvid: "BV1"}}}
	a.Drawer = "history"
	a.HistTab = HistWatchLater
	tt := ui.NewTester(func() { a.Shell() }, 980, 720)
	settleTester(tt)
	r, ok := tt.Find("从稍后再看移除")
	if !ok {
		t.Fatal("找不到稍后再看移除键")
	}
	title, ok := tt.Find("稍后再看视频")
	if !ok {
		t.Fatal("找不到稍后再看卡片标题")
	}
	// 先悬停卡片本体（卡片进出悬停按既有机制会重建一次正文岛），再从卡内
	// 移到移除键：这一步不应再产生重建。
	tt.MoveTo(ui.Point{X: title.X + title.W/2, Y: title.Y + title.H/2})
	tt.Advance(200 * time.Millisecond)
	base := a.shellTestIslandBuilds(islandDrawerBody)
	tt.MoveTo(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
	tt.Advance(200 * time.Millisecond)
	if got := a.shellTestIslandBuilds(islandDrawerBody); got != base {
		t.Fatalf("悬停稍后再看移除键重建了抽屉正文岛：%d -> %d", base, got)
	}
}

// TestDrawerTabHoverDoesNotRebuildDrawer 钉住抽屉 tab 悬停不重建抽屉岛
// （材质走 headerTab 静默信号，文字色由 Watch 更新 tab-ink 目标）。
func TestDrawerTabHoverDoesNotRebuildDrawer(t *testing.T) {
	a := NewApp(func() {})
	a.Win = &mygo.Window{}
	a.Theme = ThemeFor(PeriodAt(12))
	a.Drawer = DrawerSearch
	a.Query = "关键词"
	tt := ui.NewTester(func() { a.Shell() }, 900, 680)
	settleTester(tt)
	r, ok := tt.Find("最多播放")
	if !ok {
		t.Fatal("找不到搜索排序 tab「最多播放」")
	}
	baseChrome, baseBody := a.shellTestIslandBuilds(islandDrawer), a.shellTestIslandBuilds(islandDrawerBody)
	tt.MoveTo(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
	tt.Advance(200 * time.Millisecond)
	if a.shellTestIslandBuilds(islandDrawer) != baseChrome || a.shellTestIslandBuilds(islandDrawerBody) != baseBody {
		t.Fatalf("悬停抽屉 tab 重建了抽屉岛：chrome %d->%d body %d->%d",
			baseChrome, a.shellTestIslandBuilds(islandDrawer), baseBody, a.shellTestIslandBuilds(islandDrawerBody))
	}
}

// TestCoverHoverDoesNotRebuildCoverIsland 钉住主区封面/唱片悬停（含右下开关
// 组显隐）只更新持久动画目标，不重建 islandHomeCover。
func TestCoverHoverDoesNotRebuildCoverIsland(t *testing.T) {
	a := NewApp(func() {})
	a.Win = &mygo.Window{}
	a.Theme = ThemeFor(PeriodAt(12))
	a.Playing = true
	tt := ui.NewTester(func() { a.Shell() }, 980, 720)
	settleTester(tt)
	r, ok := tt.Find("暂停")
	if !ok {
		t.Fatal("找不到封面播放键")
	}
	base := a.shellTestIslandBuilds(islandHomeCover)
	tt.MoveTo(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
	tt.Advance(350 * time.Millisecond)
	if got := a.shellTestIslandBuilds(islandHomeCover); got != base {
		t.Fatalf("悬停封面重建了封面岛：%d -> %d", base, got)
	}
}

// TestPlayerControlsHoverDoesNotRebuildIslands 钉住播放栏播放/下一集/音量等键
// 悬停走静默 hover 信号（材质/墨色/光泽只更新动画目标或重绘），不重建传输岛
// 与设置岛。
func TestPlayerControlsHoverDoesNotRebuildIslands(t *testing.T) {
	a := NewApp(func() {})
	a.Win = &mygo.Window{}
	a.Theme = ThemeFor(PeriodAt(12))
	a.Queue = []Track{{Bvid: "BV1", Cid: 1, Title: "一"}, {Bvid: "BV2", Cid: 2, Title: "二"}}
	a.Index = 0
	a.Track = &a.Queue[0]
	tt := ui.NewTester(func() { a.Shell() }, 980, 720)
	settleTester(tt)
	for _, tc := range []struct {
		label  string
		island islandID
	}{
		{"下一个视频", islandPlayerTransport},
		{"音量", islandPlayerSettings},
	} {
		r, ok := tt.Find(tc.label)
		if !ok {
			t.Fatalf("找不到播放栏键 %q", tc.label)
		}
		base := a.shellTestIslandBuilds(tc.island)
		tt.MoveTo(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
		tt.Advance(200 * time.Millisecond)
		if got := a.shellTestIslandBuilds(tc.island); got != base {
			t.Fatalf("悬停 %q 重建了岛 %d：%d -> %d", tc.label, tc.island, base, got)
		}
	}
}

// TestMiniControlsHoverDoesNotRebuildMini 钉住迷你窗播放/下一集/音量键悬停不重建迷你岛。
func TestMiniControlsHoverDoesNotRebuildMini(t *testing.T) {
	a := NewApp(func() {})
	a.Win = &mygo.Window{}
	a.Theme = ThemeFor(PeriodAt(12))
	a.Mini = true
	a.Queue = []Track{{Bvid: "BV1", Cid: 1, Title: "一"}, {Bvid: "BV2", Cid: 2, Title: "二"}}
	a.Index = 0
	a.Track = &a.Queue[0]
	tt := ui.NewTester(func() { a.Shell() }, float32(miniWidth), float32(miniHeight))
	settleTester(tt)
	for _, label := range []string{"下一个视频", "音量"} {
		r, ok := tt.Find(label)
		if !ok {
			t.Fatalf("找不到迷你窗键 %q", label)
		}
		base := a.shellTestIslandBuilds(islandMini)
		tt.MoveTo(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
		tt.Advance(200 * time.Millisecond)
		if got := a.shellTestIslandBuilds(islandMini); got != base {
			t.Fatalf("悬停迷你窗 %q 重建了迷你岛：%d -> %d", label, base, got)
		}
	}
}

// TestTitleBarRevealHoverDoesNotRebuildIslands 钉住主窗/迷你窗标题栏
// hover-to-reveal 只更新持久 opacity 目标，不重建标题栏/迷你岛。
func TestTitleBarRevealHoverDoesNotRebuildIslands(t *testing.T) {
	t.Run("main", func(t *testing.T) {
		a := NewApp(func() {})
		a.Win = &mygo.Window{}
		a.Theme = ThemeFor(PeriodAt(12))
		tt := ui.NewTester(func() { a.Shell() }, 1000, 700)
		settleTester(tt)
		base := a.shellTestIslandBuilds(islandTitleBar)
		tt.MoveTo(ui.Point{X: 500, Y: 18})
		tt.Advance(300 * time.Millisecond)
		if got := a.shellTestIslandBuilds(islandTitleBar); got != base {
			t.Fatalf("悬停标题栏重建了标题栏岛：%d -> %d", base, got)
		}
	})
	t.Run("mini", func(t *testing.T) {
		a := NewApp(func() {})
		a.Win = &mygo.Window{}
		a.Theme = ThemeFor(PeriodAt(12))
		a.Mini = true
		a.Track = &Track{Bvid: "BV1", Title: "标题", Up: "UP"}
		tt := ui.NewTester(func() { a.Shell() }, float32(miniWidth), float32(miniHeight))
		settleTester(tt)
		base := a.shellTestIslandBuilds(islandMini)
		tt.MoveTo(ui.Point{X: miniWidth / 2, Y: miniTitleBar / 2})
		tt.Advance(300 * time.Millisecond)
		if got := a.shellTestIslandBuilds(islandMini); got != base {
			t.Fatalf("悬停迷你标题栏重建了迷你岛：%d -> %d", base, got)
		}
	})
}

// TestTitleBarButtonsHoverDoesNotRebuildIslands 钉住标题栏设置键、迷你入口、
// 隐身开关、窗口控制键以及迷你窗控制键悬停不重建标题栏/迷你岛。
func TestTitleBarButtonsHoverDoesNotRebuildIslands(t *testing.T) {
	t.Run("main", func(t *testing.T) {
		a := NewApp(func() {})
		a.Win = &mygo.Window{}
		a.Theme = ThemeFor(PeriodAt(12))
		tt := ui.NewTester(func() { a.Shell() }, 1000, 700)
		settleTester(tt)
		base := a.shellTestIslandBuilds(islandTitleBar)
		for _, label := range []string{"设置", "切换到迷你模式", "隐身模式", "隐藏窗口"} {
			r, ok := tt.Find(label)
			if !ok {
				t.Fatalf("找不到标题栏键 %q", label)
			}
			tt.MoveTo(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
			tt.Advance(200 * time.Millisecond)
		}
		if got := a.shellTestIslandBuilds(islandTitleBar); got != base {
			t.Fatalf("悬停标题栏键重建了标题栏岛：%d -> %d", base, got)
		}
	})
	t.Run("mini", func(t *testing.T) {
		a := NewApp(func() {})
		a.Win = &mygo.Window{}
		a.Theme = ThemeFor(PeriodAt(12))
		a.Mini = true
		a.Track = &Track{Bvid: "BV1", Title: "标题", Up: "UP"}
		tt := ui.NewTester(func() { a.Shell() }, float32(miniWidth), float32(miniHeight))
		settleTester(tt)
		base := a.shellTestIslandBuilds(islandMini)
		for _, label := range []string{"窗口置顶", "隐藏窗口", "最小化"} {
			r, ok := tt.Find(label)
			if !ok {
				t.Fatalf("找不到迷你窗键 %q", label)
			}
			tt.MoveTo(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
			tt.Advance(200 * time.Millisecond)
		}
		if got := a.shellTestIslandBuilds(islandMini); got != base {
			t.Fatalf("悬停迷你窗控制键重建了迷你岛：%d -> %d", base, got)
		}
	})
}

// TestHomeInfoHoverDoesNotRebuildIsland 钉住主区信息岛里的 UP 头像、合作 UP 主
// 选择键与内容操作按钮悬停不重建信息岛（阴影/位姿/高光/底色均静默信号驱动）。
func TestHomeInfoHoverDoesNotRebuildIsland(t *testing.T) {
	a := NewApp(func() {})
	a.Win = &mygo.Window{}
	a.Theme = ThemeFor(PeriodAt(12))
	a.Info = &Info{Bvid: "BV1", Aid: 1, Cid: 2, Title: "标题", OwnerMid: 1, OwnerName: "示例",
		Staff: []Collaborator{{Mid: 1, Name: "示例"}, {Mid: 2, Name: "合作"}}}
	a.Queue = []Track{{Bvid: "BV1", Cid: 2, Title: "标题"}}
	a.Index = 0
	a.Track = &a.Queue[0]
	tt := ui.NewTester(func() { a.Shell() }, 1000, 700)
	settleTester(tt)
	base := a.shellTestIslandBuilds(islandHomeInfo)
	for _, label := range []string{"UP 主空间", "选择合作 UP 主", "浏览器打开"} {
		r, ok := tt.Find(label)
		if !ok {
			t.Fatalf("找不到信息区控件 %q", label)
		}
		tt.MoveTo(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
		tt.Advance(200 * time.Millisecond)
	}
	if got := a.shellTestIslandBuilds(islandHomeInfo); got != base {
		t.Fatalf("悬停信息区控件重建了信息岛：%d -> %d", base, got)
	}
}

// TestTopToolsHoverDoesNotRebuildSearchIsland 钉住搜索提交键与分区入口键悬停
// 不重建搜索岛（底色/墨色/透明度目标由 Watch 更新，聚光/高光动态绘制）。
func TestTopToolsHoverDoesNotRebuildSearchIsland(t *testing.T) {
	a := NewApp(func() {})
	a.Win = &mygo.Window{}
	a.Theme = ThemeFor(PeriodAt(12))
	tt := ui.NewTester(func() { a.Shell() }, 1000, 700)
	settleTester(tt)
	base := a.shellTestIslandBuilds(islandHomeSearch)
	for _, label := range []string{"搜索", "动态", "热门与推荐"} {
		r, ok := tt.Find(label)
		if !ok {
			t.Fatalf("找不到 top-tool 键 %q", label)
		}
		tt.MoveTo(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
		tt.Advance(200 * time.Millisecond)
	}
	if got := a.shellTestIslandBuilds(islandHomeSearch); got != base {
		t.Fatalf("悬停 top-tool 键重建了搜索岛：%d -> %d", base, got)
	}
}

// TestPlaylistRowHoverDoesNotRebuildBody 钉住播放列表行悬停走静默信号：
// 底色/描边/投影过渡与删除键淡入只更新持久动画目标，不重建抽屉正文岛。
func TestPlaylistRowHoverDoesNotRebuildBody(t *testing.T) {
	a := NewApp(func() {})
	a.Win = &mygo.Window{}
	a.Theme = ThemeFor(PeriodAt(12))
	testDefaultPlaylist(a).Items = []PlayItem{
		{ID: "a", Part: "第一集", Title: "T0"},
		{ID: "b", Part: "第二集", Title: "T1"},
	}
	a.PlayingPlaylist = DefaultPlaylistID
	a.Index = 0
	a.Drawer = DrawerPlaylist
	tt := ui.NewTester(func() { a.Shell() }, 980, 720)
	settleTester(tt)
	r, ok := tt.Find("T1")
	if !ok {
		t.Fatal("找不到列表行标题 T1")
	}
	base := a.shellTestIslandBuilds(islandDrawerBody)
	tt.MoveTo(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
	tt.Advance(250 * time.Millisecond)
	if got := a.shellTestIslandBuilds(islandDrawerBody); got != base {
		t.Fatalf("悬停播放列表行重建了抽屉正文岛：%d -> %d", base, got)
	}
}

// TestLoginCloseHoverDoesNotRebuildModal 钉住登录面板关闭键悬停/按下不重建模态岛。
func TestLoginCloseHoverDoesNotRebuildModal(t *testing.T) {
	a := NewApp(func() {})
	a.Win = &mygo.Window{}
	a.Theme = ThemeFor(PeriodAt(12))
	a.Images = newRecordingCache()
	a.Modal = &Modal{Kind: "login", Title: "使用 B站 App 扫码登录"}
	a.modalOpenedAt = time.Now().Add(-time.Second)
	tt := ui.NewTester(func() { a.Shell() }, 1000, 700)
	settleTester(tt)
	r, ok := tt.Find("关闭登录")
	if !ok {
		t.Fatal("找不到登录关闭键")
	}
	base := a.shellTestIslandBuilds(islandModal)
	tt.MoveTo(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
	tt.Advance(300 * time.Millisecond)
	if got := a.shellTestIslandBuilds(islandModal); got != base {
		t.Fatalf("悬停登录关闭键重建了模态岛：%d -> %d", base, got)
	}
}

// TestCardPressDoesNotRebuildBody 钉住抽屉卡片按下态走静默信号 + Dynamic：
// 首次按下带来的焦点切换重建之后，再次按下/松开只重绘卡片，不再重建正文岛。
func TestCardPressDoesNotRebuildBody(t *testing.T) {
	a := NewApp(func() {})
	a.Win = &mygo.Window{}
	a.Theme = ThemeFor(PeriodAt(12))
	a.Drawer = "favorite"
	a.Folders = []Folder{{ID: 1, Title: "默认收藏夹", Count: 1}}
	a.FolderID = 1
	l := a.ListFor("favorite")
	l.Cards = []Card{{Bvid: "BV1", Title: "测试视频", Track: Track{Bvid: "BV1", Title: "测试视频"}}}
	tt := ui.NewTester(func() { a.Shell() }, 980, 720)
	settleTester(tt)
	r, ok := tt.Find("测试视频")
	if !ok {
		t.Fatal("找不到测试卡片")
	}
	cx, cy := r.X+r.W/2, r.Y+r.H/2
	tt.MoveTo(ui.Point{X: cx, Y: cy})
	tt.Advance(200 * time.Millisecond)
	// 第一次按下让卡片取得焦点（焦点变化属于语义重建），松开并落定。
	tt.Press(ui.Point{X: cx, Y: cy}, 0)
	tt.Release(ui.Point{X: cx, Y: cy})
	tt.Advance(200 * time.Millisecond)
	if a.Drawer != "favorite" {
		t.Fatalf("卡片点击意外关闭了抽屉，Drawer=%q", a.Drawer)
	}
	base := a.shellTestIslandBuilds(islandDrawerBody)
	tt.Press(ui.Point{X: cx, Y: cy}, 0)
	tt.Advance(150 * time.Millisecond)
	if got := a.shellTestIslandBuilds(islandDrawerBody); got != base {
		t.Fatalf("再次按下卡片重建了抽屉正文岛：%d -> %d", base, got)
	}
}

// TestCardHoverDoesNotRebuildBody 钉住抽屉卡片悬停进出只写每卡静默信号，
// 动态样式/提升/光晕更新，不再重建抽屉正文岛。
func TestCardHoverDoesNotRebuildBody(t *testing.T) {
	a := NewApp(func() {})
	a.Win = &mygo.Window{}
	a.Theme = ThemeFor(PeriodAt(12))
	l := a.ListFor("feed")
	l.Cards = []Card{{Bvid: "BV1", Title: "悬停卡片", Up: "UP", Views: "1万", Pubdate: "09-11"}}
	a.Drawer = "feed"
	tt := ui.NewTester(func() { a.Shell() }, 900, 700)
	settleTester(tt)
	r, ok := tt.Find("悬停卡片")
	if !ok {
		t.Fatal("找不到测试卡片")
	}
	base := a.shellTestIslandBuilds(islandDrawerBody)
	cx, cy := r.X+r.W/2, r.Y+r.H/2
	tt.MoveTo(ui.Point{X: cx, Y: cy})
	tt.Advance(200 * time.Millisecond)
	if a.cardHoverKey == "" {
		t.Fatal("悬停卡片后 cardHoverKey 仍为空")
	}
	tt.MoveTo(ui.Point{X: 20, Y: 690})
	tt.Advance(300 * time.Millisecond)
	if got := a.shellTestIslandBuilds(islandDrawerBody); got != base {
		t.Fatalf("卡片悬停进出重建了抽屉正文岛：%d -> %d", base, got)
	}
}
