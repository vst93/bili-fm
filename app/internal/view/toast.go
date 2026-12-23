package view

import (
	"time"

	"github.com/egoist/mygo/plugins/glass"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// toastDuration 是每条 toast 的停留时长：原版 src/utils/toast.ts 的
// `duration = 2000`（框架默认是 4s，所以这里显式覆盖）。
const toastDuration = 2 * time.Second

// toastEnterAttr / toastExitAttr 是 1.0 的入场/退场起点（原 Enter/Exit
// Motion 的 Y:-8、Opacity:0）。声明成 var 便于测试换桩做反证（空的 Enter
// 等于不再淡入，首帧即显形）。
var toastEnterAttr = func() s.Attr { return s.Enter(s.Opacity(0), s.Y(-8)) }

// toastEnterStart 是入场动画的起点（原版 Enter 的 opacity 0 / 上移 8px）。
// 视图每帧重建：框架的 Enter 每帧重新入场（停在起点），淡入改由跨帧
// 动画值驱动，起点就从这里取（测试换桩反证时一并改）。
var toastEnterStart = func() (float32, float32) { return 0, -8 }
var toastExitAttr = func() s.Attr { return s.Exit(s.Opacity(0), s.Y(-8)) }

// toastEnterDuration 是 toast 入场过渡的时长（原版 `duration-300`）。声明成
// var 便于无头测试把它放长：无头测试拿不到 mygo 的测试时钟，固定 300ms 会在
// 一次 settle（最多 20 帧）里被墙钟跑完，导致「首帧仍透明」的采样偶发假红
// （负载抖动）。放长到远大于一次 settle 的墙钟耗时，首帧就稳定停在 Enter 的
// 起点（见 TestToastFadesIn）。
var toastEnterDuration = 300 * time.Millisecond

// toastTransition 是原版根的 `transition-all duration-300` + `-translate-y-2`
// （Tailwind 0.5rem = 8px，向上）：入场从上方 8px 淡入、退场向上一路淡出。
// 声明成 var 便于测试换桩做反证（去掉 Enter = 不再淡入，首帧即显形）。
var toastTransition = func() *ui.Transition {
	return &ui.Transition{
		Animation: ui.Animation{Duration: toastEnterDuration, Ease: ui.EaseOut},
		Colors:    true,
		Opacity:   true,
		Position:  true,
		Shadow:    true,
	}
}

// toastRadius 是 .toast-glass 的 `border-radius: 13px`。
const toastRadius = 13

// toastPadX 是 toast 根的左右内边距（原版 px-3 = 12？按内联 p-2 px-4 取 16）。
// 供无头像素测试定位根内的图标区域。
const toastPadX = 16

// 注意 toast 的原版**没有**玻璃底色：Toast.tsx 的内联 `style.background` 是
// 简写，把 `.toast-glass` 的 `background: var(--glass-bg)`（白 .24）一起顶掉了，
// 只剩 `backdrop-filter: var(--glass-blur)`（blur 20px）+ 内联渐变。所以这里
// 必须用 glass.Blur（只模糊、不染色/不提亮）+ 内联渐变，不能用 glass.Glass{}——
// 后者是 Regular 材质，会把玻璃下的东西「frosts and lightens」，整块比原版白
// 一档（实测右下角比背景亮 +18.5 灰阶，改后 +2.1）。

// toastSpecularInsets 是 .toast-glass 的 `box-shadow: var(--glass-specular)` 那两层
// 内影（globals.css:964）：顶缘 1px 白 .9 的聚光 + 下缘 1px 深 slate .06 的暗线。
// 框架玻璃只在 1px 环上做边缘折光，顶不到 .9 的高光，也没有那条下缘暗线，
// 此前 toast 只接了 --glass-shadow-lifted 的外投影，整块比原版平一档。
func toastSpecularInsets() [2]s.Color {
	return [2]s.Color{
		s.Hex("#ffffff").Alpha(0.9),  // inset 0 1px 1px .5px var(--glass-highlight)
		s.Hex("#0f172a").Alpha(0.06), // inset 0 -1px 1px rgba(15,23,42,.06)
	}
}

// toastFillStops 是原版根元素的内联背景
// `linear-gradient(135deg, rgba(255,255,255,0.5), accentForType(type))`，
// 其中 accentForType 是类型色 8%。135°：左上白、右下透出类型色。
func toastFillStops(tint s.Color) (s.Color, s.Color) {
	return s.Hex("#ffffff").Alpha(0.5), tint.Alpha(0.08)
}

// toastViewport 是自定义的 toast 外观（原版 .toast-glass）：右上角（fixed
// top-4 right-4）、玻璃卡片 + 135° 类型渐变 + 左侧类型图标 + 文案，2s 后
// 自动消失（退场由 toastTransition 上滑淡出）。
func (a *App) toastViewport() {
	ui.ToastViewportBase(func(viewport ui.Element) {
		// 原版 toast 在右上角（fixed top-4 right-4），彼此 gap 8。
		//
		// 注意这里**不能**铺成 Left(0)/Top(0)/Right(0)/Bottom(0) 的全窗容器：
		// 框架给 viewport 那一层 Column 挂了 OnHover（用于「指针在 toast 上
		// 时暂停倒计时」），而 OnHover 会让元素带 flagHovers、参与命中测试。
		// 全窗 viewport 就会把整个窗口的点击全部吃掉——表现是弹过一条 toast
		// 之后页面所有按钮/抽屉/选择器都点不动，而且指针永远在 viewport 内，
		// 倒计时永远暂停，toast 也不消失，整页像卡死一样。
		// 只按内容尺寸贴在右上角（Top/Right + Padding），hover 命中区就只
		// 覆盖 toast 本身，不遮挡下面的界面。
		viewport.Style(s.Position(s.Absolute), s.Top(0), s.Right(0), s.Align(s.End), s.Padding(16), s.Gap(8))
	}, func(p ui.ToastParts) {
		t := p.Toast
		{
			tint, ic := toastAccent(t.Type)
			from, to := toastFillStops(tint)
			// 入场/退场：原版是 CSS transition（上方 8px、300ms）。框架的
			// Enter 在每帧重建下每帧重新入场（停在起点），所以淡入由跨帧
			// 动画值驱动（按 toast 的 ID 记，起点 → 1）；退场同理从 1 → 0。
			eo, ey := toastEnterStart()
			key := "toast-enter:" + t.ID
			// 入场进度由跨帧动画值驱动（起点 eo → 1），paint-only：LiveOpacity +
			// style.Dynamic 跟动画值算 Y 位移，中间帧只重绘不重建整窗。
			anim := toastTransition().Animation
			enterAnim := app10().elPoseAnimFrom(p.Root, key, "", eo, 1, anim)
			enter := enterAnim.Peek()
			// 动画值按帧推进，最后一帧可能停在 0.99 上下：接近落定就跳成 1，
			// 免得整块 toast 一直差一点点（顶缘内高光的实测差就是被它吃掉的）。
			if enter > 0.9 || eo >= 1 {
				enterAnim.Jump(1)
				enter = 1
			}
			p.Root.Style(ui.Animate(toastTransition()), toastEnterAttr(), toastExitAttr(),
				ui.LiveOpacity(enterAnim), s.Dynamic(func() s.Attr {
					e := enterAnim.Get()
					if e >= 0.999 {
						return s.Of()
					}
					return s.Pose(s.Transform{Y: ey * (1 - e)})
				}))
			// 浅色材质用「只模糊不染色」的 glass.Blur 打底（原版 .toast-glass 的
			// `backdrop-filter: blur(20px) saturate(1.45)`；saturate 框架没有对应
			// 项）。**不能**用 glass.Glass{}：原版 Toast.tsx 的内联 background
			// 把 .toast-glass 的白 .24 底色一起顶掉了，Regular 玻璃的提亮会让整块
			// 比原版白一档（这正是 11-07 剩余差异 ④）。深色底不透明，见下。
			root := p.Root.Style(s.Direction(s.Horizontal), s.Gap(8), s.Padding(8, 16), s.Radius(toastRadius))
			if a.Theme.Mode == "dark" {
				// 深色底不透明（floatingFill .97），不能再学浅色那样把它作为
				// Absolute 子盒铺——框架的 Absolute 子元素在本元素的流式子元素
				// **之后**绘制，那层会盖住图标和文案（实测文字区域没有任何
				// 亮像素）。直接让它进材质：cssGlass 在子元素之前画模糊 + 底色。
				root.Material(cssGlassLayer(glassBlurSigma, a.Theme.floatingFill(), nil, 1))
			} else {
				root.Material(blurLayer(glass.Blur{Radius: glassBlurSigma}))
			}
			root.Style(s.BorderWidth(1), s.BorderColor(a.Theme.GlassBorder),
				s.Shadow(s.BoxShadow{X: 0, Y: 14, Blur: 40, Spread: 0, Color: s.Hex("#0f172a").Alpha(0.10)}),
				s.Align(s.Center))
			ins := toastSpecularInsets()
			p.Root.Children(func() {
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if a.Theme.Mode != "dark" {
					// 浅色保留原版的 135° 内联渐变：它是半透明的，压在文案
					// 上仍能读；深色底已经走根材质，再铺就变成不透明遮罩。
					// TODO(mygo 1.0): .LinearGradient(ui.LinearGradient{From: from, To: to, Angle: 135}) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, ui.GradientFill(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Box().Style(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Right(0), s.Bottom(0), s.Radius(toastRadius), ui.GradientFill(ui.LinearGradient{From: from, To: to, Angle: 135})).PassThrough(true)

				}
				// TODO(mygo 1.0): .TextColor(a.Theme.text(tint)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Icon(ic).Style(s.Width(20), s.Height(20), s.NoShrink(true), s.TextColor(a.Theme.text(tint)))
				// 原版：text-sm（14）font-medium text-slate-800。
				// TODO(mygo 1.0): .TextColor(a.Theme.text(s.Hex("#1e293b"))) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(t.Title).Style(s.FontSize(14), s.FontWeight(500), s.TextColor(a.Theme.text(s.Hex("#1e293b"))))
				if t.Action != "" {
					// 动作按钮（「更改」「去播放」）：沿用提示条的玻璃语言，尺寸小而
					// 明确；ActionButton 自己负责关闭提示并执行 OnAction。
					act := p.ActionButton().Style(s.Height(24), s.Padding(0, 9), s.Radius(6), s.Background(s.Hex("#ffffff").Alpha(0.28)), s.BorderWidth(1), s.BorderColor(s.Hex("#0ea5e9").Alpha(0.35)), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true))
					if a.Theme.Mode == "dark" {
						act.Style(s.Background(s.Hex("#ffffff").Alpha(0.10)), s.BorderColor(a.Theme.GlassBorder))
					}
					act.Children(func() {
						ui.Text(t.Action).Style(s.FontSize(12), s.FontWeight(600), s.TextColor(a.Theme.text(s.Hex("#0369a1"))))
					})
				}
				// `.toast-glass::after`（globals.css:5345）的 `--glass-sheen-static`：
				// 左上径向热点（白 .24 @22% -5%，48% 归零）+ 170° 斜向洗光。
				// 伪元素是**定位**元素，CSS 的绘制顺序把它排在流式子元素（图标 /
				// 文案）之后 —— 所以这层必须建成最后一个 Absolute 子盒，不能像
				// 设置菜单那样用面板自己的 Draw（Draw 在子元素之前）。
				// 原版 `.toast-glass` 的 `--glass-specular` 两层内影也挂在这一层：
				// CSS 的 inset box-shadow 画在 background-image 之上、内容之下，
				// 而我们的类型渐变是子盒（在元素自身的 inset 之上），所以内影必须
				// 跟着这层「最上面」的 Absolute 子盒走，否则会被渐变盖掉（实测顶行
				// 反而比内部暗 8 luma）。它只占 1~2px 的缘，压不到文案。
				// TODO(mygo 1.0): .InsetShadow(ins[0]) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Shadow(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .InsetShadow(ins[1]) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Shadow(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Style(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Right(0), s.Bottom(0), s.Radius(toastRadius), s.Shadow(s.BoxShadow{X: 0, Y: 1, Blur: 1, Spread: 0, Color: ins[0], Inset: true}, s.BoxShadow{X: 0, Y: -1, Blur: 1, Spread: 0, Color: ins[1], Inset: true})).PassThrough(true).
					Draw(func(p *ui.Painter, r ui.Rect) {
						paintBakedSheen(p, r, toastRadius, a.Theme.glassSheen())
					})
			})
		}
	})
}

// toastAccent 把 toast 类型映射成原版 utils/toast.ts 的图标与颜色
// （success 勾 / error 叉 / warning 感叹 / 默认信息）。
func toastAccent(typ string) (s.Color, *ui.SVG) {
	switch typ {
	case "error":
		return s.Hex("#f43f5e"), iconCloseOne
	case "warning":
		return s.Hex("#f59e0b"), iconWarn
	case "success":
		return s.Hex("#22c55e"), iconCheckOne
	default:
		return s.Hex("#0ea5e9"), iconInfo
	}
}
