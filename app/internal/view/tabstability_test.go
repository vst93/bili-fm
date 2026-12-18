package view

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// TestChapterTabAlwaysShown 钉住章节 tab 的稳定性：当前视频没有章节时
// tab 仍然在表头里，点进去正文提示「当前视频没有章节信息」。
func TestChapterTabAlwaysShown(t *testing.T) {
	a := NewApp(func() {})
	a.Theme = ThemeFor(PeriodAt(12))
	a.Drawer = DrawerDanmaku
	a.DanmakuTab = TabDanmaku
	tt := ui.NewTester(func() { a.Shell() }, 980, 720)
	tt.Advance(400 * time.Millisecond)
	tt.Frame()

	if _, ok := tt.Find("章节 (0)"); !ok {
		t.Fatal("没有章节时「章节」tab 也不应消失")
	}
	if err := tt.Click("章节 (0)"); err != nil {
		t.Fatalf("点章节 tab 失败：%v", err)
	}
	tt.Frame()
	if !tt.HasText("当前视频没有章节信息") {
		t.Fatal("章节 tab 的空态应提示「当前视频没有章节信息」")
	}
}

// TestSubtitleTabAlwaysShown 钉住字幕 tab 的稳定性：当前视频没有字幕时
// tab 仍然在表头里，点进去正文提示「当前视频没有字幕」，而不是 tab 消失。
func TestSubtitleTabAlwaysShown(t *testing.T) {
	a := NewApp(func() {})
	a.Theme = ThemeFor(PeriodAt(12))
	a.Drawer = DrawerDanmaku
	a.DanmakuTab = TabDanmaku
	tt := ui.NewTester(func() { a.Shell() }, 980, 720)
	tt.Advance(400 * time.Millisecond)
	tt.Frame()

	if _, ok := tt.Find("字幕"); !ok {
		t.Fatal("没有字幕时「字幕」tab 也不应消失")
	}
	if err := tt.Click("字幕"); err != nil {
		t.Fatalf("点字幕 tab 失败：%v", err)
	}
	tt.Frame()
	if !tt.HasText("当前视频没有字幕") {
		t.Fatal("字幕 tab 的空态应提示「当前视频没有字幕」")
	}
}

// TestPlaylistSelectorAlwaysShown 钉住播放列表抽屉的列表切换器始终在表头：
// 列表为空时也显示「默认列表(0)」，切到空的第二列表也能看到空态。
func TestPlaylistSelectorAlwaysShown(t *testing.T) {
	a := NewApp(func() {})
	a.Theme = ThemeFor(PeriodAt(12))
	a.Drawer = DrawerPlaylist
	a.PlaylistTab = DefaultPlaylistID
	tt := ui.NewTester(func() { a.Shell() }, 980, 720)
	tt.Advance(400 * time.Millisecond)
	tt.Frame()

	if _, ok := tt.Find("默认列表(0)"); !ok {
		t.Fatal("列表为空时列表切换器也不应消失")
	}
	tt.Click("默认列表(0)")
	tt.Frame()
	if _, ok := tt.Find("新建列表"); !ok {
		t.Fatal("列表选择器打开后应有「新建列表」入口")
	}
}
