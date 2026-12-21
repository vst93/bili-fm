package view

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/vst93/bili-fm/app/internal/imagecache"
)

// ---------------------------------------------------------------- 弹幕 / 评论抽屉

// danmakuTabs 是表头（原版 danmakuList.tsx）：弹幕(N) / 评论(total) 两个 tab
// （各自带 14px 图标），后面是「定位当前」（弹幕）与刷新。
func (a *App) danmakuTabs() {
	tabs := []tabItem{{
		Key:   TabDanmaku,
		Label: fmt.Sprintf("弹幕 (%d)", len(a.Danmaku)),
		Icon:  iconText,
	}}
	// 原版评论 tab 文案：有 total_count 时是「评论 (共N条)」，否则「评论 (N)」，
	// 没有评论时就是「评论」。
	replyLabel := "评论"
	if a.ReplyTotal > 0 {
		replyLabel = fmt.Sprintf("评论 (共%d条)", a.ReplyTotal)
	} else if len(a.Comments) > 0 {
		replyLabel = fmt.Sprintf("评论 (%d)", len(a.Comments))
	}
	tabs = append(tabs, tabItem{Key: TabReply, Label: replyLabel, Icon: iconDanmaku})
	// 章节 / 字幕 tab **始终**展示：没有数据时正文分别提示「当前视频没有
	// 章节信息」「当前视频没有字幕」，tab 行不会因为换集突然少一项/跳位。
	// 章节数仍显示在标签里（0 就是 0），字幕没有条数概念。
	tabs = append(tabs,
		tabItem{Key: TabChapters, Label: fmt.Sprintf("章节 (%d)", len(a.Chapters)), Icon: iconMusicList},
		tabItem{Key: TabSubtitle, Label: "字幕", Icon: iconText},
	)

	a.tabs("dm", tabs, a.DanmakuTab, func(k string) {
		a.DanmakuTab = k
		a.danmakuScrollIdx = -1
		a.danmakuScrollPending = false
		a.danmakuVisibleFirst, a.danmakuVisibleLast = -1, -1
		a.danmakuListReady = false
		// 跟随开关是用户偏好，不随切 tab 重置。
		if a.Act.SwitchDanmakuTab != nil {
			a.Act.SwitchDanmakuTab(k)
		}
	})

	if a.DanmakuTab == TabDanmaku {
		a.danmakuFollowButton()
		a.danmakuHeatButton()
	}
	if a.DanmakuTab == TabSubtitle {
		a.subtitleFollowButton()
		a.subtitleLyricsButton()
	}
}

// danmakuHeatButton 是弹幕页的「弹幕热力」开关，默认开启。
func (a *App) danmakuHeatButton() {
	label := pick(a.HeatOn, "关闭弹幕热力", "开启弹幕热力")
	tip := "弹幕热力：播放栏底部面积越高，弹幕越密集；进度条上的短竖线是章节分界"
	b := ui.ButtonBase().Key("dm-heat").Style(style.Width(32), style.Height(32), style.Radius(Radius), style.Align(style.Center), style.Justify(style.Center)).
		Label(label).Tooltip(tip).Role(ui.RoleToggleButton).Checked(a.HeatOn)
	// 开 / 关两态共用表头的选中 / 常态材质（浅色淡蓝渐变 + 蓝描边 + 光环，
	// 深色蓝调深底 + 蓝描边），悬停 / 按下各自再走一档。
	a.Theme.headerAction(b, a.HeatOn, Radius)
	b.Children(func() {
		ink := pick(a.HeatOn, style.Hex("#0369a1"), style.Hex("#64748b"))
		// TODO(mygo 1.0): .TextColor(a.Theme.text(ink)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Icon(iconEQ).Style(style.Width(18), style.Height(18), style.TextColor(a.Theme.text(ink)))
	})
	// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
	b.OnClick(func() {

		if a.Act.ToggleHeat != nil {
			a.Act.ToggleHeat()

		}

	})
}

// danmakuFollowIconShadowInk 是 `.danmaku-follow-btn svg` 的白色图标压印
// 不透明度（原版 globals.css:4390 的 `drop-shadow(0 1px 0 rgba(255,255,255,.55))`）。
const danmakuFollowIconShadowInk = 0.55

// danmakuFollowButton 是弹幕 tab 的「自动跟随」键（原版 .danmaku-follow-btn）：
// 32×32 图标钮，未开启是灰玻璃、开启是蓝边 + 蓝字 + 一圈光晕。开关态由
// headerAction 的 selected 参数表达，与字幕页那两个开关、表头其它键同一套。
func (a *App) danmakuFollowButton() {
	label := pick(a.DanmakuAutoScroll, "暂停跟随", "开始跟随")
	b := ui.ButtonBase().Key("dm-autoscroll").Style(style.Width(32), style.Height(32), style.Radius(Radius), style.Align(style.Center), style.Justify(style.Center)).Label(label).Tooltip(label).Role(ui.RoleToggleButton).Checked(a.DanmakuAutoScroll)
	// 开启态就是表头的「选中」材质：浅色淡蓝渐变 + 蓝描边 + 2px 光环，
	// 深色蓝调深底 + 蓝描边；未开启走常态玻璃。悬停 / 按下各自再走一档。
	a.Theme.headerAction(b, a.DanmakuAutoScroll, Radius)
	b.Children(func() {
		ink := pick(a.DanmakuAutoScroll, style.Hex("#0369a1"), style.Hex("#64748b"))
		iconInk := a.Theme.text(ink)
		// TODO(mygo 1.0): .TextColor(a.Theme.text(ink)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		icon := ui.Icon(iconConnection).Style(style.Width(18), style.Height(18), style.TextColor(iconInk))
		// 原版 `.danmaku-follow-btn svg { filter: drop-shadow(0 1px 0 rgba(255,255,255,.55)) }`
		// —— 图标下缘 1px 白压印。浅色玻璃上这道白压印是立体感，深色玻璃上
		// 却会变成图标外一圈白边，所以只在浅色主题下画。
		if a.Theme.Mode != "dark" {
			playerIconShadowFn(icon, iconConnection, 0, 1, danmakuFollowIconShadowInk, iconInk)
		}
	})
	// TODO(mygo 1.0): this handler changes a.DanmakuAutoScroll, a.danmakuScrollIdx, a.danmakuScrollPending, a.danmakuVisibleFirst, a.danmakuVisibleLast, a.danmakuListReady, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
	b.OnClick(func() {
		a.DanmakuAutoScroll = !a.DanmakuAutoScroll
		a.danmakuScrollIdx = -1
		a.danmakuScrollPending = false
		a.danmakuVisibleFirst, a.danmakuVisibleLast = -1, -1
		a.danmakuListReady = false
		if a.Act.PersistFollow != nil {
			a.Act.PersistFollow()
		}
	})
}

// subtitleFollowButton 是字幕页的「跟随播放」开关。形态与弹幕跟随一致，
// 但状态独立：看字幕时通常希望自动滚到当前句，而不是沿用弹幕的跟随状态。
func (a *App) subtitleFollowButton() {
	label := pick(a.SubtitleFollow, "暂停跟随字幕", "跟随字幕")
	b := ui.ButtonBase().Key("sub-follow").Style(style.Width(32), style.Height(32), style.Radius(Radius), style.Align(style.Center), style.Justify(style.Center)).
		Label(label).Tooltip(label).Role(ui.RoleToggleButton).Checked(a.SubtitleFollow)
	a.Theme.headerAction(b, a.SubtitleFollow, Radius)
	b.Children(func() {
		ink := pick(a.SubtitleFollow, style.Hex("#0369a1"), style.Hex("#64748b"))
		// TODO(mygo 1.0): .TextColor(a.Theme.text(ink)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Icon(iconConnection).Style(style.Width(18), style.Height(18), style.TextColor(a.Theme.text(ink)))
	})
	// TODO(mygo 1.0): this handler changes a.SubtitleFollow, a.subtitleScrollIdx, a.subtitleScrollPending, a.subtitleVisibleFirst, a.subtitleVisibleLast, a.subtitleListReady, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
	b.OnClick(func() {
		a.SubtitleFollow = !a.SubtitleFollow
		a.subtitleScrollIdx = -1
		a.subtitleScrollPending = false
		a.subtitleVisibleFirst, a.subtitleVisibleLast = -1, -1
		a.subtitleListReady = false
		if a.Act.PersistFollow != nil {
			a.Act.PersistFollow()
		}
	})
}

// subtitleLyricsButton 是字幕页的桌面字幕开关。
func (a *App) subtitleLyricsButton() {
	label := pick(a.LyricsEnabled, "关闭桌面字幕", "打开桌面字幕")
	b := ui.ButtonBase().Key("sub-lyrics").Style(style.Width(32), style.Height(32), style.Radius(Radius), style.Align(style.Center), style.Justify(style.Center)).
		Label(label).Tooltip(label).Role(ui.RoleToggleButton).Checked(a.LyricsEnabled)
	a.Theme.headerAction(b, a.LyricsEnabled, Radius)
	b.Children(func() {
		ink := pick(a.LyricsEnabled, style.Hex("#0369a1"), style.Hex("#64748b"))
		// TODO(mygo 1.0): .TextColor(a.Theme.text(ink)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Icon(iconHalo).Style(style.Width(18), style.Height(18), style.TextColor(a.Theme.text(ink)))
	})
	// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
	b.OnClick(func() {

		if a.Act.ToggleDesktopLyrics != nil {
			a.Act.ToggleDesktopLyrics()

		}

	})
}

// chapterAt 返回当前时间所在的章节下标，-1 表示不在任何章节内。
func chapterAt(chs []Chapter, pos float64) int {
	for i, ch := range chs {
		if ch.To > ch.From && pos >= ch.From && pos < ch.To {
			return i
		}
	}
	return -1
}

// subtitleIndexAt 返回当前时间对应的字幕下标（二分查找最后一条 From<=pos）。
func subtitleIndexAt(cues []SubtitleCue, pos float64) int {
	lo, hi := 0, len(cues)
	for lo < hi {
		mid := (lo + hi) / 2
		if cues[mid].From <= pos {
			lo = mid + 1
		} else {
			hi = mid
		}
	}
	i := lo - 1
	if i < 0 {
		return -1
	}
	// 已经过了这一句的结束时间也保留它：句间空隙继续显示上一句，比突然空白
	// 更接近演唱/讲座字幕的阅读习惯。
	return i
}

// chaptersBody 是章节页：按时间排的章节卡片，当前章节高亮，点击跳转。
func (a *App) chaptersBody() {
	if len(a.Chapters) == 0 {
		if a.ExtrasLoading {
			a.emptyNote("正在加载章节…")
		} else {
			a.emptyNote("当前视频没有章节信息")
		}
		return
	}
	l := a.ListFor(a.Drawer)
	a.holdScrollBody(l)
	cur := chapterAt(a.Chapters, a.Pos)
	ui.ScrollView().Style(style.Width(style.Fill), style.Grow(1), style.Padding(8, 24)).Key(scrollKey("chapters", l)).TrackScroll(l.Scroll).Children(func() {
		ui.Column().Style(style.Width(style.Fill), style.Gap(6)).Children(func() {
			// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			for i, ch := range a.Chapters {
				i, ch := i, ch
				active := i == cur
				b := ui.ButtonBase().Key(fmt.Sprintf("chapter-%d", i)).Style(style.Width(style.Fill), style.Padding(10, 8), style.Radius(8), style.Align(style.Start), style.BorderWidth(1), style.BorderColor(style.Transparent))
				// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
				if active {
					// TODO(mygo 1.0): .BorderColor is an attribute now: put s.BorderColor(…) in the element's Style, given a signal or a function of the state
					// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
					b.Style(style.Background(style.Hex("#0ea5e9").Alpha(0.14)), style.BorderColor(style.Hex("#0ea5e9").Alpha(0.35)))
				} else if elHovered(b, "drawer.go:3211") {
					// TODO(mygo 1.0): .BorderColor is an attribute now: put s.BorderColor(…) in the element's Style, given a signal or a function of the state
					// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
					b.Style(style.Background(a.Theme.surface(style.Hex("#ffffff").Alpha(0.28), "#1b2c43", .8)), style.BorderColor(style.Hex("#64748b").Alpha(0.18)))
				}
				b.Children(func() {
					ui.Row().Style(style.Width(style.Fill), style.Gap(10), style.Align(style.Center)).Children(func() {
						// TODO(mygo 1.0): .TextColor(a.Theme.text(style.Hex("#0369a1"))) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(fmtTime(ch.From)).Style(style.FontSize(12), style.FontWeight(650), style.TextColor(a.Theme.text(style.Hex("#0369a1"))), style.Width(48), style.NoShrink(true))
						ui.Column().Style(style.Grow(1)).Children(func() {
							// TODO(mygo 1.0): .TextColor(a.Theme.text(pick(active, style.Hex("#0369a1"), style.Hex("#334155")))) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text(ch.Title).Style(style.FontSize(13), style.MaxLines(2), style.TextColor(a.Theme.text(pick(active, style.Hex("#0369a1"), style.Hex("#334155")))))
						})
					})
				})
				// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
				b.OnClick(func() {

					if a.Act.Seek != nil {
						a.Act.Seek(ch.From)

					}

				})
			}
		})
	})
}

// subtitleTrackPicker 是字幕版本 / 语言选择条。B 站同一视频可能有
// 人工中文字幕、AI 字幕、英文字幕等多条轨；只显示 label，轨数据仍由
// controller 按 URL 重新下载。
func (a *App) subtitleTrackPicker() {
	ui.Row().Style(style.Width(style.Fill), style.NoShrink(true), style.Height(36), style.Padding(8, 24, 0, 24), style.Gap(6), style.Align(style.Center)).Children(func() {
		// TODO(mygo 1.0): .TextColor(a.Theme.text(style.Hex("#94a3b8"))) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text("字幕版本").Style(style.FontSize(11), style.TextColor(a.Theme.text(style.Hex("#94a3b8"))), style.NoShrink(true))
		// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		for i, tr := range a.SubtitleTracks {
			i, tr := i, tr
			label := SubtitleTrackLabel(tr)
			// 优先按明确选中的 ID / URL 判定：同语言的人工轨和 AI 轨
			// 不能同时高亮，否则用户分不清当前到底用的哪一条。
			active := false
			switch {
			case a.SubtitleTrackID != "":
				active = tr.ID != "" && strings.EqualFold(a.SubtitleTrackID, tr.ID)
			case a.SubtitleTrackURL != "":
				active = SubtitleURLKey(a.SubtitleTrackURL) == SubtitleURLKey(tr.URL)
			default:
				active = a.SubtitleLang != "" && strings.EqualFold(a.SubtitleLang, tr.Lan)
			}
			b := ui.ButtonBase().Key(fmt.Sprintf("subtitle-track-%d", i)).
				Style(style.Height(26), style.Padding(0, 10), style.Radius(7), style.Align(style.Center), style.Justify(style.Center)).Label(label).Tooltip(label)
			if active {
				// TODO(mygo 1.0): .BorderColor is an attribute now: put s.BorderColor(…) in the element's Style, given a signal or a function of the state
				// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
				b.Style(style.Background(style.Hex("#0ea5e9").Alpha(0.16)), style.BorderColor(style.Hex("#0ea5e9").Alpha(0.45)))
			} else {
				// TODO(mygo 1.0): .BorderColor is an attribute now: put s.BorderColor(…) in the element's Style, given a signal or a function of the state
				// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
				b.Style(style.Background(a.Theme.surface(style.Hex("#ffffff").Alpha(0.22), "#1b2c43", .8)), style.BorderColor(style.Hex("#64748b").Alpha(0.16)))
			}
			// TODO(mygo 1.0): .BorderWidth is an attribute now: put s.BorderWidth(…) in the element's Style, given a signal or a function of the state
			b.Style(style.BorderWidth(1))
			b.Children(func() {
				// TODO(mygo 1.0): .TextColor(a.Theme.text(pick(active, style.Hex("#0369a1"), style.Hex("#475569")))) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(label).Style(style.FontSize(11), style.TextColor(a.Theme.text(pick(active, style.Hex("#0369a1"), style.Hex("#475569")))), style.SingleLine(true))
			})
			// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
			b.OnClick(func() {

				if a.Act.SelectSubtitle != nil {
					a.Act.SelectSubtitle(i)

				}

			})
		}
	})
}

// subtitlesBody 是字幕文稿页：虚拟化列表 + 当前句高亮，点击任意一句跳转。
func (a *App) subtitlesBody() {
	if len(a.SubtitleTracks) > 1 {
		a.subtitleTrackPicker()
	}
	if len(a.Subtitles) == 0 {
		switch {
		case a.SubtitlesLoading || a.ExtrasLoading:
			a.emptyNote("正在加载字幕…")
		case len(a.SubtitleTracks) == 0:
			a.emptyNote("当前视频没有字幕")
		default:
			a.emptyNote("字幕加载失败")
		}
		return
	}
	l := a.ListFor(a.Drawer)
	st := a.subtitleList
	st.key = func(i int) any {
		// 下标保证唯一：同一时间点 / 同一句文本可能在 BCC 里重复出现。
		return fmt.Sprintf("sub-%d-%d", i, int(a.Subtitles[i].From*1000))
	}
	cur := subtitleIndexAt(a.Subtitles, a.Pos)
	list := listRows(st, len(a.Subtitles), func(i int) {
		cue := a.Subtitles[i]
		active := i == cur
		b := ui.ButtonBase().Key(fmt.Sprintf("subtitle-%d", i)).Style(style.Width(style.Fill), style.Padding(8, 10), style.Radius(8), style.Align(style.Start))
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		if active {
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			b.Style(style.Background(style.Hex("#0ea5e9").Alpha(0.13)))
		} else if elHovered(b, "drawer.go:3344") {
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			b.Style(style.Background(a.Theme.surface(style.Hex("#ffffff").Alpha(0.26), "#1b2c43", .8)))
		}
		b.Children(func() {
			ui.Row().Style(style.Width(style.Fill), style.Gap(10), style.Align(style.Start)).Children(func() {
				// TODO(mygo 1.0): .TextColor(a.Theme.text(pick(active, style.Hex("#0369a1"), style.Hex("#64748b")))) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(fmtTime(cue.From)).Style(style.FontSize(12), style.FontWeight(650), style.TextColor(a.Theme.text(pick(active, style.Hex("#0369a1"), style.Hex("#64748b")))), style.Width(48), style.NoShrink(true))
				// TODO(mygo 1.0): .TextColor(a.Theme.text(pick(active, style.Hex("#0f172a"), style.Hex("#475569")))) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(cue.Content).Style(style.FontSize(13), style.MaxLines(3), style.TextColor(a.Theme.text(pick(active, style.Hex("#0f172a"), style.Hex("#475569")))))
			})
		})
		// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
		b.OnClick(func() {

			if a.Act.Seek != nil {
				a.Act.Seek(cue.From)

			}

		})
	})
	list.Style(style.Width(style.Fill), style.Grow(1), style.Gap(2), style.Padding(8, 24)).Key(scrollKey("grid", l)).TrackScroll(l.GridScroll)
	st.apply(list)
	st.observe(list)
	// 第一帧 List 还没布局，Visible() 不代表用户滚动；下一帧起才启用
	// 「视口变化 = 主动滚动」的判定。
	a.subtitleListReady = true
}

// danmakuGroup 是同一秒的弹幕组（原版 DanmakuTimeGroup）。
type danmakuGroup struct {
	Second int
	// Entries 是这一秒里去重后的弹幕，按出现次数从多到少排。
	Entries []danmakuEntry
	// TotalCount 是这一秒的原始总条数。
	TotalCount int
}

type danmakuEntry struct {
	Text  string
	Color int
	Count int
}

// groupDanmaku 按秒分组：同一秒内相同文本合并计数，组内按次数排序
// （原版 groupedDanmaku 的逻辑）。
func groupDanmaku(list []Danmaku) []danmakuGroup {
	type key struct {
		second int
		text   string
	}
	counts := map[key]*danmakuEntry{}
	order := map[int][]string{}
	var seconds []int
	for _, d := range list {
		sec := int(d.Time)
		text := strings.Join(strings.Fields(d.Text), " ")
		k := key{sec, text}
		if _, ok := counts[k]; !ok {
			counts[k] = &danmakuEntry{Text: text, Color: d.Color}
			if _, seen := order[sec]; !seen {
				seconds = append(seconds, sec)
			}
			order[sec] = append(order[sec], text)
		}
		counts[k].Count++
	}
	out := make([]danmakuGroup, 0, len(seconds))
	for _, sec := range seconds {
		g := danmakuGroup{Second: sec}
		seenText := map[string]bool{}
		for _, text := range order[sec] {
			if seenText[text] {
				continue
			}
			seenText[text] = true
			g.Entries = append(g.Entries, *counts[key{sec, text}])
			g.TotalCount += counts[key{sec, text}].Count
		}
		// 组内按出现次数从多到少（原版排序）。
		for i := 1; i < len(g.Entries); i++ {
			for j := i; j > 0 && g.Entries[j].Count > g.Entries[j-1].Count; j-- {
				g.Entries[j], g.Entries[j-1] = g.Entries[j-1], g.Entries[j]
			}
		}
		out = append(out, g)
	}
	// 按秒升序（原版 sort）。
	for i := 1; i < len(out); i++ {
		for j := i; j > 0 && out[j].Second < out[j-1].Second; j-- {
			out[j], out[j-1] = out[j-1], out[j]
		}
	}
	return out
}

// danmakuGroups 返回按秒分组的弹幕，带缓存。
//
// 分组要建 map、排序，弹幕列表又长；滚动时视图每帧重建，每帧重算几十毫秒
// 的分配 + 排序就是卡顿的来源。只在弹幕切片真的换了（换集 / 加载完成）时
// 重算，用底层数组首地址 + 长度当身份键。
func (a *App) danmakuGroups() []danmakuGroup {
	if a.dmGroups == nil || !sameSlice(a.dmGroupsSrc, a.Danmaku) {
		a.dmGroupsSrc, a.dmGroups = a.Danmaku, groupDanmaku(a.Danmaku)
	}
	return a.dmGroups
}

// danmakuInk 把弹幕颜色转成显示色：太亮/太暗时换对比色（原版 getColorStyle
// 的 YIQ 亮度逻辑）。dark 为真时按深色底选亮字；现在是“应用外观”的深色
// 模式，不再用只影响播放栏的 Theme.Dark。
//
// 原版逻辑（isDarkMode = false）：
//
//	brightness > 200               → #1a1a1a
//	160 < brightness < 200 且 < 170 → #333333
//	其他                           → 原色 hex
//	color = 0                      → #000000（原版 (0).toString(16).padStart(6,"0")）
//
// 深色底（dark）：亮度 >200 直接用白字，160–200 抬到 #e0e0e0；无颜色 / 纯黑
// 也改成白色，否则深色抽屉上默认弹幕是看不见的黑字。
func danmakuInk(color int, dark bool) style.Color {
	if color <= 0 {
		if dark {
			return style.Hex("#ffffff")
		}
		return style.Hex("#000000")
	}
	r := (color >> 16) & 0xff
	g := (color >> 8) & 0xff
	b := color & 0xff
	brightness := (float64(r)*299 + float64(g)*587 + float64(b)*114) / 1000
	if brightness > 200 {
		if dark {
			return style.Hex("#ffffff")
		}
		return style.Hex("#1a1a1a")
	}
	if brightness > 160 && brightness < 200 {
		if dark && brightness > 180 {
			return style.Hex("#e0e0e0")
		}
		if !dark && brightness < 170 {
			return style.Hex("#333333")
		}
	}
	return style.RGB(uint8(r), uint8(g), uint8(b))
}

// danmakuListInk 是弹幕列表里用的墨色。
//
// 用户 2026-10-18 晚间 ⑤ 曾要求固定走浅色分支：当时抽屉玻璃恒为浅色，
// 把只影响播放栏的 Theme.Dark 当成弹幕背景会把默认白弹幕翻成白字白底。
// 现在“应用外观 → 深色”真的会把抽屉玻璃变深，弹幕文字必须跟着外观走，
// 否则默认弹幕（无颜色 / 白）在深色底上就是黑字，读不清。判据用
// Theme.Mode（全应用外观），不是 Theme.Dark（只描述播放栏材质）。
func danmakuListInk(color int, dark bool) style.Color { return danmakuInk(color, dark) }

// nearestGroup 返回当前播放时间最近的弹幕组下标（原版 danmakuList 的
// currentIndex）：先二分找到第一个 second ≥ pos 的组，再和它前一组比距离，
// 取更近的那个。不是「最后一个不超过 pos 的组」。
func nearestGroup(groups []danmakuGroup, pos float64) int {
	n := len(groups)
	if n == 0 {
		return -1
	}
	low, high := 0, n
	for low < high {
		mid := (low + high) >> 1
		if float64(groups[mid].Second) < pos {
			low = mid + 1
		} else {
			high = mid
		}
	}
	if low == 0 {
		return 0
	}
	if low == n {
		return n - 1
	}
	if pos-float64(groups[low-1].Second) <= float64(groups[low].Second)-pos {
		return low - 1
	}
	return low
}

// danmakuCurrentIndex 返回当前播放位置最近的弹幕组下标（原版 danmakuList 的
// currentIndex）。它与「自动跟随」开关**无关**：原版开关只决定要不要把当前组
// 滚进视野（useEffect 里的 isAutoScroll），is-current 高亮只看 currentTime。
// 此前两者被耦合成 `if a.DanmakuAutoScroll && a.Pos > 0`，于是关掉跟随、当前
// 组的时间胶囊就不再变蓝；也丢了原版 currentTime 初始 0 时高亮首组的行为
// （原版 currentIndex 在 currentTime >= 0 时就取最近组，0 对应首组）。
func (a *App) danmakuCurrentIndex(groups []danmakuGroup) int {
	if len(groups) == 0 || a.Pos < 0 {
		return -1
	}
	return nearestGroup(groups, a.Pos)
}

// fmtClock 把秒格式化成弹幕时间标签的 mm:ss（原版 formatTime 用
// padStart(2, "0") 把分秒都补到两位；分钟不进位，超过 60 分就是 62:05）。
func fmtClock(sec float64) string {
	if sec < 0 || sec != sec {
		sec = 0
	}
	s := int(sec)
	return fmt.Sprintf("%02d:%02d", s/60, s%60)
}

// danmakuBody 画弹幕列表（评论列表见 repliesBody，由 drawerBody 按 tab 分派）。
// 弹幕按秒分组：组头「时间 + N 条」，组内去重、按次数排序、重复显示 ×N，
// 文字用弹幕自身颜色（太亮/太暗换对比色）——对齐原版 danmakuList。
// dmChipScroll 返回某个弹幕分组「消息列」的内滚动状态（跨帧存活）。
func (a *App) dmChipScroll(second int) *ui.ScrollState {
	if a.dmChipScrolls == nil {
		a.dmChipScrolls = map[int]*ui.ScrollState{}
	}
	sc := a.dmChipScrolls[second]
	if sc == nil {
		sc = ui.NewScrollState()
		a.dmChipScrolls[second] = sc
	}
	return sc
}

func (a *App) danmakuBody() {
	c := ui.Current()
	if len(a.Danmaku) == 0 {
		a.emptyNote("暂无弹幕")
		return
	}
	groups := a.danmakuGroups()

	// 当前组高亮：只跟播放位置走（见 danmakuCurrentIndex），与「自动跟随」
	// 开关无关；滚动另受开关约束（见下方 ScrollIntoView）。
	cur := a.danmakuCurrentIndex(groups)

	// 弹幕数据换了来源（换集 / 浏览到另一条视频）就重置虚拟列表的滚动位置与
	// 行高，否则新一集会沿用上一条的锚点。来源以 DanmakuCid（已加载数据属于
	// 谁）为准，不再看正在播放的 Track —— 抽屉跟的是浏览中那条（原版
	// videoInfo），两者可能不是同一条。
	if a.DanmakuCid != 0 && a.DanmakuCid != a.danmakuCid {
		a.danmakuList = &listState{}
		a.danmakuScroll = ui.NewScrollState()
		a.danmakuCid = a.DanmakuCid
		a.danmakuScrollIdx = -1
		a.danmakuScrollPending = false
		a.danmakuVisibleFirst, a.danmakuVisibleLast = -1, -1
		a.danmakuListReady = false
	}

	// 虚拟化：这条列表在 bba0c7c 里从 ui.List 改成了 ui.Column，之后每帧都重建
	// **所有**分组行（分组上千时是主要开销之一）。恢复 ui.List 后只建可见的
	// 十几行。
	theme := a.Theme
	// 弹幕分组行与胶囊的配色按平台选值（原版 body.platform-linux 那组覆写）：
	// 原生版主平台就是 Linux，无 backdrop-filter 时要用不透明兜底。
	linux := isLinux()
	// 弹幕分组行的列宽/间距随窗口宽度收窄（原版 .danmaku-time-group 的
	// @media (max-width: 420px)）：这一帧算一次，传给每行复用。
	row := danmakuRowLayoutFor(windowWidth())
	// 分组与消息列的 max-height 用 dvh（视口高度）：这一帧取一次。
	// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
	viewportH := c.Size().Get().Height
	// TODO(mygo 1.0): ui.List takes the items and a key in 1.0, not a *ListState: ui.List(items, func(it T) K { … }, func(it T, r ui.ListRow) { … }); what ListState held are the list's methods (.Select, .SelectMany, .FollowEnd, .RowHeight…)
	list := listRows(a.danmakuList, len(groups), func(i int) {
		a.danmakuGroupRow(groups[i], i == cur, theme, row, linux, viewportH)
	})
	list.Style(style.Width(style.Fill), style.Grow(1), style.Padding(8, 10, 16, 10)).Key(scrollKey("danmaku", a.danmakuList)).TrackScroll(a.danmakuScroll)
	a.danmakuList.bind(a.danmakuScroll)
	a.danmakuList.apply(list)
	a.danmakuList.observe(list)

	// 第一帧 List 还没有可用的 Visible()；下一帧起才启用「视口变化 =
	// 用户滚动」的判定。
	a.danmakuListReady = true
}

// danmakuGroupRow 画一个弹幕分组行（原版 .danmaku-time-group）：整行 grid
// （时间列 + 1fr 消息列）、底部 1px 分隔线；组之间没有间距，靠这条线分开。
// 列宽/间距/inline 内边距由 l 给出（宽窗 64/10/12，≤420 时 54/8/10）。
// viewportH 是窗口高度，用来算 .danmaku-time-group 的 80dvh 上限与
// .danmaku-message-list 的 calc(80dvh - 20px) 内滚动高度。
// 由 danmakuBody 的虚拟列表按需构建。
func (a *App) danmakuGroupRow(g danmakuGroup, isCur bool, t Theme, l danmakuRowLayout, linux bool, viewportH float32) {
	// TODO(mygo 1.0): .Gap(l.Gap) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
	box := ui.Row().Key(fmt.Sprintf("dmg-%d", g.Second)).Style(style.Width(style.Fill), style.Margin(2, 0), style.Gap(l.Gap), style.Align(style.Start), style.Padding(11, l.PadInline, 13))
	// 原版 `.danmaku-time-group` 是 `max-height:80dvh; overflow:hidden`：
	// 消息列的内滚动高度是 80dvh-20，再加分组上下 padding 24，会比 80dvh
	// 多 4px，原版由 overflow:hidden 裁掉；这里同样封顶并裁剪。
	if h := danmakuGroupMaxHeight(viewportH); h > 0 {
		// TODO(mygo 1.0): .MaxHeight is an attribute now: put s.MaxHeight(…) in the element's Style, given a signal or a function of the state
		box.Style(style.MaxHeight(h))
		// TODO(mygo 1.0): .Clip is an attribute now: put s.Overflow(s.Clip) in the element's Style, given a signal or a function of the state
		box.Style(style.Overflow(style.Clip))
	}
	// 悬停/当前态只改底部分隔线的颜色（原版如此，不铺底色）；原版
	// `.danmaku-time-group` 是 `transition: border-color 150ms ease`。
	sep, hoverSep, curSep := danmakuSepColors(linux)
	sepTarget := sep
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	switch {
	case isCur:
		sepTarget = curSep
	case elHovered(box, "drawer.go:3652"):
		sepTarget = hoverSep
	}
	// TODO(mygo 1.0): .InsetShadow is an attribute now: put s.Shadow(s.BoxShadow{X, Y, Blur, Spread, Color, Inset: true}) in the element's Style, given a signal or a function of the state; an element's shadows, outer and inset, are one s.Shadow(first, more…), in their order
	sepAnim := drawerFadeColorLive(box, "dmg-sep", sepTarget, danmakuBorderAnim)
	box.Style(style.Dynamic(func() style.Attr {
		return style.Shadow(style.BoxShadow{X: 0, Y: -1, Blur: 0, Spread: 0, Color: sepAnim(), Inset: true})
	}))
	box.Children(func() {
		// 左列（宽窗 64 / ≤420 时 54）：时间标签 + 「N 条」，右缘一线分隔
		//（.danmaku-time-head）。右缘用 x=-1 的内影（正 x 画的是左缘）。
		// `.danmaku-time-head` 的 border-right 是写死的 rgba(100,116,139,.14)，
		// Linux 覆写只动分组自身的 border-color，不动这条，所以它不随平台变。
		// TODO(mygo 1.0): .Width(l.Col) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .InsetShadow(style.Hex("#64748b").Alpha(0.14)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Shadow(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Style(style.Width(l.Col), style.NoShrink(true), style.Gap(4), style.Justify(style.Center), style.Align(style.Start), style.Shadow(style.BoxShadow{X: -1, Y: 0, Blur: 0, Spread: 0, Color: style.Hex("#64748b").Alpha(0.14), Inset: true})).Children(func() {
			lbl := numericText(fmtClock(float64(g.Second))).Style(style.FontSize(13), style.FontWeight(700), style.Height(danmakuLabelHeight), style.Padding(0, 5), style.Radius(6))
			// 当前组：时间标签变实心蓝胶囊（原版 .is-current 的 label）。
			// 原版 `.danmaku-time-label` 的
			// `transition: background-color 140ms ease, color 140ms ease`——
			// 底色 / 墨色都走过渡（阴影无动画通道，当帧切换）。
			labelBG := style.Transparent
			labelInk := style.Hex("#334155")
			if isCur {
				labelBG = style.Hex("#0284c7")
				labelInk = style.Hex("#ffffff")
			}
			labelBGAnim := drawerFadeColorLive(lbl, fmt.Sprintf("dmg-label-bg:%d", g.Second), labelBG, drawerFadeAnim)
			labelInkAnim := drawerFadeColorLive(lbl, "dmg-label-ink", labelInk, drawerFadeAnim)
			lbl.Style(style.Background(labelBGAnim), style.TextColor(func() style.Color {
				return a.Theme.text(labelInkAnim())
			}))
			if isCur {
				lbl.Style(style.Shadow(style.BoxShadow{X: 0, Y: 1, Blur: 0, Spread: 0, Color: style.Hex("#ffffff").Alpha(0.28), Inset: true}), style.Shadow(style.BoxShadow{X: 0, Y: 2, Blur: 7, Spread: 0, Color: style.Hex("#0284c7").Alpha(0.22)}))
			}
			// .danmaku-time-total：11px #64748b（当前组转蓝加粗），
			// `line-height:1.2`（11×1.2=13.2）由显式盒高 + 字形上移复现，
			// 否则框架的自然行盒（约 17）会把左列撑高约 4px。
			// TODO(mygo 1.0): .TextColor(a.Theme.text(style.Hex("#64748b"))) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			tot := ui.Textf("%d 条", g.TotalCount).Style(style.FontSize(11), style.TextColor(a.Theme.text(style.Hex("#64748b"))), style.Height(danmakuTotalHeight), style.Padding(danmakuTotalShift, 0, 0, 0))
			if isCur {
				// TODO(mygo 1.0): .FontWeight is an attribute now: put s.FontWeight(…) in the element's Style, given a signal or a function of the state
				// TODO(mygo 1.0): .TextColor is an attribute now: put s.TextColor(…) in the element's Style, given a signal or a function of the state
				tot.Style(style.TextColor(a.Theme.text(style.Hex("#0369a1"))), style.FontWeight(700))
			}
		})

		// 右列：消息横排换行的一串小胶囊（.danmaku-message-list，
		// align-items/align-content 都是 center）。原版给这列
		// `max-height: calc(80dvh - 20px); overflow-y: auto`：同一秒弹幕很多时
		// 在分组内滚动，而不是把整行无限拉长（此前原生版就是后者）。
		// TODO(mygo 1.0): .MaxHeight(danmakuMessageListMaxHeight(viewportH)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.MaxHeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.ScrollView().Key(fmt.Sprintf("scroll:dmchip:%d", g.Second)).TrackScroll(a.dmChipScroll(g.Second)).Style(style.Grow(1), style.MinWidth(0), style.MaxHeight(danmakuMessageListMaxHeight(viewportH))).Children(func() {
			ui.Row().Style(style.Wrap(true), style.Gap(6), style.Align(style.Center), style.AlignContent(style.Center)).Children(func() {
				for _, e := range g.Entries {
					// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
					paint := danmakuChipPaint(isCur, elHovered(box, "drawer.go:3704"), linux)
					if a.Theme.Mode == "dark" {
						paint.BG, paint.Border, paint.Inset = a.Theme.Glass, a.Theme.GlassBorder, a.Theme.Highlight
					}
					chip := ui.Row().Key(fmt.Sprintf("dmg-%d-%s", g.Second, e.Text)).
						Style(style.Height(27), style.MinWidth(32), style.Padding(3, 7, 3, 9), style.Gap(5), style.Radius(8), style.Align(style.Center))
					// 原版是白色半透明小胶囊（无 backdrop-filter）：填充而非真玻璃。
					// 原版 `.danmaku-message-row` 的
					// `transition: background-color/border-color 140ms ease`。
					// TODO(mygo 1.0): .Shadow is an attribute now: put s.Shadow(s.BoxShadow{X, Y, Blur, Spread, Color}) in the element's Style, given a signal or a function of the state; an element's shadows, outer and inset, are one s.Shadow(first, more…), in their order
					// TODO(mygo 1.0): .InsetShadow is an attribute now: put s.Shadow(s.BoxShadow{X, Y, Blur, Spread, Color, Inset: true}) in the element's Style, given a signal or a function of the state; an element's shadows, outer and inset, are one s.Shadow(first, more…), in their order
					// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
					// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
					chip.Style(style.Background(drawerFadeColorLive(chip, "dmg-chip-bg", paint.BG, drawerFadeAnim)), style.BorderWidth(1), style.BorderColor(drawerFadeColorLive(chip, "dmg-chip-border", paint.Border, drawerFadeAnim)), style.Shadow(style.BoxShadow{X: 0, Y: 1, Blur: 0, Spread: 0, Color: paint.Inset, Inset: true}), style.Shadow(style.BoxShadow{X: 0, Y: 2, Blur: paint.ShadowBlur, Spread: 0, Color: paint.Shadow}))
					chip.Children(func() {
						// 原版 `.danmaku-message-text` 的文字层**没有底色**，白底只该来自
						// 胶囊本体（.danmaku-message-row 的 white .48 / Linux .9）。
						//
						// 但也确实有一条柔光阴影：`text-shadow: 0 1px 1px
						// rgba(255,255,255,.68)`（globals.css:4535）。此前用「白 .68 Absolute
						// **矩形**垫底」模拟它（见 4408e18），在胶囊里显出一块方形白底 ——
						// 用户报「弹幕文字默认白底，没有必要」，那条矩形被删掉了，阴影
						// 也跟着一起没了（残留差异）。
						//
						// 这里用与 CSS 同义的画法补回来：**字形的一份白色副本**下移 1px，
						// 由元素自己的 `.Draw` 在字形**之前**绘制（框架的 `.Draw` 先于本
						// 元素的字形，正好是 text-shadow 的层序）——只有字形轮廓外那 1px
						// 的偏移露出白，不再是矩形白底。
						danmakuText(e.Text, danmakuListInk(e.Color, a.Theme.Mode == "dark"))
						if e.Count > 1 {
							// .danmaku-repeat-count：小蓝胶囊 ×N。
							// 原版 height:18px; line-height:16px；框架自然行盒约 15px，
							// 显式 Height + Translate 压回原版高度。
							numericText(fmt.Sprintf("×%d", e.Count)).Style(style.FontSize(10), style.FontWeight(700), style.TextColor(a.Theme.text(style.Hex("#0369a1"))), style.Height(danmakuRepeatCountHeight), style.Padding(danmakuRepeatCountShift, 5, 0, 5), style.Radius(7), style.MinWidth(24), style.Background(a.Theme.surface(style.Hex("#e0f2fe").Alpha(0.70), "#1b4058", .94)), style.BorderWidth(1), style.BorderColor(t.Blue.Alpha(0.20)))
						}
					})
					// 点一条弹幕跳到它出现的时间（原版没有，但弹幕播放器都这么做）。
					// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
					chip.OnClick(func() {

						if a.Act.Seek != nil {
							a.Act.Seek(float64(g.Second))

						}

					})
				}
			})
		})
	})
}

// danmakuTextFont 是弹幕文字的字体（原版 `.danmaku-message-text`：13px / 650）。
var danmakuTextFont = fontOf(13, 650)

// danmakuTextLineH 是弹幕文字的行盒高（原版 `.danmaku-message-text` 的
// `line-height: 18px`）。
const danmakuTextLineH = 18

// danmakuText 画一条弹幕文字（原版 `.danmaku-message-text`：13px / 650 /
// line-height 18px / single-line）。
//
// 用户 2026-10-18 晚间再次报「弹幕文字默认白底」：原版 CSS 里文字本身**没有**
// background，白底只该来自胶囊本体 `.danmaku-message-row`；此前为了还原
// `text-shadow: 0 1px 1px rgba(255,255,255,.68)` 在文字下面垫的那层白色柔光
// 副本，在浅色玻璃上看起来就是文字自带的白底（用户看到的「白色背景」）。
// 用户明确要求去掉，这里恢复成**单层普通文字**：没有白层、没有阴影副本、
// 没有透明占位，墨色由调用点给（danmakuListInk）。
func danmakuText(s string, ink style.Color) ui.Element {
	// TODO(mygo 1.0): .FontSize(danmakuTextFont.Size) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .FontWeight(danmakuTextFont.Weight) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontWeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	return ui.Text(s).Style(style.FontSize(danmakuTextFont.Size), style.FontWeight(style.Weight(
		danmakuTextFont.Weight)), style.FixedLineHeight(danmakuTextLineH), style.TextColor(ink))
}

// danmakuSepColors 给出弹幕分组行分隔线（.danmaku-time-group 的 border-bottom）
// 在基础 / 悬停 / 当前组三态下的颜色。
//
// 原版对 Linux 有一组覆写（body.platform-linux .danmaku-time-group）：
// 基础 rgba(100,116,139,.18)、当前组 rgba(2,132,199,.34)。注意 Linux 下悬停
// **不改**分隔线：`.danmaku-time-group:hover` 的蓝线特异度是 (0,2,0)，被
// `body.platform-linux .danmaku-time-group` (0,2,1) 盖掉 —— 原版如此（悬停反馈
// 改由胶囊底色承担），这里如实照搬。
//
// 其它平台：基础 rgba(100,116,139,.14)、悬停 sky-500 rgba(14,165,233,.24)、
// 当前组 studio-blue rgba(2,132,199,.30)。
func danmakuSepColors(linux bool) (base, hover, cur style.Color) {
	if linux {
		base = style.Hex("#64748b").Alpha(0.18)
		return base, base, style.Hex("#0284c7").Alpha(0.34)
	}
	return style.Hex("#64748b").Alpha(0.14),
		style.Hex("#0ea5e9").Alpha(0.24),
		style.Hex("#0284c7").Alpha(0.30)
}

// chipPaint 是一种弹幕小胶囊（.danmaku-message-row）的底色 / 边 / 内高光 / 投影。
type chipPaint struct {
	BG, Border, Inset, Shadow style.Color
	ShadowBlur                float32
}

// danmakuChipPaint 返回弹幕小胶囊在某状态下的配色，逐条对应原版
// globals.css 里 .danmaku-message-row 的规则：
//
//	基础        底 rgba(255,255,255,.48) 边 .52 内高光 .72 投影 15,23,42 .045
//	:hover      底 rgba(255,255,255,.58) 边 .68（比基础**更实**，不是更淡）
//	.is-current 底 rgba(240,249,255,.76) 边 rgba(14,165,233,.48) 投影 2,132,199 .1
//
// 之前悬停写成白 .22（比基础 .42 更淡），当前组又用了饱和的 rgba(14,165,233,.2)
// —— 两个状态都与原版相反（悬停该变实、当前组该是极淡的蓝白）。
//
// linux 为真时叠上原版 `body.platform-linux .danmaku-message-row` 那条覆写：
// 底换近乎不透明的白 .9、边换 slate-400 .28、box-shadow none（Linux 没有
// backdrop-filter，不透明底才读得清，原版自己就这么兜底）。悬停态走
// `.danmaku-time-group:hover .danmaku-message-row`，特异度 (0,3,0) 高于 Linux
// 规则的 (0,2,1)，所以底/边盖回白 .58 / 白 .68，但 box-shadow 仍归 Linux 的
// none；is-current 也是 (0,3,0)，Linux 下与其它平台完全一样。
func danmakuChipPaint(isCur, hovered, linux bool) chipPaint {
	const white = "#ffffff"
	switch {
	case isCur:
		return chipPaint{
			BG:         style.Hex("#f0f9ff").Alpha(0.76),
			Border:     style.Hex("#0ea5e9").Alpha(0.48),
			Inset:      style.Hex(white).Alpha(0.82),
			Shadow:     style.Hex("#0284c7").Alpha(0.10),
			ShadowBlur: 7,
		}
	case hovered:
		p := chipPaint{
			BG:         style.Hex(white).Alpha(0.58),
			Border:     style.Hex(white).Alpha(0.68),
			Inset:      style.Hex(white).Alpha(0.72),
			Shadow:     style.Hex("#0f172a").Alpha(0.045),
			ShadowBlur: 6,
		}
		if linux {
			// box-shadow: none —— 内高光与投影都去掉。
			p.Inset, p.Shadow, p.ShadowBlur = style.Transparent, style.Transparent, 0
		}
		return p
	default:
		p := chipPaint{
			BG:         style.Hex(white).Alpha(0.48),
			Border:     style.Hex(white).Alpha(0.52),
			Inset:      style.Hex(white).Alpha(0.72),
			Shadow:     style.Hex("#0f172a").Alpha(0.045),
			ShadowBlur: 6,
		}
		if linux {
			// 底白 .9、边 slate-400 .28、box-shadow none。
			p.BG = style.Hex(white).Alpha(0.90)
			p.Border = style.Hex("#94a3b8").Alpha(0.28)
			p.Inset, p.Shadow, p.ShadowBlur = style.Transparent, style.Transparent, 0
		}
		return p
	}
}

// 评论列表的配色。原版把 HeroUI 的 default 调色板整套覆写成 slate 系
// （globals.css 里 [data-slot="wrapper"] .text-default-*），取名与选择器对齐：
//
//	replyInkName  昵称            .text-default-700 → #0f172a（字重 600）
//	replyInkMeta  时间/点赞/更多   .text-xs.text-default-400 → #64748b
//	              （基础 .text-default-400 是 #475569，但 .text-xs 那条更特异）
//	replyInkBody  正文            .leading-relaxed → #142033
//	replyInkPrim  楼中楼昵称      .text-primary-500 → #0284c7（字重 600）
//	replyInkSub   楼中楼正文      .text-default-600 → #1e293b
//	replyInkMuted 空态/加载中     .text-center.text-default-400 → #94a3b8
const (
	replyInkName  = "#0f172a"
	replyInkMeta  = "#64748b"
	replyInkBody  = "#142033"
	replyInkPrim  = "#0284c7"
	replyInkSub   = "#1e293b"
	replyInkMuted = "#94a3b8"
)

// replyMetaText 是评论用户名下方的「Lv.N · 时间」（原版恒带 Lv，0 级也显示）。
func replyMetaText(level int, when string) string {
	return fmt.Sprintf("Lv.%d · %s", level, when)
}

// commentTimeLocation 是评论时间格式化用的时区。原版是 webview 里的
// `new Date(ts*1000).toLocaleString("zh-CN")`，跟着**机器所在时区**走，
// 这里同样取本机时区。声明成变量是为了让测试能钉在一个固定时区断言
// （CI 的 runner 是 UTC，不钉就会假红，见 danmaku_test.go 的
// TestFormatCommentTime）。
var commentTimeLocation = time.Local

// FormatCommentTime 把评论发送时间（unix 秒）格式化成原版 danmakuList 的
// formatDate：`new Date(timestamp * 1000).toLocaleString("zh-CN")`。
//
// zh-CN 的 toLocaleString 长这样：`2023/11/15 06:13:20`——年/月/日之间用 `/`，
// 月与日**不补零**，时/分/秒补到两位并带秒。此前用
// `time.Format("2006-01-02 15:04")`，分隔符、补零、缺秒三处都与原版不同。
func FormatCommentTime(sec int64) string {
	t := time.Unix(sec, 0).In(commentTimeLocation)
	return fmt.Sprintf("%d/%d/%d %02d:%02d:%02d",
		t.Year(), int(t.Month()), t.Day(), t.Hour(), t.Minute(), t.Second())
}

// repliesBody 画评论列表（原版 danmakuList 的评论 tab）：玻璃卡片行 + 楼中楼
// 预览，滚到底自动加载下一页（原版 handleScroll，不是「加载更多」按钮）。
//
// 用 mygo 的虚拟化 ui.List 当滚动容器（只建可见的十几行）。此前这里是
// ui.Scroll + ui.Column 逐行构建：抽屉里驻留到上限的 120 行每帧全建一遍
// （头像、玻璃卡片、楼中楼），滚动时是主要开销；与弹幕列表 / 卡片网格同一机制。
// 行键取评论身份（见 commentKey），滑动窗口从头部释放已读那批时锚点行跟着
// 挪下标，视口停在原评论上不跳（见 main.go 的 retainComments）。
func (a *App) repliesBody() {
	c := ui.Current()
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if len(a.Comments) == 0 {
		// 清空（刷新 / 换视频）时把虚拟列表也复位，下一批评论从顶部开始，
		// 不沿用上一批的行锚点。
		// TODO(mygo 1.0): ui.ListState is gone: List takes items, a key and a row function; selection is a *ui.Signal[K] or a *ui.Set[K]
		a.repliesList = &listState{}
		a.repliesSrc = nil
		l := a.ListFor(a.Drawer)
		a.holdScrollBody(l)
		// 原版 .danmaku-scroll-area 的 padding 是 8px 10px 16px 10px
		// （上下不对称，底部多留 16 给最后一行）。
		ui.ScrollView().Style(style.Width(style.Fill), style.Grow(1), style.Padding(8, 10, 16, 10)).Key(scrollKey("replies-body", l)).TrackScroll(l.Scroll).Children(func() {
			switch {
			case a.RepliesLoading:
				a.emptyNote("评论加载中…")
			case a.RepliesLoadErr:
				message := a.RepliesError
				if message == "" {
					message = "评论加载失败，请重试"
				}
				a.emptyNote(message)
				a.commentLoadRetry(1)
			default:
				a.emptyNote("暂无评论")
			}
		})
		return
	}
	// 接口按热度分页，必须保持它的顺序。每次追加后再按发布时间全表排序，
	// 会把新页插到正在阅读的旧页中，也会让末行始终是同一条旧评论。
	comments := a.Comments

	// 评论数据换了来源（换集 / 浏览到另一条视频）就重置虚拟列表的滚动位置与
	// 行锚点，否则新一集会沿用上一条的锚点。来源以 ReplyOid（已加载评论属于
	// 谁）为准，不再看正在播放的 Track。
	if a.ReplyOid != 0 && a.ReplyOid != a.repliesCid {
		a.repliesList = &listState{}
		a.repliesCid = a.ReplyOid
		a.repliesSrc = nil
	}
	repliesChanged := !sameSlice(a.repliesSrc, comments)

	if repliesChanged {
		// 数据整批变化（翻页前插 / 封顶裁头）：按行键把视口钉回原来首行那条。
		if a.repliesAnchor != nil && a.repliesAnchorIdx >= 0 {
			for i := range comments {
				if keyEqual(a.repliesAnchor, commentKeyFor(comments[i])) {
					if i != a.repliesAnchorIdx {
						a.repliesList.ScrollToRowAt(i)
					}
					break
				}
			}
		}
		a.repliesSrc, a.repliesChangedAt = comments, c.Now()
	}
	// Visible 在布局后才更新。封顶裁头时行数不变，本帧读到的仍是旧底部，
	// 不能据此立即再翻页；同一帧的额外 build pass 也要等下一帧。
	layoutPending := a.repliesChangedAt.Equal(c.Now())
	if layoutPending {
		// 数据这一帧刚换：要再走一帧，等 List 布局完把新的可见范围写回来，
		// 才能判断要不要继续加载下一页 / 保住锚点。
		a.markFramePending()
	}
	st := a.repliesList
	st.key = func(r int) any {
		if r < len(a.Comments) {
			cm := a.Comments[r]
			return commentKey{user: cm.User, sendTime: cm.SendTime, content: cm.Content}
		}
		return "comments-footer"
	}
	// 底部始终保留同一高度，加载/失败/空闲只切内容。否则用户在请求期间
	// 滚到底，提示行一消失就会缩短滚动范围，视口被向上夹回约 32px。
	n := len(comments)
	list := listRows(st, n+1, func(r int) {
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if r == n {
			ui.Row().Style(style.Width(style.Fill), style.Height(38), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
				if a.RepliesLoadErr {
					a.commentLoadRetry(a.ReplyPage + 1)
				} else if a.RepliesLoading {
					loadingH, loadingShift := textLineBox(12, textXsLH)
					// TODO(mygo 1.0): .TextColor(a.Theme.text(style.Hex(replyInkMuted))) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Height(loadingH) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Padding(loadingShift) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text("加载中...").Style(style.FontSize(12), style.TextColor(a.Theme.text(style.Hex(replyInkMuted))), style.Height(loadingH), style.Padding(loadingShift, 0, 0, 0))
				}
			})
			return
		}
		a.commentRow(comments[r])
	})
	list.Style(style.Width(style.Fill), style.Grow(1), style.Padding(8, 10, 16, 10)).Key(scrollKey("replies", st)).TrackScroll(a.repliesScroll)
	st.bind(a.repliesScroll)
	st.apply(list)
	st.observe(list)

}

// 首屏与续页共用重试入口；失败不再被伪装成「暂无评论」。
func (a *App) commentLoadRetry(page int) {
	b := ui.ButtonBase().Key("comments-load-retry").Style(style.Width(style.Fill), style.Height(38), style.Align(style.Center), style.Justify(style.Center)).Label("加载失败，点击重试").Tooltip(a.RepliesError)
	b.Children(func() {
		// TODO(mygo 1.0): .TextColor(a.Theme.Blue) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text("加载失败，点击重试").Style(style.FontSize(13), style.TextColor(a.Theme.Blue))
	})
	// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
	b.OnClick(func() {

		if !a.RepliesLoading && a.Act.LoadComments != nil {
			a.Act.LoadComments(page)

		}

	})
}

// commentKey 是一条评论在虚拟列表里的身份（用户 + 发送时间 + 正文）。滑动
// 窗口从头部释放已读那批后，同一条评论的下标变了但键不变，ui.List 据此把
// 锚点行移位（heights.shift），视口停在原评论上。
type commentKey struct {
	user     string
	sendTime int64
	content  string
}

// keyEqual 比较两个行键（commentKey 是结构体，可直接比较）。
func keyEqual(a, b any) bool { return a == b }

// commentKeyFor 是评论行的稳定键（用户 + 发布时间 + 内容）。
func commentKeyFor(cm Comment) commentKey {
	return commentKey{user: cm.User, sendTime: cm.SendTime, content: cm.Content}
}

// canLoadMoreComments 在末行可见时续页，短列表不够一屏也继续填屏。
// Loading 拦住并发请求，调用方的 RepliesLoadErr 拦住失败后的逐帧重试。
func canLoadMoreComments(hasMore, loading bool, first, last, rows int) bool {
	if !hasMore || loading || rows <= 0 {
		return false
	}
	return last >= rows-1
}

// commentRow 画一行评论（原版 danmakuList 评论 tab 的卡片行）：32 圆头像 +
// 昵称 / 「Lv.N · 时间」、正文、点赞数、楼中楼预览。由 repliesBody 的虚拟列表
// 按需构建。
//
// 外层盒吃原版卡片的 `margin: 4px 6px`（用 Padding 而非 Margin）：ui.List 给
// 行根的宽度恒为内容宽（layoutBox(r.e, cw, …)），行根再 `FillWidth()` 就是
// cw，叠上 margin 会**溢出**右侧（原版块级 div 的 margin 会从宽度里扣）。
// 卡片因此会比原版宽 12px、右缘探进 6px（原版右缘离滚动区内容边 6px，
// 原生版探到 -6px）。外层盒吃内边距、卡片 FillWidth，宽度就与原版一致，
// 垂直间距不变（4 + 卡片 + 4）。
func (a *App) commentRow(cm Comment) {
	// 外层虚拟行已有稳定身份，不再把会随裁头变化的下标写进子树 key。
	ui.Column().Style(style.Width(style.Fill), style.Padding(4, 6)).
		Children(func() { a.commentCard(cm) })
}

// commentCard 是评论行的玻璃卡片本体（原版 `.py-2.px-8.border-b` 被 globals.css
// 覆写后的样子）：圆角 10、白 32% 底 + 32% 白边 + 顶部内高光。
func (a *App) commentCard(cm Comment) {
	row := ui.Column().Style(style.Width(style.Fill), style.Padding(8, 32), style.Gap(8), style.Radius(10))
	// 悬停换底 / 换边：原版 `.py-2.px-8.border-b` 的
	// `transition: background-color .14s ease, border-color .14s ease,
	// box-shadow .14s ease`——底与边走 140ms 过渡（阴影无逐通道
	// 动画，仍当帧切换）。
	targetBG := style.Hex("#ffffff").Alpha(0.32)
	targetBorder := style.Hex("#ffffff").Alpha(0.32)
	inset := style.Hex("#ffffff").Alpha(0.42)
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	hovered := elHovered(row, "drawer.go:4066")
	if hovered {
		// :hover 底更实、边转蓝，抬起一层淡投影。
		targetBG = style.Hex("#ffffff").Alpha(0.58)
		targetBorder = style.Hex("#0ea5e9").Alpha(0.22)
		inset = style.Hex("#ffffff").Alpha(0.58)
	}
	if a.Theme.Mode == "dark" {
		targetBG, targetBorder, inset = pick(hovered, a.Theme.GlassHover, a.Theme.Glass), a.Theme.GlassBorder, a.Theme.Highlight
	}
	// TODO(mygo 1.0): .InsetShadow is an attribute now: put s.Shadow(s.BoxShadow{X, Y, Blur, Spread, Color, Inset: true}) in the element's Style, given a signal or a function of the state; an element's shadows, outer and inset, are one s.Shadow(first, more…), in their order
	// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
	row.Style(style.Background(drawerFadeColorLive(row, "cm-row-bg:"+cm.User+cm.Content, targetBG, drawerFadeAnim)), style.BorderWidth(1), style.BorderColor(drawerFadeColorLive(row, "cm-row-border:"+cm.User+cm.Content, targetBorder, drawerFadeAnim)), style.Shadow(style.BoxShadow{X: 0, Y: 1, Blur: 0, Spread: 0, Color: inset, Inset: true}))
	if hovered {
		// TODO(mygo 1.0): .Shadow is an attribute now: put s.Shadow(s.BoxShadow{X, Y, Blur, Spread, Color}) in the element's Style, given a signal or a function of the state; an element's shadows, outer and inset, are one s.Shadow(first, more…), in their order
		row.Style(style.Shadow(style.BoxShadow{X: 0, Y: 5, Blur: 14, Spread: 0, Color: style.Hex("#0f172a").Alpha(0.06)}))
	}
	// 评论行内各段文本按原版的 Tailwind / HeroUI 字号类压回行盒：
	// 昵称 text-sm（14/20），「Lv.N · 时间」/ 点赞数 / 「查看更多回复...」/
	// 「加载中...」/ 楼中楼昵称都是 text-xs（12/16）。框架把行盒夹在
	// max(指定行高, ascent+descent) 之上（14px→22、12px→18），不压的话
	// 用户名两行高 40（原版 36）把整行从 36 撑到 40（头像只有 32）。
	// 见 linebox.go 的 textSmLH / textXsLH。
	nameH, nameShift := textLineBox(14, textSmLH)
	metaH, metaShift := textLineBox(12, textXsLH)
	row.Children(func() {
		// 用户行：32 圆头像 + 昵称 / 「Lv.N · 时间」。
		ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
			// 原版 .bg-default-200 有两条覆写，后者生效：rgba(203,213,225,.6)。
			// TODO(mygo 1.0): .Background(style.Hex("#cbd5e1").Alpha(0.6)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			face := ui.Box().Style(style.Width(32), style.Height(32), style.NoShrink(true), style.Radius(RadiusPill), style.Background(style.Hex("#cbd5e1").Alpha(0.6)), style.Overflow(style.Clip))
			face.Children(func() {
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if bmp := a.Images.Bitmap(cm.Avatar, imagecache.WidthAvatar); bmp != nil {
					ui.Image(bmp).Fit(ui.Cover).Style(style.Width(style.Fill), style.Height(style.Fill))
				} else if ph := placeholderCoverFor(a.Theme); ph != nil {
					// 原版 danmakuList.tsx:302 的 getMemberInfo：无 face 时
					// face="/default-avatar.png"（该图 404 → RetryImg onError 退
					// /cover.png）。这里同退占位图，不再只铺一层底色。
					ui.Image(ph).Fit(ui.Cover).Style(style.Width(style.Fill), style.Height(style.Fill))
				}
			})
			// 昵称 / 「Lv.N · 时间」两行行盒（见 commentRow 顶部）。
			ui.Column().Children(func() {
				// TODO(mygo 1.0): .TextColor(a.Theme.text(style.Hex(replyInkName))) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Height(nameH) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Padding(nameShift) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(cm.User).Style(style.FontSize(14), style.FontWeight(600), style.TextColor(a.Theme.text(style.Hex(replyInkName))), style.SingleLine(true), style.Height(nameH), style.Padding(nameShift, 0, 0, 0))
				// text-xs text-default-400 → #64748b（见 replyInkMeta）。
				// TODO(mygo 1.0): .TextColor(a.Theme.text(style.Hex(replyInkMeta))) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Height(metaH) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Padding(metaShift) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(replyMetaText(cm.Level, cm.Time)).Style(style.FontSize(12), style.TextColor(a.Theme.text(style.Hex(replyInkMeta))), style.SingleLine(true), style.Height(metaH), style.Padding(metaShift, 0, 0, 0))
			})
		})
		// 正文区左缩进 40（原版 pl-10，与头像同宽）。
		ui.Column().Style(style.Padding(0, 0, 0, 40)).Children(func() {
			// text-sm leading-relaxed → 14.5px / line-height 1.72 / #142033
			//（globals.css 的 `[data-slot="wrapper"] .leading-relaxed` 把
			// text-sm 的 14px/1.625 覆写成 14.5px/1.72，行高 24.94）。原版正文
			// <p> 没有行数上限（globals.css 只给标题/简介挂 -webkit-line-clamp），
			// 长评论整段铺开。行高必须显式给：框架默认取字体自然行盒（14.5px
			// 时约 22），比原版的 24.94 每行少约 3px，多行评论会明显更挤。
			// TODO(mygo 1.0): .TextColor(a.Theme.text(style.Hex(replyInkBody))) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(cm.Content).Style(style.FontSize(14.5), style.LineHeight(1.72), style.TextColor(a.Theme.text(style.Hex(replyInkBody))))
			if cm.Likes > 0 {
				// .mt-1.text-xs → 12/16。
				// TODO(mygo 1.0): .TextColor(a.Theme.text(style.Hex(replyInkMeta))) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Height(metaH) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Padding(metaShift) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Textf("👍 %d", cm.Likes).Style(style.FontSize(12), style.Margin(4, 0, 0, 0), style.TextColor(a.Theme.text(style.Hex(replyInkMeta))), style.Height(metaH), style.Padding(metaShift, 0, 0, 0))
			}
			// 楼中楼：mt-2 pl-3 + 左侧 2px 分隔线（border-default-200 → 灰蓝 .25）。
			if len(cm.Replies) > 0 {
				// TODO(mygo 1.0): .InsetShadow(style.Hex("#64748b").Alpha(0.25)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Shadow(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Column().Style(style.Margin(8, 0, 0, 0), style.Padding(0, 0, 0, 12), style.Gap(8), style.Shadow(style.BoxShadow{X: 2, Y: 0, Blur: 0, Spread: 0, Color: style.Hex("#64748b").Alpha(0.25), Inset: true})).Children(func() {
					for j, rp := range cm.Replies {
						ui.Row().Key(fmt.Sprintf("reply-%d", j)).
							Style(style.Width(style.Fill), style.Gap(replyFirstLinePad), style.Align(style.Start)).Children(func() {
							// .text-primary-500 同时覆写成 600 字重。昵称有 Shrink(0)、
							// 不参与换行（自然宽即单行），可以安全地压行盒；正文可换行，
							// 行距由框架逐行决定、压不下去，改自绘逐行落点（见 replyBody）。
							// TODO(mygo 1.0): .TextColor(a.Theme.text(style.Hex(replyInkPrim))) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .Height(metaH) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .Padding(metaShift) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text(rp.User+":").Style(style.FontSize(12), style.FontWeight(600), style.TextColor(a.Theme.text(style.Hex(replyInkPrim))), style.NoShrink(true), style.Height(metaH), style.Padding(metaShift, 0, 0, 0))
							a.replyBody(rp)
						})
					}
					if cm.RepliesMore || len(cm.Replies) >= 3 {
						// .text-xs.text-default-400，悬停转 .text-primary-500。
						// TODO(mygo 1.0): .TextColor(a.Theme.text(style.Hex(replyInkMeta))) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Height(metaH) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Padding(metaShift) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						more := ui.Text("查看更多回复...").Style(style.FontSize(12), style.TextColor(a.Theme.text(style.Hex(replyInkMeta))), style.Height(metaH), style.Padding(metaShift, 0, 0, 0))
						// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
						if elHovered(more, "drawer.go:4165") {
							// TODO(mygo 1.0): .TextColor is an attribute now: put s.TextColor(…) in the element's Style, given a signal or a function of the state
							more.Style(style.TextColor(a.Theme.text(style.Hex(replyInkPrim))))
						}
					}
				})
			}
		})
	})
}

// replyFont 是楼中楼正文的字体：原版 `<span className="ml-1 …">` 继承外层
// `div.text-xs` → 12px、字重 400。
var replyFont = fontOf(12, 0)

// replyMaxLines 是楼中楼正文的行数上限。原版 `<span>` 没有任何行数截断
// （globals.css 只给标题/简介/迷你标题挂 -webkit-line-clamp），这里给一个足够
// 大的数，让 wrapTextLines 只负责折行、不做省略号截断（它要求 maxLines > 0）。
const replyMaxLines = 1 << 20

// replyLinePitch 是楼中楼正文的**像素**行距：原版 Tailwind `text-xs` 是
// 12px / 16px 行高，即每行 16px（textXsLH 是倍数 16/12，乘回字号才是像素）。
var replyLinePitch = textXsLH * replyFont.Size

// replyBodyChrome 是楼中楼正文宽度链上**除昵称以外**的固定内边距之和（DIP）。
// 抽屉面板铺满整窗，正文列宽可以从窗口宽度按这条链算出来：
//
//	抽屉面板（只 top 布局边）    -0
//	List.Padding(0,10)        -20
//	评论行外层 Padding(0,6)    -12
//	评论卡 Border(1)           -2
//	评论卡 Padding(0,32)       -64
//	正文列 Padding(0,0,0,40)   -40
//	楼中楼列 Padding(0,0,0,12) -12
//	行 Gap(4)                   -4
//
// （面板原先满四边 `Border(1)` 会吃掉左右各 1px，现改为「只 top 布局边 +
// 全圈不占布局的聚光描边」后不再计入。评论行外层的横向内边距就是原版卡片的
// `margin: 4px 6px`，见 commentRow。）
const replyBodyChrome = 20 + 12 + 2 + 64 + 40 + 12 + 4

// replyBodyWidthFor 是楼中楼正文的**首行**可用宽（DIP），也是原生版行里
// body 盒的实宽：窗口宽减去 replyBodyChrome，再减去昵称的实测宽。原版首行
// 接着昵称（两个 inline span），可用宽正是「容器宽 − 昵称宽 − 4」；原生版把
// body 盒（Grow(1)）放在昵称 + `Gap(4)` 之后，其左缘 = 昵称右缘 + 4，盒宽恰好
// 就是同一个值 —— 首行在盒内从盒左缘起、用盒整宽，逐值吻合。
//
// 框架的布局期拿不到「本帧可用宽」（Context 只暴露 MeasureText，见 home.go
// videoInfo 的同类说明），而多行文本的行距由框架逐行决定、盒高压不下去
// （linebox.go），只能自绘逐行落点（multilinetext.go）—— 自绘要在**布局期**
// 知道折行数，所以用这条与布局同源的算式代替实测宽。
// TestReplyBodyWidthMatchesLayout 钉住它与实际盒宽逐值相等。
func replyBodyWidthFor(winW float32, user string) float32 {
	return winW - replyBodyChrome - textWidth(user+":", fontOf(12, 600))
}

// replyFirstLinePad 是「昵称:」与正文首行之间的间距（原版第二个 span 的
// `ml-1`，即 4px；原生版用行容器的 `Gap(4)` 实现）。
const replyFirstLinePad = 4

// replyRestWidthFor 是正文**续行**的可用宽：原版续行从容器左缘起、用整行
// （两个 inline span 的 inline 流，续行没有悬挂缩进）。它比首行宽多出
// 「昵称宽 + 4」那一截。
func replyRestWidthFor(winW float32, user string) float32 {
	return replyBodyWidthFor(winW, user) + textWidth(user+":", fontOf(12, 600)) + replyFirstLinePad
}

// replyLines 折出楼中楼正文的每一行：**悬挂缩进**（首行被昵称挤窄、续行用整行），
// 复现原版 danmakuList.tsx:375-380 两个 inline span 的 inline 流。
func replyLines(winW float32, rp Comment) []string {
	return wrapHangingLines(rp.Content, replyFont,
		replyBodyWidthFor(winW, rp.User), replyRestWidthFor(winW, rp.User), replyMaxLines)
}

// replyBody 画楼中楼正文（原版 danmakuList.tsx:379 的第二个 span）：12px 的
// 多行文本，原版行高是 Tailwind `text-xs` 的 16px。框架的自然行盒是 18，
// `LineHeight` 只能把行距放大、压不下去（linebox.go），所以自绘逐行落点
// （行距 replyLinePitch = 16，断行仍交给框架）。盒高 = 折行数 × 16。
//
// 折行按**悬挂缩进**：原版正文与昵称同处一个段落（两个 inline span），首行
// 接着昵称、被昵称挤窄，续行从容器左缘起用整行；此前用 Row(Gap(4)) + Grow(1)
// 把正文与昵称分开，正文盒整列左缘对齐昵称右缘，**续行也带悬挂缩进**
// （残留差异）。这里让首行在盒内从盒左缘起（= 昵称右缘 + 4），续行向左回退到
// 容器左缘（盒左缘 − 昵称宽 − 4）、用整行宽。
func (a *App) replyBody(rp Comment) {
	winW := windowWidth()
	name := rp.User + ":"
	nameW := textWidth(name, fontOf(12, 600))
	lines := replyLines(winW, rp)
	// TODO(mygo 1.0): .Height(float32(len(lines)) * replyLinePitch) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	box := ui.Box().Style(style.Grow(1), style.MinWidth(0), style.Height(float32(len(lines))*replyLinePitch))
	if rp.Content != "" {
		// Label 让无头测试与读屏都能拿到正文（原版就是一段可见文本）。
		box.Label(rp.Content)
	}
	box.Draw(func(p *ui.Painter, r ui.Rect) {
		paintHangingLines(p, r, replyLines(winW, rp),
			replyFont, replyLinePitch, nameW+replyFirstLinePad, style.Hex(replyInkSub))
	})
}

// locatePart 把选集搜索框的关键词跳到下一个匹配的分集（连续回车继续，
// 到尾再循环；原版 handleSearchPart）。从当前游标往后找，找不到再从头找。
func (a *App) locatePart(keyword string) {
	kw := strings.TrimSpace(keyword)
	bi := a.Browse()
	if kw == "" || bi == nil || len(bi.Parts) == 0 {
		return
	}
	n := len(bi.Parts)
	start := a.PartSearchCursor
	for i := 0; i < n; i++ {
		idx := (start + i) % n
		if strings.Contains(bi.Parts[idx].Part, kw) {
			a.PartSearchCursor = (idx + 1) % n
			a.locatePartIndex = idx
			a.locateNow = true
			a.Update(func() {})
			return
		}
	}
	// 没有匹配就提示（不移动）。
	a.Notify("没有匹配的分集：" + kw)
}

// collectScrollIconSize 是滚动键箭头图标的边长（原版 collectList 的
// <Left size="16"> / <Right size="16">，见下 collectScrollBtn）。
const collectScrollIconSize float32 = 16

// collectScrollBtn 是收藏夹表头的左右滚动键（原版 collect-scroll-btn）：
// 把横向滚动位置拨 200px。材质与表头其它动作键同一套（headerAction）——
// 此前它单独铺了一层底色（深色主题下还完全不带悬停 / 按下反馈），并排看
// 与旁边的刷新键不是一块玻璃。
//
// 原版 collectList 里 <Left size="16" theme="outline" /> / <Right size="16" .../>：
// 箭头是 16px。此前画成 14px（比原版小一圈），核对 main 逐值后改回 16。
func (a *App) collectScrollBtn(key, label string, delta float32) {
	t := a.Theme
	b := ui.ButtonBase().Key(key).Style(style.Width(26), style.Height(28), style.Radius(7), style.Align(style.Center), style.Justify(style.Center)).
		Label(label).Tooltip(label)
	a.Theme.headerAction(b, false, 7)
	b.Children(func() {
		ic := pick(delta < 0, iconLeft, iconRight)
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		lit := elHovered(b, "drawer.go:4309") || b.FocusVisible()
		// TODO(mygo 1.0): .TextColor(a.Theme.text(pick(lit, t.Blue, style.Hex("#475569")))) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Icon(ic).Style(style.Width(collectScrollIconSize), style.Height(collectScrollIconSize), style.TextColor(a.Theme.text(pick(lit, t.Blue, style.Hex("#475569")))))
	})
	// TODO(mygo 1.0): this handler changes a.CollectScroll.X, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
	b.OnClick(func() {
		// 收藏夹胶囊是横向滚动容器：X 是横向偏移，y 必须是 0。
		a.CollectScroll.ScrollTo(max(0, a.CollectScroll.X()+delta), 0)
	})
}

// observeDanmakuScroll 在布局后做弹幕列表的跟随/手动滚动判定与滚动定位：
// 滚动本身不重建正文；只在状态变化需要重建时返回 true。
func (a *App) observeDanmakuScroll() (needFrame bool) {
	if len(a.Danmaku) == 0 || a.danmakuList == nil {
		return false
	}
	groups := a.danmakuGroups()
	cur := a.danmakuCurrentIndex(groups)
	if a.DanmakuAutoScroll && cur >= 0 {
		first, last := a.danmakuList.Visible()
		if a.danmakuScrollPending {
			if first <= cur && cur <= last {
				a.danmakuScrollPending = false
			}
		} else if a.danmakuListReady && a.danmakuVisibleFirst >= 0 &&
			(first != a.danmakuVisibleFirst || last != a.danmakuVisibleLast) {
			a.DanmakuAutoScroll = false
			if a.Act.PersistFollow != nil {
				a.Act.PersistFollow()
			}
			a.shellQueueLocal(islandDrawer)
			needFrame = true
		}
		if a.DanmakuAutoScroll && (a.danmakuScrollIdx != cur || a.danmakuScrollPending) {
			a.danmakuList.scrollToNow(cur, style.Center)
			a.danmakuScrollIdx = cur
			a.danmakuScrollPending = true
			needFrame = true
		}
		if a.danmakuListReady {
			a.danmakuVisibleFirst, a.danmakuVisibleLast = first, last
		}
	}
	return needFrame
}

// observeSubtitleScroll 同 observeDanmakuScroll，作用于字幕文稿列表；另负责
// 字幕列表的滚动锁。
func (a *App) observeSubtitleScroll() (needFrame bool) {
	if len(a.Subtitles) == 0 || a.subtitleList == nil {
		return false
	}
	l := a.peekList(a.Drawer)
	if l == nil || l.GridScroll == nil {
		return false
	}
	st := a.subtitleList
	locked, need := a.holdListScroll(&l.liftHold, st, l.GridScroll, true)
	if need {
		needFrame = true
	}
	if locked != a.scrollHoldHeld {
		a.scrollHoldHeld = locked
		a.shellQueueLocal(islandDrawerBody)
		needFrame = true
	}
	cur := subtitleIndexAt(a.Subtitles, a.Pos)
	if a.SubtitleFollow && cur >= 0 {
		first, last := st.Visible()
		if a.subtitleScrollPending {
			if first <= cur && cur <= last {
				a.subtitleScrollPending = false
			}
		} else if a.subtitleListReady && a.subtitleVisibleFirst >= 0 &&
			(first != a.subtitleVisibleFirst || last != a.subtitleVisibleLast) {
			a.SubtitleFollow = false
			if a.Act.PersistFollow != nil {
				a.Act.PersistFollow()
			}
			a.shellQueueLocal(islandDrawer)
			needFrame = true
		}
		if a.SubtitleFollow && cur != a.subtitleScrollIdx {
			st.scrollToNow(cur, style.Center)
			a.subtitleScrollIdx = cur
			a.subtitleScrollPending = true
			needFrame = true
		}
		if a.subtitleListReady {
			a.subtitleVisibleFirst, a.subtitleVisibleLast = first, last
		}
	}
	return needFrame
}

// scrollToNow 对当前已挂载的列表元素立刻应用滚动（观察器在布局后调用，
// 不能只排队等下一次正文构建）。
func (st *listState) scrollToNow(i int, align style.Alignment) {
	if st == nil {
		return
	}
	if st.prev != nil {
		st.prev.ScrollTo(i, align)
		return
	}
	st.ScrollTo(i, align)
}
