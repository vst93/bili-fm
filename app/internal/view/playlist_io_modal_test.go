package view

import (
	"fmt"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestPlaylistIOSelectionLogic(t *testing.T) {
	io := &PlaylistIOModal{}
	io.Ensure()
	ps := []Playlist{{ID: "a"}, {ID: "b"}, {ID: "c"}}
	io.ExportAll(ps, true)
	if io.ExportCount(ps) != 3 {
		t.Fatalf("全选后 = %d", io.ExportCount(ps))
	}
	io.InvertExport(ps)
	if io.ExportCount(ps) != 0 {
		t.Fatalf("反选后 = %d，想 0", io.ExportCount(ps))
	}
	io.ExportSel["b"] = true
	if io.ExportCount(ps) != 1 {
		t.Fatalf("单勾后 = %d，想 1", io.ExportCount(ps))
	}

	io.ImportFiles = []PlaylistImportFile{
		{Path: "/x/a.json", Name: "a.json", Playlists: []Playlist{{ID: "a1", Name: "A1"}, {ID: "a2", Name: "A2"}}},
		{Path: "/x/b.json", Name: "b.json", Error: "坏文件"},
		{Path: "/x/c.json", Name: "c.json", Playlists: []Playlist{{ID: "c1", Name: "C1"}}},
	}
	if io.ImportTotal() != 3 {
		t.Fatalf("ImportTotal = %d", io.ImportTotal())
	}
	io.ImportAll(true)
	if io.ImportCount() != 3 {
		t.Fatalf("全选导入 = %d", io.ImportCount())
	}
	io.InvertImport()
	if io.ImportCount() != 0 {
		t.Fatalf("反选导入 = %d", io.ImportCount())
	}
	io.ImportSel[PlaylistImportKey("/x/a.json", 1)] = true
	if io.ImportCount() != 1 {
		t.Fatalf("单勾导入 = %d", io.ImportCount())
	}
}

func playlistIOTester(t *testing.T, a *App, w, h float32) *ui.Tester {
	t.Helper()
	a.Theme = ThemeFor(PeriodAt(12))
	a.modalOpenedAt = time.Now().Add(-time.Second)
	return ui.NewTester(func() { a.Shell() }, w, h)
}

func TestPlaylistIOExportModalInteraction(t *testing.T) {
	a := NewApp(func() {})
	setTestPlaylist(a, []PlayItem{{ID: "u1", Part: "P1", Title: "T"}})
	addTestPlaylist(a, "pl-2", "通勤", nil)
	sel := map[string]bool{DefaultPlaylistID: true, "pl-2": true}
	a.Modal = &Modal{
		Kind:  "playlistio",
		Title: "播放列表导入 / 导出",
		PlaylistIO: &PlaylistIOModal{
			Tab:       PlaylistIOTabExport,
			ExportSel: sel,
			ImportSel: map[string]bool{},
		},
	}
	exported := 0
	a.Act.PlaylistExportSelected = func() { exported++ }
	a.Act.CloseModal = func() { a.Modal = nil }
	tt := playlistIOTester(t, a, 1000, 700)
	tt.Frame()

	if _, ok := tt.Find("已选择 2 / 2 个列表"); !ok {
		t.Fatal("导出摘要没显示 2/2")
	}
	if _, ok := tt.Find("通勤"); !ok {
		t.Fatal("导出列表里没有第二个播放列表")
	}
	if err := tt.Click("反选"); err != nil {
		t.Fatalf("点不到反选：%v", err)
	}
	tt.Frame()
	if a.Modal.PlaylistIO.ExportCount(a.Playlists) != 0 {
		t.Fatal("反选后应一个都不选")
	}
	if err := tt.Click("通勤"); err != nil {
		t.Fatalf("点不到列表行：%v", err)
	}
	tt.Frame()
	if !a.Modal.PlaylistIO.ExportSel["pl-2"] || a.Modal.PlaylistIO.ExportSel[DefaultPlaylistID] {
		t.Fatalf("点击行应只勾选通勤：%+v", a.Modal.PlaylistIO.ExportSel)
	}
	if err := tt.Click("导出所选"); err != nil {
		t.Fatalf("点不到导出所选：%v", err)
	}
	tt.Frame()
	if exported != 1 {
		t.Fatalf("导出回调执行 %d 次，想 1", exported)
	}
	// 再次反选切换成全选，再点关闭。
	if err := tt.Click("全选"); err != nil {
		t.Fatalf("点不到全选：%v", err)
	}
	tt.Frame()
	if a.Modal.PlaylistIO.ExportCount(a.Playlists) != 2 {
		t.Fatal("全选后应为 2")
	}
	if err := tt.Click("关闭"); err != nil {
		t.Fatalf("点不到关闭：%v", err)
	}
	tt.Frame()
	if a.Modal != nil {
		t.Fatal("关闭后弹窗应消失")
	}
}

func TestPlaylistIOImportModalInteractionAndDrop(t *testing.T) {
	a := NewApp(func() {})
	io := &PlaylistIOModal{
		Tab: PlaylistIOTabImport,
		ImportFiles: []PlaylistImportFile{
			{Path: "/tmp/good.json", Name: "good.json", Playlists: []Playlist{
				{ID: "x1", Name: "导入甲", Items: []PlayItem{{ID: "1"}, {ID: "2"}}},
				{ID: "x2", Name: "导入乙", Items: []PlayItem{{ID: "3"}}},
			}},
			{Path: "/tmp/bad.json", Name: "bad.json", Error: "不是有效的播放列表文件"},
		},
		ImportSel: map[string]bool{
			PlaylistImportKey("/tmp/good.json", 0): true,
			PlaylistImportKey("/tmp/good.json", 1): true,
		},
	}
	a.Modal = &Modal{Kind: "playlistio", Title: "播放列表导入 / 导出", PlaylistIO: io}
	imported := 0
	dropped := []string{}
	a.Act.PlaylistImportSelected = func() { imported++ }
	a.Act.PlaylistImportFiles = func(paths []string) { dropped = append(dropped, paths...) }
	tt := playlistIOTester(t, a, 1000, 700)
	tt.Frame()

	// 预览显示文件 / 列表数量、列表条目、坏文件错误。
	for _, want := range []string{"2 个文件 · 2 个列表（已选 2）", "good.json", "2 个列表", "导入甲", "导入乙", "bad.json"} {
		if !tt.HasText(want) {
			t.Errorf("导入预览缺少 %q", want)
		}
	}
	if !tt.HasText("无法导入：不是有效的播放列表文件") {
		t.Error("坏文件的错误没有显示")
	}
	if err := tt.Click("反选"); err != nil {
		t.Fatalf("点不到反选：%v", err)
	}
	tt.Frame()
	if io.ImportCount() != 0 {
		t.Fatal("反选后应一个都不选")
	}
	if err := tt.Click("导入甲"); err != nil {
		t.Fatalf("点不到列表行：%v", err)
	}
	tt.Frame()
	if !io.ImportSel[PlaylistImportKey("/tmp/good.json", 0)] {
		t.Fatal("点击行应勾选导入甲")
	}
	if err := tt.Click("导入所选"); err != nil {
		t.Fatalf("点不到导入所选：%v", err)
	}
	tt.Frame()
	if imported != 1 {
		t.Fatalf("导入回调 %d 次，想 1", imported)
	}

	// 拖放区接受文件路径。
	r, ok := tt.Find("将播放列表文件拖到这里")
	if !ok {
		t.Fatal("找不到拖放区")
	}
	if !tt.DropFiles(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2}, "/tmp/dropped.json") {
		t.Fatal("拖放区没有接收文件")
	}
	if len(dropped) != 1 || dropped[0] != "/tmp/dropped.json" {
		t.Fatalf("拖放回调收到 %v", dropped)
	}
	// 清空文件按钮清掉预览与选择。
	if err := tt.Click("清空文件"); err != nil {
		t.Fatalf("点不到清空文件：%v", err)
	}
	tt.Frame()
	if len(io.ImportFiles) != 0 || io.ImportCount() != 0 {
		t.Fatalf("清空后仍有文件/选择：%d / %d", len(io.ImportFiles), io.ImportCount())
	}
}

func TestPlaylistIOExportModalFitsNarrowWindow(t *testing.T) {
	a := NewApp(func() {})
	for i := 0; i < 6; i++ {
		addTestPlaylist(a, fmt.Sprintf("pl-%d", i+1), fmt.Sprintf("列表 %d", i+1), nil)
	}
	sel := map[string]bool{}
	for _, p := range a.Playlists {
		sel[p.ID] = true
	}
	a.Modal = &Modal{Kind: "playlistio", Title: "播放列表导入 / 导出", PlaylistIO: &PlaylistIOModal{
		Tab: PlaylistIOTabExport, ExportSel: sel, ImportSel: map[string]bool{},
	}}
	tt := playlistIOTester(t, a, 400, 700)
	tt.Frame()
	for _, label := range []string{"导出", "导入", "导出所选", "关闭"} {
		r, ok := tt.Find(label)
		if !ok {
			t.Fatalf("400 宽下找不到 %q", label)
		}
		if r.W <= 0 || r.H <= 0 || r.X < 0 || r.X+r.W > 400.5 {
			t.Errorf("400 宽下 %q 越界：%+v", label, r)
		}
	}
}

func TestPlaylistHeaderTransferButtonAndTabSwitch(t *testing.T) {
	a := NewApp(func() {})
	a.Theme = ThemeFor(PeriodAt(12))
	setTestPlaylist(a, []PlayItem{{ID: "u1", Part: "P1", Title: "T"}})
	a.Drawer = DrawerPlaylist
	opened := 0
	a.Act.OpenPlaylistIO = func() { opened++ }
	tt := settleTester(ui.NewTester(func() { a.Shell() }, 400, 700))
	r, ok := tt.Find("导入 / 导出播放列表")
	if !ok {
		t.Fatal("播放列表表头找不到导入导出按钮")
	}
	if r.W <= 0 || r.H <= 0 || r.X < 0 || r.X+r.W > 400.5 {
		t.Errorf("400 宽下导入导出按钮越界：%+v", r)
	}
	if err := tt.Click("导入 / 导出播放列表"); err != nil {
		t.Fatalf("点不到导入导出按钮：%v", err)
	}
	tt.Frame()
	if opened != 1 {
		t.Fatalf("OpenPlaylistIO 触发 %d 次，想 1", opened)
	}

	// 弹窗内切换导出 / 导入 tab。
	a.Modal = &Modal{Kind: "playlistio", Title: "播放列表导入 / 导出", PlaylistIO: &PlaylistIOModal{
		Tab: PlaylistIOTabExport, ExportSel: map[string]bool{DefaultPlaylistID: true}, ImportSel: map[string]bool{},
	}}
	tt2 := playlistIOTester(t, a, 1000, 700)
	tt2.Frame()
	if err := tt2.Click("导入"); err != nil {
		t.Fatalf("点不到导入 tab：%v", err)
	}
	tt2.Frame()
	if !tt2.HasText("将播放列表文件拖到这里") {
		t.Fatal("切到导入 tab 后没有出现拖放区")
	}
	if err := tt2.Click("导出"); err != nil {
		t.Fatalf("点不到导出 tab：%v", err)
	}
	tt2.Frame()
	if !tt2.HasText("已选择 1 / 1 个列表") {
		t.Fatal("切回导出 tab 后状态没保留")
	}
}
