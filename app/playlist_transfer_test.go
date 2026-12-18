package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/vst93/bili-fm/app/internal/playlistio"
	"github.com/vst93/bili-fm/app/internal/store"
	"github.com/vst93/bili-fm/app/internal/view"
)

func TestPlaylistIOOpenAndExportSelected(t *testing.T) {
	kv, err := store.Open(t.TempDir(), false)
	if err != nil {
		t.Fatal(err)
	}
	a := view.NewApp(func() {})
	a.Playlists = []view.Playlist{
		{ID: view.DefaultPlaylistID, Name: "默认列表", Items: []view.PlayItem{{ID: "a1", Bvid: "BV1", Cid: 1, Title: "一"}, {ID: "a2", Bvid: "BV2", Cid: 2, Title: "二"}}},
		{ID: "pl-2", Name: "通勤", Items: []view.PlayItem{{ID: "b1", Bvid: "BV3", Cid: 3, Title: "三"}}},
	}
	a.PlaylistTab, a.PlaylistAddTarget = view.DefaultPlaylistID, view.DefaultPlaylistID
	c := &controller{app: a, kv: kv}

	c.openPlaylistIO()
	if a.Modal == nil || a.Modal.Kind != "playlistio" || a.Modal.PlaylistIO == nil {
		t.Fatalf("没有打开导入导出弹窗：%+v", a.Modal)
	}
	io := a.Modal.PlaylistIO
	if io.Tab != view.PlaylistIOTabExport || !io.ExportSel[view.DefaultPlaylistID] || !io.ExportSel["pl-2"] {
		t.Fatalf("默认导出态不对：%+v", io)
	}

	// 只勾选默认列表，注入临时下载目录与固定时间。
	io.ExportSel["pl-2"] = false
	dir := t.TempDir()
	origDir, origNow := resolvePlaylistDownloadsDir, playlistTransferNow
	t.Cleanup(func() { resolvePlaylistDownloadsDir, playlistTransferNow = origDir, origNow })
	resolvePlaylistDownloadsDir = func() (string, error) { return dir, nil }
	fixed := time.Date(2026, 12, 18, 21, 30, 45, 0, time.Local)
	playlistTransferNow = func() time.Time { return fixed }

	c.playlistExportSelected()
	if io.ExportError != "" {
		t.Fatalf("导出失败：%s", io.ExportError)
	}
	if io.ExportNote == "" {
		t.Fatal("导出后没有显示保存路径")
	}
	if filepath.Dir(io.ExportNote) != dir {
		t.Errorf("导出路径不在下载目录：%q (dir %q)", io.ExportNote, dir)
	}
	lists, err := playlistio.ReadFile(io.ExportNote)
	if err != nil {
		t.Fatalf("读回导出的文件失败：%v", err)
	}
	if len(lists) != 1 || lists[0].Name != "默认列表" || len(lists[0].Items) != 2 {
		t.Errorf("导出内容应只含勾选的默认列表：%+v", lists)
	}

	// 导出错误写回弹窗而不是静默失败。
	resolvePlaylistDownloadsDir = func() (string, error) { return "", os.ErrPermission }
	c.playlistExportSelected()
	if io.ExportError == "" || !strings.Contains(io.ExportError, "permission") {
		t.Errorf("导出失败没有写回弹窗：%q", io.ExportError)
	}
}

func TestPlaylistImportPreviewAndImport(t *testing.T) {
	kv, err := store.Open(t.TempDir(), false)
	if err != nil {
		t.Fatal(err)
	}
	tmp := t.TempDir()
	doc := playlistio.NewDocument([]playlistio.Playlist{
		{Name: "默认列表", Items: []playlistio.Item{{Bvid: "BV9", Cid: 9, Title: "导入一"}, {Bvid: "BV9", Cid: 9, Title: "重复"}}},
		{Name: "新列表", Items: []playlistio.Item{{Bvid: "BV8", Cid: 8, Title: "导入二"}}},
	}, time.Unix(0, 0))
	data, _ := playlistio.MarshalDocument(doc)
	good := filepath.Join(tmp, "good.json")
	if err := os.WriteFile(good, data, 0o644); err != nil {
		t.Fatal(err)
	}
	bad := filepath.Join(tmp, "bad.json")
	if err := os.WriteFile(bad, []byte("not json"), 0o644); err != nil {
		t.Fatal(err)
	}

	a := view.NewApp(func() {})
	a.Playlists = []view.Playlist{{ID: view.DefaultPlaylistID, Name: "默认列表", Items: []view.PlayItem{{ID: "old", Bvid: "BVold", Cid: 1, Title: "旧"}}}}
	a.PlaylistTab, a.PlaylistAddTarget = view.DefaultPlaylistID, view.DefaultPlaylistID
	c := &controller{app: a, kv: kv}
	c.openPlaylistIO()

	// 同一个文件重复传入只保留一份；坏文件保留错误条目。
	c.playlistImportPaths([]string{good, bad, good})
	io := a.Modal.PlaylistIO
	if io.Tab != view.PlaylistIOTabImport {
		t.Errorf("导入文件后应切到导入 tab：%q", io.Tab)
	}
	if len(io.ImportFiles) != 2 {
		t.Fatalf("预览文件数 = %d，想 2（重复路径去重）", len(io.ImportFiles))
	}
	valid := io.ImportFiles[0]
	if valid.Error != "" || len(valid.Playlists) != 2 || len(valid.Playlists[0].Items) != 1 || len(valid.Playlists[1].Items) != 1 {
		t.Fatalf("正常文件预览不对：%+v", valid)
	}
	if io.ImportFiles[1].Error == "" {
		t.Fatal("坏文件应显示错误信息")
	}
	if got := io.ImportCount(); got != 2 {
		t.Fatalf("默认应勾选 2 个列表，实际 %d", got)
	}

	// 只导入第二条，并验证同名冲突后缀、ID 重新生成、条目深拷贝。
	io.ImportSel[view.PlaylistImportKey(valid.Path, 0)] = false
	c.playlistImportSelected()
	if a.Modal != nil {
		t.Fatal("导入成功后弹窗应关闭")
	}
	if len(a.Playlists) != 2 {
		t.Fatalf("导入后列表数 = %d，想 2", len(a.Playlists))
	}
	if a.Playlists[1].Name != "新列表" {
		t.Errorf("导入列表名 = %q", a.Playlists[1].Name)
	}
	if playlistIDConflict(a.Playlists) {
		t.Errorf("导入后列表 ID 冲突：%+v", a.Playlists)
	}
	if a.PlaylistTab != a.Playlists[1].ID {
		t.Errorf("导入后抽屉应选中第一条导入列表：%q vs %q", a.PlaylistTab, a.Playlists[1].ID)
	}
	if len(a.Playlists[1].Items) != 1 || a.Playlists[1].Items[0].Title != "导入二" {
		t.Errorf("导入条目不对：%+v", a.Playlists[1].Items)
	}
	if len(a.Playlists[0].Items) != 1 || a.Playlists[0].Items[0].Title != "旧" {
		t.Errorf("导入不应改原有列表：%+v", a.Playlists[0].Items)
	}

	// 再导入一次同名列表：应自动加 (导入) 后缀。
	c.openPlaylistIO()
	c.playlistImportPaths([]string{good})
	c.playlistImportSelected() // 这次会同时导入「默认列表」与「新列表」
	if len(a.Playlists) != 4 {
		t.Fatalf("第二次导入后列表数 = %d，想 4", len(a.Playlists))
	}
	if a.Playlists[2].Name != "默认列表 (导入)" {
		t.Errorf("同名冲突后缀 = %q，想 默认列表 (导入)", a.Playlists[2].Name)
	}
	if a.Playlists[3].Name != "新列表 (导入)" {
		t.Errorf("同名冲突后缀 = %q，想 新列表 (导入)", a.Playlists[3].Name)
	}
	// 导入内容按 cid 去重（文件里重复的 BV9-9 只留一条）。
	if len(a.Playlists[2].Items) != 1 {
		t.Errorf("导入列表内重复条目未去重：%+v", a.Playlists[2].Items)
	}
}

func playlistIDConflict(ps []view.Playlist) bool {
	seen := map[string]bool{}
	for _, p := range ps {
		if p.ID == "" || seen[p.ID] {
			return true
		}
		seen[p.ID] = true
	}
	return false
}

func TestPlaylistImportNoSelectionAndErrors(t *testing.T) {
	kv, _ := store.Open(t.TempDir(), false)
	a := view.NewApp(func() {})
	a.Playlists = []view.Playlist{{ID: view.DefaultPlaylistID, Name: "默认列表"}}
	a.PlaylistTab, a.PlaylistAddTarget = view.DefaultPlaylistID, view.DefaultPlaylistID
	c := &controller{app: a, kv: kv}
	c.openPlaylistIO()
	c.playlistImportSelected()
	if a.Modal == nil || a.Modal.PlaylistIO.ImportError == "" {
		t.Fatal("没有勾选时应在弹窗里提示")
	}
	// 文件夹拖入：作为带错误信息的条目展示，不崩。
	dir := t.TempDir()
	c.playlistImportPaths([]string{dir})
	if len(a.Modal.PlaylistIO.ImportFiles) != 1 || a.Modal.PlaylistIO.ImportFiles[0].Error == "" {
		t.Fatalf("文件夹应显示错误条目：%+v", a.Modal.PlaylistIO.ImportFiles)
	}
}

func TestUniquePlaylistName(t *testing.T) {
	existing := []view.Playlist{{Name: "通勤"}, {Name: "通勤 (导入)"}, {Name: "通勤 (导入 2)"}}
	if got := uniquePlaylistName(existing, "通勤"); got != "通勤 (导入 3)" {
		t.Errorf("同名后缀 = %q，想 通勤 (导入 3)", got)
	}
	if got := uniquePlaylistName(existing, "新名字"); got != "新名字" {
		t.Errorf("不冲突时不应改名单：%q", got)
	}
	long := strings.Repeat("长", 60)
	name := uniquePlaylistName([]view.Playlist{{Name: long}}, long)
	if n := len([]rune(name)); n > view.MaxPlaylistNameRunes {
		t.Errorf("加后缀后名单超长：%d", n)
	}
}
