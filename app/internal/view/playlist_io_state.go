package view

import "strconv"

// 播放列表导入导出的弹窗状态（纯数据 + 选择/反选逻辑，渲染见
// playlist_io_modal.go）。放在 view 里是因为 Modal 的每帧渲染直接读它；
// 真正的文件读写在根包 playlist_transfer.go 与 internal/playlistio。
const (
	PlaylistIOTabExport = "export"
	PlaylistIOTabImport = "import"
)

// PlaylistImportFile 是导入预览里的一份文件：解析成功时 Playlists 是文件里
// 的列表，失败时 Error 非空（仍展示在列表里，让用户知道哪个文件有问题）。
type PlaylistImportFile struct {
	Path      string
	Name      string
	Error     string
	Playlists []Playlist
}

// PlaylistIOModal 是 Modal.Kind == "playlistio" 时的状态。
type PlaylistIOModal struct {
	Tab string
	// ExportSel 按播放列表 ID 勾选导出项。
	ExportSel map[string]bool
	// ExportNote / ExportError 是最近一次导出的结果（显示保存到的路径或错误）。
	ExportNote  string
	ExportError string
	// ImportFiles 是已经选择 / 拖入的文件预览（按添加顺序）。
	ImportFiles []PlaylistImportFile
	// ImportSel 按 PlaylistImportKey(path, idx) 勾选导入项。
	ImportSel map[string]bool
	// ImportError 是最近一次导入动作的错误（或没有选中项）。
	ImportError string
	// DragOver 是文件正拖在弹窗上（只用于高亮拖放区）。
	DragOver bool
}

// PlaylistImportKey 是导入项的选择 key（路径 + 文件内列表下标）。用路径而不是
// 仅下标，避免追加 / 清空文件后旧选择串到别的文件上。
func PlaylistImportKey(path string, idx int) string {
	return path + "\x00" + strconv.Itoa(idx)
}

// Ensure 补齐零值，方便测试直接手搭结构体。
func (io *PlaylistIOModal) Ensure() {
	if io.Tab == "" {
		io.Tab = PlaylistIOTabExport
	}
	if io.ExportSel == nil {
		io.ExportSel = map[string]bool{}
	}
	if io.ImportSel == nil {
		io.ImportSel = map[string]bool{}
	}
}

// ExportAll 把导出列表全部勾选 / 取消。
func (io *PlaylistIOModal) ExportAll(playlists []Playlist, on bool) {
	io.Ensure()
	for _, p := range playlists {
		io.ExportSel[p.ID] = on
	}
}

// InvertExport 反选导出列表。
func (io *PlaylistIOModal) InvertExport(playlists []Playlist) {
	io.Ensure()
	for _, p := range playlists {
		io.ExportSel[p.ID] = !io.ExportSel[p.ID]
	}
}

// ExportCount 返回当前勾选的导出列表数（只数仍存在的列表）。
func (io *PlaylistIOModal) ExportCount(playlists []Playlist) int {
	io.Ensure()
	n := 0
	for _, p := range playlists {
		if io.ExportSel[p.ID] {
			n++
		}
	}
	return n
}

// ImportAll 把所有文件里的所有列表勾选 / 取消。
func (io *PlaylistIOModal) ImportAll(on bool) {
	io.Ensure()
	for _, f := range io.ImportFiles {
		for i := range f.Playlists {
			io.ImportSel[PlaylistImportKey(f.Path, i)] = on
		}
	}
}

// InvertImport 反选所有导入列表。
func (io *PlaylistIOModal) InvertImport() {
	io.Ensure()
	for _, f := range io.ImportFiles {
		for i := range f.Playlists {
			k := PlaylistImportKey(f.Path, i)
			io.ImportSel[k] = !io.ImportSel[k]
		}
	}
}

// ImportCount 返回当前勾选的导入列表数。
func (io *PlaylistIOModal) ImportCount() int {
	io.Ensure()
	n := 0
	for _, f := range io.ImportFiles {
		for i := range f.Playlists {
			if io.ImportSel[PlaylistImportKey(f.Path, i)] {
				n++
			}
		}
	}
	return n
}

// ImportTotal 返回所有文件里的列表总数。
func (io *PlaylistIOModal) ImportTotal() int {
	n := 0
	for _, f := range io.ImportFiles {
		n += len(f.Playlists)
	}
	return n
}
