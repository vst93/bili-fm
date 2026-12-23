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
	// 普通可打印键必须留给平台文本输入：框架不能在按键阶段自己插入
	// （以前用 replace 0,0 自己插，等于每个新字符都插到最开头，中文输入法
	// 也永远收不到按键）。
	tt.Type("a")
	tt.Frame()
	tt.Key(0, ui.KeyB)
	tt.Frame()
	if a.Query != "中a" {
		t.Fatalf("单独按 B 键不该直接插入字符：Query=%q，应为 中a", a.Query)
	}
	tt.Type("b")
	tt.Frame()
	if a.Query != "中ab" {
		t.Errorf("平台文本应按光标追加：Query=%q，应为 中ab", a.Query)
	}
}
