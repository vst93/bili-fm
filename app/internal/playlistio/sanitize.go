package playlistio

import (
	"fmt"
	"strings"
)

const (
	MaxNameRunes    = 40
	DefaultListName = "未命名列表"
	LegacyItemList  = "导入的列表"
)

// NormalizePlaylists 清洗导入数据：裁掉首尾空白、补空名、限制名单长度、
// 过滤无意义的空条目，并按列表内 cid（没有 cid 时按 bvid）去重。
func NormalizePlaylists(in []Playlist) []Playlist {
	out := make([]Playlist, 0, len(in))
	for _, p := range in {
		name := TruncateName(strings.TrimSpace(p.Name))
		if name == "" {
			name = DefaultListName
		}
		items := make([]Item, 0, len(p.Items))
		seen := make(map[string]bool, len(p.Items))
		for _, it := range p.Items {
			if it.Bvid == "" && it.Cid == 0 {
				continue
			}
			key := itemKey(it)
			if seen[key] {
				continue
			}
			seen[key] = true
			if strings.TrimSpace(it.ID) == "" {
				it.ID = itemID(it)
			}
			items = append(items, it)
		}
		out = append(out, Playlist{ID: p.ID, Name: name, Items: items})
	}
	return out
}

func itemKey(it Item) string {
	if it.Cid != 0 {
		return fmt.Sprintf("c:%d", it.Cid)
	}
	return "b:" + it.Bvid
}

func itemID(it Item) string {
	if it.Bvid != "" && it.Cid != 0 {
		return fmt.Sprintf("%s-%d", it.Bvid, it.Cid)
	}
	if it.Bvid != "" {
		return it.Bvid
	}
	return fmt.Sprintf("cid-%d", it.Cid)
}

// TruncateName 按 rune 截断到名单上限（CJK 按字符而不是字节）。
func TruncateName(name string) string {
	r := []rune(name)
	if len(r) <= MaxNameRunes {
		return name
	}
	return string(r[:MaxNameRunes])
}
