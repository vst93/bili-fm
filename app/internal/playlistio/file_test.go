package playlistio

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestWriteDocumentUniqueAndReadFile(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 12, 18, 21, 30, 45, 0, time.UTC)
	doc := NewDocument([]Playlist{{Name: "A", Items: []Item{{Bvid: "BV1", Cid: 1, Title: "标题"}}}}, now)

	p1, err := WriteDocument(dir, doc, now)
	if err != nil {
		t.Fatalf("第一次写失败：%v", err)
	}
	if filepath.Base(p1) != "bili-fm-playlists-20261218-213045.json" {
		t.Errorf("文件名 = %q", filepath.Base(p1))
	}
	// 同一秒第二次导出不应覆盖第一次。
	p2, err := WriteDocument(dir, doc, now)
	if err != nil {
		t.Fatalf("第二次写失败：%v", err)
	}
	if p1 == p2 || !strings.Contains(filepath.Base(p2), "-2.json") {
		t.Errorf("第二次导出应生成不冲突文件名：%q vs %q", p1, p2)
	}
	lists, err := ReadFile(p1)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	if len(lists) != 1 || lists[0].Name != "A" || len(lists[0].Items) != 1 || lists[0].Items[0].Title != "标题" {
		t.Errorf("读回内容不对：%+v", lists)
	}
}

func TestReadFileRejectsDirectoryAndOversize(t *testing.T) {
	dir := t.TempDir()
	if _, err := ReadFile(dir); err == nil || !strings.Contains(err.Error(), "文件夹") {
		t.Fatalf("文件夹应被拒绝，得到 %v", err)
	}
	big := filepath.Join(dir, "big.json")
	f, err := os.Create(big)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Truncate(MaxFileBytes + 1); err != nil {
		_ = f.Close()
		t.Skipf("文件系统不支持稀疏截断：%v", err)
	}
	_ = f.Close()
	if _, err := ReadFile(big); err == nil || !strings.Contains(err.Error(), "过大") {
		t.Fatalf("超大文件应被拒绝，得到 %v", err)
	}
}
