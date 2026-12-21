package view

import (
	"image"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// 抽屉表头 tab 的材质测试。原版
// `[data-slot="wrapper"] header [data-slot="tab"]`：
//
//	常态  1px --glass-border（白 .55）边、--liquid-bg（白 .22）底、box-shadow none
//	悬停  1px --glass-border-bright（白 .72）边、--liquid-bg-hover（白 .30）底、
//	      box-shadow --liquid-shadow（0 8 24 墨 .07 + 0 1 4 墨 .03）
//	选中  1px --glass-border-bright 边、白 .52 底、
//	      box-shadow --liquid-shadow-lifted（0 16 38 墨 .11 + 0 2 8 墨 .04）
//	::before  --glass-sheen-static 洗光
//	::after   1px --liquid-rim 聚光描边（常态 opacity .65、选中 1）
//	          + --liquid-chromatic / inset 0 1px 1px .5px 白 .9 / inset 0 -1px 1px 墨 .06
//	:active   transform: none（tab 按下不缩放）
//
// 状态解析在 headeraction.go（与表头动作键共用一套，深色主题下两族收敛到同一
// 套深色玻璃）；这里钉住浅色液态玻璃的取值与「选中 + 悬停 / 选中 + 按下」的
// 状态优先级，以及过渡真的接在 tab 上。

// freezeHeaderFades 把表头材质的三条过渡（色值 / 阴影 / 聚光边）换成瞬时写入，
// 供像素对照测试消除动画相位干扰（同 freezePartSearchFades 的手法）。过渡本身
// 的正确性由 TestHeaderFadeWired / TestHeaderLiftGrowsFromNone 单独钉住。
func freezeHeaderFades(t *testing.T) {
	t.Helper()
	fade, rim, lift := headerFade, headerRimFade, headerLift
	headerFade = func(_ ui.Element, _ string, target style.Color, _ ui.Animation) style.Color {
		return target
	}
	headerRimFade = func(_ ui.Element, target float32, _ ui.Animation) float32 { return target }
	headerLift = func(_ ui.Element, _ string, s shadowSpec, _ ui.Animation) shadowSpec { return s }
	headerLiveInstant = true
	t.Cleanup(func() { headerFade, headerRimFade, headerLift = fade, rim, lift; headerLiveInstant = false })
}

// drawerTabProbe 起一个打开了搜索抽屉的无头窗口：表头是「搜索」标题 +
// 综合 / 最多播放 / 最新发布 三个 tab，默认选中「综合」。
func drawerTabProbe(t *testing.T) (*App, *ui.Tester) {
	t.Helper()
	a := NewApp(func() {})
	a.Theme = ThemeFor(PeriodAt(12))
	a.Drawer = DrawerSearch
	a.Query = "关键词"
	return a, settleTester(ui.NewTester(func() { a.Shell() }, 900, 680))
}

// TestDrawerTabPaintTokens 钉住浅色 tab 四态（常态 / 悬停 / 选中 / 选中 + 悬停，
// 以及按下两档）。选中 + 悬停必须比选中更实、边更亮（此前选中规则压过 :hover，
// 悬停毫无反馈）；按下不得抹掉选中。
func TestDrawerTabPaintTokens(t *testing.T) {
	th := ThemeFor(PeriodAt(12)) // 浅色
	white := style.Hex("#ffffff")

	base := th.headerPaintFor(headerState{}, headerTabFamily)
	if base.Fill != white.Alpha(0.22) {
		t.Errorf("常态底 = %v，应为 --liquid-bg 白 .22", base.Fill)
	}
	if base.Border != white.Alpha(0.55) {
		t.Errorf("常态边 = %v，应为 --glass-border 白 .55", base.Border)
	}
	if base.Rim != 0.65 {
		t.Errorf("常态 ::after opacity = %v，应为 .65", base.Rim)
	}
	if !base.Sheen {
		t.Error("浅色 tab 应画 --glass-sheen-static 洗光")
	}
	if base.Outer != [2]shadowSpec{} {
		t.Errorf("常态 box-shadow 应为 none（两层零值），得到 %+v", base.Outer)
	}

	hover := th.headerPaintFor(headerState{Hovered: true}, headerTabFamily)
	if hover.Fill != white.Alpha(0.30) {
		t.Errorf("悬停底 = %v，应为 --liquid-bg-hover 白 .30", hover.Fill)
	}
	if hover.Border != white.Alpha(0.72) {
		t.Errorf("悬停边 = %v，应为 --glass-border-bright 白 .72", hover.Border)
	}
	if hover.Rim != 0.65 {
		t.Errorf("悬停未选中不覆写 ::after opacity，应为 .65，得到 %v", hover.Rim)
	}
	if hover.Outer[0] != (shadowSpec{0, 8, 24, 0, shadowInk.Alpha(0.07)}) {
		t.Errorf("悬停抬起第一层 = %+v，应为 --liquid-shadow 0 8 24 墨 .07", hover.Outer[0])
	}
	if hover.Outer[1] != (shadowSpec{0, 1, 4, 0, shadowInk.Alpha(0.03)}) {
		t.Errorf("悬停抬起第二层 = %+v，应为 --liquid-shadow 0 1 4 墨 .03", hover.Outer[1])
	}

	act := th.headerPaintFor(headerState{Selected: true}, headerTabFamily)
	if act.Fill != white.Alpha(0.52) {
		t.Errorf("选中底 = %v，应为白 .52", act.Fill)
	}
	if act.Border != white.Alpha(0.72) {
		t.Errorf("选中边 = %v，应为 --glass-border-bright 白 .72", act.Border)
	}
	if act.Rim != 1 {
		t.Errorf("选中 ::after opacity = %v，应为 1", act.Rim)
	}
	if act.Outer[0] != (shadowSpec{0, 16, 38, 0, shadowInk.Alpha(0.11)}) {
		t.Errorf("选中抬起第一层 = %+v，应为 --liquid-shadow-lifted 0 16 38 墨 .11", act.Outer[0])
	}
	if act.Outer[1] != (shadowSpec{0, 2, 8, 0, shadowInk.Alpha(0.04)}) {
		t.Errorf("选中抬起第二层 = %+v，应为 --liquid-shadow-lifted 0 2 8 墨 .04", act.Outer[1])
	}

	// 选中 + 悬停：仍按选中（蓝字 / 满圈聚光边），但底更实、边更亮。
	both := th.headerPaintFor(headerState{Selected: true, Hovered: true}, headerTabFamily)
	if both.Rim != 1 {
		t.Errorf("选中 + 悬停 ::after opacity = %v，应为 1（保持选中）", both.Rim)
	}
	if both.Fill == act.Fill || both.Border == act.Border {
		t.Errorf("选中 + 悬停应比选中更实 / 边更亮，得到 %+v（选中 %+v）", both, act)
	}
	if both.Fill.A <= act.Fill.A {
		t.Errorf("选中 + 悬停的底应更实（alpha 更大）：%v vs %v", both.Fill, act.Fill)
	}

	// 按下：未选中压暗；选中仍保留选中（实底 + 满圈聚光边）。
	press := th.headerPaintFor(headerState{Pressed: true}, headerTabFamily)
	if press.Fill.A >= base.Fill.A {
		t.Errorf("未选中按下应压暗（alpha 更小）：%v vs 常态 %v", press.Fill, base.Fill)
	}
	if press.Outer != [2]shadowSpec{} {
		t.Errorf("未选中按下不该抬起：%+v", press.Outer)
	}
	pressAct := th.headerPaintFor(headerState{Selected: true, Pressed: true}, headerTabFamily)
	if pressAct.Rim != 1 || pressAct.Outer[0] != act.Outer[0] {
		t.Errorf("选中按下丢了选中：%+v", pressAct)
	}
	if pressAct.Fill.A >= act.Fill.A {
		t.Errorf("选中按下应压暗一层（alpha 更小）：%v vs 选中 %v", pressAct.Fill, act.Fill)
	}
}

// TestDrawerTabInkTokens 钉住文字色三态。
func TestDrawerTabInkTokens(t *testing.T) {
	if got := drawerTabInk(false, false); got != style.Hex("#475569") {
		t.Errorf("常态墨色 = %v，应为 #475569", got)
	}
	if got := drawerTabInk(false, true); got != style.Hex("#334155") {
		t.Errorf("悬停墨色 = %v，应为 #334155", got)
	}
	if got := drawerTabInk(true, false); got != style.Hex("#0369a1") {
		t.Errorf("选中墨色 = %v，应为 #0369a1", got)
	}
	if got := drawerTabInk(true, true); got != style.Hex("#0369a1") {
		t.Errorf("选中 + 悬停墨色 = %v，应为 #0369a1", got)
	}
}

// TestDrawerTabAnimTokens 钉住过渡参数：原版 tab 的 border-color / box-shadow /
// color / ::before background-color / ::after opacity 都是 0.2s ease。
func TestDrawerTabAnimTokens(t *testing.T) {
	if drawerTabAnim.Duration != 200*time.Millisecond {
		t.Errorf("时长 = %v, want 200ms（原版 0.2s）", drawerTabAnim.Duration)
	}
	if drawerTabAnim.Spring != (ui.SpringOptions{}) {
		t.Errorf("应为曲线动画，不是弹簧：%+v", drawerTabAnim.Spring)
	}
	if drawerTabAnim.Ease == nil {
		t.Fatal("缺少缓动曲线")
	}
	want := ui.CubicBezier(0.25, 0.1, 0.25, 1)
	for _, x := range []float32{0.1, 0.3, 0.5, 0.8, 0.95} {
		if d := math.Abs(float64(drawerTabAnim.Ease(x) - want(x))); d > 1e-6 {
			t.Errorf("缓动在 %.2f 处 = %v, want CSS ease %v", x, drawerTabAnim.Ease(x), want(x))
		}
	}
}

// TestHeaderFadeWired 实测色值真的走过渡（换目标那一帧曲线 t=0 ⇒ 返回上一帧的值），
// 且桌面要求减少动态效果时当帧到位。
func TestHeaderFadeWired(t *testing.T) {
	colA, colB := style.Hex("#ffffff").Alpha(0.22), style.Hex("#ffffff").Alpha(0.30)
	cur := colA
	var cols []style.Color
	var rims []float32
	rimTarget := float32(0.65)
	tt := perFrameTester(func() {
		b := ui.Box()
		cols = append(cols, headerFade(b, "probe", cur, drawerTabAnim))
		rims = append(rims, headerRimFade(b, rimTarget, drawerTabAnim))
	}, 60, 60)
	tt.Frame()
	if len(cols) == 0 || len(rims) == 0 {
		t.Fatal("探针视图没有被构建")
	}
	if cols[0] != colA {
		t.Fatalf("首帧应直接取目标 %v，得到 %v", colA, cols[0])
	}
	if rims[0] != 0.65 {
		t.Fatalf("首帧不透明度应直接取目标 .65，得到 %v", rims[0])
	}

	cols, rims = nil, nil
	cur, rimTarget = colB, 1
	tt.Frame()
	if cols[0] == colB {
		t.Errorf("换目标的当帧就跳到新色 %v —— 没走 200ms 过渡", colB)
	}
	if cols[0] != colA {
		t.Errorf("色值过渡应从上一帧 %v 起步，得到 %v", colA, cols[0])
	}
	if rims[0] == 1 {
		t.Error("::after opacity 换目标的当帧就跳到 1 —— 没走 200ms 过渡")
	}
	if rims[0] != 0.65 {
		t.Errorf("::after opacity 应从上一帧 .65 起步，得到 %v", rims[0])
	}
}

// TestHeaderLiftGrowsFromNone 实测常态（box-shadow: none）→ 抬起时几何真的从零
// 长出来（同 partSearch 的同类测试）。
func TestHeaderLiftGrowsFromNone(t *testing.T) {
	cur := shadowSpec{}
	var got []shadowSpec
	tt := perFrameTester(func() {
		b := ui.Box()
		got = append(got, headerLift(b, "probe", cur, drawerTabAnim))
	}, 60, 60)
	tt.Frame() // 首帧：零
	cur = shadowSpec{0, 8, 24, 0, shadowInk.Alpha(0.07)}
	got = nil
	tt.Frame()
	if len(got) == 0 {
		t.Fatal("探针视图没有被构建")
	}
	// 颜色比较只看通道：AnimatedColor 的全透明值带着 set 标记，与零值结构体
	// 不相等，但视觉上是同一个「没有颜色」。
	if got[0].X != 0 || got[0].Y != 0 || got[0].Blur != 0 || got[0].Spread != 0 || got[0].C.A != 0 {
		t.Errorf("常态 → 抬起应仍为零几何起步，得到 %+v", got[0])
	}
}

// TestDrawerTabGlassWired 反证 tab 真的画了 ::before 洗光 + ::after 聚光描边：
// 把 drawerTabGlass 换成 no-op 后 tab 矩形内像素跟着变。
func TestDrawerTabGlassWired(t *testing.T) {
	freezeHeaderFades(t)
	orig := drawerTabGlassLive
	defer func() { drawerTabGlassLive = orig }()

	render := func(stub bool) (*image.RGBA, ui.Rect) {
		if stub {
			drawerTabGlassLive = func(b ui.Element, rim *ui.Animated) ui.Element { return b }
		} else {
			drawerTabGlassLive = orig
		}
		_, tt := drawerTabProbe(t)
		r, ok := tt.Find("综合")
		if !ok {
			t.Fatal("搜索抽屉表头里找不到「综合」tab")
		}
		return tt.Image(), r
	}

	on, rect := render(false)
	off, _ := render(true)

	changed := 0
	for y := int(rect.Y); y < int(rect.Y+rect.H); y++ {
		for x := int(rect.X); x < int(rect.X+rect.W); x++ {
			if rgbAt(on, x, y) != rgbAt(off, x, y) {
				changed++
			}
		}
	}
	t.Logf("关掉 tab 玻璃层后「综合」内变化 %d 像素", changed)
	// 阈值 60：tab 的洗光/描边与底色的对比很小，实测 88 像素（见历史注释）。
	if changed < 60 {
		t.Errorf("tab 的 ::before/::after 没画上：只变了 %d 个像素", changed)
	}
}

// TestDrawerTabNoPressScale tab 按下**不缩放**：原版
// `header [data-slot="tab"]:active { transform: none !important }`。
func TestDrawerTabNoPressScale(t *testing.T) {
	freezeHeaderFades(t)
	_, tt := drawerTabProbe(t)
	tt.MoveTo(ui.Point{X: -1, Y: -1})
	tt.Frame()
	rest, ok := tt.Find("综合")
	if !ok {
		t.Fatal("找不到「综合」tab")
	}
	cx, cy := rest.X+rest.W/2, rest.Y+rest.H/2
	tt.Press(ui.Point{X: cx, Y: cy}, 0)
	pressed, ok := tt.Find("综合")
	if !ok {
		t.Fatal("按下后找不到「综合」tab")
	}
	if d := pressed.W - rest.W; d > 0.5 || d < -0.5 {
		t.Errorf("按下应保持原尺寸（原版 :active transform: none）：宽 %v → %v", rest.W, pressed.W)
	}
	tt.Release(ui.Point{X: cx, Y: cy})
}

// TestDrawerTabNoHoverLift tab 悬停**不上浮**：原版这条规则没有 `:hover` 位移。
func TestDrawerTabNoHoverLift(t *testing.T) {
	freezeHeaderFades(t)
	_, tt := drawerTabProbe(t)
	tt.MoveTo(ui.Point{X: -1, Y: -1})
	tt.Frame()
	rest, ok := tt.Find("综合")
	if !ok {
		t.Fatal("找不到「综合」tab")
	}
	tt.MoveTo(ui.Point{X: rest.X + rest.W/2, Y: rest.Y + rest.H/2})
	tt.Frame()
	hover, ok := tt.Find("综合")
	if !ok {
		t.Fatal("悬停后找不到「综合」tab")
	}
	if hover.Y != rest.Y {
		t.Errorf("悬停把 tab 上移了：Y %v → %v（原版没有 :hover 位移）", rest.Y, hover.Y)
	}
}

// TestFolderTabSelectionAndHover 收藏夹 tab 与普通 tab 是同一套材质
// （原版它们就是同一个 `[data-slot="tab"]` 规则，只放在 .collect-tabs-scroll 里）：
// 选中那颗更实，悬停未选中的那颗有可见变化。
func TestFolderTabSelectionAndHover(t *testing.T) {
	freezeHeaderFades(t)
	a := NewApp(func() {})
	a.Theme = ThemeFor(PeriodAt(12))
	a.Drawer = "favorite"
	a.Folders = []Folder{{ID: 1, Title: "默认收藏夹", Count: 3}, {ID: 2, Title: "音乐", Count: 8}}
	a.FolderID = 1
	tt := settleTester(ui.NewTester(func() { a.Shell() }, 900, 680))

	active := headerRender(t, tt, "默认收藏夹 (3)", "rest")
	inactive := headerRender(t, tt, "音乐 (8)", "rest")
	if d := absF(float32(headerBand(t, active, 0.45, 0.55) - headerBand(t, inactive, 0.45, 0.55))); d < 1.5 {
		t.Errorf("选中的收藏夹 tab 与未选中的键面亮度只差 %.2f（选中态没画出来）", d)
	}
	hover := headerRender(t, tt, "音乐 (8)", "hover")
	if n := headerChanged(inactive, hover); n < 100 {
		t.Errorf("收藏夹 tab 悬停只变了 %d 个像素", n)
	}
}

// TestDrawerTabHoverFillWired 无头实测：悬停把 tab 底从 --liquid-bg（白 .22）
// 换成 --liquid-bg-hover（白 .30）、边提到 --glass-border-bright 并抬起一档，
// tab 区域内的像素应随之变化。
//
// 必须悬停**未选中**的 tab（「最多播放」）：选中态另有一套材质（见
// TestActiveTabHoverStaysSelected）。
func TestDrawerTabHoverFillWired(t *testing.T) {
	freezeHeaderFades(t)

	render := func(hover bool) (*image.RGBA, ui.Rect) {
		_, tt := drawerTabProbe(t)
		r, ok := tt.Find("最多播放")
		if !ok {
			t.Fatal("找不到「最多播放」tab")
		}
		if hover {
			tt.MoveTo(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
			tt.Frame()
			r, ok = tt.Find("最多播放")
			if !ok {
				t.Fatal("悬停后找不到「最多播放」tab")
			}
		}
		return tt.Image(), r
	}

	rest, rect := render(false)
	hover, _ := render(true)
	changed := 0
	for y := int(rect.Y); y < int(rect.Y+rect.H); y++ {
		for x := int(rect.X); x < int(rect.X+rect.W); x++ {
			if rgbAt(rest, x, y) != rgbAt(hover, x, y) {
				changed++
			}
		}
	}
	t.Logf("悬停让「最多播放」内 %d 像素变化", changed)
	if changed < 100 {
		t.Errorf("悬停只让 %d 个像素变化：悬停材质（白 .30 底 + 亮边 + 抬起）没接上？", changed)
	}
}

// TestDanmakuTabSwitchKeepsAutoScroll 钉住切 tab 不再重置自动跟随：
// 用户手动关闭后切到评论再切回弹幕，仍保持关闭（跨 tab/重启的持久偏好）。
func TestDanmakuTabSwitchKeepsAutoScroll(t *testing.T) {
	a := NewApp(func() {})
	a.Theme = ThemeFor(PeriodAt(12))
	a.Drawer = DrawerDanmaku
	a.DanmakuAutoScroll = false
	tt := settleTester(ui.NewTester(func() { a.Shell() }, 900, 680))

	if err := tt.Click("评论"); err != nil {
		t.Fatalf("点「评论」tab：%v", err)
	}
	tt.Frame()
	if err := tt.Click("弹幕 (0)"); err != nil {
		t.Fatalf("点回「弹幕」tab：%v", err)
	}
	tt.Frame()

	if a.DanmakuAutoScroll {
		t.Error("切回弹幕 tab 不应重置用户关闭的自动跟随")
	}
}

// TestDrawerTabGroupRoleAndSelection 钉住抽屉 tab 排的无障碍结构与键盘行为，
// 对齐原版 HeroUI <Tabs aria-label=…>（每个抽屉表头都是它）：
//
//   - 整排是 role=tablist（非 Linux 是 mygo RoleTabList；Linux 为避开 GTK 4.24
//     的 notebook tab-list critical 用 RoleGroup）+ FocusGroup(Horizontal)；
//   - 每颗 tab 是 role=tab（RoleTab），选中态带 checked（aria-selected）；
//   - 左右方向键在 tab 间移动焦点，且**移动即选中**（HeroUI Tabs 默认
//     keyboardActivation="automatic"）。
func TestDrawerTabGroupRoleAndSelection(t *testing.T) {
	// 源码链（无头 Tester 不导出无障碍树）：
	flat := flattenNoComments(t, "drawer.go")
	if !strings.Contains(flat, `Role(tabListRole()).FocusGroup(ui.Horizontal).Label(tabListLabel(group))`) {
		t.Error("tab 排没有接 role=tablist + FocusGroup(Horizontal) + aria-label")
	}
	if !strings.Contains(flat, `Role(ui.RoleTab).Checked(active)`) {
		t.Error("tab 没有接 role=tab + 选中态（aria-selected）")
	}
	if !strings.Contains(flat, `tabArrowSelect(els,func(iint){onSelect(items[i].Key)})`) {
		t.Error("tab 排没有接左右方向键的「移动即选中」")
	}
	// aria-label 逐组对齐原版：六个抽屉 tab 组各有文案。
	for group, label := range map[string]string{
		"sort": "搜索结果排序", "rec": "热门/推荐切换", "hist": "历史/稍后再看切换",
		"up": "视频/合集切换", "dm": "弹幕/评论切换", "playlist": "播放列表来源切换",
	} {
		if got := tabListLabel(group); got != label {
			t.Errorf("tabListLabel(%q) = %q，应为 %q（原版 <Tabs aria-label>）", group, got, label)
		}
	}

	// 无头实测：搜索抽屉三个 tab，点「综合」聚焦，Right 两次依次选中
	// 「最多播放」「最新发布」。
	a := NewApp(func() {})
	a.Theme = ThemeFor(PeriodAt(12))
	a.Drawer = DrawerSearch
	a.Query = "关键词"
	a.SortOrder = SortTotal
	tt := settleTester(ui.NewTester(func() { a.Shell() }, 900, 680))
	if err := tt.Click("综合"); err != nil {
		t.Fatalf("点「综合」失败：%v", err)
	}
	tt.Frame()
	if !tt.Focused("综合") {
		t.Fatal("点「综合」后焦点不在它上面")
	}
	tt.Key(0, ui.KeyRight)
	tt.Frame()
	if !tt.Focused("最多播放") {
		t.Error("按 → 后焦点没有移到「最多播放」")
	}
	if a.SortOrder != SortClick {
		t.Errorf("按 → 后排序 = %q，应为 %q（移动即选中）", a.SortOrder, SortClick)
	}
	tt.Key(0, ui.KeyRight)
	tt.Frame()
	if !tt.Focused("最新发布") {
		t.Error("再按 → 后焦点没有移到「最新发布」")
	}
	if a.SortOrder != SortUpdate {
		t.Errorf("再按 → 后排序 = %q，应为 %q", a.SortOrder, SortUpdate)
	}
	// ← 回退：焦点与选中一起回到「最多播放」。
	tt.Key(0, ui.KeyLeft)
	tt.Frame()
	if !tt.Focused("最多播放") || a.SortOrder != SortClick {
		t.Errorf("按 ← 后没有回到「最多播放」（focused=%v sort=%q）",
			tt.Focused("最多播放"), a.SortOrder)
	}
}

// TestTabListRoleLinuxWorkaround 钉住 Linux 的 tablist 角色回退：GTK 4.24 会把
// 任何 RoleTabList accessible 误当 GtkNotebook，在非 GtkWidget 对象上调
// gtk_widget_get_parent 刷 critical。Linux 改用带 Label 的 RoleGroup，其他平台
// 仍是 RoleTabList。
func TestTabListRoleLinuxWorkaround(t *testing.T) {
	orig := viewGOOS
	defer func() { viewGOOS = orig }()
	viewGOOS = "linux"
	if got := tabListRole(); got != ui.RoleGroup {
		t.Errorf("linux tabListRole() = %v，应为 RoleGroup（避开 GTK 4.24 critical）", got)
	}
	viewGOOS = "darwin"
	if got := tabListRole(); got != ui.RoleTabList {
		t.Errorf("darwin tabListRole() = %v，应为 RoleTabList", got)
	}
	viewGOOS = "windows"
	if got := tabListRole(); got != ui.RoleTabList {
		t.Errorf("windows tabListRole() = %v，应为 RoleTabList", got)
	}
}
