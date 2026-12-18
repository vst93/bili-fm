package view

import (
	"fmt"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// TestHoverClearsWhenDrawerCoversButton 钉住用户 2026-12 报的「主页功能按钮
// 白底上浮不消失」：在按钮上悬停 → 点击打开抽屉（遮罩盖住按钮）→ 关掉抽屉，
// 按钮的悬停态必须跟着消失或恢复，不能在指针不动时卡住。
//
// 根因在框架：每帧重建的视图里，悬停节点被退休后 moveHover 跳过已死节点，
// OnHover(false) 送不到；应用侧按 key 持久化的悬停信号就永远停在 true。
// 框架 bili.14-bili.3 按 key/label 跨重建认领悬停（hoverOrphan）。
func TestHoverClearsWhenDrawerCoversButton(t *testing.T) {
	a := NewApp(func() {})
	a.Theme = ThemeFor(PeriodAt(12))
	tt := settleTester(ui.NewTester(func() { a.Shell() }, 800, 600))
	hovered := func() bool {
		a.bridgeMu.Lock()
		defer a.bridgeMu.Unlock()
		if e, ok := a.interactions[interactionKey{kind: 'h', key: "nav-feed"}]; ok {
			return e.sig.Peek()
		}
		return false
	}
	r, ok := tt.Find("动态")
	if !ok {
		t.Fatal("找不到「动态」入口键")
	}
	pt := ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2}
	tt.MoveTo(pt)
	tt.Frame()
	if !hovered() {
		t.Fatal("指针进入按钮后没有进入悬停态")
	}
	tt.ClickAt(pt)
	tt.Advance(300 * time.Millisecond)
	if a.Drawer == "" {
		t.Fatal("点按钮没有打开抽屉")
	}
	if hovered() {
		t.Error("抽屉遮住按钮后，按钮的悬停态没有消失（白底上浮卡住）")
	}
	a.closeDrawer()
	tt.Advance(400 * time.Millisecond)
	if a.Drawer != "" {
		t.Fatal("抽屉没有关闭")
	}
	// 指针仍停在按钮上 → 应当恢复悬停；移开 → 必须消失。
	if !hovered() {
		t.Error("抽屉关闭、指针仍在按钮上时没有恢复悬停态")
	}
	tt.MoveTo(ui.Point{X: 400, Y: 450})
	tt.Frame()
	if hovered() {
		t.Error("指针移开后按钮的悬停态没有消失")
	}
	// 再悬停一次后移开（回归「上浮之后移开不下沉」）。
	tt.MoveTo(pt)
	tt.Frame()
	if !hovered() {
		t.Error("再次悬停没有进入悬停态")
	}
	tt.MoveTo(ui.Point{X: 400, Y: 450})
	tt.Frame()
	if hovered() {
		t.Error("再次移开后悬停态没有下沉")
	}
}

// TestCardHoverClearsAfterPointerLeaves 钉住卡片悬停（按指针 + 上一帧布局矩形 +
// 底边迟滞）：进入 → 离开要回落，底边停在卡片边缘不抽动。
func TestCardHoverClearsAfterPointerLeaves(t *testing.T) {
	a := NewApp(func() {})
	a.Theme = ThemeFor(PeriodAt(12))
	l := a.ListFor("feed")
	for i := 0; i < 30; i++ {
		l.Cards = append(l.Cards, Card{
			Bvid: fmt.Sprintf("BV%02d", i), Title: fmt.Sprintf("卡%02d", i),
			Up: "UP", Views: "1万", Pubdate: "09-11",
		})
	}
	a.Drawer = "feed"
	tt := settleTester(ui.NewTester(func() { a.Shell() }, 900, 700))
	key := "card-" + l.Cards[0].Bvid
	r := a.cardRect(key)
	if r.W <= 0 {
		t.Fatal("卡片没有布局矩形")
	}
	pt := ui.Point{X: r.X + r.W/2, Y: r.Y + r.H - 1}
	tt.MoveTo(pt)
	tt.Advance(160 * time.Millisecond)
	if a.cardHoverKey != key {
		t.Fatalf("指针停在卡片底边：悬停态是 %q，应为 %q", a.cardHoverKey, key)
	}
	// 底边迟滞：停在底边不抽动（画面两帧一致）。
	before := tt.Image()
	tt.Advance(100 * time.Millisecond)
	if after := tt.Image(); !samePixels(before.Pix, after.Pix) {
		t.Error("指针停在卡片底边时画面还在抖（上浮/回落反复）")
	}
	tt.MoveTo(ui.Point{X: 20, Y: 400})
	tt.Advance(160 * time.Millisecond)
	if a.cardHoverKey != "" {
		t.Errorf("指针离开卡片后悬停态没有消失（%q）", a.cardHoverKey)
	}
}

func samePixels(a, b []uint8) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// TestCardHoverInRealWindow 钉住真窗口语义（Win != nil，静止会停帧）下，
// 刚打开抽屉后第一次悬停卡片就要生效并触发重建：虚拟列表的行在**布局阶段**
// 构建，若那时 app10() 掉到按窗口的回退 App，行里的指针/动画通道就不属于
// 真实 App，悬停信号翻转推不动逐帧重建循环 —— 用户看到的就是「刚启动打开
// 抽屉，卡片悬停动画卡住，来回切几次抽屉后才恢复」。
func TestCardHoverInRealWindow(t *testing.T) {
	a := NewApp(func() {})
	a.Win = &mygo.Window{}
	a.Theme = ThemeFor(PeriodAt(12))
	l := a.ListFor("feed")
	for i := 0; i < 30; i++ {
		l.Cards = append(l.Cards, Card{
			Bvid: fmt.Sprintf("BV%02d", i), Title: fmt.Sprintf("卡%02d", i),
			Up: "UP", Views: "1万", Pubdate: "09-11",
		})
	}
	tt := settleTester(ui.NewTester(func() { a.Shell() }, 1000, 700))
	if err := tt.Click("动态"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(400 * time.Millisecond)
	key := "card-" + l.Cards[0].Bvid
	r := a.cardRect(key)
	if r.W <= 0 {
		t.Fatal("卡片没有布局矩形")
	}
	tt.MoveTo(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
	tt.Advance(120 * time.Millisecond)
	if a.cardHoverKey != key {
		t.Errorf("真窗口下第一次悬停卡片没有生效：cardHoverKey=%q，应为 %q", a.cardHoverKey, key)
	}
	// 悬停动画通道要在真实 App 上（不是按窗口的回退 App），动画才会走。
	a.bridgeMu.Lock()
	found := false
	for k, v := range a.elPoses {
		if k.el == key && v.Target() != 0 {
			found = true
		}
	}
	a.bridgeMu.Unlock()
	if !found {
		t.Error("卡片悬停的姿势动画没有落到真实 App 的通道上（上浮不会动）")
	}
	tt.MoveTo(ui.Point{X: 500, Y: 20})
	tt.Advance(120 * time.Millisecond)
	if a.cardHoverKey != "" {
		t.Errorf("指针移开后悬停态没有消失：%q", a.cardHoverKey)
	}
}
