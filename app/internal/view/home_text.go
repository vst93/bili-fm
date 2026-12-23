package view

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/vst93/bili-fm/app/internal/imagecache"
)

// ---------------------------------------------------------------- 文案取值

// idle 报告「连一条待播内容都没有」：既没有详情，也没有当前曲目。
//
// 它只用来区分真空态与「有曲目、详情还在路上」—— 后者只是转圈等数据，
// 标题、分集标题、操作行都得照常占位。
func (a *App) idle() bool { return a.Info == nil && a.Track == nil }

func (a *App) infoTitle() string {
	if a.Info != nil && a.Info.Title != "" {
		return a.Info.Title
	}
	if a.Track != nil && a.Track.Title != "" {
		return a.Track.Title
	}
	return "还没有正在听的内容"
}

func (a *App) infoDesc() string {
	if a.Info != nil && a.Info.Desc != "" {
		return a.Info.Desc
	}
	return "无描述"
}

func (a *App) ownerName() string {
	// 合作视频里选过参与者就显示 TA（原版 displayedOwner）。
	if st, ok := a.collabOwner(); ok && st.Name != "" {
		return st.Name
	}
	if a.Info != nil && a.Info.OwnerName != "" {
		return a.Info.OwnerName
	}
	if a.Track != nil && a.Track.Up != "" {
		return a.Track.Up
	}
	return "神秘的UP主"
}

// ownerFace 返回 UP 主头像地址。没有 face 时退 noFaceAvatar（B 站官方默认
// 头像），对齐原版 videoInfo.tsx:253 的 `displayedOwner?.face || noface.jpg`
// —— 否则头像位置在下载完之前（乃至没有 face 时）只有一层底色。
//
// 合作视频选中了参与者就整组看 TA：原版 `displayedOwner` 一旦有值，
// `face` 为空也是退 noface，不会回落到主 UP 主的 face。
func (a *App) ownerFace() string {
	if st, ok := a.collabOwner(); ok {
		if st.Face != "" {
			return st.Face
		}
		return noFaceAvatar
	}
	if a.Info != nil && a.Info.OwnerFace != "" {
		return a.Info.OwnerFace
	}
	return noFaceAvatar
}

func (a *App) partTitle() string {
	if a.Track != nil && a.Track.Part != "" {
		return a.Track.Part
	}
	// 没有分集标题（单 P 视频 / 详情还没回来）时返回空串，由调用方决定
	// 是否整行省略。这里的占位文案「无选集标题」以前会直接显示在标题下方，
	// 等于告诉用户「这里本该有东西，但我不告诉你是什么」。
	return ""
}

// coverBitmap 返回当前要显示的封面位图。新封面还没抓回来时沿用上一张
// （原版「先预载、后换源」），没旧图时返回 nil。
func (a *App) coverBitmap() *ui.Bitmap {
	if uri := a.coverURL(); uri != "" {
		if b := a.Images.Bitmap(uri, imagecache.WidthPlayer); b != nil {
			a.shownCoverBmp = b
			return b
		}
	}
	return a.shownCoverBmp
}

// coverURL 是圆盘上显示的封面：多 P 时优先当前分集的首帧，
// 再退详情封面，最后退列表卡片封面
// （对应原版的 graftingImage(pageFirstFrame || displayVideoInfo?.pic)）。
func (a *App) coverURL() string {
	if a.Track != nil && a.Track.FirstFrame != "" {
		return a.Track.FirstFrame
	}
	if a.Info != nil && a.Info.Pic != "" {
		return a.Info.Pic
	}
	if a.Track != nil {
		return a.Track.Cover
	}
	return ""
}

func (a *App) statLike() string { return statText(a.Info, func(i *Info) int64 { return i.Like }) }
func (a *App) statCoin() string { return statText(a.Info, func(i *Info) int64 { return i.Coin }) }
func (a *App) statFav() string  { return statText(a.Info, func(i *Info) int64 { return i.Favorite }) }

// statText 是操作行里的计数文案（原版 formatCompactCount(stat?.like ?? 0)）：
// 原版这一格**始终有值** —— 没有视频、没有统计、计数为 0 时都是 "0"。
// 之前把 0 当成空串，后果不只是少画一个数字：投币数 0 的视频投币键会被
// 一起禁用（不能用）。
func statText(info *Info, pick func(*Info) int64) string {
	if info == nil {
		return "0"
	}
	return compactCount(pick(info))
}

// coverOrLogo 画封面，没有封面时退回 logo（原版 cover || "/logo.png"）。
// 兜底用的是白底的 LogoCover（见 logo.go），铺在深色盘面上不会透出黑底。
func (a *App) coverOrLogo() {
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if bmp := a.coverBitmap(); bmp != nil {
		ui.Image(bmp).Fit(ui.Cover).Style(style.Width(style.Fill), style.Height(style.Fill))
	} else if lg := coverLogoFor(a.Theme); lg != nil {
		ui.Image(lg).Fit(ui.Cover).Style(style.Width(style.Fill), style.Height(style.Fill))
	}
}

// coverImage 画圆盘封面（或 logo）并返回图片元素，供旋转。
// 调用前先确认 coverBitmap() 或 coverLogoFor(a.Theme) 非空。
func (a *App) coverImage() ui.Element {
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if bmp := a.coverBitmap(); bmp != nil {
		return ui.Image(bmp).Fit(ui.Cover).Style(style.Width(style.Fill), style.Height(style.Fill))
	}
	return ui.Image(coverLogoFor(a.Theme)).Fit(ui.Cover).Style(style.Width(style.Fill), style.Height(style.Fill))
}
