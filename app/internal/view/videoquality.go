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
