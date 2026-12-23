package main

import (
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"

	"github.com/vst93/bili-fm/app/internal/playlistio"
	"github.com/vst93/bili-fm/app/internal/view"
)

// 播放列表导出 / 导入的数据转换与命名去重（与控制器动作分开，便于单测）。

func playlistToIO(p view.Playlist) playlistio.Playlist {
	items := make([]playlistio.Item, 0, len(p.Items))
	for _, it := range p.Items {
		items = append(items, playlistio.Item{
			ID:         it.ID,
			Bvid:       it.Bvid,
			Aid:        it.Aid,
			Cid:        it.Cid,
			Part:       it.Part,
			FirstFrame: it.FirstFrame,
			Title:      it.Title,
			Pic:        it.Pic,
		})
	}
	return playlistio.Playlist{ID: p.ID, Name: p.Name, Items: items}
}

func playlistFromIO(p playlistio.Playlist) view.Playlist {
	items := make([]view.PlayItem, 0, len(p.Items))
	for _, it := range p.Items {
		items = append(items, view.PlayItem{
			ID:         it.ID,
			Bvid:       it.Bvid,
			Aid:        it.Aid,
			Cid:        it.Cid,
			Part:       it.Part,
			FirstFrame: it.FirstFrame,
			Title:      it.Title,
			Pic:        it.Pic,
		})
	}
	return view.Playlist{ID: p.ID, Name: p.Name, Items: items}
}

func playlistsToIO(ps []view.Playlist) []playlistio.Playlist {
	out := make([]playlistio.Playlist, 0, len(ps))
	for _, p := range ps {
		out = append(out, playlistToIO(p))
	}
	return out
}

// clonePlayItems 复制条目切片，避免导入后的列表与弹窗预览共享底层数组。
func clonePlayItems(items []view.PlayItem) []view.PlayItem {
	return append([]view.PlayItem(nil), items...)
}

// uniquePlaylistName 处理同名导入：第一次冲突加「(导入)」，之后「(导入 2)」…
// 名单长度按 rune 截到上限，避免 CJK 标题加后缀后超长。
func uniquePlaylistName(existing []view.Playlist, want string) string {
	want = playlistio.TruncateName(strings.TrimSpace(want))
	if want == "" {
		want = playlistio.DefaultListName
	}
	used := make(map[string]bool, len(existing))
	for _, p := range existing {
		used[strings.ToLower(p.Name)] = true
	}
	if !used[strings.ToLower(want)] {
		return want
	}
	for n := 1; ; n++ {
		suffix := " (导入)"
		if n > 1 {
			suffix = " (导入 " + strconv.Itoa(n) + ")"
		}
		base := want
		maxBase := view.MaxPlaylistNameRunes - len([]rune(suffix))
		if maxBase < 1 {
			maxBase = 1
		}
		if r := []rune(base); len(r) > maxBase {
			base = string(r[:maxBase])
		}
		cand := base + suffix
		if !used[strings.ToLower(cand)] {
			return cand
		}
	}
}

// sameInputPath 判断两个拖入 / 选择的路径是不是同一个文件：Windows 文件系统
// 默认大小写不敏感，另外用 os.SameFile 兜住符号链接 / 大小写差异。
func sameInputPath(a, b string) bool {
	ca, cb := filepath.Clean(a), filepath.Clean(b)
	if ca == cb {
		return true
	}
	if runtime.GOOS == "windows" && strings.EqualFold(ca, cb) {
		return true
	}
	sa, ea := os.Stat(ca)
	sb, eb := os.Stat(cb)
	return ea == nil && eb == nil && os.SameFile(sa, sb)
}
