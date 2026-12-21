package view

// 1.0 保留式外壳的「组件岛」运行时。
//
// 迁移期的每帧重建桥（bridge10.go）让整棵主窗在每次语义变化时重建。1.0 的
// 保留式引擎能只更新变化的部分，但代价是：视图体只跑一次，它读到的普通字段
// 不会再被自动重读。这里用 DynamicOn + 每岛一个 key 快照把两种语义接起来：
//
//   - 全局 rev 信号在「输入事件 / Window.Update / Context.Post / 布局还有活」
//     时推进一次（与原桥 OnFrameIdle 的判定一致）；每个岛的 key 函数先订阅
//     rev，再按自己读到的 App 字段算一个可比较的 hash。hash 不变的岛不重建，
//     变了的岛只重建自己。
//   - 悬停 / 按下 / 指针在元素上的翻转按「元素所在岛」记一张表，只推那个岛的
//     本地版本号，不触发整窗。
//   - 隐藏 / 最小化 / 托盘 / 被遮挡仍整岛早退（返回空），与原 shellBody 的
//     早退一致。
//   - 横向 / 纵向尺寸、标题栏占位、系统偏好、焦点变化订阅到对应的 Reader：
//     它们变时只有相关的 key 重新比较（或重建），不必等 rev。
//
// 迁移是增量的：先让几个岛（背景 / 标题栏 / 主区 / 播放栏 / 弹窗 / toast）
// 用细粒度 key；抽屉与迷你窗先用「全局 rev」粗粒度 key（与旧语义一致），
// 之后再收紧。任何岛都能退回粗粒度而不影响其他岛。

import (
	"github.com/egoist/mygo/ui"
)

type islandID uint8

const (
	islandNone islandID = iota
	islandBackground
	islandTitleBar
	islandHome
	islandHomeCover
	islandHomeSearch
	islandHomeInfo
	islandPlayerBar
	islandPlayerTransport
	islandPlayerTimeline
	islandPlayerSettings
	islandDrawer
	islandDrawerBody
	islandModal
	islandToast
	islandMini
	islandCount
)

// islandKey 是 DynamicOn 的比较键：Hash 是该岛依赖字段的快照，Local 是该岛
// 的交互 / 强制重建版本，Hidden 表示整岛早退。
type islandKey struct {
	Hash   uint64
	Local  uint64
	Hidden bool
}

type shellRuntime struct {
	rev   *ui.Signal[uint64]
	local [islandCount]*ui.Signal[uint64]

	// pendingLocal 是交互 / 指针翻转排队等下一次 OnFrameIdle 处理的岛；
	// forced 是构建期 markFramePending 记下的岛（下一帧必须再建一次）。
	localPending map[islandID]bool
	forced       map[islandID]bool

	// 交互 / 指针到岛的映射：悬停 / 按下 / 指针翻转只重建这些岛。
	interIslands   map[interactionKey]map[islandID]bool
	pointerIslands map[string]map[islandID]bool

	cur          islandID // 正在构建的岛
	frameIsland  islandID // 布局阶段仍有效的岛（到帧末清掉）
	builds       [islandCount]int64
	totalBuilds  int64
	loops        [islandCount]map[string]bool // 每个岛上一次构建用到的循环动画
	curLoops     map[string]bool
	activeLoops  map[string]islandID // 全局循环 key 归哪个岛
	initializing bool
	ready        bool

	// 从窗口 Context 捕获的 Reader / 快照。
	sizeR     ui.Reader[ui.Size]
	hiddenR   ui.Reader[bool]
	titleR    ui.Reader[ui.TitleBar]
	focusR    ui.Reader[uint64]
	focusSeen uint64
	prefs     ui.Preferences
	hidden    bool

	themeHash uint64
	lastPtr   ui.Point
	ptrSeen   bool
	root      ui.Element
}

// shellNoWin 报告是否处于无头测试语义（没有真实窗口）：与旧桥一致，视图要
// 每帧重建，测试里的「改字段 → 下一帧可见」才成立。
func (a *App) shellNoWin() bool { return a.Win == nil }

func (a *App) shellIslandHidden(rt *shellRuntime) bool {
	if a.Background {
		return true
	}
	if rt != nil && rt.hiddenR != nil {
		return rt.hiddenR.Get()
	}
	return a.Hidden()
}

func (a *App) shellPrefs() ui.Preferences {
	if rt := a.shellRT; rt != nil {
		return rt.prefs
	}
	return ui.Preferences{}
}

func (a *App) shellSize() ui.Size {
	if rt := a.shellRT; rt != nil && rt.sizeR != nil {
		return rt.sizeR.Get()
	}
	if c := ui.Current(); c != nil {
		return c.Size().Get()
	}
	return ui.Size{}
}

func (a *App) shellTitleBarInfo() ui.TitleBar {
	if rt := a.shellRT; rt != nil && rt.titleR != nil {
		return rt.titleR.Get()
	}
	if c := ui.Current(); c != nil {
		return c.TitleBar().Get()
	}
	return ui.TitleBar{}
}

func (a *App) shellFocusEpoch() uint64 {
	if rt := a.shellRT; rt != nil && rt.focusR != nil {
		return rt.focusR.Get()
	}
	return 0
}

// initShellRuntime 在一个新窗口的 Shell() 里建运行时（窗口换测试器重建时
// 旧的信号 / 映射一起换新，避免把旧引擎的 reactive 节点带过来）。
func (a *App) initShellRuntime(c *ui.Context) *shellRuntime {
	rt := &shellRuntime{
		rev:            ui.NewSignal(uint64(0)),
		localPending:   map[islandID]bool{},
		forced:         map[islandID]bool{},
		interIslands:   map[interactionKey]map[islandID]bool{},
		pointerIslands: map[string]map[islandID]bool{},
		activeLoops:    map[string]islandID{},
		sizeR:          c.Size(),
		hiddenR:        c.WindowHidden(),
		titleR:         c.TitleBar(),
		focusR:         c.FocusEpoch(),
		root:           c.Root(),
		initializing:   true,
	}
	for id := islandID(1); id < islandCount; id++ {
		rt.local[id] = ui.NewSignal(uint64(0))
	}
	a.shellRT = rt
	// 同一个 App 换到新测试窗口/新窗口：先丢掉旧窗口绑定的桥动画值，
	// 否则新窗口画旧引擎的 Animated 会直接 panic。
	a.beginShellCycle()
	rt.focusSeen = rt.focusR.Get()
	rt.hidden = rt.hiddenR.Get()
	a.noteHidden(rt.hidden)
	rt.prefs = c.Preferences()
	rt.themeHash = 0 // 让第一次 syncShellTheme 一定 SetTheme
	return rt
}

// syncShellTheme 把桌面的高对比 / 减少透明度偏好叠进主题，并把主题写给
// 窗口（原 shellBody 每帧做的两件事）。返回主题是否变了。
func (a *App) syncShellTheme(rt *shellRuntime) bool {
	if rt == nil {
		return false
	}
	hc := rt.prefs.HighContrast
	rr := a.ReducedTransparency()
	if hc != a.Theme.HighContrast || rr != a.Theme.ReducedTransparency {
		a.setTheme(a.refreshAppearance(a.Theme.withPreferences(hc, rr), a.Theme.Transparency))
	}
	tm := hashThemeValue(a.Theme)
	if tm != rt.themeHash {
		rt.themeHash = tm
		if c := ui.Current(); c != nil {
			c.SetTheme(a.Theme.uiTheme())
		}
		return true
	}
	return false
}

func (a *App) applyShellPrefs(rt *shellRuntime, p ui.Preferences) {
	rt.prefs = p
	changed := a.syncShellTheme(rt)
	if rt.ready {
		// 偏好变化（ReduceMotion 等）会影响视图体读值：推进全局 rev 让各岛
		// key 重新比较；主题变化本身也在 hash 里。
		rt.rev.Update(func(v uint64) uint64 { return v + 1 })
	}
	_ = changed
}

// shellQueueLocal 排队让若干岛在下一次 OnFrameIdle 重建（悬停 / 指针）。
func (a *App) shellQueueLocal(ids ...islandID) {
	rt := a.shellRT
	if rt == nil {
		a.requestRebuild()
		return
	}
	a.bridgeMu.Lock()
	for _, id := range ids {
		if id != islandNone {
			rt.localPending[id] = true
		}
	}
	a.bridgeMu.Unlock()
	a.localWake.Add(1) // 让主窗的 OnFrameIdle 跑起来（不推全局 rev）
}

func (rt *shellRuntime) activeIsland() islandID {
	if rt == nil {
		return islandNone
	}
	if rt.cur != islandNone {
		return rt.cur
	}
	return rt.frameIsland
}

func (a *App) noteInteractionIsland(ik interactionKey) {
	rt := a.shellRT
	id := rt.activeIsland()
	if id == islandNone {
		return
	}
	a.bridgeMu.Lock()
	if rt.interIslands == nil {
		rt.interIslands = map[interactionKey]map[islandID]bool{}
	}
	m := rt.interIslands[ik]
	if m == nil {
		m = map[islandID]bool{}
		rt.interIslands[ik] = m
	}
	m[id] = true
	a.bridgeMu.Unlock()
}

func (a *App) notifyInteractionChanged(ik interactionKey) {
	rt := a.shellRT
	if rt != nil {
		a.bridgeMu.Lock()
		var ids []islandID
		for id := range rt.interIslands[ik] {
			ids = append(ids, id)
		}
		a.bridgeMu.Unlock()
		if len(ids) > 0 {
			a.shellQueueLocal(ids...)
			return
		}
	}
	a.requestRebuild()
}

func (a *App) notePointerIsland(key string) {
	rt := a.shellRT
	id := rt.activeIsland()
	if id == islandNone {
		return
	}
	a.bridgeMu.Lock()
	m := rt.pointerIslands[key]
	if m == nil {
		m = map[islandID]bool{}
		rt.pointerIslands[key] = m
	}
	m[id] = true
	a.bridgeMu.Unlock()
}

func (a *App) notifyPointerChanged(key string) {
	rt := a.shellRT
	if rt != nil {
		a.bridgeMu.Lock()
		var ids []islandID
		for id := range rt.pointerIslands[key] {
			ids = append(ids, id)
		}
		a.bridgeMu.Unlock()
		if len(ids) > 0 {
			a.shellQueueLocal(ids...)
			return
		}
	}
	a.requestRebuild()
}

// markFramePending 替代直接写 a.framePending：除置位外记下正在构建的岛，
// 让下一帧只让那个岛重建（滚轮落定 / 预取窗口稳定的额外一帧）。
func (a *App) markFramePending() {
	a.framePending = true
	rt := a.shellRT
	if rt == nil {
		return
	}
	id := rt.activeIsland()
	if id == islandNone {
		return
	}
	a.bridgeMu.Lock()
	rt.forced[id] = true
	a.bridgeMu.Unlock()
	a.localWake.Add(1)
}

// bodyAnimsPending 是 needFrames 去掉 framePending 的版本：只剩「体读值动画
// 未落定」时才要求整窗级别的 key 重算。
func (a *App) bodyAnimsPending() bool {
	a.bridgeMu.Lock()
	defer a.bridgeMu.Unlock()
	for _, v := range a.anims {
		if !v.Settled() || v.Target() != v.Peek() {
			return true
		}
	}
	for _, v := range a.animsColor {
		if !v.Settled() {
			return true
		}
	}
	for _, v := range a.elAnims {
		if !v.Settled() || v.Target() != v.Peek() {
			return true
		}
	}
	for _, v := range a.elAnimsColor {
		if !v.Settled() {
			return true
		}
	}
	return false
}

// beginIslandBuild 做旧 beginFrame 的一小部分：清掉按元素记的桥表（元素刚被
// 重建，旧句柄已失效）与跨窗口动画值检查；framePending 由驱动按帧重置，不在
// 这里清（同一帧多个岛各自重建）。
func (a *App) beginShellCycle() {
	a.bridgeMu.Lock()
	if wk := ui.WindowKey(); wk != a.animWindow {
		a.animWindow = wk
		a.anims = nil
		a.animsColor = nil
		a.elAnims = nil
		a.elAnimsColor = nil
		a.elPoses = nil
		a.paintAnims = nil
		a.paintColors = nil
		a.loops = nil
		a.loopUsed = nil
	}
	// 只清掉已经退休的元素键（上一波重建留下的）：本帧还要沿用的元素
	// 保留它的键与缓存，不然测试/保留岛下次读到的表是空的；退休元素在
	// 下一次驱动周期被收走，map 不会只涨不落。
	for el := range a.hoverKeys {
		if !el.Valid() {
			delete(a.hoverKeys, el)
		}
	}
	for el := range a.pressKeys {
		if !el.Valid() {
			delete(a.pressKeys, el)
		}
	}
	for el := range a.animKeys {
		if !el.Valid() {
			delete(a.animKeys, el)
		}
	}
	a.bridgeMu.Unlock()
}

func (a *App) beginIslandBuild() {}

// runIslandBuild 在一个岛里跑视图体：桥的当前 App / 当前岛、布局阶段的岛
// 归属、reduceMotion 缓存代次、每岛循环动画的生命周期。
func (a *App) runIslandBuild(id islandID, body func()) {
	rt := a.shellRT
	if rt == nil {
		body()
		return
	}
	prevIsland := rt.cur
	prevBridge := bridgeApp
	rt.cur = id
	if id == islandDrawerBody {
		// 虚拟列表的行在布局阶段才构建（此时 cur 已恢复）：抽屉正文的行回调
		// 归属正文岛；其他岛的构建全在 body 内完成。
		rt.frameIsland = id
	}
	bridgeApp = a
	frameAppActive = a
	reduceMotionFrame++
	rt.builds[id]++
	rt.totalBuilds++
	a.beginIslandBuild()

	// 每岛的循环动画：构建期间记录用到的 key；构完把不再用到的停掉。
	prevLoops := rt.curLoops
	used := map[string]bool{}
	rt.curLoops = used
	defer func() {
		rt.curLoops = prevLoops
		old := rt.loops[id]
		for k, v := range a.loops {
			if rt.activeLoops[k] != id {
				continue
			}
			if !used[k] {
				v.Stop()
				delete(a.loops, k)
				delete(rt.activeLoops, k)
			}
		}
		_ = old
		rt.loops[id] = used
		rt.cur = prevIsland
		bridgeApp = prevBridge
	}()

	untrack(body)
}

func (a *App) island(id islandID, withFocus bool, keyFn func(*hasher, *shellRuntime), body func()) {
	rt := a.shellRT
	if rt == nil {
		// 组件单独在无头测试里被调用（没有 Shell 运行时）：按即时模式直接建。
		body()
		return
	}
	ui.DynamicOn(func() islandKey {
		g := rt.rev.Get()
		l := rt.local[id].Get()
		if a.shellIslandHidden(rt) {
			return islandKey{Hidden: true, Local: l}
		}
		h := newHasher()
		h.u64(rt.themeHash)
		h.u64(hashPrefs(rt.prefs))
		if withFocus {
			h.u64(rt.focusSeen)
		}
		if keyFn != nil {
			keyFn(h, rt)
		}
		_ = g
		return islandKey{Hash: h.h, Local: l}
	}, func(k islandKey) {
		if k.Hidden || a.shellIslandHidden(a.shellRT) {
			return
		}
		a.runIslandBuild(id, body)
	})
}

// islandCoarse 用「全局 rev + 本地 rev」作 key：等价于旧的每帧重建语义（仅
// 该岛自己重建）。抽屉与迷你窗在收紧 key 之前先走这条。
func (a *App) islandCoarse(id islandID, withFocus bool, extra func(*hasher, *shellRuntime), body func()) {
	rt := a.shellRT
	if rt == nil {
		body()
		return
	}
	ui.DynamicOn(func() islandKey {
		g := rt.rev.Get()
		l := rt.local[id].Get()
		if a.shellIslandHidden(rt) {
			return islandKey{Hidden: true, Local: l}
		}
		h := newHasher()
		h.u64(g)
		h.u64(rt.themeHash)
		h.u64(hashPrefs(rt.prefs))
		if withFocus {
			h.u64(rt.focusSeen)
		}
		if extra != nil {
			extra(h, rt)
		}
		return islandKey{Hash: h.h, Local: l}
	}, func(k islandKey) {
		if k.Hidden || a.shellIslandHidden(a.shellRT) {
			return
		}
		a.runIslandBuild(id, body)
	})
}

// installShellDriver 装主窗的 OnFrameIdle 驱动。触发布建的条件与旧桥完全
// 一致（WakeEpoch / 本地唤醒 / framePending / 体读值动画 / FrameBuildWork），
// 区别只是它推进 rev / 岛的本地版本，由各岛 key 决定谁真的重建。
func (a *App) installShellDriver(rt *shellRuntime) {
	c := ui.Current()
	a.addContext(c)
	ui.OnCleanup(func() { a.removeContext(c) })
	ui.AfterFrame(func() {
		if r := a.shellRT; r == rt {
			r.frameIsland = islandNone
			frameAppActive = nil
		}
	})
	lastWake := ^uint64(0)
	lastLocal := ^uint64(0)
	lastGlobal := ^uint64(0)
	ui.OnFrameIdle(func(ui.Frame) bool {
		if a.shellRT != rt {
			return false
		}
		wake := ui.WakeEpoch()
		lw := a.localWake.Load()
		gw := a.globalWake.Load()
		a.bridgeMu.Lock()
		forced := rt.forced
		rt.forced = map[islandID]bool{}
		pending := rt.localPending
		rt.localPending = map[islandID]bool{}
		a.bridgeMu.Unlock()
		framePending := a.framePending
		if framePending {
			a.framePending = false
		}
		bodyAnims := a.bodyAnimsPending()
		fw := ui.FrameBuildWork()
		noWin := a.shellNoWin()
		focusNow := rt.focusR.Get()
		focusChanged := focusNow != rt.focusSeen
		ptrMoved := false
		if px, _ := ui.Pointer(); !rt.ptrSeen || px != rt.lastPtr {
			rt.ptrSeen, rt.lastPtr = true, px
			ptrMoved = true
		}
		hoverChanged := false
		if ptrMoved {
			hoverChanged = a.refreshCardHoverIntent()
		}
		work := noWin || wake != lastWake || lw != lastLocal || gw != lastGlobal ||
			framePending || len(pending) > 0 || len(forced) > 0 || bodyAnims || fw || focusChanged || hoverChanged
		if !work {
			return false
		}
		a.shellDrainToasts(rt)
		ui.RefreshHover()
		a.beginShellCycle()
		themeChanged := a.syncShellTheme(rt)
		global := noWin || themeChanged || wake != lastWake || gw != lastGlobal || fw || bodyAnims || focusChanged
		if focusChanged {
			rt.focusSeen = focusNow
		}
		if framePending && len(pending) == 0 && len(forced) == 0 {
			global = true
		}
		bump := map[islandID]bool{}
		for id := range forced {
			bump[id] = true
		}
		for id := range pending {
			bump[id] = true
		}
		if hoverChanged {
			// 卡片悬停外观只在抽屉正文里：重建岛正文，别连带重建外壳/表头。
			// 外壳里有 role=tablist 的表头，Linux GTK 4.24 每次重新 realize 一个
			// tab list 的 accessible 会刷两条 gtk_widget_get_parent critical；
			// 鼠标扫过卡片时每跨过一张卡都重建一次表头就是「持续报错」的来源。
			bump[islandDrawerBody] = true
		}
		for id := range bump {
			rt.local[id].Update(func(v uint64) uint64 { return v + 1 })
		}
		if global {
			rt.rev.Update(func(v uint64) uint64 { return v + 1 })
		}
		lastWake, lastLocal, lastGlobal = wake, lw, gw
		return true
	})
}

// shellLoop 是 island 构建期间 loop() 的归属登记：让循环动画跟着岛的生命周期
// 走（岛不再用某个循环时由 runIslandBuild 停掉）。
func (a *App) shellNoteLoop(key string) {
	rt := a.shellRT
	id := rt.activeIsland()
	if id == islandNone {
		return
	}
	if rt.curLoops != nil {
		rt.curLoops[key] = true
	}
	rt.activeLoops[key] = id
}

// shellTestBuilds 给测试/基准读本次窗口所有岛的构建次数（package 内测试用）。
func (a *App) shellTestBuilds() int64 {
	if a.shellRT == nil {
		return 0
	}
	return a.shellRT.totalBuilds
}

func (a *App) shellTestIslandBuilds(id islandID) int64 {
	if a.shellRT == nil {
		return 0
	}
	return a.shellRT.builds[id]
}

// shellDrainToasts 把排队的 toast 交给框架（原 shellBody 在每帧开头做）。
// 只在窗口实际可见时执行；窗口隐藏时留在队列，恢复/下一帧再交。
func (a *App) shellDrainToasts(rt *shellRuntime) {
	if a.Background || (rt != nil && rt.hidden) {
		return
	}
	a.drainToasts()
}

// shellForceRebuild 让下一次帧驱动把每个岛都重建一遍：给测试换桩全局绘制
// 函数后使用（生产路径不应调用；保留式视图只在 key 变时重建）。
func (a *App) shellForceRebuild() {
	rt := a.shellRT
	if rt == nil {
		return
	}
	a.bridgeMu.Lock()
	for id := islandID(1); id < islandCount; id++ {
		rt.localPending[id] = true
	}
	a.bridgeMu.Unlock()
	a.localWake.Add(1)
}

// requestNextDrawFrame marks the root dirty so the next frame paints and runs
// its AfterFrame hooks (scroll lock/prefetch observers) without rebuilding an
// island. The engine's frame defer sees the dirty root and asks for the frame.
func (a *App) requestNextDrawFrame() {
	if rt := a.shellRT; rt != nil && rt.root.Valid() && !a.Background && !a.Hidden() {
		rt.root.Repaint()
	}
}
