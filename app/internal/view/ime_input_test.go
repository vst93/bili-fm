package view

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestHomeSearchIMECompositionAcrossRebuilds 钉住主搜索框的中文输入法组字：
// 主窗每帧重建输入框，框架必须保留同一个 TextInputClient 与组字状态，否则
// 平台发现 client 变了就丢弃输入法 composition（用户 2026-12 报主页输入框
// 无法正常输入中文）。
func TestHomeSearchIMECompositionAcrossRebuilds(t *testing.T) {
	a := NewApp(func() {})
	tt := shellTester(t, a)
	focused := false
	for i := 0; i < 8; i++ {
		tt.Key(0, ui.KeyTab)
		tt.Frame()
		if _, ok := tt.TextCaret(); ok {
			focused = true
			break
		}
	}
	if !focused {
		t.Fatal("Tab 多次后焦点仍未落到搜索输入框上")
	}
	tt.Compose("zhong", 5)
	st := tt.TextInputState()
	client := st.Client
	if client == nil {
		t.Fatal("搜索输入框没有 TextInputClient")
	}
	tt.Frame()
	st = tt.TextInputState()
	if st.Client != client {
		t.Fatal("搜索输入框的 client 跨重建换了：平台会丢弃输入法组字")
	}
	if mr, ok := st.Client.MarkedRange(); !ok || mr.End-mr.Start != 5 {
		t.Fatalf("搜索输入框组字丢了：marked=%+v ok=%v", mr, ok)
	}
	tt.Type("中")
	tt.Frame()
	if a.Query != "中" {
		t.Errorf("提交组字后 Query=%q，应为 %q", a.Query, "中")
	}
}
