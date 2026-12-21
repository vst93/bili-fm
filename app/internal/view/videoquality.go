package view

// 视频窗设置面板的「清晰度」档位（画质手动切换）。
//
// 可选档位由主窗按 playurl 实际返回的轨道整理（internal/bilibili 的
// videoQualities）：B 站按账号权限下发轨道，无权限的档位（未登录的
// 1080P+、大会员的 4K 等）根本不会出现在列表里。这里只负责画 + 回传点击，
// 真正的换源、失败回退与落盘都在主窗（app/video_quality.go）。
//
// 档位可能很多（360P / 480P / 720P / 1080P / 1080P+ / 4K…），排一行在
// 300 宽的面板里会挤成一团，所以用 3 列网格，多了就换行 —— 面板内容区本身
// 可滚动，高度随档位数自然长。

import (
	"fmt"

	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// QualityOption 是设置面板里一档清晰度：QN 是 B 站清晰度 id，Label 是短标签。
type QualityOption struct {
	QN    int
	Label string
}

// videoSettingsQualities 画「清晰度」档位网格（每行最多 3 颗）。
func videoSettingsQualities(t Theme, v *VideoChrome) {
	if len(v.Qualities) == 0 {
		return
	}
	choices := make([]settingsChoice, 0, len(v.Qualities))
	for _, q := range v.Qualities {
		q := q
		choices = append(choices, settingsChoice{
			Key:   fmt.Sprintf("quality-%d", q.QN),
			Label: q.Label,
			On:    q.QN == v.Quality,
			Pick:  func() { v.pickQuality(q.QN) },
		})
	}
	settingsChoiceGrid(t, "video-quality", "清晰度", choices, 3)
}

// pickQuality 把点击回传主窗。不在这里直接改 Quality：换源可能失败，或者
// 账号权限只给到更低档 —— 实际档位由主窗换源成功后回写（SetVideoQuality）。
func (v *VideoChrome) pickQuality(qn int) {
	if qn == v.Quality {
		return
	}
	if v.OnQualityPick != nil {
		v.OnQualityPick(qn)
	}
}

// settingsChoiceGrid 是 settingsChoices 的多行版：每行最多 cols 颗等宽按钮
// （按钮样式与单行版共用 settingsChoiceButton），行高 videoChoiceH。最后一行
// 不足 cols 颗时补空盒，保证各档位按钮等宽对齐。
func settingsChoiceGrid(t Theme, key, title string, choices []settingsChoice, cols int) {
	if len(choices) == 0 {
		return
	}
	if cols <= 0 {
		cols = len(choices)
	}
	ink := t.text(settingsItemInk)
	ui.Column().Style(style.Width(style.Fill), style.Gap(videoStep)).Children(func() {
		// TODO(mygo 1.0): .TextColor(t.text(settingsItemInk.Alpha(0.78))) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(title).Style(style.FontSize(videoFontMeta), style.TextColor(t.text(settingsItemInk.Alpha(0.78))), style.Height(videoTimeLineH))
		for i := 0; i < len(choices); i += cols {
			end := i + cols
			if end > len(choices) {
				end = len(choices)
			}
			row := choices[i:end]
			ui.Row().Style(style.Width(style.Fill), style.Height(videoChoiceH), style.Gap(videoStep)).Children(func() {
				for _, ch := range row {
					settingsChoiceButton(t, ink, key, title, ch, "videoquality.go")
				}
				for j := len(row); j < cols; j++ {
					ui.Box().Style(style.Grow(1), style.Basis(0))
				}
			})
		}
	})
}

// currentQualityLabel 返回当前选中档位的短标签（顶栏按钮上显示的字）。
func (v *VideoChrome) currentQualityLabel() string {
	for _, q := range v.Qualities {
		if q.QN == v.Quality {
			return q.Label
		}
	}
	if len(v.Qualities) > 0 {
		return v.Qualities[0].Label
	}
	return "清晰度"
}

// qualityKey 是顶栏「清晰度」快捷切换按钮：显示当前档位（如 1080P + ▾），
// 点击展开下拉菜单（qualityPanel）。只有拿到可选档位时才出现 —— 老稿件 /
// DASH 不可用时顶栏仍然是原来那五颗键，不画一个点了没东西的入口。
func (v *VideoChrome) qualityKey(t Theme) {
	v.qualityAnchor = ui.Element{}
	if len(v.Qualities) == 0 {
		return
	}
	label := v.currentQualityLabel()
	b := ui.ButtonBase().Key("video-quality").
		Style(style.MinWidth(videoKeySize), style.Height(videoKeySize), style.Padding(0, 8), style.Radius(videoKeyRadius), style.Align(style.Center), style.Justify(style.Center), style.Gap(2)).
		Label("清晰度 " + label).Tooltip("清晰度：" + label + "（点击切换）")
	b.Role(ui.RoleDisclosure).Expanded(v.showQuality)
	st := headerStateOf(b, v.showQuality)
	b = videoKeyShape(t, b, st)
	if st.Hovered && !st.Pressed {
		// TODO(mygo 1.0): .InsetShadow is an attribute now: put s.Shadow(s.BoxShadow{X, Y, Blur, Spread, Color, Inset: true}) in the element's Style, given a signal or a function of the state; an element's shadows, outer and inset, are one s.Shadow(first, more…), in their order
		b = b.Style(style.Shadow(style.BoxShadow{X: 0, Y: 1, Blur: 1, Spread: 0, Color: t.Highlight, Inset: true}))
	}
	pressScale(b)
	b.Children(func() {
		// TODO(mygo 1.0): .TextColor(headerFade(b, "video-quality-ink", videoKeyInk(t, st.Selected, st.Hovered), headerAnim)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		inkAnim := headerFadeLive(b, "video-quality-ink", videoKeyInk(t, st.Selected, st.Hovered), headerAnim)
		ui.Row().Style(style.Align(style.Center), style.Justify(style.Center), style.Gap(2)).Children(func() {
			ui.Text(label).Style(style.FontSize(videoFontMeta), style.FontWeight(style.Weight(videoTitleWeight)), style.TextColor(func() style.Color { return inkAnim.Get() }), style.SingleLine(true))
			ui.Icon(iconChevronDown).Style(style.Width(12), style.Height(12), style.TextColor(func() style.Color { return inkAnim.Get() }))
		})
	})
	focusOutline(b, videoKeyRadius, t.headerFocusRing())
	b.OnClick(func() {
		v.showQuality = !v.showQuality
		// 设置面板与两个控件条弹层同一类：同一时刻只开一个。
		if v.showQuality {
			v.showSettings, v.showSpeed, v.showVolume = false, false, false
		}
		v.idle.touch(ui.Current().Now())
	})
	v.qualityAnchor = b
}

// qualityPanel 是顶栏清晰度按钮的下拉菜单：2 列档位网格，当前档蓝底蓝字，
// 点一档关菜单并回主窗换源。面板高度按窗口剩余空间封顶，超出内部滚动
// （320×200 最小窗口也能开、能滚、能点）。
func (v *VideoChrome) qualityPanel(t Theme) {
	if !v.showQuality || !v.qualityAnchor.Valid() || len(v.Qualities) == 0 {
		return
	}
	c := ui.Current()
	sz := c.Size().Get()
	panelW := minF(200, maxFloat32(sz.Width-2*videoPanelEdge, 150))
	top := videoInset + videoChromeTitleH + videoPanelGap
	maxH := sz.Height - top - videoPanelEdge
	if maxH < 80 {
		maxH = 80
	}
	viewH := maxH - 2*videoPanelPadY
	if viewH < 40 {
		viewH = 40
	}
	qb := app10().boolBridge("video-quality-menu", &v.showQuality)
	ui.PopoverBase(v.qualityAnchor, qb.sync(&v.showQuality), func(panel ui.Element) {
		// TODO(mygo 1.0): .Shadow / .Border / .Gap / .Radius / .Padding / .MaxHeight are attributes now (see videosettings.go).
		panel.Style(style.Width(panelW), style.MaxHeight(maxH), style.Padding(videoPanelPadY, videoPanelPadX), style.Radius(videoPanelRadius), style.Gap(videoPanelGap)).
			Material(blurLayer(glass.Blur{Radius: glassBlurSigma})).
			Style(style.BorderWidth(1), style.BorderColor(t.GlassBorder), style.Shadow(style.BoxShadow{X: 0, Y: 1, Blur: 1, Spread: 0, Color: t.Highlight, Inset: true}), style.Shadow(style.BoxShadow{X: 0, Y: -1, Blur: 1, Spread: 0, Color: style.Hex("#0f172a").Alpha(0.06), Inset: true}), style.Shadow(style.BoxShadow{X: 0, Y: 18, Blur: 44, Spread: 0, Color: style.Hex("#0f172a").Alpha(pick[float32](t.Dark, 0.42, 0.10))})).
			Draw(func(p *ui.Painter, r ui.Rect) {
				paintGlassPanelFill(p, r, videoPanelRadius, t.surface(t.Glass, "#18263a", 0.94))
				paintBakedSheen(p, r, videoPanelRadius, t.glassSheen())
			})
		panel.OnScroll(func(ev ui.ScrollEvent) bool {
			if ev.DY != 0 {
				off := v.qualityOff + ev.DY
				vh := v.qualityViewH
				if vh <= 0 {
					vh = viewH
				}
				if max := v.qualityContentH - vh; off > max {
					off = max
				}
				if off < 0 {
					off = 0
				}
				v.qualityOff = off
			}
			return true
		})
		panel.Children(func() {
			ui.Box().Style(style.Width(style.Fill), style.MaxHeight(viewH), style.Overflow(style.Clip)).Draw(func(p *ui.Painter, r ui.Rect) {
				v.qualityViewH = r.H
			}).Children(func() {
				ui.Column().Style(style.Width(style.Fill), style.Y(-v.qualityOff)).Draw(func(p *ui.Painter, r ui.Rect) {
					v.qualityContentH = r.H
				}).Children(func() {
					v.qualityMenuBody(t)
				})
			})
		})
	}, ui.Placement{Side: ui.SideBottom, Align: style.Start, Offset: videoPanelGap})
}

// qualityMenuBody 是下拉菜单的内容：2 列等宽档位按钮。
func (v *VideoChrome) qualityMenuBody(t Theme) {
	ui.Column().Style(style.Width(style.Fill), style.Gap(videoStep)).Children(func() {
		for i := 0; i < len(v.Qualities); i += 2 {
			end := i + 2
			if end > len(v.Qualities) {
				end = len(v.Qualities)
			}
			row := v.Qualities[i:end]
			ui.Row().Style(style.Width(style.Fill), style.Height(videoChoiceH), style.Gap(videoStep)).Children(func() {
				for _, q := range row {
					v.qualityMenuButton(t, q)
				}
				for j := len(row); j < 2; j++ {
					ui.Box().Style(style.Grow(1), style.Basis(0))
				}
			})
		}
	})
}

// qualityMenuButton 是下拉菜单里的一档：当前档蓝底蓝字，悬停淡墨底。
func (v *VideoChrome) qualityMenuButton(t Theme, q QualityOption) {
	ink := t.text(settingsItemInk)
	on := q.QN == v.Quality
	b := ui.ButtonBase().Key(fmt.Sprintf("video-quality-%d", q.QN)).
		Style(style.Grow(1), style.Basis(0), style.Height(videoChoiceH), style.Radius(videoKeyRadius), style.Align(style.Center), style.Justify(style.Center)).
		Label("切换清晰度 " + q.Label).Tooltip("清晰度：" + q.Label).
		Role(ui.RoleToggleButton).Checked(on)
	switch {
	case on && elHovered(b, "videoquality.go:menu"):
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style.
		b.Style(style.Background(t.Blue.Alpha(0.22)))
	case on:
		b.Style(style.Background(t.Blue.Alpha(0.14)))
	case elPressed(b, "videoquality.go:menu"):
		b.Style(style.Background(t.Ink.Alpha(0.10)))
	case elHovered(b, "videoquality.go:menu"):
		b.Style(style.Background(t.Ink.Alpha(0.06)))
	}
	b.Children(func() {
		ui.Text(q.Label).Style(style.FontSize(videoFontMeta), style.TextColor(pick(on, t.Blue, ink)))
	})
	b.OnClick(func() {
		v.showQuality = false
		v.pickQuality(q.QN)
	})
}
