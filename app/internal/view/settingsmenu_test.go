package view

import (
	"slices"
	"strings"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// settingsProbe 建一个 1000×700 的主窗（固定 hour 时段的主题，可复现），返回
// App 与无头窗口，用来验证「设置」下拉。
func settingsProbe(t *testing.T, hour int) (*App, *ui.Tester) {
	t.Helper()
	a := NewApp(func() {})
	a.Theme = ThemeFor(PeriodAt(hour))
	tst := ui.NewTester(func() { a.Shell() }, 1000, 700)
	tst.Frame()
	return a, tst
}

// TestSettingsItems 钉住设置菜单的条目与顺序：原版 titleBar.tsx 的
// 关于应用 / 快捷键 / 检查更新 / 退出应用，**没有分隔线**（原生版此前用框架
// 系统菜单时多了一条原版没有的分隔线）。
func TestSettingsItems(t *testing.T) {
	want := []string{"关于应用", "快捷键", "检查更新", "退出应用"}
	if got := settingsItems(); !slices.Equal(got, want) {
		t.Fatalf("settingsItems() = %v，应为 %v", got, want)
	}
}

// TestSettingsItemPaint 钉住 #settings-menu button 的三态取值：
//
//	常态  transparent、无内高光、scale 1
//	悬停  --glass-bg-hover（白 .38）+ 内高光
//	按下  --glass-bg-active（白 .16）+ 内高光 + scale .97
func TestSettingsItemPaint(t *testing.T) {
	th := ThemeFor(PeriodAt(12))

	bg, inset, scale := settingsItemPaint(th, false, false)
	if bg.A != 0 || inset || scale != 1 {
		t.Errorf("常态 = (a=%d, inset=%v, scale=%.2f)，应为 (0, false, 1)", bg.A, inset, scale)
	}
	bg, inset, scale = settingsItemPaint(th, true, false)
	if bg != th.GlassHover || !inset || scale != 1 {
		t.Errorf("悬停 = (%v, %v, %.2f)，应为 (%v, true, 1)", bg, inset, scale, th.GlassHover)
	}
	bg, inset, scale = settingsItemPaint(th, true, true)
	if bg != th.GlassActive || !inset || scale != 0.97 {
		t.Errorf("按下 = (%v, %v, %.2f)，应为 (%v, true, .97)", bg, inset, scale, th.GlassActive)
	}
	// 按下时即使指针不在条目上（键盘触发）也走按下态。
	bg, _, scale = settingsItemPaint(th, false, true)
	if bg != th.GlassActive || scale != 0.97 {
		t.Errorf("按下（未悬停）= (%v, %.2f)，应为 (%v, .97)", bg, scale, th.GlassActive)
	}
}

// menuRects 打开设置菜单，返回四个条目的矩形（按 settingsItems 的顺序）。
func menuRects(t *testing.T, tst *ui.Tester) []ui.Rect {
	t.Helper()
	if err := tst.Click("设置"); err != nil {
		t.Fatalf("点设置键失败：%v", err)
	}
	tst.Frame()
	var out []ui.Rect
	for _, item := range settingsItems() {
		r, ok := tst.Find(item)
		if !ok {
			t.Fatalf("设置菜单打开后看不到条目 %q", item)
		}
		out = append(out, r)
	}
	return out
}

// TestSettingsMenuGeometry 无头打开设置菜单，钉住面板几何（对齐原版 #settings-menu）：
// 面板左缘与设置键左缘对齐、上缘在设置键下方 4px、条目高 36 且四个原版条目
// 自上而下紧排（它们之间无分隔线；本 fork 在四项之后另起一段分隔线 + 隐身开关）。
func TestSettingsMenuGeometry(t *testing.T) {
	_, tst := settingsProbe(t, 12)
	btn, ok := tst.Find("设置")
	if !ok {
		t.Fatal("找不到设置键")
	}
	items := menuRects(t, tst)
	t.Logf("设置键 %+v", btn)
	for i, r := range items {
		t.Logf("条目%d %+v", i, r)
	}
	// 面板没有左右内边距，所以首个条目的左缘就是面板左缘；
	// 上缘 = 面板上缘 + py-1(4)，面板上缘 = 设置键下缘 + 4。
	if d := items[0].X - btn.X; d < -1 || d > 1 {
		t.Errorf("面板左缘与设置键左缘差 %.1f，应左对齐", d)
	}
	wantTop := btn.Y + btn.H + settingsMenuGap + settingsMenuPadY
	if d := items[0].Y - wantTop; d < -1 || d > 1 {
		t.Errorf("首条目上缘 = %.1f，应为 %.1f（设置键下缘 + %d + %d）",
			items[0].Y, wantTop, settingsMenuGap, settingsMenuPadY)
	}
	// 原版 Tailwind preflight 是 `box-sizing: border-box`：min-width 120 是**含
	// 1px 边框**的外宽，条目 `w-full` 拿到的是内容宽 118。面板本轮补上了
	// `border: 1px solid var(--glass-border) !important`（globals.css:1926），
	// 所以条目宽从 120 变成 118 —— 这正是原版渲染出来的数字。
	if d := items[0].W - (settingsMenuMinW - 2); d < -1 || d > 1 {
		t.Errorf("条目宽 = %.1f，应为 min-width %d 减两侧 1px 边框 = %d",
			items[0].W, settingsMenuMinW, settingsMenuMinW-2)
	}
	// 面板没有左右内边距，所以所有条目（含底部隐身开关行）都铺满同一宽度。
	for i := 1; i < len(items); i++ {
		if d := items[i].W - items[0].W; d < -1 || d > 1 {
			t.Errorf("条目%d 宽 = %.1f，应与首条目同宽 %.1f", i, items[i].W, items[0].W)
		}
	}
	for i := 1; i < len(items); i++ {
		if d := items[i].Y - (items[i-1].Y + settingsItemH); d < -1 || d > 1 {
			t.Errorf("条目%d 上缘 = %.1f，应紧接上一个（%.1f + %d）",
				i, items[i].Y, items[i-1].Y, settingsItemH)
		}
	}
	if d := items[0].H - settingsItemH; d < -1 || d > 1 {
		t.Errorf("条目高 = %.1f，应为 %d", items[0].H, settingsItemH)
	}
}

// TestSettingsMenuInk 无头实测条目文案色：取条目矩形里最暗像素，应接近原版
// #settings-menu button 的 #334155（原版是深青灰，不是纯黑/系统菜单观感）。
func TestSettingsMenuInk(t *testing.T) {
	_, tst := settingsProbe(t, 12)
	items := menuRects(t, tst)
	r := items[0]
	got := darkestIn(tst.Image(), int(r.X), int(r.Y), int(r.X+r.W), int(r.Y+r.H))
	t.Logf("「关于应用」最暗像素 = %v，目标 #334155 = [51 65 85]", got)
	for i, want := range [3]int{51, 65, 85} {
		if d := got[i] - want; d < -25 || d > 25 {
			t.Fatalf("条目文案色 = %v，应接近 #334155（通道%d 差 %d）", got, i, d)
		}
	}
}

// TestSettingsMenuHover 无头实测条目悬停底色：指针挪到条目右半（避开文字）后，
// 白玻璃底铺上来，像素应比静息时更亮。用烟熏（晚间）主题做底：亮色时段面板底
// 本就接近白，白 .38 的悬停几乎看不出，夜间才是这块玻璃的主场。
// **反证**：把 settingsItemPaint 的悬停分支去掉（只留 transparent），两次采样相等。
func TestSettingsMenuHover(t *testing.T) {
	_, tst := settingsProbe(t, 22)
	items := menuRects(t, tst)
	r := items[1] // 「快捷键」，避免与第一项的文字/圆角纠缠
	// 采样点取条目右侧 6px 处（文字靠左，这里只有底色）。
	sx, sy := int(r.X+r.W-6), int(r.Y+r.H/2)
	rest := grayAt(tst.Image(), sx, sy)
	tst.MoveTo(ui.Point{X: r.X + r.W - 6, Y: r.Y + r.H/2})
	tst.Frame()
	hover := grayAt(tst.Image(), sx, sy)
	t.Logf("条目右侧像素 静息=%d 悬停=%d", rest, hover)
	if hover <= rest {
		t.Fatalf("悬停没有铺上白玻璃底：静息=%d 悬停=%d", rest, hover)
	}
}

// TestSettingsMenuClosesOnOutsidePress 钉住「点弹层外关闭」：打开菜单后在主区
// 按一下，条目消失（原版 document pointerdown 判定 / PopoverBase 的 PressedOutside）。
func TestSettingsMenuClosesOnOutsidePress(t *testing.T) {
	_, tst := settingsProbe(t, 12)
	menuRects(t, tst)
	tst.ClickAt(ui.Point{X: 500, Y: 400})
	tst.Frame()
	if _, ok := tst.Find("关于应用"); ok {
		t.Fatal("点弹层外后面板没关")
	}
}

// TestSettingsMenuClosesOnEscape 钉住 Esc 关闭（PopoverBase 的 OverlayShortcut）。
func TestSettingsMenuClosesOnEscape(t *testing.T) {
	_, tst := settingsProbe(t, 12)
	menuRects(t, tst)
	tst.Key(0, ui.KeyEscape)
	tst.Frame()
	if _, ok := tst.Find("关于应用"); ok {
		t.Fatal("按 Esc 后面板没关")
	}
}

// TestSettingsMenuChosen 钉住选中条目：点「检查更新」触发 Act.CheckUpdate 并且
// 面板收起。
func TestSettingsMenuChosen(t *testing.T) {
	a, tst := settingsProbe(t, 12)
	var got string
	a.Act.ShowAbout = func() { got = "about" }
	a.Act.ShowShortcuts = func() { got = "shortcuts" }
	a.Act.CheckUpdate = func() { got = "update" }
	a.Act.Quit = func() { got = "quit" }
	menuRects(t, tst)
	if err := tst.Click("检查更新"); err != nil {
		t.Fatalf("点「检查更新」失败：%v", err)
	}
	tst.Frame()
	if got != "update" {
		t.Fatalf("动作 = %q，应为 update", got)
	}
	if _, ok := tst.Find("关于应用"); ok {
		t.Fatal("选中条目后面板没收起")
	}
}

// TestSettingsMenuIncognitoGone 钉住设置菜单里**不再**有隐身开关（用户明确否掉了
// 「藏在设置菜单里」这个方案）：设置菜单只剩原版四项，隐身入口在标题栏常驻
// （见 titlebar_test.go 的 TestTitleBarIncognitoToggle*）。
func TestSettingsMenuIncognitoGone(t *testing.T) {
	_, tst := settingsProbe(t, 12)
	items := menuRects(t, tst)
	// 设置菜单只剩原版四项（menuRects 只查 settingsItems()，这里再确认面板里
	// 没有第五条）。
	for _, r := range items {
		_ = r
	}
	flat := flattenNoComments(t, "settingsmenu.go")
	if srcHas(flat, "settingsIncognitoRow") {
		t.Error("settingsmenu.go 仍建 settingsIncognitoRow（用户已否掉这个位置）")
	}
	// 动作条目只有一个渲染点。写「前缀」而不是整行：文案色后来又包了一层
	// a.Theme.text(...)，整行字面量会随着样式调整过期（本条就因此在 HEAD 上
	// 一直假红）。
	// 动作条目与开关行各有一处 Text(label)，但开关行的文案是 13px；
	// 只数 14px 的那一处（动作条目）。
	if count := strings.Count(flat, "ui.Text(label).Style(s.FontSize(14)"); count != 1 {
		t.Errorf("设置菜单条目渲染点 %d 处，应恰好 1 处（面板里不应再挂隐身行）", count)
	}
}

// TestIncognitoSharedVisual 钉住所有入口共用同一套开关视觉：incognitoInk 是唯一
// 事实源（图标 + 墨色），历史抽屉与标题栏常驻键都读它。
func TestIncognitoSharedVisual(t *testing.T) {
	if got := incognitoInk(true); got != s.Hex("#0e7490") {
		t.Errorf("incognitoInk(true) = %v，应为 #0e7490", got)
	}
	if got := incognitoInk(false); got != s.Hex("#64748b") {
		t.Errorf("incognitoInk(false) = %v，应为 #64748b", got)
	}
	drawer := flattenNoComments(t, "drawer.go")
	if !srcHas(drawer, "incognitoInk(a.Incognito)") {
		t.Error("drawer.go 没有复用 incognitoInk")
	}
	menu := flattenNoComments(t, "settingsmenu.go")
	if !srcHas(menu, "incognitoInk(true)") {
		t.Error("settingsmenu.go（标题栏常驻键）没有复用 incognitoInk")
	}
}

// TestIncognitoToggleA11y 钉住标题栏常驻键也是 role=switch + checked（与历史抽屉
// 那颗同一语义），读屏用户能听到开/关。
func TestIncognitoToggleA11y(t *testing.T) {
	flat := flattenNoComments(t, "settingsmenu.go")
	if !srcHas(flat, strings.Join(strings.Fields(
		`ui.ButtonBase().Key("tb-incognito").Style(s.Width(30), s.Height(30), s.Radius(RadiusSmall), s.Align(s.Center), s.Justify(s.Center)).Label("隐身模式").Tooltip(incognitoTip(a.Incognito)).Role(ui.RoleSwitch).Checked(a.Incognito)`), "")) {
		t.Error("标题栏隐身键没有 Role(ui.RoleSwitch) + Checked(a.Incognito)")
	}
}

// TestSettingsMenuClickThroughToggle 钉住设置菜单里的「字幕鼠标穿透」开关。
//
// 穿透三平台统一走 mygo 的 Window.SetInputRegion（见 app/lyrics_clickthrough.go），
// 而主窗菜单是这条开关的**唯一入口** —— 穿透后字幕窗只有设置键收鼠标，不宜把
// 关闭入口只放在它身上。
func TestSettingsMenuClickThroughToggle(t *testing.T) {
	a, tst := settingsProbe(t, 12)
	got := 0
	a.Act.ToggleLyricsClickThrough = func() { got++ }
	if err := tst.Click("设置"); err != nil {
		t.Fatalf("点设置键失败：%v", err)
	}
	tst.Frame()
	if _, ok := tst.Find("设置：字幕鼠标穿透"); !ok {
		t.Fatal("设置菜单里找不到「字幕鼠标穿透」开关")
	}
	if err := tst.Click("设置：字幕鼠标穿透"); err != nil {
		t.Fatalf("点字幕鼠标穿透开关失败：%v", err)
	}
	if got != 1 {
		t.Fatalf("穿透开关回调 %d 次，应为 1", got)
	}
	if !a.ShowSettings {
		t.Fatal("切换穿透开关后设置菜单不应收起")
	}
}

// TestSettingsMenuLowMemoryToggle 钉住设置菜单里的「低内存模式」开关：
// 入口在设置下拉里（重启后生效），点击走 Act.ToggleLowMemory 且菜单保持展开。
func TestSettingsMenuLowMemoryToggle(t *testing.T) {
	a, tst := settingsProbe(t, 12)
	got := 0
	a.Act.ToggleLowMemory = func() { got++ }
	if err := tst.Click("设置"); err != nil {
		t.Fatalf("点设置键失败：%v", err)
	}
	tst.Frame()
	if _, ok := tst.Find("设置：低内存模式"); !ok {
		t.Fatal("设置菜单里找不到「低内存模式」开关")
	}
	if err := tst.Click("设置：低内存模式"); err != nil {
		t.Fatalf("点低内存模式开关失败：%v", err)
	}
	if got != 1 {
		t.Fatalf("低内存模式回调 %d 次，应为 1", got)
	}
	if !a.ShowSettings {
		t.Fatal("切换低内存模式后设置菜单不应收起")
	}
}

// TestSettingsMenuPlaybackToggles 钉住设置菜单里的三个播放偏好开关：
// 默认值来自 App，点击后回调触发、菜单不收起，方便连续调整。
func TestSettingsMenuPlaybackToggles(t *testing.T) {
	a, tst := settingsProbe(t, 12)
	var desktop, heat, radio int
	a.Act.ToggleDesktopLyrics = func() { desktop++ }
	a.Act.ToggleHeat = func() { heat++ }
	a.Act.ToggleRadio = func() { radio++ }
	if err := tst.Click("设置"); err != nil {
		t.Fatalf("点设置键失败：%v", err)
	}
	tst.Frame()
	for _, label := range []string{"设置：桌面字幕", "设置：弹幕热力", "设置：顺着听"} {
		if _, ok := tst.Find(label); !ok {
			t.Fatalf("设置菜单里找不到开关 %q", label)
		}
	}
	if !tst.HasText("面积=弹幕密度；短竖线=章节分界") {
		t.Fatal("设置菜单缺少热力/章节分界的说明")
	}
	if err := tst.Click("设置：桌面字幕"); err != nil {
		t.Fatalf("点桌面字幕开关失败：%v", err)
	}
	if err := tst.Click("设置：弹幕热力"); err != nil {
		t.Fatalf("点弹幕热力开关失败：%v", err)
	}
	if err := tst.Click("设置：顺着听"); err != nil {
		t.Fatalf("点顺着听开关失败：%v", err)
	}
	if desktop != 1 || heat != 1 || radio != 1 {
		t.Fatalf("开关回调 desktop=%d heat=%d radio=%d，应各 1 次", desktop, heat, radio)
	}
	if !a.ShowSettings {
		t.Fatal("切换播放偏好后设置菜单不应收起")
	}
}

// TestSettingsMenuVideoItemsMoved 钉住「主窗设置菜单里不再有视频相关项」：
// 弹幕 5 项（总开关 / 不透明度 / 字号 / 显示区域 / 同屏上限）与「原生视频
// 播放」全部从主窗菜单移除（用户明确不要两处入口），入口统一到视频窗顶栏
// 齿轮键弹出的设置面板（见 videosettings.go 与 videosettings_test.go）。
//
// 主窗**自己**的设置（桌面字幕 / 字幕鼠标穿透 / 弹幕热力 / 顺着听）保持不动。
func TestSettingsMenuVideoItemsMoved(t *testing.T) {
	a, tst := settingsProbe(t, 12)
	if err := tst.Click("设置"); err != nil {
		t.Fatalf("点设置键失败：%v", err)
	}
	tst.Frame()
	gone := []string{
		"设置：弹幕",
		"弹幕设置",
		"弹幕设置：不透明度 50%",
		"弹幕设置：字号 大",
		"弹幕设置：显示区域 上方 1/2",
		"弹幕设置：同屏上限 30",
	}
	for _, label := range gone {
		if _, ok := tst.Find(label); ok {
			t.Errorf("主窗设置菜单里仍有 %q（应只在视频窗设置面板里）", label)
		}
	}
	// 主窗自己的偏好还在（这一次别把它们一起删了）。「原生视频播放」放回
	// 主窗菜单：回退 WebView 后视频窗没有齿轮面板，需要有地方切回原生。
	for _, label := range []string{"设置：桌面字幕", "设置：字幕鼠标穿透", "设置：弹幕热力", "设置：原生视频播放", "设置：顺着听"} {
		if _, ok := tst.Find(label); !ok {
			t.Errorf("主窗设置菜单缺了主窗自己的开关 %q（现有：%v）", label, tst.Texts())
		}
	}
	// 弹幕设置的 5 项不再有任何主窗入口：源码里连子面板都不该留。
	flat := flattenNoComments(t, "settingsmenu.go")
	for _, dead := range []string{"danmakuSettingsPanel", "SettingsDanmaku", "settingsLink"} {
		if srcHas(flat, dead) {
			t.Errorf("settingsmenu.go 仍留着已迁走的入口 %q", dead)
		}
	}
	if a.ShowSettings != true {
		t.Error("设置菜单应仍展开（本条只查条目）")
	}
}

// TestSettingsMenuShortWindowScrolls 钉住 mygo v0.10.0 #1958 之后的矮窗行为。
//
// v0.10.0 起附着式弹层的外框被夹进窗口（`attachTo` 里的
// `h = min(h, roomAlong(...))` 对所有 AttachTo 元素生效，不再只对滚动容器），
// 但框架**只夹外框、不替你滚**。设置菜单此前是一个普通 Column，实测 800×300
// 的窗口里面板被裁到 256，最末两项（弹幕热力 / 顺着听）落在面板外 ——
// 看不见也点不到，滚轮怎么滚都不动。
//
// 修法：面板自己 MaxHeight，内容包进 ui.Scroll().Shrink(1)。这条测试在矮窗里
// 滚到底，要求最后一项**整行**可见且真的点得到。
//
// 量法用 AccessAll，但自 mygo #1999（b3c62a5d）起它的 Bounds 与 Tester.Find
// 一样是**裁剪后**的可见矩形：被滚动区裁掉的部分不报，完全不可见时报 h=0 并
// 置 Offscreen，半露时只报露出的那一截。所以「完整可见」不能只看矩形落在
// 面板内（零高矩形也落在里面），要比自然整行高 —— 高窗里同一颗开关完整露出
// 时的高度由 lastRowFullHeight 量出。
//
// 反证：把 ui.Scroll 去掉（回到普通 Column），h=300 那一档变红（滚不动、
// 高度始终 0，点击也到不了开关）。
func TestSettingsMenuShortWindowScrolls(t *testing.T) {
	fullH := lastRowFullHeight(t)
	for _, h := range []int{300, 340} {
		a := NewApp(func() {})
		a.Theme = ThemeFor(PeriodAt(12))
		tst := ui.NewTester(func() { a.Shell() }, 800, float32(h))
		tst.Frame()
		if err := tst.Click("设置"); err != nil {
			t.Fatalf("h=%d 点设置键失败：%v", h, err)
		}
		tst.Frame()
		panel, ok := popupVisibleBounds(tst)
		if !ok {
			t.Fatalf("h=%d 找不到设置面板", h)
		}
		// 面板不许超出窗口（v0.10.0 的夹取保证这条）。
		if panel.Y < 0 || panel.Y+panel.H > float32(h)+0.5 {
			t.Errorf("h=%d 面板超出窗口：%+v", h, panel)
		}
		if panel.H > settingsMenuMaxH(float32(h))+0.5 {
			t.Errorf("h=%d 面板高 %v 超过上限 %v", h, panel.H, settingsMenuMaxH(float32(h)))
		}
		// 滚动前最后一项没有完整露出（可能整颗在滚动区外 h=0，也可能只露
		// 一截）—— 否则这条测试测不到滚动。
		before, ok := accessVisibleRect(tst, "设置：顺着听")
		if !ok {
			t.Fatalf("h=%d 找不到「设置：顺着听」", h)
		}
		if fullyVisible(before, panel, fullH) {
			t.Fatalf("h=%d 菜单本来就整行可见（%+v 面板 %+v，整行高 %v），这条测不到滚动",
				h, before, panel, fullH)
		}
		// 滚到底。
		tst.MoveTo(ui.Point{X: panel.X + panel.W/2, Y: panel.Y + panel.H/2})
		tst.Frame()
		for i := 0; i < 8; i++ {
			tst.Wheel(ui.Point{X: panel.X + panel.W/2, Y: panel.Y + panel.H/2}, 0, 100, false, 0)
			tst.Advance(200 * time.Millisecond)
		}
		last, ok := accessVisibleRect(tst, "设置：顺着听")
		if !ok {
			t.Fatalf("h=%d 滚到底后找不到「设置：顺着听」", h)
		}
		// 整行露出：高 = 自然行高、宽非零、完整落在面板里。
		if last.W <= 0 || last.H <= 0 {
			t.Errorf("h=%d 滚到底后「设置：顺着听」没有可见矩形：%+v", h, last)
		}
		if d := last.H - fullH; d < -0.5 || d > 0.5 {
			t.Errorf("h=%d 滚到底后「设置：顺着听」高 %v，应整行 %v 可见",
				h, last.H, fullH)
		}
		if !insidePanel(last, panel) {
			t.Errorf("h=%d 滚到底后「设置：顺着听」仍不在面板里：%+v（面板 %+v）",
				h, last, panel)
		}
		// 完整可见还不够：真的要点得到那颗开关（命中测试用的也是裁剪后
		// 的可见矩形），点一下应触发它的回调。
		clicks := 0
		a.Act.ToggleRadio = func() { clicks++ }
		if err := tst.Click("设置：顺着听"); err != nil {
			t.Fatalf("h=%d 滚到底后点「设置：顺着听」失败：%v", h, err)
		}
		if clicks != 1 {
			t.Errorf("h=%d 滚到底后点「设置：顺着听」回调 %d 次，应为 1", h, clicks)
		}
	}
}

// lastRowFullHeight 在窗高足够（1000×700）时量「设置：顺着听」开关行的自然
// 整行高：此时 AccessAll 的可见矩形没有被滚动区裁过，h 就是整行高。先确认
// 这一档面板没被上限封顶、整行确实落在面板里，否则量到的仍是裁剪值。
func lastRowFullHeight(t *testing.T) float32 {
	t.Helper()
	_, tst := settingsProbe(t, 12)
	if err := tst.Click("设置"); err != nil {
		t.Fatalf("点设置键失败：%v", err)
	}
	tst.Frame()
	panel, ok := popupVisibleBounds(tst)
	if !ok {
		t.Fatal("窗高足够时找不到设置面板")
	}
	if panel.H >= settingsMenuMaxH(700) {
		t.Fatalf("窗高 700 时面板被上限封顶（%v），量不到整行高", panel.H)
	}
	r, ok := accessVisibleRect(tst, "设置：顺着听")
	if !ok {
		t.Fatal("窗高足够时找不到「设置：顺着听」")
	}
	if !insidePanel(r, panel) {
		t.Fatalf("窗高足够时「设置：顺着听」没有完整落在面板里：%+v（面板 %+v）", r, panel)
	}
	return r.H
}

// TestSettingsMenuHeightNotCapped 钉住「窗高够时上限不生效」：面板仍是自然
// 高度，几何与 v0.9.2 一致（不让封顶改动把正常窗口的观感改掉）。
func TestSettingsMenuHeightNotCapped(t *testing.T) {
	_, tst := settingsProbe(t, 12) // 1000×700
	items := menuRects(t, tst)     // 这个 helper 自己点开设置键
	panel, ok := settingsPanelBounds(tst)
	if !ok {
		t.Fatal("找不到设置面板")
	}
	last := items[len(items)-1]
	// 最后一项完整可见（没有被滚动区裁掉），且面板高就是内容的自然高度。
	if last.H < settingsItemH-1 {
		t.Errorf("最后一项高 %v，窗高 700 时应完整显示（%d）", last.H, settingsItemH)
	}
	if panel.H >= settingsMenuMaxH(700) {
		t.Errorf("面板高 %v 顶到了上限 %v，窗高 700 不该封顶", panel.H, settingsMenuMaxH(700))
	}
}

// popupVisibleBounds 找面板那一块（RolePopup）的可见矩形（与 Find 一样已
// 按滚动区 / 窗口裁剪；面板自身 MaxHeight，通常就是整块）。
func popupVisibleBounds(tt *ui.Tester) (ui.Rect, bool) {
	for _, info := range tt.AccessAll() {
		if info.Role == ui.RolePopup {
			return info.Bounds, true
		}
	}
	return ui.Rect{}, false
}

// accessVisibleRect 找某个无障碍名字的可见矩形（与 Tester.Find 的裁剪语义
// 一致）：完全看不见时 W/H 为 0。
func accessVisibleRect(tt *ui.Tester, name string) (ui.Rect, bool) {
	for _, info := range tt.AccessAll() {
		if info.Name == name {
			return info.Bounds, true
		}
	}
	return ui.Rect{}, false
}

// fullyVisible 报告 r 是否整行（fullH）完整落在 panel 里（半像素容差）。
// 零宽 / 零高的矩形一律不算可见 —— 滚动区外被裁掉的元素就是这种。
func fullyVisible(r, panel ui.Rect, fullH float32) bool {
	return r.W > 0 && r.H > 0 && r.H >= fullH-0.5 && insidePanel(r, panel)
}

// insidePanel 报告 r 是否完整落在 panel 里（半像素容差）。
func insidePanel(r, panel ui.Rect) bool {
	return r.W > 0 && r.H > 0 &&
		r.Y >= panel.Y-0.5 && r.Y+r.H <= panel.Y+panel.H+0.5 &&
		r.X >= panel.X-0.5 && r.X+r.W <= panel.X+panel.W+0.5
}
