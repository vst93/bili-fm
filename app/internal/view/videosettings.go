package view

// 视频窗的**内置设置面板**：顶栏齿轮键点开，弹出在标题栏下方。
//
// 为什么在视频窗里（用户 2026-11 的要求）：「播放页面的设置不要放在菜单栏下，
// 统一在播放窗口下增加一个设置按钮，打开之后再弹出，这样功能交互上比较直观」。
// 此前弹幕那 5 项（总开关 / 不透明度 / 字号 / 显示区域 / 同屏上限）藏在主窗
// 标题栏的「设置」下拉里 —— 用户正看着视频时要去主窗找一个二级菜单，路径
// 既长、又不直观。现在这些设置跟着画面走：**视频窗里改，视频窗里立刻看见**。
//
// 面板分成三组（顺序 = 使用频率）：
//
//	弹幕      总开关 / 不透明度 / 字号 / 显示区域 / 同屏上限
//	          （这 5 项从主窗设置菜单迁来，同一份事实源：App.DanmakuStyle）
//	播放      倍速 / 广告跳过
//	          （共享设置：与主窗播放栏是**同一个 PlayerSettings 指针**，
//	          改任一侧另一侧下一帧就是新值，文案用主窗那几条 speedTip /
//	          sponsorTip）
//
// 播放组里**没有**音量均衡：原生视频的 PCM 在系统媒体框架内部就送去声卡，
// 本仓库的均衡器拿不到那路采样 —— 一个点了也不生效的开关就是死入口，所以
// 视频窗既不画那颗键，也不在面板里留这一项（用户 2026-11 的裁决）。共享的
// EQ 值本身不动，主窗的均衡键照常读写。
//	播放引擎  原生视频播放（保留用户的自主选择权）
//
// 主窗设置菜单里这 8 项全部移除（用户明确不要两处入口），「原生视频播放」
// 的入口也只剩这里 —— 它是**视频怎么播**的开关，属于这一页。
//
// 这一轮的**排版秩序**（用户：现在的 UI 看着不够正式）：几何全部来自
// videotokens.go —— 行高统一 36（头部同高）、档位按钮 28、面板内边距 12、
// 块间距 8；分组之间用 1px 分隔线，不再靠大片留白；开关与档位选择器都收在
// 行尾，右缘与面板内容右缘对齐。字号只有三档：标题 13/600、正文 12、次要 11。
//
// 组件：PopoverBase（与主窗设置菜单、合作 UP 主下拉同一个）。框架负责开合、
// 点面板外关、Esc 关与焦点归还；材质用同一块玻璃（模糊 + 面板底 + 静态洗光），
// 深浅两态都跟主窗的主题令牌走。
//
// 面板打开期间控件条**不自动隐藏**（见 VideoChrome.holdChrome）：用户正在一个
// 浮层里调设置，底下的控件条藏起来既没用又晃眼。关闭后立刻恢复原来的
// 「静止 2.5s 淡出」。面板高度受窗口高度限制，超出部分在内部滚动 ——
// 320×200 的最小窗口里也能开、能滚、能关（关闭键在固定头部）。

import (
	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/vst93/bili-fm/app/internal/danmaku"
)

// videoSettingsBlockH 是档位行的高度：标题一行（行盒 18）+ 一个细缝（4）+
// 档位按钮（28）。开关行统一 36，档位行统一这一个值 —— 两种行各自一致。
const videoSettingsBlockH float32 = videoTimeLineH + videoStep + videoChoiceH

// settingsPanel 弹出设置面板。anchor 是这一帧的齿轮键（弹出位置由它定）。
//
// 面板宽度在窗口内夹取：320 宽的小窗口里是 300，位置由框架按 anchor 摆平
// （放不下时左右挪进窗口，不裁切）。高度按 videoSettingsMaxH 封顶，超出
// 的内容交给内部的 ui.Scroll。
func (v *VideoChrome) settingsPanel(t Theme, anchor ui.Element) {
	c := ui.Current()
	if !v.showSettings || !anchor.Valid() {
		return
	}
	sz := c.Size().Get()
	w, h := sz.Width, sz.Height
	panelW := minF(videoPanelW, maxFloat32(w-2*videoPanelEdge, 200))
	vsb := app10().boolBridge("video-settings", &v.showSettings)
	ui.PopoverBase(anchor, vsb.sync(&v.showSettings), func(panel ui.Element) {
		// TODO(mygo 1.0): .Shadow is an attribute now: put s.Shadow(s.BoxShadow{X, Y, Blur, Spread, Color}) in the element's Style, given a signal or a function of the state; an element's shadows, outer and inset, are one s.Shadow(first, more…), in their order
		// TODO(mygo 1.0): .InsetShadow is an attribute now: put s.Shadow(s.BoxShadow{X, Y, Blur, Spread, Color, Inset: true}) in the element's Style, given a signal or a function of the state; an element's shadows, outer and inset, are one s.Shadow(first, more…), in their order
		// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Gap is an attribute now: put s.Gap(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Radius is an attribute now: put s.Radius(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .MaxHeight is an attribute now: put s.MaxHeight(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Width is an attribute now: put s.Width(…) in the element's Style, given a signal or a function of the state
		panel.Style(style.Width(panelW), style.MaxHeight(videoSettingsMaxH(h)), style.Margin(videoPanelGap, 0, 0, 0), style.Padding(videoPanelPadY, videoPanelPadX), style.Radius(videoPanelRadius), style.Gap(videoPanelGap)).
			// 材质与主窗设置下拉 / 合作 UP 主面板同一块玻璃：只模糊，再自铺
			// 一层面板底（深色外观是 #18263a .94，浅色是 Theme.Glass），最后
			// 铺静态洗光。视频画面明暗不可控，所以底比普通弹层更实一档。
			Material(blurLayer(glass.Blur{Radius: glassBlurSigma})).Style(style.BorderWidth(1), style.BorderColor(t.GlassBorder), style.Shadow(style.BoxShadow{X: 0, Y: 1, Blur: 1, Spread: 0, Color: t.Highlight, Inset: true}), style.Shadow(style.BoxShadow{X: 0, Y: -1, Blur: 1, Spread: 0, Color: style.Hex("#0f172a").Alpha(0.06), Inset: true}), style.Shadow(style.BoxShadow{X: 0, Y: 18, Blur: 44, Spread: 0, Color: style.Hex("#0f172a").Alpha(pick[float32](t.Dark, 0.42, 0.10))})).Draw(func(p *ui.Painter, r ui.Rect) {
			paintGlassPanelFill(p, r, videoPanelRadius, t.surface(t.Glass, "#18263a", 0.94))
			paintBakedSheen(p, r, videoPanelRadius, t.glassSheen())
		})
		panel.OnScroll(func(ev ui.ScrollEvent) bool {
			if ev.DY != 0 {
				off := v.settingsOff + ev.DY
				vh := v.settingsViewH
				if vh <= 0 {
					vh = videoSettingsScrollH(h)
				}
				if max := v.settingsContentH - vh; off > max {
					off = max
				}
				if off < 0 {
					off = 0
				}
				v.settingsOff = off
			}
			return true
		})
		panel.Children(func() {
			// 固定头部：标题 + 关闭键。滚动区在它下面，滚不到它。
			ui.Row().Style(style.Width(style.Fill), style.Height(videoSettingsHeadH), style.Align(style.Center), style.Gap(videoGap)).
				Children(func() {
					// TODO(mygo 1.0): .TextColor(t.Ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text("视频设置").Style(style.FontSize(videoFontTitle), style.FontWeight(style.Weight(videoTitleWeight)), style.TextColor(t.Ink), style.Grow(1), style.SingleLine(true), style.Ellipsis("…"))
					b := videoKeyTitle(t, "video-settings-close", "关闭设置", "关闭设置",
						iconClose, false)
					// TODO(mygo 1.0): this handler changes v.showSettings, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
					b.OnClick(func() {
						v.showSettings = false
					})
				})
			// 头部与内容之间一条 1px 低对比 hairline（与两条栏同一档）。
			ui.Box().Style(style.Width(style.Fill), style.Height(1), style.NoShrink(true), style.Background(videoHairline(t)))
			// TODO(mygo 1.0): .MaxHeight(videoSettingsScrollH(h)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.MaxHeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// 内滚由 app 自己做（同主窗设置菜单）：1.0 的滚轮 glide 在帧首
			// 对上一帧的容器滚动，重建后的容器还没布局、滚动被钳成 0。
			ui.Box().Style(style.Width(style.Fill), style.MaxHeight(videoSettingsScrollH(h)), style.Overflow(style.Clip)).Draw(func(p *ui.Painter, r ui.Rect) {
				v.settingsViewH = r.H
			}).Children(func() {
				ui.Column().Style(style.Width(style.Fill), style.Y(-v.settingsOff)).Draw(func(p *ui.Painter, r ui.Rect) {
					v.settingsContentH = r.H
				}).Children(func() {
					v.settingsBody(t)
				})
			})
		})
	})
}

// settingsBody 是面板的滚动内容。
func (v *VideoChrome) settingsBody(t Theme) {
	set := v.settings()
	ui.Column().Style(style.Width(style.Fill)).Children(func() {
		// ---------------------------------------------------------- 弹幕
		videoSettingsGroup(t, "弹幕", true)
		videoSettingsToggle(t, "video-settings-danmaku", "弹幕总开关",
			pick(v.Danmaku, "弹幕 · 已开", "弹幕 · 已关"), v.Danmaku, v.toggleDanmaku)

		s := v.DanmakuSettings
		settingsChoices(t, "video-opacity", "不透明度", []settingsChoice{
			{Key: "opacity-30", Label: "30%", On: abs(s.Opacity-0.3) < 0.01,
				Pick: func() { s.Opacity = 0.3; v.applyDanmakuSettings(s) }},
			{Key: "opacity-50", Label: "50%", On: abs(s.Opacity-0.5) < 0.01,
				Pick: func() { s.Opacity = 0.5; v.applyDanmakuSettings(s) }},
			{Key: "opacity-70", Label: "70%", On: abs(s.Opacity-0.7) < 0.01,
				Pick: func() { s.Opacity = 0.7; v.applyDanmakuSettings(s) }},
			{Key: "opacity-100", Label: "100%", On: abs(s.Opacity-1) < 0.01,
				Pick: func() { s.Opacity = 1; v.applyDanmakuSettings(s) }},
		})
		settingsChoices(t, "video-size", "字号", []settingsChoice{
			{Key: "size-small", Label: "小", On: s.Size == 0,
				Pick: func() { s.Size = 0; v.applyDanmakuSettings(s) }},
			{Key: "size-medium", Label: "中", On: s.Size == 1,
				Pick: func() { s.Size = 1; v.applyDanmakuSettings(s) }},
			{Key: "size-large", Label: "大", On: s.Size == 2,
				Pick: func() { s.Size = 2; v.applyDanmakuSettings(s) }},
		})
		settingsChoices(t, "video-area", "显示区域", []settingsChoice{
			{Key: "area-full", Label: "铺满整屏", On: s.Area > 0.75,
				Pick: func() { s.Area = 1; v.applyDanmakuSettings(s) }},
			{Key: "area-half", Label: "上方 1/2", On: s.Area <= 0.75,
				Pick: func() { s.Area = 0.5; v.applyDanmakuSettings(s) }},
		})
		settingsChoices(t, "video-max", "同屏上限", []settingsChoice{
			{Key: "max-30", Label: "30", On: s.Max == danmaku.MaxOnScreen(0),
				Pick: func() { s.Max = danmaku.MaxOnScreen(0); v.applyDanmakuSettings(s) }},
			{Key: "max-60", Label: "60", On: s.Max == danmaku.MaxOnScreen(1),
				Pick: func() { s.Max = danmaku.MaxOnScreen(1); v.applyDanmakuSettings(s) }},
			{Key: "max-100", Label: "100", On: s.Max == danmaku.MaxOnScreen(2),
				Pick: func() { s.Max = danmaku.MaxOnScreen(2); v.applyDanmakuSettings(s) }},
		})
		videoSettingsNote(t, "同屏上限也是性能护栏：超出后新弹幕丢弃，不重排已有弹幕。")

		// ---------------------------------------------------------- 播放
		// 清晰度：可选档位由主窗按 playurl 实际返回的轨道下发（见
		// videoquality.go）；换源、失败回退与落盘都在主窗。
		videoSettingsGroup(t, "播放", false)
		if len(v.Qualities) > 0 {
			videoSettingsQualities(t, v)
			videoSettingsNote(t, "清晰度以 B 站按账号权限下发的轨道为准（未登录 / 非大会员的档位不会列出）；切换后从当前位置继续播放。")
		}
		// 这两项是**共享设置**：与主窗播放栏同一个 PlayerSettings 指针，
		// 任一侧改动另一侧立刻看见（主窗的监听负责落盘与音频引擎）。
		speeds := make([]settingsChoice, 0, len(speedOptions))
		for _, opt := range speedOptions {
			opt := opt
			speeds = append(speeds, settingsChoice{
				Key: "speed-" + speedLabel(opt), Label: speedLabel(opt),
				On:   abs(opt-set.Speed) < 0.001,
				Pick: func() { set.SetSpeed(opt) },
			})
		}
		settingsChoices(t, "video-speed", "倍速", speeds)
		videoSettingsToggle(t, "video-settings-sponsor", "广告跳过", sponsorTip(),
			set.Sponsor, func() { set.SetSponsor(!set.Sponsor) })

		// ------------------------------------------------------ 播放引擎
		videoSettingsGroup(t, "播放引擎", false)
		videoSettingsToggle(t, "video-settings-native", "原生视频播放",
			pick(v.NativeVideo, "原生视频播放 · 开（WebView 兜底仍在）", "原生视频播放 · 关（走 WebView）"),
			v.NativeVideo, v.toggleNativeVideo)
		videoSettingsNote(t,
			"本机不支持原生解码（缺媒体框架 / 格式不支持）时，起播会先询问你是否改用 WebView 播放，不会自己切。")
	})
}

// videoSettingsGroup 是一组的分隔线 + 分组标题。第一组不打线（面板头部
// 下面已经有一条 hairline），其余每组前面一条 1px 低对比线 —— 分组之间靠
// 线，不靠留白。
func videoSettingsGroup(t Theme, label string, first bool) {
	if !first {
		ui.Box().Style(style.Width(style.Fill), style.Height(1), style.NoShrink(true), style.Margin(videoPanelGap, 0, videoPanelGap, 0), style.Background(videoHairline(t)))
	}
	// TODO(mygo 1.0): .TextColor(t.text(settingsItemInk.Alpha(0.62))) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Text(label).Style(style.FontSize(videoFontMeta), style.FontWeight(style.Weight(videoTitleWeight)), style.TextColor(t.text(settingsItemInk.Alpha(0.62))), style.Margin(0, 0, videoStep, 0))
}

// videoSettingsToggle 是一行开关：左侧标签，右侧与主窗设置菜单同一个轨道
// （incognitoTrack，开启转青）。整行可点，点完整行翻转，面板不收起。
//
// 行高统一 videoSettingsRowH（36），开关收在行尾（右缘与面板内容右缘对齐）。
func videoSettingsToggle(t Theme, key, label, tip string, on bool, toggle func()) {
	row := ui.ButtonBase().Key(key).Style(style.Width(style.Fill), style.Height(videoSettingsRowH), style.Padding(0), style.Justify(style.Start), style.Radius(videoKeyRadius)).
		Label("视频设置：" + label).Tooltip(tip).
		Role(ui.RoleSwitch).Checked(on)
	// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	switch {
	case elPressed(row, "videosettings.go:211"):
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		row.Style(style.Background(t.Ink.Alpha(0.08)))
	case elHovered(row, "videosettings.go:214"):
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		row.Style(style.Background(t.Ink.Alpha(0.04)))
	}
	row.Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(videoGap)).Children(func() {
			// TODO(mygo 1.0): .TextColor(t.text(settingsItemInk)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(label).Style(style.FontSize(videoFontBody), style.TextColor(t.text(settingsItemInk)), style.Grow(1), style.SingleLine(true), style.Ellipsis("…"))
			incognitoTrack(on)
		})
	})
	row.OnClick(func() {
		toggle()
	})
}

// settingsChoice 是档位行里的一颗按钮。
type settingsChoice struct {
	Key   string
	Label string
	On    bool
	Pick  func()
}

// settingsChoices 画一行「标题 + 等宽档位按钮」：标题一行（次要信息 11），
// 下面一排等高按钮（28），整行占 videoSettingsBlockH。按钮选中蓝底蓝字、
// 悬停淡墨底 —— 激活态只用 accent 一层，不叠描边。
//
// 按钮等分整行宽度（Grow(1).Basis(0)），所以最后一颗的右缘正好落在面板内容
// 右缘：与开关行的轨道右缘对齐（「开关与选择器在行尾对齐」）。
func settingsChoices(t Theme, key, title string, choices []settingsChoice) {
	ink := t.text(settingsItemInk)
	ui.Column().Style(style.Width(style.Fill), style.Height(videoSettingsBlockH), style.Gap(videoStep)).Children(func() {
		// TODO(mygo 1.0): .TextColor(t.text(settingsItemInk.Alpha(0.78))) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(title).Style(style.FontSize(videoFontMeta), style.TextColor(t.text(settingsItemInk.Alpha(0.78))), style.Height(videoTimeLineH))
		ui.Row().Style(style.Width(style.Fill), style.Grow(1), style.Gap(videoStep)).Children(func() {
			for _, ch := range choices {
				settingsChoiceButton(t, ink, key, title, ch, "videosettings.go")
			}
		})
	})
}

// settingsChoiceButton 是一颗档位按钮（单行 settingsChoices 与多行网格
// settingsChoiceGrid 共用，样式只有这一份）。
func settingsChoiceButton(t Theme, ink style.Color, key, title string, ch settingsChoice, src string) {
	b := ui.ButtonBase().Key(key+"-"+ch.Key).
		Style(style.Grow(1), style.Basis(0), style.Height(videoChoiceH), style.Radius(videoKeyRadius), style.Align(style.Center), style.Justify(style.Center)).
		Label("视频设置：" + title + " " + ch.Label).
		Tooltip(title + "：" + ch.Label).
		Role(ui.RoleToggleButton).Checked(ch.On)
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
	switch {
	case ch.On && elHovered(b, src+":260"):
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		b.Style(style.Background(t.Blue.Alpha(0.22)))
	case ch.On:
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		b.Style(style.Background(t.Blue.Alpha(0.14)))
	case elPressed(b, src+":266"):
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		b.Style(style.Background(t.Ink.Alpha(0.10)))
	case elHovered(b, src+":269"):
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		b.Style(style.Background(t.Ink.Alpha(0.06)))
	}
	b.Children(func() {
		// TODO(mygo 1.0): .TextColor(pick(ch.On, t.Blue, ink)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(ch.Label).Style(style.FontSize(videoFontMeta), style.TextColor(pick(ch.On, t.Blue, ink)))
	})
	b.OnClick(func() {
		ch.Pick()
	})
}

// videoSettingsNote 是面板里的一行小字说明（次要信息 11）。
func videoSettingsNote(t Theme, text string) {
	// TODO(mygo 1.0): .TextColor(t.text(settingsItemInk.Alpha(0.60))) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Text(text).Style(style.FontSize(videoFontMeta), style.MaxLines(3), style.TextColor(t.text(settingsItemInk.Alpha(0.60))), style.Margin(videoStep, 0, videoStep, 0))
}

// ---------------------------------------------------------------- 动作

// toggleDanmaku 是面板里的弹幕总开关：先翻本地状态（这一帧就见效），再把新值
// 交给主窗落盘 + 同步所有入口。顶栏那颗键走同一个方法。
func (v *VideoChrome) toggleDanmaku() {
	v.Danmaku = !v.Danmaku
	if v.OnDanmakuToggle != nil {
		v.OnDanmakuToggle(v.Danmaku)
	}
}

// applyDanmakuSettings 先落本地（这一帧就按新值排版 / 画字），再交给主窗
// 落盘 + 同步。与主窗 App.applyDanmakuStyle 是同一条路的两端。
func (v *VideoChrome) applyDanmakuSettings(s danmaku.Settings) {
	v.DanmakuSettings = s.Normalize()
	if v.OnDanmakuSettings != nil {
		v.OnDanmakuSettings(v.DanmakuSettings)
	}
}

// toggleNativeVideo 是面板里的「原生视频播放」开关：翻本地状态并回主窗落盘
// （KV 键仍是既有的 nativeVideoPlayer），Manager 的开关随即生效。
func (v *VideoChrome) toggleNativeVideo() {
	v.NativeVideo = !v.NativeVideo
	if v.OnNativeToggle != nil {
		v.OnNativeToggle(v.NativeVideo)
	}
}
