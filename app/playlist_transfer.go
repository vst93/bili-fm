package main

import (
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo"

	"github.com/vst93/bili-fm/app/internal/playlistio"
	"github.com/vst93/bili-fm/app/internal/view"
)

// 播放列表导入 / 导出的控制器动作（文件对话框、读写、弹窗状态更新）。
// 纯格式 / 文件系统逻辑在 internal/playlistio；界面渲染在 view/playlist_io_modal.go。

// 测试可替换的注入点：解析下载目录与获取当前时间。
var (
	resolvePlaylistDownloadsDir = playlistio.ResolveDownloadsDir
	playlistTransferNow         = time.Now
)

// openPlaylistIO 打开导入 / 导出弹窗（默认导出 tab，并默认勾选全部列表）。
func (c *controller) openPlaylistIO() {
	c.ensurePlaylists()
	a := c.app
	sel := make(map[string]bool, len(a.Playlists))
	for _, p := range a.Playlists {
		sel[p.ID] = true
	}
	a.Modal = &view.Modal{
		Kind:  "playlistio",
		Type:  "info",
		Title: "播放列表导入 / 导出",
		PlaylistIO: &view.PlaylistIOModal{
			Tab:       view.PlaylistIOTabExport,
			ExportSel: sel,
			ImportSel: map[string]bool{},
		},
	}
	a.Update(func() {})
}

// currentPlaylistIO 返回当前打开的导入导出弹窗状态；没开着返回 nil。
func (c *controller) currentPlaylistIO() *view.PlaylistIOModal {
	a := c.app
	if a == nil || a.Modal == nil || a.Modal.Kind != "playlistio" || a.Modal.PlaylistIO == nil {
		return nil
	}
	a.Modal.PlaylistIO.Ensure()
	return a.Modal.PlaylistIO
}

// playlistExportSelected 把弹窗里勾选的列表导出成一个 JSON 文件，自动保存到
// 系统默认下载目录（不弹保存对话框）；成功路径写回弹窗显示。
func (c *controller) playlistExportSelected() {
	a := c.app
	io := c.currentPlaylistIO()
	if io == nil {
		return
	}
	selected := make([]view.Playlist, 0, len(a.Playlists))
	for _, p := range a.Playlists {
		if io.ExportSel[p.ID] {
			selected = append(selected, p)
		}
	}
	if len(selected) == 0 {
		io.ExportError = "请至少选择一个播放列表"
		io.ExportNote = ""
		a.Update(func() {})
		return
	}
	dir, err := resolvePlaylistDownloadsDir()
	if err != nil {
		io.ExportError = err.Error()
		io.ExportNote = ""
		a.Update(func() {})
		a.NotifyType("error", "导出失败："+err.Error())
		return
	}
	now := playlistTransferNow()
	doc := playlistio.NewDocument(playlistsToIO(selected), now)
	path, err := playlistio.WriteDocument(dir, doc, now)
	if err != nil {
		io.ExportError = err.Error()
		io.ExportNote = ""
		a.Update(func() {})
		a.NotifyType("error", "导出失败："+err.Error())
		return
	}
	io.ExportError = ""
	io.ExportNote = path
	a.Update(func() {})
	a.NotifyType("success", fmt.Sprintf("已导出 %d 个播放列表到 %s", len(selected), filepath.Base(path)))
}

// playlistChooseImport 弹出系统文件选择器（可多选 .json），选完进入导入预览。
func (c *controller) playlistChooseImport() {
	a := c.app
	if c.currentPlaylistIO() == nil {
		return
	}
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent:      a.Win,
			Title:       "选择播放列表文件",
			ButtonLabel: "选择",
			Filters: []mygo.FileFilter{{
				Name:       "播放列表文件",
				Extensions: []string{"json"},
			}},
			Multiple: true,
		})
		a.Update(func() {
			if c.currentPlaylistIO() == nil {
				return
			}
			if err != nil {
				io := c.currentPlaylistIO()
				io.ImportError = "无法打开文件选择器：" + err.Error()
				return
			}
			if len(paths) == 0 {
				return
			}
			c.playlistImportPaths(paths)
		})
	}()
}

// playlistImportPaths 读取 / 解析拖入或选择的文件，填充导入预览（按文件分组，
// 每个文件展示列表数量与每条列表名称 / 条数），默认全部勾选。坏文件保留为一条
// 带错误信息的条目，不影响其他文件导入。
func (c *controller) playlistImportPaths(paths []string) {
	a := c.app
	io := c.currentPlaylistIO()
	if io == nil {
		return
	}
	io.Tab = view.PlaylistIOTabImport
	io.ImportError = ""
	io.DragOver = false
	for _, raw := range paths {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			continue
		}
		path := filepath.Clean(raw)
		entry := view.PlaylistImportFile{Path: path, Name: filepath.Base(path)}
		lists, err := playlistio.ReadFile(path)
		if err != nil {
			entry.Error = err.Error()
		} else {
			normalized := playlistio.NormalizePlaylists(lists)
			converted := make([]view.Playlist, 0, len(normalized))
			for _, l := range normalized {
				converted = append(converted, playlistFromIO(l))
			}
			entry.Playlists = converted
		}
		replaced := false
		for i := range io.ImportFiles {
			if sameInputPath(io.ImportFiles[i].Path, path) {
				for j := range io.ImportFiles[i].Playlists {
					delete(io.ImportSel, view.PlaylistImportKey(io.ImportFiles[i].Path, j))
				}
				io.ImportFiles[i] = entry
				replaced = true
				break
			}
		}
		if !replaced {
			io.ImportFiles = append(io.ImportFiles, entry)
		}
		if entry.Error == "" {
			for j := range entry.Playlists {
				io.ImportSel[view.PlaylistImportKey(entry.Path, j)] = true
			}
		}
	}
	a.Update(func() {})
}

// playlistImportSelected 把导入预览里勾选的列表追加为新播放列表。同名列表
// 自动加「(导入)」/「(导入 N)」后缀，ID 重新生成，不覆盖现有列表。成功后关闭
// 弹窗并把抽屉选中项切到第一条导入的列表。
func (c *controller) playlistImportSelected() {
	c.ensurePlaylists()
	a := c.app
	io := c.currentPlaylistIO()
	if io == nil {
		return
	}
	var chosen []view.Playlist
	for _, f := range io.ImportFiles {
		for i, p := range f.Playlists {
			if io.ImportSel[view.PlaylistImportKey(f.Path, i)] {
				chosen = append(chosen, p)
			}
		}
	}
	if len(chosen) == 0 {
		io.ImportError = "请至少勾选一个要导入的列表"
		a.Update(func() {})
		return
	}
	remaining := view.MaxPlaylists - len(a.Playlists)
	if remaining <= 0 {
		io.ImportError = fmt.Sprintf("播放列表数量已达上限（%d 个）", view.MaxPlaylists)
		a.Update(func() {})
		return
	}
	if len(chosen) > remaining {
		io.ImportError = fmt.Sprintf("最多还能导入 %d 个列表（上限 %d 个）", remaining, view.MaxPlaylists)
		a.Update(func() {})
		return
	}
	firstID := ""
	for _, src := range chosen {
		name := uniquePlaylistName(a.Playlists, src.Name)
		id := view.NextPlaylistID(a.Playlists)
		a.Playlists = append(a.Playlists, view.Playlist{
			ID:    id,
			Name:  name,
			Items: clonePlayItems(src.Items),
		})
		if firstID == "" {
			firstID = id
		}
	}
	if firstID != "" {
		a.PlaylistTab = firstID
	}
	c.savePlaylists()
	a.Modal = nil
	a.NotifyType("success", fmt.Sprintf("已导入 %d 个播放列表", len(chosen)))
	a.Update(func() {})
}
