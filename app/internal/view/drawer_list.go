package view

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/vst93/bili-fm/app/internal/imagecache"
)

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
	if needFrame {
		a.markFramePending()
	}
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
func (a *App) holdListScroll(hold *scrollHold, st *listState, sc *ui.ScrollState, shown bool) (locked, needFrame bool) {
	if !scrollHoldEnabled {
		return false, false
	}
	offset := float64(0)
	if shown && st != nil {
		first, _ := st.Visible()
		offset = float64(first)*1048576 + float64(sc.Y())
	}
	locked, needFrame = hold.observe(offset, shown)
	if sc.Scrolling() {
		locked, needFrame = true, true
	}
	return locked, needFrame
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
	st.observe(list)
	// 卡片网格靠「滚到底自动翻页」，用户得能看出还剩多少 —— 框架的滚动条
	// 默认只在悬停时出现，翻页时拇指一闪一闪看不出位置。
	list.KeepScrollbars(true)
}

// observeDrawerScroll 在布局后观察网格/列表的滚动锁、封面预取窗口与到底自动
// 翻页：这些东西不必重建正文岛（虚拟列表自己滚/画），只在滚动锁翻转、预取
// 窗口还没稳定或要再走一帧时告诉调用方请求下一帧。
func (a *App) observeDrawerScroll() (needFrame bool) {
	if a.Background || a.Hidden() {
		return false
	}
	if a.Drawer == "" && a.drawerShown == "" {
		return false
	}
	dk := a.Drawer
	if dk == "" {
		dk = a.drawerShown
	}
	if dk == DrawerDanmaku {
		switch a.DanmakuTab {
		case TabReply:
			a.observeRepliesScroll()
			return false
		case TabDanmaku:
			return a.observeDanmakuScroll()
		case TabSubtitle:
			return a.observeSubtitleScroll()
		}
	}
	if usesCardGridFor(a, dk) {
		return a.observeCardGridScroll(dk)
	}
	l := a.peekList(dk)
	if l == nil {
		return false
	}
	switch dk {
	case DrawerParts:
		bi := a.Browse()
		if bi == nil || len(bi.Parts) == 0 || l.Grid == nil || l.GridScroll == nil {
			return false
		}
		st := l.Grid
		locked, need := a.holdListScroll(&a.partsHold, st, l.GridScroll, true)
		if need {
			needFrame = true
		}
		if locked != a.scrollHoldHeld {
			a.scrollHoldHeld = locked
			a.shellQueueLocal(islandDrawerBody)
			needFrame = true
		}
		if a.prefetchPartCovers(st, &l.prefetch, bi.Parts, gridColsFor(windowWidth())) {
			needFrame = true
		}
	case DrawerPlaylist:
		items := a.playlistActive(a.PlaylistTab)
		if len(items) == 0 || l.Rows == nil || l.RowsScroll == nil {
			return false
		}
		st := l.Rows
		locked, need := a.holdListScroll(&a.playlistHold, st, l.RowsScroll, true)
		if need {
			needFrame = true
		}
		if locked != a.scrollHoldHeld {
			a.scrollHoldHeld = locked
			a.shellQueueLocal(islandDrawerBody)
			needFrame = true
		}
		if a.prefetchPlaylistCovers(st, &l.rowsPrefetch, items) {
			needFrame = true
		}
	}
	return needFrame
}

func usesCardGridFor(a *App, key string) bool {
	switch key {
	case DrawerParts, DrawerPlaylist, DrawerDanmaku:
		return false
	case DrawerUp:
		return a.UpTab != UpTabSeries
	}
	return true
}

func (a *App) observeCardGridScroll(dk string) (needFrame bool) {
	l := a.peekList(dk)
	if l == nil || l.Grid == nil || l.GridScroll == nil || len(l.Cards) == 0 {
		return false
	}
	st := l.Grid
	sc := l.GridScroll
	locked, need := a.holdListScroll(&l.liftHold, st, sc, true)
	if need {
		needFrame = true
	}
	changed := locked != a.scrollHoldHeld
	a.scrollHoldHeld = locked
	if changed {
		a.shellQueueLocal(islandDrawerBody)
		needFrame = true
	}
	cols := gridColsFor(windowWidth())
	if a.prefetchCardCovers(st, &l.prefetch, l.Cards, cols) {
		needFrame = true
	}
	// 到底自动翻页：与旧正文构建里的判定同一套（离开底部 / 封顶滑窗下
	// 用户上滚都会松开闩锁）。
	if !a.drawerClosing && a.Act.LoadMore != nil {
		first, last := st.Visible()
		rows := (len(l.Cards) + cols - 1) / cols
		y := sc.Y()
		userUp := y < l.lastGridY-0.5 && y < sc.MaxY()-1
		if last < rows-1 || (first == 0 && last >= rows-1) || userUp {
			l.autoLoadLatched = false
		}
		l.lastGridY = y
		if !userUp && canAutoLoadMore(l, first, last, rows) && !l.autoLoadLatched {
			l.autoLoadLatched = true
			a.Act.LoadMore()
		}
	}
	return needFrame || changed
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
func (a *App) prefetchCardCovers(st *listState, gate *prefetchGate, cards []Card, cols int) (needFrame bool) {
	return a.prefetchWindowCovers(st, gate, len(cards), cols,
		func(i int) string { return cards[i].Cover })
}

// TODO(mygo 1.0): ui.ListState is gone: List takes items, a key and a row function; selection is a *ui.Signal[K] or a *ui.Set[K]
// prefetchPartCovers 是选集网格版的封面预取（同一套窗口，封面地址走 partCover）。
func (a *App) prefetchPartCovers(st *listState, gate *prefetchGate, parts []Part, cols int) (needFrame bool) {
	return a.prefetchWindowCovers(st, gate, len(parts), cols,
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
func (a *App) prefetchWindowCovers(st *listState, gate *prefetchGate, n, cols int, cover func(int) string) (needFrame bool) {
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
	if !stable {
		needFrame = true
	}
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
	return needFrame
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
	resolveFieldWidthsInto(fields, rowW, widths)
	return widths
}

// resolveFieldWidthsInto 是 resolveFieldWidths 的零分配版本：把结果写进调用方
// 的缓冲（每张卡每帧一次，一屏十几张卡就是十几个切片）。
func resolveFieldWidthsInto(fields []cardField, rowW float32, widths []float32) {
	clear(widths)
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
		return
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
// watchCardBounds 用 ui.AfterFrame 在每帧布局之后把卡片矩形快照到
// a.cardBounds（下一帧的 cardHovered 读它）。只在 Shell() 里调用一次。
func (a *App) watchCardBounds() {
	ui.AfterFrame(func() {
		if a.observeDrawerScroll() {
			a.requestNextDrawFrame()
			if c := ui.Current(); c != nil {
				c.Post(func() {})
			}
		}
		if len(a.cardRects) > 0 {
			if a.cardBounds == nil {
				a.cardBounds = make(map[string]ui.Rect, len(a.cardRects))
			}
			for k, el := range a.cardRects {
				if b := el.Bounds(); b.W > 0 && b.H > 0 {
					a.cardBounds[k] = b
				}
			}
		}
		if a.refreshCardHoverIntent() {
			// 布局后才发现悬停卡变了：留到下一帧驱动里重建（帧中重建会让虚拟
			// 列表的新行等到再下一帧布局才出现，闪一帧空列表）。
			a.shellQueueLocal(islandDrawerBody)
			ui.Current().Post(func() {})
		}
	})
}

// refreshCardHoverIntent 在布局后按指针位置预判下一帧该悬停哪张卡：卡片悬停
// 外观在 renderCard 里按几何算，保留式抽屉不会每帧重建，所以只有「指针进出
// 某张卡」时才让抽屉岛重建一次（卡内移动/光晕仍是 paint-only）。返回键和
// renderCard 的 cardHovered 用同一个 cardHoverIntent 判定。
func (a *App) refreshCardHoverIntent() bool {
	if a.shellRT == nil || len(a.cardBounds) == 0 {
		return false
	}
	if a.Background || a.Hidden() || a.scrollHoldHeld {
		return false
	}
	if a.Drawer == "" && a.drawerShown == "" {
		return false
	}
	px, _ := ui.Pointer()
	want := ""
	bestArea := float32(0)
	for k, b := range a.cardBounds {
		if b.W <= 0 || b.H <= 0 {
			continue
		}
		actual := !(b.X > px.X || b.Y > px.Y || b.X+b.W < px.X || b.Y+b.H < px.Y)
		if actual {
			if area := b.W * b.H; want == "" || area < bestArea {
				want, bestArea = k, area
			}
		}
	}
	if want == "" && a.cardHoverKey != "" {
		if b, ok := a.cardBounds[a.cardHoverKey]; ok && b.W > 0 && b.H > 0 {
			x, y := px.X-b.X, px.Y-b.Y
			if x >= -cardHoverSlop && x <= b.W+cardHoverSlop && y >= -cardHoverSlop && y <= b.H+cardHoverSlop {
				want = a.cardHoverKey
			}
		}
	}
	return want != a.cardHoverKey
}

func (a *App) cardHovered(box ui.Element, key string, prev ui.Element) bool {
	// 1.0 的 OnHover 在每帧重建下到达时机不可靠（引擎的 rehover 在帧尾，
	// 构建读的是上一帧的旧值）：改为按**指针位置 + 卡片上一帧布局出的矩形**
	// 判。矩形取的是上一帧渲染时留下的元素（prev，已完成布局）的 Bounds；
	// 不能先把它换成这一帧刚造出来的新元素 —— 那个还没布局过，Bounds 是 0
	// 或半成品，几何判定就退化成按悬停信号（上浮 3px 后指针出盒、信号翻转、
	// 回落、再命中…底边反复抽动）。
	b := a.cardBounds[key]
	if b.W <= 0 || b.H <= 0 {
		// 没注册 watchCardBounds（直接跑视图的测试）时退回读上一帧的元素。
		b = prev.Bounds()
	}
	if b.W <= 0 || b.H <= 0 {
		// 还没布局过：先按引擎的悬停（真机上首帧也正常），退化回老逻辑。
		if elHovered(box, "drawer.go:2056") {
			a.cardHoverKey = key
			return true
		}
		return false
	}
	px, _ := ui.Pointer()
	actual := !(b.X > px.X || b.Y > px.Y || b.X+b.W < px.X || b.Y+b.H < px.Y)
	hovered, latch := cardHoverIntent(actual, a.cardHoverKey == key, px.X-b.X, px.Y-b.Y, b.W, b.H)
	if latch {
		a.cardHoverKey = key
	} else if a.cardHoverKey == key {
		a.cardHoverKey = ""
	}
	return hovered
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
	// prev 是上一帧这张卡的元素（已布局，Bounds 是它上一帧的矩形）：本帧的
	// 悬停几何判定读它，判完再把这帧新造的 box 存进去给下一帧用。
	prev := a.cardRects[spec.Key]
	a.cardRects[spec.Key] = box
	box = box.Style(style.Grow(1), style.Basis(0), style.Radius(12), style.Overflow(style.Clip))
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
	hovered := a.cardHovered(box, spec.Key, prev) && !locked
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
	case a.Theme.Mode == "dark" && pressed:
		// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		box.Style(style.Background(a.Theme.GlassActive), style.BorderWidth(pick[float32](spec.Active, 2, 1)), style.BorderColor(a.Theme.Blue))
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
		box.Style(style.Background(a.Theme.Blue.Alpha(0.22)), style.BorderWidth(2), style.BorderColor(style.Hex("#0284c7")), style.Shadow(style.BoxShadow{X: 0, Y: 10, Blur: 28, Spread: 0, Color: style.Hex("#0f172a").Alpha(0.12)}))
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
			// 闭包里读 a.Theme（不捕获 t 那份 400 字节的值拷贝）：捕获 t 会让
			// 每张卡每帧把它复制到堆上（Theme 400 字节 × 一屏十几张）。
			box.Style(style.Dynamic(func() style.Attr {
				return cardHoverAttrs(a.Theme, kAnim.Get())
			}))
		} else {
			box.Style(cardHoverAttrs(a.Theme, 0))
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
		// TODO(mygo 1.0): .Background(a.Theme.CoverPlaceholder()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(style.Width(style.Fill), style.Height(100), style.NoShrink(true), style.Background(a.Theme.CoverPlaceholder()), style.Overflow(style.Clip), style.Radius(12, 12, 0, 0)).Children(func() {
			bmp := a.Images.Get(spec.Cover, imagecache.WidthCard)
			if !spec.Lazy {
				bmp = a.Images.Bitmap(spec.Cover, imagecache.WidthCard)
			}
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if bmp != nil {
				ui.Image(bmp).Fit(ui.Cover).Style(style.Width(style.Fill), style.Height(style.Fill))
			} else if ph := placeholderCoverFor(a.Theme); ph != nil {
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
		// TODO(mygo 1.0): .Background(a.Theme.glassVeil(cardFooterBG(hovered), "#1b2c43", 0.20)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .InsetShadow(style.Hex("#ffffff").Alpha(0.18)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Shadow(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Style(style.Width(style.Fill), style.Grow(1), style.Padding(4, 8), style.Background(a.Theme.glassVeil(cardFooterBG(hovered), "#1b2c43", 0.20)), style.Shadow(style.BoxShadow{X: 0, Y: 1, Blur: 0, Spread: 0, Color: style.Hex("#ffffff").Alpha(0.18), Inset: true})).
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
						// TODO(mygo 1.0): .TextColor(a.Theme.Ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Height(th) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Padding(tsh) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(spec.Title).Style(style.FontSize(14), style.FontWeight(700), style.TextColor(a.Theme.Ink), style.SingleLine(true), style.Height(th), style.Padding(tsh, 0, 0, 0), style.Grow(1), style.MinWidth(0)).Tooltip(spec.Title)
					})
				} else {
					// TODO(mygo 1.0): .TextColor(a.Theme.Ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Height(th) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Padding(tsh) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(spec.Title).Style(style.FontSize(14), style.FontWeight(700), style.TextColor(a.Theme.Ink), style.SingleLine(true), style.Height(th), style.Padding(tsh, 0, 0, 0)).Tooltip(spec.Title)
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
	var widthBuf [cardFieldsMax]float32
	widths := widthBuf[:len(fields)]
	resolveFieldWidthsInto(fields, w, widths)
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
	// 快路径：绝大多数卡片里是短形态（09-11 / 昨天 / 3天前），没有阶梯可挑。
	// 直接判形态，省掉 pubdateCandidates 的切片分配与解析（每张卡每帧一次）。
	// 判据与 pubdateCandidates 的快路径一致，外加「没有首尾空白」（那里会
	// TrimSpace，带空白的值要走常规路径才对得上）。
	if len(value) != 10 || value[4] != '-' || value[7] != '-' {
		if strings.TrimSpace(value) == value {
			return value
		}
	}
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

// observeRepliesScroll 在布局后更新评论列表的锚点并检查到底自动翻页。
// 滚动评论列表本身不重建正文，锚点与翻页条件都从当前 layout 的 Visible 读。
func (a *App) observeRepliesScroll() {
	if a.repliesList == nil || len(a.Comments) == 0 {
		return
	}
	st := a.repliesList
	now := ui.Current().Now()
	layoutPending := !a.repliesChangedAt.IsZero() && a.repliesChangedAt.Equal(now)
	first, last := st.Visible()
	if !layoutPending && first >= 0 && first < len(a.Comments) {
		a.repliesAnchor = commentKeyFor(a.Comments[first])
		a.repliesAnchorIdx = first
	}
	if layoutPending {
		return
	}
	if a.Drawer != "" && !a.drawerClosing && a.Act.LoadComments != nil &&
		canLoadMoreComments(a.RepliesHasMore, a.RepliesLoading, first, last, len(a.Comments)) &&
		!a.RepliesLoadErr {
		a.Act.LoadComments(a.ReplyPage + 1)
	}
}
