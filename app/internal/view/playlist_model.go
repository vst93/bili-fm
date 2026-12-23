package view

import (
	"fmt"
	"strings"
)

// Playlist 是一条用户播放列表（统一取代原来的「我的列表 / 合集列表」两个
// 固定来源）。条目本身仍是 PlayItem；同一条视频可以出现在多个列表里，每个
// 列表内部按 cid 去重。
type Playlist struct {
	ID    string
	Name  string
	Items []PlayItem
}

// 播放列表的数量上限只作防呆，不在界面上当配额展示；30/50 这种低上限会挡住
// 真正重度的分主题整理。
const (
	DefaultPlaylistID       = "default"
	LegacySeriesPlaylistID  = "legacy-series"
	MaxPlaylists            = 100
	MaxPlaylistNameRunes    = 40
	DefaultPlaylistFallback = "默认列表"
)

// PlaylistByID 按 ID 找列表；找不到返回 nil（不修改 App 状态）。
func (a *App) PlaylistByID(id string) *Playlist {
	if id == "" {
		return nil
	}
	for i := range a.Playlists {
		if a.Playlists[i].ID == id {
			return &a.Playlists[i]
		}
	}
	return nil
}

// playlistsOrEmpty 返回可安全遍历的列表切片（测试里手搭的 App 可能没有初始化）。
func (a *App) playlistsOrEmpty() []Playlist {
	if len(a.Playlists) == 0 {
		return []Playlist{{ID: DefaultPlaylistID, Name: DefaultPlaylistFallback}}
	}
	return a.Playlists
}

// firstPlaylist 返回第一个列表（没有就返回一个临时的默认列表定义，不写入
// App；动作路径由 controller 的 ensurePlaylists 负责真正建好）。
func (a *App) firstPlaylist() *Playlist {
	if len(a.Playlists) > 0 {
		return &a.Playlists[0]
	}
	return &Playlist{ID: DefaultPlaylistID, Name: DefaultPlaylistFallback}
}

// selectedPlaylist 返回播放列表抽屉当前查看的列表（PlaylistTab 存列表 ID）。
func (a *App) selectedPlaylist() *Playlist {
	if p := a.PlaylistByID(a.PlaylistTab); p != nil {
		return p
	}
	return a.firstPlaylist()
}

// AddTargetPlaylist 返回当前「添加目标」列表。
func (a *App) AddTargetPlaylist() *Playlist {
	if p := a.PlaylistByID(a.PlaylistAddTarget); p != nil {
		return p
	}
	return a.firstPlaylist()
}

// AddTargetName 返回当前添加目标的显示名。
func (a *App) AddTargetName() string {
	if p := a.AddTargetPlaylist(); p != nil && p.Name != "" {
		return p.Name
	}
	return DefaultPlaylistFallback
}

// playlistActive 返回某个列表 ID 对应的记录（兼容旧调用名）。
func (a *App) playlistActive(id string) []PlayItem {
	if p := a.PlaylistByID(id); p != nil {
		return p.Items
	}
	return nil
}

// playlistName 返回某个列表 ID 的显示名。
func (a *App) playlistName(id string) string {
	if p := a.PlaylistByID(id); p != nil && p.Name != "" {
		return p.Name
	}
	if len(a.Playlists) == 0 {
		return DefaultPlaylistFallback
	}
	return a.firstPlaylist().Name
}

// PlaylistHasCid 报告某个列表里是否已有这一集。
func PlaylistHasCid(p *Playlist, cid int64) bool {
	if p == nil {
		return false
	}
	for _, it := range p.Items {
		if it.Cid == cid {
			return true
		}
	}
	return false
}

// playlistHas 报告这一集是否已在当前添加目标里（卡片的 + / ✓ 状态）。
func (a *App) playlistHas(cid int64) bool {
	return PlaylistHasCid(a.AddTargetPlaylist(), cid)
}

// playlistsHaveItems 报告任意播放列表里有没有条目（播放键可用 / 空态引导）。
func (a *App) playlistsHaveItems() bool {
	for i := range a.Playlists {
		if len(a.Playlists[i].Items) > 0 {
			return true
		}
	}
	return false
}

// AnyPlaylistHasItems 是纯函数版本，供 controller / 播放栏判断使用。
func AnyPlaylistHasItems(playlists []Playlist) bool {
	for i := range playlists {
		if len(playlists[i].Items) > 0 {
			return true
		}
	}
	return false
}

// SelectedPlaylistItemCount 返回抽屉当前查看列表的条数。
func (a *App) SelectedPlaylistItemCount() int {
	if p := a.selectedPlaylist(); p != nil {
		return len(p.Items)
	}
	return 0
}

// PlaylistStart 给出「播放键直接起播」应该从哪个列表、第几条开始：优先当前
// 查看的非空列表，否则按顺序退到第一个非空列表。全空时 ok 为假。
func PlaylistStart(selected string, playlists []Playlist) (id string, index int, ok bool) {
	for i := range playlists {
		if playlists[i].ID == selected && len(playlists[i].Items) > 0 {
			return playlists[i].ID, 0, true
		}
	}
	for i := range playlists {
		if len(playlists[i].Items) > 0 {
			return playlists[i].ID, 0, true
		}
	}
	return "", 0, false
}

// NextPlaylistID 生成一个当前未占用的稳定短 ID（pl-1、pl-2 …）。
func NextPlaylistID(playlists []Playlist) string {
	used := make(map[string]bool, len(playlists))
	for _, p := range playlists {
		used[p.ID] = true
	}
	for n := 1; ; n++ {
		id := fmt.Sprintf("pl-%d", n)
		if !used[id] {
			return id
		}
	}
}

// CleanPlaylistName 去掉首尾空白并给出是否为空、是否超长。
func CleanPlaylistName(name string) (clean string, ok bool) {
	clean = strings.TrimSpace(name)
	if clean == "" {
		return "", false
	}
	r := []rune(clean)
	if len(r) > MaxPlaylistNameRunes {
		return "", false
	}
	return clean, true
}

// openMovePicker 是给「更改」类入口用的辅助：把某条刚从来源列表加进去的
// 记录打开「移至其他列表」选择器。具体字段由 OpenPlaylistPicker 填。
func (a *App) openMovePicker(fromList, itemID string) {
	a.OpenPlaylistPicker(PickerModeMove, fromList, itemID)
}
