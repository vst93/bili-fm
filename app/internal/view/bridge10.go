package view

// 1.0 迁移桥：把 0.11 即时模式的「每帧读取交互状态 / 元素键动画」语义
// 架在 1.0 的保留式引擎上。
//
// - Shell 每帧用 ui.Dynamic 重建（见 shell.go），所以视图体仍按帧运行；
// - 交互状态（悬停 / 按下）由元素事件写入 App 级信号，视图体每帧读；
// - 动画（原 el.AnimateTo / AnimateColor / AnimatePose / Jump）改为
//   App 级 *ui.Animated / *ui.AnimatedColor 值，按 key 跨帧存活。
//
// 这些状态与 App 同寿命（窗口级），不进 Dynamic 的所有权。

import (
	"fmt"
	"sync"

	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// interactionMu 保护 hovers / presses：事件回调与视图体都在主线程，
// 但测试偶有跨 goroutine 读，锁一下更稳妥。
var _ = sync.Mutex{}

// interactionSig 返回按 key 跨帧存活的 bool 信号。
func (a *App) interactionSig(m *map[string]*ui.Signal[bool], key string) *ui.Signal[bool] {
	a.bridgeMu.Lock()
	defer a.bridgeMu.Unlock()
	if *m == nil {
		*m = map[string]*ui.Signal[bool]{}
	}
	s := (*m)[key]
	if s == nil {
		s = ui.NewSignal(false)
		(*m)[key] = s
	}
	return s
}

// beginFrame 清掉本帧的元素→key 注册（元素每帧重建）。
//
// 必须清**正在构建视图的那个** App：hoverKeys / pressKeys 以 ui.Element 为键，
// 而元素每帧重建 —— 不清就是每帧往里塞几百个再也用不到的键，map 只涨不落
// （实测静止 1000 帧涨 45MB）。以前这里清的是 app10() 的回退 App，真实窗口的
// App 一份都没清过。
func (a *App) beginFrame() {
	a.bridgeMu.Lock()
	a.hoverKeys = nil
	a.pressKeys = nil
	a.bridgeMu.Unlock()
}

// keyFor 返回元素 el 本帧应读的 key：同一元素只有一个 OnHover/OnPress 槽，
// 后挂的会覆盖先挂的；这里让第一个 key 拥有 handler，其余 key 读同一个信号。
func (a *App) keyFor(m *map[ui.Element]string, el ui.Element, key string) (string, bool) {
	a.bridgeMu.Lock()
	defer a.bridgeMu.Unlock()
	if *m == nil {
		*m = map[ui.Element]string{}
	}
	if k, ok := (*m)[el]; ok {
		return k, false
	}
	if k := el.AnimKey(); k != "" {
		// 元素自己的 Key 优先：一排按钮在同一调用点用同一个字符串时，
		// 信号若只按字符串存会共用，悬停一个就全亮。
		key = k
	}
	(*m)[el] = key
	return key, true
}

// hovered 读元素 el 的悬停态（原 el.Hovered()）。首次调用时把 OnHover
// 挂到元素上；每帧重建的元素各自挂一次，信号跨帧存活。
func (a *App) hovered(el ui.Element, key string) bool {
	key, _ = a.keyFor(&a.hoverKeys, el, key)
	s := a.interactionSig(&a.hovers, "h:"+key)
	// 每次构建都挂：同帧多次构建时活下来的是最后一次，只挂第一次那个
	// 元素的 handler 会随它一起被丢掉。
	el.OnHover(func(in bool) { s.Set(in) })
	// Peek：每帧重建体不做订阅（订阅会让重建体随悬停信号自我唤醒）。
	return s.Peek()
}

// pressed 读元素 el 的按下态（原 el.Pressed()）。
func (a *App) pressed(el ui.Element, key string) bool {
	key, _ = a.keyFor(&a.pressKeys, el, key)
	s := a.interactionSig(&a.presses, "p:"+key)
	// 同 hovered：按下/松开的 handler 每次构建都挂到这一帧的元素上。
	el.OnPress(func(down bool) { s.Set(down) })
	return s.Peek()
}

// PerFrameView 把 0.11 的「每帧重建视图」语义套到 1.0 的保留式引擎上：
// 用一个每帧递增的信号 + ui.Dynamic 驱动 body 每帧重建。主窗的 Shell 自带
// 同样的桥（因为它还要传 App），视频窗 / 歌词窗用这个包装。
func PerFrameView(body func()) *ui.Content {
	return ui.View(func() { PerFrameBody(body) })
}

// PerFrameBody 是 PerFrameView 的裸形态：给 ui.NewTester 直接驱动某个 0.11
// 视图函数（n.view / ch.View 等）的测试用。
// anyHeld 报告是否有滑块正被按住（按住期间要暂停整帧重挂载，否则
// 跨帧拖拽的释放事件会落到已消失的元素上）。
func (a *App) anyHeld() bool {
	a.bridgeMu.Lock()
	defer a.bridgeMu.Unlock()
	for _, sb := range a.sliders {
		if sb.held.Peek() {
			return true
		}
	}
	return false
}

// needFrames 报告是否还有动画没落定：1.0 的每帧重建桥本身就靠 OnFrame
// 续帧，全部落定后要停下（否则 Tester 的 FrameRequested 永远为真，
// 无头测试无法断言「动画已结束」）。循环动画（均衡器、骨架）仍按存在即
// 续帧处理。
func (a *App) needFrames() bool {
	a.bridgeMu.Lock()
	defer a.bridgeMu.Unlock()
	if len(a.loops) > 0 {
		return true
	}
	for _, v := range a.anims {
		// Settled 在 Animate 后的第一帧之前仍是 true：目标与当前值不同时
		// 也算还要走帧。
		if !v.Settled() || v.Target() != v.Peek() {
			return true
		}
	}
	for _, v := range a.animsColor {
		if !v.Settled() {
			return true
		}
	}
	return false
}

// untrack 以不订阅的方式跑 fn（ui.Untrack 需要返回值）。
func untrack(fn func()) {
	ui.Untrack(func() struct{} { fn(); return struct{}{} })
}

// init 打开 1.0 的立即模式兼容：视图每帧重建是桥的语义，纯单元测试里
// 也可能先于第一次构建读写滚动状态。
func init() { ui.EnableRebuildCompat() }

// perFrameDepth 记录当前是否已在每帧构建体里：测试助手把 a.Shell 再包一层
// PerFrameBody 时会套两层 Dynamic（外层助手 + Shell 自己），内层每帧独立重建，
// 同一帧里 body 被跑多次、帧内计数（悬停/抬升）互相覆盖。嵌套时直接跑 body。
var perFrameDepth int

// PerFrameBodyFor 是 PerFrameBody，外加**真实窗口的 App**：帧循环里
// bridgeApp 还没设好（它在 body 内才设），app10() 只能拿到回退 App，读不到
// Win —— 空闲停帧的判断与每帧的注册清理都需要真实 App。
//
// 它必须**传进闭包**（owner 参数），不能靠包级变量：PerFrameBody 只登记
// 闭包就返回，perFrameOwner 的 defer 立刻把它清成 nil，闭包里再读永远是
// nil —— 于是停帧判断读到的是回退 App（Win == nil，永远不停，静止时仍占满
// 一个核），每帧注册清理也清错对象（每帧往真实 App 里塞几百个 ui.Element
// 键，实测静止 1000 帧涨 45MB）。
func PerFrameBodyFor(a *App, body func()) {
	PerFrameBodyOwner(a, body)
}

// PerFrameBody 是 PerFrameBodyOwner 不带 owner 的形态：每帧退回 app10()
// （按窗口分配的回退 App，无头测试 / 视频窗走这条）。
func PerFrameBody(body func()) { PerFrameBodyOwner(nil, body) }

// PerFrameBodyOwner 是每帧重建的驱动：owner 非 nil 时它就是那个 App。
func PerFrameBodyOwner(owner *App, body func()) {
	// 开启 1.0 的 immediate-mode 兼容（按压/悬停/滚轮跨重建收养、滚动状态
	// 跨重建保留）。fork 补丁默认关闭，普通保留式应用行为不变。
	ui.EnableRebuildCompat()
	if perFrameDepth > 0 {
		// 已在每帧构建体里（测试助手把 a.Shell 又包了一层）：直接跑，
		// 不再套第二层 Dynamic。
		bridgeApp = nil
		frameApp := owner
		if frameApp == nil {
			frameApp = app10()
		}
		frameApp.beginFrame()
		untrack(body)
		return
	}
	tick := ui.NewSignal(uint64(0))
	// lastWake 是上次重建时的「帧外唤醒」计数：输入事件、窗口更新都会加
	// 一（ui.WakeEpoch）。初值取反，第一帧必建。
	lastWake := ^uint64(0)
	ui.OnFrameIdle(func(ui.Frame) bool {
		app := owner
		if app == nil {
			app = app10()
		}
		// 只在**确实有东西要建**时重建：外部事件（输入 / Win.Update）、
		// 桥的动画未落定、或框架还有活要干（布局 / 绘制 / 滚动滑行 /
		// 元素动画）。全都静止就让循环停下（OnFrameIdle）——否则每帧重建
		// 整棵树，实测静止时占满一个核（46%），而空转的帧循环只要 3%。
		//
		// 只对**真实窗口**这么做：无头测试（a.Win == nil）靠每帧重建推进
		// 断言中的状态，停下会让 167 个测试文件的「改字段 → 下一帧可见」
		// 语义失效。真窗口有 Win，输入与 Win.Update 会经 e.wake() 拉起。
		if app.Win != nil {
			wake := ui.WakeEpoch()
			nf, fw := app.needFrames(), ui.FrameWork()
			if wake == lastWake && !nf && !fw {
				return false
			}
			lastWake = wake
		}
		// 每帧重建的元素会丢掉上一帧的悬停链：帧前按指针位置重算一次，
		// 悬停/按下信号在 body 构建前就是新的。
		ui.RefreshHover()
		// fork 的「孤儿按压」补丁已能跨重建收养按下的元素（含滑块拖拽），
		// 不必再暂停重建：每帧照建，拖动中的实时预览才跟得上。
		tick.Update(func(v uint64) uint64 { return v + 1 })
		return true
	})
	ui.Dynamic(func() {
		tick.Get()
		perFrameDepth++
		defer func() { perFrameDepth-- }()
		// untrack：body 里读到的引擎状态（FocusVisible、Size 等）不订阅到
		// 重建体上 —— 否则按下按钮→焦点变化会在输入派发中途同步触发重挂载，
		// 释放事件落空，click 丢失。
		// 每帧先把「当前 App」清空：Shell 会在 body 里重新设好，直接跑视图的
		// 无头测试则走按窗口分配的回退 App —— 不能沿用上一个窗口留下的指针
		// （它的动画通道绑在已死的窗口上，值永远不步进）。
		bridgeApp = nil
		// 清本帧的悬停/按下注册：owner 是 Shell 建循环时捕获的真实 App，
		// body 里 Shell 会把它设成 bridgeApp；没有它（直接跑视图的
		// 无头测试）才退回 app10()。
		frameApp := owner
		if frameApp == nil {
			frameApp = app10()
		}
		frameApp.beginFrame()
		untrack(body)
	})
}

// bridgeApp 是正在构建主窗视图的 App：给没有 App 接收者的 Theme 辅助
// （headeraction.go 的 var 函数）取动画通道用。视图都在主线程构建，
// 不会跨窗口并发改写；这些辅助也只服务主窗。
var bridgeApp *App

// app10 返回当前视图的桥上下文；直接跑视图（无头测试 / 不经过 Shell 的
// 窗口）时退回一个包级单例（只有桥状态，不碰窗口字段）。
func app10() *App {
	if bridgeApp != nil {
		return bridgeApp
	}
	// 没有 Shell 指定 App 时（直接跑视图的无头测试），回退 App 按**窗口**分：
	// 动画值/信号创建的帧循环绑在创建它的窗口上，全局共用一个回退 App 会把
	// 上一个测试窗口的通道带进来 —— 循环在死窗口里永不步进（值冻结）。
	if k := ui.WindowKey(); k != nil {
		if bridgeFallbacks == nil {
			bridgeFallbacks = map[any]*App{}
		}
		if a := bridgeFallbacks[k]; a != nil {
			return a
		}
		a := &App{Theme: ThemeAt(time.Now())}
		bridgeFallbacks[k] = a
		return a
	}
	if bridgeFallback == nil {
		bridgeFallback = &App{Theme: ThemeAt(time.Now())}
	}
	return bridgeFallback
}

var (
	bridgeFallbacks map[any]*App
	bridgeFallback  *App
)

// 包级形态：视图代码统一走这些（bridgeApp 由 Shell 每帧设好）。
func elHovered(el ui.Element, key string) bool { return app10().hovered(el, key) }
func elPressed(el ui.Element, key string) bool { return app10().pressed(el, key) }

func animValue(key string, target float32, anim ui.Animation) float32 {
	return app10().animValue(key, target, anim)
}

func animColorValue(key string, target style.Color, anim ui.Animation) style.Color {
	return app10().animColorValue(key, target, anim)
}

func animatePose(el ui.Element, key string, target style.Transform, anim ui.Animation) {
	app10().animatePose(el, key, target, anim)
}

func jumpAnim(key string, v float32) { app10().jumpAnim(key, v) }

// listState 是 0.11 ui.ListState 的迁移桥：
//
// 1.0 的 ui.List 收 items + key + 行函数，而本应用的列表代码都按「行号」
// 组织（行 = 一排卡片 / 一条播放列表记录）。这里用 []rowIndex 作为 items，
// key 由应用自己的 key 函数给出，行函数按 ListRow.Index() 回调，从而保留
// 原来的行号模型。
//
// 滚动位置由 *ui.ScrollState 跨帧保存（TrackScroll），可见范围在每帧构建
// 后从 ListElement.Visible() 记到 first/last，供下一帧的预取/锁上浮读取
// （与 0.11 里 ListState 的时序一致）。
type listState struct {
	laid    bool
	key     func(int) any
	sc      *ui.ScrollState
	first   int
	last    int
	pending []scrollReq
	// prev 是上一帧的列表元素：每帧重建后元素是新对象，而旧的列表结构体
	// 仍保留着它最后一次布局的可见范围（Visible 读的是结构体字段），也已
	// 挂载过（ScrollTo 只在挂载后有效）。
	prev listElement
}

// listElement 是列表桥用到的 ui.List 元素能力。
type listElement interface {
	Visible() (int, int)
	ScrollTo(i int, align style.Alignment, a ...ui.Animation)
}

type scrollReq struct {
	i     int
	align style.Alignment
}

type rowIndex int

// bind 记下这条列表的 ScrollState。
func (st *listState) bind(sc *ui.ScrollState) *listState {
	if st != nil {
		st.sc = sc
	}
	return st
}

// scrollKey 是抽屉里每个滚动容器的**稳定 Key**。
//
// 视图每帧重建，容器每帧都是新元素；Key 让框架把这一帧的容器认成上一帧那个
// （滚轮的滑行按 key 找容器，见 ui 的 wheelContainerKeyed / glideWheels）。
// 没有 Key 时滑行只能按指针位置重新找容器 —— 而重建那一帧的容器还没布局，
// 指针下面是窗口自己的树（不滚动），滑行就此中断：滚轮只能往下滚一档，
// 往回滚完全不动（用户 2026-12 报的「抽屉列表只能往下滚」）。
//
// 同一抽屉里可能同时有多个滚动容器（卡片网格 + 评论 + 弹幕分组），所以 key
// 要带上容器的用途；再带上所属 List / listState 的地址 —— 它们常驻在 App 的
// map 里（跨帧同一个对象），而同一个用途在不同抽屉里是不同的列表，不带就会
// 让两个抽屉的滚动状态串在一起。
func scrollKey(kind string, owner any) string {
	if owner == nil {
		return "scroll:" + kind
	}
	return fmt.Sprintf("scroll:%s:%p", kind, owner)
}

// listRows 用 1.0 的 ui.List 构建「行号列表」。
func listRows(st *listState, n int, row func(int)) *ui.ListElement[rowIndex, any] {
	items := make([]rowIndex, n)
	for i := range items {
		items[i] = rowIndex(i)
	}
	key := func(r rowIndex) any {
		if st != nil && st.key != nil {
			return st.key(int(r))
		}
		return int(r)
	}
	return ui.List(items, key, func(_ rowIndex, lr ui.ListRow) { row(lr.Index()) })
}

// ScrollTo 记录一个滚动请求，等本帧的列表构建后应用（1.0 的元素每帧重建，
// 不能对上一帧的元素调用）。
func (st *listState) ScrollTo(i int, align style.Alignment) {
	if st == nil {
		return
	}
	st.pending = append(st.pending, scrollReq{i, align})
	// 列表每帧重建：只在当帧元素上 ScrollTo 会随它一起消失。把行位置写进
	// 跨帧的 ScrollState（1.0 的下一次布局按它摆行），下一帧重建后的列表
	// 仍然停在那儿。
	if st.sc != nil && align == style.Start {
		st.sc.ScrollToRow(i)
	}
}

// apply 把挂起的滚动请求应用到本帧新建的列表元素上。元素此刻可能还没挂载
// （ScrollTo 对没挂载的列表是空操作），那就留到 observe 时对上一帧已挂载的
// 元素应用 —— 每帧重建的桥里，上一帧的元素就是刚布局完的那个。
func (st *listState) apply(list interface {
	ScrollTo(i int, align style.Alignment, a ...ui.Animation)
	Valid() bool
}) {
	if st == nil || list == nil {
		return
	}
	st.flush(list)
}

// flush 把挂起的请求交给 list。
func (st *listState) flush(list interface {
	ScrollTo(i int, align style.Alignment, a ...ui.Animation)
}) {
	for _, q := range st.pending {
		list.ScrollTo(q.i, q.align)
	}
	st.pending = nil
}

// observe 记下上一帧列表的可见范围，供本帧读取。
func (st *listState) observe(list listElement) {
	if st == nil || list == nil {
		return
	}
	if st.prev != nil && len(st.pending) > 0 {
		st.flush(st.prev)
	}
	if st.prev != nil {
		if first, last := st.prev.Visible(); last >= first {
			st.first, st.last = first, last
		}
	}
	st.laid = true
	st.prev = list
}

// ScrollToRowAt 把视口钉到第 i 行，保留当前行内偏移（数据整批变化后按行键
// 重新定位时用：不能把首行半露的那点偏移抹掉）。
func (st *listState) ScrollToRowAt(i int) {
	if st == nil || st.sc == nil {
		return
	}
	_, off, ok, _ := st.sc.DebugRow()
	if !ok {
		off = 0
	}
	st.sc.ScrollToRowAt(i, off)
}

// Visible 返回列表的可见行范围（含末行）。列表每帧重建，范围读自上一帧的
// 元素：它在上一帧已经完成布局，此刻读到的是最新值（没有一帧滞后）。
func (st *listState) Visible() (int, int) {
	if st == nil {
		return 0, -1
	}
	if st.prev != nil {
		if first, last := st.prev.Visible(); last >= first {
			return first, last
		}
	}
	if !st.laid {
		// 还没布局过：0.11 的 ListState.Visible 同此返回 (0,-1)，
		// 预取窗口靠「last < first」识别这一态。
		return 0, -1
	}
	return st.first, st.last
}

// pointerPos 是原 el.PointerPosition() 的迁移桥：按 key 跨帧记录指针在元素
// 内的位置。
type pointerPos struct {
	x, y *ui.Signal[float32]
	over *ui.Signal[bool]
	down *ui.Signal[bool]
}

func (a *App) pointer(key string) *pointerPos {
	a.bridgeMu.Lock()
	defer a.bridgeMu.Unlock()
	if a.pointers == nil {
		a.pointers = map[string]*pointerPos{}
	}
	p := a.pointers[key]
	if p == nil {
		// over 初始为真：根元素铺满窗口，指针 0,0 就在窗内（原 PointerPosition
		// 的首帧结论）；之后的 OnHover 事件会纠正它。
		p = &pointerPos{x: ui.NewSignal(float32(0)), y: ui.NewSignal(float32(0)), over: ui.NewSignal(true), down: ui.NewSignal(false)}
		a.pointers[key] = p
	}
	return p
}

// attachPointer 读元素 el 这一帧的指针位置（原 el.PointerPosition()）。
func attachPointer(el ui.Element, key string) *pointerPos {
	p := app10().pointer(key)
	el.OnPointerMove(func(x, y float32) {
		p.x.Set(x)
		p.y.Set(y)
	}).OnHover(func(in bool) { p.over.Set(in) }).OnPress(func(down bool) {
		// OnPress 不捕获指针：OnPointer 会把按下捕获到根元素上，按钮收不到
		// 释放，点击就永远不触发。
		p.down.Set(down)
	})
	return p
}

// boolBridge 是「应用侧 bool 字段 → 1.0 *Signal[bool]」的迁移桥（弹层/
// 对话框的 open）。框架只写信号，应用只写 bool；每帧两边同步一次。
type boolBridge struct {
	sig  *ui.Signal[bool]
	last bool
}

func (a *App) boolBridge(key string, v *bool) *boolBridge {
	a.bridgeMu.Lock()
	defer a.bridgeMu.Unlock()
	if a.bools == nil {
		a.bools = map[string]*boolBridge{}
	}
	b := a.bools[key]
	if b == nil {
		b = &boolBridge{sig: ui.NewSignal(*v), last: *v}
		a.bools[key] = b
	}
	return b
}

// sync 读信号前调用，双向同步一次：应用在帧外改写了 bool 时以 bool 为准
// （bool→signal）；否则若框架改写了信号（外部点击关闭等），把结论写回 bool
// （signal→bool）。两侧同一帧都变到同一值时按应用侧处理。
func (b *boolBridge) sync(v *bool) *ui.Signal[bool] {
	// 框架侧的信号变化（外部点击关闭、Esc 等）优先镜像回 bool：否则
	// 同帧多次构建会用旧 bool 把框架的关闭再顶开（collab 面板的实测）。
	if got := b.sig.Peek(); got != b.last {
		*v = got
		b.last = got
		return b.sig
	}
	if *v != b.last {
		b.sig.Set(*v)
		b.last = *v
	}
	return b.sig
}

// mirror 在帧末把框架的结论写回 bool。
func (b *boolBridge) mirror(v *bool) {
	*v = b.sig.Get()
	b.last = *v
}

// dragState 是原 ui.DragOver/ui.Drop/el.Dragging 的迁移桥：按行 key 跨帧
// 记录拖拽悬停与自身被拖。
type dragState struct {
	over *ui.Signal[bool]
	self *ui.Signal[bool]
}

func (a *App) rowDrag(key string) *dragState {
	a.bridgeMu.Lock()
	defer a.bridgeMu.Unlock()
	if a.drags == nil {
		a.drags = map[string]*dragState{}
	}
	d := a.drags[key]
	if d == nil {
		d = &dragState{over: ui.NewSignal(false), self: ui.NewSignal(false)}
		a.drags[key] = d
	}
	return d
}

// sliderBridge 管理一条滑块/进度条的 1.0 交互状态：
// 值信号（替代 0.11 的 *float64 直写）、按住 / 取消 / 用户改动。
type sliderBridge struct {
	sig      *ui.Signal[float64]
	held     *ui.Signal[bool]
	canceled *ui.Signal[bool]
	changed  *ui.Signal[bool]
	px       *ui.Signal[float32]
	// ptr 记录「上次消费以来有指针按/拖」：点击在同一个事件批里按下又
	// 松开，held 已回落，靠它区分指针改动（要吸附）与键盘改动（不吸附）。
	ptr bool
	// w 是上一帧 Draw 拿到的轨道宽度：构建期 Bounds() 恒 0，时间气泡的
	// 定位/比例只能靠它（同主窗 seekBubbleState 的做法）。
	w float32
}

// slider 按 key 返回跨帧存活的滑块桥。
func (a *App) slider(key string) *sliderBridge {
	a.bridgeMu.Lock()
	defer a.bridgeMu.Unlock()
	if a.sliders == nil {
		a.sliders = map[string]*sliderBridge{}
	}
	b := a.sliders[key]
	if b == nil {
		b = &sliderBridge{
			sig:      ui.NewSignal(0.0),
			held:     ui.NewSignal(false),
			canceled: ui.NewSignal(false),
			changed:  ui.NewSignal(false),
			px:       ui.NewSignal(float32(0)),
		}
		a.sliders[key] = b
	}
	return b
}

// attach 把指针与改动事件挂到滑块元素上（每帧重建的元素各挂一次）。
// takePtr 取走「有指针改动」标记。
func (b *sliderBridge) takePtr() bool {
	p := b.ptr
	b.ptr = false
	return p
}

func (b *sliderBridge) attach(el ui.Element) {
	// 注意：1.0 的 OnPointer 是**单赋值**——挂它会把 SliderBase 自带的
	// 「按下即按指针位置取值」处理整个覆盖掉（值永远不动）。按下/松开用
	// OnPress（滑杆没有用它），指针坐标用 OnPointerMove（同样不冲突）。
	el.OnPress(func(pressed bool) {
		if pressed {
			b.held.Set(true)
			b.ptr = true
		} else {
			b.held.Set(false)
		}
	})
	el.OnPointer(func(ev ui.PointerEvent) {
		if ev.Kind == ui.PointerCancel {
			b.canceled.Set(true)
			b.held.Set(false)
		}
	})
	el.OnChange(func() { b.changed.Set(true) })
	el.OnPointerMove(func(x, y float32) { b.px.Set(x) })
}

// valueSlider 是 1.0 原生 Slider（外观版）的迁移桥：值在 *float64（应用
// 状态）与信号之间同步，返回元素与「本帧用户改动了值」。
func (a *App) valueSlider(key string, v *float64, lo, hi, step float64) (ui.Element, bool) {
	sb := a.slider(key)
	if !sb.held.Get() {
		sb.sig.Set(*v)
	}
	sl := ui.Slider(sb.sig, lo, hi)
	if step > 0 {
		sl = sl.Step(step)
	}
	el := sl.Style(style.Width(style.Fill), style.Grow(1))
	sb.attach(el)
	changed := sb.changed.Get()
	sb.changed.Set(false)
	if changed {
		*v = sb.sig.Get()
	}
	if !sb.held.Get() {
		sb.sig.Set(*v)
	}
	return el, changed
}

// animValue 是原 el.AnimateTo(key, target, anim) 的跨帧等价：
// 同一 key 的 *ui.Animated 只建一次，每帧 Set(target)（相等值时不动），
// 返回本帧值。
func (a *App) animValue(key string, target float32, anim ui.Animation) float32 {
	a.bridgeMu.Lock()
	if a.anims == nil {
		a.anims = map[string]*ui.Animated{}
	}
	if a.animTargets == nil {
		a.animTargets = map[string]float32{}
	}
	v := a.anims[key]
	if v == nil {
		v = ui.NewAnimatedDetached(target, anim)
		a.anims[key] = v
		a.animTargets[key] = target
	} else if a.animTargets[key] != target {
		// 每帧重建都调 Set 会把动画每帧重头播一遍（渐隐永远走不完）：只在
		// 目标真的变了才重新瞄准。
		a.animTargets[key] = target
		// 用调用方给的曲线重新瞄准：值可能最先由 jumpAnim 以默认弹簧建出，
		// 只 Set 会一直按那条弹簧走（渐隐比 120ms 慢三倍）。
		v.Animate(target, anim)
	}
	a.bridgeMu.Unlock()
	return v.Get()
}

// loop 按 key 返回跨帧存活的循环动画（原 el.Loop(key, period, ease)）。
func (a *App) loop(key string, period time.Duration, ease ui.Easing) *ui.Animated {
	a.bridgeMu.Lock()
	if a.loops == nil {
		a.loops = map[string]*ui.Animated{}
	}
	v := a.loops[key]
	if v == nil {
		v = ui.LoopDetached(period, ease)
		a.loops[key] = v
	}
	a.bridgeMu.Unlock()
	return v
}

func loop(key string, period time.Duration, ease ui.Easing) *ui.Animated {
	return app10().loop(key, period, ease)
}

// jumpAnim 是原 el.Jump(key, v)：把 key 的动画值直接落到 v。
func (a *App) jumpAnim(key string, v float32) {
	a.bridgeMu.Lock()
	x := a.anims[key]
	if x == nil {
		x = ui.NewAnimatedDetached(v, ui.Animation{})
		a.anims[key] = x
	}
	a.animTargets[key] = v
	a.bridgeMu.Unlock()
	x.Jump(v)
}

// animColorValue 是原 el.AnimateColor(key, target, anim) 的跨帧等价。
func (a *App) animColorValue(key string, target style.Color, anim ui.Animation) style.Color {
	a.bridgeMu.Lock()
	if a.animsColor == nil {
		a.animsColor = map[string]*ui.AnimatedColor{}
	}
	v := a.animsColor[key]
	if v == nil {
		// 与 animValue 同理：随场景回收的颜色动画在每帧重建下会被冻结。
		v = ui.NewAnimatedColorDetached(target, anim)
		a.animsColor[key] = v
	}
	a.bridgeMu.Unlock()
	// 目标没变就不要重新 Set：每帧重定向会把同一段缓动反复从半路重启，
	// 渐隐/渐显的时长被拉长（卡片光晕实测慢约一倍）。
	if v.Target() != target {
		v.Set(target)
	}
	return v.Peek()
}

// animatePose 是原 el.AnimatePose(pose, anim)：逐字段跨帧动画后作为
// s.Pose 应用到元素上。
func (a *App) animatePose(el ui.Element, key string, target style.Transform, anim ui.Animation) {
	// 动画通道按元素分开：0.11 的元素动画本来就是按元素记的，共用一个键会
	// 让「按下一个键」把同族所有键一起缩放/上浮（大量像素用例因此变红）。
	key = animKeyFor(el, key)
	// 1.0 的 Transform 里 Scale/ScaleX/ScaleY 的「未设置」是 0，渲染按 1（恒等）
	// 处理。动画值必须从 1 出发：从 0 出发会让按钮先缩到 0 再长回来（按下
	// 那一帧整颗键缩没、内压阴影量不到）。
	scale := func(v float32) float32 {
		if v == 0 {
			return 1
		}
		return v
	}
	t := style.Transform{
		X:           animValue(key+"|x", target.X, anim),
		Y:           animValue(key+"|y", target.Y, anim),
		Scale:       animValue(key+"|scale", scale(target.Scale), anim),
		Rotate:      animValue(key+"|rotate", target.Rotate, anim),
		ScaleX:      animValue(key+"|sx", scale(target.ScaleX), anim),
		ScaleY:      animValue(key+"|sy", scale(target.ScaleY), anim),
		RotateX:     animValue(key+"|rx", target.RotateX, anim),
		RotateY:     animValue(key+"|ry", target.RotateY, anim),
		SkewX:       animValue(key+"|kx", target.SkewX, anim),
		SkewY:       animValue(key+"|ky", target.SkewY, anim),
		Z:           animValue(key+"|z", target.Z, anim),
		OriginX:     target.OriginX,
		OriginY:     target.OriginY,
		Perspective: target.Perspective,
	}
	// 纯平移时用 s.Translate：Pose 的其他零值字段在 1.0 里不是「未设置」，
	// 全量 Pose 会把纯位移吃掉（导航键悬停上浮实测不动）。
	if t.X == 0 && t.Scale == 0 && t.Rotate == 0 && t.ScaleX == 0 && t.ScaleY == 0 &&
		t.RotateX == 0 && t.RotateY == 0 && t.SkewX == 0 && t.SkewY == 0 && t.Z == 0 {
		el.Style(style.Translate(0, t.Y))
		return
	}
	el.Style(style.Pose(t))
}
