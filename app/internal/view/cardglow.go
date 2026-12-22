package view

import (
	"image"
	"math"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// 列表卡片的「指针跟随光晕」（原版 globals.css 的
// `[data-slot="wrapper"] [role="button"][class*="bg-content"]::before`）：
//
//	background: radial-gradient(200px circle at var(--hover-x) var(--hover-y),
//	    rgba(255,255,255,.6), rgba(125,211,252,.2) 40%, transparent 70%);
//	opacity: calc(var(--hover-strength) * .85);          /* 悬停时 .9 */
//
// 原版在 App.tsx 里给悬停中的那张卡挂 pointerover，逐帧把指针相对卡片的坐标
// 写进 `--hover-x/--hover-y`，于是卡上有一团跟着鼠标走的高光。原生版此前只
// 对齐了 `.is-pointer-hovered` 的边框/投影/上浮，这团光晕从来没画过。
//
// mygo 没有 radial-gradient 接口，此前用「一串同心实心圆」叠出来（由外向内，
// 每层只补该半径处还差的那点 alpha）。那是**阶梯近似**：环内 alpha 恒定，200px
// 半径上每环宽 13.3px、相邻环差 ≈17/255，浅色卡面上就是一圈圈可见的台阶。
// 本轮改为**逐像素烘一张位图**（radialGradientBitmap）：渐变径向对称，烘一张
// 单位圆、画的时候按目标半径拉伸，与 CSS 的 radial-gradient 逐像素等价。
var cardGlowStops = []gradStop{
	{0, style.RGBA(255, 255, 255, 0.6)},
	{0.4, style.RGBA(125, 211, 252, 0.2)},
	{0.7, style.RGBA(125, 211, 252, 0)},
}

const (
	// cardGlowRadius 是渐变圆的半径（原版 radial-gradient 的 200px）。
	cardGlowRadius = float32(200)
	// cardGlowOpacity 是整层不透明度（原版 .is-pointer-hovered::before 的 .9）。
	cardGlowOpacity = float32(0.9)
)

// ---------------------------------------------------------------- 径向渐变

// 圆形径向渐变走框架的 Painter.FillRadialGradient（mygo v0.7.4 起有这条
// 接口）：不再烘位图，任意半径都是解析的，也没有「384² 拉伸」那层采样。
//
// 仍留位图的只有**椭圆**渐变（`radial-gradient(ellipse 72% 62%, …)`，氛围光
// 的径向暗角，见 shell.go）：新接口的 Radius 只有一个值、只能画正圆。

// radialGradientBitmapSized 把一条「圆心居中、半径 = 边长/2」的**正圆**径向
// 渐变烘成位图，供需要椭圆拉伸的调用方（把图非等比拉到盒子上）使用。
// stops 的 At 是到半径的比例（与 CSS 的 `<color> <pct>` 同义）；边角处 t>1，
// gradAt 夹到最后一个停靠点（也就是 CSS 的 transparent 收尾）。
func radialGradientBitmapSized(stops []gradStop, n int) *ui.Bitmap {
	img := image.NewNRGBA(image.Rect(0, 0, n, n))
	c := float32(n) / 2
	for y := 0; y < n; y++ {
		for x := 0; x < n; x++ {
			dx := float32(x) + 0.5 - c
			dy := float32(y) + 0.5 - c
			col := gradAt(stops, float32(math.Sqrt(float64(dx*dx+dy*dy)))/c)
			i := img.PixOffset(x, y)
			img.Pix[i+0], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = col.R, col.G, col.B, col.A
		}
	}
	return ui.NewBitmap(img)
}

// radialSpec 是一条待画的径向渐变：CSS 停靠点，外加「整层不透明度为 1」时
// 预转好的框架停靠点（每帧现转会白白分配）。
type radialSpec struct {
	stops []gradStop
	ui    []ui.GradientStop
}

func newRadialSpec(stops []gradStop) *radialSpec {
	return &radialSpec{stops: stops, ui: gradStops(stops)}
}

// 三条渐变各建一次（进程内复用）。
var (
	cardGlowRadial        = newRadialSpec(cardGlowStops)
	cardPressTopRadial    = newRadialSpec(cardPressTopStops)
	cardPressBottomRadial = newRadialSpec(cardPressBottomStops)
)

// paintRadialStops 把一条「圆心 (cx,cy)、半径 radius」的径向渐变铺到 box 上，
// 裁到 box 的圆角，整层再乘 opacity（对应原版
// `opacity: calc(var(--hover-strength) * .85)`）。
//
// 圆心按 box 的比例传给框架（框架的 Center 是盒子宽高的分数），半径按 DIP
// 给 —— 于是同一个渐变在任意大小的卡片上都精确，没有位图拉伸的采样误差。
func paintRadialStops(p *ui.Painter, box ui.Rect, spec *radialSpec, cx, cy, radius, opacity float32) {
	if spec == nil || radius <= 0 || opacity <= 0 || box.W <= 0 || box.H <= 0 {
		return
	}
	// 整层不透明度走停靠点的 alpha（框架没有「整层 opacity」的画法）：等于 1
	// 时直接用预转好的那组，淡出期间现乘（停靠点 ≤8 个，写在栈上）。
	var buf [8]ui.GradientStop
	stops := spec.ui
	if opacity < 1 {
		buf = [8]ui.GradientStop{}
		scaled := buf[:0]
		for _, s := range spec.stops {
			scaled = append(scaled, ui.GradientStop{Color: s.C.Alpha(opacity), At: s.At})
		}
		stops = scaled
	}
	p.FillRadialGradient(box, ui.RadialGradient{
		Center: ui.Point{X: (cx - box.X) / box.W, Y: (cy - box.Y) / box.H},
		Radius: radius,
		Stops:  stops,
	}, 12)
}

// radialPaint 是「画一条径向渐变」的接线点：生产走框架的径向渐变；测试把它
// 换成空实现做计数 / 换成量化写法做反证（见 cardglow_test.go）。
var radialPaint = paintRadialStops

// cardGlowFadeAnim 是卡片指针光晕的淡出曲线（原版
// `.is-pointer-hovered::before { transition: opacity .12s ease }`）。此前原生版
// 是「指针在就画、一走就没了」的瞬时切换，指针滑出卡片时那团白光硬跳一下。
var cardGlowFadeAnim = ui.Animation{Duration: 120 * time.Millisecond, Ease: ui.EaseOut}

// paintCardGlow 把指针跟随的径向光晕画进卡片，裁到圆角矩形（原版的 ::before
// 是 overflow:hidden 卡片里的绝对定位层）。px/py 是指针相对卡片左上角的坐标，
// box 是卡片矩形。
func paintCardGlow(p *ui.Painter, box ui.Rect, px, py float32) {
	paintCardGlowAlpha(p, box, px, py, cardGlowOpacity)
}

// paintCardGlowAlpha 同 paintCardGlow，但整层不透明度由调用方给：淡出期间
// 从 cardGlowOpacity 逐帧降到 0。
func paintCardGlowAlpha(p *ui.Painter, box ui.Rect, px, py, opacity float32) {
	if opacity <= 0 {
		return
	}
	radialPaint(p, box, cardGlowRadial, box.X+px, box.Y+py, cardGlowRadius, opacity)
}

// ---------------------------------------------------------------- 按下态背景

// 原版抽屉卡片按下的 background 是三层（globals.css:4144 的
// `[data-slot="wrapper"] [role="button"][class*="bg-content"]:active`）：
//
//	radial-gradient(circle at 18% 10%, rgba(255,255,255,.7), transparent 34%),
//	radial-gradient(circle at 86% 88%, rgba(14,165,233,.13), transparent 38%),
//	linear-gradient(145deg, rgba(255,255,255,.52), rgba(255,255,255,.32) 54%,
//	                rgba(226,242,251,.42))
//
// 第一层在最上面。mygo 没有径向渐变接口，两个径向用同心圆叠（同 cardGlow），
// 线性层直接走 ui.LinearGradient.Stops。mygo 此前完全没接按下态：卡片按下去
// 只有子元素自己的反馈，整卡不压不亮，和原版差异明显。
var (
	cardPressBaseStops = []ui.GradientStop{
		{Color: style.Hex("#ffffff").Alpha(0.52), At: 0},
		{Color: style.Hex("#ffffff").Alpha(0.32), At: 0.54},
		{Color: style.Hex("#e2f2fb").Alpha(0.42), At: 1},
	}
	// 左上白高光（radial at 18% 10%，34% 处收干净）。
	cardPressTopStops = []gradStop{
		{0, style.Hex("#ffffff").Alpha(0.70)},
		{0.34, style.Hex("#ffffff").Alpha(0)},
	}
	// 右下的天蓝反光（radial at 86% 88%，38% 处收干净）。
	cardPressBottomStops = []gradStop{
		{0, style.Hex("#0ea5e9").Alpha(0.13)},
		{0.38, style.Hex("#0ea5e9").Alpha(0)},
	}
)

// cardPressScale 是按下时的缩放（原版 `transform: translateY(0) scale(0.985)`）。
const cardPressScale = 0.985

// cardPressPaint 是按下态这一帧的底色与投影（原版同一条 :active 规则）。
type cardPressPaint struct {
	Stops  []ui.GradientStop
	Inset  style.Color // inset 0 1px 0 白 .84
	Ring   style.Color // 0 0 0 2px 天蓝 .16
	Shadow style.Color // 0 4px 12px 墨 .10
}

// cardPressGradient 是按下态的线性底（原版 145° 三段渐变）。
func cardPressGradient() ui.LinearGradient {
	return ui.LinearGradient{Angle: 145, Stops: cardPressBaseStops}
}

func cardPressPaintFor() cardPressPaint {
	return cardPressPaint{
		Stops:  cardPressBaseStops,
		Inset:  style.Hex("#ffffff").Alpha(0.84),
		Ring:   style.Hex("#0ea5e9").Alpha(0.16),
		Shadow: style.Hex("#0f172a").Alpha(0.10),
	}
}

// cardRadialAt 返回 CSS `radial-gradient(circle at fx fy, …)` 的圆心与半径：
// 圆心在盒内 (fx,fy) 比例处；circle 的默认尺寸 farthest-corner 取到四个角
// 里最远那个的距离。
func cardRadialAt(box ui.Rect, fx, fy float32) (cx, cy, r float32) {
	cx, cy = box.X+box.W*fx, box.Y+box.H*fy
	dx := max(cx-box.X, box.X+box.W-cx)
	dy := max(cy-box.Y, box.Y+box.H-cy)
	return cx, cy, float32(math.Sqrt(float64(dx*dx + dy*dy)))
}

// paintCardPressGlow 画按下态背景的两个径向高光（右下天蓝在下、左上白在上）。
func paintCardPressGlow(p *ui.Painter, box ui.Rect) {
	cx, cy, r := cardRadialAt(box, 0.86, 0.88)
	radialPaint(p, box, cardPressBottomRadial, cx, cy, r, 1)
	cx, cy, r = cardRadialAt(box, 0.18, 0.10)
	radialPaint(p, box, cardPressTopRadial, cx, cy, r, 1)
}

// cardSurface 在卡片背景之上、子元素之前画它的「背景图」层：按下态的两个
// 固定径向高光（原版 :active 的 background 前两层），外加指针跟随的光晕
// （原版 ::before，画在背景之上）。两者必须合成**一个** Draw ——
// Element.Draw 只存一个 paintFn，先后调两次会互相覆盖。
func cardSurface(box ui.Element, pressed *ui.Signal[bool], live bool, pos *pointerPos, px, py float32, glow *ui.Animated) {
	box.Draw(func(p *ui.Painter, r ui.Rect) {
		isPressed := pressed != nil && pressed.Peek()
		if isPressed {
			paintCardPressGlow(p, r)
		}
		g := glow.Peek()
		if g > 0 {
			x, y := px, py
			if live && pos != nil {
				x, y = pos.x.Peek(), pos.y.Peek()
			}
			paintCardGlowAlpha(p, r, x, y, g)
		}
	})
	// 指针移动与渐隐只重绘这张卡（Repaint），不重建整棵主窗。
	ui.Effect(func() {
		glow.Get()
		if pressed != nil {
			pressed.Get()
		}
		if live && pos != nil {
			pos.x.Get()
			pos.y.Get()
		}
		box.Repaint()
	})
}

// cardGlowLayer 是卡片光晕这一层的每帧接线：指针进入这张卡时从 0 渐显到
// cardGlowOpacity，离开后按原版 120ms 渐隐（圆心停在离开处，不再跟着指针走）。
//
// 只给「最后悬停的那一张」挂 Draw/动画通道：原版也只给 activeCard 设
// --hover-x/--hover-y，其余卡片上那层 ::before 的 opacity 恒为 0。
//
// **与 reduceMotion 的关系**（用户 2026-11-11 报「Windows 下卡片的鼠标跟随
// 高亮聚光效果丢失」）：原版 `pointerEffectsEnabled` 确实要求
// `(prefers-reduced-motion: no-preference)`，在 reduce 时 App.tsx 直接
// clearAll()。但那个开关在 Windows 上是「关闭动画效果」，用户只是想少点
// 动画，**不是**想把「鼠标下面那张卡亮起来」这个静态反馈也去掉 —— 关掉之后
// 卡片没有任何指针反馈，看起来像功能坏了。
//
// 所以这里只把「渐显 / 渐隐」的**时长**收到 0（当帧到位，符合「减少动态效果」
// 的本意），光晕本身照画。这比原版保守一点，但符合用户明确的诉求。
func (a *App) cardGlowLayer(box ui.Element, key string, hov *ui.Signal[bool], pressed *ui.Signal[bool], locked bool) {
	if locked && a.cardGlowKey != key {
		return
	}
	cpp := attachPointerPassive(box, "card:"+key)
	anim := cardGlowFadeAnim
	if reduceMotion() {
		anim = ui.Animation{}
	}
	k := elAnimKey{base: "card-glow", el: a.animKeyOf(box)}
	a.bridgeMu.Lock()
	if a.paintAnims == nil {
		a.paintAnims = map[elAnimKey]*ui.Animated{}
	}
	glowAnim := a.paintAnims[k]
	if glowAnim == nil {
		glowAnim = ui.NewAnimatedDetached(0, anim)
		a.paintAnims[k] = glowAnim
	}
	a.bridgeMu.Unlock()
	var lastX, lastY float32
	wantNow := float32(0)
	if hov != nil && hov.Peek() && !locked {
		wantNow = cardGlowOpacity
	}
	if over := cpp.over.Peek() && !locked; over {
		lastX, lastY = cpp.x.Peek(), cpp.y.Peek()
		a.cardGlowKey, a.cardGlowX, a.cardGlowY = key, lastX, lastY
	}
	if wantNow > 0 && glowAnim.Target() != wantNow {
		glowAnim.Jump(0)
		glowAnim.Animate(wantNow, anim)
	} else if wantNow == 0 && glowAnim.Target() != 0 {
		glowAnim.Animate(0, anim)
	}
	box.Draw(func(p *ui.Painter, r ui.Rect) {
		isPressed := pressed != nil && pressed.Peek() && !locked
		if isPressed {
			paintCardPressGlow(p, r)
		}
		g := glowAnim.Peek()
		if g > 0 {
			x, y := lastX, lastY
			if cpp.over.Peek() && !locked {
				x, y = cpp.x.Peek(), cpp.y.Peek()
				lastX, lastY = x, y
				a.cardGlowX, a.cardGlowY = x, y
			}
			paintCardGlowAlpha(p, r, x, y, g)
		}
	})
	ui.Effect(func() {
		glowAnim.Get()
		if pressed != nil {
			pressed.Get()
		}
		over := cpp.over.Get() && !locked
		if hov != nil {
			hov.Get()
		}
		if over {
			cpp.x.Get()
			cpp.y.Get()
		}
		box.Repaint()
	})
	update := func(_, _ bool) {
		if over := cpp.over.Peek() && !locked; over {
			lastX, lastY = cpp.x.Peek(), cpp.y.Peek()
			a.cardGlowKey, a.cardGlowX, a.cardGlowY = key, lastX, lastY
		}
		want := float32(0)
		if hov != nil && hov.Peek() && !locked {
			want = cardGlowOpacity
		}
		if want == glowAnim.Target() {
			return
		}
		if want > 0 {
			glowAnim.Jump(0)
			glowAnim.Animate(want, anim)
		} else {
			glowAnim.Animate(0, anim)
		}
	}
	if hov != nil {
		ui.Watch(func() bool { return hov.Get() && !locked }, update)
	}
	ui.Watch(func() bool { return cpp.over.Get() && !locked }, update)
}
