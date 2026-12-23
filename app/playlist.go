package main

import (
	"encoding/json"
	"fmt"
	"math/rand"
	"strconv"
	"strings"
	"sync"

	"github.com/vst93/bili-fm/app/internal/bilibili"
	"github.com/vst93/bili-fm/app/internal/view"
)

// 播放列表（统一为可自定义的多个列表）。
//
// 旧的「我的列表 / 合集列表」两个固定来源在 loadPlaylists 里迁移成普通列表：
// 旧我的列表 -> ID=default 的「默认列表」，旧合集列表非空时 -> 独立的
// 「合集列表」。之后所有列表平权：抽屉里用列表切换器查看/重命名/删除，
// 添加时加入「当前添加目标」（最后一次选择即下一次默认）。
const (
	kvPlaylists         = "playlists"
	kvPlaylistAddTarget = "playlistAddTarget"
	kvPlaylistSelected  = "playlistSelected"
	kvPlayMode          = "playlistPlayMode"
	kvPlayingPlaylistID = "playingPlaylistID"
	kvPlayingIndex      = "playingPlaylistIndex"

	// 旧版键名：仅用于从当前原生版 / 旧版迁移读取。
	kvUserPlaylist   = "userPlaylist"
	kvSeriesPlaylist = "seriesPlaylist"
	kvPlayingList    = "playingPlaylistType"
)

// loadPlaylists 启动时读回播放列表与播放模式。
func (c *controller) loadPlaylists() {
	a := c.app
	loadedNew := false
	if raw := c.kv.String(kvPlaylists); raw != "" {
		var ps []view.Playlist
		if err := json.Unmarshal([]byte(raw), &ps); err == nil && len(ps) > 0 {
			a.Playlists = ps
			loadedNew = true
		}
	}
	if !loadedNew {
		// 从旧的「我的列表 / 合集列表」迁移：旧数据保留在旧键里不删除。
		def := view.Playlist{ID: view.DefaultPlaylistID, Name: view.DefaultPlaylistFallback}
		if raw := c.kv.String(kvUserPlaylist); raw != "" {
			_ = json.Unmarshal([]byte(raw), &def.Items)
		}
		a.Playlists = []view.Playlist{def}
		var series []view.PlayItem
		if raw := c.kv.String(kvSeriesPlaylist); raw != "" {
			_ = json.Unmarshal([]byte(raw), &series)
		}
		if len(series) > 0 {
			a.Playlists = append(a.Playlists, view.Playlist{
				ID: view.LegacySeriesPlaylistID, Name: "合集列表", Items: series,
			})
		}
	}
	c.ensurePlaylists()
	if m := c.kv.String(kvPlayMode); m == view.PlayModeSingle || m == view.PlayModeShuffle {
		a.PlayMode = m
	}
	// 选中列表 / 添加目标：新键优先，无效回退到第一个列表。
	a.PlaylistTab = c.kv.String(kvPlaylistSelected)
	if a.PlaylistByID(a.PlaylistTab) == nil {
		a.PlaylistTab = a.Playlists[0].ID
	}
	a.PlaylistAddTarget = c.kv.String(kvPlaylistAddTarget)
	if a.PlaylistByID(a.PlaylistAddTarget) == nil {
		a.PlaylistAddTarget = a.Playlists[0].ID
	}
	// 正在播放的列表：新键优先，否则映射旧的 user / series。
	src := c.kv.String(kvPlayingPlaylistID)
	if src == "" {
		switch c.kv.String(kvPlayingList) {
		case "user":
			src = view.DefaultPlaylistID
		case "series":
			src = view.LegacySeriesPlaylistID
		}
	}
	a.PlayingPlaylist = ""
	if src != "" {
		if p := a.PlaylistByID(src); p != nil {
			a.PlayingPlaylist = src
			a.PlaylistTab = src
			if idx, err := strconv.Atoi(c.kv.String(kvPlayingIndex)); err == nil && idx >= 0 && idx < len(p.Items) {
				a.Index = idx
			}
		}
	}
}

// ensurePlaylists 保证至少有一个列表，并把无效的选中 / 添加目标修正到第一个。
func (c *controller) ensurePlaylists() {
	a := c.app
	if len(a.Playlists) == 0 {
		a.Playlists = []view.Playlist{{ID: view.DefaultPlaylistID, Name: view.DefaultPlaylistFallback}}
	}
	if a.PlaylistByID(a.PlaylistTab) == nil {
		a.PlaylistTab = a.Playlists[0].ID
	}
	if a.PlaylistByID(a.PlaylistAddTarget) == nil {
		a.PlaylistAddTarget = a.Playlists[0].ID
	}
}

// savePlaylists 把播放列表、添加目标、抽屉选中项、播放模式与正在播放来源写盘。
func (c *controller) savePlaylists() {
	a := c.app
	if b, err := json.Marshal(a.Playlists); err == nil {
		_ = c.kv.SetString(kvPlaylists, string(b))
	}
	_ = c.kv.SetString(kvPlaylistAddTarget, a.PlaylistAddTarget)
	_ = c.kv.SetString(kvPlaylistSelected, a.PlaylistTab)
	_ = c.kv.SetString(kvPlayMode, a.PlayMode)
	_ = c.kv.SetString(kvPlayingPlaylistID, a.PlayingPlaylist)
	_ = c.kv.SetString(kvPlayingIndex, strconv.Itoa(a.Index))
}

// playlistOf 返回某个列表 ID 的记录。
func (c *controller) playlistOf(list string) []view.PlayItem {
	if p := c.app.PlaylistByID(list); p != nil {
		return p.Items
	}
	return nil
}

// playPlaylist 播放某个列表里的第 index 条：把整个列表作为播放队列。
// keepDrawer 表示播完保持播放列表抽屉打开（用户从抽屉里点某一行时）。
func (c *controller) playPlaylist(list string, index int, keepDrawer bool) {
	a := c.app
	p := a.PlaylistByID(list)
	if p == nil || index < 0 || index >= len(p.Items) {
		return
	}
	items := p.Items
	queue := make([]view.Track, 0, len(items))
	for _, it := range items {
		queue = append(queue, trackFromPlayItem(it))
	}
	// 从播放列表开始播放时退出「顺着听」：两种互斥的队列来源。
	a.RadioOn = false
	a.RadioLoading = false
	c.radioReqID++
	c.radioWantNext = false
	c.radioSeen = nil
	a.Queue = queue
	a.Index = index
	a.PlayingPlaylist = p.ID
	a.PlaylistTab = p.ID
	if keepDrawer {
		it := items[index]
		a.BrowseInfo = browseInfoFromPlayItem(it)
	}
	runStartPlayback(c)
	if keepDrawer {
		// startCurrent 会把抽屉关掉；从抽屉点进来的要让它保持打开。
		a.Drawer = view.DrawerPlaylist
	}
	if a.Win != nil {
		a.Update(func() {})
	}
}

// trackFromPlayItem 把播放列表记录转成播放队列条目。
func trackFromPlayItem(it view.PlayItem) view.Track {
	return view.Track{
		Aid: it.Aid, Bvid: it.Bvid, Cid: it.Cid,
		Title: it.Title, Cover: it.Pic, Part: it.Part,
	}
}

// browseInfoFromPlayItem 把播放列表记录转成「浏览中」的信息。
func browseInfoFromPlayItem(it view.PlayItem) *view.Info {
	return &view.Info{
		Bvid: it.Bvid, Aid: it.Aid, Cid: it.Cid,
		Title: it.Title, Pic: it.Pic,
	}
}

// notifyAdded 弹「已添加到《X》」提示条：单条给「更改」（移至其他列表），
// 批量给「去播放」（从第一条新加的开始播）。
func (c *controller) notifyAdded(listID, listName, itemID string, n, firstIndex int) {
	a := c.app
	if n <= 0 {
		return
	}
	msg := fmt.Sprintf("已添加 %d 集到《%s》", n, listName)
	if n == 1 {
		msg = fmt.Sprintf("已添加到《%s》", listName)
		a.NotifyAction("success", msg, "更改", func() {
			a.OpenPlaylistPicker(view.PickerModeMove, listID, itemID)
			a.Update(func() {})
		})
		return
	}
	a.NotifyAction("success", msg, "去播放", func() {
		c.playPlaylist(listID, firstIndex, false)
	})
}

// addToPlaylist 把一集加入「当前添加目标」（同一列表内按 cid 去重）。
func (c *controller) addToPlaylist(part view.Part) {
	c.ensurePlaylists()
	a := c.app
	bi := a.Browse()
	if bi == nil || part.Cid == 0 {
		return
	}
	target := a.AddTargetPlaylist()
	if target == nil {
		return
	}
	listID, listName := target.ID, target.Name
	item := view.PlayItem{
		ID:         fmt.Sprintf("%s-%d", bi.Bvid, part.Cid),
		Bvid:       bi.Bvid,
		Aid:        bi.Aid,
		Cid:        part.Cid,
		Part:       part.Part,
		FirstFrame: part.FirstFrame,
		Title:      bi.Title,
		Pic:        bi.Pic,
	}
	existingID := ""
	for _, it := range target.Items {
		if it.Cid == part.Cid {
			existingID = it.ID
			break
		}
	}
	if existingID != "" {
		// 已在目标里：仍然允许「更改」把它移到别的列表（用已有记录的 ID，
		// 旧迁移数据的 ID 不一定是 bvid-cid 格式）。
		a.NotifyAction("info", fmt.Sprintf("已在《%s》中", listName), "更改", func() {
			a.OpenPlaylistPicker(view.PickerModeMove, listID, existingID)
			a.Update(func() {})
		})
		return
	}
	target.Items = append(target.Items, item)
	c.savePlaylists()
	c.notifyAdded(listID, listName, item.ID, 1, 0)
	a.Update(func() {})
}

// addAllToPlaylist 把当前视频的全部选集加入当前添加目标（去重）。
func (c *controller) addAllToPlaylist() {
	c.ensurePlaylists()
	a := c.app
	bi := a.Browse()
	if bi == nil || len(bi.Parts) == 0 {
		return
	}
	target := a.AddTargetPlaylist()
	if target == nil {
		return
	}
	listID, listName := target.ID, target.Name
	existing := map[int64]bool{}
	for _, it := range target.Items {
		existing[it.Cid] = true
	}
	firstIndex := len(target.Items)
	added := 0
	for _, p := range bi.Parts {
		if existing[p.Cid] {
			continue
		}
		existing[p.Cid] = true
		target.Items = append(target.Items, view.PlayItem{
			ID:         fmt.Sprintf("%s-%d", bi.Bvid, p.Cid),
			Bvid:       bi.Bvid,
			Aid:        bi.Aid,
			Cid:        p.Cid,
			Part:       p.Part,
			FirstFrame: p.FirstFrame,
			Title:      bi.Title,
			Pic:        bi.Pic,
		})
		added++
	}
	if added == 0 {
		a.Notify(fmt.Sprintf("所有选集已在《%s》中", listName))
		return
	}
	c.savePlaylists()
	c.notifyAdded(listID, listName, "", added, firstIndex)
	a.Update(func() {})
}

// deletePlaylistItem 从指定列表删一条。
func (c *controller) deletePlaylistItem(list, id string) {
	a := c.app
	p := a.PlaylistByID(list)
	if p == nil {
		return
	}
	idx := -1
	for i, it := range p.Items {
		if it.ID == id {
			idx = i
			break
		}
	}
	if idx < 0 {
		return
	}
	p.Items = append(p.Items[:idx:idx], p.Items[idx+1:]...)
	if a.PlayingPlaylist == list {
		if a.Index == idx {
			a.PlayingPlaylist = ""
		} else if a.Index > idx {
			a.Index--
		}
	}
	c.savePlaylists()
	a.Update(func() {})
}

// reorderIndex 复刻原版 handlePlaylistReorder 对 currentPlaylistIndex 的跟随
// （main:src/pages/index.tsx）：
//
//	if (prevIdx === from) return to;
//	if (from < prevIdx && to >= prevIdx) return prevIdx - 1;
//	if (from > prevIdx && to <= prevIdx) return prevIdx + 1;
//	return prevIdx;
func reorderIndex(cur, from, to int) int {
	switch {
	case cur == from:
		return to
	case from < cur && to >= cur:
		return cur - 1
	case from > cur && to <= cur:
		return cur + 1
	}
	return cur
}

// reorderPlaylist 把指定列表第 from 条移到 to。
func (c *controller) reorderPlaylist(list string, from, to int) {
	a := c.app
	p := a.PlaylistByID(list)
	if p == nil {
		return
	}
	n := len(p.Items)
	if from < 0 || from >= n || to < 0 || to >= n || from == to {
		return
	}
	it := p.Items[from]
	p.Items = append(p.Items[:from:from], p.Items[from+1:]...)
	rest := append(p.Items[:to:to], it)
	p.Items = append(rest, p.Items[to:]...)
	// 正在播的就是这个列表：当前下标跟着被拖的那条 / 被跨过的位置调整。
	if a.PlayingPlaylist == list {
		a.Index = reorderIndex(a.Index, from, to)
	}
	c.savePlaylists()
	a.Update(func() {})
}

// clearPlaylist 清空指定列表（保留列表本身）。
func (c *controller) clearPlaylist(list string) {
	a := c.app
	p := a.PlaylistByID(list)
	if p == nil {
		return
	}
	p.Items = nil
	if a.PlayingPlaylist == list {
		a.PlayingPlaylist = ""
	}
	c.savePlaylists()
	a.Update(func() {})
}

// cyclePlayMode 顺序 → 单曲循环 → 随机 → 顺序。
func (c *controller) cyclePlayMode() {
	a := c.app
	switch a.PlayMode {
	case view.PlayModeSequence:
		a.PlayMode = view.PlayModeSingle
	case view.PlayModeSingle:
		a.PlayMode = view.PlayModeShuffle
	default:
		a.PlayMode = view.PlayModeSequence
	}
	_ = c.kv.SetString(kvPlayMode, a.PlayMode)
	if c.media != nil {
		c.syncMediaTrack()
	}
	a.Update(func() {})
}

// selectPlaylist 切换抽屉当前查看的列表。
func (c *controller) selectPlaylist(list string) {
	a := c.app
	if a.PlaylistByID(list) == nil {
		return
	}
	a.PlaylistTab = list
	c.savePlaylists()
	a.Update(func() {})
}

// setPlaylistTarget 切换当前添加目标（最后一次选择成为下一次默认）。
func (c *controller) setPlaylistTarget(list string) {
	a := c.app
	if a.PlaylistByID(list) == nil {
		return
	}
	a.PlaylistAddTarget = list
	c.savePlaylists()
	a.Update(func() {})
}

// validatePlaylistName 校验并清理列表名；空 / 超长返回具体提示。
func validatePlaylistName(name string) (string, string) {
	clean := strings.TrimSpace(name)
	if clean == "" {
		return "", "请输入列表名称"
	}
	if len([]rune(clean)) > view.MaxPlaylistNameRunes {
		return "", fmt.Sprintf("列表名称最多 %d 个字符", view.MaxPlaylistNameRunes)
	}
	return clean, ""
}

// createPlaylist 新建空列表并把抽屉选中项 / 添加目标都切到它；返回新列表 ID。
func (c *controller) createPlaylist(name string) string {
	c.ensurePlaylists()
	a := c.app
	clean, problem := validatePlaylistName(name)
	if problem != "" {
		a.NotifyType("warning", problem)
		return ""
	}
	if len(a.Playlists) >= view.MaxPlaylists {
		a.NotifyType("warning", fmt.Sprintf("播放列表数量已达上限（%d 个）", view.MaxPlaylists))
		return ""
	}
	id := view.NextPlaylistID(a.Playlists)
	a.Playlists = append(a.Playlists, view.Playlist{ID: id, Name: clean})
	a.PlaylistTab = id
	a.PlaylistAddTarget = id
	c.savePlaylists()
	a.NotifyType("success", fmt.Sprintf("已创建播放列表《%s》", clean))
	a.Update(func() {})
	return id
}

// renamePlaylist 重命名指定列表。
func (c *controller) renamePlaylist(id, name string) {
	a := c.app
	p := a.PlaylistByID(id)
	if p == nil {
		return
	}
	clean, problem := validatePlaylistName(name)
	if problem != "" {
		a.NotifyType("warning", problem)
		return
	}
	if p.Name == clean {
		return
	}
	old := p.Name
	p.Name = clean
	c.savePlaylists()
	a.NotifyType("success", fmt.Sprintf("已将《%s》重命名为《%s》", old, clean))
	a.Update(func() {})
}

// deletePlaylist 删除指定列表（至少保留一个）。正在从它播放时退出播放列表
// 模式：当前这一条继续播，后续上一首/下一首不再跟这个列表走。
func (c *controller) deletePlaylist(id string) {
	c.ensurePlaylists()
	a := c.app
	if len(a.Playlists) <= 1 {
		a.NotifyType("warning", "至少保留一个播放列表")
		return
	}
	idx := -1
	for i := range a.Playlists {
		if a.Playlists[i].ID == id {
			idx = i
			break
		}
	}
	if idx < 0 {
		return
	}
	oldName := a.Playlists[idx].Name
	a.Playlists = append(a.Playlists[:idx:idx], a.Playlists[idx+1:]...)
	if a.PlayingPlaylist == id {
		a.PlayingPlaylist = ""
	}
	if a.PlaylistTab == id || a.PlaylistByID(a.PlaylistTab) == nil {
		a.PlaylistTab = a.Playlists[0].ID
	}
	if a.PlaylistAddTarget == id || a.PlaylistByID(a.PlaylistAddTarget) == nil {
		a.PlaylistAddTarget = a.Playlists[0].ID
	}
	c.savePlaylists()
	a.NotifyType("success", fmt.Sprintf("已删除播放列表《%s》", oldName))
	a.Update(func() {})
}

// movePlaylistItem 把某列表里的某条记录移到另一个列表（「更改」）。目标里
// 已有同一集时只从来源移除，不重复追加；该目标同时成为新的添加目标。
func (c *controller) movePlaylistItem(from, id, to string) {
	a := c.app
	if from == to {
		return
	}
	src := a.PlaylistByID(from)
	dst := a.PlaylistByID(to)
	if src == nil || dst == nil {
		return
	}
	idx := -1
	for i, it := range src.Items {
		if it.ID == id {
			idx = i
			break
		}
	}
	if idx < 0 {
		return
	}
	item := src.Items[idx]
	src.Items = append(src.Items[:idx:idx], src.Items[idx+1:]...)
	if a.PlayingPlaylist == from {
		if a.Index == idx {
			a.PlayingPlaylist = ""
		} else if a.Index > idx {
			a.Index--
		}
	}
	already := view.PlaylistHasCid(dst, item.Cid)
	if !already {
		dst.Items = append(dst.Items, item)
	}
	a.PlaylistAddTarget = to
	c.savePlaylists()
	if already {
		a.NotifyType("info", fmt.Sprintf("《%s》已有该选集", dst.Name))
	} else {
		a.NotifyType("success", fmt.Sprintf("已移至《%s》", dst.Name))
	}
	a.Update(func() {})
}

// seriesPlayAllBlocked 报告这次「全部添加」是否该被忽略：一次全量拉取在途时
// 连点忽略。
func seriesPlayAllBlocked(pending bool) bool { return pending }

// seriesPlayAll 把当前合集里的视频全部添加到当前添加目标（不再覆盖旧的
// 「合集列表」，也不自动起播；提示条里给「去播放」）。
//
// 合集的列表接口只给 bvid/aid，没有 cid，所以要逐个拉详情（GetCList）取第一
// 集 cid。分页 + 并发受控，失败的单条跳过并各弹一条 warning。
func (c *controller) seriesPlayAll() {
	c.ensurePlaylists()
	a := c.app
	if a.SeriesID == 0 {
		a.NotifyType("warning", "请先点击UP主头像或昵称，选择一个合集")
		return
	}
	if seriesPlayAllBlocked(a.SeriesPlayAllPending) {
		return
	}
	a.SeriesPlayAllPending = true
	a.Notify("正在加载合集...")
	a.Update(func() {})

	mid, seriesID := a.UpMid, a.SeriesID
	targetID := a.PlaylistAddTarget
	go func() {
		// 不管成败都要清 pending，否则失败时按钮会永远转圈。
		defer func() {
			a.Update(func() { a.SeriesPlayAllPending = false })
		}()
		// 1. 起点是合集抽屉里已经加载的那些视频，只从下一页往后翻。
		drawerList := a.ListFor(view.DrawerSeries)
		archives, seen, nextPage := seriesSeedArchives(drawerList)
		var fetched []bilibili.SeriesVideosResponse_Archive
		lastPage := nextPage - 1
		for page := nextPage; ; page++ {
			pageVideos, err := c.bl.GetSeriesVideos(int(mid), int(seriesID), page)
			if err != nil {
				a.NotifyType("error", actionFailText("加载合集", err))
				return
			}
			if len(pageVideos) == 0 {
				break
			}
			added := 0
			for _, ar := range pageVideos {
				if seen[ar.Bvid] {
					continue
				}
				seen[ar.Bvid] = true
				archives = append(archives, seriesArchive{bvid: ar.Bvid, pic: ar.Pic, title: ar.Title})
				fetched = append(fetched, ar)
				added++
			}
			lastPage = page
			if added == 0 {
				break
			}
		}
		if len(archives) == 0 {
			a.NotifyType("error", "合集里没有可播放的视频")
			return
		}
		// 2. 并发拉详情取第一集 cid（最多 6 个并发）。
		items := make([]view.PlayItem, len(archives))
		var wg sync.WaitGroup
		sem := make(chan struct{}, 6)
		for i := range archives {
			wg.Add(1)
			sem <- struct{}{}
			go func(i int) {
				defer wg.Done()
				defer func() { <-sem }()
				ar := archives[i]
				vi := c.bl.GetCList(ar.bvid)
				if len(vi.Pages) == 0 {
					a.NotifyType("warning", seriesSkipMessage(ar.title, ar.bvid))
					return
				}
				p := vi.Pages[0]
				items[i] = view.PlayItem{
					ID:         fmt.Sprintf("%s-%d", vi.Bvid, p.Cid),
					Bvid:       vi.Bvid,
					Aid:        int64(vi.Aid),
					Cid:        int64(p.Cid),
					Part:       firstNonEmptyStr(p.Part, ar.title),
					FirstFrame: firstNonEmptyStr(p.FirstFrame, ar.pic),
					Title:      firstNonEmptyStr(vi.Title, ar.title),
					Pic:        firstNonEmptyStr(vi.Pic, ar.pic),
				}
			}(i)
		}
		wg.Wait()
		out := make([]view.PlayItem, 0, len(items))
		for _, it := range items {
			if it.Cid != 0 {
				out = append(out, it)
			}
		}
		if len(out) == 0 {
			a.NotifyType("error", "合集中的视频暂时都无法播放")
			return
		}
		a.Update(func() {
			// 把这次补拉的分页并进合集抽屉（同旧行为）。
			if len(fetched) > 0 {
				cards := make([]view.Card, 0, len(fetched))
				for _, ar := range fetched {
					cards = append(cards, seriesCard(ar, a.UpName))
				}
				setCards(drawerList, cards, false)
			}
			if lastPage > drawerList.Page {
				drawerList.Page = lastPage
			}
			drawerList.HasMore = false
			drawerList.LoadErr = false

			// 拉取期间目标可能被删 / 被切换；优先落到发起时选中的列表。
			c.ensurePlaylists()
			target := a.PlaylistByID(targetID)
			if target == nil {
				target = a.AddTargetPlaylist()
			}
			if target == nil {
				return
			}
			listID, listName := target.ID, target.Name
			existing := map[int64]bool{}
			for _, it := range target.Items {
				existing[it.Cid] = true
			}
			firstIndex := len(target.Items)
			added := 0
			for _, it := range out {
				if existing[it.Cid] {
					continue
				}
				existing[it.Cid] = true
				target.Items = append(target.Items, it)
				added++
			}
			if added == 0 {
				a.Notify(fmt.Sprintf("所选选集已在《%s》中", listName))
				return
			}
			c.savePlaylists()
			a.NotifyAction("success", fmt.Sprintf("已添加 %d 集到《%s》", added, listName), "去播放", func() {
				c.playPlaylist(listID, firstIndex, false)
			})
		})
	}()
}

// seriesArchive 是「全部添加」拼条目时用的一条合集视频：列表接口只给
// bvid / 封面 / 标题，cid 要逐条拉详情（GetCList）取第一集。
type seriesArchive struct {
	bvid  string
	pic   string
	title string
}

// seriesSeedArchives 决定「全部添加」从哪儿起步：用合集抽屉当前已加载的
// 卡片作为种子，只从下一页往后翻页，不重拉第 1 页。
func seriesSeedArchives(list *view.List) ([]seriesArchive, map[string]bool, int) {
	if list == nil || list.Page <= 0 || list.Dropped || len(list.Cards) == 0 {
		return nil, map[string]bool{}, 1
	}
	archives := make([]seriesArchive, 0, len(list.Cards))
	seen := make(map[string]bool, len(list.Cards))
	for _, cd := range list.Cards {
		if cd.Bvid == "" || seen[cd.Bvid] {
			continue
		}
		seen[cd.Bvid] = true
		archives = append(archives, seriesArchive{bvid: cd.Bvid, pic: cd.Cover, title: cd.Title})
	}
	if len(archives) == 0 {
		return nil, map[string]bool{}, 1
	}
	return archives, seen, list.Page + 1
}

// seriesSkipMessage 是「合集全部添加」里单条拉详情失败时的 warning 文案。
func seriesSkipMessage(title, bvid string) string {
	return "视频 " + firstNonEmptyStr(title, bvid) + " 加载失败，已跳过"
}

func firstNonEmptyStr(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

// randomOtherIndex 返回一个不同于 current 的随机下标。
func randomOtherIndex(n, current int) int {
	if n <= 1 {
		return 0
	}
	next := rand.Intn(n)
	for next == current {
		next = rand.Intn(n)
	}
	return next
}
