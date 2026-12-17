package view

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/vst93/bili-fm/app/internal/imagecache"
)

// 抽屉（原版是 HeroUI 的 Drawer，样式在 globals.css 里被整体覆写）：
//
//	覆盖层  div:has(> [data-slot="wrapper"]) > div:first-child
//	        rgba(15, 23, 42, 0.28)，不模糊
//	面板    [data-slot="wrapper"] > section
//	        底部对齐、上圆角 18、上边框 1px --glass-border、
//	        max-height min(92vh, 100vh - 54px)、投影 0 -16px 50px
//	头部    section > header
//	        高 48、右侧留 44 给绝对定位的关闭键、下边框 1px rgba(100,116,139,0.14)
//
// drawerIn 是抽屉上滑入场 / 遮罩淡入的时长。
const drawerIn = 220 * time.Millisecond

// drawerBlurRadius 是抽屉面板的模糊半径。3.1.2 的原版值是 14px；后来
// 为了柔化背景提到 20px，在 macOS 触摸板快速滚动时每帧重算大半径模糊会
// 明显拖慢抽屉。这里回到 14px，优先保证滚动手感。
const drawerBlurRadius float32 = 14

// cardLiftAnim 是抽屉卡片悬停上浮 / 回落的动画：保留 3.1.2 的 ease 曲线，
// 但用户要求更干脆，时长收到 30ms。其他悬停行为（在播上浮、模糊、阴影）
// 不变。
var cardLiftAnim = ui.Animation{
	Duration: 30 * time.Millisecond,
	Ease:     ui.CubicBezier(0.25, 0.1, 0.25, 1),
}

// cardSettleAnim 是进入滚动时把最后悬停那张卡的上浮/悬停底色收回常态的
// 过渡。它比悬停的 30ms 慢，和光晕的 120ms 渐隐同一节奏：滚动第一帧不再
// 把悬停态硬切掉，用户看到的是卡片平滑落回去，而不是「一顿」。
var cardSettleAnim = ui.Animation{
	Duration: 120 * time.Millisecond,
	Ease:     ui.CubicBezier(0.25, 0.1, 0.25, 1),
}

// 抽屉列表里几处悬停 / 当前态的色值过渡，逐条取自原版 globals.css：
//
//	评论行 .py-2.px-8.border-b     transition: background-color/border-color
//	                                /box-shadow 140ms ease
//	弹幕小胶囊 .danmaku-message-row 同上 140ms ease
//	弹幕时间标签 .danmaku-time-label background-color/color/box-shadow 140ms ease
//	弹幕分组行 .danmaku-time-group   border-color 150ms ease
//
// 此前这些状态都是瞬时切换（悬停时整行 / 整颗胶囊「啪」地换色）。mygo 的
// 阴影没有逐通道动画通道，box-shadow 仍随底色当帧切换；这里只补色值。
var (
	drawerFadeAnim = ui.Animation{
		Duration: 140 * time.Millisecond,
		Ease:     ui.CubicBezier(0.25, 0.1, 0.25, 1),
	}
	danmakuBorderAnim = ui.Animation{
		Duration: 150 * time.Millisecond,
		Ease:     ui.CubicBezier(0.25, 0.1, 0.25, 1),
	}
)

// drawerFadeColor 把一处色值交给动画层做过渡。拆成 var 便于测试换桩做反证：
// AnimateColor 在目标变化的那一帧返回**上一帧的颜色**（曲线 t=0），直接铺
// 目标色会瞬时跳变。key 在同一元素内须唯一。
//
// 桌面要求减少动态效果时，原版对评论行 / 弹幕胶囊 / 时间标签 / 分组行写了
// `transition: none`（globals.css 的 prefers-reduced-motion 块），所以这里
// 直接铺目标色（当帧到位）。
var drawerFadeColor = func(b ui.Element, key string, target style.Color, a ui.Animation) style.Color {
	if reduceMotion() {
		return target
	}
	// TODO(mygo 1.0): animations keyed on an element are gone: ui.AnimateColorTo(func() style.Color { … }, a) or ui.NewAnimatedColor, made once (see docs/ui/migration.md#animation)
	return animColorValue(key, target, a)
}

// drawerFadeColorLive 是 drawerFadeColor 的 paint-only 版本：返回 func() style.Color
// 交给颜色属性，过渡期间只重绘不重建整窗。
var drawerFadeColorLive = func(b ui.Element, key string, target style.Color, a ui.Animation) func() style.Color {
	if reduceMotion() {
		return func() style.Color { return target }
	}
	v := app10().elAnimColorLive(b, key, "", target, a)
	return func() style.Color { return v.Get() }
}

// drawerSnap 是抽屉下滑手势的落点（ui.Draggable 的 Snap）：松手时位置在上半
// 就弹回原位（{}），被甩过中点就落到最底（{Y: h}）等着关闭。用
// ui.Nearest 而不是自己判阈值：它拿的是**带速度投影**后的位置，
// 所以快速下甩即使没拖过中点也能甩下去（原版抽屉没有这个手势，
// 这是原生版补齐的「下滑关闭」）。
func drawerSnap(h float32) func(ui.Point) ui.Point {
	return ui.Nearest(ui.Point{}, ui.Point{Y: h})
}

// drawerDismissed 报告下滑的抽屉是否该关：已经被甩到底（offset 到了 h）
// 且**停稳了**。动画途中不能关，否则抽屉会瞬间消失而不是滑下去；
// 高度退化（窗口比播放栏还矮）时也不关，否则抽屉根本打不开。
func drawerDismissed(offsetY, h float32, transitioning bool) bool {
	return h > 0 && !transitioning && offsetY >= h
}

// drawerFade 是遮罩随下滑的透明度系数：贴底时 1，拖到底时 0。
func drawerFade(offsetY, h float32) float32 {
	if h <= 0 {
		return 1
	}
	return float32(1 - clampF(float64(offsetY), 0, float64(h))/float64(h))
}

// drawerEnterStep 决定抽屉这一帧是不是「入场帧」，并返回要记下的 key 与
// 时间戳（供下一帧算动画进度）。
//
// 难点在**同一帧里的多次 build pass**：点击打开抽屉的那一帧，`Clicked()`
// 会当场置 `rt.consumed`，框架会把整个视图重建第二趟（input.go:895）。
// 第一趟记下入场时间戳，第二趟若按「已经不是新抽屉」处理就会把时间戳清掉，
// 入场动画从中间起跳。`now` 在整帧内不变（context.go 的 c.now 每帧设一次），
// 所以用「与入场时间戳相同」识别同帧后续 pass，保持起始时间不变。
func drawerEnterStep(drawer, openKey string, enterAt, now time.Time) (entering bool, nextKey string, nextAt time.Time) {
	switch {
	case drawer != openKey:
		// 换抽屉 / 首次打开 / 关掉后重开：进入入场。
		return true, drawer, now
	case enterAt.Equal(now):
		// 同一帧的又一次 build pass：仍是入场帧，别把起始时间覆盖掉。
		return true, openKey, enterAt
	}
	return false, openKey, enterAt
}

// drawerExitDone 报告退场是否该收尾：至少隔了一帧（`exitAt` 那一刻设的
// 起始位移已经被显示过，否则同一帧就收尾会让面板没动过），且动画已经走完。
func drawerExitDone(exitAt, now time.Time, moving bool) bool {
	return !exitAt.Equal(now) && !moving
}

// drawerAnimOffset 给出「用布局位移做动画」时面板这一帧的 Y 偏移（DIP，
// 向下为正，0=贴底就位）。
//
// 为什么用布局位移（`Bottom`）而不是 `AnimatePose` 的 transform：mygo 的
// 软件渲染器对任何 `Transform.Set` 的 op 一律走逐像素的 `transformed` 慢路径
// （internal/raster/raster.go:210 的 dispatch：`if op.Transform.Set { r.transformed(op,
// nil, nil) } else { r.fill(op) }`），而抽屉面板连同它的卡片/文字整棵子树都会
// 被 pose 打上 transform，于是整窗重绘变成「逐像素 + archExp/SDRoundRect」。
// 无头实测（1400×900@2x、120 张卡、受控时钟走生产 surfaceFrame，拆 build/layout/
// paint/present）：退场 16 帧 present avg 3877ms（worst 4208ms）；改成纯布局位移
// （transform 保持 identity，走扫描线快路径）后 avg 55–86ms（worst 80–140ms），
// 约 70×。入场也从 avg 599ms 降到 68ms。代价是每帧多一次 build
// （实测 build 0.3ms + layout 0.5–1.5ms，随载荷），远小于省下的绘制。
//
// moving 为假时面板停在终点（入场=0 贴底、退场=h 窗口外）；closing 时从 0
// 滑到 h，入场时从 h 升到 0；未走完时第二个返回值为真，调用方要
// `Context.AnimationFrame()` 请下一帧。返回值向下为正（叠在面板的
// `Bottom(-offset)` 上：正 offset 把面板推离窗口底边、向下移出）。
func drawerAnimOffset(moving, closing bool, start, now time.Time, h float32) (offset float32, animating bool) {
	target, from := float32(0), h // 入场：从窗口下方 h 升到贴底 0
	if closing {
		target, from = h, 0 // 退场：从贴底 0 降到窗口下方 h
	}
	if !moving || start.IsZero() {
		return target, false
	}
	t := float32(0)
	if d := now.Sub(start); d > 0 {
		t = float32(d) / float32(drawerIn)
	}
	if t >= 1 {
		return target, false
	}
	// easeOutCubic：与原版 HeroUI 抽屉的 ease-out 接近。
	e := 1 - (1-t)*(1-t)*(1-t)
	return from + (target-from)*e, true
}

// 同一时刻只有一个抽屉打开（App.Drawer）。
func (a *App) drawer() {
	// 关抽屉时 a.Drawer 被清空，但面板不能瞬间消失：先进入退场（用最后显示
	// 的 key 继续渲染，面板下滑 + 遮罩淡出），停稳后再真正移出视图。
	c := ui.Current()
	if a.Drawer == "" {
		if a.drawerShown == "" {
			a.drawerOpenKey = ""
			a.drawerClosing = false
			return
		}
		if !a.drawerClosing {
			a.drawerClosing, a.drawerExitAt = true, c.Now()
			// 退场一开始就把「已起步的抽屉」清掉：否则同一抽屉关掉后马上重开会被
			// drawerEnterStep 当成「不是新抽屉」而丢掉入场动画。退场进度由
			// drawerExitAt 独立计时（见 drawerAnimOffset），不依赖 pose 状态。
			a.drawerOpenKey = ""
			// 关抽屉只清滚动锚点，不重置跟随开关：用户手动关掉跟随/手动
			// 滚动后，偏好要跨抽屉保留（见 App.PersistFollow）。
			if a.drawerShown == DrawerDanmaku {
				a.danmakuScrollIdx = -1
				a.danmakuScrollPending = false
				a.danmakuVisibleFirst, a.danmakuVisibleLast = -1, -1
				a.danmakuListReady = false
			}
		} else if drawerExitDone(a.drawerExitAt, c.Now(), c.Now().Sub(a.drawerExitAt) < drawerIn) {
			// 退场动画走完：面板已经滑到窗口外，这一帧起真正移出视图。放在构建
			// 之前，省掉最后一帧的整窗重绘。
			a.drawerShown, a.drawerClosing = "", false
			a.drawerOpenKey = ""
			if a.drawerExitTimer != nil {
				a.drawerExitTimer()
				a.drawerExitTimer = nil
			}
			if a.drawerOffset == nil {
				a.drawerOffset = ui.NewSignal(ui.Point{})
			}
			a.drawerOffset.Set(ui.Point{})
			return
		}
	} else {
		a.drawerShown, a.drawerClosing = a.Drawer, false
	}
	// 渲染用的 key：退场时用最后显示的那个。
	key := pick(a.Drawer == "", a.drawerShown, a.Drawer)

	// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
	winH := c.Size().Get().Height
	// min(92vh, 100vh - 54px)：54 是播放栏高度，抽屉不盖住它。
	h := min(winH*0.92, winH-54)

	// 入场：换抽屉 / 重新打开时记下起始时间，面板从窗口下方（偏移 h）往上滑。
	// 退场时不参与（key 用 drawerShown）。
	if !a.drawerClosing {
		if a.Drawer != a.drawerOpenKey {
			if a.drawerOffset == nil {
				a.drawerOffset = ui.NewSignal(ui.Point{})
			}
			a.drawerOffset.Set(ui.Point{})
		}
		_, a.drawerOpenKey, a.drawerEnterAt =
			drawerEnterStep(a.Drawer, a.drawerOpenKey, a.drawerEnterAt, c.Now())
	}
	// 动画进度用「布局位移」算，不用 transform（见 drawerAnimOffset）：入场从
	// h 升到 0、退场从 0 降到 h；未走完就请下一帧（AnimationFrame 会整视图重建，
	// 这正是重算布局位置所需的）。
	startAt := a.drawerEnterAt
	if a.drawerClosing {
		startAt = a.drawerExitAt
	}
	if a.drawerSlide == nil {
		a.drawerSlide = ui.NewAnimatedDetached(0, ui.Smooth)
	}
	moving := !startAt.IsZero() && c.Now().Sub(startAt) < drawerIn
	// 入退场位移：持久动画值按时间戳起跳（easeOutCubic = ui.EaseOut），
	// 面板 Bottom 与遮罩不透明度用 style.Dynamic 跟随它和拖拽信号，
	// 220ms 过渡期间只布局/重绘，不再逐帧重建整窗。
	if a.drawerAnim == nil {
		a.drawerAnim = ui.NewAnimatedDetached(0, ui.Animation{})
	}
	if a.drawerAnimStart != startAt || a.drawerAnimClosing != a.drawerClosing || a.drawerAnimH != h {
		a.drawerAnimStart, a.drawerAnimClosing, a.drawerAnimH = startAt, a.drawerClosing, h
		cur, _ := drawerAnimOffset(moving, a.drawerClosing, startAt, c.Now(), h)
		target := float32(0)
		if a.drawerClosing {
			target = h
		}
		if moving {
			remaining := startAt.Add(drawerIn).Sub(c.Now())
			if remaining <= 0 {
				a.drawerAnim.Jump(target)
			} else {
				a.drawerAnim.Jump(cur)
				a.drawerAnim.Animate(target, ui.Animation{Duration: remaining, Ease: ui.EaseOut})
			}
		} else {
			a.drawerAnim.Jump(target)
		}
		if a.drawerClosing && a.drawerExitTimer == nil {
			a.drawerExitTimer = c.After(drawerIn+time.Millisecond, func() { a.Update(func() {}) })
		}
	}
	if !a.drawerClosing && a.drawerExitTimer != nil {
		a.drawerExitTimer()
		a.drawerExitTimer = nil
	}
	offset, _ := drawerAnimOffset(moving, a.drawerClosing, startAt, c.Now(), h)
	_ = offset
	overlay := ui.Box().Style(style.Position(style.Absolute), style.Width(style.Fill), style.Height(style.Fill))
	// 遮罩跟着面板位置直接改不透明度：贴底 12%、滑到底 0%。
	overlay.Style(style.Dynamic(func() style.Attr {
		off := a.drawerAnim.Get()
		if a.drawerOffset != nil {
			off += a.drawerOffset.Get().Y
		}
		return style.Background(style.Hex("#0f172a").Alpha(0.12 * drawerFade(off, h)))
	}))
	overlay.Children(func() {
		// One shared blur sits behind the entire drawer. A thin tinted veil,
		// directional sheen and rim provide depth without stacking opaque fills.
		// Cards keep plain fills so scrolling does not add more backdrop passes.
		//
		// 位移走 Bottom（布局）而不是 AnimatePose 的 transform：软件渲染器对带
		// transform 的 op 一律逐像素重绘，整棵抽屉子树（面板 + 卡片 + 文字）都会
		// 中招（见 drawerAnimOffset 的实测）。每帧重建 ≈0.5ms，远小于省下的绘制。
		// 面板的边：原版 `[data-slot="wrapper"] > section` 只有 **border-top**
		// （1px var(--glass-border)），左右 / 下那圈 1px 亮边来自 `::after` 的
		// --liquid-rim 聚光描边（inset:0 / padding 1px / mask exclude，**不占布局**）。
		// 此前原生版用 `Border(1, GlassBorder)` 画满四边：那 1px 是**布局边框**
		// （Border 会占掉元素内部 1px），左右各吃掉 1px ⇒ 抽屉正文比原版窄 2px
		// （既有的残留差异）。改成「上边 1px 布局边 + 全圈 1px 不占布局的聚光
		// 描边」（paintPlayerRim 画的就是 --liquid-rim；面板面积大，走其中的
		// 定向光带分支），正文宽度与原版逐值对齐。
		// TODO(mygo 1.0): .Bottom(-offset) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Bottom(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Height(h) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .BorderColor(a.Theme.GlassBorder) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .InsetShadow(a.Theme.Highlight) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Shadow(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		panel := ui.Column().Style(style.Position(style.Absolute), style.Left(0), style.Right(0), style.Height(h), style.Overflow(style.Clip), style.BorderColor(a.Theme.GlassBorder), style.Shadow(style.BoxShadow{X:

		// `::after`：整圈 1px 聚光描边（原版 inset:0 + padding 1px + mask
		// exclude，不占布局）。::after 没有 opacity 覆写 ⇒ 整圈 1；面板面积大，
		// 走 paintPlayerRim 的定向光带分支。

		0, Y: 1, Blur: 1, Spread: 0, Color: a.Theme.Highlight, Inset: true}, style.BoxShadow{X: 0, Y: -16, Blur: 50, Spread: 0, Color: shadowInk.Alpha(0.08)}), style.BorderWidth(1, 0, 0, 0), style.Radius(18, 18, 0, 0)).Label("内容抽屉").
			Material(cssGlassLayer(drawerBlurRadius, a.Theme.panelFill(), a.Theme.glassSheen(), a.Theme.glassSheenFade())).
			Draw(func(p *ui.Painter, r ui.Rect) {
				paintPlayerRim(p, r, 18, 0.65)
			})

		// v0.4.5 的 Draggable：按住面板空白处（表头、边距——正文的滚动区是
		// 更内层的交互元素，不会抢走手势）往下拖，松手弹回或被甩到底关闭。
		// 偏移叠在布局位移之上。
		// Rigid：向上拖到 0 就停住，不能再被橡胶带拉出负偏移（用户报
		// 「表头可以按住往上拖」）。向下仍然可拖到 h 关闭；Bounds 的
		// 0..h 与原版「只往下滑」一致。
		// 拖拽自己做而不用 ui.Draggable：视图每帧重建，Draggable 的手势状态挂在
		// 元素上，重建后手势就断了（按下与第一次移动之间就换了一棵树）。
		// 面板带 Key：按压按 Key 跨重建收养（fork 的 pressOrphanKey），移动事件
		// 会继续送到新元素上的同一个 handler。
		panel.Style(style.Dynamic(func() style.Attr {
			off := a.drawerAnim.Get()
			if a.drawerOffset != nil {
				off += a.drawerOffset.Get().Y
			}
			return style.Bottom(-off)
		}))
		a.drawerDragPanel(panel, h)
		// 正文按 key 渲染（退场时 a.Drawer 已空，临时摆回最后显示的 key）。
		real := a.Drawer
		a.Drawer = key
		panel.Children(func() {
			a.drawerHeader()
			a.drawerBody()
		})
		// 只有渲染期间没人动过 a.Drawer 时才把临时的 key 摆回原值。
		// 若表头 / 正文的动作改了它（最典型的是点关闭键 a.Drawer = ""，
		// 或点条目跳到别的抽屉），那正是用户的意图——此前无条件
		// `a.Drawer = real` 会把它改回去，关闭键因此点了没反应。
		if a.Drawer == key {
			a.Drawer = real
		}
		// DragOffset 是本帧面板实际显示的偏移（跟手 / 回弹途中都算），
		// 叠在布局位移之上，用它让遮罩跟着下滑变淡。
		// TODO(mygo 1.0): DragOffset is gone: .Draggable(offset, options) writes the offset, a *ui.Signal[ui.Point]
		// drawerOffset 由 openDrawer 建立；直接摆状态跑抽屉（测试）时可能还
		// 没有它。
		var dragOff float32
		if a.drawerSlideBusy && a.drawerSlide != nil {
			dragOff = a.drawerSlide.Peek()
		} else if a.drawerOffset != nil {
			dragOff = a.drawerOffset.Peek().Y
		}
		// TODO(mygo 1.0): .Transitioning() returns a ui.Reader[bool] in 1.0: read it with Get in a binding
		trans := panel.Transitioning()
		// 不在任何过渡里的元素（例如手动摆好状态、直接跑抽屉的测试）拿到的
		// reader 是 nil：当作没有过渡。
		transitioning := trans != nil && trans.Get()
		if !a.drawerClosing && !a.drawerSlideBusy && drawerDismissed(dragOff, h, transitioning) {
			// 拖拽已经把它滑出去了，下一帧走退场收尾（offset 保持，别弹回）。
			a.closeDrawer()
		}
	})
	if a.drawerSlideBusy && a.drawerSlide != nil && a.drawerSlide.Settled() {
		a.drawerSlideBusy = false
		slideY := a.drawerSlide.Peek()
		if a.drawerOffset != nil {
			a.drawerOffset.Set(ui.Point{X: 0, Y: slideY})
		}
		if slideY >= h-0.5 && !a.drawerClosing {
			a.closeDrawer()
		}
	}
	// 松手后的弹簧把位置镜像回 drawerOffset（面板/遮罩都绑它）：Effect 跟着
	// drawerSlide 信号逐帧写回，落定后清 busy 并在需要时走退场——全程不重建
	// 整窗，也不依赖下一帧重建才收尾。
	ui.Effect(func() {
		y := a.drawerSlide.Get()
		if !a.drawerSlideBusy {
			return
		}
		if a.drawerOffset == nil {
			a.drawerOffset = ui.NewSignal(ui.Point{})
		}
		a.drawerOffset.Set(ui.Point{X: 0, Y: y})
		if a.drawerSlide.Settled() {
			a.drawerSlideBusy = false
			if y >= h-0.5 && !a.drawerClosing {
				a.closeDrawer()
			}
			a.Update(func() {})
		}
	})
	// 点覆盖层空白处关闭（面板在它上面，点面板不会关）。退场中不再响应。
	if !a.drawerClosing {
		overlay.OnClick(func() { a.closeDrawer() })
	}
}

// drawerHeaderFillAlpha gives the header a subtle separation above the shared glass.
const drawerHeaderFillAlpha = 0.20

// drawerHeader 是抽屉头部（`[data-slot="wrapper"] > section > header`）：
// 高 48、右侧留 44 给绝对定位的关闭键、下边框 1px rgba(100,116,139,0.14)。
// 表头里放：抽屉自己的 tab（或标题）+ 刷新键。
// drawerDragPanel 给抽屉面板挂头部拖拽：向下拖到一定比例松手关闭，向上
// 被 Rigid 钳在 0（用户确认「向下拖动关闭倒是还可以」）。
func (a *App) drawerDragPanel(panel ui.Element, h float32) {
	panel.Key("drawer-panel")
	panel.OnPointer(func(ev ui.PointerEvent) {
		now := ui.Current().Now()
		switch ev.Kind {
		case ui.PointerPress:
			if a.drawerSlideBusy && a.drawerSlide != nil {
				y := a.drawerSlide.Peek()
				a.drawerSlide.Stop()
				a.drawerSlideBusy = false
				if a.drawerOffset != nil {
					a.drawerOffset.Set(ui.Point{X: 0, Y: y})
				}
			}
			a.drawerDragFrom = ev.Window.Y
			if a.drawerOffset != nil {
				a.drawerDragBase = a.drawerOffset.Peek().Y
			} else {
				a.drawerDragBase = 0
			}
			a.drawerDragLastY, a.drawerDragLastAt = ev.Window.Y, now
			a.drawerDragVel = 0
			a.drawerDragging = true
		case ui.PointerMove:
			if !a.drawerDragging || ev.Button != 0 {
				return
			}
			y := a.drawerDragBase + (ev.Window.Y - a.drawerDragFrom)
			y = min(max(y, 0), h)
			if dt := now.Sub(a.drawerDragLastAt).Seconds(); dt > 0 {
				a.drawerDragVel = (ev.Window.Y - a.drawerDragLastY) / float32(dt)
			}
			a.drawerDragLastY, a.drawerDragLastAt = ev.Window.Y, now
			if a.drawerOffset == nil {
				a.drawerOffset = ui.NewSignal(ui.Point{})
			}
			a.drawerOffset.Set(ui.Point{X: 0, Y: y})
		case ui.PointerRelease, ui.PointerCancel:
			if !a.drawerDragging {
				return
			}
			a.drawerDragging = false
			cur := a.drawerDragBase
			if a.drawerOffset != nil {
				cur = a.drawerOffset.Peek().Y
			}
			// 与 main 的 ui.Draggable{Snap: drawerSnap(h)} 同一条：松手位置按
			// 甩出的速度投影后再取最近落点（0 弹回 / h 甩下去），走 Smooth 弹簧。
			// 与 ui.Draggable 同一条速度判定：松手前静止超过 50ms 视为没甩；
			// 甩出速度封顶 8000 DIP/s。
			vel := a.drawerDragVel
			if now.Sub(a.drawerDragLastAt) > 50*time.Millisecond {
				vel = 0
			}
			if vel > 8000 {
				vel = 8000
			} else if vel < -8000 {
				vel = -8000
			}
			target := a.drawerDragBase
			if ev.Kind == ui.PointerRelease {
				projected := ui.Project(cur, vel)
				target = drawerSnap(h)(ui.Point{X: 0, Y: projected}).Y
			}
			if a.drawerSlide != nil {
				a.drawerSlide.Stop()
				a.drawerSlide.Jump(cur)
				a.drawerSlide.Animate(target, ui.Animation{Spring: ui.SpringOptions{
					Duration: 500 * time.Millisecond,
					Velocity: vel,
				}})
				a.drawerSlideBusy = true
			} else {
				if a.drawerOffset == nil {
					a.drawerOffset = ui.NewSignal(ui.Point{})
				}
				a.drawerOffset.Set(ui.Point{X: 0, Y: target})
				if target >= h-0.5 && !a.drawerClosing {
					a.closeDrawer()
				}
			}
		}
	})
}

func (a *App) drawerHeader() {
	t := a.Theme
	// HeroUI 的 DrawerHeader/DrawerBody 都是 px-6（24），所以表头左边距
	// 与正文一致；右侧 44 给绝对定位的关闭键让位。
	//
	// A light veil keeps the header in the same translucent pane as its content.
	// TODO(mygo 1.0): .Background(t.glassVeil(style.Hex("#ffffff").Alpha(drawerHeaderFillAlpha), "#1c2c42", .24)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Style(style.Width(style.Fill), style.Height(48), style.NoShrink(true), style.Padding(0, 44, 0, 24), style.Gap(8), style.Align(style.Center), style.Background(t.glassVeil(style.Hex("#ffffff").Alpha(drawerHeaderFillAlpha), "#1c2c42", .24))).
		Children(func() {
			a.drawerTabs()
			// 原版 drawer header 默认类是 flex + px-6 py-4（无 justify / 无弹性占位），
			// 组件又不加 spacer，所以表头内容全部靠左排（刷新键紧跟在 tab 后面，
			// 不是被推到右边）。收藏抽屉例外：横向滚动的收藏夹 tab 自己 flex:1，
			// 把右侧的滚动键与刷新键顶到右边。
			if a.refreshable() {
				// 原版刷新键：20px #333（弹幕抽屉是 18px，见下）。
				refreshSize := float32(20)
				if a.Drawer == DrawerDanmaku {
					refreshSize = 18
				}
				// 刷新键的形态按抽屉分流（原版两种不同的按钮实现，见
				// refreshKeyStateFor）：历史抽屉「图标自转」、弹幕/评论抽屉
				// 「Spinner 替掉图标」，两者的加载期都必须禁用。
				histLoading := a.Drawer == "history" && a.list().Loading
				extraLoading := a.ExtrasLoading
				if a.DanmakuTab == TabSubtitle {
					extraLoading = extraLoading || a.SubtitlesLoading
				}
				st := refreshKeyStateFor(a.Drawer, a.HistTab,
					histLoading, a.DanmakuLoading || extraLoading, a.RepliesLoading)
				a.headerButtonOff("drawer-refresh", st.Label, iconRefresh, refreshSize, style.Hex("#333333"), st.Spin, st.Spinner, func() {
					if a.Act.Reload != nil {
						a.Act.Reload()
					}
				})
			}
			// 原版历史抽屉的顺序是「tab」「刷新」「隐身」，隐身开关在刷新键右边。
			if a.Drawer == "history" && a.HistTab == HistHistory {
				a.incognitoSwitch()
			}
		})
	// 分割线：灰蓝暗线 + 下方 1px 白高光，模拟玻璃截面（原版 header 的
	// border-bottom + box-shadow 两层）。
	ui.Box().Style(style.Width(style.Fill), style.Height(2), style.NoShrink(true)).Children(func() {
		// TODO(mygo 1.0): .Background(style.Hex("#64748b").Alpha(0.14)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(style.Width(style.Fill), style.Height(1), style.NoShrink(true), style.Background(style.Hex("#64748b").Alpha(0.14)))
		// TODO(mygo 1.0): .Background(pick(t.Mode == "dark", t.Highlight, style.Hex("#ffffff").Alpha(0.40))) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(style.Width(style.Fill), style.Height(1), style.NoShrink(true), style.Background(pick(t.Mode == "dark", t.Highlight, style.Hex("#ffffff").Alpha(0.40))))
	})

	// 关闭键浮在右上角（原版是绝对定位的 close 按钮）。圆角是 HeroUI 按钮默认的
	// md（8），不是工具键的 6；材质与并排的动作键同一套（headerAction）。
	ui.Box().Style(style.Position(style.Absolute), style.Right(10), style.Top(8)).Children(func() {
		b := ui.ButtonBase().Key("drawer-close").Style(style.Width(32), style.Height(32), style.Radius(8), style.Align(style.Center), style.Justify(style.Center)).
			Label("关闭").Tooltip("关闭")
		t.headerAction(b, false, 8)
		b.Children(func() {
			// TODO(mygo 1.0): .TextColor(t.Muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Icon(iconClose).Style(style.Width(14), style.Height(14), style.TextColor(t.Muted))
		})
		b.OnClick(func() {
			a.closeDrawer()
		})
	})
}

// searchDrawerTitle 是搜索抽屉表头的标题：关键词不为空时带上它（长词截断），
// 否则退回「搜索」。
func searchDrawerTitle(query string) string {
	q := strings.TrimSpace(query)
	if q == "" {
		return "搜索"
	}
	const maxRunes = 10
	r := []rune(q)
	if len(r) > maxRunes {
		q = string(r[:maxRunes]) + "…"
	}
	return "搜索「" + q + "」"
}

// drawerTabs 画抽屉表头左边的部分：列表抽屉是 tab，其余是一个标题。
func (a *App) drawerTabs() {
	// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	switch a.Drawer {
	case DrawerSearch:
		// 原版 searchList 表头：「搜索」标题 + 排序 tab。
		// 抽屉会盖住主窗的搜索药丸，标题里带上关键词：翻结果时不用关抽屉
		// 也知道自己在看哪次搜索（浮窗里尤其重要）。
		// TODO(mygo 1.0): .TextColor(a.Theme.text(style.Hex("#334155"))) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(searchDrawerTitle(a.Query)).Style(style.FontSize(14), style.FontWeight(600), style.SingleLine(true), style.TextColor(a.Theme.text(style.Hex("#334155"))), style.NoShrink(true), style.MaxWidth(220))
		a.tabs("sort", []tabItem{
			{Key: SortTotal, Label: "综合"},
			{Key: SortClick, Label: "最多播放"},
			{Key: SortUpdate, Label: "最新发布"},
		}, a.SortOrder, func(k string) {
			a.SortOrder = k
			a.reload()
		})
	case "popular":
		a.tabs("rec", []tabItem{
			{Key: RecHot, Label: "热门"},
			{Key: RecRecommend, Label: "推荐"},
		}, a.RecTab, func(k string) {
			a.RecTab = k
			a.reload()
		})
	case "history":
		a.tabs("hist", []tabItem{
			{Key: HistHistory, Label: "观看历史"},
			{Key: HistWatchLater, Label: "稍后再看"},
		}, a.HistTab, func(k string) {
			a.HistTab = k
			a.reload()
		})
		// 隐身开关（只在「观看历史」页）由 drawerHeader 在刷新键右边渲染，
		// 顺序与原版一致（tab → 刷新 → 隐身）。
	case "favorite":
		// 原版 collectList 表头文案「收藏列表」（14/600 #334155，字重由 header 的
		// 全局规则统一给出）。
		// TODO(mygo 1.0): .TextColor(a.Theme.text(style.Hex("#334155"))) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text("收藏列表").Style(style.FontSize(14), style.FontWeight(600), style.SingleLine(true), style.TextColor(a.Theme.text(style.Hex("#334155"))), style.NoShrink(true))
		// 原版表头**不判空**：收藏夹还没回来（或一个都没有）时照样画左右滚动键
		// 与（空的）胶囊容器，空态只出现在正文里（.history-empty-tip）。之前这里
		// 直接换成一行「暂无收藏内容」，既和正文的空态重复，也把两个滚动键藏掉了。
		a.collectScrollBtn("collect-left", "向左滚动", -200)
		ui.ScrollView().Style(style.Direction(style.Horizontal), style.Overflow(style.ScrollX), style.Grow(1), style.MinWidth(0), style.Height(32)).
			Key("scroll:collect").TrackScroll(a.CollectScroll).Children(func() {
			// 收藏夹胶囊一排也是 HeroUI 的 <Tabs aria-label="收藏夹切换">：
			// 整排是 role=tablist + FocusGroup，每颗胶囊是 role=tab + aria-selected。
			ui.Row().Style(style.Gap(6), style.Align(style.Center)).
				Role(ui.RoleTabList).FocusGroup(ui.Horizontal).Label("收藏夹切换").
				Children(func() {
					var els []ui.Element
					for _, f := range a.Folders {
						els = append(els, a.folderTab(f))
					}
					tabArrowSelect(els, func(i int) { a.selectFolderByIndex(i) })
				})
		})
		a.collectScrollBtn("collect-right", "向右滚动", 200)
	case "feed":
		// TODO(mygo 1.0): .TextColor(a.Theme.text(style.Hex("#334155"))) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text("动态列表").Style(style.FontSize(14), style.FontWeight(600), style.SingleLine(true), style.TextColor(a.Theme.text(style.Hex("#334155"))), style.NoShrink(true))
	case DrawerUp:
		a.upHeader()
	case DrawerParts:
		// 用户 issue #37 ①：从列表抽屉点进来的选集，表头最前面放一个返回键
		//（回到上一层列表，并保留它离开时的滚动位置）。
		if a.DrawerBack != "" {
			a.headerButton("parts-back", "返回上一层列表", iconLeft, 18, style.Hex("#888888"), func() {
				a.backToDrawer()
			})
		}
		a.partsHeader()
	case DrawerDanmaku:
		a.danmakuTabs()
	case DrawerPlaylist:
		a.playlistTabs()
	case DrawerSeries:
		// TODO(mygo 1.0): .TextColor(a.Theme.text(style.Hex("#334155"))) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(a.seriesLabel()).Style(style.FontSize(14), style.FontWeight(600), style.SingleLine(true), style.TextColor(a.Theme.text(style.Hex("#334155"))), style.NoShrink(true))
		// 旧版的「播放全部」：把整个合集当队列从第一条开始放。
		// 原版 seriesList 的按钮有二态：列表为空或正在拉取时禁用
		//（isDisabled / isLoading），拉取中画 Spinner 替代播放图标。
		spinner, enabled := seriesPlayAllSpec(a.SeriesPlayAllPending,
			len(a.ListFor(DrawerSeries).Cards) > 0)
		b := ui.ButtonBase().Key("series-play-all").Style(style.Height(32), style.Padding(0, 12), style.Radius(Radius), style.Align(style.Center), style.Justify(style.Center)).Label("播放全部")
		// 禁用键不挂 tooltip：0.11 的禁用元素收不到指针，1.0 里 tooltip 仍会弹，
		// 就成了「禁用键也有悬停反馈」（TestHeaderActionDisabledHasNoFeedback）。
		b.Disabled(!enabled)
		if enabled {
			b.Tooltip("播放合集中的全部视频")
		}
		{
			a.Theme.headerAction(b, false, Radius)
			b.Children(func() {
				ui.Row().Style(style.Gap(5), style.Align(style.Center)).Children(func() {
					if spinner {
						// 原版 isLoading 时 HeroUI 画 Spinner 替代 <Play />。
						// TODO(mygo 1.0): .TextColor(a.Theme.text(style.Hex("#2563eb"))) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Spinner().Style(style.Width(16), style.Height(16), style.TextColor(a.Theme.text(style.Hex("#2563eb"))))
					} else {
						// 原版 <Play fill="#666" size={16} theme="filled" />：灰色圆盘
						// + 挖白三角（逐色 Image）。
						// TODO(mygo 1.0): .TextColor(a.Theme.text(style.Hex("#666666"))) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Image(iconPlayFilled).Style(style.Width(16), style.Height(16), style.TextColor(a.Theme.text(style.Hex("#666666"))))
					}
					// TODO(mygo 1.0): .TextColor(a.Theme.text(style.Hex("#475569"))) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text("播放全部").Style(style.FontSize(12), style.TextColor(a.Theme.text(style.Hex("#475569"))))
				})
			})
			// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
			b.OnClick(func() {

				if enabled && a.Act.SeriesPlayAll != nil {
					a.Act.SeriesPlayAll()

				}

			})
		}
	default:
		// TODO(mygo 1.0): .TextColor(a.Theme.text(style.Hex("#334155"))) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(a.drawerTitle()).Style(style.FontSize(14), style.FontWeight(600), style.SingleLine(true), style.TextColor(a.Theme.text(style.Hex("#334155"))), style.NoShrink(true))
	}
}

// upHeader 是 UP 空间抽屉的表头（原版 upVideoList.tsx）：
// 「{名字}」的空间 + 关注 / 已关注 + 视频 / 合集 tab。
func (a *App) upHeader() {
	// 原版 upVideoList 表头：「name」的空间（14/600 #334155，见 header 全局规则）
	// + 粉丝数（12 default-500）+ 关注键（min-w 70、图标 14）。
	// TODO(mygo 1.0): .TextColor(a.Theme.text(style.Hex("#334155"))) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Textf("「%s」的空间", a.UpName).Style(style.FontSize(14), style.FontWeight(600), style.SingleLine(true), style.MaxWidth(200), style.TextColor(a.Theme.text(style.Hex("#334155"))), style.NoShrink(true))
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if a.UpFans > 0 {
		// TODO(mygo 1.0): .TextColor(a.Theme.text(style.Hex("#71717a"))) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text("粉丝 "+fanCount(a.UpFans)).Style(style.FontSize(12), style.SingleLine(true), style.TextColor(a.Theme.text(style.Hex("#71717a"))), style.NoShrink(true))
	}

	label, spinner := upFollowSpec(a.UpFollowPending, a.UpFollowed)
	b := ui.ButtonBase().Key("up-follow").Style(style.MinWidth(70), style.Height(32), style.Padding(0, 12), style.Radius(Radius), style.Align(style.Center), style.Justify(style.Center)).Label(label).Tooltip(label)
	// 原版关注键在「查关注状态 / 关注请求在途」时禁用（isCheckingFollow /
	// isFollowingLoading）：挡住连点，避免 follow 与 unfollow 各发一次。
	b.Disabled(a.UpFollowPending)
	a.Theme.headerAction(b, false, Radius)
	b.Children(func() {
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if spinner {
			// 原版 <Spinner size="sm" />：转圈替代图标 + 文案。
			// TODO(mygo 1.0): .TextColor(a.Theme.text(style.Hex("#2563eb"))) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Spinner().Style(style.Width(16), style.Height(16), style.TextColor(a.Theme.text(style.Hex("#2563eb"))))
			return
		}
		ui.Row().Style(style.Gap(4), style.Align(style.Center)).Children(func() {
			// 原版：关注态是 Close #666 + 默认字色；未关注是 Add + text-primary。
			// TODO(mygo 1.0): .TextColor(a.Theme.text(pick(a.UpFollowed, style.Hex("#666666"), style.Hex("#2563eb")))) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Icon(pick(a.UpFollowed, iconFollowed, iconFollow)).Style(style.Width(14), style.Height(14), style.TextColor(a.Theme.text(pick(a.UpFollowed, style.Hex("#666666"), style.Hex("#2563eb")))))
			// TODO(mygo 1.0): .TextColor(a.Theme.text(pick(a.UpFollowed, style.Hex("#3f3f46"), style.Hex("#2563eb")))) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(label).Style(style.FontSize(14), style.TextColor(a.Theme.text(pick(a.UpFollowed, style.Hex("#3f3f46"), style.Hex("#2563eb")))))
		})
	})
	// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
	b.OnClick(func() {

		if !a.UpFollowPending && a.Act.ToggleFollow != nil {
			a.Act.ToggleFollow()

		}

	})

	a.tabs("up", []tabItem{
		{Key: UpTabVideos, Label: "视频"},
		{Key: UpTabSeries, Label: "合集"},
	}, a.UpTab, func(k string) {
		a.UpTab = k
		a.reload()
	})
}

// upFollowSpec 给出 UP 空间表头关注键这一帧的文案与是否转圈。
//
// 原版 upVideoList 的按钮：
//
//	isCheckingFollow（关注状态还在查）→ Spinner，禁用
//	isFollowingLoading（关注 / 取关在途）→ isLoading，禁用
//	已关注                              → Close 图标 + 「已关注」
//	否则                                → Add 图标 + 「关注」
//
// pending 为真是前两种：转圈并禁用（文案保持「关注」，让 Find / tooltip 稳定）。
func upFollowSpec(pending, followed bool) (label string, spinner bool) {
	if pending {
		return "关注", true
	}
	return pick(followed, "已关注", "关注"), false
}

// ---------------------------------------------------------- 抽屉内的窄窗响应式
//
// 原版 globals.css 还有两条宽度媒体查询此前没接（上一轮补了主区的 ≤680）：
//
//	@media (max-width: 520px)  历史抽屉的隐身开关 min-width 92→66、文字标签隐藏
//	@media (max-width: 420px)  弹幕分组左列 64→54、gap 10→8、inline 内边距 12→10
//
// 两条断点都是**视口**宽度（媒体查询作用于窗口，不是抽屉面板），所以取
// c.Size() 的宽。抽成纯函数便于单测断点与取值。

const (
	// incognitoNarrowWidth / danmakuNarrowWidth 与 globals.css 的媒体查询阈值一致。
	incognitoNarrowWidth = 520
	danmakuNarrowWidth   = 420

	// danmakuLabelHeight 是 `.danmaku-time-label` 的高度：line-height:1 的
	// 13px 行盒 + 上下 padding 3px。mygo 的行高取字体度量的硬底（13px 字体
	// 的自然行盒约 20px），压不到 13，所以给标签显式 Height 固定胶囊高度；
	// 横向 padding 保留 5px，竖向 padding 去掉（否则文字会在 19px 盒里下坠）。
	danmakuLabelHeight = 19

	// danmakuTotalHeight / danmakuTotalShift 对应 `.danmaku-time-total` 的
	// `font-size:11px; line-height:1.2`（行盒 13.2px）。mygo 的行高硬底是
	// 11px 字体的自然行盒约 17px，压不到 13.2，所以固定元素盒高；原版行盒
	// 比自然行盒矮，字形在上下各溢出约 1.9px（负 half-leading），再把字形
	// 上移同样的量，让「N 条」的落点与原版一致。
	danmakuTotalHeight = 13.2
	danmakuTotalShift  = -1.9

	// danmakuRepeatCountHeight / danmakuRepeatCountShift 对应
	// `.danmaku-repeat-count` 的 `font-size:10px; height:18px; line-height:16px`。
	// 框架自然行盒约 15px（10×1.5），比原版 18px 矮 3px；显式 Height + Translate
	// 把 ×N 胶囊压回原版高度。
	danmakuRepeatCountHeight = 18.0
	danmakuRepeatCountShift  = 1.5
)

// windowWidth 是这一帧的窗口宽度（DIP）——抽屉里的媒体查询断点按视口宽度判定。
func windowWidth() float32 {
	c := ui.Current()
	// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
	w := c.Size().Get().Width
	return w
}

// danmakuGroupMaxHeight 是 `.danmaku-time-group` 的 `max-height: 80dvh`。
// viewportH 是窗口（视口）高度。
func danmakuGroupMaxHeight(viewportH float32) float32 {
	return max(0, 0.8*viewportH)
}

// danmakuMessageListMaxHeight 是 `.danmaku-message-list` 的
// `max-height: calc(80dvh - 20px)`：同一秒里弹幕很多时，消息列不跟着分组
// 无限长高，而是在分组内滚动（原版 overflow-y:auto）。
func danmakuMessageListMaxHeight(viewportH float32) float32 {
	return max(0, 0.8*viewportH-20)
}

// incognitoLayout 给出隐身开关这一帧的 min-width 与是否画「隐身」文字标签
// （原版 .history-incognito-switch / .history-incognito-label 的 ≤520 分支：
// min-width 收到 66，文字 display:none，只剩图标 + 轨道）。
func incognitoLayout(width float32) (minWidth float32, showLabel bool) {
	if width <= incognitoNarrowWidth {
		return 66, false
	}
	return 92, true
}

// danmakuRowLayout 是弹幕分组行（.danmaku-time-group）在某个窗口宽度下的
// 左列宽 / 元素间距 / 左右内边距取值。
type danmakuRowLayout struct {
	Col, Gap, PadInline float32
}

// danmakuRowLayoutFor 按窗口宽度给出弹幕分组行的布局：基线 grid-template-columns
// 64px / gap 10 / padding-inline 12；≤420 时 54 / 8 / 10。
func danmakuRowLayoutFor(width float32) danmakuRowLayout {
	if width <= danmakuNarrowWidth {
		return danmakuRowLayout{Col: 54, Gap: 8, PadInline: 10}
	}
	return danmakuRowLayout{Col: 64, Gap: 10, PadInline: 12}
}

// incognitoTip 是隐身开关的 tooltip（原版 historyList 的 Tooltip content）：
// 开着时提示关掉的后果，关着时提示打开的效果。
func incognitoTip(on bool) string {
	return pick(on,
		"关闭后恢复云端播放记录与进度同步",
		"开启后不读取或上报云端播放记录与进度")
}

// historyRefreshLabel 是历史抽屉刷新键的文案（原版按 tab 切换 aria-label）。
func historyRefreshLabel(tab string) string {
	if tab == HistWatchLater {
		return "刷新稍后再看"
	}
	return "刷新历史记录"
}

// incognitoInk 是隐身开关的墨色（图标 / 文字 / 轨道都用它）：开启时青
// #0e7490，关闭时 #64748b。原版 `.history-incognito-switch[data-active="true"]`
// 把图标与文字都改成青色。
func incognitoInk(on bool) style.Color {
	return pick(on, style.Hex("#0e7490"), style.Hex("#64748b"))
}

// incognitoTrack 画开关右端的小轨道（原版 .history-incognito-track /
// .history-incognito-thumb）：27×16（padding 2、圆角 999、内凹影）、
// 滑块 12，打开时右移 11。抽屉表头与设置菜单里那颗开关共用它。
func incognitoTrack(on bool) {
	// TODO(mygo 1.0): .InsetShadow(style.Hex("#0f172a").Alpha(0.10)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Shadow(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Background(pick(on, style.Hex("#0891b2"), style.Hex("#64748b").Alpha(0.32))) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Box().Style(style.Width(27), style.Height(16), style.NoShrink(true), style.Radius(RadiusPill), style.Padding(2), style.Shadow(style.BoxShadow{X: 0, Y: 1, Blur: 2, Spread: 0, Color: style.Hex("#0f172a").Alpha(0.10), Inset: true}), style.Background(pick(on, style.Hex("#0891b2"), style.Hex("#64748b").Alpha(0.32)))).
		Children(func() {
			ui.Box().Style(style.Width(12), style.Height(12), style.Radius(RadiusPill), style.Background(style.Hex("#ffffff")), style.Margin(0, 0, 0, pick(on, float32(11), float32(0))))
		})
}

// 32 高、图标 + 文字 + 一个小轨道。打开后不读也不写云端进度。
func (a *App) incognitoSwitch() {
	// 原版 .history-incognito-switch：min-width 92、高 32、gap 7、padding 0 8、
	// 圆角 8、1px 边 rgba(100,116,139,.2)、底 rgba(255,255,255,.34)，
	// 内高光 + 淡投影；开启时转青（#0e7490 / 底 rgba(207,250,254,.5)）。
	// ≤520 时原版把 min-width 收到 66 并隐藏文字标签（只剩图标 + 轨道）。
	minW, showLabel := incognitoLayout(windowWidth())
	// 原版这颗键是 `role="switch"` + `aria-checked={isIncognitoMode}`：读屏用户
	// 需要听到开关的「开/关」状态。mygo 对应 RoleSwitch + Checked(on)（两者都读
	// 同一个 a.Incognito，与图标 filled/outline、轨道色、底色同源）。
	// TODO(mygo 1.0): .MinWidth(minW) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.MinWidth(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	b := ui.ButtonBase().Key("incognito").Style(style.MinWidth(minW), style.Height(32), style.Padding(0, 8), style.Radius(Radius)).Role(ui.RoleSwitch).Label("隐身").Tooltip(incognitoTip(a.Incognito)).
		Checked(a.Incognito)
	// 与表头其它动作键同一套材质与按压 / 焦点环。开启态**不**铺选中底色
	//（用户 2026-10-18 晚间 ②：那块青色底太突兀）—— 状态只由图标墨色
	//（incognitoInk）与图标 filled 表达，三个入口（标题栏 / 设置菜单 / 这里）
	// 同一套视觉。
	a.Theme.headerAction(b, false, Radius)
	ink := incognitoInk(a.Incognito)
	b.Children(func() {
		ui.Row().Style(style.Gap(7), style.Align(style.Center)).Children(func() {
			// TODO(mygo 1.0): .TextColor(a.Theme.text(ink)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Icon(pick(a.Incognito, iconMaskFilled, iconMask)).Style(style.Width(15), style.Height(15), style.TextColor(a.Theme.text(ink)))
			// .history-incognito-label：12px / 650 / line-height 1；≤520 时不画
			//（原版 display:none，min-width 同步收到 66）。
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if showLabel {
				// TODO(mygo 1.0): .TextColor(a.Theme.text(ink)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text("隐身").Style(style.FontSize(12), style.FontWeight(650), style.TextColor(a.Theme.text(ink)))
			}
			incognitoTrack(a.Incognito)
		})
	})
	// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
	b.OnClick(func() {

		if a.Act.ToggleIncognito != nil {
			a.Act.ToggleIncognito()

		}

	})
}

// seriesLabel 是合集抽屉的标题（旧版显示「名字 (条数)」）。
func (a *App) seriesLabel() string {
	for _, s := range a.SeriesList {
		if s.ID == a.SeriesID {
			return fmt.Sprintf("%s (%d)", s.Title, s.Count)
		}
	}
	if a.SeriesName != "" {
		return a.SeriesName
	}
	return "合集"
}

// seriesPlayAllSpec 给出合集抽屉表头「播放全部」这一帧是否转圈 / 是否可点。
//
// 原版 seriesList 的按钮：
//
//	isDisabled={seriesVideos.length === 0}  列表为空 → 禁用 + 点不动
//	isLoading={isPlayingAll}                 拉取在途 → Spinner（替掉 <Play />）+ 禁用
//
// pending 为真时转圈且禁用；否则列表为空也禁用（原版点空白不会有任何反应，
// 原生版此前会每点一次起一套分页 + 详情请求，且没有反馈）。
func seriesPlayAllSpec(pending, hasVideos bool) (spinner, enabled bool) {
	if pending {
		return true, false
	}
	return false, hasVideos
}

// refreshable 返回这个抽屉的表头有没有刷新键。原版里搜索抽屉（searchList）、
// 选集（pageList）、合集（seriesList）、播放列表（playlist）都没有刷新键，
// 其余列表抽屉有。
func (a *App) refreshable() bool {
	switch a.Drawer {
	case DrawerSearch, DrawerParts, DrawerSeries, DrawerPlaylist:
		return false
	}
	return a.Drawer != ""
}

// reload 按当前抽屉的 tab / 排序重拉第一页（重置和拉取都在装配层做）。
func (a *App) reload() {
	if a.Act.Reload != nil {
		a.Act.Reload()
	}
}

// ---------------------------------------------------------------- 表头 tab

type tabItem struct {
	Key   string
	Label string
	// Icon 是可选的前置图标（原版弹幕/评论 tab 有 14px 图标，其余 tab 纯文字）。
	Icon *ui.SVG
}

// ---------------------------------------------------------------- 表头 tab 材质

// drawerTabInk 是 tab 的文字色：常态 #475569、悬停（未选中）#334155、
// 选中 #0369a1。
func drawerTabInk(active, hovered bool) style.Color {
	switch {
	case active:
		return style.Hex("#0369a1")
	case hovered:
		return style.Hex("#334155")
	}
	return style.Hex("#475569")
}

// drawerTabAnim 是 tab 状态切换的过渡：原版 `[data-slot="tab"]` 的
// `transition: border-color 0.2s ease, box-shadow 0.2s ease, color 0.2s ease`，
// 加上 `::before { transition: background-color 0.2s ease }` 与
// `::after { transition: opacity 0.2s ease }`（CSS ease = cubic-bezier(.25,.1,.25,1)）。
// tab 的状态解析与绘制在 headeraction.go（与表头动作键共用一套）。
var drawerTabAnim = ui.Animation{
	Duration: 200 * time.Millisecond,
	Ease:     ui.CubicBezier(0.25, 0.1, 0.25, 1),
}

// drawerTabGlass 画 tab 的 `::before` 洗光（--glass-sheen-static）与 `::after`
// 的 1px 聚光描边（--liquid-rim）。与 partSearchGlass / partPillGlass 同一套画法：
// 光泽复用播放栏那套烘焙位图（sheenGlassBaked 就是 --glass-sheen-static；mygo 没有
// 径向渐变接口），描边复用播放栏的 --liquid-rim 绘制（paintPlayerRim）—— tab 面积
// 小，走其中的真 conic 分支。
// sheen 走 paintBakedSheen：按 tab 自己的宽高比烘一张，线性层的角度不被拉偏。
// 声明成 var 便于测试换桩做反证。
var drawerTabGlass = func(b ui.Element, rimOpacity float32) ui.Element {
	return b.Draw(func(p *ui.Painter, r ui.Rect) {
		paintBakedSheen(p, r, Radius, sheenGlassBaked)
		if rimOpacity > 0 {
			paintPlayerRim(p, r, Radius, rimOpacity)
		}
	})
}

// drawerTabGlassLive 同 drawerTabGlass，但聚光边不透明度由持久动画值驱动：
// Draw 读 Peek，Effect 在 rim 变化时 Repaint（只重绘，不重建整窗）。
var drawerTabGlassLive = func(b ui.Element, rim *ui.Animated) ui.Element {
	b = b.Draw(func(p *ui.Painter, r ui.Rect) {
		paintBakedSheen(p, r, Radius, sheenGlassBaked)
		if v := rim.Peek(); v > 0 {
			paintPlayerRim(p, r, Radius, v)
		}
	})
	ui.Effect(func() {
		rim.Get()
		b.Repaint()
	})
	return b
}

// tabs 是一排胶囊 tab（原版抽屉表头的 HeroUI Tabs）：
// 高 32、内边距 0 14、圆角 8、字号 13/600；选中态填充更实、文字变蓝。
// 无障碍（原版 <Tabs aria-label=…>）：整排是一个 `role=tablist` 的
// FocusGroup(Horizontal) —— 左右方向键在 tab 间移动焦点，且**移动即选中**
// （HeroUI Tabs 的 arrows 选择语义）；每颗 tab 是 `role=tab`，选中态带
// `aria-selected`。此前整排只是一个裸 Row：读屏看不到「这是一组 tab」、
// 也不知道哪一颗被选中，键盘也只能逐个 Tab。
func (a *App) tabs(group string, items []tabItem, selected string, onSelect func(string)) {
	var els []ui.Element
	list := ui.Row().Style(style.Gap(6), style.NoShrink(true), style.Align(style.Center)).
		Role(ui.RoleTabList).FocusGroup(ui.Horizontal).Label(tabListLabel(group))
	list.Children(func() {
		for _, it := range items {
			els = append(els, a.tab(group, it, it.Key == selected, onSelect))
		}
	})
	// HeroUI <Tabs> 默认 keyboardActivation="automatic"：左右方向键不仅移动
	// 焦点，**移过去即选中**（自动激活）。见 tabArrowSelect。
	tabArrowSelect(els, func(i int) { onSelect(items[i].Key) })
}

// tabArrowSelect 在 role=tablist + FocusGroup 上补 HeroUI <Tabs> 的自动激活：
// 左右方向键把焦点移到相邻 tab 时**一并选中它**（原版 Tabs 默认
// keyboardActivation="automatic"）。框架的 FocusGroup 只做焦点移动（不点），
// 所以这里每个方向键自己找当前聚焦的 tab、把焦点与选中一起挪过去。
//
// 元素级注册会占住方向键、使 groupKey 不再接管焦点，所以这里必须自己调 Focus()。
// els 按显示顺序给出 tab 元素，choose(i) 负责落选中（下标即 els 下标）。
func tabArrowSelect(els []ui.Element, choose func(i int)) {
	if len(els) == 0 {
		return
	}
	step := func(dir int) {
		cur := -1
		for i, el := range els {
			if el.Focused() {
				cur = i
				break
			}
		}
		if cur < 0 {
			return
		}
		n := len(els)
		to := (cur + dir + n) % n
		els[to].Focus()
		choose(to)
	}
	// 方向键注册在**每一颗 tab**上：焦点在哪一颗，按键就在哪一颗被捕获（元素级
	// 注册沿焦点链上浮也会命中），然后自己把焦点与选中挪到相邻那颗。
	for _, el := range els {
		el.OnShortcut(0, ui.KeyRight, func() { step(1) })
		el.OnShortcut(0, ui.KeyLeft, func() { step(-1) })
	}
}

// tabListLabel 是各抽屉 tab 组的 aria-label（原版每个 <Tabs> 都写了：
// 搜索排序 / 热门推荐 / 历史稍后再看 / 视频合集 / 弹幕评论 / 播放列表来源）。
// 未知组回退到通用文案，不至于读屏念空。
func tabListLabel(group string) string {
	switch group {
	case "sort":
		return "搜索结果排序"
	case "rec":
		return "热门/推荐切换"
	case "hist":
		return "历史/稍后再看切换"
	case "up":
		return "视频/合集切换"
	case "dm":
		return "弹幕/评论切换"
	case "playlist":
		return "播放列表来源切换"
	}
	return "选项"
}

func (a *App) tab(group string, it tabItem, active bool, onSelect func(string)) ui.Element {
	// 原版 header 是单行 flex：tab 不参与收缩（globals.css:4055 的
	// `header [data-slot="base"]:has([data-slot="tabList"]) { flex: 0 0 auto }`
	// 与 `[data-slot="tab"] { white-space: nowrap }`）——长标签（如条数变大后的
	// 「我的列表(12345)」）会把 tab 挤窄、文字折行。这里按钮 Shrink(0)、文字
	// SingleLine，宽度随标签内容快速变化，永不换行。
	b := ui.ButtonBase().Key("tab-"+group+"-"+it.Key).Style(style.Height(32), style.Padding(0, 14), style.NoShrink(true), style.Radius(Radius), style.Align(style.Center), style.Justify(style.Center)).Label(it.Label).
		// 原版是 HeroUI 的 [data-slot="tab"]（role=tab + aria-selected）。
		// mygo 对应 RoleTab + Checked（选中态 → AccessChecked，即 aria-selected）。
		// 放进上面的 role=tablist + FocusGroup 里，左右方向键就能来回选。
		Role(ui.RoleTab).Checked(active)
	// 液态玻璃材质（见 headeraction.go 的 headerTab）：1px 玻璃边 + --liquid-bg 底 +
	// ::before 洗光 + ::after 聚光描边；悬停 / 选中 / 按下各自换色抬起。
	// 原版 `header [data-slot="tab"]:active { transform: none !important }`——
	// tab 按下不缩放（与小键 / 导航键不同），所以这里不加按压姿势。
	b = a.Theme.headerTab(b, active)
	// 原版 tab 的文字色带 `transition: color 0.2s ease`：选中 #0369a1，
	// 悬停（未选中）#334155，常态 #475569。
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	inkAnim := headerFadeLive(b, "tab-ink", drawerTabInk(active, elHovered(b, "drawer.go:939")), drawerTabAnim)
	ink := func() style.Color { return a.Theme.text(inkAnim.Get()) }
	b.Children(func() {
		if it.Icon != nil {
			// 原版是 flex items-center gap-1（4px）+ 14px 图标。
			ui.Row().Style(style.Gap(4), style.Align(style.Center)).Children(func() {
				ui.Icon(it.Icon).Style(style.Width(14), style.Height(14), style.TextColor(ink))
				ui.Text(it.Label).Style(style.FontSize(13), style.FontWeight(600), style.TextColor(ink), style.SingleLine(true))
			})
			return
		}
		ui.Text(it.Label).Style(style.FontSize(13), style.FontWeight(600), style.TextColor(ink), style.SingleLine(true))
	})
	// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
	b.OnClick(func() {

		if !active {
			onSelect(it.Key)

		}

	})
	return b
}

// folderTab 是一个收藏夹 tab（原版显示「标题 (条数)」）。
func (a *App) folderTab(f Folder) ui.Element {
	active := f.ID == a.FolderID
	label := fmt.Sprintf("%s (%d)", f.Title, f.Count)
	b := ui.ButtonBase().Key(fmt.Sprintf("folder-%d", f.ID)).Style(style.Height(32), style.Padding(0, 14), style.NoShrink(true), style.Radius(Radius), style.Align(style.Center), style.Justify(style.Center)).Label(label).
		// 同普通 tab：HeroUI 的 [data-slot="tab"] 是 role=tab + aria-selected。
		Role(ui.RoleTab).Checked(active)
	// 收藏夹 tab 也是 HeroUI 的 `[data-slot="tab"]`（只在 .collect-tabs-scroll
	// 里横向滚动），材质与普通 tab 完全一致。
	b = a.Theme.headerTab(b, active)
	b.Children(func() {
		// TODO(mygo 1.0): .TextColor(a.Theme.text(headerFade(b, "tab-ink", drawerTabInk(active, b.Hovered()), drawerTabAnim))) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		inkAnim := headerFadeLive(b, "tab-ink", drawerTabInk(active, elHovered(b, "drawer.go:974")), drawerTabAnim)
		ui.Text(label).Style(style.FontSize(13), style.FontWeight(style.Bold), style.SingleLine(true), style.MaxWidth(180), style.TextColor(func() style.Color { return a.Theme.text(inkAnim.Get()) }))
	})
	// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
	b.OnClick(func() {

		if !active {
			a.FolderID = f.ID
			a.reload()

		}

	})
	return b
}

// selectFolderByIndex 按显示顺序选中第 i 个收藏夹（方向键自动选中用）。
func (a *App) selectFolderByIndex(i int) {
	if i < 0 || i >= len(a.Folders) {
		return
	}
	if a.Folders[i].ID == a.FolderID {
		return
	}
	a.FolderID = a.Folders[i].ID
	a.reload()
}

// headerButton 是抽屉表头的图标按钮（原版是 variant="light" 的小按钮）。
// 原版各按钮的图标尺寸/颜色并不统一：刷新 20px #333、定位/播放模式/清空
// 18px #888，弹幕抽屉的刷新是 18px。材质统一走 Theme.headerAction。
func (a *App) headerButton(key, label string, ic *ui.SVG, size float32, ink style.Color, fn func()) {
	a.headerButtonOff(key, label, ic, size, ink, false, false, fn)
}

// headerButtonOff 同 headerButton，但可置为加载形态。对应原版抽屉表头里
// 两种**不同的**按钮实现：
//
//	spin=true     historyList 的 <Button isDisabled={isRefreshing}> +
//	              <Refresh className="history-refresh-spinning">：
//	              图标 800ms/圈 匀速自转，按钮置灰。
//	spinner=true  danmakuList 的
//	              <Button isLoading={isLoadingDanmaku || isLoadingReply}>：
//	              HeroUI 的 isIconOnly 分支在 isLoading 时**丢掉 children**
//	              只画 <Spinner>，并且 isDisabled = isDisabledProp || isLoading
//	              （所以加载中既转圈又点不动）。
//
// 两种形态都属 HeroUI <Button>：禁用不透明度是框架 token opacity-disabled
// （= .5），不是 `.nav-icon-btn:disabled` 的 .34。框架对禁用节点会再乘 .5，
// 所以这里不写元素不透明度（默认 1 → 绘制 .5）；**不能**沿用 disableNav。
func (a *App) headerButtonOff(key, label string, ic *ui.SVG, size float32, ink style.Color, spin, spinner bool, fn func()) {
	b := ui.ButtonBase().Key(key).Style(style.Width(32), style.Height(32), style.Radius(Radius), style.Align(style.Center), style.Justify(style.Center)).Label(label).Tooltip(label)
	b.Disabled(spin || spinner)
	a.Theme.headerAction(b, false, Radius)
	b.Children(func() {
		if spinner {
			// 原版 Spinner size="sm"（HeroUI button.sm → spinner sm），w-5 h-5。
			// 起个名字给辅助技术（也是无头测试认它的锚点：HeroUI 的 Spinner
			// 同样带 role=status）。
			// TODO(mygo 1.0): .TextColor(a.Theme.text(ink)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Spinner().Style(style.Width(20), style.Height(20), style.TextColor(a.Theme.text(ink))).Label("加载中")
			return
		}
		// TODO(mygo 1.0): .TextColor(a.Theme.text(ink)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		icon := ui.Icon(ic).Style(style.Width(size), style.Height(size), style.TextColor(a.Theme.text(ink)))
		if refreshKeySpin(spin, reduceMotion()) {
			spinRefreshIcon(icon, loop("drawer-spin", refreshSpinPeriod, ui.Linear))
		}
	})
	b.OnClick(func() {
		fn()
	})
}

// refreshKeyState 是抽屉表头刷新键这一帧的形态（对应原版两种不同的按钮实现，
// 见 headerButtonOff 的注释）。
type refreshKeyState struct {
	// Label 是文案 / tooltip（各列表抽屉按原版 aria-label，见 refreshLabelFor）。
	Label string
	// Spin 为真时图标自转（历史抽屉 .history-refresh-spinning）。
	Spin bool
	// Spinner 为真时用 Spinner 替掉图标（弹幕/评论抽屉 HeroUI isLoading）。
	Spinner bool
}

// Off 报告刷新键这一帧是否禁用：两种加载形态都禁用（原版 isDisabled /
// isLoading 都会把按钮置为 disabled）。
func (s refreshKeyState) Off() bool { return s.Spin || s.Spinner }

// refreshKeySpin 报告历史抽屉刷新键的图标这一帧是否自转：正在刷新且桌面没有
// 要求减少动态效果。原版 `.history-refresh-spinning` 在
// `@media (prefers-reduced-motion: reduce)` 下是 `animation: none` —— 图标
// 停住但按钮仍保持 disabled（禁用与自转是两件事）。
func refreshKeySpin(spinning, reduce bool) bool {
	return spinning && !reduce
}

// spinRefreshIcon 给历史刷新图标套上自转（进度 0→1 转满一圈）。拆成 var
// 便于测试观察接线：减少动态效果下这一层不该被调到。
var spinRefreshIcon = func(icon ui.Element, phase *ui.Animated) {
	// 旋转交给 LivePose：Loop 只驱动这一个元素的 pose，不重建整棵主窗。
	icon.Style(ui.LivePose(func() style.Transform {
		return style.Transform{Rotate: spinDegrees(true, phase.Get())}
	}))
}

// refreshKeyStateFor 按当前抽屉给出刷新键的形态：
//
//	history    <Button isDisabled={isRefreshing}> + 图标自转；文案随 tab。
//	danmaku    <Button isLoading={isLoadingDanmaku || isLoadingReply}>：
//	           弹幕预取/刷新在途、或评论在途（含滚到底自动翻页）都转圈。
//	其余抽屉    常态（其中动态 / 热门推荐 / 收藏三个列表的文案见 refreshLabelFor）。
func refreshKeyStateFor(drawer, histTab string, histLoading, danmakuLoading, repliesLoading bool) refreshKeyState {
	s := refreshKeyState{Label: refreshLabelFor(drawer, histTab)}
	switch drawer {
	case "history":
		s.Spin = histLoading
	case DrawerDanmaku:
		s.Spinner = danmakuLoading || repliesLoading
	}
	return s
}

// refreshLabelFor 给出刷新键的文案 / 无障碍名（原版每个列表抽屉各自的
// aria-label，见各组件源码）：
//
//	feed      feedList.tsx       aria-label="刷新动态列表"
//	popular   recommendList.tsx  aria-label="刷新当前列表"
//	favorite  collectList.tsx    aria-label="刷新收藏列表"
//	history   historyList.tsx    随 tab：观看历史 / 稍后再看
//	其余      danmaku / up 等原版按钮没有 aria-label，沿用通用的「刷新」。
func refreshLabelFor(drawer, histTab string) string {
	switch drawer {
	case "history":
		return historyRefreshLabel(histTab)
	case "feed":
		return "刷新动态列表"
	case "popular":
		return "刷新当前列表"
	case "favorite":
		return "刷新收藏列表"
	default:
		return "刷新"
	}
}

func (a *App) drawerTitle() string {
	switch a.Drawer {
	case DrawerSearch:
		return "搜索结果"
	case DrawerParts:
		return "选集"
	case DrawerDanmaku:
		return "弹幕"
	}
	if s := a.CurrentSection(); s.Key == a.Drawer {
		return s.Label
	}
	return "列表"
}

// drawerBody 按抽屉类型画内容。
//
// 卡片列表（搜索/分区/动态等）与弹幕列表都用 mygo 的虚拟化 ui.List 自带
// 滚动（只建可见行）；其余内容不多，统一套一层 ui.Scroll。
func (a *App) drawerBody() {
	l := a.ListFor(a.Drawer)
	// 「滚动时锁住上浮」的帧首闸门：默认松开，下面哪个含卡片的滚动容器
	// 在滚，就把它按住（滚动停下当帧自动恢复，见 scrollHold）。
	a.scrollHoldHeld = false
	if a.Drawer == DrawerDanmaku {
		switch a.DanmakuTab {
		case TabDanmaku:
			// 弹幕 tab 自己用虚拟化 ui.List 当滚动容器（见 danmakuBody）。
			a.danmakuBody()
		case TabChapters:
			a.chaptersBody()
		case TabSubtitle:
			a.subtitlesBody()
		default:
			// 评论文本不多但行高不一：repliesBody 自己用虚拟化 ui.List 当滚动容器
			//（见 repliesBody）。
			a.repliesBody()
		}
		return
	}
	// 卡片网格：虚拟化列表自己滚，顺带负责到底翻页。
	if a.usesCardGrid() {
		// 退场时不再翻页（内容马上就看不见了）。
		if a.listBody() && !a.drawerClosing && a.Act.LoadMore != nil {
			first, last := l.Grid.Visible()
			rows := a.gridRows()
			// 离开底部（用户向上滚，last 不再覆盖末行）就重新武装。不能用
			// ScrollState.Scrolling：它只表示 ScrollTo 动画，滚轮/惯性期间
			// 一直是 false。封顶滑窗下总行数不变、last 始终等于 rows-1，
			// 所以闩锁会一直按住，直到用户真的把视口移开底部。
			// 离开底部（用户向上滚）就重新武装。另外列表整屏放得下
			// （first==0 且最后一行已在视野）时也要继续翻页把屏幕填满：
			// 高窗口下第一页可能只有几排，不能因为「还在底部」就停住。
			// 用户向上滚（偏移变小）也要重新武装：封顶滑窗下总行数不变，
			// 「末行是否还可见」在只滚一行时仍为真，光看行号会卡住闩锁。
			y := l.GridScroll.Y()
			// 到底时的钳位（估算最大 → 实测最大）也会让偏移变小，那不是
			// 用户上滚：只有在最大偏移之内变小才算。
			userUp := y < l.lastGridY-0.5 && y < l.GridScroll.MaxY()-1
			if last < rows-1 || (first == 0 && last >= rows-1) || userUp {
				l.autoLoadLatched = false
			}
			l.lastGridY = y
			// canAutoLoadMore 还会拦住「上一次翻页失败 / 在加载中」的情况。
			// 刚上滚的那一帧不翻页：行号仍算「在底部」，但用户已经在离开。
			if !userUp && canAutoLoadMore(l, first, last, rows) && !l.autoLoadLatched {
				l.autoLoadLatched = true
				a.Act.LoadMore()
			}
		}
		return
	}

	// 选集也是三列卡片网格，同样用虚拟化 ui.List（只是不翻页）。
	if a.Drawer == DrawerParts {
		a.partsBody()
		return
	}

	// 播放列表记录行也用虚拟化 ui.List（可能上百条，逐行全建会把上百张
	// 缩略图每帧抢缓存、互相挤出 LRU，用户报「左侧图标不显示」）。
	if a.Drawer == DrawerPlaylist {
		a.playlistBody()
		return
	}

	// 其余抽屉内容不多，统一套一层滚动。
	//
	// 注意 TrackScroll 是双向绑定：容器每帧从这个状态读位置、滚动时写回。
	// 所以必须传**稳定地址**（List 常驻在 map 里），不能按值拷进出 ——
	// 拷贝会让容器每帧被旧位置拽回去，表现为触摸板/滚轮滚不动。
	a.holdScrollBody(l)
	ui.ScrollView().Style(style.Width(style.Fill), style.Grow(1), style.Padding(8, 24)).Key(scrollKey("plain", l)).TrackScroll(l.Scroll).Children(func() {
		switch a.Drawer {
		case DrawerUp:
			// UP 空间有两个 tab：视频是卡片列表（上面已处理），合集是一排胶囊。
			a.seriesListBody()
		}
	})
}

// usesCardGrid 报告当前抽屉是否是三列卡片网格（搜索/分区/UP 视频/合集）。
// 合集列表、播放列表内容少，仍走 ui.Scroll；选集也是三列网格，但单独走
// partsGrid（它用同一个虚拟化 List，只是不翻页）。
func (a *App) usesCardGrid() bool {
	switch a.Drawer {
	case DrawerParts, DrawerPlaylist, DrawerDanmaku:
		return false
	case DrawerUp:
		return a.UpTab != UpTabSeries
	}
	return true
}

// gridRows 是当前卡片网格的行数（每行 gridColsFor 张）。宽度断点见
// cardGridBreakpoint：窄窗两列时行数翻倍，翻页判定必须跟着变。
func (a *App) gridRows() int {
	n := len(a.list().Cards)
	cols := gridColsFor(windowWidth())
	return (n + cols - 1) / cols
}

// seriesListBody 是 UP 空间的「合集」tab（原版 upVideoList.tsx 的合集列表）：
// 一排下拉的合集胶囊，点一个就进那个合集。
func (a *App) seriesListBody() {
	switch {
	case a.list().Loading && len(a.SeriesList) == 0:
		a.emptyState("加载中…")
		return
	case len(a.SeriesList) == 0:
		a.emptyState("暂无合集视频")
		return
	}
	// 原版 UP 空间的合集 tab：纵向排列的卡片（flex flex-col gap-2），
	// 每张卡片 padding 8，标题 14px bold 两行截断 + 「N 个视频」12px default-500。
	ui.Column().Style(style.Gap(8)).Children(func() {
		for _, s := range a.SeriesList {
			a.seriesChip(s)
		}
	})
}

// seriesChip 是一个合集胶囊：封面缩略图 + 「名字 (条数)」。
func (a *App) seriesChip(s Series) {
	t := a.Theme
	active := s.ID == a.SeriesID
	// 原版是抽屉里的 Card（与视频卡片同一套半透明填充），当前合集加 2px 主色边。
	b := ui.ButtonBase().Key(fmt.Sprintf("series-%d", s.ID)).Style(style.Width(style.Fill), style.Padding(8), style.Radius(12), style.Align(style.Start))
	// 与列表卡片同一套半透明填充（不是 Backdrop 真玻璃）+ 当前项 2px 主色边。
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	switch {
	case active:
		// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		b.Style(style.Background(style.Hex("#006FEE").Alpha(0.18)), style.BorderWidth(2), style.BorderColor(style.Hex("#006FEE")))
	case elHovered(b, "drawer.go:1261"):
		// TODO(mygo 1.0): .Shadow is an attribute now: put s.Shadow(s.BoxShadow{X, Y, Blur, Spread, Color}) in the element's Style, given a signal or a function of the state; an element's shadows, outer and inset, are one s.Shadow(first, more…), in their order
		// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		b.Style(style.Background(t.GlassHover), style.BorderWidth(1), style.BorderColor(style.Hex("#0369a1").Alpha(0.60)), style.Shadow(style.BoxShadow{X: 0, Y: 10, Blur: 28, Spread: 0, Color: style.Hex("#0f172a").Alpha(0.12)}))
	default:
		// TODO(mygo 1.0): .Shadow is an attribute now: put s.Shadow(s.BoxShadow{X, Y, Blur, Spread, Color}) in the element's Style, given a signal or a function of the state; an element's shadows, outer and inset, are one s.Shadow(first, more…), in their order
		// TODO(mygo 1.0): .InsetShadow is an attribute now: put s.Shadow(s.BoxShadow{X, Y, Blur, Spread, Color, Inset: true}) in the element's Style, given a signal or a function of the state; an element's shadows, outer and inset, are one s.Shadow(first, more…), in their order
		// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		b.Style(style.Background(t.Glass), style.BorderWidth(1), style.BorderColor(t.GlassBorder), style.Shadow(style.BoxShadow{X: 0, Y: 1, Blur: 1, Spread: 0, Color: t.Highlight, Inset: true}), style.Shadow(style.BoxShadow{X: 0, Y: 4, Blur: 12, Spread: 0, Color: style.Hex("#0f172a").Alpha(0.04)}))
	}
	b.Children(func() {
		ui.Column().Style(style.Width(style.Fill)).Children(func() {
			// <b className="line-clamp-2 text-sm">：14px bold、两行截断。
			//
			// Balance（mygo 0.8.0）：合集标题常常是「[合集] 某位 UP 主的所有
			// 翻唱投稿」这种一长串，两行截断时按自然断行会出现「第一行顶满、
			// 第二行只剩两三个字」—— 观感上像标题被裁掉了。balance 让两行长度
			// 接近，读起来完整。
			// TODO(mygo 1.0): .TextColor(t.Ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(s.Title).Style(style.FontSize(14), style.FontWeight(700), style.TextColor(t.Ink), style.MaxLines(2), style.Balance(true))
			// <p className="text-xs text-default-500 mt-1">。
			// TODO(mygo 1.0): .TextColor(a.Theme.text(style.Hex("#71717a"))) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Textf("%d 个视频", s.Count).Style(style.FontSize(12), style.Margin(4, 0, 0, 0), style.TextColor(a.Theme.text(style.Hex("#71717a"))))
		})
	})
	// TODO(mygo 1.0): this handler changes a.SeriesID, a.SeriesName, a.DrawerBack, a.Drawer, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
	b.OnClick(func() {
		a.SeriesID = s.ID
		a.SeriesName = s.Title
		// 换到列表抽屉：选集那一层的来源不再有意义（issue #37 ①）。
		a.DrawerBack = ""
		a.Drawer = DrawerSeries
		if a.Act.SelectSeries != nil {
			a.Act.SelectSeries(s.ID)
		}
	})
}

// ---------------------------------------------------------------- 列表抽屉

// cardGridBreakpoint 是原版所有列表抽屉网格的 Tailwind `sm` 断点
// （min-width: 640px）。原版抽屉里的网格一律是
// `gap-2 grid grid-cols-2 sm:grid-cols-3`（searchList / collectList /
// recommendList / upVideoList / feedList / historyList / seriesList /
// pageList 全都是这一行），骨架屏 .list-skeleton-grid 用的也是同一对
// （globals.css 里单独写了一条 `@media (min-width: 640px)`）。Tailwind 的
// `sm:` 判定的是**视口**宽度（不是容器宽度），所以这里取窗口宽度：窄窗两列、
// ≥640 三列。
const cardGridBreakpoint = 640

// gridColsFor 返回卡片网格的列数：<640 两列、≥640 三列（原版 sm 断点）。
func gridColsFor(winW float32) int {
	if winW < cardGridBreakpoint {
		return 2
	}
	return 3
}

// listBody 是搜索结果 / 分区 / UP 视频 / 合集等卡片网格。返回是否画了真正的
// 卡片（供 drawerBody 决定要不要检查翻页；骨架/空态不算）。
func (a *App) listBody() bool {
	l := a.list()
	switch {
	case l.Loading && len(l.Cards) == 0:
		// 原版只有 searchList / collectList / recommendList 三处 import 了
		// ListSkeleton（见 skeletonDrawers），其余卡片网格抽屉首载渲染的是空
		// 网格。这里同源：只有这三个抽屉铺骨架屏，其余留空（空态仍由下一分支
		// 在加载完成后给出）。
		a.scrollBody(l, func() {
			if skeletonFor(a.Drawer) {
				a.skeletonGrid()
			}
		})
		return false
	case len(l.Cards) == 0:
		a.scrollBody(l, func() { a.emptyState(a.emptyHint()) })
		return false
	}
	a.cardGrid(l)
	return true
}

// scrollBody 把短小的内容（骨架屏 / 空态）套一层 ui.Scroll。
func (a *App) scrollBody(l *List, body func()) {
	a.holdScrollBody(l)
	ui.ScrollView().Style(style.Width(style.Fill), style.Grow(1), style.Padding(8, 24)).Key(scrollKey("body", l)).TrackScroll(l.Scroll).
		Children(body)
}

// holdScrollBody 观测普通 ui.Scroll 容器的滚动（评论 / 骨架屏等），滚动
// 中按住上浮锁。ScrollTo 动画或偏移变化都算「在滚」。
func (a *App) holdScrollBody(l *List) {
	if !scrollHoldEnabled {
		return
	}
	locked, needFrame := l.liftHold.observe(float64(l.Scroll.Y()), true)
	if l.Scroll.Scrolling() {
		locked, needFrame = true, true
	}
	a.framePending = a.framePending || needFrame
	a.scrollHoldHeld = a.scrollHoldHeld || locked
}

// TODO(mygo 1.0): ui.ListState is gone: List takes items, a key and a row function; selection is a *ui.Signal[K] or a *ui.Set[K]
// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
// holdListScroll 观测虚拟化 ui.List（卡片网格 / 选集网格 / 播放列表）的
// 滚动。滚轮/拖拽的偏移在事件里已同步写回 ScrollState（ui.scrollBy →
// state.scrollTo），本帧构建就能读到；再叠上首行号，把 List 自己重排
// （行高变化改锚点）引起的偏移变化也一并算进去。首行号左移 20 位与偏移
// 拼成一个 float64：偏移精度不受首行大小影响（float32 会在长列表里丢掉
// 个位数的慢速滚动）。
func (a *App) holdListScroll(hold *scrollHold, st *listState, sc *ui.ScrollState, shown bool) {
	if !scrollHoldEnabled {
		// 关锁后要显式清掉：锁标志是上一帧留下的，不清就会一直把卡片的
		// lift 动画按「锁住」处理（对照基线要求每帧都重建）。
		a.scrollHoldHeld = false
		return
	}
	offset := float64(0)
	if shown && st != nil {
		first, _ := st.Visible()
		offset = float64(first)*1048576 + float64(sc.Y())
	}
	locked, needFrame := hold.observe(offset, shown)
	if sc.Scrolling() {
		locked, needFrame = true, true
	}
	a.framePending = a.framePending || needFrame
	a.scrollHoldHeld = a.scrollHoldHeld || locked
}

// TODO(mygo 1.0): ui.ListState is gone: List takes items, a key and a row function; selection is a *ui.Signal[K] or a *ui.Set[K]
// anchorAfterHeadTrim 消费 List.Trimmed：封顶后 setCards 从头部裁掉了
// 若干卡片，列表总高度可能不变（追加多少裁多少），若不补偿，ui.List 仍以为
// 视口在底部，用户看到的是「加载一页后立即停住」。这里把列表显式滚回
// 「原来的首行 − 被裁掉的行数」，让视口停在用户刚才看的内容上，新页留在
// 下方；用户继续下滑才触发下一页。
//
// Trimmed 已由 main.setCards 对齐到 cardRetentionAlign（2/3 列的公倍数），
// 所以 drop/cols 一定是整行。调用发生在 ui.List 之前，属于本帧的布局请求，
// 不会被「滚到底」的 end 请求覆盖。
func (a *App) anchorAfterHeadTrim(st *listState, list interface {
	ScrollTo(i int, align style.Alignment, a ...ui.Animation)
}, l *List, cols int) {
	dropped := l.Trimmed
	if dropped <= 0 || cols <= 0 {
		return
	}
	l.Trimmed = 0
	rows := dropped / cols
	if rows <= 0 {
		return
	}
	// 上一帧布局出的首行：本帧新建的列表还没布局，直接问它是 0。
	first, _ := st.Visible()
	target := first - rows
	if target < 0 {
		target = 0
	}
	list.ScrollTo(target, style.Start)
	// 本帧 drawerBody 在 listBody 之后还会读一次 Visible（拿到的是上一帧
	// 的底部位置）；先按住闩锁，避免在 ScrollTo 生效前又发一页。下一帧
	// 视口已经上移，last < rows-1 会自动松开。
	l.autoLoadLatched = true
}

// cardGrid 用 mygo 的虚拟化 ui.List 画卡片网格（列数按窗口宽度的 sm 断点，见
// gridColsFor）：每个 List 行是一排最多 cols 张卡，行高由框架量（卡片封面
// 100 + 单行标题，所以每排等高）。
//
// 之前这里是 ui.Column 逐行构建：滚动时视图每帧重建，会把**所有**卡片（含
// 几百张）连同各自的材质一起重建——这是「订阅/动态」等列表滚动卡顿的根因
// （与上一轮弹幕列表恢复 ui.List 同一机制，见 danmakuBody）。ui.List 只建
// 可见的几排。
func (a *App) cardGrid(l *List) {
	st, cards := l.Grid, l.Cards
	// 列数按窗口宽度的 sm 断点（原版 grid-cols-2 sm:grid-cols-3）。
	cols := gridColsFor(windowWidth())
	rows := (len(cards) + cols - 1) / cols
	// 翻页失败时在网格末尾多铺一行「加载失败，点击重试」（原版 historyList
	// 的 .history-load-more-retry）——它是列表的最后一个虚拟行，跟着一起滚。
	extra := 0
	if l.LoadErr {
		extra = 1
	}
	// 行键取首张卡的 bvid：翻页追加 / 滑动窗口裁掉头部时锚点不跳。
	//
	// 必须从 l.Cards 现读，不能闭包捕获本帧的 cards 切片：列表在构建前会先
	// 用上一帧留下的 Key 对齐锚点（ui.ListState.sync），而翻页/裁头发生在
	// 两帧之间。捕获旧切片时它仍按旧内容找键，永远停在原来的行号 —— 封顶后
	// 表现为「滚到底只加载一页，之后必须上滚再下滚才有反应」。现读后 sync
	// 能按新内容把锚点从被裁掉的头部平移，视口留在原内容上，用户继续下滑
	// 才会触发下一页。
	st.key = func(r int) any {
		cur := l.Cards
		if i := r * cols; i < len(cur) && cur[i].Bvid != "" {
			return cur[i].Bvid
		}
		if l.LoadErr && r == (len(cur)+cols-1)/cols {
			return "loaderr:" + a.Drawer
		}
		return r
	}
	list := listRows(st, rows+extra, func(r int) {
		if r == rows {
			a.loadMoreRetry(l)
			return
		}
		ui.Row().Style(style.Width(style.Fill), style.Gap(8), style.Align(style.Start)).Children(func() {
			start := r * cols
			end := min(start+cols, len(cards))
			for j := start; j < end; j++ {
				a.card(j)
			}
			// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			for j := end; j < start+cols; j++ {
				ui.Box().Style(style.Grow(1), style.Basis(0))
			}
		})
	})
	list.Style(style.Width(style.Fill), style.Grow(1), style.Gap(8), style.Padding(8, 24)).Key(scrollKey("grid", l)).TrackScroll(l.GridScroll)
	a.anchorAfterHeadTrim(st, list, l, cols)
	a.prefetchCardCovers(st, &l.prefetch, cards, cols)
	a.holdListScroll(&l.liftHold, st, l.GridScroll, true)
	st.observe(list)
	// 卡片网格靠「滚到底自动翻页」，用户得能看出还剩多少 —— 框架的滚动条
	// 默认只在悬停时出现，翻页时拇指一闪一闪看不出位置。
	list.KeepScrollbars(true)
}

// canAutoLoadMore 报告卡片网格这一帧该不该自动翻页：有更多、不在加载中、
// 上一次翻页没失败，且已经看到列表末尾（最后一行进了视野）。抽成纯函数便于单测。
//
// 不再要求 `first > 0`：高窗口下 UP 空间第一页 20 条（7 排）可能整屏放得下，
// 列表根本滚不动；此时最后一行已在视野里，正该继续拉下一页把屏幕填满。
// 短列表不会因此无限请求——装配层在「本页没有新卡片」时会把 HasMore 关掉
// （见 main.go 的 setCards/added 与各 load 函数）。
//
// `LoadErr` 是这里的核心闸门：mygo 的翻页是在渲染里触发的，而渲染每帧都跑，
// 所以一次失败若不记下来，下一帧就会立刻重发，变成请求/提示风暴。
func canAutoLoadMore(l *List, first, last, rows int) bool {
	if !l.HasMore || l.Loading || l.LoadErr || rows <= 0 {
		return false
	}
	return last >= rows-1
}

// loadMoreRetry 是网格末尾的「加载失败，点击重试」行（原版
// .history-load-more-retry：整宽、rose 淡底 + rose 细边、13px #be123c）。
func (a *App) loadMoreRetry(l *List) {
	b := ui.ButtonBase().Key("list-load-retry").Style(style.Width(style.Fill), style.Height(38), style.Margin(10, 0, 4, 0), style.Radius(10), style.Align(style.Center), style.Justify(style.Center)).
		Label("加载失败，点击重试").Tooltip("加载失败，点击重试")
	// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
	b.Style(style.Background(style.Hex("#f43f5e").Alpha(0.06)), style.BorderWidth(1), style.BorderColor(style.Hex("#f43f5e").Alpha(0.20)))
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if elHovered(b, "drawer.go:1525") {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		b.Style(style.Background(style.Hex("#f43f5e").Alpha(0.12)))
	}
	b.Children(func() {
		// TODO(mygo 1.0): .TextColor(a.Theme.text(style.Hex("#be123c"))) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text("加载失败，点击重试").Style(style.FontSize(13), style.TextColor(a.Theme.text(style.Hex("#be123c"))))
	})
	// 加载中不重复触发；点一次清掉错误态再重试（同原版按钮）。
	// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
	b.OnClick(func() {

		if !l.Loading {
			l.LoadErr = false
			// 用户明确点了重试：把「一次到底只翻一页」的闩锁也松开，这一页
			// 成功后仍停在底部时按正常规则重新判断（否则重试成功也会被闩锁挡住）。
			l.autoLoadLatched = false
			if a.Act.LoadMore != nil {
				a.Act.LoadMore()
			}

		}

	})
}

// initialCardRows 是列表还没布局过时预取的初始行数。一屏约放 5 行（1400×900
// 抽屉展开后），给 6 留点余量。
const initialCardRows = 6

// TODO(mygo 1.0): ui.ListState is gone: List takes items, a key and a row function; selection is a *ui.Signal[K] or a *ui.Set[K]
// prefetchCardCovers 只给可见行（外加几行 overscan）的卡片请求封面，
// 同时把上一帧预取、本帧已滚出窗口的封面请求取消（原版浏览器对滚出
// loading=lazy 视口的图取消加载；见 imagecache.Cancel —— 只退排队的，
// 已在途的照常入库，将来滚回来直接命中）。
//
// 从前 renderCard 在构建时直接 Bitmap()：而 mygo 的 List 在行高还没量到之前，
// 用主题 Space(8)（默认 Spacing 4 → 32px）当估计（mygo ui/list.go:381 的
// heights.def），所以抽屉刚开、一屏实际只放得下 ~5 行时，它会先建 30+ 行，
// 于是一次请求 90+ 张封面并立刻并发 decode/上传。这里把「请求」和「构建」拆开：
// 构建只 Get（读缓存），请求只按上一帧的可见窗口发。首帧还没布局
// （Visible 返回 0,-1）时只预取头几行，绝不铺开屏外的图。
//
// 可见行先 Touch 再 Bitmap：抓取队列优先服务当前可见的图，滚动时新可见的
// 卡片不会被先到的屏外预取插队（原版浏览器 loading=lazy 的可见优先语义）。
func (a *App) prefetchCardCovers(st *listState, gate *prefetchGate, cards []Card, cols int) {
	a.prefetchWindowCovers(st, gate, len(cards), cols,
		func(i int) string { return cards[i].Cover })
}

// TODO(mygo 1.0): ui.ListState is gone: List takes items, a key and a row function; selection is a *ui.Signal[K] or a *ui.Set[K]
// prefetchPartCovers 是选集网格版的封面预取（同一套窗口，封面地址走 partCover）。
func (a *App) prefetchPartCovers(st *listState, gate *prefetchGate, parts []Part, cols int) {
	a.prefetchWindowCovers(st, gate, len(parts), cols,
		func(i int) string { return a.partCover(parts[i]) })
}

// TODO(mygo 1.0): ui.ListState is gone: List takes items, a key and a row function; selection is a *ui.Signal[K] or a *ui.Set[K]
// prefetchWindowCovers 是两个网格预取的公共实现：本帧窗口内的图 Touch（可见
// 行）+ Bitmap（发起/命中），上一帧在窗口内、本帧已滚出的 Cancel 退队。
// cols 是这一帧的网格列数（见 gridColsFor）——行→卡片下标的换算必须与
// cardGrid / partsGrid 的构建用同一个值，否则窄窗下预取窗口会错位。
//
// gate 非 nil 时只在窗口连续两帧一致后发请求：快速滚动期间只 Touch/Cancel，
// 不把途经的每一屏都排进抓取队列（慢网下这些请求会把可见图堵在 16 个并发
// 名额后面，滚停后才一张张回来，表现为「图片疯狂闪动加载」）。gate 为 nil
// 是给单测直接调用预取算法的路径（不做节流）。
func (a *App) prefetchWindowCovers(st *listState, gate *prefetchGate, n, cols int, cover func(int) string) {
	// 1.0：这里不再需要窗口上下文（请求下一帧改由 OnFrame 的每帧重建承担），
	// 因此单测可以直接调用这套算法。
	first, last := prefetchWindow(st, n, cols)
	prevFirst, prevLast := 0, 0
	if gate != nil {
		prevFirst, prevLast = gate.previous()
	}
	visFirst, visLast := visibleCards(st, n, cols)
	for i := visFirst; i < visLast; i++ {
		a.Images.Touch(cover(i), imagecache.WidthCard)
	}
	stable := gate == nil || gate.stable(first, last)
	a.framePending = a.framePending || !stable
	if stable {
		for i := first; i < last; i++ {
			a.Images.Bitmap(cover(i), imagecache.WidthCard)
		}
	}
	// 滚出窗口的请求始终取消（包括滚动中）：只遍历**上一帧预取窗口**，
	// 不再每帧扫 N 张卡。选集抽屉可能有上千个分 P，旧写法展开时每帧
	// 都要对全部 N 做一次 Cancel/封面地址计算，正是展开卡顿的来源之一。
	if gate == nil {
		a.cancelOffscreen(n, first, last, cover)
	} else {
		a.cancelRange(n, prevFirst, prevLast, first, last, cover)
	}
}

// cancelOffscreen 把滚出预取窗口的封面请求退队。窗口为空（len==0）时视为
// 「没有请求过」，不取消 —— 切抽屉/换列表的空窗口一帧里所有封面都会被退，
// 而新列表的 Bitmap 还没来得及发。
func (a *App) cancelOffscreen(n, first, last int, cover func(int) string) {
	if n == 0 || last <= first {
		return
	}
	for i := 0; i < n; i++ {
		if i < first || i >= last {
			a.Images.Cancel(cover(i), imagecache.WidthCard)
		}
	}
}

// cancelRange 只取消上一个预取窗口里、已经离开新窗口的请求。
func (a *App) cancelRange(n, prevFirst, prevLast, first, last int, cover func(int) string) {
	for i := prevFirst; i < prevLast && i < n; i++ {
		if i < first || i >= last {
			a.Images.Cancel(cover(i), imagecache.WidthCard)
		}
	}
}

// TODO(mygo 1.0): ui.ListState is gone: List takes items, a key and a row function; selection is a *ui.Signal[K] or a *ui.Set[K]
// visibleCards 把上一帧的可见**行**换算成卡片下标区间 [first, last)。
// 未布局过（Visible 返回 0,-1）时按初始几行算。
func visibleCards(st *listState, n, cols int) (first, last int) {
	firstRow, lastRow := st.Visible()
	if lastRow < firstRow {
		firstRow, lastRow = 0, initialCardRows-2
	}
	return min(n, max(0, firstRow)*cols), min(n, (lastRow+1)*cols)
}

// TODO(mygo 1.0): ui.ListState is gone: List takes items, a key and a row function; selection is a *ui.Signal[K] or a *ui.Set[K]
// prefetchWindow 返回网格列表应当预取的卡片下标区间 [first, last)。
// 未布局（Visible 返回 0,-1）时只覆盖初始几行；布局后覆盖可见行上下各一行。
func prefetchWindow(st *listState, n, cols int) (first, last int) {
	firstRow, lastRow := st.Visible()
	if lastRow < firstRow {
		// 还没布局过：只预取预估的首屏。lastRow 是闭区间上界。
		firstRow, lastRow = 0, initialCardRows-1
	}
	first = max(0, firstRow-1) * cols
	last = min(n, (lastRow+2)*cols)
	return first, last
}

// skeletonItems 是骨架屏占位卡的总数。原版 ListSkeleton 的 `rows` 默认 6，
// 三个调用点（searchList / collectList / recommendList）都用默认值，即**固定
// 6 张**——不是「按列数铺满行数」。所以三列时是 2 排、两列时是 3 排；此前原生版
// 写死 `for row := 0; row < 3`，宽窗（≥640 三列）下多铺了一整排（9 张 vs 原版 6 张）。
const skeletonItems = 6

// skeletonDrawers 是原版 ListSkeleton 的**调用点**：searchList / collectList /
// recommendList（main:src/components/listSkeleton.tsx 只被这三个文件 import）。
// 其余卡片网格抽屉（动态 feed / 历史 history / UP 空间 up / 合集 series）首载
// 渲染的是空网格，不铺骨架屏。键与 Sections / DrawerSearch 同源。
var skeletonDrawers = map[string]bool{
	DrawerSearch: true, // searchList
	"favorite":   true, // collectList
	"popular":    true, // recommendList（热门与推荐）
}

// skeletonFor 报告某个抽屉首载是否该铺骨架屏（原版 ListSkeleton 的调用点）。
func skeletonFor(drawer string) bool { return skeletonDrawers[drawer] }

// skeletonRows 返回骨架屏的行数：把 skeletonItems 张卡按 cols 张一排铺开。
func skeletonRows(winW float32) int {
	cols := gridColsFor(winW)
	return (skeletonItems + cols - 1) / cols
}

// skeletonEase 是原版 `.list-skeleton-item { animation: list-skeleton-pulse
// 1.4s ease-in-out infinite }` 的 CSS 曲线。CSS 的 `ease-in-out` 是
// cubic-bezier(0.42, 0, 0.58, 1)；mygo 的 ui.EaseInOut 是标准三次 in-out，
// 与它在 1/8 周期处相差约 0.03 不透明度（0.578 vs 0.608）。直接用框架的
// CubicBezier 逐字对齐原版曲线。
var skeletonEase = ui.CubicBezier(0.42, 0, 0.58, 1)

// skeletonPulse 把一次脉冲周期里的线性进度（0→1）换算成骨架卡片的不透明度，
// 对齐原版 `.list-skeleton-item` 的 `animation: list-skeleton-pulse 1.4s
// ease-in-out infinite`：keyframes 0%/100% → .55、50% → 1，且分段走 CSS
// `ease-in-out`（所以是「缓入缓出的三角波」，不是线性三角波）。
func skeletonPulse(ph float64) float64 {
	tri := 1 - abs(2*ph-1) // 0 → 1 → 0 的三角波
	return 0.55 + 0.45*float64(skeletonEase(float32(tri)))
}

// skeletonGrid 是列表加载中的骨架屏（原版 ListSkeleton）：灰底占位卡片。
func (a *App) skeletonGrid() {
	// 原版 .list-skeleton-*：卡片底 rgba(255,255,255,.4)、封面 16:10 圆角 8、
	// 两行文本条（12px 圆角 6，第二行 60% 宽），opacity 1.4s 脉冲。
	cover := style.Hex("#64748b").Alpha(0.16)
	line := style.Hex("#64748b").Alpha(0.16)
	card := style.Hex("#ffffff").Alpha(0.40)
	// 骨架屏与真卡片共用同一个 sm 断点：.list-skeleton-grid 基线是
	// repeat(2, 1fr)，globals.css 单独写一条 @media (min-width: 640px) 才变三列。
	cols := gridColsFor(windowWidth())
	rows := skeletonRows(windowWidth())
	n := 0
	// 原版 `.list-skeleton-grid` 带 `aria-hidden="true"`（纯装饰，对读屏隐藏）。
	// mygo 没有 aria-hidden，但有等价的 `RoleNone`（“把元素本身从无障碍树里
	// 拿掉，保留子元素”）：骨架元素本来就都是无标签的裸 Box，子元素也不会被
	// 读屏播报，这里再显式给容器标一个装饰态。
	phase := loop("skeleton", 1400*time.Millisecond, ui.Linear)
	ui.Column().Style(style.Gap(8)).Role(ui.RoleNone).Children(func() {
		// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		for row := 0; row < rows; row++ {
			ui.Row().Style(style.Width(style.Fill), style.Gap(8), style.Align(style.Start)).Children(func() {
				for j := 0; j < cols && n < skeletonItems; j++ {
					n++
					// 原版是 1.4s 的 opacity 脉冲（.list-skeleton-pulse：
					// 0.55 ↔ 1，ease-in-out）。LiveOpacity 直接跟 Loop 相位，
					// 中间帧只重绘不重建整棵主窗。
					// TODO(mygo 1.0): .Background(card) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					item := ui.Column().Key(fmt.Sprintf("skel-%d-%d", row, j)).
						Style(style.Grow(1), style.Basis(0), style.Padding(8), style.Radius(12), style.Background(card), style.Gap(0))
					item.Style(ui.LiveOpacity(func() float32 {
						return float32(skeletonPulse(float64(phase.Get())))
					}))
					item.Children(func() {
						// TODO(mygo 1.0): .Background(cover) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Box().Style(style.Width(style.Fill), style.AspectRatio(16.0/10.0), style.Radius(8), style.Background(cover))
						// TODO(mygo 1.0): .Background(line) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Box().Style(style.Width(style.Fill), style.Height(12), style.Margin(8, 0, 0, 0), style.Radius(6), style.Background(line))
						// TODO(mygo 1.0): .Background(line) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Box().Style(style.Width(style.Percent(60)), style.Height(12), style.Margin(8, 0, 0, 0), style.Radius(6), style.Background(line))
					})
				}
			})
		}
	})
}

// emptyHint 是列表为空时的提示。需要登录的分区（以及「推荐」这种未登录必空的 tab）
// 提示去登录，而不是让用户看白屏。
func (a *App) emptyHint() string {
	if a.needsLogin() {
		return "这个分区需要登录，点右上角头像扫码登录"
	}
	// 空态文案对齐原版各列表组件。
	switch a.Drawer {
	case DrawerSearch:
		return "没有找到相关视频"
	}
	if s := a.CurrentSection(); s.Key == a.Drawer {
		switch a.Drawer {
		case "favorite":
			return "暂无收藏内容"
		case "feed":
			return "暂无动态内容"
		case "history":
			if a.HistTab == HistWatchLater {
				return "暂无稍后再看视频"
			}
			return "暂无观看历史"
		case "popular":
			if a.RecTab == RecRecommend {
				return "暂无推荐内容"
			}
			return "暂无热门内容"
		}
	}
	if a.Drawer == DrawerUp {
		if a.UpTab == UpTabSeries {
			return "暂无合集视频"
		}
		return "该UP主暂无视频"
	}
	// 点进某个合集后的空态（原版 seriesList 的 role="status" 文案）——
	// 此前漏了这一支，回落到通用「没有内容」。
	if a.Drawer == DrawerSeries {
		return "暂无合集视频"
	}
	return "没有内容"
}

// needsLogin 返回当前抽屉的内容是否因为未登录而拿不到。
func (a *App) needsLogin() bool {
	if a.LoggedIn {
		return false
	}
	switch a.Drawer {
	case DrawerSearch:
		return false
	case "popular":
		// 热门不需要登录；推荐接口未登录时返回空。
		return a.RecTab == RecRecommend
	case DrawerUp:
		// UP 主的视频列表走动态接口、合集列表接口都要登录，未登录时拿不到。
		return true
	}
	return a.CurrentSection().NeedLogin
}

// cardElementKey 是卡片的稳定身份：只用 Bvid，绝不带 index。列表超过
// maxRetainedCards 后每次翻页都会从头部裁掉一页，同一个视频的 index 会变；
// 带 index 的 key 会让整屏卡片在每页加载时被判定为「新元素」重新挂载，
// 用户看到的就是快速滚动到八九页后卡片闪烁/重排。没有 Bvid 的占位项才退回
// index。
func cardElementKey(index int, bvid string) string {
	if bvid != "" {
		return "card-" + bvid
	}
	return fmt.Sprintf("card-%d", index)
}

// card 是一张列表卡片：封面 + 时长角标 + 标题 + meta 行（原版 ListCard）。
func (a *App) card(index int) {
	l := a.list()
	// 退场/清空时列表可能已换成空表（甚至没有表），而行回调还拿着上一帧的
	// 行号：越界就画一张空占位，别 panic。
	if l == nil || index < 0 || index >= len(l.Cards) {
		ui.Box().Style(style.Grow(1), style.Basis(0))
		return
	}
	card := l.Cards[index]
	// bvid 单独取出来：下面的 Cover2 闭包只能捕获它，**别捕获 card 本身**。
	// 捕获整张卡会让 Card（~340 字节，11 个 string + 一个 Track）逃逸到堆上，
	// 而卡片是每帧每张都重建的（无头 profile 里这一行占总分配量 ~9%）。
	bvid := card.Bvid
	playing := a.Current() != nil && bvid != "" && a.Current().Bvid == bvid
	spec := cardSpec{
		Key:      cardElementKey(index, bvid),
		Cover:    card.Cover,
		Title:    card.Title,
		Badge:    card.Badge,
		Duration: card.Duration,
		Active:   playing,
		Playing:  playing,
		Lazy:     true,
		// 三列比例：作者 40% / 播放量 30% / 发布时间 30%；卡片窄了从末尾
		// 依次隐藏（阈值与原版的容器查询一致）。
		Fields: [cardFieldsMax]cardField{
			{Kind: fieldAuthor, Text: card.Up},
			{Kind: fieldViews, Text: card.Views, DanmakuIcon: card.ViewsDanmaku},
			{Kind: fieldPubdate, Text: card.Pubdate},
			{Kind: fieldExtra, Text: card.Extra},
		},
		NFields: cardFieldsMax,
		OnClick: func() {
			// 与原版一致：点卡片只是打开选集面板，不直接起播。
			if a.Act.OpenCard != nil {
				a.Act.OpenCard(index)
			}
		},
	}
	// 「稍后再看」列表在封面上多一个移除键（原版 historyList）。
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if a.Drawer == "history" && a.HistTab == HistWatchLater && card.Track.Aid != 0 {
		aid := card.Track.Aid
		spec.Cover2 = func() {
			// 请求中的置灰防连点（原版 pendingAids）。
			pending := a.WLRemovePending != nil && a.WLRemovePending[aid]
			b := ui.ButtonBase().Key("wl-remove-"+bvid).
				Style(style.Width(wlRemoveSize), style.Height(wlRemoveSize), style.Radius(wlRemoveRadius), style.Align(style.Center), style.Justify(style.Center)).Label("从稍后再看移除").Tooltip("从稍后再看移除")
			// 原版 .watchlater-remove-btn:disabled 是 opacity .55（绝对值）。mygo
			// 0.8.0 的 `DimDisabled(false)` 关掉框架对禁用节点的减半，所以可以真正
			// 用框架的 Disabled（此前 .55 会被压到 .275、补不回来，只能自己挡
			// 交互，见 disabled.go 的总说明）。
			// 原版 .watchlater-remove-btn:disabled 同时把 transform 归零，所以
			// 悬停放大在请求中也关掉。
			// TODO(mygo 1.0): .Top is an attribute now: put s.Top(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Right is an attribute now: put s.Right(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Absolute is an attribute now: put s.Position(s.Absolute) in the element's Style, given a signal or a function of the state
			b.Style(style.Position(style.Absolute), style.Right(wlRemoveInset), style.Top(wlRemoveInset))
			setDisabledOpacity(b, pending, wlRemoveOpacity(pending))
			// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
			b.Style(style.Background(wlRemoveFill(elHovered(b, "drawer.go:1883") && !pending)), style.BorderWidth(1), style.BorderColor(wlRemoveBorder()))
			// 原版 `.watchlater-remove-btn:focus-visible`：`outline: 2px solid
			// rgba(14,165,233,.62); outline-offset: 2px`。
			focusOutline(b, wlRemoveRadius, focusSky62)
			// 悬停放大 1.04（原版 :hover transform: scale(1.04)）；禁用时不放大。
			// TODO(mygo 1.0): transforms are attributes in 1.0 (s.X, s.Y, s.Scale, s.Rotate…, or s.Pose(s.Transform{…})), animated with ui.Animate(…); ui.Transforms([]s.Transform{…}) composes them in the order given, as the calls did
			// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
			animatePose(b, "drawer.go:1891", style.Transform{Scale: wlRemoveScale(elHovered(b, "drawer.go:1891") && !pending)},
				ui.Animation{Duration: 160 * time.Millisecond, Ease: ui.EaseOut})
			b.Children(func() {
				// TODO(mygo 1.0): .TextColor(a.Theme.text(wlRemoveInk(b.Hovered()))) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
				ui.Icon(iconClose).Style(style.Width(wlRemoveIconSize), style.Height(wlRemoveIconSize), style.TextColor(a.Theme.text(wlRemoveInk(elHovered(b, "drawer.go:1896")))))
			})
			// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
			b.OnClick(func() {

				if !pending && a.Act.RemoveWatchLater != nil {
					a.Act.RemoveWatchLater(aid)

				}

			})
		}
	}
	a.renderCard(spec)
}

// cardFieldKind 是卡片 meta 行的字段类型。它决定列的比例 / 伸展 / 对齐与
// 窄卡隐藏阈值——这些全部对齐原版 globals.css 的 .card-meta-field.is-* 规则。
type cardFieldKind string

const (
	fieldAuthor   cardFieldKind = "author"
	fieldViews    cardFieldKind = "views"
	fieldPubdate  cardFieldKind = "pubdate"
	fieldDuration cardFieldKind = "duration"
	fieldExtra    cardFieldKind = "extra"
)

// cardField 是卡片 meta 行里的一个字段。
type cardField struct {
	Kind cardFieldKind
	Text string
	// DanmakuIcon 为真表示这是「播放量缺失、用弹幕数顶上」的回退，前导图标
	// 用评论图标（原版 viewsMetaField 的语义）。仅 views 字段有意义。
	DanmakuIcon bool
}

// fieldStyle 返回某类字段的列样式，取自原版 globals.css：
//
//	author   40% / grow 4 / 左对齐 / 永不隐藏
//	views    30% / grow 3 / 右对齐 / 窄于 150 隐藏
//	pubdate  30% / grow 4 / 右对齐 / 窄于 200 隐藏（剩余宽可「借」给日期）
//	duration 30% / grow 3 / 右对齐 / 窄于 240 隐藏
//	extra    30% / grow 3 / 右对齐 / 窄于 260 隐藏
func fieldStyle(kind cardFieldKind) (basis, grow, minW float32, align style.Alignment) {
	switch kind {
	case fieldAuthor:
		return 40, 4, 0, style.Start
	case fieldViews:
		return 30, 3, 150, style.End
	case fieldPubdate:
		return 30, 4, 200, style.End
	case fieldDuration:
		return 30, 3, 240, style.End
	case fieldExtra:
		return 30, 3, 260, style.End
	}
	return 30, 3, 0, style.End
}

// resolveFieldWidths 按 flex（basis% + grow 分配剩余空间）算出每个字段的
// 实际列宽，供发布时间的「按实测宽度降级」使用。被隐藏的字段宽度为 0。
func resolveFieldWidths(fields []cardField, rowW float32) []float32 {
	widths := make([]float32, len(fields))
	var basisSum, growSum float32
	for i, f := range fields {
		if f.Text == "" {
			continue
		}
		basis, grow, minW, _ := fieldStyle(f.Kind)
		if rowW < minW {
			continue
		}
		w := rowW * basis / 100
		widths[i] = w
		basisSum += w
		growSum += grow
	}
	free := rowW - basisSum
	if free > 0 && growSum > 0 {
		for i, f := range fields {
			if widths[i] == 0 {
				continue
			}
			_, grow, _, _ := fieldStyle(f.Kind)
			widths[i] += free * grow / growSum
		}
		return widths
	}
	if free < 0 {
		// 四列时 basis 之和 130% > 行宽：CSS flex-shrink 按 basis 比例收缩（
		// 各列 shrink=1、min-width:0）到恰好填满行宽。
		var shrinkSum float32
		for _, w := range widths {
			shrinkSum += w
		}
		if shrinkSum > 0 {
			for i := range widths {
				widths[i] *= rowW / shrinkSum
			}
		}
	}
	return widths
}

// cardFieldsMax 是卡片 meta 行的字段上限（作者 / 播放量 / 发布时间 / 附加）。
const cardFieldsMax = 4

// cardSpec 是一张列表卡片的内容。
type cardSpec struct {
	Key   string
	Cover string
	Title string
	// Badge 是标题前的小胶囊（原版 feedList 的 titlePrefix，如「充电专属」）；
	// 空则不画。
	Badge    string
	Duration string
	// Fields 是 meta 行的字段（最多 4 个，见 cardFieldsMax），NFields 是实际
	// 用了几个。用内联数组而不是切片：cardSpec 里存着闭包、必然逃逸到堆上，
	// 切片字段会为**每张卡每帧**多分配一次底层数组（无头 profile 里占 ~9%），
	// 而数组是 spec 自己的内存，不额外分配。
	Fields  [cardFieldsMax]cardField
	NFields int
	// Active 表示「正在播放」：蓝 Tint + 2px 蓝边。
	Active  bool
	Playing bool
	// Cover2 是叠在封面上的附加内容（添加键、移除键…）。
	Cover2  func()
	OnClick func()
	// Lazy 为真时只读缓存、不发起抓取：封面由调用方按可见窗口预取
	//（虚拟化卡片网格 / 选集网格）。非虚拟化的短列表（播放列表）为假，
	// 它们每帧都建全部卡片，直接请求就行。
	Lazy bool
}

// cardHoverSlop 是卡片「已经悬停」后允许指针离开盒子的余量（DIP）。悬停时
// 卡片上浮 3px，指针停在底边时盒子抬走后指针就落到盒外；没有这段迟滞，
// Hovered() 会在 true/false 之间反复跳，卡片跟着上浮/回落，看起来像被反复
// 抽出。取 6：大于 3px 的位移，又小于网格 8px 的行间距，不会误命中邻卡。
const cardHoverSlop float32 = 6

// cardHoverIntent 计算卡片这一帧是否按悬停态渲染。进入悬停仍要求指针真的
// 在盒内（actual）；只有已经悬停的卡（latched）才享受 cardHoverSlop 的
// 离开余量。这样指针停在底边时上浮不会把 hover 自己踢掉，而指针真正移开
// 后也不会因为卡片回落又再次命中 —— 两个方向都不会来回抖。
//
// x/y 是指针在卡片局部坐标里的位置，w/h 是卡片盒尺寸。纯函数便于单测。
func cardHoverIntent(actual, latched bool, x, y, w, h float32) (hovered, latch bool) {
	if actual {
		return true, true
	}
	if !latched {
		return false, false
	}
	if x >= -cardHoverSlop && x <= w+cardHoverSlop &&
		y >= -cardHoverSlop && y <= h+cardHoverSlop {
		return true, true
	}
	return false, false
}

// cardHovered 是 cardHoverIntent 的每帧接线：只有已悬停的卡才读指针局部
// 坐标，未悬停的卡仍只看 Hovered()，不会让整网格都挂 PointerPosition。
func (a *App) cardHovered(box ui.Element, key string) bool {
	// 1.0 的 OnHover 在每帧重建下到达时机不可靠（引擎的 rehover 在帧尾，
	// 构建读的是上一帧的旧值）：改为按**指针位置 + 卡片上一帧布局出的矩形**
	// 判。矩形由 Ref 记下来（Ref 的元素跨帧复用，Bounds 是上一次布局的结果）。
	b := a.cardRect(key)
	if b.W <= 0 || b.H <= 0 {
		// 还没布局过：先按引擎的悬停（真机上首帧也正常），退化回老逻辑。
		if elHovered(box, "drawer.go:2056") {
			a.cardHoverKey = key
			return true
		}
		return false
	}
	px, _ := ui.Pointer()
	if b.X > px.X || b.Y > px.Y || b.X+b.W < px.X || b.Y+b.H < px.Y {
		if a.cardHoverKey == key {
			a.cardHoverKey = ""
		}
		return false
	}
	a.cardHoverKey = key
	return true
}

// cardRect 返回 key 对应卡片上一帧布局出的矩形（Ref 的 Bounds）。
func (a *App) cardRect(key string) ui.Rect {
	if a.cardRects == nil {
		return ui.Rect{}
	}
	el := a.cardRects[key]
	return el.Bounds()
}

// renderCard 画一张列表卡片。
//
// 搜索结果 / 推荐 / 收藏 / 稍后再看 / UP 空间 / **选集**……全走这一套：
// 原版就是一个 ListCard 组件，各列表只传不同的 fields 与 coverChildren。
// 之前选集自己另写了一份（padding 6、圆角 8、封面 16:9），和别的列表对
// 不上 —— 现在合成一份，样式不再碎片化。
// 卡片页脚（原版 `[data-slot="footer"]`）里两条文本的行盒：标题是 HeroUI 的
// text-small（14px / 20px 行高），meta 行是 Tailwind 的 text-xs（12px / 16px
// 行高）。框架的自然行盒分别是 22 / 18（≈1.5× 字号），页脚因此比原版高 4px、
// 每张卡都偏高。用显式盒高 + 字形上移压回原版（见 linebox.go 的 textSmLH /
// textXsLH）。
// cardFooterBG 是卡片页脚的洗色：原版 `[data-slot="footer"]` 的
// `background: rgba(255,255,255,.22) !important`；悬停时该元素随
// `--hover-strength=1` 涨到 `.22 + 1×.14 = .36`。此前误写成 .12（漏了
// 一位），页脚比原版暗一档。
func cardFooterBG(hovered bool) style.Color {
	if hovered {
		return style.Hex("#ffffff").Alpha(0.36)
	}
	return style.Hex("#ffffff").Alpha(0.22)
}

// cardHoverAttrs 是卡片常态 ↔ 悬停按 k 插值出的底色 / 描边 / 投影（原版
// transition: border-color .16s ease, box-shadow .16s ease）。k=0 时逐值与
// 常态完全相等，k=1 时与悬停态完全相等；环影只在悬停侧挂上。
func cardHoverAttrs(t Theme, k float32) style.Attr {
	bg := style.Background(t.Glass.Mix(t.GlassHover, k))
	border := style.BorderColor(t.GlassBorder.Mix(style.Hex("#0369a1").Alpha(0.60), k))
	s1 := style.Shadow(style.BoxShadow{X: 0, Y: 1, Blur: 1 - k, Spread: 0, Color: t.Highlight.Mix(style.Hex("#ffffff").Alpha(0.80), k), Inset: true})
	s2 := style.Shadow(style.BoxShadow{X: 0, Y: -1, Blur: 1, Spread: 0, Color: style.Hex("#0f172a").Alpha(0.04 * (1 - k)), Inset: true})
	s3 := style.Shadow(style.BoxShadow{X: 0, Y: 4 + 6*k, Blur: 12 + 16*k, Spread: 0, Color: style.Hex("#0f172a").Alpha(0.04 + 0.08*k)})
	if k > 0.002 {
		return style.Of(bg, style.BorderWidth(1), border, s1, s2, s3,
			style.Shadow(style.BoxShadow{X: 0, Y: 0, Blur: 0, Spread: 2 * k, Color: t.Blue.Alpha(0.20 * k)}))
	}
	return style.Of(bg, style.BorderWidth(1), border, s1, s2, s3)
}

// cardTitleBadgeRadius 是卡片标题前胶囊的圆角（原版 feedList.tsx 的
// titlePrefix span 是 `rounded-lg` = 8px）。
//
// 上下内边距不再是常量：胶囊里是中文，行盒由回退字体决定，写死 py-0.5 的 2px
// 会让字形贴在下沿（见 renderCard 里的 badgeShift）。
const cardTitleBadgeRadius float32 = 8

func (a *App) renderCard(spec cardSpec) {
	if a.cardRects == nil {
		a.cardRects = map[string]ui.Element{}
		a.cardRectUsed = map[string]bool{}
	}
	a.cardRectUsed[spec.Key] = true
	box := ui.Column().Key(spec.Key)
	// Ref 记下这张卡的句柄：下一帧的 cardHovered 用它的 Bounds（上一帧布局
	// 出的矩形）按指针位置判悬停。
	// Ref 需要元素的可寻址句柄：先放到局部变量再存进 map。
	ref := a.cardRects[spec.Key]
	box.Ref(&ref)
	a.cardRects[spec.Key] = ref
	box = box.Style(style.Grow(1), style.Basis(0), style.Radius(12), style.Overflow(style.Clip))
	t := a.Theme
	// 原版抽屉卡片（globals.css 的 [role=button][class*=bg-content]）：
	// 圆角 12、半透明填充（近似玻璃底）、封面通栏（.img-container 高 100）、
	// 页脚另有一层浅底。
	// 滚动锁：滚动进行中把 hover 视觉一起冻住，而不只是锁上浮位移。
	// 每帧都要在算 hover 之前定下（比较 renderCard 内的 lift/glow 也用它）。
	locked := a.scrollHoldHeld
	// 卡片是**半透明填充**，不是真玻璃（每张卡一次 backdrop 重算）。
	//
	// 原版 globals.css `[data-slot="wrapper"] [role="button"][class*="bg-content"]`
	// 用的是 `background: var(--glass-bg)`（半透明白 0.24）+ 1px 玻璃边 +
	// inset 高光/内影 + 小投影，**整条规则里没有 backdrop-filter**——卡片浮在抽屉
	// 面板（面板才是有 backdrop-filter 的真玻璃）的模糊之上。
	// 之前这里误用了框架的 `glass.Glass{}`（Backdrop 后处理）：每张可见卡都多出
	// 一次 backdrop 采样/模糊（macOS 上每次一个 render pass + 目标 reload），
	// 一屏 12 张卡就是 12 次——这是抽屉滚动/入场卡顿的主要来源（实测抽屉帧的
	// Backdrop 效果 24 个里 12 个来自卡片）。改回原版的填充近似后与抽屉面板的
	// 模糊叠一起，观感一致而少 12 次 backdrop 重算。
	//
	// hover 在滚动中冻结：ui.List 滚动时卡片在指针下滑过，box.Hovered() 会
	// 在相邻卡片之间来回跳，底/边/页脚洗色每帧翻转——用户看到的就是「选中
	// 抖动」。锁定期间一律按常态渲染（在播卡片的 Active 态与指针无关，照旧）。
	hovered := a.cardHovered(box, spec.Key) && !locked
	if hovered {
		a.hoverChannels.Add(1)
	}
	// 滚动锁期间只让「进入滚动前最后悬停的那张卡」把悬停色/上浮收回去：
	// 其它卡不重建通道，一屏十几张卡的开销不变；被锁住的那张不会从
	// 悬停态硬切回常态。
	settling := locked && a.cardGlowKey == spec.Key
	// 按下态：原版 `[data-slot="wrapper"] [role="button"][class*="bg-content"]:active`
	// （globals.css:4138）排在悬停规则之后、同为 !important，所以**整组替换**
	// 悬停的底/影；描边不动（保留悬停那条蓝边；在播卡片的 2px 蓝边也保留）。
	// 原版按下时整卡 translateY(0) + scale(.985)：上浮归零、按进去半毫米。
	// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
	pressed := elPressed(box, "drawer.go:2139") && !locked
	switch {
	case t.Mode == "dark" && pressed:
		// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		box.Style(style.Background(t.GlassActive), style.BorderWidth(pick[float32](spec.Active, 2, 1)), style.BorderColor(t.Blue))
	case pressed:
		pp := cardPressPaintFor()
		// TODO(mygo 1.0): .LinearGradient is an attribute now: put ui.GradientFill(…) in the element's Style, given a signal or a function of the state
		box.Style(ui.GradientFill(cardPressGradient()))
		if spec.Active {
			// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
			box.Style(style.BorderWidth(2), style.BorderColor(style.Hex("#0284c7")))
		} else {
			// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
			box.Style(style.BorderWidth(1), style.BorderColor(style.Hex("#0369a1").Alpha(0.60)))
		}
		// TODO(mygo 1.0): .Shadow is an attribute now: put s.Shadow(s.BoxShadow{X, Y, Blur, Spread, Color}) in the element's Style, given a signal or a function of the state; an element's shadows, outer and inset, are one s.Shadow(first, more…), in their order
		// TODO(mygo 1.0): .InsetShadow is an attribute now: put s.Shadow(s.BoxShadow{X, Y, Blur, Spread, Color, Inset: true}) in the element's Style, given a signal or a function of the state; an element's shadows, outer and inset, are one s.Shadow(first, more…), in their order
		box.Style(style.Shadow(style.BoxShadow{X: 0, Y: 1, Blur: 0, Spread: 0, Color: pp.Inset, Inset: true}), style.Shadow(style.BoxShadow{X: 0, Y: 0, Blur: 0, Spread: 2, Color: pp.Ring}), style.Shadow(style.BoxShadow{X: 0, Y: 4, Blur: 12, Spread: 0, Color: pp.Shadow}))
	case spec.Active:
		// 原版选集卡片的在播态就是 border-2 border-[#0284c7]。
		// TODO(mygo 1.0): .Shadow is an attribute now: put s.Shadow(s.BoxShadow{X, Y, Blur, Spread, Color}) in the element's Style, given a signal or a function of the state; an element's shadows, outer and inset, are one s.Shadow(first, more…), in their order
		// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		box.Style(style.Background(t.Blue.Alpha(0.22)), style.BorderWidth(2), style.BorderColor(style.Hex("#0284c7")), style.Shadow(style.BoxShadow{X: 0, Y: 10, Blur: 28, Spread: 0, Color: style.Hex("#0f172a").Alpha(0.12)}))
	default:
		// 常态与悬停态用**同一条**规则按 hoverK 插值：原版
		// `transition: border-color .16s ease, box-shadow .16s ease`
		// （globals.css:3657）与上浮的 transform 同一时长，此前底色/蓝边/投影
		// 是当帧硬切、只有上浮在动，指针进出时「影子先跳、卡片后浮」。
		//
		// 只挂**一条** float 通道（不是每张卡 5 条 AnimateColor）：整组取值都由
		// 它算出来，k=0 时逐值与旧常态完全相等（blur 1、暗内影 .04、无环影），
		// k=1 时逐值与旧悬停态完全相等。
		// 按下态不参与插值（k 的目标只看 hovered）：`:active` 整组替换悬停的
		// 底/影，松开后要立刻回到「已悬停」的样子，不能让 k 先被按下拽回 0。
		if !locked || settling {
			anim := cardLiftAnim
			if settling {
				anim = cardSettleAnim
			}
			// 悬停底色/描边/投影的过渡用 style.Dynamic 跟持久动画值：只重绘，
			// 不重建整窗。
			kAnim := a.paintAnim(box, "card-hover", "", pick(hovered, float32(1), float32(0)), anim)
			box.Style(style.Dynamic(func() style.Attr {
				return cardHoverAttrs(t, kAnim.Get())
			}))
		} else {
			box.Style(cardHoverAttrs(t, 0))
		}
	}
	// 悬停「抬起」：原版是 transform: translateY(-3px)，时长收到 30ms。
	// 在播卡片仍保持常驻上浮；滚动时锁住动画，停下当帧再恢复。
	// 其他悬停行为不变。
	// 滚动锁期间：在播卡片保持常驻上浮；进入滚动前最后悬停的那张卡把
	// 上浮收回到 0（不是当帧硬切）。其它卡不重建通道。
	if !locked || settling || spec.Active {
		lift := float32(0)
		if hovered || spec.Active {
			lift = -3
		}
		if pressed {
			// 原版按下态的 `transform: translateY(0) scale(.985)`。
			lift = 0
		}
		a.liftChannels.Add(1)
		// 按下缩放与上浮走同一条 ease；进入滚动的落定用更长的 120ms。
		// 姿势动画走 animatePose（style.Dynamic 跟持久动画值，只重绘）。
		anim := cardLiftAnim
		if settling {
			anim = cardSettleAnim
		}
		animatePose(box, "card-pose:"+spec.Key, style.Transform{
			Y:     lift,
			Scale: pick(pressed, cardPressScale, float32(1)),
		}, anim)
	}

	// 指针跟随光晕（原版卡片 ::before 的径向高光，跟着鼠标走）。只给被悬停
	// 的那张挂上：PointerPosition 会让引擎在指针每次移动时补帧，全网格都挂就
	// 成了「鼠标一动重建整窗」。按下态还要叠原版 :active 背景的两个固定径向。
	// 指针离开后不是当帧抹掉：原版那层有 `transition: opacity .12s ease`，由
	// cardGlowLayer 记住离开时的圆心、渐隐 120ms（ReduceMotion 下直接不画）。
	// 滚动锁期间也调用：只让最后悬停的那张卡把光晕按 120ms 渐隐，不再
	// 跟随指针、也不给新卡挂层。这样进入滚动时不会瞬间抹掉光晕。
	a.cardGlowLayer(box, spec.Key, hovered, pressed, locked)

	box.Children(func() {
		// 封面：通栏、固定 100px（原版 .img-container / .c-cover）。
		// 封面自己带一圈与卡片一致的圆角：mygo 只让**最内层** clip 在着色器里画
		// 圆角，外层圆角 clip 只按方形 scissor 裁。卡片不再挂 transform 之后，
		// 卡片的圆角 clip 不再走遮罩路径，若这里仍是方 clip，封面四角就会溢出
		// 卡片圆边（用户 2026-10 报的回归）。改成圆角 clip 后，封面由自己的
		// （最内层）clip 圆掉，与卡片 12px 圆角逐像素重合。
		// TODO(mygo 1.0): .Background(t.CoverPlaceholder()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(style.Width(style.Fill), style.Height(100), style.NoShrink(true), style.Background(t.CoverPlaceholder()), style.Overflow(style.Clip), style.Radius(12, 12, 0, 0)).Children(func() {
			bmp := a.Images.Get(spec.Cover, imagecache.WidthCard)
			if !spec.Lazy {
				bmp = a.Images.Bitmap(spec.Cover, imagecache.WidthCard)
			}
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if bmp != nil {
				ui.Image(bmp).Fit(ui.Cover).Style(style.Width(style.Fill), style.Height(style.Fill))
			} else if ph := placeholderCoverFor(t); ph != nil {
				// 原版 ListCard 的 RetryImg 是 `src={src || fallbackSrc}`：空封面
				// 也画 /cover.png（原版数据结构里 cover 可以是 ""，首帧未填充的
				// 卡片就是这种）。所以这里不再按 `spec.Cover != ""` 分岔，一律铺
				// 占位图 —— 解码好的真图下一帧盖掉，渐进式加载。
				ui.Image(ph).Fit(ui.Cover).Style(style.Width(style.Fill), style.Height(style.Fill))
			}
			// 时长角标（原版 .c-cover-duration）：右下贴角，左上圆角 5。
			// 原版 `font-size:11px; line-height:1.2; padding:2px 5px`（盒高
			// 2+13.2+2 = 17.2）。框架的自然行盒（11px = 17）下不去，角标会
			// 比原版高约 4px、盖住更多封面；用显式盒高 + 字形上移复现（见
			// linebox.go）。
			if spec.Duration != "" {
				dh, dsh := textLineBox(11, 1.2)
				numericText(spec.Duration).Style(style.FontSize(11), style.TextColor(style.Hex("#f8fafc")), style.Position(style.Absolute), style.Height(dh+4), style.Padding(2+dsh, 5, 2, 5), style.Radius(5, 0, 0, 0), style.Background(style.Hex("#0f172a").Alpha(0.68)), style.Right(0), style.Bottom(0))
			}
			if spec.Playing {
				a.playingBadge()
			}
			if spec.Cover2 != nil {
				spec.Cover2()
			}
		})

		// 页脚（原版 [data-slot=footer]）：px-2 py-1，白 .22 洗色 + 顶部一线
		// 分隔（白 .18），悬停时洗色涨到 .36。标题与 meta 行都按原版的行盒
		// （text-small 14/20、text-xs 12/16）压回原版高度。
		// TODO(mygo 1.0): .Background(t.glassVeil(cardFooterBG(hovered), "#1b2c43", 0.20)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .InsetShadow(style.Hex("#ffffff").Alpha(0.18)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Shadow(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Style(style.Width(style.Fill), style.Grow(1), style.Padding(4, 8), style.Background(t.glassVeil(cardFooterBG(hovered), "#1b2c43", 0.20)), style.Shadow(style.BoxShadow{X: 0, Y: 1, Blur: 0, Spread: 0, Color: style.Hex("#ffffff").Alpha(0.18), Inset: true})).
			Children(func() {
				th, tsh := textLineBox(14, textSmLH)
				// 原版标题：text-small（14）/ bold / 单行截断。
				// 有标题前胶囊时（原版 feedList 的 titlePrefix）把标题行换成
				// Row：胶囊在前（bg-red-400 / px-1 py-0.5 / rounded-lg /
				// text-white / mr-1），标题在后并占满剩余宽度。
				if spec.Badge != "" {
					ui.Row().Style(style.Width(style.Fill), style.Align(style.Center)).Children(func() {
						// 原版胶囊是 `py-0.5`（上下 2px）+ 行盒；mygo 这里是 border-box
						// 且盒高锁在标题行盒 th 上（胶囊是 inline span，内边距不撑高
						// 行盒，见 cardfooter_test.go 的 TestCardTitleBadgeLineBox）。
						//
						// 字形必须**上下居中**。原版是 inline span：行盒 20px，浏览器按
						// **字体自己的** ascent/descent 在行盒里做 half-leading。原生版
						// 此前写死 `Padding(cardTitleBadgePadY+tsh, …)`，那个 tsh 是**拉丁**
						// 字体的 half-leading，而徽标是中文（自然行盒 22 > 拉丁 20），
						// 于是字形被顶到胶囊下沿（用户 2026-11-11 报「标签文字没有上下
						// 居中」）。
						//
						// 这里按**这段文字实际的自然行盒**算 half-leading（中文用中文
						// 度量、拉丁用拉丁度量，见 linebox.go 的 halfLeading）：盒高仍是
						// 标题行盒 th，字形上下各留 (th − 自然行盒)/2。
						//
						// 再补一个负位移把字形往下压 1px：汉字的**墨迹**在行盒里并不居中
						// （字面框的下沿比 ascent 浅），按行盒居中后视觉上仍偏上。无头实测
						// 「合作 / 充电专属」上留白 4、下留白 2 —— 往下 1px 后 3 / 3。
						_, badgeShift := halfLeading(textLineBoxFor(spec.Badge, 14), th)
						badgeShift -= 1
						// TODO(mygo 1.0): .Height(th) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Padding(badgeShift) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(spec.Badge).Style(style.FontSize(14), style.FontWeight(700), style.TextColor(style.Hex("#ffffff")), style.Height(th), style.SingleLine(true), style.Padding(badgeShift, 4, 0, 4), style.Radius(cardTitleBadgeRadius), style.Background(style.Hex("#f87171")), style.Margin(0, 4, 0, 0), style.NoShrink(true))
						// TODO(mygo 1.0): .TextColor(t.Ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Height(th) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Padding(tsh) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(spec.Title).Style(style.FontSize(14), style.FontWeight(700), style.TextColor(t.Ink), style.SingleLine(true), style.Height(th), style.Padding(tsh, 0, 0, 0), style.Grow(1), style.MinWidth(0)).Tooltip(spec.Title)
					})
				} else {
					// TODO(mygo 1.0): .TextColor(t.Ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Height(th) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Padding(tsh) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(spec.Title).Style(style.FontSize(14), style.FontWeight(700), style.TextColor(t.Ink), style.SingleLine(true), style.Height(th), style.Padding(tsh, 0, 0, 0)).Tooltip(spec.Title)
				}
				ui.Box().Style(style.Width(style.Fill), style.Margin(4, 0, 0, 0)).Children(func() {
					a.cardMeta(spec.Key, spec.Fields[:spec.NFields])
				})
			})
	})
	// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
	box.OnClick(func() {

		if spec.OnClick != nil {
			spec.OnClick()

		}

	})
}

// cardMeta 是卡片的 meta 行（原版 CardMeta + globals.css 里的容器查询）。
//
// 列间距进列自身的左内边距（原版 `+ .card-meta-field { padding-left: 8px }`），
// 这样比例正好落在整行上。列比例 / 伸展 / 对齐 / 隐藏阈值均取自原版
// `.card-meta-field.is-*` 规则；播放量带前导图标；发布时间按**实测列宽**
// 在「具体 → 抽象」的形态阶梯里选第一个放得下的（原版轮 30 的 PubDateField）。
//
// 宽度取**上一帧的真实布局宽度**（Element.Bounds）；首帧还没有布局，
// 按窗口宽度估一个。
func (a *App) cardMeta(key string, fields []cardField) {
	row := ui.Row().Key(key+"-meta").Style(style.Width(style.Fill), style.Align(style.Center))
	w := row.Bounds().W
	if w <= 0 {
		w = estimateCardWidth()
	}
	widths := resolveFieldWidths(fields, w)
	now := time.Now()
	ink := style.Hex("#71717a") // 原版 text-default-500（zinc-500）
	// meta 行是 Tailwind 的 text-xs（12px / 16px 行高）：框架自然行盒 18，
	// 整行因此比原版高 2px（见 textXsLH / linebox.go）。
	mh, msh := textLineBox(12, textXsLH)
	row.Children(func() {
		first := true
		for i, f := range fields {
			if f.Text == "" {
				continue
			}
			basis, grow, minW, align := fieldStyle(f.Kind)
			if w < minW {
				continue
			}
			avail := widths[i]
			// TODO(mygo 1.0): .BasisPercent(basis) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Basis(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Grow(grow) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Grow(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			col := ui.Box().Style(style.Basis(style.Percent(basis)), style.Grow(grow), style.Shrink(1), style.MinWidth(0))
			if f.Kind == fieldAuthor {
				// 原版 .is-author 的 max-width: 40%：两列行里作者列不得超四成。
				// TODO(mygo 1.0): .MaxWidthPercent is an attribute now: put s.MaxWidth(…) in the element's Style, given a signal or a function of the state
				col.Style(style.MaxWidth(style.Percent(40)))
			}
			if !first {
				// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
				col.Style(style.Padding(0, 0, 0, 8))
				avail -= 8
			}
			first = false
			col.Children(func() {
				switch f.Kind {
				case fieldViews:
					icon := iconViews
					if f.DanmakuIcon {
						icon = iconDanmaku
					}
					ui.Row().Style(style.Width(style.Fill), style.Justify(style.End), style.Align(style.Center), style.Gap(2)).Children(func() {
						// 原版 .card-meta-field svg { opacity: .72 }。
						// TODO(mygo 1.0): .TextColor(a.Theme.text(ink.Alpha(0.72))) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Icon(icon).Style(style.Width(12), style.Height(12), style.TextColor(a.Theme.text(ink.Alpha(0.72))))
						// TODO(mygo 1.0): .TextColor(a.Theme.text(ink)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Height(mh) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Padding(msh) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(f.Text).Style(style.FontSize(12), style.TextColor(a.Theme.text(ink)), style.SingleLine(true), style.Height(mh), style.Padding(msh, 0, 0, 0))
					})
				case fieldPubdate:
					text := pubdateFit(f.Text, avail, now)
					// 原版 CardMeta 给发布时间加了 title tooltip（轮 28）：
					// 日期若被截，悬浮仍可看完整值。
					// TODO(mygo 1.0): .TextColor(a.Theme.text(ink)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Height(mh) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Padding(msh) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextAlign(align) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextAlign(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(text).Style(style.FontSize(12), style.TextColor(a.Theme.text(ink)), style.SingleLine(true), style.Height(mh), style.Padding(msh, 0, 0, 0), style.Width(style.Fill), style.TextAlign(align)).Tooltip(f.Text)
				default:
					// 原版 CardMeta 给作者名加了 title tooltip（轮 22）：
					// 窄卡片截断时悬浮显示完整名字。
					if f.Kind == fieldAuthor {
						// TODO(mygo 1.0): .TextColor(a.Theme.text(ink)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Height(mh) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Padding(msh) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextAlign(align) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextAlign(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(f.Text).Style(style.FontSize(12), style.TextColor(a.Theme.text(ink)), style.SingleLine(true), style.Height(mh), style.Padding(msh, 0, 0, 0), style.Width(style.Fill), style.TextAlign(align)).Tooltip(f.Text)
					} else {
						// TODO(mygo 1.0): .TextColor(a.Theme.text(ink)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Height(mh) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Padding(msh) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextAlign(align) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextAlign(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(f.Text).Style(style.FontSize(12), style.TextColor(a.Theme.text(ink)), style.SingleLine(true), style.Height(mh), style.Padding(msh, 0, 0, 0), style.Width(style.Fill), style.TextAlign(align))
					}
				}
			})
		}
	})
}

// pubdateFit 在发布时间形态阶梯里挑第一个**实测宽度**放得下的形态
// （原版 PubDateField 的降级）。avail 是该列的可用文本宽。
func pubdateFit(value string, avail float32, now time.Time) string {
	cands := pubdateCandidates(value, now)
	if len(cands) <= 1 {
		return value
	}
	return pickDateForm(cands, func(s string) bool {
		return ui.ShapeText(s, style.FontSize(12), 0).Width <= avail
	})
}

// playingBadge 是封面左上角的「正在播放」胶囊（原版 .part-playing-badge）：
// 22 高、圆角 999、深玻璃底 rgba(15,23,42,.55) + 1px 白边（.28），左侧三根
// 均衡器小柱按 part-eq 关键帧上下伸缩（见 eqBars）。
func (a *App) playingBadge() {
	// TODO(mygo 1.0): .Background(style.Hex("#0f172a").Alpha(0.55)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Border(style.Hex("#ffffff").Alpha(0.28)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	badge := ui.Row().Style(style.Position(style.Absolute), style.Left(6), style.Top(6), style.Height(22), style.Padding(0, 8, 0, 7), style.Radius(RadiusPill), style.Gap(5), style.Align(style.Center), style.Background(style.Hex("#0f172a").Alpha(0.55)), style.BorderWidth(1), style.BorderColor(style.Hex("#ffffff").Alpha(0.28)))
	badge.Children(func() {
		// Loop 拿到循环进度，三根柱的相位差在 eqBarScale 里。
		eqBars(loop("eq-bars", eqPeriod, ui.Linear))
		// TODO(mygo 1.0): .TextColor(a.Theme.text(style.Hex("#e2e8f0"))) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text("正在播放").Style(style.FontSize(11), style.FontWeight(600), style.TextColor(a.Theme.text(style.Hex("#e2e8f0"))))
	})
}

// estimateCardWidth 估一张卡片的内容宽度：抽屉正文左右各 24，网格间距 8，
// 卡片自身内边距 6。只在首帧（Bounds 还没有值）用；列数跟着 sm 断点走，
// 窄窗两列时每张卡宽得多（meta 行的容器查询就靠这个宽度）。
func estimateCardWidth() float32 {
	c := ui.Current()
	winW := c.Size().Get().Width
	if winW <= 0 {
		winW = 800
	}
	cols := float32(gridColsFor(winW))
	return (winW-48-8*(cols-1))/cols - 12
}

// ---------------------------------------------------------------- 分集抽屉

// Browse 返回选集抽屉要展示的那条视频（「浏览中」）：优先 BrowseInfo，
// 没有（还没浏览过）就退回 Info（正在播放的那条）——「打开当前视频的选集」
// 是浏览的一种，此时两者本就同一条，回退保证抽屉永远有内容。
func (a *App) Browse() *Info {
	if a.BrowseInfo != nil {
		return a.BrowseInfo
	}
	return a.Info
}

// BrowseTo 记下「浏览中」的视频并打开选集抽屉 —— 原版 handleUrlJump 的
// setVideoInfo(info) + setShowPageList(true)。
//
// 注意它**不碰 a.Info**：主区显示跟的是正在播放的那条（原版 displayVideoInfo），
// 浏览另一条视频不该把主区的标题 / 封面 / 简介换掉。
func (a *App) BrowseTo(info *Info) {
	a.BrowseInfo = info
	a.DrawerBack = partsBackTarget(a.Drawer, Sections)
	a.Drawer = DrawerParts
}

// partsBackTarget 返回「从 drawer 进选集后，返回键该回到哪个抽屉」：
// 只有列表类抽屉（动态 / 热门与推荐 / 收藏 / 历史 / 搜索 / UP 空间 / 合集 /
// 播放列表）才长出返回键 —— 从别处（主区、托盘、调试入口）进来的选集不该有。
//
// 抽成纯函数便于测试直接钉住 issue #37 ① 的判据（哪些抽屉可以回、哪些不能）。
func partsBackTarget(drawer string, sections []Section) string {
	switch drawer {
	case "", DrawerParts, DrawerDanmaku:
		// 已经在选集里（重复进入）、或根本没开抽屉：没有上一层。
		return ""
	case DrawerSearch, DrawerUp, DrawerSeries, DrawerPlaylist:
		return drawer
	}
	// 其余都是分区列表（动态 / 热门与推荐 / 收藏 / 历史）。
	for _, s := range sections {
		if s.Key == drawer {
			return drawer
		}
	}
	return ""
}

// closeDrawer 是「关掉抽屉」的统一入口（关闭键 / Esc / 点遮罩 / 下滑关闭）。
//
// 用户 issue #37 ①：从列表点进选集时，关掉选集应该**回到那个列表**而不是
// 直接落回主区 —— 用户点的是「看这条的选集」，看完想继续从列表里挑下一条。
// 只有没有上层（DrawerBack 为空）时才真的关掉。
func (a *App) closeDrawer() {
	if a.DrawerBack != "" && a.Drawer == DrawerParts {
		a.backToDrawer()
		return
	}
	a.Drawer = ""
	a.DrawerBack = ""
}

// CloseDrawer 是 closeDrawer 的导出版，给装配层（main.go 的 playIndex）用：
// 从选集点一集播放后关面板时，必须走同一条路 —— 从列表进来的要回到列表，
// 并且一定要把 DrawerBack 清掉（残留会让下一次从主区打开选集错误地长出
// 「返回上一层」）。
func (a *App) CloseDrawer() { a.closeDrawer() }

// backToDrawer 是返回键的动作：回到上一层列表抽屉。
//
// **普通已初始化的来源不重拉第一页** —— 这是 issue #37 ① 的关键：滚动位置
// 本来就存在 List.GridScroll / List.Scroll 里，一重拉就会被 ResetScroll 抹掉，
// 用户又得重新滚到刚才那一行。例外是来源已被换账号作废（列表被清空、
// Initialized=false）：这时保留空列表毫无意义，按 NeedsLoad 惰性重载一次。
func (a *App) backToDrawer() {
	if a.DrawerBack == "" {
		a.Drawer = ""
		return
	}
	target := a.DrawerBack
	a.Drawer = target
	a.DrawerBack = ""
	a.ensureListLoaded(target)
}

// partsAddAllTip 是「全部添加」键的工具提示 —— 原版 pageList.tsx 里这个键的
// `title="将全部选集添加到播放列表"`。此前原生版只有可见文字「全部添加」，
// 悬停看不到「加到哪儿」的说明。
const partsAddAllTip = "将全部选集添加到播放列表"

// partsAddAllInk 是「全部添加」键的图标 / 文字色。原版 pageList.tsx 里这个键的
// 图标是 `<AddOne fill="#666" size={16}/>`，后面的 span 继承同一文字色。此前原生
// 版用的是抽屉表头通用的 #475569（偏蓝的灰），色相不对；这里对齐 #666666。
// 声明成 var 便于测试逐值钉住（同 partSearchPlaceholderInk）。
var partsAddAllInk = style.Hex("#666666")

// partsHeader 是选集抽屉的表头（原版 pageList.tsx）：「选集(N)」+ 定位当前 +
// 「全部添加」到播放列表。
func (a *App) partsHeader() {
	n := 0
	if bi := a.Browse(); bi != nil {
		n = len(bi.Parts)
	}
	// 原版 pageList 表头：「选集(N)」是 text-sm（14/600，见 header 全局规则）。
	// TODO(mygo 1.0): .TextColor(a.Theme.text(style.Hex("#334155"))) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Textf("选集(%d)", n).Style(style.FontSize(14), style.FontWeight(600), style.SingleLine(true), style.TextColor(a.Theme.text(style.Hex("#334155"))), style.NoShrink(true))

	if a.Track != nil {
		a.headerButton("parts-locate", "定位到当前播放的位置", iconLocate, 18, style.Hex("#888888"), func() {
			a.locateNow = true
		})
	}
	// 选集搜索（原版 header .part-search）：flex 0 1 180px（不撑满）、
	// 高 32、圆角 8、内边距 0 10、gap 6，内凹底（rgba(15,23,42,.035)）。
	// 悬停 / 聚焦三态见 partSearchPaintFor（原版 :hover / :focus-within）；
	// ::before 的 --glass-sheen-static 与 ::after 的 --liquid-rim 见 partSearchGlass。
	box := ui.Row().Style(style.Width(180), style.MaxWidth(180), style.Shrink(1), style.Height(32), style.Radius(Radius), style.Gap(6), style.Padding(0, 10), style.Align(style.Center))
	// 子元素先建：1.0 里 FocusWithin 由引擎按焦点节点更新，而输入框要靠
	// 稳定 Key 在**本帧构建时**把焦点接回来 —— 在子元素之前读，永远读到
	// 上一帧的假值，聚焦态的蓝边/光环就不亮。
	var icon ui.Element
	box.Children(func() {
		icon = ui.Icon(iconMagnifier).Style(style.Width(15), style.Height(15))
		// field 把输入框与自绘占位文本收在一起，占位文本 Attach 到它的左缘。
		field := ui.Row().Style(style.Grow(1), style.MinWidth(0), style.Align(style.Center))
		field.Children(func() {
			// 原版 input.part-search-input：13px / 500 / #0f172a，且 `outline: none`——
			// 聚焦时只由外层 .part-search:focus-within 给蓝色描边与光环，输入框自己
			// 不再画框架的聚焦环（否则会多出一圈内环）。占位文本见
			// partSearchPlaceholder：框架占位色固定走主题 TextMuted（#94a3b8），
			// 与原版 #475569 / 400 不符，故自己叠一层。
			if a.partSearchSig == nil {
				a.partSearchSig = ui.NewSignal(a.PartSearch)
			}
			in := ui.TextInputBase(a.partSearchSig)
			// 稳定 Key：每帧重建的元素要靠它把键盘焦点接回去。
			in.Key("parts-search-input")
			if a.partSearchFocus == nil {
				a.partSearchFocus = ui.NewSignal(false)
			}
			in.OnFocus(func(f bool) { a.partSearchFocus.Set(f) })
			in.OnSubmit(func() {
				a.locatePart(a.partSearchSig.Get())
			}).Style(style.Grow(1), style.FontSize(13), style.FontWeight(500), style.TextColor(a.Theme.text(style.Hex("#0f172a")))).FocusRing(false).
				Label("搜索选集").
				Description("搜索选集，回车跳转")
			// 双向同步（同主搜索框）：应用侧改 a.PartSearch 要写进输入框，
			// 用户输入改信号则 a.PartSearch 跟随。
			if v := a.partSearchSig.Get(); a.PartSearch != v && a.PartSearch != a.partSearchBound {
				a.partSearchSig.Set(a.PartSearch)
				a.partSearchBound = a.PartSearch
			} else {
				a.partSearchBound = v
				a.PartSearch = v
			}
			if a.PartSearch == "" {
				a.partSearchPlaceholder()
			}
		})
	})
	// 子元素建完再读三态并落样式（见上）。
	focused := box.FocusWithin()
	if a.partSearchFocus != nil && a.partSearchFocus.Peek() {
		focused = true
	}
	paint := partSearchPaintFor(elHovered(box, "drawer.go:2604"), focused)
	// 原版 `.part-search` 的 `transition: border-color 0.2s ease, box-shadow 0.2s
	// ease` 与 `::before` 的 `background-color 0.2s ease`：描边 / 填充 / 内影 /
	// 抬起全部走 200ms 曲线过渡，走 style.Dynamic 跟持久动画值——只重绘不重建。
	bgAnim := partSearchFadeLive(box, "ps-bg", paint.BG, partSearchAnim)
	borderAnim := partSearchFadeLive(box, "ps-border", paint.Border, partSearchAnim)
	box.Style(style.Dynamic(func() style.Attr {
		return style.Of(style.Background(bgAnim.Get()), style.BorderWidth(1), style.BorderColor(borderAnim.Get()))
	}))
	// ::before 的两条内影（内凹腔：顶暗底亮）与悬停 / 聚焦抬起、聚焦光环。
	insetTop := shadowSpec{0, 1, 2, 0, paint.InsetTop}
	insetBot := shadowSpec{0, -0.5, 0, 0, paint.InsetBottom}
	liftLG, liftSM := shadowSpec{}, shadowSpec{}
	if paint.Lift {
		liftLG = shadowSpec{0, 8, 24, 0, shadowInk.Alpha(0.07)}
		liftSM = shadowSpec{0, 1, 4, 0, shadowInk.Alpha(0.03)}
	}
	ring := shadowSpec{}
	if paint.Ring.A > 0 {
		ring = shadowSpec{0, 0, 0, 2, paint.Ring}
	}
	psTop := partSearchShadowLive(box, "ps-inset-top", insetTop, partSearchAnim)
	psBot := partSearchShadowLive(box, "ps-inset-bot", insetBot, partSearchAnim)
	psLG := partSearchShadowLive(box, "ps-lift-lg", liftLG, partSearchAnim)
	psSM := partSearchShadowLive(box, "ps-lift-sm", liftSM, partSearchAnim)
	psRing := partSearchShadowLive(box, "ps-ring", ring, partSearchAnim)
	box.Style(style.Dynamic(func() style.Attr {
		shadows := make([]style.BoxShadow, 0, 6)
		add := func(r partSearchShadowLiveSpec, inset bool) {
			shadows = append(shadows, style.BoxShadow{X: r.x.Get(), Y: r.y.Get(), Blur: r.blur.Get(), Spread: r.spread.Get(), Color: r.c.Get(), Inset: inset})
		}
		add(psTop, true)
		add(psBot, true)
		add(psLG, false)
		add(psSM, false)
		add(psRing, false)
		return style.Shadow(shadows[0], shadows[1:]...)
	}))
	iconAnim := partSearchIconLive(icon, "ps-icon", paint.Icon)
	icon.Style(style.TextColor(func() style.Color { return a.Theme.text(iconAnim.Get()) }))
	// ::after 的聚光描边做 0.2s 不透明度过渡（常态 .5、聚焦 1），再叠上
	// ::before 的光泽。
	if a.Theme.Mode == "dark" {
		box = a.Theme.darkControl(box, box.FocusWithin(), elHovered(box, "drawer.go:2639"))
	} else {
		box = partSearchGlassLive(box, partSearchRimLive(box, paint.Rim, partSearchAnim))
	}

	if n > 0 {
		b := ui.ButtonBase().Key("parts-add-all").Style(style.Height(32), style.Padding(0, 12), style.Radius(Radius), style.Align(style.Center), style.Justify(style.Center)).Label("全部添加").Tooltip(partsAddAllTip)
		a.Theme.headerAction(b, false, Radius)
		b.Children(func() {
			ui.Row().Style(style.Gap(5), style.Align(style.Center)).Children(func() {
				// TODO(mygo 1.0): .TextColor(a.Theme.text(partsAddAllInk)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Icon(iconAdd).Style(style.Width(16), style.Height(16), style.TextColor(a.Theme.text(partsAddAllInk)))
				// TODO(mygo 1.0): .TextColor(a.Theme.text(partsAddAllInk)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text("全部添加").Style(style.FontSize(12), style.TextColor(a.Theme.text(partsAddAllInk)))
			})
		})
		// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
		b.OnClick(func() {

			if a.Act.AddAllToPlaylist != nil {
				a.Act.AddAllToPlaylist()

			}

		})
	}
}

// 原版 `input.part-search-input::placeholder`：color #475569、font-weight 400
// （输入框正文是 500）。框架的占位符固定用主题 TextMuted（#94a3b8）并继承元素
// 字重，无法按元素覆写，所以这里不交框架画，自己叠一层同字号文本。声明成变量
// 是为了让测试能替换它做反证（同 partSearchPaintFor）。
var (
	partSearchPlaceholderInk    = style.Hex("#475569")
	partSearchPlaceholderWeight = 400
)

// partSearchPlaceholder 在输入框左缘叠一层原版配色的占位文本：Attach 到输入框
// 所在的 field（不参与布局、不撑高容器），PassThrough 让点击落到输入框上。
func (a *App) partSearchPlaceholder() {
	// TODO(mygo 1.0): .TextColor(a.Theme.text(partSearchPlaceholderInk)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Text("搜索选集，回车跳转").Style(style.FontSize(13), style.FontWeight(style.Weight(partSearchPlaceholderWeight)), style.TextColor(a.Theme.text(partSearchPlaceholderInk)), style.SingleLine(true), style.Attach(

		style.AnchorLeft, style.AnchorLeft)).PassThrough(true)

}

// partSearchPaint 是选集搜索框在某一状态下解析好的样式（原版 header
// `.part-search` 的四条规则）。Ring 的零值（A == 0）表示不画外圈光环。
type partSearchPaint struct {
	Border style.Color // 1px 描边
	BG     style.Color // ::before 的填充色（常态内凹底 / 悬停白底 / 聚焦薄白）
	Ring   style.Color // 聚焦时的 2px 外圈光环
	Icon   style.Color // 左侧放大镜
	// Lift 为真时叠一层 --liquid-shadow（原版悬停 / 聚焦都把整个框抬起来）。
	Lift bool
	// Rim 是 ::after 聚光描边的整圈不透明度（原版常态 .5、聚焦 1）。
	Rim float32
	// InsetTop / InsetBottom 是 ::before 的两条内影（顶暗底亮 = 内凹腔）。
	InsetTop, InsetBottom style.Color
}

// partSearchPaintFor 解析选集搜索框的三态，逐值对应原版 globals.css：
//
//	常态          边 rgba(71,85,105,.5)   底 rgba(15,23,42,.035)   图标 #475569
//	              内影 dark .08 / white .35，::after opacity .5
//	:hover        边 rgba(71,85,105,.65)  底 --liquid-bg-hover(白 .30) 图标 #475569
//	              叠 --liquid-shadow（抬起）
//	:focus-within 边 rgba(14,165,233,.4)  底 rgba(255,255,255,.05) 图标 #0284c7
//	              内影 dark .04 / white .40，::after opacity 1，叠 --liquid-shadow
//	              外加 0 0 0 2px rgba(14,165,233,.14) 的蓝色光环
//
// 聚焦优先于悬停（原版 focus-within 的两条规则都排在 hover 之后，且同特异度、
// 源序在后 ⇒ 覆盖 hover 的白底）。此前原生版只画了常态度，悬停/聚焦都没有
// 反馈；且悬停底误当「不变」，漏了原版 `:hover::before { background-color:
// var(--liquid-bg-hover) }` 这一档（与 .liquid-glass / .home-searchbar / 表头
// tab 的悬停填充同一档）。
//
// 声明成变量是为了让测试能替换它做反证（同 navHoverHighlight）。
var partSearchPaintFor = func(hovered, focused bool) partSearchPaint {
	p := partSearchPaint{
		Border:      style.Hex("#475569").Alpha(0.50),
		BG:          style.Hex("#0f172a").Alpha(0.035),
		Icon:        style.Hex("#475569"),
		Rim:         0.5,
		InsetTop:    style.Hex("#0f172a").Alpha(0.08),
		InsetBottom: style.Hex("#ffffff").Alpha(0.35),
	}
	if hovered {
		p.Border = style.Hex("#475569").Alpha(0.65)
		// 原版 `.part-search:hover::before { background-color: var(--liquid-bg-hover) }`
		// —— 悬停把内凹底换成 --liquid-bg-hover（白 .30）。
		p.BG = style.Hex("#ffffff").Alpha(0.30)
		p.Lift = true
	}
	if focused {
		p.Border = style.Hex("#0ea5e9").Alpha(0.40)
		p.BG = style.Hex("#ffffff").Alpha(0.05)
		p.Ring = style.Hex("#0ea5e9").Alpha(0.14)
		p.Icon = style.Hex("#0284c7")
		p.Rim = 1
		p.InsetTop = style.Hex("#0f172a").Alpha(0.04)
		p.InsetBottom = style.Hex("#ffffff").Alpha(0.40)
		p.Lift = true
	}
	return p
}

// partSearchAnim 是选集搜索框状态切换的过渡：原版 `.part-search` 的
// `transition: border-color 0.2s ease, box-shadow 0.2s ease` 与 `::before` 的
// `background-color 0.2s ease`（CSS ease = cubic-bezier(0.25,0.1,0.25,1)）。
var partSearchAnim = ui.Animation{
	Duration: 200 * time.Millisecond,
	Ease:     ui.CubicBezier(0.25, 0.1, 0.25, 1),
}

// partSearchFade 把框体的一处色值交给动画层做过渡。拆成 var 便于测试换桩 /
// 冻结：AnimateColor 在目标变化的那一帧返回**上一帧的颜色**（曲线 t=0），
// 直接铺目标色会瞬时跳变。key 在同一元素内须唯一。
var partSearchFade = func(b ui.Element, key string, target style.Color) style.Color {
	// TODO(mygo 1.0): animations keyed on an element are gone: ui.AnimateColorTo(func() style.Color { … }, a) or ui.NewAnimatedColor, made once (see docs/ui/migration.md#animation)
	return animColorValue(key, target, partSearchAnim)
}

// partSearchInstant 由测试的 freezePartSearchFades 打开：partSearch 的
// paint-only 过渡直接落到目标，供像素对照消除动画相位干扰。
var partSearchInstant bool

var partSearchFadeLive = func(b ui.Element, key string, target style.Color, a ui.Animation) *ui.AnimatedColor {
	v := app10().elAnimColorLive(b, key, "", target, a)
	if partSearchInstant || reduceMotion() {
		v.Jump(target)
	}
	return v
}

type partSearchShadowLiveSpec struct {
	x, y, blur, spread *ui.Animated
	c                  *ui.AnimatedColor
}

var partSearchShadowLive = func(b ui.Element, key string, sp shadowSpec, a ui.Animation) partSearchShadowLiveSpec {
	ap := app10()
	x := ap.elPoseAnim(b, key, "-x", sp.X, a)
	y := ap.elPoseAnim(b, key, "-y", sp.Y, a)
	blur := ap.elPoseAnim(b, key, "-blur", sp.Blur, a)
	spread := ap.elPoseAnim(b, key, "-spread", sp.Spread, a)
	c := ap.elAnimColorLive(b, key, "-ink", sp.C, a)
	if partSearchInstant || reduceMotion() {
		x.Jump(sp.X)
		y.Jump(sp.Y)
		blur.Jump(sp.Blur)
		spread.Jump(sp.Spread)
		c.Jump(sp.C)
	}
	return partSearchShadowLiveSpec{x, y, blur, spread, c}
}

var partSearchRimLive = func(b ui.Element, target float32, a ui.Animation) *ui.Animated {
	v := app10().elPoseAnim(b, "ps-rim", "", target, a)
	if partSearchInstant || reduceMotion() {
		v.Jump(target)
	}
	return v
}

var partSearchIconLive = func(b ui.Element, key string, target style.Color) *ui.AnimatedColor {
	v := app10().elAnimColorLive(b, key, "", target, partSearchIconAnim)
	if partSearchInstant || reduceMotion() {
		v.Jump(target)
	}
	return v
}

// partSearchGlassLive 同 partSearchGlass，但聚光边不透明度由持久动画值驱动：
// Draw 读 Peek，Effect 在 rim 变化时 Repaint（只重绘，不重建整窗）。
var partSearchGlassLive = func(b ui.Element, rim *ui.Animated) ui.Element {
	return b.Draw(func(p *ui.Painter, r ui.Rect) {
		paintBakedSheen(p, r, Radius, sheenGlassBaked)
		if v := rim.Peek(); v > 0 {
			paintPlayerRim(p, r, Radius, v)
		}
	})
}

// partSearchShadow 把一个 box-shadow 的四项几何（x/y/blur/spread）与颜色一起
// 交给 0.2s 过渡，返回本帧的解析值。此前认为「mygo 的 Shadow 没有逐通道动画
// 通道、只能当帧切」——其实 AnimateTo / AnimateColor 就是逐通道通道：原版
// `.part-search { transition: border-color 0.2s ease, box-shadow 0.2s ease }`，
// CSS 把 `box-shadow: none` 当成一组「0 长度 + 透明」的影子参与插值，所以常态 →
// 悬停 / 聚焦时几何与颜色都从零起步，而不是当帧抬起。声明成 var 便于测试冻结
// 动画相位（同 partSearchFade）。
var partSearchShadow = func(b ui.Element, key string, s shadowSpec) shadowSpec {
	// TODO(mygo 1.0): animations keyed on an element are gone: make an animated value once (ui.AnimateTo, ui.Spring) or animate the element's style with ui.Animate(…)
	// TODO(mygo 1.0): animations keyed on an element are gone: ui.AnimateColorTo(func() style.Color { … }, a) or ui.NewAnimatedColor, made once (see docs/ui/migration.md#animation)
	return shadowSpec{
		X:      animValue(key+"-x", s.X, partSearchAnim),
		Y:      animValue(key+"-y", s.Y, partSearchAnim),
		Blur:   animValue(key+"-blur", s.Blur, partSearchAnim),
		Spread: animValue(key+"-spread", s.Spread, partSearchAnim),
		C:      animColorValue(key+"-ink", s.C, partSearchAnim),
	}
}

// partSearchShadowInto 把一条过渡中的 box-shadow 画到框体上（只收集不落：
// 1.0 的阴影是单属性，得等所有影子凑齐一次 Style(Shadow) 落上去）。
func partSearchShadowInto(b ui.Element, key string, s shadowSpec) {
	r := partSearchShadow(b, key, s)
	_ = r
}

// partSearchRimOpacity 把 ::after 聚光描边的整圈不透明度做 0.2s 过渡（原版
// `::after { transition: opacity 0.2s ease }`）。
var partSearchRimOpacity = func(b ui.Element, target float32) float32 {
	// TODO(mygo 1.0): animations keyed on an element are gone: make an animated value once (ui.AnimateTo, ui.Spring) or animate the element's style with ui.Animate(…)
	return animValue("ps-rim", target, partSearchAnim)
}

// partSearchIconAnim 是左侧放大镜换色的过渡：原版 `.part-search-icon` 单写一条
// `transition: color 0.16s ease`，比框体的 0.2s 略快，别并到 partSearchAnim。
var partSearchIconAnim = ui.Animation{
	Duration: 160 * time.Millisecond,
	Ease:     ui.CubicBezier(0.25, 0.1, 0.25, 1),
}

// partSearchIconFade 把放大镜的墨色做 160ms 过渡（原版 `.part-search-icon {
// transition: color 0.16s ease }`）。拆成 var 便于测试冻结动画相位。
var partSearchIconFade = func(b ui.Element, key string, target style.Color) style.Color {
	// TODO(mygo 1.0): animations keyed on an element are gone: ui.AnimateColorTo(func() style.Color { … }, a) or ui.NewAnimatedColor, made once (see docs/ui/migration.md#animation)
	return animColorValue(key, target, partSearchIconAnim)
}

// partSearchGlass 画 `.part-search::before` 的 --glass-sheen-static 光泽与
// `::after` 的 1px 聚光描边（--liquid-rim）。光泽复用播放栏那套烘焙位图（mygo 没有
// 径向渐变接口；sheenGlassBaked 就是 --glass-sheen-static），描边复用播放栏的
// --liquid-rim 绘制（paintPlayerRim）—— 搜索框面积小，走其中的真 conic 分支。
// sheen 走 paintBakedSheen：搜索框是 200×36 的宽盒，按它的宽高比烘一张，
// 线性层的角度才不会被正方形位图的非等比拉伸带偏。
// 声明成 var 便于测试换桩做反证。
var partSearchGlass = func(b ui.Element, rimOpacity float32) ui.Element {
	return b.Draw(func(p *ui.Painter, r ui.Rect) {
		paintBakedSheen(p, r, Radius, sheenGlassBaked)
		if rimOpacity > 0 {
			paintPlayerRim(p, r, Radius, rimOpacity)
		}
	})
}

// partsBody 是选集抽屉正文：三列卡片网格（虚拟化 ui.List）。
func (a *App) partsBody() {
	bi := a.Browse()
	if bi == nil || len(bi.Parts) == 0 {
		a.scrollBody(a.list(), func() { a.emptyState("没有分集信息") })
		return
	}
	a.partsGrid()
}

// partsGrid 用与 cardGrid 相同的虚拟化 ui.List 画选集三列网格。
//
// 之前 partsBody 是 ui.Column 逐张构建：多 P 视频每帧都会把**全部**分集卡片
// 连同各自的材质重建一遍，而且卡片封面在构建期直接 Bitmap() 抓取（每帧重发
// 一遍屏外请求）。改成 List 后只建可见行，封面也走「可见窗口预取」——与卡片
// 网格同一套（见 prefetchCardCovers / prefetchPartCovers）。
func (a *App) partsGrid() {
	parts := a.Browse().Parts
	l := a.list()
	st := l.Grid
	cols := gridColsFor(windowWidth())
	// 行键取首张分集的 cid：换视频 / 刷新分集时不沿用旧锚点。
	st.key = func(r int) any {
		if i := r * cols; i < len(parts) {
			return parts[i].Cid
		}
		return r
	}
	// 定位（「定位到当前」 / 选集搜索）：屏外的行不构建，不能再靠卡片自己的
	// ScrollIntoView，得把目标**行**交给 ListState，让它布局时滚过去。
	if a.locateNow {
		if row := partsLocateRow(parts, a.Track, a.locatePartIndex, cols); row >= 0 {
			st.ScrollTo(row, style.Start)
		}
	}
	rows := (len(parts) + cols - 1) / cols
	a.prefetchPartCovers(st, &l.prefetch, parts, cols)
	a.holdListScroll(&a.partsHold, st, l.GridScroll, true)
	list := listRows(st, rows, func(r int) {
		ui.Row().Style(style.Width(style.Fill), style.Gap(8), style.Align(style.Start)).Children(func() {
			start := r * cols
			end := min(start+cols, len(parts))
			for j := start; j < end; j++ {
				a.partCard(j, parts[j])
			}
			// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			for j := end; j < start+cols; j++ {
				ui.Box().Style(style.Grow(1), style.Basis(0))
			}
		})
	})
	list.Style(style.Width(style.Fill), style.Grow(1), style.Gap(8), style.Padding(8, 24)).Key(scrollKey("grid", l)).TrackScroll(l.GridScroll)
	st.apply(list)
	st.observe(list)

	// 定位标志只在这一次构建里生效。
	a.locateNow = false
	a.locatePartIndex = -1
}

// partsLocateRow 返回选集定位要滚到的行号：优先选集搜索匹配的分集，
// 否则回退到正在播放的那一集；都没有返回 -1。cols 是当前网格列数
// （见 gridColsFor），窄窗两列时同一分集落在不同的行上。
func partsLocateRow(parts []Part, track *Track, locateIndex, cols int) int {
	if locateIndex >= 0 && locateIndex < len(parts) {
		return locateIndex / cols
	}
	if track != nil {
		for i := range parts {
			if parts[i].Cid == track.Cid {
				return i / cols
			}
		}
	}
	return -1
}

// partCover 返回一张选集卡片的封面地址：分集有自己的首帧图就用它，
// 否则回退到整支视频的封面。
func (a *App) partCover(p Part) string {
	if p.FirstFrame != "" {
		return p.FirstFrame
	}
	if bi := a.Browse(); bi != nil {
		return bi.Pic
	}
	return ""
}

// partCard 是一张选集卡片。
func (a *App) partCard(index int, p Part) {
	active := a.Track != nil && a.Track.Cid == p.Cid
	inList := a.playlistHas(p.Cid)
	cover := a.partCover(p)
	dur := ""
	if p.Duration > 0 {
		dur = fmtTime(float64(p.Duration))
	}
	// 原版选集卡片就是同一个 ListCard，只是 fields 换成
	// [{播放量}, {时长}]、封面叠「正在播放」+「添加到播放列表」。
	spec := cardSpec{
		Key:      fmt.Sprintf("part-%d", p.Cid),
		Cover:    cover,
		Title:    p.Part,
		Duration: dur,
		Active:   active,
		Playing:  active,
		// 封面走「可见窗口预取」（partsGrid 的 prefetchPartCovers），构建只读缓存。
		Lazy: true,
		Fields: [cardFieldsMax]cardField{
			{Kind: fieldViews, Text: statText(a.Browse(), func(i *Info) int64 { return i.View })},
			{Kind: fieldDuration, Text: dur},
		},
		NFields: 2,
		// 定位由 partsGrid 交给 ListState 滚动（屏外的卡片不构建）。
		Cover2: func() {
			// 右上角的添加键（原版 pageList 的 className：absolute top-1
			// right-1 min-w-6 w-6 h-6 rounded-full bg-black/30 border-0）。
			label := "添加到播放列表"
			if inList {
				label = "已在播放列表中"
			}
			add := ui.ButtonBase().Key(fmt.Sprintf("part-add-%d", p.Cid)).
				Style(style.Width(partAddSize), style.Height(partAddSize), style.Radius(RadiusPill), style.Align(style.Center), style.Justify(style.Center)).Label(label).Tooltip(label)
			// TODO(mygo 1.0): .Top is an attribute now: put s.Top(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Right is an attribute now: put s.Right(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Absolute is an attribute now: put s.Position(s.Absolute) in the element's Style, given a signal or a function of the state
			add.Style(style.Position(style.Absolute), style.Right(partAddInset), style.Top(partAddInset))
			// 压在封面上：纯黑半透明填充、无边框（bg-black/30 + border-0）。
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
			add.Style(style.Background(partAddFill(elHovered(add, "drawer.go:2973"))))
			add.Children(func() {
				// TODO(mygo 1.0): .TextColor(a.Theme.text(partAddInk(inList))) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Icon(pick(inList, iconCheck, iconAdd)).
					Style(style.Width(partAddIconSize), style.Height(partAddIconSize), style.TextColor(a.Theme.text(partAddInk(inList))))
			})
			// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
			add.OnClick(func() {

				if a.Act.AddToPlaylist != nil {
					a.Act.AddToPlaylist(p)

				}

			})
		},
		OnClick: func() {
			if a.Act.Play != nil {
				a.Act.Play(index)
			}
			// 原版 PageList.handleVideoSelect 在 onVideoSelect 后调
			// handleOpenChange(false) 关面板；视图层只发 Act.Play，关不关由
			// 控制器 playIndex 决定（自动续播/播完切集仍保留面板，见
			// keepDrawerOnPlay），所以这里不能硬写 a.Drawer = ""。
		},
	}
	a.renderCard(spec)
}

// playlistHas 返回这一集是否已在「我的列表」里。
func (a *App) playlistHas(cid int64) bool {
	for _, it := range a.Playlist {
		if it.Cid == cid {
			return true
		}
	}
	return false
}

// ---------------------------------------------------------------- 弹幕 / 评论抽屉

// danmakuTabs 是表头（原版 danmakuList.tsx）：弹幕(N) / 评论(total) 两个 tab
// （各自带 14px 图标），后面是「定位当前」（弹幕）与刷新。
func (a *App) danmakuTabs() {
	tabs := []tabItem{{
		Key:   TabDanmaku,
		Label: fmt.Sprintf("弹幕 (%d)", len(a.Danmaku)),
		Icon:  iconText,
	}}
	// 原版评论 tab 文案：有 total_count 时是「评论 (共N条)」，否则「评论 (N)」，
	// 没有评论时就是「评论」。
	replyLabel := "评论"
	if a.ReplyTotal > 0 {
		replyLabel = fmt.Sprintf("评论 (共%d条)", a.ReplyTotal)
	} else if len(a.Comments) > 0 {
		replyLabel = fmt.Sprintf("评论 (%d)", len(a.Comments))
	}
	tabs = append(tabs, tabItem{Key: TabReply, Label: replyLabel, Icon: iconDanmaku})
	// 章节 / 字幕 tab **始终**展示：没有数据时正文分别提示「当前视频没有
	// 章节信息」「当前视频没有字幕」，tab 行不会因为换集突然少一项/跳位。
	// 章节数仍显示在标签里（0 就是 0），字幕没有条数概念。
	tabs = append(tabs,
		tabItem{Key: TabChapters, Label: fmt.Sprintf("章节 (%d)", len(a.Chapters)), Icon: iconMusicList},
		tabItem{Key: TabSubtitle, Label: "字幕", Icon: iconText},
	)

	a.tabs("dm", tabs, a.DanmakuTab, func(k string) {
		a.DanmakuTab = k
		a.danmakuScrollIdx = -1
		a.danmakuScrollPending = false
		a.danmakuVisibleFirst, a.danmakuVisibleLast = -1, -1
		a.danmakuListReady = false
		// 跟随开关是用户偏好，不随切 tab 重置。
		if a.Act.SwitchDanmakuTab != nil {
			a.Act.SwitchDanmakuTab(k)
		}
	})

	if a.DanmakuTab == TabDanmaku {
		a.danmakuFollowButton()
		a.danmakuHeatButton()
	}
	if a.DanmakuTab == TabSubtitle {
		a.subtitleFollowButton()
		a.subtitleLyricsButton()
	}
}

// danmakuHeatButton 是弹幕页的「弹幕热力」开关，默认开启。
func (a *App) danmakuHeatButton() {
	label := pick(a.HeatOn, "关闭弹幕热力", "开启弹幕热力")
	tip := "弹幕热力：播放栏底部面积越高，弹幕越密集；进度条上的短竖线是章节分界"
	b := ui.ButtonBase().Key("dm-heat").Style(style.Width(32), style.Height(32), style.Radius(Radius), style.Align(style.Center), style.Justify(style.Center)).
		Label(label).Tooltip(tip).Role(ui.RoleToggleButton).Checked(a.HeatOn)
	// 开 / 关两态共用表头的选中 / 常态材质（浅色淡蓝渐变 + 蓝描边 + 光环，
	// 深色蓝调深底 + 蓝描边），悬停 / 按下各自再走一档。
	a.Theme.headerAction(b, a.HeatOn, Radius)
	b.Children(func() {
		ink := pick(a.HeatOn, style.Hex("#0369a1"), style.Hex("#64748b"))
		// TODO(mygo 1.0): .TextColor(a.Theme.text(ink)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Icon(iconEQ).Style(style.Width(18), style.Height(18), style.TextColor(a.Theme.text(ink)))
	})
	// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
	b.OnClick(func() {

		if a.Act.ToggleHeat != nil {
			a.Act.ToggleHeat()

		}

	})
}

// danmakuFollowIconShadowInk 是 `.danmaku-follow-btn svg` 的白色图标压印
// 不透明度（原版 globals.css:4390 的 `drop-shadow(0 1px 0 rgba(255,255,255,.55))`）。
const danmakuFollowIconShadowInk = 0.55

// danmakuFollowButton 是弹幕 tab 的「自动跟随」键（原版 .danmaku-follow-btn）：
// 32×32 图标钮，未开启是灰玻璃、开启是蓝边 + 蓝字 + 一圈光晕。开关态由
// headerAction 的 selected 参数表达，与字幕页那两个开关、表头其它键同一套。
func (a *App) danmakuFollowButton() {
	label := pick(a.DanmakuAutoScroll, "暂停跟随", "开始跟随")
	b := ui.ButtonBase().Key("dm-autoscroll").Style(style.Width(32), style.Height(32), style.Radius(Radius), style.Align(style.Center), style.Justify(style.Center)).Label(label).Tooltip(label).Role(ui.RoleToggleButton).Checked(a.DanmakuAutoScroll)
	// 开启态就是表头的「选中」材质：浅色淡蓝渐变 + 蓝描边 + 2px 光环，
	// 深色蓝调深底 + 蓝描边；未开启走常态玻璃。悬停 / 按下各自再走一档。
	a.Theme.headerAction(b, a.DanmakuAutoScroll, Radius)
	b.Children(func() {
		ink := pick(a.DanmakuAutoScroll, style.Hex("#0369a1"), style.Hex("#64748b"))
		iconInk := a.Theme.text(ink)
		// TODO(mygo 1.0): .TextColor(a.Theme.text(ink)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		icon := ui.Icon(iconConnection).Style(style.Width(18), style.Height(18), style.TextColor(iconInk))
		// 原版 `.danmaku-follow-btn svg { filter: drop-shadow(0 1px 0 rgba(255,255,255,.55)) }`
		// —— 图标下缘 1px 白压印。浅色玻璃上这道白压印是立体感，深色玻璃上
		// 却会变成图标外一圈白边，所以只在浅色主题下画。
		if a.Theme.Mode != "dark" {
			playerIconShadowFn(icon, iconConnection, 0, 1, danmakuFollowIconShadowInk, iconInk)
		}
	})
	// TODO(mygo 1.0): this handler changes a.DanmakuAutoScroll, a.danmakuScrollIdx, a.danmakuScrollPending, a.danmakuVisibleFirst, a.danmakuVisibleLast, a.danmakuListReady, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
	b.OnClick(func() {
		a.DanmakuAutoScroll = !a.DanmakuAutoScroll
		a.danmakuScrollIdx = -1
		a.danmakuScrollPending = false
		a.danmakuVisibleFirst, a.danmakuVisibleLast = -1, -1
		a.danmakuListReady = false
		if a.Act.PersistFollow != nil {
			a.Act.PersistFollow()
		}
	})
}

// subtitleFollowButton 是字幕页的「跟随播放」开关。形态与弹幕跟随一致，
// 但状态独立：看字幕时通常希望自动滚到当前句，而不是沿用弹幕的跟随状态。
func (a *App) subtitleFollowButton() {
	label := pick(a.SubtitleFollow, "暂停跟随字幕", "跟随字幕")
	b := ui.ButtonBase().Key("sub-follow").Style(style.Width(32), style.Height(32), style.Radius(Radius), style.Align(style.Center), style.Justify(style.Center)).
		Label(label).Tooltip(label).Role(ui.RoleToggleButton).Checked(a.SubtitleFollow)
	a.Theme.headerAction(b, a.SubtitleFollow, Radius)
	b.Children(func() {
		ink := pick(a.SubtitleFollow, style.Hex("#0369a1"), style.Hex("#64748b"))
		// TODO(mygo 1.0): .TextColor(a.Theme.text(ink)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Icon(iconConnection).Style(style.Width(18), style.Height(18), style.TextColor(a.Theme.text(ink)))
	})
	// TODO(mygo 1.0): this handler changes a.SubtitleFollow, a.subtitleScrollIdx, a.subtitleScrollPending, a.subtitleVisibleFirst, a.subtitleVisibleLast, a.subtitleListReady, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
	b.OnClick(func() {
		a.SubtitleFollow = !a.SubtitleFollow
		a.subtitleScrollIdx = -1
		a.subtitleScrollPending = false
		a.subtitleVisibleFirst, a.subtitleVisibleLast = -1, -1
		a.subtitleListReady = false
		if a.Act.PersistFollow != nil {
			a.Act.PersistFollow()
		}
	})
}

// subtitleLyricsButton 是字幕页的桌面字幕开关。
func (a *App) subtitleLyricsButton() {
	label := pick(a.LyricsEnabled, "关闭桌面字幕", "打开桌面字幕")
	b := ui.ButtonBase().Key("sub-lyrics").Style(style.Width(32), style.Height(32), style.Radius(Radius), style.Align(style.Center), style.Justify(style.Center)).
		Label(label).Tooltip(label).Role(ui.RoleToggleButton).Checked(a.LyricsEnabled)
	a.Theme.headerAction(b, a.LyricsEnabled, Radius)
	b.Children(func() {
		ink := pick(a.LyricsEnabled, style.Hex("#0369a1"), style.Hex("#64748b"))
		// TODO(mygo 1.0): .TextColor(a.Theme.text(ink)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Icon(iconHalo).Style(style.Width(18), style.Height(18), style.TextColor(a.Theme.text(ink)))
	})
	// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
	b.OnClick(func() {

		if a.Act.ToggleDesktopLyrics != nil {
			a.Act.ToggleDesktopLyrics()

		}

	})
}

// chapterAt 返回当前时间所在的章节下标，-1 表示不在任何章节内。
func chapterAt(chs []Chapter, pos float64) int {
	for i, ch := range chs {
		if ch.To > ch.From && pos >= ch.From && pos < ch.To {
			return i
		}
	}
	return -1
}

// subtitleIndexAt 返回当前时间对应的字幕下标（二分查找最后一条 From<=pos）。
func subtitleIndexAt(cues []SubtitleCue, pos float64) int {
	lo, hi := 0, len(cues)
	for lo < hi {
		mid := (lo + hi) / 2
		if cues[mid].From <= pos {
			lo = mid + 1
		} else {
			hi = mid
		}
	}
	i := lo - 1
	if i < 0 {
		return -1
	}
	// 已经过了这一句的结束时间也保留它：句间空隙继续显示上一句，比突然空白
	// 更接近演唱/讲座字幕的阅读习惯。
	return i
}

// chaptersBody 是章节页：按时间排的章节卡片，当前章节高亮，点击跳转。
func (a *App) chaptersBody() {
	if len(a.Chapters) == 0 {
		if a.ExtrasLoading {
			a.emptyNote("正在加载章节…")
		} else {
			a.emptyNote("当前视频没有章节信息")
		}
		return
	}
	l := a.ListFor(a.Drawer)
	a.holdScrollBody(l)
	cur := chapterAt(a.Chapters, a.Pos)
	ui.ScrollView().Style(style.Width(style.Fill), style.Grow(1), style.Padding(8, 24)).Key(scrollKey("chapters", l)).TrackScroll(l.Scroll).Children(func() {
		ui.Column().Style(style.Width(style.Fill), style.Gap(6)).Children(func() {
			// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			for i, ch := range a.Chapters {
				i, ch := i, ch
				active := i == cur
				b := ui.ButtonBase().Key(fmt.Sprintf("chapter-%d", i)).Style(style.Width(style.Fill), style.Padding(10, 8), style.Radius(8), style.Align(style.Start), style.BorderWidth(1), style.BorderColor(style.Transparent))
				// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
				if active {
					// TODO(mygo 1.0): .BorderColor is an attribute now: put s.BorderColor(…) in the element's Style, given a signal or a function of the state
					// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
					b.Style(style.Background(style.Hex("#0ea5e9").Alpha(0.14)), style.BorderColor(style.Hex("#0ea5e9").Alpha(0.35)))
				} else if elHovered(b, "drawer.go:3211") {
					// TODO(mygo 1.0): .BorderColor is an attribute now: put s.BorderColor(…) in the element's Style, given a signal or a function of the state
					// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
					b.Style(style.Background(a.Theme.surface(style.Hex("#ffffff").Alpha(0.28), "#1b2c43", .8)), style.BorderColor(style.Hex("#64748b").Alpha(0.18)))
				}
				b.Children(func() {
					ui.Row().Style(style.Width(style.Fill), style.Gap(10), style.Align(style.Center)).Children(func() {
						// TODO(mygo 1.0): .TextColor(a.Theme.text(style.Hex("#0369a1"))) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(fmtTime(ch.From)).Style(style.FontSize(12), style.FontWeight(650), style.TextColor(a.Theme.text(style.Hex("#0369a1"))), style.Width(48), style.NoShrink(true))
						ui.Column().Style(style.Grow(1)).Children(func() {
							// TODO(mygo 1.0): .TextColor(a.Theme.text(pick(active, style.Hex("#0369a1"), style.Hex("#334155")))) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text(ch.Title).Style(style.FontSize(13), style.MaxLines(2), style.TextColor(a.Theme.text(pick(active, style.Hex("#0369a1"), style.Hex("#334155")))))
						})
					})
				})
				// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
				b.OnClick(func() {

					if a.Act.Seek != nil {
						a.Act.Seek(ch.From)

					}

				})
			}
		})
	})
}

// subtitleTrackPicker 是字幕版本 / 语言选择条。B 站同一视频可能有
// 人工中文字幕、AI 字幕、英文字幕等多条轨；只显示 label，轨数据仍由
// controller 按 URL 重新下载。
func (a *App) subtitleTrackPicker() {
	ui.Row().Style(style.Width(style.Fill), style.NoShrink(true), style.Height(36), style.Padding(8, 24, 0, 24), style.Gap(6), style.Align(style.Center)).Children(func() {
		// TODO(mygo 1.0): .TextColor(a.Theme.text(style.Hex("#94a3b8"))) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text("字幕版本").Style(style.FontSize(11), style.TextColor(a.Theme.text(style.Hex("#94a3b8"))), style.NoShrink(true))
		// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		for i, tr := range a.SubtitleTracks {
			i, tr := i, tr
			label := SubtitleTrackLabel(tr)
			// 优先按明确选中的 ID / URL 判定：同语言的人工轨和 AI 轨
			// 不能同时高亮，否则用户分不清当前到底用的哪一条。
			active := false
			switch {
			case a.SubtitleTrackID != "":
				active = tr.ID != "" && strings.EqualFold(a.SubtitleTrackID, tr.ID)
			case a.SubtitleTrackURL != "":
				active = SubtitleURLKey(a.SubtitleTrackURL) == SubtitleURLKey(tr.URL)
			default:
				active = a.SubtitleLang != "" && strings.EqualFold(a.SubtitleLang, tr.Lan)
			}
			b := ui.ButtonBase().Key(fmt.Sprintf("subtitle-track-%d", i)).
				Style(style.Height(26), style.Padding(0, 10), style.Radius(7), style.Align(style.Center), style.Justify(style.Center)).Label(label).Tooltip(label)
			if active {
				// TODO(mygo 1.0): .BorderColor is an attribute now: put s.BorderColor(…) in the element's Style, given a signal or a function of the state
				// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
				b.Style(style.Background(style.Hex("#0ea5e9").Alpha(0.16)), style.BorderColor(style.Hex("#0ea5e9").Alpha(0.45)))
			} else {
				// TODO(mygo 1.0): .BorderColor is an attribute now: put s.BorderColor(…) in the element's Style, given a signal or a function of the state
				// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
				b.Style(style.Background(a.Theme.surface(style.Hex("#ffffff").Alpha(0.22), "#1b2c43", .8)), style.BorderColor(style.Hex("#64748b").Alpha(0.16)))
			}
			// TODO(mygo 1.0): .BorderWidth is an attribute now: put s.BorderWidth(…) in the element's Style, given a signal or a function of the state
			b.Style(style.BorderWidth(1))
			b.Children(func() {
				// TODO(mygo 1.0): .TextColor(a.Theme.text(pick(active, style.Hex("#0369a1"), style.Hex("#475569")))) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(label).Style(style.FontSize(11), style.TextColor(a.Theme.text(pick(active, style.Hex("#0369a1"), style.Hex("#475569")))), style.SingleLine(true))
			})
			// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
			b.OnClick(func() {

				if a.Act.SelectSubtitle != nil {
					a.Act.SelectSubtitle(i)

				}

			})
		}
	})
}

// subtitlesBody 是字幕文稿页：虚拟化列表 + 当前句高亮，点击任意一句跳转。
func (a *App) subtitlesBody() {
	if len(a.SubtitleTracks) > 1 {
		a.subtitleTrackPicker()
	}
	if len(a.Subtitles) == 0 {
		switch {
		case a.SubtitlesLoading || a.ExtrasLoading:
			a.emptyNote("正在加载字幕…")
		case len(a.SubtitleTracks) == 0:
			a.emptyNote("当前视频没有字幕")
		default:
			a.emptyNote("字幕加载失败")
		}
		return
	}
	l := a.ListFor(a.Drawer)
	st := a.subtitleList
	st.key = func(i int) any {
		// 下标保证唯一：同一时间点 / 同一句文本可能在 BCC 里重复出现。
		return fmt.Sprintf("sub-%d-%d", i, int(a.Subtitles[i].From*1000))
	}
	cur := subtitleIndexAt(a.Subtitles, a.Pos)
	if a.SubtitleFollow && cur >= 0 {
		first, last := st.Visible()
		if a.subtitleScrollPending {
			// ScrollTo 的目标通常下一帧才反映到 Visible()；等落地后清掉
			// pending，否则接下来用户滚动会被误判成跟随自己的滚动。
			if first <= cur && cur <= last {
				a.subtitleScrollPending = false
			}
		} else if a.subtitleListReady && a.subtitleVisibleFirst >= 0 &&
			(first != a.subtitleVisibleFirst || last != a.subtitleVisibleLast) {
			// 没有我们的 ScrollTo，却看到视口移动 = 用户主动滚动。即使当前句
			// 还在视口里也尊重用户，先停止跟随；再点跟随键才恢复。
			a.SubtitleFollow = false
			if a.Act.PersistFollow != nil {
				a.Act.PersistFollow()
			}
		}
		if a.SubtitleFollow && cur != a.subtitleScrollIdx {
			st.ScrollTo(cur, style.Center)
			a.subtitleScrollIdx = cur
			a.subtitleScrollPending = true
		}
		// 第一帧 List 还没有可用的 Visible()，基线要等 Ready 后再记。
		if a.subtitleListReady {
			a.subtitleVisibleFirst, a.subtitleVisibleLast = first, last
		}
	}
	a.holdListScroll(&l.liftHold, st, l.GridScroll, true)
	list := listRows(st, len(a.Subtitles), func(i int) {
		cue := a.Subtitles[i]
		active := i == cur
		b := ui.ButtonBase().Key(fmt.Sprintf("subtitle-%d", i)).Style(style.Width(style.Fill), style.Padding(8, 10), style.Radius(8), style.Align(style.Start))
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		if active {
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			b.Style(style.Background(style.Hex("#0ea5e9").Alpha(0.13)))
		} else if elHovered(b, "drawer.go:3344") {
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			b.Style(style.Background(a.Theme.surface(style.Hex("#ffffff").Alpha(0.26), "#1b2c43", .8)))
		}
		b.Children(func() {
			ui.Row().Style(style.Width(style.Fill), style.Gap(10), style.Align(style.Start)).Children(func() {
				// TODO(mygo 1.0): .TextColor(a.Theme.text(pick(active, style.Hex("#0369a1"), style.Hex("#64748b")))) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(fmtTime(cue.From)).Style(style.FontSize(12), style.FontWeight(650), style.TextColor(a.Theme.text(pick(active, style.Hex("#0369a1"), style.Hex("#64748b")))), style.Width(48), style.NoShrink(true))
				// TODO(mygo 1.0): .TextColor(a.Theme.text(pick(active, style.Hex("#0f172a"), style.Hex("#475569")))) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(cue.Content).Style(style.FontSize(13), style.MaxLines(3), style.TextColor(a.Theme.text(pick(active, style.Hex("#0f172a"), style.Hex("#475569")))))
			})
		})
		// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
		b.OnClick(func() {

			if a.Act.Seek != nil {
				a.Act.Seek(cue.From)

			}

		})
	})
	list.Style(style.Width(style.Fill), style.Grow(1), style.Gap(2), style.Padding(8, 24)).Key(scrollKey("grid", l)).TrackScroll(l.GridScroll)
	st.apply(list)
	st.observe(list)
	// 第一帧 List 还没布局，Visible() 不代表用户滚动；下一帧起才启用
	// 「视口变化 = 主动滚动」的判定。
	a.subtitleListReady = true
}

// danmakuGroup 是同一秒的弹幕组（原版 DanmakuTimeGroup）。
type danmakuGroup struct {
	Second int
	// Entries 是这一秒里去重后的弹幕，按出现次数从多到少排。
	Entries []danmakuEntry
	// TotalCount 是这一秒的原始总条数。
	TotalCount int
}

type danmakuEntry struct {
	Text  string
	Color int
	Count int
}

// groupDanmaku 按秒分组：同一秒内相同文本合并计数，组内按次数排序
// （原版 groupedDanmaku 的逻辑）。
func groupDanmaku(list []Danmaku) []danmakuGroup {
	type key struct {
		second int
		text   string
	}
	counts := map[key]*danmakuEntry{}
	order := map[int][]string{}
	var seconds []int
	for _, d := range list {
		sec := int(d.Time)
		text := strings.Join(strings.Fields(d.Text), " ")
		k := key{sec, text}
		if _, ok := counts[k]; !ok {
			counts[k] = &danmakuEntry{Text: text, Color: d.Color}
			if _, seen := order[sec]; !seen {
				seconds = append(seconds, sec)
			}
			order[sec] = append(order[sec], text)
		}
		counts[k].Count++
	}
	out := make([]danmakuGroup, 0, len(seconds))
	for _, sec := range seconds {
		g := danmakuGroup{Second: sec}
		seenText := map[string]bool{}
		for _, text := range order[sec] {
			if seenText[text] {
				continue
			}
			seenText[text] = true
			g.Entries = append(g.Entries, *counts[key{sec, text}])
			g.TotalCount += counts[key{sec, text}].Count
		}
		// 组内按出现次数从多到少（原版排序）。
		for i := 1; i < len(g.Entries); i++ {
			for j := i; j > 0 && g.Entries[j].Count > g.Entries[j-1].Count; j-- {
				g.Entries[j], g.Entries[j-1] = g.Entries[j-1], g.Entries[j]
			}
		}
		out = append(out, g)
	}
	// 按秒升序（原版 sort）。
	for i := 1; i < len(out); i++ {
		for j := i; j > 0 && out[j].Second < out[j-1].Second; j-- {
			out[j], out[j-1] = out[j-1], out[j]
		}
	}
	return out
}

// danmakuGroups 返回按秒分组的弹幕，带缓存。
//
// 分组要建 map、排序，弹幕列表又长；滚动时视图每帧重建，每帧重算几十毫秒
// 的分配 + 排序就是卡顿的来源。只在弹幕切片真的换了（换集 / 加载完成）时
// 重算，用底层数组首地址 + 长度当身份键。
func (a *App) danmakuGroups() []danmakuGroup {
	if a.dmGroups == nil || !sameSlice(a.dmGroupsSrc, a.Danmaku) {
		a.dmGroupsSrc, a.dmGroups = a.Danmaku, groupDanmaku(a.Danmaku)
	}
	return a.dmGroups
}

// danmakuInk 把弹幕颜色转成显示色：太亮/太暗时换对比色（原版 getColorStyle
// 的 YIQ 亮度逻辑）。dark 为真时按深色底选亮字；现在是“应用外观”的深色
// 模式，不再用只影响播放栏的 Theme.Dark。
//
// 原版逻辑（isDarkMode = false）：
//
//	brightness > 200               → #1a1a1a
//	160 < brightness < 200 且 < 170 → #333333
//	其他                           → 原色 hex
//	color = 0                      → #000000（原版 (0).toString(16).padStart(6,"0")）
//
// 深色底（dark）：亮度 >200 直接用白字，160–200 抬到 #e0e0e0；无颜色 / 纯黑
// 也改成白色，否则深色抽屉上默认弹幕是看不见的黑字。
func danmakuInk(color int, dark bool) style.Color {
	if color <= 0 {
		if dark {
			return style.Hex("#ffffff")
		}
		return style.Hex("#000000")
	}
	r := (color >> 16) & 0xff
	g := (color >> 8) & 0xff
	b := color & 0xff
	brightness := (float64(r)*299 + float64(g)*587 + float64(b)*114) / 1000
	if brightness > 200 {
		if dark {
			return style.Hex("#ffffff")
		}
		return style.Hex("#1a1a1a")
	}
	if brightness > 160 && brightness < 200 {
		if dark && brightness > 180 {
			return style.Hex("#e0e0e0")
		}
		if !dark && brightness < 170 {
			return style.Hex("#333333")
		}
	}
	return style.RGB(uint8(r), uint8(g), uint8(b))
}

// danmakuListInk 是弹幕列表里用的墨色。
//
// 用户 2026-10-18 晚间 ⑤ 曾要求固定走浅色分支：当时抽屉玻璃恒为浅色，
// 把只影响播放栏的 Theme.Dark 当成弹幕背景会把默认白弹幕翻成白字白底。
// 现在“应用外观 → 深色”真的会把抽屉玻璃变深，弹幕文字必须跟着外观走，
// 否则默认弹幕（无颜色 / 白）在深色底上就是黑字，读不清。判据用
// Theme.Mode（全应用外观），不是 Theme.Dark（只描述播放栏材质）。
func danmakuListInk(color int, dark bool) style.Color { return danmakuInk(color, dark) }

// nearestGroup 返回当前播放时间最近的弹幕组下标（原版 danmakuList 的
// currentIndex）：先二分找到第一个 second ≥ pos 的组，再和它前一组比距离，
// 取更近的那个。不是「最后一个不超过 pos 的组」。
func nearestGroup(groups []danmakuGroup, pos float64) int {
	n := len(groups)
	if n == 0 {
		return -1
	}
	low, high := 0, n
	for low < high {
		mid := (low + high) >> 1
		if float64(groups[mid].Second) < pos {
			low = mid + 1
		} else {
			high = mid
		}
	}
	if low == 0 {
		return 0
	}
	if low == n {
		return n - 1
	}
	if pos-float64(groups[low-1].Second) <= float64(groups[low].Second)-pos {
		return low - 1
	}
	return low
}

// danmakuCurrentIndex 返回当前播放位置最近的弹幕组下标（原版 danmakuList 的
// currentIndex）。它与「自动跟随」开关**无关**：原版开关只决定要不要把当前组
// 滚进视野（useEffect 里的 isAutoScroll），is-current 高亮只看 currentTime。
// 此前两者被耦合成 `if a.DanmakuAutoScroll && a.Pos > 0`，于是关掉跟随、当前
// 组的时间胶囊就不再变蓝；也丢了原版 currentTime 初始 0 时高亮首组的行为
// （原版 currentIndex 在 currentTime >= 0 时就取最近组，0 对应首组）。
func (a *App) danmakuCurrentIndex(groups []danmakuGroup) int {
	if len(groups) == 0 || a.Pos < 0 {
		return -1
	}
	return nearestGroup(groups, a.Pos)
}

// fmtClock 把秒格式化成弹幕时间标签的 mm:ss（原版 formatTime 用
// padStart(2, "0") 把分秒都补到两位；分钟不进位，超过 60 分就是 62:05）。
func fmtClock(sec float64) string {
	if sec < 0 || sec != sec {
		sec = 0
	}
	s := int(sec)
	return fmt.Sprintf("%02d:%02d", s/60, s%60)
}

// danmakuBody 画弹幕列表（评论列表见 repliesBody，由 drawerBody 按 tab 分派）。
// 弹幕按秒分组：组头「时间 + N 条」，组内去重、按次数排序、重复显示 ×N，
// 文字用弹幕自身颜色（太亮/太暗换对比色）——对齐原版 danmakuList。
// dmChipScroll 返回某个弹幕分组「消息列」的内滚动状态（跨帧存活）。
func (a *App) dmChipScroll(second int) *ui.ScrollState {
	if a.dmChipScrolls == nil {
		a.dmChipScrolls = map[int]*ui.ScrollState{}
	}
	sc := a.dmChipScrolls[second]
	if sc == nil {
		sc = ui.NewScrollState()
		a.dmChipScrolls[second] = sc
	}
	return sc
}

func (a *App) danmakuBody() {
	c := ui.Current()
	if len(a.Danmaku) == 0 {
		a.emptyNote("暂无弹幕")
		return
	}
	groups := a.danmakuGroups()

	// 当前组高亮：只跟播放位置走（见 danmakuCurrentIndex），与「自动跟随」
	// 开关无关；滚动另受开关约束（见下方 ScrollIntoView）。
	cur := a.danmakuCurrentIndex(groups)

	// 弹幕数据换了来源（换集 / 浏览到另一条视频）就重置虚拟列表的滚动位置与
	// 行高，否则新一集会沿用上一条的锚点。来源以 DanmakuCid（已加载数据属于
	// 谁）为准，不再看正在播放的 Track —— 抽屉跟的是浏览中那条（原版
	// videoInfo），两者可能不是同一条。
	if a.DanmakuCid != 0 && a.DanmakuCid != a.danmakuCid {
		a.danmakuList = &listState{}
		a.danmakuScroll = ui.NewScrollState()
		a.danmakuCid = a.DanmakuCid
		a.danmakuScrollIdx = -1
		a.danmakuScrollPending = false
		a.danmakuVisibleFirst, a.danmakuVisibleLast = -1, -1
		a.danmakuListReady = false
	}

	// 跟随当前组：在构建 List 前先处理视口变化。和字幕页同一套状态机：
	// 没有我们的 ScrollTo 却看到 Visible() 变化 = 用户手动滚动，立即关掉
	// 跟随并落盘；等用户再点跟随键才恢复。
	if a.DanmakuAutoScroll && cur >= 0 {
		first, last := a.danmakuList.Visible()
		if a.danmakuScrollPending {
			if first <= cur && cur <= last {
				a.danmakuScrollPending = false
			}
		} else if a.danmakuListReady && a.danmakuVisibleFirst >= 0 &&
			(first != a.danmakuVisibleFirst || last != a.danmakuVisibleLast) {
			a.DanmakuAutoScroll = false
			if a.Act.PersistFollow != nil {
				a.Act.PersistFollow()
			}
		}
		// 还没滚到位（pending）就每帧重发：列表每帧重建，只发一次的话
		// 目标只落在当帧那个列表元素上，下一帧就被状态还原回顶部。
		if a.DanmakuAutoScroll && (a.danmakuScrollIdx != cur || a.danmakuScrollPending) {
			a.danmakuList.ScrollTo(cur, style.Center)
			a.danmakuScrollIdx = cur
			a.danmakuScrollPending = true
		}
		if a.danmakuListReady {
			a.danmakuVisibleFirst, a.danmakuVisibleLast = first, last
		}
	}

	// 虚拟化：这条列表在 bba0c7c 里从 ui.List 改成了 ui.Column，之后每帧都重建
	// **所有**分组行（分组上千时是主要开销之一）。恢复 ui.List 后只建可见的
	// 十几行。
	theme := a.Theme
	// 弹幕分组行与胶囊的配色按平台选值（原版 body.platform-linux 那组覆写）：
	// 原生版主平台就是 Linux，无 backdrop-filter 时要用不透明兜底。
	linux := isLinux()
	// 弹幕分组行的列宽/间距随窗口宽度收窄（原版 .danmaku-time-group 的
	// @media (max-width: 420px)）：这一帧算一次，传给每行复用。
	row := danmakuRowLayoutFor(windowWidth())
	// 分组与消息列的 max-height 用 dvh（视口高度）：这一帧取一次。
	// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
	viewportH := c.Size().Get().Height
	// TODO(mygo 1.0): ui.List takes the items and a key in 1.0, not a *ListState: ui.List(items, func(it T) K { … }, func(it T, r ui.ListRow) { … }); what ListState held are the list's methods (.Select, .SelectMany, .FollowEnd, .RowHeight…)
	list := listRows(a.danmakuList, len(groups), func(i int) {
		a.danmakuGroupRow(groups[i], i == cur, theme, row, linux, viewportH)
	})
	list.Style(style.Width(style.Fill), style.Grow(1), style.Padding(8, 10, 16, 10)).Key(scrollKey("danmaku", a.danmakuList)).TrackScroll(a.danmakuScroll)
	a.danmakuList.bind(a.danmakuScroll)
	a.danmakuList.apply(list)
	a.danmakuList.observe(list)

	// 第一帧 List 还没有可用的 Visible()；下一帧起才启用「视口变化 =
	// 用户滚动」的判定。
	a.danmakuListReady = true
}

// danmakuGroupRow 画一个弹幕分组行（原版 .danmaku-time-group）：整行 grid
// （时间列 + 1fr 消息列）、底部 1px 分隔线；组之间没有间距，靠这条线分开。
// 列宽/间距/inline 内边距由 l 给出（宽窗 64/10/12，≤420 时 54/8/10）。
// viewportH 是窗口高度，用来算 .danmaku-time-group 的 80dvh 上限与
// .danmaku-message-list 的 calc(80dvh - 20px) 内滚动高度。
// 由 danmakuBody 的虚拟列表按需构建。
func (a *App) danmakuGroupRow(g danmakuGroup, isCur bool, t Theme, l danmakuRowLayout, linux bool, viewportH float32) {
	// TODO(mygo 1.0): .Gap(l.Gap) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
	box := ui.Row().Key(fmt.Sprintf("dmg-%d", g.Second)).Style(style.Width(style.Fill), style.Margin(2, 0), style.Gap(l.Gap), style.Align(style.Start), style.Padding(11, l.PadInline, 13))
	// 原版 `.danmaku-time-group` 是 `max-height:80dvh; overflow:hidden`：
	// 消息列的内滚动高度是 80dvh-20，再加分组上下 padding 24，会比 80dvh
	// 多 4px，原版由 overflow:hidden 裁掉；这里同样封顶并裁剪。
	if h := danmakuGroupMaxHeight(viewportH); h > 0 {
		// TODO(mygo 1.0): .MaxHeight is an attribute now: put s.MaxHeight(…) in the element's Style, given a signal or a function of the state
		box.Style(style.MaxHeight(h))
		// TODO(mygo 1.0): .Clip is an attribute now: put s.Overflow(s.Clip) in the element's Style, given a signal or a function of the state
		box.Style(style.Overflow(style.Clip))
	}
	// 悬停/当前态只改底部分隔线的颜色（原版如此，不铺底色）；原版
	// `.danmaku-time-group` 是 `transition: border-color 150ms ease`。
	sep, hoverSep, curSep := danmakuSepColors(linux)
	sepTarget := sep
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	switch {
	case isCur:
		sepTarget = curSep
	case elHovered(box, "drawer.go:3652"):
		sepTarget = hoverSep
	}
	// TODO(mygo 1.0): .InsetShadow is an attribute now: put s.Shadow(s.BoxShadow{X, Y, Blur, Spread, Color, Inset: true}) in the element's Style, given a signal or a function of the state; an element's shadows, outer and inset, are one s.Shadow(first, more…), in their order
	sepAnim := drawerFadeColorLive(box, "dmg-sep", sepTarget, danmakuBorderAnim)
	box.Style(style.Dynamic(func() style.Attr {
		return style.Shadow(style.BoxShadow{X: 0, Y: -1, Blur: 0, Spread: 0, Color: sepAnim(), Inset: true})
	}))
	box.Children(func() {
		// 左列（宽窗 64 / ≤420 时 54）：时间标签 + 「N 条」，右缘一线分隔
		//（.danmaku-time-head）。右缘用 x=-1 的内影（正 x 画的是左缘）。
		// `.danmaku-time-head` 的 border-right 是写死的 rgba(100,116,139,.14)，
		// Linux 覆写只动分组自身的 border-color，不动这条，所以它不随平台变。
		// TODO(mygo 1.0): .Width(l.Col) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .InsetShadow(style.Hex("#64748b").Alpha(0.14)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Shadow(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Style(style.Width(l.Col), style.NoShrink(true), style.Gap(4), style.Justify(style.Center), style.Align(style.Start), style.Shadow(style.BoxShadow{X: -1, Y: 0, Blur: 0, Spread: 0, Color: style.Hex("#64748b").Alpha(0.14), Inset: true})).Children(func() {
			lbl := numericText(fmtClock(float64(g.Second))).Style(style.FontSize(13), style.FontWeight(700), style.Height(danmakuLabelHeight), style.Padding(0, 5), style.Radius(6))
			// 当前组：时间标签变实心蓝胶囊（原版 .is-current 的 label）。
			// 原版 `.danmaku-time-label` 的
			// `transition: background-color 140ms ease, color 140ms ease`——
			// 底色 / 墨色都走过渡（阴影无动画通道，当帧切换）。
			labelBG := style.Transparent
			labelInk := style.Hex("#334155")
			if isCur {
				labelBG = style.Hex("#0284c7")
				labelInk = style.Hex("#ffffff")
			}
			labelBGAnim := drawerFadeColorLive(lbl, fmt.Sprintf("dmg-label-bg:%d", g.Second), labelBG, drawerFadeAnim)
			labelInkAnim := drawerFadeColorLive(lbl, "dmg-label-ink", labelInk, drawerFadeAnim)
			lbl.Style(style.Background(labelBGAnim), style.TextColor(func() style.Color {
				return a.Theme.text(labelInkAnim())
			}))
			if isCur {
				lbl.Style(style.Shadow(style.BoxShadow{X: 0, Y: 1, Blur: 0, Spread: 0, Color: style.Hex("#ffffff").Alpha(0.28), Inset: true}), style.Shadow(style.BoxShadow{X: 0, Y: 2, Blur: 7, Spread: 0, Color: style.Hex("#0284c7").Alpha(0.22)}))
			}
			// .danmaku-time-total：11px #64748b（当前组转蓝加粗），
			// `line-height:1.2`（11×1.2=13.2）由显式盒高 + 字形上移复现，
			// 否则框架的自然行盒（约 17）会把左列撑高约 4px。
			// TODO(mygo 1.0): .TextColor(a.Theme.text(style.Hex("#64748b"))) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			tot := ui.Textf("%d 条", g.TotalCount).Style(style.FontSize(11), style.TextColor(a.Theme.text(style.Hex("#64748b"))), style.Height(danmakuTotalHeight), style.Padding(danmakuTotalShift, 0, 0, 0))
			if isCur {
				// TODO(mygo 1.0): .FontWeight is an attribute now: put s.FontWeight(…) in the element's Style, given a signal or a function of the state
				// TODO(mygo 1.0): .TextColor is an attribute now: put s.TextColor(…) in the element's Style, given a signal or a function of the state
				tot.Style(style.TextColor(a.Theme.text(style.Hex("#0369a1"))), style.FontWeight(700))
			}
		})

		// 右列：消息横排换行的一串小胶囊（.danmaku-message-list，
		// align-items/align-content 都是 center）。原版给这列
		// `max-height: calc(80dvh - 20px); overflow-y: auto`：同一秒弹幕很多时
		// 在分组内滚动，而不是把整行无限拉长（此前原生版就是后者）。
		// TODO(mygo 1.0): .MaxHeight(danmakuMessageListMaxHeight(viewportH)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.MaxHeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.ScrollView().Key(fmt.Sprintf("scroll:dmchip:%d", g.Second)).TrackScroll(a.dmChipScroll(g.Second)).Style(style.Grow(1), style.MinWidth(0), style.MaxHeight(danmakuMessageListMaxHeight(viewportH))).Children(func() {
			ui.Row().Style(style.Wrap(true), style.Gap(6), style.Align(style.Center), style.AlignContent(style.Center)).Children(func() {
				for _, e := range g.Entries {
					// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
					paint := danmakuChipPaint(isCur, elHovered(box, "drawer.go:3704"), linux)
					if a.Theme.Mode == "dark" {
						paint.BG, paint.Border, paint.Inset = a.Theme.Glass, a.Theme.GlassBorder, a.Theme.Highlight
					}
					chip := ui.Row().Key(fmt.Sprintf("dmg-%d-%s", g.Second, e.Text)).
						Style(style.Height(27), style.MinWidth(32), style.Padding(3, 7, 3, 9), style.Gap(5), style.Radius(8), style.Align(style.Center))
					// 原版是白色半透明小胶囊（无 backdrop-filter）：填充而非真玻璃。
					// 原版 `.danmaku-message-row` 的
					// `transition: background-color/border-color 140ms ease`。
					// TODO(mygo 1.0): .Shadow is an attribute now: put s.Shadow(s.BoxShadow{X, Y, Blur, Spread, Color}) in the element's Style, given a signal or a function of the state; an element's shadows, outer and inset, are one s.Shadow(first, more…), in their order
					// TODO(mygo 1.0): .InsetShadow is an attribute now: put s.Shadow(s.BoxShadow{X, Y, Blur, Spread, Color, Inset: true}) in the element's Style, given a signal or a function of the state; an element's shadows, outer and inset, are one s.Shadow(first, more…), in their order
					// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
					// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
					chip.Style(style.Background(drawerFadeColorLive(chip, "dmg-chip-bg", paint.BG, drawerFadeAnim)), style.BorderWidth(1), style.BorderColor(drawerFadeColorLive(chip, "dmg-chip-border", paint.Border, drawerFadeAnim)), style.Shadow(style.BoxShadow{X: 0, Y: 1, Blur: 0, Spread: 0, Color: paint.Inset, Inset: true}), style.Shadow(style.BoxShadow{X: 0, Y: 2, Blur: paint.ShadowBlur, Spread: 0, Color: paint.Shadow}))
					chip.Children(func() {
						// 原版 `.danmaku-message-text` 的文字层**没有底色**，白底只该来自
						// 胶囊本体（.danmaku-message-row 的 white .48 / Linux .9）。
						//
						// 但也确实有一条柔光阴影：`text-shadow: 0 1px 1px
						// rgba(255,255,255,.68)`（globals.css:4535）。此前用「白 .68 Absolute
						// **矩形**垫底」模拟它（见 4408e18），在胶囊里显出一块方形白底 ——
						// 用户报「弹幕文字默认白底，没有必要」，那条矩形被删掉了，阴影
						// 也跟着一起没了（残留差异）。
						//
						// 这里用与 CSS 同义的画法补回来：**字形的一份白色副本**下移 1px，
						// 由元素自己的 `.Draw` 在字形**之前**绘制（框架的 `.Draw` 先于本
						// 元素的字形，正好是 text-shadow 的层序）——只有字形轮廓外那 1px
						// 的偏移露出白，不再是矩形白底。
						danmakuText(e.Text, danmakuListInk(e.Color, a.Theme.Mode == "dark"))
						if e.Count > 1 {
							// .danmaku-repeat-count：小蓝胶囊 ×N。
							// 原版 height:18px; line-height:16px；框架自然行盒约 15px，
							// 显式 Height + Translate 压回原版高度。
							numericText(fmt.Sprintf("×%d", e.Count)).Style(style.FontSize(10), style.FontWeight(700), style.TextColor(a.Theme.text(style.Hex("#0369a1"))), style.Height(danmakuRepeatCountHeight), style.Padding(danmakuRepeatCountShift, 5, 0, 5), style.Radius(7), style.MinWidth(24), style.Background(a.Theme.surface(style.Hex("#e0f2fe").Alpha(0.70), "#1b4058", .94)), style.BorderWidth(1), style.BorderColor(t.Blue.Alpha(0.20)))
						}
					})
					// 点一条弹幕跳到它出现的时间（原版没有，但弹幕播放器都这么做）。
					// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
					chip.OnClick(func() {

						if a.Act.Seek != nil {
							a.Act.Seek(float64(g.Second))

						}

					})
				}
			})
		})
	})
}

// danmakuTextFont 是弹幕文字的字体（原版 `.danmaku-message-text`：13px / 650）。
var danmakuTextFont = fontOf(13, 650)

// danmakuTextLineH 是弹幕文字的行盒高（原版 `.danmaku-message-text` 的
// `line-height: 18px`）。
const danmakuTextLineH = 18

// danmakuText 画一条弹幕文字（原版 `.danmaku-message-text`：13px / 650 /
// line-height 18px / single-line）。
//
// 用户 2026-10-18 晚间再次报「弹幕文字默认白底」：原版 CSS 里文字本身**没有**
// background，白底只该来自胶囊本体 `.danmaku-message-row`；此前为了还原
// `text-shadow: 0 1px 1px rgba(255,255,255,.68)` 在文字下面垫的那层白色柔光
// 副本，在浅色玻璃上看起来就是文字自带的白底（用户看到的「白色背景」）。
// 用户明确要求去掉，这里恢复成**单层普通文字**：没有白层、没有阴影副本、
// 没有透明占位，墨色由调用点给（danmakuListInk）。
func danmakuText(s string, ink style.Color) ui.Element {
	// TODO(mygo 1.0): .FontSize(danmakuTextFont.Size) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .FontWeight(danmakuTextFont.Weight) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontWeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	return ui.Text(s).Style(style.FontSize(danmakuTextFont.Size), style.FontWeight(style.Weight(
		danmakuTextFont.Weight)), style.FixedLineHeight(danmakuTextLineH), style.TextColor(ink))
}

// danmakuSepColors 给出弹幕分组行分隔线（.danmaku-time-group 的 border-bottom）
// 在基础 / 悬停 / 当前组三态下的颜色。
//
// 原版对 Linux 有一组覆写（body.platform-linux .danmaku-time-group）：
// 基础 rgba(100,116,139,.18)、当前组 rgba(2,132,199,.34)。注意 Linux 下悬停
// **不改**分隔线：`.danmaku-time-group:hover` 的蓝线特异度是 (0,2,0)，被
// `body.platform-linux .danmaku-time-group` (0,2,1) 盖掉 —— 原版如此（悬停反馈
// 改由胶囊底色承担），这里如实照搬。
//
// 其它平台：基础 rgba(100,116,139,.14)、悬停 sky-500 rgba(14,165,233,.24)、
// 当前组 studio-blue rgba(2,132,199,.30)。
func danmakuSepColors(linux bool) (base, hover, cur style.Color) {
	if linux {
		base = style.Hex("#64748b").Alpha(0.18)
		return base, base, style.Hex("#0284c7").Alpha(0.34)
	}
	return style.Hex("#64748b").Alpha(0.14),
		style.Hex("#0ea5e9").Alpha(0.24),
		style.Hex("#0284c7").Alpha(0.30)
}

// chipPaint 是一种弹幕小胶囊（.danmaku-message-row）的底色 / 边 / 内高光 / 投影。
type chipPaint struct {
	BG, Border, Inset, Shadow style.Color
	ShadowBlur                float32
}

// danmakuChipPaint 返回弹幕小胶囊在某状态下的配色，逐条对应原版
// globals.css 里 .danmaku-message-row 的规则：
//
//	基础        底 rgba(255,255,255,.48) 边 .52 内高光 .72 投影 15,23,42 .045
//	:hover      底 rgba(255,255,255,.58) 边 .68（比基础**更实**，不是更淡）
//	.is-current 底 rgba(240,249,255,.76) 边 rgba(14,165,233,.48) 投影 2,132,199 .1
//
// 之前悬停写成白 .22（比基础 .42 更淡），当前组又用了饱和的 rgba(14,165,233,.2)
// —— 两个状态都与原版相反（悬停该变实、当前组该是极淡的蓝白）。
//
// linux 为真时叠上原版 `body.platform-linux .danmaku-message-row` 那条覆写：
// 底换近乎不透明的白 .9、边换 slate-400 .28、box-shadow none（Linux 没有
// backdrop-filter，不透明底才读得清，原版自己就这么兜底）。悬停态走
// `.danmaku-time-group:hover .danmaku-message-row`，特异度 (0,3,0) 高于 Linux
// 规则的 (0,2,1)，所以底/边盖回白 .58 / 白 .68，但 box-shadow 仍归 Linux 的
// none；is-current 也是 (0,3,0)，Linux 下与其它平台完全一样。
func danmakuChipPaint(isCur, hovered, linux bool) chipPaint {
	const white = "#ffffff"
	switch {
	case isCur:
		return chipPaint{
			BG:         style.Hex("#f0f9ff").Alpha(0.76),
			Border:     style.Hex("#0ea5e9").Alpha(0.48),
			Inset:      style.Hex(white).Alpha(0.82),
			Shadow:     style.Hex("#0284c7").Alpha(0.10),
			ShadowBlur: 7,
		}
	case hovered:
		p := chipPaint{
			BG:         style.Hex(white).Alpha(0.58),
			Border:     style.Hex(white).Alpha(0.68),
			Inset:      style.Hex(white).Alpha(0.72),
			Shadow:     style.Hex("#0f172a").Alpha(0.045),
			ShadowBlur: 6,
		}
		if linux {
			// box-shadow: none —— 内高光与投影都去掉。
			p.Inset, p.Shadow, p.ShadowBlur = style.Transparent, style.Transparent, 0
		}
		return p
	default:
		p := chipPaint{
			BG:         style.Hex(white).Alpha(0.48),
			Border:     style.Hex(white).Alpha(0.52),
			Inset:      style.Hex(white).Alpha(0.72),
			Shadow:     style.Hex("#0f172a").Alpha(0.045),
			ShadowBlur: 6,
		}
		if linux {
			// 底白 .9、边 slate-400 .28、box-shadow none。
			p.BG = style.Hex(white).Alpha(0.90)
			p.Border = style.Hex("#94a3b8").Alpha(0.28)
			p.Inset, p.Shadow, p.ShadowBlur = style.Transparent, style.Transparent, 0
		}
		return p
	}
}

// 评论列表的配色。原版把 HeroUI 的 default 调色板整套覆写成 slate 系
// （globals.css 里 [data-slot="wrapper"] .text-default-*），取名与选择器对齐：
//
//	replyInkName  昵称            .text-default-700 → #0f172a（字重 600）
//	replyInkMeta  时间/点赞/更多   .text-xs.text-default-400 → #64748b
//	              （基础 .text-default-400 是 #475569，但 .text-xs 那条更特异）
//	replyInkBody  正文            .leading-relaxed → #142033
//	replyInkPrim  楼中楼昵称      .text-primary-500 → #0284c7（字重 600）
//	replyInkSub   楼中楼正文      .text-default-600 → #1e293b
//	replyInkMuted 空态/加载中     .text-center.text-default-400 → #94a3b8
const (
	replyInkName  = "#0f172a"
	replyInkMeta  = "#64748b"
	replyInkBody  = "#142033"
	replyInkPrim  = "#0284c7"
	replyInkSub   = "#1e293b"
	replyInkMuted = "#94a3b8"
)

// replyMetaText 是评论用户名下方的「Lv.N · 时间」（原版恒带 Lv，0 级也显示）。
func replyMetaText(level int, when string) string {
	return fmt.Sprintf("Lv.%d · %s", level, when)
}

// commentTimeLocation 是评论时间格式化用的时区。原版是 webview 里的
// `new Date(ts*1000).toLocaleString("zh-CN")`，跟着**机器所在时区**走，
// 这里同样取本机时区。声明成变量是为了让测试能钉在一个固定时区断言
// （CI 的 runner 是 UTC，不钉就会假红，见 danmaku_test.go 的
// TestFormatCommentTime）。
var commentTimeLocation = time.Local

// FormatCommentTime 把评论发送时间（unix 秒）格式化成原版 danmakuList 的
// formatDate：`new Date(timestamp * 1000).toLocaleString("zh-CN")`。
//
// zh-CN 的 toLocaleString 长这样：`2023/11/15 06:13:20`——年/月/日之间用 `/`，
// 月与日**不补零**，时/分/秒补到两位并带秒。此前用
// `time.Format("2006-01-02 15:04")`，分隔符、补零、缺秒三处都与原版不同。
func FormatCommentTime(sec int64) string {
	t := time.Unix(sec, 0).In(commentTimeLocation)
	return fmt.Sprintf("%d/%d/%d %02d:%02d:%02d",
		t.Year(), int(t.Month()), t.Day(), t.Hour(), t.Minute(), t.Second())
}

// repliesBody 画评论列表（原版 danmakuList 的评论 tab）：玻璃卡片行 + 楼中楼
// 预览，滚到底自动加载下一页（原版 handleScroll，不是「加载更多」按钮）。
//
// 用 mygo 的虚拟化 ui.List 当滚动容器（只建可见的十几行）。此前这里是
// ui.Scroll + ui.Column 逐行构建：抽屉里驻留到上限的 120 行每帧全建一遍
// （头像、玻璃卡片、楼中楼），滚动时是主要开销；与弹幕列表 / 卡片网格同一机制。
// 行键取评论身份（见 commentKey），滑动窗口从头部释放已读那批时锚点行跟着
// 挪下标，视口停在原评论上不跳（见 main.go 的 retainComments）。
func (a *App) repliesBody() {
	c := ui.Current()
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if len(a.Comments) == 0 {
		// 清空（刷新 / 换视频）时把虚拟列表也复位，下一批评论从顶部开始，
		// 不沿用上一批的行锚点。
		// TODO(mygo 1.0): ui.ListState is gone: List takes items, a key and a row function; selection is a *ui.Signal[K] or a *ui.Set[K]
		a.repliesList = &listState{}
		a.repliesSrc = nil
		l := a.ListFor(a.Drawer)
		a.holdScrollBody(l)
		// 原版 .danmaku-scroll-area 的 padding 是 8px 10px 16px 10px
		// （上下不对称，底部多留 16 给最后一行）。
		ui.ScrollView().Style(style.Width(style.Fill), style.Grow(1), style.Padding(8, 10, 16, 10)).Key(scrollKey("replies-body", l)).TrackScroll(l.Scroll).Children(func() {
			switch {
			case a.RepliesLoading:
				a.emptyNote("评论加载中…")
			case a.RepliesLoadErr:
				message := a.RepliesError
				if message == "" {
					message = "评论加载失败，请重试"
				}
				a.emptyNote(message)
				a.commentLoadRetry(1)
			default:
				a.emptyNote("暂无评论")
			}
		})
		return
	}
	// 接口按热度分页，必须保持它的顺序。每次追加后再按发布时间全表排序，
	// 会把新页插到正在阅读的旧页中，也会让末行始终是同一条旧评论。
	comments := a.Comments

	// 评论数据换了来源（换集 / 浏览到另一条视频）就重置虚拟列表的滚动位置与
	// 行锚点，否则新一集会沿用上一条的锚点。来源以 ReplyOid（已加载评论属于
	// 谁）为准，不再看正在播放的 Track。
	if a.ReplyOid != 0 && a.ReplyOid != a.repliesCid {
		a.repliesList = &listState{}
		a.repliesCid = a.ReplyOid
		a.repliesSrc = nil
	}
	repliesChanged := !sameSlice(a.repliesSrc, comments)

	if repliesChanged {
		// 数据整批变化（翻页前插 / 封顶裁头）：按行键把视口钉回原来首行那条。
		if a.repliesAnchor != nil && a.repliesAnchorIdx >= 0 {
			for i := range comments {
				if keyEqual(a.repliesAnchor, commentKeyFor(comments[i])) {
					if i != a.repliesAnchorIdx {
						a.repliesList.ScrollToRowAt(i)
					}
					break
				}
			}
		}
		a.repliesSrc, a.repliesChangedAt = comments, c.Now()
	}
	if !repliesChanged {
		if first, _ := a.repliesList.Visible(); first >= 0 && first < len(comments) {
			a.repliesAnchor, a.repliesAnchorIdx = commentKeyFor(comments[first]), first
		}
	}

	// Visible 在布局后才更新。封顶裁头时行数不变，本帧读到的仍是旧底部，
	// 不能据此立即再翻页；同一帧的额外 build pass 也要等下一帧。
	layoutPending := a.repliesChangedAt.Equal(c.Now())
	if layoutPending {
		// 数据这一帧刚换：要再走一帧，等 List 布局完把新的可见范围写回来，
		// 才能判断要不要继续加载下一页 / 保住锚点。
		a.framePending = true
	}
	st := a.repliesList
	st.key = func(r int) any {
		if r < len(a.Comments) {
			cm := a.Comments[r]
			return commentKey{user: cm.User, sendTime: cm.SendTime, content: cm.Content}
		}
		return "comments-footer"
	}
	// 底部始终保留同一高度，加载/失败/空闲只切内容。否则用户在请求期间
	// 滚到底，提示行一消失就会缩短滚动范围，视口被向上夹回约 32px。
	n := len(comments)
	list := listRows(st, n+1, func(r int) {
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if r == n {
			ui.Row().Style(style.Width(style.Fill), style.Height(38), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
				if a.RepliesLoadErr {
					a.commentLoadRetry(a.ReplyPage + 1)
				} else if a.RepliesLoading {
					loadingH, loadingShift := textLineBox(12, textXsLH)
					// TODO(mygo 1.0): .TextColor(a.Theme.text(style.Hex(replyInkMuted))) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Height(loadingH) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Padding(loadingShift) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text("加载中...").Style(style.FontSize(12), style.TextColor(a.Theme.text(style.Hex(replyInkMuted))), style.Height(loadingH), style.Padding(loadingShift, 0, 0, 0))
				}
			})
			return
		}
		a.commentRow(comments[r])
	})
	list.Style(style.Width(style.Fill), style.Grow(1), style.Padding(8, 10, 16, 10)).Key(scrollKey("replies", st)).TrackScroll(a.repliesScroll)
	st.bind(a.repliesScroll)
	st.apply(list)
	st.observe(list)

	// 滚到底自动翻页（原版 handleScroll：距底 100px 内）。
	if first, last := st.Visible(); canLoadMoreComments(a.RepliesHasMore, a.RepliesLoading, first, last, n) &&
		!layoutPending && !a.RepliesLoadErr && !a.drawerClosing && a.Act.LoadComments != nil {
		a.Act.LoadComments(a.ReplyPage + 1)
	}
}

// 首屏与续页共用重试入口；失败不再被伪装成「暂无评论」。
func (a *App) commentLoadRetry(page int) {
	b := ui.ButtonBase().Key("comments-load-retry").Style(style.Width(style.Fill), style.Height(38), style.Align(style.Center), style.Justify(style.Center)).Label("加载失败，点击重试").Tooltip(a.RepliesError)
	b.Children(func() {
		// TODO(mygo 1.0): .TextColor(a.Theme.Blue) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text("加载失败，点击重试").Style(style.FontSize(13), style.TextColor(a.Theme.Blue))
	})
	// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
	b.OnClick(func() {

		if !a.RepliesLoading && a.Act.LoadComments != nil {
			a.Act.LoadComments(page)

		}

	})
}

// commentKey 是一条评论在虚拟列表里的身份（用户 + 发送时间 + 正文）。滑动
// 窗口从头部释放已读那批后，同一条评论的下标变了但键不变，ui.List 据此把
// 锚点行移位（heights.shift），视口停在原评论上。
type commentKey struct {
	user     string
	sendTime int64
	content  string
}

// keyEqual 比较两个行键（commentKey 是结构体，可直接比较）。
func keyEqual(a, b any) bool { return a == b }

// commentKeyFor 是评论行的稳定键（用户 + 发布时间 + 内容）。
func commentKeyFor(cm Comment) commentKey {
	return commentKey{user: cm.User, sendTime: cm.SendTime, content: cm.Content}
}

// canLoadMoreComments 在末行可见时续页，短列表不够一屏也继续填屏。
// Loading 拦住并发请求，调用方的 RepliesLoadErr 拦住失败后的逐帧重试。
func canLoadMoreComments(hasMore, loading bool, first, last, rows int) bool {
	if !hasMore || loading || rows <= 0 {
		return false
	}
	return last >= rows-1
}

// commentRow 画一行评论（原版 danmakuList 评论 tab 的卡片行）：32 圆头像 +
// 昵称 / 「Lv.N · 时间」、正文、点赞数、楼中楼预览。由 repliesBody 的虚拟列表
// 按需构建。
//
// 外层盒吃原版卡片的 `margin: 4px 6px`（用 Padding 而非 Margin）：ui.List 给
// 行根的宽度恒为内容宽（layoutBox(r.e, cw, …)），行根再 `FillWidth()` 就是
// cw，叠上 margin 会**溢出**右侧（原版块级 div 的 margin 会从宽度里扣）。
// 卡片因此会比原版宽 12px、右缘探进 6px（原版右缘离滚动区内容边 6px，
// 原生版探到 -6px）。外层盒吃内边距、卡片 FillWidth，宽度就与原版一致，
// 垂直间距不变（4 + 卡片 + 4）。
func (a *App) commentRow(cm Comment) {
	// 外层虚拟行已有稳定身份，不再把会随裁头变化的下标写进子树 key。
	ui.Column().Style(style.Width(style.Fill), style.Padding(4, 6)).
		Children(func() { a.commentCard(cm) })
}

// commentCard 是评论行的玻璃卡片本体（原版 `.py-2.px-8.border-b` 被 globals.css
// 覆写后的样子）：圆角 10、白 32% 底 + 32% 白边 + 顶部内高光。
func (a *App) commentCard(cm Comment) {
	row := ui.Column().Style(style.Width(style.Fill), style.Padding(8, 32), style.Gap(8), style.Radius(10))
	// 悬停换底 / 换边：原版 `.py-2.px-8.border-b` 的
	// `transition: background-color .14s ease, border-color .14s ease,
	// box-shadow .14s ease`——底与边走 140ms 过渡（阴影无逐通道
	// 动画，仍当帧切换）。
	targetBG := style.Hex("#ffffff").Alpha(0.32)
	targetBorder := style.Hex("#ffffff").Alpha(0.32)
	inset := style.Hex("#ffffff").Alpha(0.42)
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	hovered := elHovered(row, "drawer.go:4066")
	if hovered {
		// :hover 底更实、边转蓝，抬起一层淡投影。
		targetBG = style.Hex("#ffffff").Alpha(0.58)
		targetBorder = style.Hex("#0ea5e9").Alpha(0.22)
		inset = style.Hex("#ffffff").Alpha(0.58)
	}
	if a.Theme.Mode == "dark" {
		targetBG, targetBorder, inset = pick(hovered, a.Theme.GlassHover, a.Theme.Glass), a.Theme.GlassBorder, a.Theme.Highlight
	}
	// TODO(mygo 1.0): .InsetShadow is an attribute now: put s.Shadow(s.BoxShadow{X, Y, Blur, Spread, Color, Inset: true}) in the element's Style, given a signal or a function of the state; an element's shadows, outer and inset, are one s.Shadow(first, more…), in their order
	// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
	row.Style(style.Background(drawerFadeColorLive(row, "cm-row-bg:"+cm.User+cm.Content, targetBG, drawerFadeAnim)), style.BorderWidth(1), style.BorderColor(drawerFadeColorLive(row, "cm-row-border:"+cm.User+cm.Content, targetBorder, drawerFadeAnim)), style.Shadow(style.BoxShadow{X: 0, Y: 1, Blur: 0, Spread: 0, Color: inset, Inset: true}))
	if hovered {
		// TODO(mygo 1.0): .Shadow is an attribute now: put s.Shadow(s.BoxShadow{X, Y, Blur, Spread, Color}) in the element's Style, given a signal or a function of the state; an element's shadows, outer and inset, are one s.Shadow(first, more…), in their order
		row.Style(style.Shadow(style.BoxShadow{X: 0, Y: 5, Blur: 14, Spread: 0, Color: style.Hex("#0f172a").Alpha(0.06)}))
	}
	// 评论行内各段文本按原版的 Tailwind / HeroUI 字号类压回行盒：
	// 昵称 text-sm（14/20），「Lv.N · 时间」/ 点赞数 / 「查看更多回复...」/
	// 「加载中...」/ 楼中楼昵称都是 text-xs（12/16）。框架把行盒夹在
	// max(指定行高, ascent+descent) 之上（14px→22、12px→18），不压的话
	// 用户名两行高 40（原版 36）把整行从 36 撑到 40（头像只有 32）。
	// 见 linebox.go 的 textSmLH / textXsLH。
	nameH, nameShift := textLineBox(14, textSmLH)
	metaH, metaShift := textLineBox(12, textXsLH)
	row.Children(func() {
		// 用户行：32 圆头像 + 昵称 / 「Lv.N · 时间」。
		ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
			// 原版 .bg-default-200 有两条覆写，后者生效：rgba(203,213,225,.6)。
			// TODO(mygo 1.0): .Background(style.Hex("#cbd5e1").Alpha(0.6)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			face := ui.Box().Style(style.Width(32), style.Height(32), style.NoShrink(true), style.Radius(RadiusPill), style.Background(style.Hex("#cbd5e1").Alpha(0.6)), style.Overflow(style.Clip))
			face.Children(func() {
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if bmp := a.Images.Bitmap(cm.Avatar, imagecache.WidthAvatar); bmp != nil {
					ui.Image(bmp).Fit(ui.Cover).Style(style.Width(style.Fill), style.Height(style.Fill))
				} else if ph := placeholderCoverFor(a.Theme); ph != nil {
					// 原版 danmakuList.tsx:302 的 getMemberInfo：无 face 时
					// face="/default-avatar.png"（该图 404 → RetryImg onError 退
					// /cover.png）。这里同退占位图，不再只铺一层底色。
					ui.Image(ph).Fit(ui.Cover).Style(style.Width(style.Fill), style.Height(style.Fill))
				}
			})
			// 昵称 / 「Lv.N · 时间」两行行盒（见 commentRow 顶部）。
			ui.Column().Children(func() {
				// TODO(mygo 1.0): .TextColor(a.Theme.text(style.Hex(replyInkName))) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Height(nameH) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Padding(nameShift) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(cm.User).Style(style.FontSize(14), style.FontWeight(600), style.TextColor(a.Theme.text(style.Hex(replyInkName))), style.SingleLine(true), style.Height(nameH), style.Padding(nameShift, 0, 0, 0))
				// text-xs text-default-400 → #64748b（见 replyInkMeta）。
				// TODO(mygo 1.0): .TextColor(a.Theme.text(style.Hex(replyInkMeta))) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Height(metaH) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Padding(metaShift) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(replyMetaText(cm.Level, cm.Time)).Style(style.FontSize(12), style.TextColor(a.Theme.text(style.Hex(replyInkMeta))), style.SingleLine(true), style.Height(metaH), style.Padding(metaShift, 0, 0, 0))
			})
		})
		// 正文区左缩进 40（原版 pl-10，与头像同宽）。
		ui.Column().Style(style.Padding(0, 0, 0, 40)).Children(func() {
			// text-sm leading-relaxed → 14.5px / line-height 1.72 / #142033
			//（globals.css 的 `[data-slot="wrapper"] .leading-relaxed` 把
			// text-sm 的 14px/1.625 覆写成 14.5px/1.72，行高 24.94）。原版正文
			// <p> 没有行数上限（globals.css 只给标题/简介挂 -webkit-line-clamp），
			// 长评论整段铺开。行高必须显式给：框架默认取字体自然行盒（14.5px
			// 时约 22），比原版的 24.94 每行少约 3px，多行评论会明显更挤。
			// TODO(mygo 1.0): .TextColor(a.Theme.text(style.Hex(replyInkBody))) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(cm.Content).Style(style.FontSize(14.5), style.LineHeight(1.72), style.TextColor(a.Theme.text(style.Hex(replyInkBody))))
			if cm.Likes > 0 {
				// .mt-1.text-xs → 12/16。
				// TODO(mygo 1.0): .TextColor(a.Theme.text(style.Hex(replyInkMeta))) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Height(metaH) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Padding(metaShift) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Textf("👍 %d", cm.Likes).Style(style.FontSize(12), style.Margin(4, 0, 0, 0), style.TextColor(a.Theme.text(style.Hex(replyInkMeta))), style.Height(metaH), style.Padding(metaShift, 0, 0, 0))
			}
			// 楼中楼：mt-2 pl-3 + 左侧 2px 分隔线（border-default-200 → 灰蓝 .25）。
			if len(cm.Replies) > 0 {
				// TODO(mygo 1.0): .InsetShadow(style.Hex("#64748b").Alpha(0.25)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Shadow(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Column().Style(style.Margin(8, 0, 0, 0), style.Padding(0, 0, 0, 12), style.Gap(8), style.Shadow(style.BoxShadow{X: 2, Y: 0, Blur: 0, Spread: 0, Color: style.Hex("#64748b").Alpha(0.25), Inset: true})).Children(func() {
					for j, rp := range cm.Replies {
						ui.Row().Key(fmt.Sprintf("reply-%d", j)).
							Style(style.Width(style.Fill), style.Gap(replyFirstLinePad), style.Align(style.Start)).Children(func() {
							// .text-primary-500 同时覆写成 600 字重。昵称有 Shrink(0)、
							// 不参与换行（自然宽即单行），可以安全地压行盒；正文可换行，
							// 行距由框架逐行决定、压不下去，改自绘逐行落点（见 replyBody）。
							// TODO(mygo 1.0): .TextColor(a.Theme.text(style.Hex(replyInkPrim))) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .Height(metaH) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .Padding(metaShift) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text(rp.User+":").Style(style.FontSize(12), style.FontWeight(600), style.TextColor(a.Theme.text(style.Hex(replyInkPrim))), style.NoShrink(true), style.Height(metaH), style.Padding(metaShift, 0, 0, 0))
							a.replyBody(rp)
						})
					}
					if cm.RepliesMore || len(cm.Replies) >= 3 {
						// .text-xs.text-default-400，悬停转 .text-primary-500。
						// TODO(mygo 1.0): .TextColor(a.Theme.text(style.Hex(replyInkMeta))) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Height(metaH) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Padding(metaShift) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						more := ui.Text("查看更多回复...").Style(style.FontSize(12), style.TextColor(a.Theme.text(style.Hex(replyInkMeta))), style.Height(metaH), style.Padding(metaShift, 0, 0, 0))
						// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
						if elHovered(more, "drawer.go:4165") {
							// TODO(mygo 1.0): .TextColor is an attribute now: put s.TextColor(…) in the element's Style, given a signal or a function of the state
							more.Style(style.TextColor(a.Theme.text(style.Hex(replyInkPrim))))
						}
					}
				})
			}
		})
	})
}

// replyFont 是楼中楼正文的字体：原版 `<span className="ml-1 …">` 继承外层
// `div.text-xs` → 12px、字重 400。
var replyFont = fontOf(12, 0)

// replyMaxLines 是楼中楼正文的行数上限。原版 `<span>` 没有任何行数截断
// （globals.css 只给标题/简介/迷你标题挂 -webkit-line-clamp），这里给一个足够
// 大的数，让 wrapTextLines 只负责折行、不做省略号截断（它要求 maxLines > 0）。
const replyMaxLines = 1 << 20

// replyLinePitch 是楼中楼正文的**像素**行距：原版 Tailwind `text-xs` 是
// 12px / 16px 行高，即每行 16px（textXsLH 是倍数 16/12，乘回字号才是像素）。
var replyLinePitch = textXsLH * replyFont.Size

// replyBodyChrome 是楼中楼正文宽度链上**除昵称以外**的固定内边距之和（DIP）。
// 抽屉面板铺满整窗，正文列宽可以从窗口宽度按这条链算出来：
//
//	抽屉面板（只 top 布局边）    -0
//	List.Padding(0,10)        -20
//	评论行外层 Padding(0,6)    -12
//	评论卡 Border(1)           -2
//	评论卡 Padding(0,32)       -64
//	正文列 Padding(0,0,0,40)   -40
//	楼中楼列 Padding(0,0,0,12) -12
//	行 Gap(4)                   -4
//
// （面板原先满四边 `Border(1)` 会吃掉左右各 1px，现改为「只 top 布局边 +
// 全圈不占布局的聚光描边」后不再计入。评论行外层的横向内边距就是原版卡片的
// `margin: 4px 6px`，见 commentRow。）
const replyBodyChrome = 20 + 12 + 2 + 64 + 40 + 12 + 4

// replyBodyWidthFor 是楼中楼正文的**首行**可用宽（DIP），也是原生版行里
// body 盒的实宽：窗口宽减去 replyBodyChrome，再减去昵称的实测宽。原版首行
// 接着昵称（两个 inline span），可用宽正是「容器宽 − 昵称宽 − 4」；原生版把
// body 盒（Grow(1)）放在昵称 + `Gap(4)` 之后，其左缘 = 昵称右缘 + 4，盒宽恰好
// 就是同一个值 —— 首行在盒内从盒左缘起、用盒整宽，逐值吻合。
//
// 框架的布局期拿不到「本帧可用宽」（Context 只暴露 MeasureText，见 home.go
// videoInfo 的同类说明），而多行文本的行距由框架逐行决定、盒高压不下去
// （linebox.go），只能自绘逐行落点（multilinetext.go）—— 自绘要在**布局期**
// 知道折行数，所以用这条与布局同源的算式代替实测宽。
// TestReplyBodyWidthMatchesLayout 钉住它与实际盒宽逐值相等。
func replyBodyWidthFor(winW float32, user string) float32 {
	return winW - replyBodyChrome - textWidth(user+":", fontOf(12, 600))
}

// replyFirstLinePad 是「昵称:」与正文首行之间的间距（原版第二个 span 的
// `ml-1`，即 4px；原生版用行容器的 `Gap(4)` 实现）。
const replyFirstLinePad = 4

// replyRestWidthFor 是正文**续行**的可用宽：原版续行从容器左缘起、用整行
// （两个 inline span 的 inline 流，续行没有悬挂缩进）。它比首行宽多出
// 「昵称宽 + 4」那一截。
func replyRestWidthFor(winW float32, user string) float32 {
	return replyBodyWidthFor(winW, user) + textWidth(user+":", fontOf(12, 600)) + replyFirstLinePad
}

// replyLines 折出楼中楼正文的每一行：**悬挂缩进**（首行被昵称挤窄、续行用整行），
// 复现原版 danmakuList.tsx:375-380 两个 inline span 的 inline 流。
func replyLines(winW float32, rp Comment) []string {
	return wrapHangingLines(rp.Content, replyFont,
		replyBodyWidthFor(winW, rp.User), replyRestWidthFor(winW, rp.User), replyMaxLines)
}

// replyBody 画楼中楼正文（原版 danmakuList.tsx:379 的第二个 span）：12px 的
// 多行文本，原版行高是 Tailwind `text-xs` 的 16px。框架的自然行盒是 18，
// `LineHeight` 只能把行距放大、压不下去（linebox.go），所以自绘逐行落点
// （行距 replyLinePitch = 16，断行仍交给框架）。盒高 = 折行数 × 16。
//
// 折行按**悬挂缩进**：原版正文与昵称同处一个段落（两个 inline span），首行
// 接着昵称、被昵称挤窄，续行从容器左缘起用整行；此前用 Row(Gap(4)) + Grow(1)
// 把正文与昵称分开，正文盒整列左缘对齐昵称右缘，**续行也带悬挂缩进**
// （残留差异）。这里让首行在盒内从盒左缘起（= 昵称右缘 + 4），续行向左回退到
// 容器左缘（盒左缘 − 昵称宽 − 4）、用整行宽。
func (a *App) replyBody(rp Comment) {
	winW := windowWidth()
	name := rp.User + ":"
	nameW := textWidth(name, fontOf(12, 600))
	lines := replyLines(winW, rp)
	// TODO(mygo 1.0): .Height(float32(len(lines)) * replyLinePitch) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	box := ui.Box().Style(style.Grow(1), style.MinWidth(0), style.Height(float32(len(lines))*replyLinePitch))
	if rp.Content != "" {
		// Label 让无头测试与读屏都能拿到正文（原版就是一段可见文本）。
		box.Label(rp.Content)
	}
	box.Draw(func(p *ui.Painter, r ui.Rect) {
		paintHangingLines(p, r, replyLines(winW, rp),
			replyFont, replyLinePitch, nameW+replyFirstLinePad, style.Hex(replyInkSub))
	})
}

// locatePart 把选集搜索框的关键词跳到下一个匹配的分集（连续回车继续，
// 到尾再循环；原版 handleSearchPart）。从当前游标往后找，找不到再从头找。
func (a *App) locatePart(keyword string) {
	kw := strings.TrimSpace(keyword)
	bi := a.Browse()
	if kw == "" || bi == nil || len(bi.Parts) == 0 {
		return
	}
	n := len(bi.Parts)
	start := a.PartSearchCursor
	for i := 0; i < n; i++ {
		idx := (start + i) % n
		if strings.Contains(bi.Parts[idx].Part, kw) {
			a.PartSearchCursor = (idx + 1) % n
			a.locatePartIndex = idx
			a.locateNow = true
			a.Update(func() {})
			return
		}
	}
	// 没有匹配就提示（不移动）。
	a.Notify("没有匹配的分集：" + kw)
}

// collectScrollIconSize 是滚动键箭头图标的边长（原版 collectList 的
// <Left size="16"> / <Right size="16">，见下 collectScrollBtn）。
const collectScrollIconSize float32 = 16

// collectScrollBtn 是收藏夹表头的左右滚动键（原版 collect-scroll-btn）：
// 把横向滚动位置拨 200px。材质与表头其它动作键同一套（headerAction）——
// 此前它单独铺了一层底色（深色主题下还完全不带悬停 / 按下反馈），并排看
// 与旁边的刷新键不是一块玻璃。
//
// 原版 collectList 里 <Left size="16" theme="outline" /> / <Right size="16" .../>：
// 箭头是 16px。此前画成 14px（比原版小一圈），核对 main 逐值后改回 16。
func (a *App) collectScrollBtn(key, label string, delta float32) {
	t := a.Theme
	b := ui.ButtonBase().Key(key).Style(style.Width(26), style.Height(28), style.Radius(7), style.Align(style.Center), style.Justify(style.Center)).
		Label(label).Tooltip(label)
	a.Theme.headerAction(b, false, 7)
	b.Children(func() {
		ic := pick(delta < 0, iconLeft, iconRight)
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		lit := elHovered(b, "drawer.go:4309") || b.FocusVisible()
		// TODO(mygo 1.0): .TextColor(a.Theme.text(pick(lit, t.Blue, style.Hex("#475569")))) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Icon(ic).Style(style.Width(collectScrollIconSize), style.Height(collectScrollIconSize), style.TextColor(a.Theme.text(pick(lit, t.Blue, style.Hex("#475569")))))
	})
	// TODO(mygo 1.0): this handler changes a.CollectScroll.X, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
	b.OnClick(func() {
		a.CollectScroll.ScrollTo(0, max(0, a.CollectScroll.X()+delta))
	})
}
