package view

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestAnnounceReachesScreenReader 钉住 App.Announce 走到窗口的
// ui.Context.Announce（切歌播报）：Tester 收集播报原文。
func TestAnnounceReachesScreenReader(t *testing.T) {
	a := NewApp(func() {})
	a.Info = &Info{Bvid: "BV1", Title: "标题", OwnerName: "UP主"}
	a.Track = &Track{Title: "曲目", Up: "UP主", Duration: 300}
	tt := ui.NewTester(func() { a.Shell() }, 900, 640)
	var got []string
	tt.Frame()

	a.Announce("正在播放：曲目")
	tt.Frame()
	if got = tt.Announcements(); len(got) != 1 || got[0] != "正在播放：曲目" {
		t.Fatalf("Announcements = %v，想 [正在播放：曲目]", got)
	}

	// 同一个 App 可反复播报（切歌多次）。
	a.Announce("正在播放：下一首")
	tt.Frame()
	got = tt.Announcements()
	if len(got) != 1 || got[0] != "正在播放：下一首" {
		t.Fatalf("第二次 Announcements = %v", got)
	}
}
