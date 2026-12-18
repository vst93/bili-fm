package view

import (
	"fmt"
	"time"

	"github.com/egoist/mygo/ui"
)

func (a *App) setTheme(t Theme) {
	a.Theme = t
	if a.OnThemeChange != nil {
		a.OnThemeChange(t)
	}
}

// SetAppearance updates the app-wide appearance and transparency tokens.
// mode is the user preference ("light", "dark", "auto" or "system");
// "auto" resolves against the current time-of-day period (appearanceForPeriod)
// and "system" against the desktop's reading, falling back to the time of day
// when it is not known yet (see resolveAppearance). The stored preference stays
// "system" — resolving it to light/dark before saving would freeze the app on
// whichever appearance the desktop happened to have at that moment.
func (a *App) SetAppearance(mode string, transparency float64) {
	a.Appearance = normalizeAppearance(mode)
	base := ThemeFor(a.Theme.Period).withPreferences(a.Theme.HighContrast, a.rt)
	a.setTheme(a.refreshAppearance(base, transparency))
}

// AppearancePref returns the stored preference, falling back to the resolved
// mode for callers (tests / older code) that set Theme directly. Persisting
// this rather than Theme.Mode is what keeps "auto" across restarts.
func (a *App) AppearancePref() string {
	if a.Appearance != "" {
		return normalizeAppearance(a.Appearance)
	}
	return normalizeAppearance(a.Theme.Mode)
}

// refreshAppearance re-applies the stored preference to a theme that was
// rebuilt from a period base. withPreferences copies the old resolved Mode,
// so auto must be resolved again from the new Period, and system again from
// the desktop reading — carrying it here is what keeps a rebuilt theme
// following the desktop instead of falling back to the time of day.
func (a *App) refreshAppearance(th Theme, transparency float64) Theme {
	return th.withSystem(a.sysKnown, a.sysDark).withAppearance(a.AppearancePref(), transparency)
}

// noteHidden 记录本帧的「窗口什么都没显示」，同时写一份给其它 goroutine 读的
// 原子量（见 App.hidden）。UI 线程专用。
func (a *App) noteHidden(h bool) {
	a.WindowHidden = h
	a.hidden.Store(h)
}

// Hidden 报告窗口此刻什么都没显示（最小化 / 托盘 / 另一个桌面 / 被别的窗口盖住），
// **可以从任意 goroutine 调用**。
//
// 后台循环用它决定要不要请求重绘：不可见时的重绘等于白建一次视图
// （框架会把绘制 hold 住，但构建照跑，实测 ~1ms/帧）。
func (a *App) Hidden() bool { return a.hidden.Load() }

// SetBackground 切换「窗口在后台」：进入后台时清掉界面持有的封面位图，
// 并清空图片缓存（隐藏时的位图没人看，留着只会占 Go 堆 + GPU 纹理）；
// 回到前台时复位唱片旋转基准，避免把后台停转的时间当成一次 seek。
func (a *App) SetBackground(on bool) {
	a.Background = on
	if on {
		a.shownCoverBmp = nil
		// 真实缓存有 Purge；测试桩不需要实现它（ImageStore 不强制）。
		if p, ok := a.Images.(interface{ Purge() }); ok {
			p.Purge()
		}
		return
	}
	a.resetDisc(time.Now())
}

// Notify 弹一个 toast（等价原版的 toast({ content })，由视图下一帧显示）。
// 可以从任意 goroutine 调用。
func (a *App) Notify(message string) {
	a.notifyToast(ui.Toast{Title: message})
}

// NotifyType 弹一个带类型（error / warning / success）的 toast。
func (a *App) NotifyType(typ, message string) {
	a.notifyToast(ui.Toast{Title: message, Type: typ})
}

// NotifyAction 弹一个带动作按钮的 toast（例如「更改」「去播放」）。动作型
// 提示留得更久（6s），否则还没看清按钮就消失了。
func (a *App) NotifyAction(typ, message, action string, fn func()) {
	a.notifyToast(ui.Toast{Title: message, Type: typ, Action: action, OnAction: fn, Timeout: 6 * time.Second})
}

func (a *App) notifyToast(t ui.Toast) {
	if t.Title == "" {
		return
	}
	// 原版 utils/toast.ts 的默认时长是 2s，而框架默认 4s —— 不显式覆盖
	// 的话 toast 会比原版多挂一倍时间。调用点给了时长就用调用点的。
	if t.Timeout == 0 {
		t.Timeout = toastDuration
	}
	a.toastMu.Lock()
	a.toasts = append(a.toasts, t)
	a.toastMu.Unlock()
	// 1.0：Invalidate 只请求重画，不会重建视图；这里必须走 Update / Post，
	// 既推进 WakeEpoch 也恢复暂停的每帧重建循环，toast 才能立刻出现。
	a.Update(func() {})
}

// drainToasts 在构建帧时把排队的 toast 交给框架显示。
func (a *App) drainToasts() {
	c := ui.Current()
	a.toastMu.Lock()
	list := a.toasts
	a.toasts = nil
	a.toastMu.Unlock()
	for _, t := range list {
		c.AddToast(t)
	}
}

// ListContext 返回一个抽屉当前的浏览上下文。固定抽屉只保留最后一次上下文；
// 搜索词 / 排序、tab、收藏夹、UP、合集都在里面，所以同类抽屉换了这些就会
// 走刷新（回第一页），而同 key 再次打开时可以复用同一份卡片与滚动位置。
func (a *App) ListContext(key string) string {
	switch key {
	case "popular":
		return "popular|" + a.RecTab
	case "history":
		return "history|" + a.HistTab
	case "favorite":
		return fmt.Sprintf("favorite|%d", a.FolderID)
	case DrawerSearch:
		sort := a.SortOrder
		if sort == "" {
			sort = SortTotal
		}
		return fmt.Sprintf("search|%s|%s", a.Query, sort)
	case DrawerUp:
		return fmt.Sprintf("up|%d|%s", a.UpMid, a.UpTab)
	case DrawerSeries:
		return fmt.Sprintf("series|%d|%d", a.UpMid, a.SeriesID)
	case DrawerPlaylist:
		return "playlist|" + a.PlaylistTab
	}
	return key
}

// InvalidateBrowsing 在成功登录 / 切换账号后调用：所有浏览列表、文件夹
// 元数据与分页游标都作废，旧账号的异步结果（靠 List.Gen / BrowseGeneration）
// 不得再落地。播放列表与播放状态不属于浏览数据，保持不动。
func (a *App) InvalidateBrowsing() {
	a.BrowseGeneration++
	a.listsMu.Lock()
	for _, l := range a.Lists {
		l.Invalidate()
	}
	a.listsMu.Unlock()
	a.Folders = nil
	a.FolderID = 0
	// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
	a.CollectScroll = ui.NewScrollState()
	a.UpOffset = ""
	a.FeedOffset = ""
	a.HistCursor = HistCursor{}
	a.SeriesList = nil
	a.UpFollowPending = false
	a.UpFollowed = false
	a.UpFans = 0
	a.SearchRequestID++
}

// ListFor 返回某个抽屉的列表状态，没有就建一个。
// 会在界面线程与网络 goroutine 里同时调用，所以对 map 加锁；返回的 *List 字段
// 仍约定只在 Win.Update 回调和界面线程里改。
func (a *App) ListFor(key string) *List {
	a.listsMu.Lock()
	defer a.listsMu.Unlock()
	if a.Lists == nil {
		a.Lists = map[string]*List{}
	}
	l := a.Lists[key]
	if l == nil {
		l = &List{
			Scroll:     ui.NewScrollState(),
			GridScroll: ui.NewScrollState(),
			RowsScroll: ui.NewScrollState(),
			Grid:       &listState{},
			Rows:       &listState{},
		}
		l.Grid.bind(l.GridScroll)
		l.Rows.bind(l.RowsScroll)
		a.Lists[key] = l
	}
	return l
}

// list 返回当前抽屉的列表状态。
func (a *App) list() *List {
	key := a.Drawer
	if key == "" {
		// 退场期间 a.Drawer 已清空、内容仍按 drawerShown 渲染，而 1.0 的
		// 列表行回调可能在构建闭包返回后才跑（那时 a.Drawer 已还原）：
		// 用最后显示的那个 key 兜底。
		key = a.drawerShown
	}
	return a.ListFor(key)
}

// SectionIndex 返回分区 key 的下标，找不到时返回 0。
func SectionIndex(key string) int {
	for i, s := range Sections {
		if s.Key == key {
			return i
		}
	}
	return 0
}

// RefreshTheme 在时段变化时重新取令牌（保留无障碍偏好：从时段基态重推）。
// 自动外观在这里重新按新时段解析，所以跨越 06:00 / 18:00 时整窗会在
// 一分钟内切换明暗。
func (a *App) RefreshTheme() {
	t := a.Theme
	base := ThemeAt(time.Now()).withPreferences(t.HighContrast, a.rt)
	a.setTheme(a.refreshAppearance(base, t.Transparency))
}

// ReducedTransparency 报告桌面是否要求「减少透明度」。值为 main 经
// mygo.Theme.Preferences() 读到后由 SetReduceTransparency 写入。
func (a *App) ReducedTransparency() bool { return a.rt }

// SetReduceTransparency 记录桌面的「减少透明度」偏好，并在变化时把整份主题
// 从时段基态重推（同时保留高对比）。由 main 在启动时与 OnUpdated 里调。
// 返回是否真的变了 —— 调用方可据此决定要不要重画一帧。
func (a *App) SetReduceTransparency(rt bool) bool {
	if a.rt == rt {
		return false
	}
	a.rt = rt
	a.setTheme(a.refreshAppearance(a.Theme.withPreferences(a.Theme.HighContrast, rt), a.Theme.Transparency))
	return true
}

// SetSystemDark 记录桌面是否处于深色外观（Windows 深色模式 / macOS 外观 /
// Linux 桌面主题）。由 main 在启动时读一次 mygo.Theme.IsDark()，并在
// mygo.Theme.OnUpdated 回调里再调一次。**不调 mygo.Theme.SetSource**：那会把
// IsDark() 变成我们自己选的值，「跟随系统」就名存实亡。
//
// 值没变时（包括首次读到 false 之后的重复 false）返回 false，也不重建主题；
// 第一次调用总是重建一次（从「未知」变成「已知浅色」本身是一次变化 —— 此
// 前「system」在按时间表走，此刻要改成跟桌面）。
func (a *App) SetSystemDark(dark bool) bool {
	if a.sysKnown && a.sysDark == dark {
		return false
	}
	a.sysKnown, a.sysDark = true, dark
	// 必须从**时段基态**重建（与 SetAppearance 同一条路）：withAppearance 只会
	// 把浅色令牌换成深色，不会反方向还原 —— 直接拿当前主题重推，系统从深色
	// 转浅色时 Mode 变了、令牌却还停在深色。
	base := ThemeFor(a.Theme.Period).withPreferences(a.Theme.HighContrast, a.rt)
	a.setTheme(a.refreshAppearance(base, a.Theme.Transparency))
	return true
}

// CurrentSection 返回当前分区。
func (a *App) CurrentSection() Section {
	if a.Section < 0 || a.Section >= len(Sections) {
		return Sections[0]
	}
	return Sections[a.Section]
}

// canNavigate 报告上一集/下一集是否有意义（原版 canNavigateNext）：
// 播放列表模式看来源列表长度，否则看当前队列长度。
func (a *App) canNavigate() bool {
	if a.RadioOn {
		// 电台会持续补充相关推荐，即使当前队列只剩一条，下一首仍然有意义。
		return true
	}
	if a.PlayingPlaylist != "" {
		return len(a.playlistActive(a.PlayingPlaylist)) > 1
	}
	return len(a.Queue) > 1
}

// CanNavigate 报告上一首/下一首是否有意义（供系统媒体中心推送 CanGoNext）。
func (a *App) CanNavigate() bool { return a.canNavigate() }

// Current 返回正在播放的曲目（可能为 nil）。
func (a *App) Current() *Track {
	if a.Index < 0 || a.Index >= len(a.Queue) {
		return nil
	}
	return &a.Queue[a.Index]
}

// icon 解析一段内联 SVG，用于界面图标。
