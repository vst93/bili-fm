package main

import (
	"encoding/json"
	"testing"

	"github.com/vst93/bili-fm/app/internal/store"
	"github.com/vst93/bili-fm/app/internal/view"
)

// TestLoadPlaylistsMigratesOldTwoLists 钉住旧数据迁移：旧「我的列表」进入
// 默认列表，旧「合集列表」非空时成为独立的「合集列表」，旧播放来源映射
// 到对应列表 ID，随后按新格式读写可以完整往返。
func TestLoadPlaylistsMigratesOldTwoLists(t *testing.T) {
	kv, err := store.Open(t.TempDir(), false)
	if err != nil {
		t.Fatal(err)
	}
	user, _ := json.Marshal([]view.PlayItem{{ID: "u1", Bvid: "BV1", Cid: 1, Title: "我的"}})
	series, _ := json.Marshal([]view.PlayItem{{ID: "s1", Bvid: "BV2", Cid: 2, Title: "合集"}})
	_ = kv.SetString(kvUserPlaylist, string(user))
	_ = kv.SetString(kvSeriesPlaylist, string(series))
	_ = kv.SetString(kvPlayingList, "series")
	_ = kv.SetString(kvPlayingIndex, "0")
	_ = kv.SetString(kvPlayMode, view.PlayModeShuffle)

	a := view.NewApp(func() {})
	c := &controller{app: a, kv: kv}
	c.loadPlaylists()

	if len(a.Playlists) != 2 {
		t.Fatalf("迁移后列表数 = %d，想 2", len(a.Playlists))
	}
	if a.Playlists[0].ID != view.DefaultPlaylistID || len(a.Playlists[0].Items) != 1 || a.Playlists[0].Items[0].ID != "u1" {
		t.Errorf("默认列表迁移不对：%+v", a.Playlists[0])
	}
	if a.Playlists[1].ID != view.LegacySeriesPlaylistID || a.Playlists[1].Name != "合集列表" || len(a.Playlists[1].Items) != 1 {
		t.Errorf("合集列表迁移不对：%+v", a.Playlists[1])
	}
	if a.PlayingPlaylist != view.LegacySeriesPlaylistID {
		t.Errorf("PlayingPlaylist = %q，应映射到旧合集列表", a.PlayingPlaylist)
	}
	if a.PlaylistAddTarget != view.DefaultPlaylistID {
		t.Errorf("添加目标 = %q，应默认指向默认列表", a.PlaylistAddTarget)
	}
	if a.PlayMode != view.PlayModeShuffle {
		t.Errorf("播放模式 = %q", a.PlayMode)
	}

	c.savePlaylists()
	// 新格式往返：不再走旧键也能读回同样的列表。
	b := view.NewApp(func() {})
	c2 := &controller{app: b, kv: kv}
	c2.loadPlaylists()
	if len(b.Playlists) != 2 || b.Playlists[0].Items[0].ID != "u1" || b.Playlists[1].Items[0].ID != "s1" {
		t.Fatalf("新格式读回不一致：%+v", b.Playlists)
	}
	if b.PlayingPlaylist != view.LegacySeriesPlaylistID {
		t.Errorf("新格式 PlayingPlaylist = %q", b.PlayingPlaylist)
	}
}

// TestAddTargetMultiplePlaylists 钉住多列表的核心行为：当前添加目标决定
// 单条 / 全部添加到哪；新建列表自动成为目标；同一集可在多个列表里，但
// 同一列表内按 cid 去重；「更改」把条目移到另一列表并切换添加目标。
func TestAddTargetMultiplePlaylists(t *testing.T) {
	kv, err := store.Open(t.TempDir(), false)
	if err != nil {
		t.Fatal(err)
	}
	a := view.NewApp(func() {})
	a.Info = &view.Info{Bvid: "BV1", Aid: 1, Title: "视频", Parts: []view.Part{
		{Cid: 11, Part: "P1"}, {Cid: 12, Part: "P2"},
	}}
	a.BrowseInfo = a.Info
	c := &controller{app: a, kv: kv}

	// 默认目标 = 默认列表。
	c.addToPlaylist(view.Part{Cid: 11, Part: "P1"})
	if got := len(a.Playlists[0].Items); got != 1 {
		t.Fatalf("默认列表条数 = %d，想 1", got)
	}

	// 新建列表自动成为当前添加目标和抽屉选中项。
	id := c.createPlaylist("通勤")
	if id == "" {
		t.Fatal("新建列表失败")
	}
	if a.PlaylistAddTarget != id || a.PlaylistTab != id {
		t.Fatalf("新建后目标/选中 = %q/%q，想都是 %q", a.PlaylistAddTarget, a.PlaylistTab, id)
	}
	c.addToPlaylist(view.Part{Cid: 12, Part: "P2"})
	c.addToPlaylist(view.Part{Cid: 12, Part: "P2"}) // 重复不再加
	target := a.PlaylistByID(id)
	if target == nil || len(target.Items) != 1 || target.Items[0].Cid != 12 {
		t.Fatalf("新列表条目 = %+v，想只有 cid 12 一条", target)
	}
	if len(a.Playlists[0].Items) != 1 {
		t.Errorf("添加目标切换后默认列表被误改：%d 条", len(a.Playlists[0].Items))
	}

	// 全部添加：只补当前目标没有的。
	c.addAllToPlaylist()
	if len(a.PlaylistByID(id).Items) != 2 {
		t.Fatalf("全部添加后新列表条数 = %d，想 2（补上 cid 11）", len(a.PlaylistByID(id).Items))
	}

	// 「更改」把新列表里的 cid 12 移到默认列表，同时默认列表成为新目标。
	var item12 view.PlayItem
	for _, it := range a.PlaylistByID(id).Items {
		if it.Cid == 12 {
			item12 = it
		}
	}
	if item12.ID == "" {
		t.Fatalf("新列表里找不到 cid 12：%+v", a.PlaylistByID(id).Items)
	}
	c.movePlaylistItem(id, item12.ID, view.DefaultPlaylistID)
	if len(a.PlaylistByID(id).Items) != 1 {
		t.Errorf("移动后来源列表条数 = %d，想 1", len(a.PlaylistByID(id).Items))
	}
	if !view.PlaylistHasCid(a.PlaylistByID(view.DefaultPlaylistID), 12) {
		t.Error("移动后默认列表缺少 cid 12")
	}
	if a.PlaylistAddTarget != view.DefaultPlaylistID {
		t.Errorf("移动后添加目标 = %q，想默认列表", a.PlaylistAddTarget)
	}

	// 重命名与删除：至少保留一个。
	c.renamePlaylist(id, "英语听力")
	if got := a.PlaylistByID(id).Name; got != "英语听力" {
		t.Errorf("重命名后 = %q", got)
	}
	c.deletePlaylist(id)
	if a.PlaylistByID(id) != nil {
		t.Error("删除后列表仍在")
	}
	c.deletePlaylist(view.DefaultPlaylistID)
	if len(a.Playlists) != 1 {
		t.Errorf("删到只剩一个时不应再删：%d 个", len(a.Playlists))
	}

	// 重新读盘应保留新建/重命名/移动后的结果。
	c.addAllToPlaylist()
	b := view.NewApp(func() {})
	c2 := &controller{app: b, kv: kv}
	c2.loadPlaylists()
	if len(b.Playlists) != 1 || len(b.Playlists[0].Items) != 2 {
		t.Fatalf("落盘读回 = %+v，想 1 个列表 2 条", b.Playlists)
	}
}

// TestPlaylistItemDeleteAndClearAdjustPlayback 钉住播放中列表的下标跟随：
// 删除当前项前的一条让 Index 前移；删除当前项本身退出播放列表模式；清空
// 列表同样退出，但不影响队列里的当前曲目。
func TestPlaylistItemDeleteAndClearAdjustPlayback(t *testing.T) {
	kv, _ := store.Open(t.TempDir(), false)
	a := view.NewApp(func() {})
	a.Playlists = []view.Playlist{{
		ID: view.DefaultPlaylistID, Name: "默认列表",
		Items: []view.PlayItem{{ID: "a"}, {ID: "b"}, {ID: "c"}},
	}}
	a.PlayingPlaylist = view.DefaultPlaylistID
	a.Index = 2
	c := &controller{app: a, kv: kv}

	c.deletePlaylistItem(view.DefaultPlaylistID, "a")
	if a.Index != 1 {
		t.Fatalf("删除当前项前面一条后 Index = %d，想 1", a.Index)
	}
	c.deletePlaylistItem(view.DefaultPlaylistID, "c")
	if a.PlayingPlaylist != "" {
		t.Fatal("删除当前播放项后应退出播放列表模式")
	}
	a.PlayingPlaylist = view.DefaultPlaylistID
	c.clearPlaylist(view.DefaultPlaylistID)
	if len(a.Playlists[0].Items) != 0 || a.PlayingPlaylist != "" {
		t.Fatalf("清空后 条数=%d 来源=%q", len(a.Playlists[0].Items), a.PlayingPlaylist)
	}
}
