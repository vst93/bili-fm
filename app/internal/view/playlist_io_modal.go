package view

import (
	"fmt"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// 播放列表导入 / 导出弹窗（Modal.Kind == "playlistio"）。
//
// 结构：
//
//	标题
//	[导出] [导入] 两个 tab（共用一块 Modal，保留各自状态）
//	导出：可勾选多个播放列表（全选 / 反选）→「导出所选」自动写入系统下载目录
//	导入：拖放区 + 选择文件（多选）→ 按文件预览列表数量 → 勾选要导入的列表
//	      （全选 / 反选）→「导入所选」追加为新列表
//
// 渲染与状态拆开：选择 / 反选逻辑在 playlist_io_state.go，文件与格式逻辑在
// internal/playlistio，控制器在 playlist_transfer.go。

const (
	playlistIOContentW = 392
	playlistIOListMaxH = 250
	playlistIORowGap   = 4
)

// iconPlaylistTransfer 是播放列表抽屉表头的导入 / 导出入口（上 / 下双箭头）。
var iconPlaylistTransfer = icon(`<path d="M5.2 2.2v9.2M5.2 11.4L3.2 9.4M5.2 11.4l2-2"/><path d="M10.8 13.8V4.6M10.8 4.6L8.8 6.6M10.8 4.6l2 2"/>`)

// modalPlaylistIO 画导入 / 导出弹窗内容。panel 用来挂整块弹窗的拖放监听：
// 文件拖到弹窗任意位置都可以导入（导入 tab 的拖放区另有高亮反馈）。
func (a *App) modalPlaylistIO(m *Modal, panel ui.Element, t Theme) {
	io := m.PlaylistIO
	if io == nil {
		io = &PlaylistIOModal{}
		m.PlaylistIO = io
	}
	io.Ensure()
	panel.OnFileDrop(func(files []string) {
		if a.Act.PlaylistImportFiles != nil && len(files) > 0 {
			a.Act.PlaylistImportFiles(files)
		}
	})
	panel.OnFileDragOver(func(over bool) {
		if io.DragOver != over {
			io.DragOver = over
			a.requestRebuild()
		}
	})

	winW, winH := float32(800), float32(600)
	if c := ui.Current(); c != nil {
		sz := c.Size().Get()
		winW, winH = sz.Width, sz.Height
	}
	listH := minF(playlistIOListMaxH, maxFloat32(winH-300, 80))
	contentW := minF(playlistIOContentW, maxFloat32(winW-96, 240))

	ui.Column().Style(style.Width(contentW), style.MaxWidth(style.Percent(100)), style.Gap(12)).Children(func() {
		a.playlistIOHeader(m, t)
		a.playlistIOTabs(io, t)
		if io.Tab == PlaylistIOTabImport {
			a.playlistIOImportTab(io, t, listH)
		} else {
			a.playlistIOExportTab(io, t, listH)
		}
	})
}

func (a *App) playlistIOHeader(m *Modal, t Theme) {
	title := m.Title
	if title == "" {
		title = "播放列表导入 / 导出"
	}
	ui.Row().Style(style.Width(style.Fill), style.Gap(10), style.Align(style.Center)).Children(func() {
		ui.Icon(iconPlaylistTransfer).Style(style.Width(22), style.Height(22), style.NoShrink(true), style.TextColor(t.text(style.Hex("#0369a1"))))
		ui.Text(title).Style(style.FontSize(16), style.FontWeight(600), style.SingleLine(true), style.Ellipsis("…"), style.Grow(1), style.MinWidth(0), style.TextColor(a.Theme.text(style.Hex("#1e293b"))))
	})
}

func (a *App) playlistIOTabs(io *PlaylistIOModal, t Theme) {
	ui.Row().Style(style.Width(style.Fill), style.Gap(6), style.Align(style.Center)).Role(tabListRole()).Label("导入导出切换").Children(func() {
		a.playlistIOTab(io, PlaylistIOTabExport, "导出", "导出", t)
		a.playlistIOTab(io, PlaylistIOTabImport, "导入", "导入", t)
	})
}

func (a *App) playlistIOTab(io *PlaylistIOModal, key, label, tab string, t Theme) {
	active := io.Tab == key
	b := ui.ButtonBase().Key("pio-tab-"+tab).Style(style.Height(32), style.Padding(0, 16), style.Radius(8), style.Align(style.Center), style.Justify(style.Center)).Label(label).Role(ui.RoleTab).Checked(active)
	bg := t.surface(style.Hex("#ffffff").Alpha(0.40), "#18263a", 0.70)
	border := t.GlassBorder
	ink := t.text(style.Hex("#475569"))
	hoverTab := false
	if active {
		bg = t.Blue.Alpha(0.18)
		border = t.Blue.Alpha(0.45)
		ink = t.Blue
	} else {
		hoverTab = true
	}
	b.Style(style.Background(bg), style.BorderWidth(1), style.BorderColor(border))
	if hoverTab {
		b.Style(style.Hover(style.Background(t.GlassHover), style.BorderColor(t.GlassBorderBright)))
	}
	b.Children(func() {
		ui.Text(label).Style(style.FontSize(13), style.FontWeight(600), style.TextColor(ink))
	})
	b.OnClick(func() {
		if io.Tab != key {
			io.Tab = key
			io.ExportError, io.ExportNote, io.ImportError = "", "", ""
		}
	})
}

func (a *App) playlistIOExportTab(io *PlaylistIOModal, t Theme, listH float32) {
	playlists := a.playlistsOrEmpty()
	a.playlistIOSummaryRow(
		fmt.Sprintf("已选择 %d / %d 个列表", io.ExportCount(playlists), len(playlists)),
		len(playlists) == 0,
		func() {
			io.ExportAll(playlists, true)
			io.ExportError, io.ExportNote = "", ""
		},
		func() {
			io.InvertExport(playlists)
			io.ExportError, io.ExportNote = "", ""
		},
		t,
	)

	ui.Box().Style(style.Width(style.Fill), style.MaxHeight(listH), style.BorderWidth(1), style.BorderColor(t.GlassBorder), style.Radius(10), style.Padding(4)).Children(func() {
		if len(playlists) == 0 {
			empty := "还没有播放列表，可以先到「导入」里导入，或关闭弹窗后新建列表。"
			ui.Text(empty).Style(style.FontSize(12), style.TextColor(t.Muted), style.Padding(14, 10), style.Wrap(true))
			return
		}
		ui.ScrollView().Key("scroll:pio-export").Style(style.Width(style.Fill), style.MaxHeight(listH-10)).Children(func() {
			ui.Column().Style(style.Width(style.Fill), style.Gap(playlistIORowGap)).Children(func() {
				for _, p := range playlists {
					p := p
					checked := io.ExportSel[p.ID]
					a.playlistIOCheckRow("exp-"+p.ID, p.Name, fmt.Sprintf("%d 条", len(p.Items)), checked, func() {
						io.Ensure()
						io.ExportSel[p.ID] = !io.ExportSel[p.ID]
						io.ExportError, io.ExportNote = "", ""
					})
				}
			})
		})
	})

	if io.ExportError != "" {
		ui.Text(io.ExportError).Style(style.FontSize(12), style.TextColor(t.text(style.Hex("#e11d48"))), style.Wrap(true))
	}
	if io.ExportNote != "" {
		ui.Text("已保存到："+io.ExportNote).Style(style.FontSize(12), style.TextColor(t.text(style.Hex("#047857"))), style.Wrap(true)).Selectable()
	}

	ui.Row().Style(style.Width(style.Fill), style.Justify(style.End), style.Gap(8), style.Align(style.Center)).Children(func() {
		a.playlistIOButton("export-close", "关闭", false, false, func() {
			if a.Act.CloseModal != nil {
				a.Act.CloseModal()
			}
		})
		a.playlistIOButton("export-do", "导出所选", true, io.ExportCount(playlists) == 0, func() {
			io.ImportError = ""
			if a.Act.PlaylistExportSelected != nil {
				a.Act.PlaylistExportSelected()
			}
		})
	})
}

func (a *App) playlistIOImportTab(io *PlaylistIOModal, t Theme, listH float32) {
	// 拖放 / 选择文件区。整块可点击，也接受文件拖入。
	over := io.DragOver
	drop := ui.ButtonBase().Key("pio-dropzone").Style(style.Width(style.Fill), style.MinHeight(72), style.Padding(10, 12), style.Radius(10), style.BorderWidth(1.5), style.BorderStyle(style.Dashed), style.Align(style.Center), style.Justify(style.Center), style.Gap(3)).Label("选择播放列表文件")
	fill := t.surface(style.Hex("#ffffff").Alpha(0.26), "#18263a", 0.55)
	edge := t.text(style.Hex("#94a3b8")).Alpha(0.55)
	if over {
		fill = t.Blue.Alpha(0.14)
		edge = t.Blue.Alpha(0.72)
		drop.Style(style.Background(fill), style.BorderColor(edge))
	} else {
		drop.Style(style.Background(fill), style.BorderColor(edge),
			style.Hover(style.Background(t.surface(style.Hex("#ffffff").Alpha(0.42), "#18263a", 0.72)), style.BorderColor(t.Blue.Alpha(0.45))))
	}
	drop.Children(func() {
		ui.Text("将播放列表文件拖到这里").Style(style.FontSize(13), style.FontWeight(600), style.TextColor(t.text(style.Hex("#334155"))))
		ui.Text("或点击选择文件（支持多选 .json）").Style(style.FontSize(11), style.TextColor(t.Muted))
	})
	drop.OnClick(func() {
		if a.Act.PlaylistChooseImport != nil {
			a.Act.PlaylistChooseImport()
		}
	})
	drop.OnFileDrop(func(files []string) {
		if a.Act.PlaylistImportFiles != nil && len(files) > 0 {
			a.Act.PlaylistImportFiles(files)
		}
	})
	drop.OnFileDragOver(func(on bool) {
		if io.DragOver != on {
			io.DragOver = on
			a.requestRebuild()
		}
	})

	total := io.ImportTotal()
	if len(io.ImportFiles) > 0 {
		a.playlistIOSummaryRow(
			fmt.Sprintf("%d 个文件 · %d 个列表（已选 %d）", len(io.ImportFiles), total, io.ImportCount()),
			total == 0,
			func() {
				io.ImportAll(true)
				io.ImportError = ""
			},
			func() {
				io.InvertImport()
				io.ImportError = ""
			},
			t,
		)
		a.playlistIOImportFilesList(io, t, listH)
	}
	if io.ImportError != "" {
		ui.Text(io.ImportError).Style(style.FontSize(12), style.TextColor(t.text(style.Hex("#e11d48"))), style.Wrap(true))
	}

	ui.Row().Style(style.Width(style.Fill), style.Justify(style.End), style.Gap(8), style.Align(style.Center)).Children(func() {
		if len(io.ImportFiles) > 0 {
			a.playlistIOSmallButton("pio-import-clear", "清空文件", false, t, func() {
				io.ImportFiles = nil
				io.ImportSel = map[string]bool{}
				io.ImportError = ""
				io.DragOver = false
			})
		}
		ui.Box().Style(style.Grow(1))
		a.playlistIOButton("import-close", "关闭", false, false, func() {
			if a.Act.CloseModal != nil {
				a.Act.CloseModal()
			}
		})
		a.playlistIOButton("import-do", "导入所选", true, io.ImportCount() == 0, func() {
			io.ExportError, io.ExportNote = "", ""
			if a.Act.PlaylistImportSelected != nil {
				a.Act.PlaylistImportSelected()
			}
		})
	})
}

func (a *App) playlistIOImportFilesList(io *PlaylistIOModal, t Theme, listH float32) {
	ui.Box().Style(style.Width(style.Fill), style.MaxHeight(listH), style.BorderWidth(1), style.BorderColor(t.GlassBorder), style.Radius(10), style.Padding(4)).Children(func() {
		ui.ScrollView().Key("scroll:pio-import").Style(style.Width(style.Fill), style.MaxHeight(listH-10)).Children(func() {
			ui.Column().Style(style.Width(style.Fill), style.Gap(playlistIORowGap)).Children(func() {
				for fi, f := range io.ImportFiles {
					fi, f := fi, f
					// 文件头：文件名 + 列表数量，悬停提示完整路径。
					ui.Row().Style(style.Width(style.Fill), style.Gap(6), style.Align(style.Center), style.Padding(6, 8, 2, 8)).Children(func() {
						ui.Text(f.Name).Style(style.FontSize(12), style.FontWeight(600), style.SingleLine(true), style.Ellipsis("…"), style.Grow(1), style.MinWidth(0), style.TextColor(t.text(style.Hex("#334155")))).Tooltip(f.Path)
						if f.Error == "" {
							ui.Text(fmt.Sprintf("%d 个列表", len(f.Playlists))).Style(style.FontSize(11), style.TextColor(t.Muted), style.NoShrink(true))
						}
					})
					if f.Error != "" {
						ui.Text("无法导入："+f.Error).Style(style.FontSize(12), style.TextColor(t.text(style.Hex("#e11d48"))), style.Padding(0, 8, 6, 8), style.Wrap(true))
						continue
					}
					if len(f.Playlists) == 0 {
						ui.Text("文件里没有播放列表").Style(style.FontSize(12), style.TextColor(t.Muted), style.Padding(0, 8, 6, 8))
						continue
					}
					for li, p := range f.Playlists {
						li, p := li, p
						key := PlaylistImportKey(f.Path, li)
						checked := io.ImportSel[key]
						a.playlistIOCheckRow(fmt.Sprintf("imp-%d-%d", fi, li), p.Name, fmt.Sprintf("%d 条", len(p.Items)), checked, func() {
							io.Ensure()
							io.ImportSel[key] = !io.ImportSel[key]
							io.ImportError = ""
						})
					}
				}
			})
		})
	})
}

func (a *App) playlistIOSummaryRow(summary string, actionsOff bool, all, invert func(), t Theme) {
	ui.Row().Style(style.Width(style.Fill), style.Gap(6), style.Align(style.Center)).Children(func() {
		ui.Text(summary).Style(style.FontSize(12), style.TextColor(t.Muted), style.Grow(1), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("…"))
		a.playlistIOSmallButton("pio-select-all", "全选", actionsOff, t, all)
		a.playlistIOSmallButton("pio-select-invert", "反选", actionsOff, t, invert)
	})
}

// playlistIOCheckRow 是一行可点击的勾选条目（自绘 16px 勾选框 + 名称 + 次要
// 文案）。用 ButtonBase + RoleCheckBox 而不是框架 CheckboxBase：视图每帧
// 重建，直接用 App 上的 map 维护勾选状态更简单，也便于无头点击测试。
func (a *App) playlistIOCheckRow(key, title, meta string, checked bool, toggle func()) {
	t := a.Theme
	b := ui.ButtonBase().Key("pio-row-"+key).
		Style(style.Width(style.Fill), style.MinHeight(36), style.Padding(6, 8), style.Radius(7), style.Gap(8), style.Justify(style.Start)).
		Label(title).Role(ui.RoleCheckBox).Checked(checked)
	bg := t.surface(style.Hex("#ffffff").Alpha(0.18), "#18263a", 0.40)
	b.Style(style.Background(bg), style.Hover(style.Background(t.GlassHover)), style.Pressed(style.Background(t.GlassActive)))
	b.Children(func() {
		boxFill := style.Transparent
		boxEdge := t.text(style.Hex("#94a3b8")).Alpha(0.80)
		if checked {
			boxFill = t.Blue
			boxEdge = t.Blue
		}
		ui.Box().Style(style.Width(16), style.Height(16), style.NoShrink(true), style.Radius(4), style.Background(boxFill), style.BorderWidth(1), style.BorderColor(boxEdge), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
			if checked {
				ui.Icon(iconCheck).Style(style.Width(12), style.Height(12), style.TextColor(style.Hex("#ffffff")))
			}
		})
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(0)).Children(func() {
			ink := t.text(style.Hex("#1e293b"))
			if checked {
				ink = t.text(style.Hex("#0f172a"))
			}
			ui.Text(title).Style(style.FontSize(13), style.FontWeight(style.Weight(500)), style.SingleLine(true), style.Ellipsis("…"), style.TextColor(ink))
			if meta != "" {
				ui.Text(meta).Style(style.FontSize(11), style.TextColor(t.Muted), style.SingleLine(true))
			}
		})
	})
	b.OnClick(toggle)
}

func (a *App) playlistIOSmallButton(key, label string, off bool, t Theme, fn func()) {
	b := ui.ButtonBase().Key(key).Style(style.Height(26), style.Padding(0, 9), style.Radius(6), style.Align(style.Center), style.Justify(style.Center)).Label(label)
	b.Disabled(off)
	bg := t.surface(style.Hex("#ffffff").Alpha(0.34), "#18263a", 0.60)
	b.Style(style.Background(bg), style.BorderWidth(1), style.BorderColor(t.GlassBorder),
		style.Hover(style.Background(t.GlassHover), style.BorderColor(t.GlassBorderBright)))
	ink := t.text(style.Hex("#475569"))
	b.Children(func() {
		ui.Text(label).Style(style.FontSize(12), style.TextColor(ink))
	})
	b.OnClick(fn)
}

func (a *App) playlistIOButton(key, label string, primary, off bool, fn func()) {
	b := ui.ButtonBase().Key("pio-btn-"+key).Style(style.MinWidth(78), style.Height(34), style.Padding(0, 18), style.Radius(10), style.Align(style.Center), style.Justify(style.Center)).Label(label)
	b.Disabled(off)
	b.Group()
	if primary {
		fromRest, toRest := dialogPrimaryStops(false)
		fromHover, toHover := dialogPrimaryStops(true)
		b.Style(ui.GradientFill(ui.LinearGradient{From: fromRest, To: toRest, Angle: 135}), style.BorderWidth(1), style.BorderColor(style.Hex("#0ea5e9").Alpha(0.40)),
			style.Shadow(style.BoxShadow{X: 0, Y: 4, Blur: 12, Spread: 0, Color: style.Hex("#0ea5e9").Alpha(0.22)}),
			style.Hover(ui.GradientFill(ui.LinearGradient{From: fromHover, To: toHover, Angle: 135}),
				style.Shadow(style.BoxShadow{X: 0, Y: 6, Blur: 18, Spread: 0, Color: style.Hex("#0ea5e9").Alpha(0.30)})))
	} else {
		st := dialogSecondaryStyleFor(false)
		hov := dialogSecondaryStyleFor(true)
		baseFill, baseBorder, hoverFill, hoverBorder := st.Fill, st.Border, hov.Fill, hov.Border
		if a.Theme.Mode == "dark" {
			baseFill, baseBorder = a.Theme.Glass, a.Theme.GlassBorder
			hoverFill, hoverBorder = a.Theme.GlassHover, a.Theme.GlassBorderBright
		}
		b.Style(style.Background(baseFill), style.BorderWidth(1), style.BorderColor(baseBorder),
			style.Shadow(style.BoxShadow{X: 0, Y: 1, Blur: 1, Spread: 0, Color: style.Hex("#ffffff").Alpha(0.55), Inset: true}),
			style.Hover(style.Background(hoverFill), style.BorderColor(hoverBorder)))
	}
	pressPose(b)
	secInk := dialogSecondaryStyleFor(false).Ink
	secHoverInk := dialogSecondaryStyleFor(true).Ink
	b.Children(func() {
		ink := style.Hex("#ffffff")
		if !primary {
			ink = a.Theme.text(secInk)
		}
		txt := ui.Text(label).Style(style.FontSize(13), style.FontWeight(500), style.TextColor(ink))
		if !primary {
			txt.Style(style.GroupHover(style.TextColor(a.Theme.text(secHoverInk))))
		}
	})
	b.OnClick(fn)
}
