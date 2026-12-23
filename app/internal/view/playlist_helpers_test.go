package view

// testDefaultPlaylist 返回测试用的默认列表，必要时创建它并把选中/添加目标
// 指过去（手搭 &App{} 的用例也能直接写列表内容）。
func testDefaultPlaylist(a *App) *Playlist {
	for i := range a.Playlists {
		if a.Playlists[i].ID == DefaultPlaylistID {
			if a.PlaylistTab == "" {
				a.PlaylistTab = DefaultPlaylistID
			}
			if a.PlaylistAddTarget == "" {
				a.PlaylistAddTarget = DefaultPlaylistID
			}
			return &a.Playlists[i]
		}
	}
	a.Playlists = append([]Playlist{{ID: DefaultPlaylistID, Name: DefaultPlaylistFallback}}, a.Playlists...)
	if a.PlaylistTab == "" {
		a.PlaylistTab = DefaultPlaylistID
	}
	if a.PlaylistAddTarget == "" {
		a.PlaylistAddTarget = DefaultPlaylistID
	}
	return &a.Playlists[0]
}

// setTestPlaylist 把 items 放进默认列表并把抽屉选中/添加目标指到它。
func setTestPlaylist(a *App, items []PlayItem) {
	p := testDefaultPlaylist(a)
	p.Items = items
	a.PlaylistTab = p.ID
	a.PlaylistAddTarget = p.ID
}

// addTestPlaylist 追加一个测试列表（ID 重复时复用）。
func addTestPlaylist(a *App, id, name string, items []PlayItem) *Playlist {
	if p := a.PlaylistByID(id); p != nil {
		p.Items = items
		return p
	}
	a.Playlists = append(a.Playlists, Playlist{ID: id, Name: name, Items: items})
	return &a.Playlists[len(a.Playlists)-1]
}
