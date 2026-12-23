package view

import (
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// TestProgressHeartbeatDoesNotRebuildShell 钉住「引擎 500ms 进度心跳只重绘时间
// 文本与进度条，不重建整棵主窗」：真窗口语义（Win != nil，逐帧重建桥会在静止
// 时停帧）下，只有 ProgressTick 写入位置 / 缓冲，视图体一帧都不该重跑。
func TestProgressHeartbeatDoesNotRebuildShell(t *testing.T) {
	owner := NewApp(func() {})
	owner.Win = &mygo.Window{}
	owner.Info = &Info{Bvid: "BV1", Title: "标题", Desc: "简介", OwnerName: "UP主"}
	owner.CoverMode = "disc"
	owner.Pos, owner.Dur, owner.Playing = 10, 300, true
	owner.Track = &Track{Title: "曲目", Up: "UP主", Duration: 300}
	tt := ui.NewTester(func() { owner.Shell() }, 900, 640)
	tt.Frame()
	tt.Advance(16 * time.Millisecond)
	base := owner.shellTestBuilds()
	st0 := tt.Stats()
	// 5 拍心跳（2.5 秒播放）。
	for i := 0; i < 5; i++ {
		owner.ProgressTick(func() { owner.Pos += 0.5 })
		tt.Advance(16 * time.Millisecond)
	}
	if n := owner.shellTestBuilds(); n != base {
		t.Errorf("进度心跳重建了整窗：%d -> %d 次", base, n)
	}
	// 工作预算：只更新文字绑定与绘制，不新建元素。
	if st := tt.Stats(); st.Made != st0.Made {
		t.Errorf("进度心跳新建了 %d 个元素（应只更新绑定）", st.Made-st0.Made)
	}
	// 时间文本确实跟着变了：图上能找到新的时间码。
	if _, ok := tt.Find(fmtTime(owner.Pos)); !ok {
		t.Errorf("心跳后画面上找不到时间码 %q（现有 %v）", fmtTime(owner.Pos), tt.Texts())
	}
}

// TestUpdateLiveDoesNotRebuildShell 钉住 UpdateLive 这条路：引擎心跳经它投递
// 到界面线程，跑完不该让逐帧重建桥重建整窗（它不推进 WakeEpoch）。
func TestUpdateLiveDoesNotRebuildShell(t *testing.T) {
	owner := NewApp(func() {})
	owner.Win = &mygo.Window{}
	owner.Info = &Info{Bvid: "BV1", Title: "标题", Desc: "简介", OwnerName: "UP主"}
	owner.Pos, owner.Dur, owner.Playing = 10, 300, true
	owner.Track = &Track{Title: "曲目", Up: "UP主", Duration: 300}
	tt := ui.NewTester(func() { owner.Shell() }, 900, 640)
	tt.Frame()
	tt.Advance(16 * time.Millisecond)
	// Post 只唤醒一帧；保留式岛只在 key 变化时重建。先把这次唤醒的新基线
	// 记下（可能重建一次，也可能所有岛 key 本来就没变而零重建）。
	owner.contexts[0].Post(func() {})
	tt.Advance(16 * time.Millisecond)
	base := owner.shellTestBuilds()
	owner.ProgressTick(func() { owner.Pos += 0.5 })
	tt.Advance(16 * time.Millisecond)
	if n := owner.shellTestBuilds(); n != base {
		t.Errorf("进度心跳重建了整窗：%d -> %d", base, n)
	}
}

// TestProgressTickRebuildsWhenDrawerFollowsPlayback 反证：弹幕 / 章节 / 字幕
// 抽屉正按播放位置高亮当前条目时，心跳仍要整窗重建（它们的高亮与自动跟随
// 滚动都读普通字段）。
func TestProgressTickRebuildsWhenDrawerFollowsPlayback(t *testing.T) {
	owner := NewApp(func() {})
	owner.Win = &mygo.Window{}
	owner.Info = &Info{Bvid: "BV1", Title: "标题", Desc: "简介", OwnerName: "UP主"}
	owner.Pos, owner.Dur, owner.Playing = 10, 300, true
	owner.Track = &Track{Title: "曲目", Up: "UP主", Duration: 300}
	owner.Drawer = DrawerDanmaku
	owner.DanmakuTab = TabDanmaku
	tt := ui.NewTester(func() { owner.Shell() }, 900, 640)
	tt.Frame()
	tt.Advance(16 * time.Millisecond)
	base := owner.shellTestBuilds()
	owner.ProgressTick(func() { owner.Pos += 0.5 })
	tt.Advance(16 * time.Millisecond)
	if owner.shellTestBuilds() == base {
		t.Error("弹幕抽屉开着时进度心跳没有重建整窗：当前条目高亮会停住")
	}
}

// TestProgressTickRebuildsOnPlayStateChange 反证：心跳里播放态 / 时长真的变了
// 时必须整窗重建（播放键、进度条禁用态都读普通字段）。
func TestProgressTickRebuildsOnPlayStateChange(t *testing.T) {
	owner := NewApp(func() {})
	owner.Win = &mygo.Window{}
	owner.Pos, owner.Dur, owner.Playing = 10, 0, true
	tt := ui.NewTester(func() { owner.Shell() }, 900, 640)
	tt.Frame()
	tt.Advance(16 * time.Millisecond)
	base := owner.shellTestBuilds()
	owner.ProgressTick(func() { owner.Dur = 300 })
	tt.Advance(16 * time.Millisecond)
	if owner.shellTestBuilds() == base {
		t.Error("时长从 0 变 300 时进度心跳没有重建整窗：进度条会停在禁用态")
	}
}
