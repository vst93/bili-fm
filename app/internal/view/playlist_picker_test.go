package view

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// TestAddTargetChipOpensPickerAndCreatesList 无头实测选集表头的「添加到：X」
// 芯片：点开是列表选择器；「新建列表」进入输入行，输入名称回车后调用
// CreatePlaylist，并把新列表作为目标展示在芯片上。
func TestAddTargetChipOpensPickerAndCreatesList(t *testing.T) {
	a := NewApp(func() {})
	a.Theme = ThemeFor(PeriodAt(12))
	a.LoggedIn = true
	a.Info = &Info{Bvid: "BV1", Aid: 1, Title: "标题", Parts: []Part{
		{Cid: 11, Page: 1, Part: "第一集"}, {Cid: 12, Page: 2, Part: "第二集"},
	}}
	a.Drawer = DrawerParts
	created := ""
	a.Act.CreatePlaylist = func(name string) string {
		created = name
		addTestPlaylist(a, "pl-1", name, nil)
		a.PlaylistTab = "pl-1"
		a.PlaylistAddTarget = "pl-1"
		return "pl-1"
	}
	tt := settleTester(ui.NewTester(func() { a.Shell() }, 980, 720))

	if err := tt.Click("添加到：默认列表"); err != nil {
		t.Fatalf("点不到添加目标芯片：%v", err)
	}
	tt.Frame()
	if _, ok := tt.Find("新建列表"); !ok {
		t.Fatal("选择器里没有「新建列表」入口")
	}
	if _, ok := tt.Find("默认列表(0)"); !ok {
		t.Fatal("选择器里没有默认列表选项")
	}
	if err := tt.Click("新建列表"); err != nil {
		t.Fatalf("点不到「新建列表」：%v", err)
	}
	tt.Frame()
	if _, ok := tt.Find("列表名称"); !ok {
		t.Fatal("新建列表后没有出现名称输入框")
	}
	// 中文输入法组字跨重建：每帧重建的视图必须把同一个 TextInputClient 交给
	// 平台，否则 macOS/GTK/TSF 会把组字丢掉（用户 2026-12 报主页与抽屉输入框
	// 无法正常输入中文）。
	tt.Compose("tongqin", 7)
	client := tt.TextInputState().Client
	if client == nil {
		t.Fatal("列表名称输入框没有 TextInputClient")
	}
	tt.Frame()
	st := tt.TextInputState()
	if st.Client != client {
		t.Fatal("列表名称输入框的 client 跨重建换了：平台会丢弃输入法组字")
	}
	if mr, ok := st.Client.MarkedRange(); !ok || mr.End-mr.Start != 7 {
		t.Fatalf("列表名称输入框组字丢了：marked=%+v ok=%v", mr, ok)
	}
	tt.Type("通勤")
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if created != "通勤" {
		t.Fatalf("CreatePlaylist 收到名称 %q，想 通勤", created)
	}
	if _, ok := tt.Find("添加到：通勤"); !ok {
		t.Fatal("新建后芯片没有显示新目标「添加到：通勤」")
	}
}

// TestTargetPickerSwitchesTarget 无头实测：点目标芯片里的另一个列表，
// 调用 SetPlaylistTarget 切换目标，列表选项上显示当前目标的勾。
func TestTargetPickerSwitchesTarget(t *testing.T) {
	a := NewApp(func() {})
	a.Theme = ThemeFor(PeriodAt(12))
	a.LoggedIn = true
	addTestPlaylist(a, "pl-1", "通勤", nil)
	a.Info = &Info{Bvid: "BV1", Aid: 1, Title: "标题", Parts: []Part{{Cid: 11, Part: "P1"}}}
	a.Drawer = DrawerParts
	picked := ""
	a.Act.SetPlaylistTarget = func(id string) {
		picked = id
		a.PlaylistAddTarget = id
	}
	tt := settleTester(ui.NewTester(func() { a.Shell() }, 980, 720))

	if err := tt.Click("添加到：默认列表"); err != nil {
		t.Fatalf("点不到芯片：%v", err)
	}
	tt.Frame()
	if err := tt.Click("通勤(0)"); err != nil {
		t.Fatalf("点不到列表选项：%v", err)
	}
	tt.Frame()
	if picked != "pl-1" {
		t.Fatalf("SetPlaylistTarget 收到 %q，想 pl-1", picked)
	}
	if _, ok := tt.Find("添加到：通勤"); !ok {
		t.Fatal("切换后芯片没有显示「添加到：通勤」")
	}
}

// TestPlaylistSelectorSwitchesList 无头实测播放列表抽屉表头的列表切换器：
// 选另一个列表后 SelectPlaylist 被调用，抽屉内容随之切换。
func TestPlaylistSelectorSwitchesList(t *testing.T) {
	a := NewApp(func() {})
	a.Theme = ThemeFor(PeriodAt(12))
	a.LoggedIn = true
	setTestPlaylist(a, []PlayItem{{ID: "u1", Part: "默认内容", Title: "T"}})
	p := addTestPlaylist(a, "pl-1", "通勤", []PlayItem{{ID: "c1", Part: "通勤内容", Title: "T"}})
	_ = p
	a.Drawer = DrawerPlaylist
	a.Act.SelectPlaylist = func(id string) {
		a.PlaylistTab = id
	}
	tt := settleTester(ui.NewTester(func() { a.Shell() }, 980, 720))
	if !tt.HasText("默认内容") {
		t.Fatal("初始列表内容没显示")
	}
	if err := tt.Click("默认列表(1)"); err != nil {
		t.Fatalf("点不到列表切换器：%v", err)
	}
	tt.Frame()
	if err := tt.Click("通勤(1)"); err != nil {
		t.Fatalf("点不到第二个列表选项：%v", err)
	}
	tt.Frame()
	if !tt.HasText("通勤内容") {
		t.Fatal("切换后没有显示第二个列表的内容")
	}
}

// TestAddToastActionClickable 无头实测：添加提示条里的动作按钮（「更改」/
// 「去播放」）真的画出来并且点击会执行回调。
func TestAddToastActionClickable(t *testing.T) {
	a := NewApp(func() {})
	a.Theme = ThemeFor(PeriodAt(12))
	clicked := 0
	a.NotifyAction("success", "已添加到《默认列表》", "更改", func() { clicked++ })
	tt := settleTester(ui.NewTester(func() { a.Shell() }, 800, 600))
	if _, ok := tt.Find("已添加到《默认列表》"); !ok {
		t.Fatal("提示条没有显示添加结果")
	}
	if err := tt.Click("更改"); err != nil {
		t.Fatalf("提示条里的「更改」点不到：%v", err)
	}
	tt.Frame()
	if clicked != 1 {
		t.Fatalf("点「更改」后回调执行 %d 次，想 1", clicked)
	}
}

// TestPlaylistHeaderControlsFitNarrowWindow 钉住 400 宽最小窗口里，选集 / 合集
// 表头的关键控件（目标芯片、全部添加、选集标题）都留在窗口内，不会被挤出。
func TestPlaylistHeaderControlsFitNarrowWindow(t *testing.T) {
	t.Run("选集", func(t *testing.T) {
		a := NewApp(func() {})
		a.Theme = ThemeFor(PeriodAt(12))
		a.LoggedIn = true
		a.Info = &Info{Bvid: "BV1", Aid: 1, Title: "标题", Parts: []Part{
			{Cid: 11, Page: 1, Part: "第一集"}, {Cid: 12, Page: 2, Part: "第二集"},
		}}
		a.Drawer = DrawerParts
		tt := settleTester(ui.NewTester(func() { a.Shell() }, 400, 700))
		for _, label := range []string{"选集(2)", "添加到：默认列表", "全部添加"} {
			r, ok := tt.Find(label)
			if !ok {
				t.Fatalf("400 宽下找不到 %q", label)
			}
			if r.W <= 0 || r.H <= 0 || r.X < 0 || r.X+r.W > 400.5 {
				t.Errorf("400 宽下 %q 的矩形 %+v 越界或不可见", label, r)
			}
		}
	})
	t.Run("合集", func(t *testing.T) {
		a := NewApp(func() {})
		a.Theme = ThemeFor(PeriodAt(12))
		a.LoggedIn = true
		a.Drawer, a.SeriesName = DrawerSeries, "一个名字很长的合集"
		a.ListFor(DrawerSeries).Cards = []Card{{Bvid: "BV1", Title: "第一集"}}
		tt := settleTester(ui.NewTester(func() { a.Shell() }, 400, 700))
		for _, label := range []string{"添加到：默认列表", "全部添加"} {
			r, ok := tt.Find(label)
			if !ok {
				t.Fatalf("400 宽下找不到 %q", label)
			}
			if r.W <= 0 || r.H <= 0 || r.X < 0 || r.X+r.W > 400.5 {
				t.Errorf("400 宽下 %q 的矩形 %+v 越界或不可见", label, r)
			}
		}
	})
}

// TestDeleteSelectedListKeepsPageResponsive 复现用户反馈：在列表选择器里
// 删除当前选中的列表后，页面不能卡住——选择器应回到剩余列表、可以继续操作
// （如点「新建列表」），且删除成功的 toast 不能吞掉点击。
func TestDeleteSelectedListKeepsPageResponsive(t *testing.T) {
	a := NewApp(func() {})
	a.Theme = ThemeFor(PeriodAt(12))
	a.LoggedIn = true
	setTestPlaylist(a, []PlayItem{{ID: "u1", Part: "默认内容", Title: "T"}})
	addTestPlaylist(a, "pl-2", "通勤", []PlayItem{{ID: "c1", Part: "通勤内容", Title: "T"}})
	a.Drawer = DrawerPlaylist
	a.Act.SelectPlaylist = func(id string) { a.PlaylistTab = id }
	a.Act.DeletePlaylist = func(id string) {
		for i := range a.Playlists {
			if a.Playlists[i].ID == id {
				a.Playlists = append(a.Playlists[:i], a.Playlists[i+1:]...)
				break
			}
		}
		if a.PlaylistTab == id {
			a.PlaylistTab = a.Playlists[0].ID
		}
		if a.PlaylistAddTarget == id {
			a.PlaylistAddTarget = a.Playlists[0].ID
		}
		a.NotifyType("success", "已删除播放列表《通勤》")
	}
	tt := settleTester(ui.NewTester(func() { a.Shell() }, 980, 720))

	// 切到第二个列表。
	if err := tt.Click("默认列表(1)"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("通勤(1)"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("通勤内容") {
		t.Fatal("没有切到通勤列表")
	}
	// 打开选择器，删除当前选中的列表。
	if err := tt.Click("通勤(1)"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("删除通勤"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("删除"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(a.Playlists) != 1 || a.PlaylistTab != DefaultPlaylistID {
		t.Fatalf("删除后应回退到默认列表：lists=%d tab=%q", len(a.Playlists), a.PlaylistTab)
	}
	if !tt.HasText("默认内容") {
		t.Fatal("删除后抽屉没有显示回退列表的内容")
	}
	// 页面仍可操作：选择器里的「新建列表」必须能点到（之前被 toast 层吞掉）。
	if err := tt.Click("新建列表"); err != nil {
		t.Fatalf("删除列表后页面卡住，点不到「新建列表」：%v", err)
	}
	tt.Frame()
	if a.PlaylistPickerInputMode != "create" {
		t.Fatalf("点「新建列表」后没进入输入态：%q", a.PlaylistPickerInputMode)
	}
	// toast 也不能永远卡住。
	tt.Advance(5 * time.Second)
	tt.Frame()
	if tt.HasText("已删除播放列表《通勤》") {
		t.Fatal("删除后的 toast 没有自动消失")
	}
}
