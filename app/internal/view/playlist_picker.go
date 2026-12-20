package view

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// 播放列表选择器（统一取代原来的两个写死 tab / 固定添加目标）。
//
// 三种用途共用同一块面板，靠 PlaylistPickerMode 区分点击某一行之后干什么：
//
//	select  抽屉表头的列表切换器：切换当前查看的列表，并可新建 / 重命名 / 删除
//	target  「添加到：X」芯片：切换当前添加目标（下一次添加默认用它）
//	move    添加后提示条里的「更改」：把刚加的那条移到另一个列表
//
// 面板本身是玻璃浮层，行高 34、圆角 7，沿用合作 UP 主下拉的条目三态；
// 列表区独立滚动，列表多时不会把面板顶出窗口。
const (
	playlistPickerWidth   = 260
	playlistPickerPad     = 4
	playlistPickerRadius  = 10
	playlistPickerMaxH    = 320
	playlistPickerItemH   = 34
	playlistPickerItemPad = 8
	playlistPickerGap     = 4
)

// OpenPlaylistPicker 打开选择器并清掉上一次的输入 / 确认暂态。
func (a *App) OpenPlaylistPicker(mode, from, item string) {
	a.PlaylistPickerMode = mode
	a.PlaylistPickerFrom = from
	a.PlaylistPickerItem = item
	a.PlaylistPickerInputMode = ""
	a.PlaylistPickerRenameID = ""
	a.PlaylistPickerConfirm = ""
	a.PlaylistPickerInput = ""
	if a.playlistNameSig == nil {
		a.playlistNameSig = ui.NewSignal("")
	} else {
		a.playlistNameSig.Set("")
	}
	a.PlaylistPickerOpen = true
}

// closePlaylistPicker 关闭选择器并清掉输入 / 确认暂态。
func (a *App) closePlaylistPicker() {
	a.PlaylistPickerOpen = false
	a.PlaylistPickerInputMode = ""
	a.PlaylistPickerRenameID = ""
	a.PlaylistPickerConfirm = ""
}

// playlistPicker 把选择器挂在 anchor 下方（PopoverBase 负责点外部 / Esc 关与焦点归还）。
func (a *App) playlistPicker(anchor ui.Element) {
	if !anchor.Valid() {
		return
	}
	bb := app10().boolBridge("playlist-picker", &a.PlaylistPickerOpen)
	ui.PopoverBase(anchor, bb.sync(&a.PlaylistPickerOpen), func(panel ui.Element) {
		a.playlistPickerPanel(panel)
	}, ui.Placement{Side: ui.SideBottom, Align: style.Start, Offset: playlistPickerGap})
}

func (a *App) playlistPickerPanel(panel ui.Element) {
	t := a.Theme
	winH := float32(600)
	if c := ui.Current(); c != nil {
		winH = c.Size().Get().Height
	}
	maxH := minF(playlistPickerMaxH, maxFloat32(winH-80, 160))
	title := "播放列表"
	switch a.PlaylistPickerMode {
	case PickerModeTarget:
		title = "添加到"
	case PickerModeMove:
		title = "移至其他列表"
	}
	panel.Style(style.Width(minF(playlistPickerWidth, windowWidth()-24)), style.Padding(playlistPickerPad), style.Radius(playlistPickerRadius), style.MaxHeight(maxH)).
		Material(blurLayer(glass.Blur{Radius: glassBlurSigma})).Style(style.BorderWidth(1), style.BorderColor(t.GlassBorder)).
		Draw(func(p *ui.Painter, r ui.Rect) {
			paintGlassPanelFill(p, r, playlistPickerRadius, t.surface(t.Glass, "#18263a", 0.94))
			paintBakedSheen(p, r, playlistPickerRadius, t.glassSheen())
		}).Style(style.Shadow(style.BoxShadow{X: 0, Y: 1, Blur: 1, Spread: 0, Color: t.Highlight, Inset: true}), style.Shadow(style.BoxShadow{X: 0, Y: -1, Blur: 1, Spread: 0, Color: style.Hex("#0f172a").Alpha(0.04), Inset: true}), style.Shadow(style.BoxShadow{X: 0, Y: 8, Blur: 24, Spread: 0, Color: style.Hex("#0f172a").Alpha(0.07)}), style.Shadow(style.BoxShadow{X: 0, Y: 1, Blur: 4, Spread: 0, Color: style.Hex("#0f172a").Alpha(0.03)}))

	panel.Children(func() {
		ui.Column().Style(style.Width(style.Fill), style.Gap(2)).Children(func() {
			// 标题只占一行，不参与滚动。
			ui.Text(title).Style(style.FontSize(12), style.FontWeight(600), style.SingleLine(true), style.TextColor(t.Muted), style.Padding(4, 8, 4, 8))

			if a.PlaylistPickerInputMode != "" {
				a.playlistPickerInputRow()
			}

			// 列表区：固定最大高度内独立滚动（同合作 UP 主下拉的写法）。
			listH := maxH - 78
			if a.PlaylistPickerInputMode != "" {
				listH -= 42
			}
			ui.ScrollView().Key("scroll:playlist-picker").Style(style.Width(style.Fill), style.MaxHeight(maxFloat32(listH, 80))).Children(func() {
				ui.Column().Style(style.Width(style.Fill), style.Gap(0)).Children(func() {
					playlists := a.playlistsOrEmpty()
					active := a.PlaylistTab
					switch a.PlaylistPickerMode {
					case PickerModeTarget:
						active = a.PlaylistAddTarget
					case PickerModeMove:
						active = ""
					}
					for i := range playlists {
						p := playlists[i]
						if a.PlaylistPickerConfirm == p.ID {
							a.playlistDeleteConfirmRow(p)
							continue
						}
						a.playlistPickerRow(p, active)
					}
				})
			})

			if a.PlaylistPickerInputMode == "" {
				a.playlistPickerNewButton()
			}
		})
	})
}

// playlistPickerRow 是一条列表选项。主按钮选中 / 切目标 / 移动；select 模式
// 下右侧另带重命名与删除（列表多于 1 个时才画删除）。
func (a *App) playlistPickerRow(p Playlist, active string) {
	t := a.Theme
	selected := active != "" && p.ID == active
	label := fmt.Sprintf("%s(%d)", p.Name, len(p.Items))
	row := ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(2))
	manage := a.PlaylistPickerMode == "" || a.PlaylistPickerMode == PickerModeSelect
	row.Children(func() {
		btn := ui.ButtonBase().Key("playlist-option-"+p.ID).Style(style.Grow(1), style.MinWidth(0), style.Height(playlistPickerItemH), style.Padding(playlistPickerItemPad, 10), style.Radius(7), style.Justify(style.Start)).Label(label)
		hovered := elHovered(btn, "playlist_picker.go:row")
		pressed := elPressed(btn, "playlist_picker.go:row")
		st := collabItemStyleFor(t, selected, hovered, pressed)
		btn.Style(style.Background(st.Bg))
		if st.InsetInk.A != 0 {
			btn.Style(style.Shadow(style.BoxShadow{X: 0, Y: st.InsetDy, Blur: st.InsetBlur, Spread: 0, Color: st.InsetInk, Inset: true}))
		}
		if st.Scale != 1 {
			animatePose(btn, "playlist_picker.go:press", style.Transform{Scale: st.Scale}, ui.Animation{Duration: 100 * time.Millisecond, Ease: ui.EaseOut})
		}
		btn.Children(func() {
			ui.Row().Style(style.Width(style.Fill), style.MinWidth(0), style.Gap(6), style.Align(style.Center)).Children(func() {
				ui.Text(p.Name).Style(style.FontSize(13), style.FontWeight(style.Weight(600)), style.SingleLine(true), style.Ellipsis("…"), style.Grow(1), style.MinWidth(0), style.TextColor(t.text(st.Ink)))
				ui.Text(fmt.Sprintf("%d", len(p.Items))).Style(style.FontSize(11), style.TextColor(t.Muted), style.NoShrink(true))
				if selected {
					ui.Icon(iconCheck).Style(style.Width(14), style.Height(14), style.NoShrink(true), style.TextColor(t.text(t.Blue)))
				}
			})
		})
		btn.OnClick(func() {
			a.closePlaylistPicker()
			switch a.PlaylistPickerMode {
			case PickerModeTarget:
				if a.Act.SetPlaylistTarget != nil {
					a.Act.SetPlaylistTarget(p.ID)
				}
			case PickerModeMove:
				if a.Act.MovePlaylistItem != nil && a.PlaylistPickerFrom != "" && a.PlaylistPickerItem != "" {
					a.Act.MovePlaylistItem(a.PlaylistPickerFrom, a.PlaylistPickerItem, p.ID)
				}
			default:
				if a.Act.SelectPlaylist != nil {
					a.Act.SelectPlaylist(p.ID)
				}
			}
		})
		if manage {
			edit := ui.ButtonBase().Key("playlist-rename-"+p.ID).Style(style.Width(26), style.Height(26), style.Radius(6), style.Align(style.Center), style.Justify(style.Center)).Label("重命名" + p.Name).Tooltip("重命名")
			if elHovered(edit, "playlist_picker.go:edit") {
				edit.Style(style.Background(t.GlassHover))
			}
			edit.Children(func() {
				ui.Icon(iconEdit).Style(style.Width(14), style.Height(14), style.TextColor(t.text(style.Hex("#64748b"))))
			})
			edit.OnClick(func() {
				a.PlaylistPickerInputMode = "rename"
				a.PlaylistPickerRenameID = p.ID
				a.PlaylistPickerConfirm = ""
				if a.playlistNameSig == nil {
					a.playlistNameSig = ui.NewSignal(p.Name)
				} else {
					a.playlistNameSig.Set(p.Name)
				}
				a.PlaylistPickerInput = p.Name
			})
			if len(a.playlistsOrEmpty()) > 1 {
				del := ui.ButtonBase().Key("playlist-delete-"+p.ID).Style(style.Width(26), style.Height(26), style.Radius(6), style.Align(style.Center), style.Justify(style.Center)).Label("删除" + p.Name).Tooltip("删除")
				if elHovered(del, "playlist_picker.go:delete") {
					del.Style(style.Background(t.GlassHover))
				}
				del.Children(func() {
					ui.Icon(iconDelete).Style(style.Width(14), style.Height(14), style.TextColor(t.text(style.Hex("#94a3b8"))))
				})
				del.OnClick(func() {
					a.PlaylistPickerConfirm = p.ID
				})
			}
		}
	})
}

// playlistPickerNewButton 是面板底部的「+ 新建列表」。
func (a *App) playlistPickerNewButton() {
	t := a.Theme
	b := ui.ButtonBase().Key("playlist-new").Style(style.Width(style.Fill), style.Height(playlistPickerItemH), style.Padding(playlistPickerItemPad, 10), style.Radius(7), style.Justify(style.Start)).Label("新建列表")
	hovered := elHovered(b, "playlist_picker.go:new")
	pressed := elPressed(b, "playlist_picker.go:new")
	st := collabItemStyleFor(t, false, hovered, pressed)
	b.Style(style.Background(st.Bg))
	if st.InsetInk.A != 0 {
		b.Style(style.Shadow(style.BoxShadow{X: 0, Y: st.InsetDy, Blur: st.InsetBlur, Spread: 0, Color: st.InsetInk, Inset: true}))
	}
	b.Children(func() {
		ui.Row().Style(style.Gap(6), style.Align(style.Center)).Children(func() {
			ui.Icon(iconAdd).Style(style.Width(14), style.Height(14), style.TextColor(t.text(style.Hex("#475569"))))
			ui.Text("新建列表").Style(style.FontSize(13), style.TextColor(t.text(style.Hex("#334155"))))
		})
	})
	b.OnClick(func() {
		a.PlaylistPickerInputMode = "create"
		a.PlaylistPickerRenameID = ""
		a.PlaylistPickerConfirm = ""
		a.PlaylistPickerInput = ""
		if a.playlistNameSig == nil {
			a.playlistNameSig = ui.NewSignal("")
		} else {
			a.playlistNameSig.Set("")
		}
	})
}

// playlistPickerInputRow 是新建 / 重命名时出现的输入行。
func (a *App) playlistPickerInputRow() {
	t := a.Theme
	if a.playlistNameSig == nil {
		a.playlistNameSig = ui.NewSignal("")
	}
	row := ui.Row().Style(style.Width(style.Fill), style.Gap(4), style.Padding(2, 4), style.Align(style.Center))
	row.Children(func() {
		in := ui.TextInputBase(a.playlistNameSig)
		in.Key("playlist-name-input")
		in.AutoFocus()
		in.Style(style.Grow(1), style.MinWidth(0), style.Height(30), style.Padding(0, 8), style.Radius(7), style.FontSize(13), style.TextColor(t.text(style.Hex("#0f172a"))), style.Background(style.Hex("#ffffff").Alpha(0.72)), style.BorderWidth(1), style.BorderColor(style.Hex("#64748b").Alpha(0.30))).
			Label("列表名称").Placeholder("输入列表名称")
		in.OnSubmit(func() { a.commitPlaylistInput() })
		ok := ui.ButtonBase().Key("playlist-name-ok").Style(style.Height(30), style.Padding(0, 10), style.Radius(7), style.Align(style.Center), style.Justify(style.Center)).Label("确定")
		ok.Style(style.Background(t.Blue), style.TextColor(style.Hex("#ffffff")))
		ok.Children(func() {
			ui.Text("确定").Style(style.FontSize(12), style.FontWeight(600), style.TextColor(style.Hex("#ffffff")))
		})
		ok.OnClick(func() { a.commitPlaylistInput() })
		cancel := ui.ButtonBase().Key("playlist-name-cancel").Style(style.Height(30), style.Padding(0, 8), style.Radius(7), style.Align(style.Center), style.Justify(style.Center)).Label("取消")
		cancel.Children(func() { ui.Text("取消").Style(style.FontSize(12), style.TextColor(t.Muted)) })
		cancel.OnClick(func() {
			a.PlaylistPickerInputMode = ""
			a.PlaylistPickerRenameID = ""
			a.PlaylistPickerConfirm = ""
		})
	})
}

// commitPlaylistInput 确认新建 / 重命名。
func (a *App) commitPlaylistInput() {
	name := ""
	if a.playlistNameSig != nil {
		name = a.playlistNameSig.Get()
	}
	a.PlaylistPickerInput = name
	clean, ok := CleanPlaylistName(name)
	if !ok {
		if strings.TrimSpace(name) == "" {
			a.NotifyType("warning", "请输入列表名称")
		} else {
			a.NotifyType("warning", fmt.Sprintf("列表名称最多 %d 个字符", MaxPlaylistNameRunes))
		}
		return
	}
	switch a.PlaylistPickerInputMode {
	case "create":
		id := ""
		if a.Act.CreatePlaylist != nil {
			id = a.Act.CreatePlaylist(clean)
		}
		if id != "" && a.PlaylistPickerMode == PickerModeMove && a.Act.MovePlaylistItem != nil && a.PlaylistPickerFrom != "" && a.PlaylistPickerItem != "" {
			a.Act.MovePlaylistItem(a.PlaylistPickerFrom, a.PlaylistPickerItem, id)
		}
		a.closePlaylistPicker()
	case "rename":
		if a.Act.RenamePlaylist != nil && a.PlaylistPickerRenameID != "" {
			a.Act.RenamePlaylist(a.PlaylistPickerRenameID, clean)
		}
		a.PlaylistPickerInputMode = ""
		a.PlaylistPickerRenameID = ""
	default:
		a.PlaylistPickerInputMode = ""
	}
}

// playlistDeleteConfirmRow 是 select 模式下点删除后的行内确认条。
func (a *App) playlistDeleteConfirmRow(p Playlist) {
	t := a.Theme
	row := ui.Row().Style(style.Width(style.Fill), style.Height(playlistPickerItemH), style.Padding(0, 8), style.Gap(6), style.Align(style.Center))
	row.Children(func() {
		ui.Text("删除《"+p.Name+"》？").Style(style.FontSize(12), style.SingleLine(true), style.Ellipsis("…"), style.Grow(1), style.MinWidth(0), style.TextColor(t.text(style.Hex("#334155"))))
		cancel := ui.ButtonBase().Key("playlist-del-cancel").Style(style.Height(24), style.Padding(0, 8), style.Radius(6), style.Align(style.Center), style.Justify(style.Center)).Label("取消")
		cancel.Children(func() { ui.Text("取消").Style(style.FontSize(12), style.TextColor(t.Muted)) })
		cancel.OnClick(func() { a.PlaylistPickerConfirm = "" })
		ok := ui.ButtonBase().Key("playlist-del-ok").Style(style.Height(24), style.Padding(0, 8), style.Radius(6), style.Align(style.Center), style.Justify(style.Center)).Label("删除").Style(style.Background(style.Hex("#e11d48").Alpha(0.14)))
		ok.Children(func() {
			ui.Text("删除").Style(style.FontSize(12), style.FontWeight(600), style.TextColor(t.text(style.Hex("#e11d48"))))
		})
		ok.OnClick(func() {
			id := p.ID
			a.PlaylistPickerConfirm = ""
			// 清掉指向这个列表的输入暂态（正在重命名它时被删掉，输入行不能
			// 继续挂着一个不存在的 ID；move 模式来源被删同理）。
			if a.PlaylistPickerRenameID == id {
				a.PlaylistPickerInputMode = ""
				a.PlaylistPickerRenameID = ""
			}
			if a.PlaylistPickerFrom == id {
				a.PlaylistPickerFrom = ""
				a.PlaylistPickerItem = ""
			}
			if a.Act.DeletePlaylist != nil {
				a.Act.DeletePlaylist(id)
			}
		})
	})
}

// addTargetChip 是选集 / 合集表头的「添加到：X」芯片。点开是目标选择器；
// 它始终显示当前会加进哪个列表，避免加错（也不再为每次添加弹窗）。
func (a *App) addTargetChip() {
	t := a.Theme
	label := "添加到：" + a.AddTargetName()
	b := ui.ButtonBase().Key("add-target-chip").Style(style.Height(32), style.MaxWidth(160), style.Shrink(1), style.MinWidth(0), style.Padding(0, 9), style.Radius(Radius), style.Align(style.Center)).Label(label).Tooltip(label)
	a.Theme.headerAction(b, false, Radius)
	b.Children(func() {
		ui.Row().Style(style.Gap(3), style.Align(style.Center), style.MinWidth(0)).Children(func() {
			ui.Text(label).Style(style.FontSize(12), style.SingleLine(true), style.Ellipsis("…"), style.Grow(1), style.MinWidth(0), style.TextColor(t.text(style.Hex("#475569"))))
			ui.Icon(iconChevronDown).Style(style.Width(12), style.Height(12), style.NoShrink(true), style.TextColor(t.text(style.Hex("#64748b"))))
		})
	})
	b.OnClick(func() {
		if a.PlaylistPickerOpen && a.PlaylistPickerMode == PickerModeTarget {
			a.closePlaylistPicker()
		} else {
			a.OpenPlaylistPicker(PickerModeTarget, "", "")
		}
	})
	a.playlistPicker(b)
}
