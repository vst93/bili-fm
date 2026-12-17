package view

import (
	"fmt"
)

// ---------------------------------------------------------------- 文案
//
// 播放栏控件的 aria-label / title 都按原版（main:src/components/player.tsx）。
// 文案抽成纯函数：既让界面与测试共用同一个事实源，也避免两边各写一份字符串
// 又慢慢漂开（"下一集" / "跳过赞助片段" 就是这么遗留的）。

// playTip 是播放/暂停键的文案（原版 isPlaying ? "暂停" : "播放"）。
func playTip(playing bool) string { return pick(playing, "暂停", "播放") }

// nextTip 是下一集键的文案。原版是「下一个视频」（不是「下一集」）。
func nextTip() string { return "下一个视频" }

// speedTip 是倍速键的文案（原版 `播放速度 ${playbackRate} 倍`）——
// 用**原始数值**（1 → "播放速度 1 倍"），不是 "1.0x" 那个显示标签。
func speedTip(rate float64) string { return fmt.Sprintf("播放速度 %g 倍", rate) }

// eqTip 是均衡键的文案（原版「音量均衡: 开/关」）。
func eqTip(on bool) string { return pick(on, "音量均衡: 开", "音量均衡: 关") }

// sponsorTip 是恰饭跳过键的文案（原版「自动跳过恰饭片段（SponsorBlock）」）。
func sponsorTip() string { return "自动跳过恰饭片段（SponsorBlock）" }

// sponsorStatusLabel 是状态点 tooltip 的前缀（原版 SPONSOR_STATUS_LABEL）。
// Go 内部把「未启用」叫 off（原版叫 disabled），只差这个名字。
func sponsorStatusLabel(status string) string {
	switch status {
	case "loading":
		return "SponsorBlock 查询中…"
	case "ok":
		return "SponsorBlock 已加载"
	case "empty":
		return "SponsorBlock 无片段"
	case "error":
		return "SponsorBlock 查询失败"
	default:
		return "SponsorBlock 未启用"
	}
}

// sponsorStatusTitle 是状态点的 tooltip，复刻原版那串拼接：
// 状态文案 [+ " (N 段)"（仅 ok）] [+ ": 原因"（有原因时）]。
func sponsorStatusTitle(status string, count int, reason string) string {
	s := sponsorStatusLabel(status)
	if status == "ok" {
		s += fmt.Sprintf(" (%d 段)", count)
	}
	if reason != "" {
		s += ": " + reason
	}
	return s
}

// hasSource 报告播放栏是否有可操作的媒体，对应原版播放键/音量/倍速/均衡
// 的 `disabled={!src}`。
//
// 用户 issue #37 ②：「在播放列表中有视频的时候，播放键应该是可操作的状态，
// 而不需要点开播放列表选择视频进行播放」—— 所以除了「当前有曲目」，播放列表
// 里**有条目**也算有源：此时按播放键从列表第一条开始放（见 app 的
// TogglePlay：Current() 为空时走 resumePlaylist）。
func (a *App) hasSource() bool {
	return a.Current() != nil || playlistPlayable(len(a.Playlist), len(a.SeriesPlaylist))
}

// playerBusy 是主窗/迷你窗播放键的忙态。**输出归属优先于音频初始化**：
// 视频窗占着声音时只看 OnState 回传的 VideoBusy，哪怕后台还有一次音频起播
// 没收尾（旧初始化不能把视频已经就绪/暂停的播放键卡在「加载中」）。
// 没有视频时才轮到音频：起播初始化优先于运行中的欠载。
func (a *App) playerBusy() PlayerBusy {
	if a.VideoOpen {
		return a.VideoBusy
	}
	// 视频窗正在开（取地址 + 建窗）：这段时间音频已经让位，只有这一颗键能
	// 说明「点了播放，正在准备」。它必须排在音频之前 —— 此刻 app.Buffering
	// 也可能为真（上一集的收尾），那不代表用户这次点击的状态。
	if a.VideoOpening {
		return PlayerLoading
	}
	if a.Buffering {
		return PlayerLoading
	}
	if a.Waiting && a.Playing {
		return PlayerBuffering
	}
	return PlayerIdle
}

// playlistPlayable 报告「播放列表里有没有可播的东西」：我的列表与合集列表
// 任一非空即可（用户可能停在空的「合集列表」tab 上，而「我的列表」有歌）。
// 抽成纯函数便于测试直接钉住 issue #37 ② 的判据。
func playlistPlayable(userN, seriesN int) bool { return userN > 0 || seriesN > 0 }

// playlistStart 返回「播放键直接起播」应该从哪个列表、第几条开始：当前 tab
// 非空就用它，否则退到另一个非空的列表。两个都空时 ok 为假。
func PlaylistStart(tab, userTab string, userN, seriesN int) (list string, index int, ok bool) {
	// 当前 tab 非空就用它（用户看到的就是这个列表，播它最不意外）。
	if tab == userTab && userN > 0 {
		return userTab, 0, true
	}
	if tab != userTab && seriesN > 0 {
		return tab, 0, true
	}
	// 当前 tab 空：退到另一个非空的列表。
	if userN > 0 {
		return userTab, 0, true
	}
	if seriesN > 0 {
		// 走到这里 tab 一定等于 userTab（另一个分支已覆盖），所以非空的是合集。
		return ListSeries, 0, true
	}
	return "", 0, false
}
