package main

import (
	"strings"
	"testing"

	"github.com/egoist/mygo"
	"github.com/vst93/bili-fm/app/internal/store"
	"github.com/vst93/bili-fm/app/internal/view"
)

// TestLowMemoryPrefRoundTrip 钉住「低内存模式」偏好的落盘与读回：
// 默认关；setLowMemory 写 lowMemoryMode 并更新 App；重启读回同一个值。
func TestLowMemoryPrefRoundTrip(t *testing.T) {
	dir := t.TempDir()
	kv, err := store.Open(dir, false)
	if err != nil {
		t.Fatal(err)
	}
	c := &controller{kv: kv, app: view.NewApp(func() {})}
	if c.app.LowMemory {
		t.Fatal("默认不该开启低内存模式")
	}

	c.setLowMemory(true)
	if !c.app.LowMemory {
		t.Error("开启后 app.LowMemory 应为 true")
	}
	if got := c.kv.String(prefLowMemory); got != "true" {
		t.Errorf("落盘 %s = %q，应为 true", prefLowMemory, got)
	}
	if prefLowMemory != "lowMemoryMode" {
		t.Errorf("prefLowMemory = %q，应为 lowMemoryMode", prefLowMemory)
	}

	c.kv, err = store.Open(dir, false)
	if err != nil {
		t.Fatal(err)
	}
	c.app = view.NewApp(func() {})
	c.loadPrefs()
	if !c.app.LowMemory {
		t.Fatal("开启的低内存模式没有 round-trip（读回为 false）")
	}

	c.toggleLowMemory()
	if c.app.LowMemory {
		t.Error("toggle 后 app.LowMemory 应为 false")
	}
	if got := c.kv.String(prefLowMemory); got != "false" {
		t.Errorf("关闭后落盘 %q，应为 false", got)
	}
}

// TestLowMemoryRestartModal 钉住切换后的确认框：必须说明重启生效，并给出
// 走框架 Relaunch 的「立即重启」按钮（不能自己拼启动命令）。
func TestLowMemoryRestartModal(t *testing.T) {
	on := lowMemoryRestartModal(true)
	if on.Kind != "message" || on.Title != "低内存模式" {
		t.Fatalf("确认框元信息不对：%+v", on)
	}
	if !strings.Contains(on.Message, "重启") {
		t.Errorf("确认框没说明重启生效：%q", on.Message)
	}
	if len(on.Buttons) != 2 || on.Buttons[0].Label != "立即重启" || !on.Buttons[0].Primary || on.Buttons[0].OnClick == nil {
		t.Fatalf("确认框按钮不对：%+v", on.Buttons)
	}
	off := lowMemoryRestartModal(false)
	if !strings.Contains(off.Message, "关闭") || !strings.Contains(off.Message, "GPU") {
		t.Errorf("关闭时的确认框文案不对：%q", off.Message)
	}
}

// TestMenuToggleLowMemory 钉住 macOS 原生菜单里的「低内存模式」复选框：
// 框架先翻转 Checked，回调读真值、落盘并同步 App / 菜单勾选态。
func TestMenuToggleLowMemory(t *testing.T) {
	kv, err := store.Open(t.TempDir(), false)
	if err != nil {
		t.Fatal(err)
	}
	a := &view.App{}
	c := &controller{app: a, kv: kv}
	it := &mygo.MenuItem{Type: mygo.MenuItemCheckbox, Label: "低内存模式", Checked: true}
	c.menuLowMemory = it
	c.menuToggleLowMemory(it)
	if !a.LowMemory {
		t.Error("勾选后 app.LowMemory 应为 true")
	}
	if got := kv.String(prefLowMemory); got != "true" {
		t.Errorf("落盘 = %q，应为 true", got)
	}
	it.SetChecked(false)
	c.menuToggleLowMemory(it)
	if a.LowMemory {
		t.Error("取消勾选后 app.LowMemory 应为 false")
	}
	if it.IsChecked() {
		t.Error("取消后菜单勾选态应同步为 false")
	}
}

// TestLowMemoryWiring 钉住启动接线：设置偏好必须传进 applyRenderBackend，
// 否则 UI 开关保存了偏好但重启仍走 GPU。
func TestLowMemoryWiring(t *testing.T) {
	mainSrc := flattenCode(t, "main.go")
	for _, want := range []string{"applyRenderBackend(c.app.LowMemory)", "ToggleLowMemory:c.toggleLowMemory"} {
		if !strings.Contains(mainSrc, want) {
			t.Errorf("main.go 缺少接线 %q", want)
		}
	}
	prefsSrc := flattenCode(t, "prefs.go")
	if !strings.Contains(prefsSrc, `prefLowMemory="lowMemoryMode"`) {
		t.Error("prefs.go 缺少 lowMemoryMode 键")
	}
	menuSrc := flattenCode(t, "menu.go")
	if !strings.Contains(menuSrc, `menuCheckbox("低内存模式"`) {
		t.Error("menu.go 缺少 macOS 低内存模式菜单项")
	}
}
