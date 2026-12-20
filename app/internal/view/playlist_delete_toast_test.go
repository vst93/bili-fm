package view

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// TestToastDoesNotBlockUnderlyingClicks 钉住 toast 层不吞整个窗口的点击：
// viewport 曾铺成 Left/Top/Right/Bottom 全窗并带 OnHover（暂停倒计时），
// 结果弹过任何 toast 后全窗口按钮/抽屉都点不动，指针恒在 viewport 内导致
// toast 永不消失，整页看起来像卡死。
func TestToastDoesNotBlockUnderlyingClicks(t *testing.T) {
	a := NewApp(func() {})
	a.Theme = ThemeFor(PeriodAt(12))
	a.LoggedIn = true
	setTestPlaylist(a, []PlayItem{{ID: "u1", Part: "P1", Title: "T"}})
	a.Drawer = DrawerPlaylist
	clicked := 0
	a.Act.CyclePlayMode = func() { clicked++ }
	tt := settleTester(ui.NewTester(func() { a.Shell() }, 980, 720))

	a.NotifyType("success", "已删除播放列表《通勤》")
	tt.Frame()
	tt.Advance(400 * time.Millisecond)
	tt.Frame()
	if !tt.HasText("已删除播放列表《通勤》") {
		t.Fatal("toast 没显示")
	}
	// 点窗口左下角区域（离右上角 toast 很远）的抽屉表头播放模式键：必须仍可点。
	if err := tt.Click("当前：顺序播放"); err != nil {
		t.Fatalf("toast 显示时下方控件被遮挡、点不动：%v", err)
	}
	tt.Frame()
	if clicked != 1 {
		t.Fatalf("下方控件点击回调执行 %d 次，想 1", clicked)
	}
	// toast 超时后应自动消失（之前因指针恒在全窗 viewport 上、倒计时暂停而不消失）。
	tt.Advance(5 * time.Second)
	tt.Frame()
	if tt.HasText("已删除播放列表《通勤》") {
		t.Fatal("toast 超时后仍未消失（倒计时被 viewport hover 卡住）")
	}
}
