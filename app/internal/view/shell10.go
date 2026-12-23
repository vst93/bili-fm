package view

// 1.0 保留式主窗外壳（组件岛版）。原来的即时模式 shellBody 已拆成若干
// 独立岛：背景 / 标题栏 / 主区 / 播放栏 / 抽屉 / 弹窗 / toast / 迷你窗。
// 岛之间只在共享信号变化时各自按 key 快照决定是否重建，不再整窗重建。

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// retainedShell 由 App.Shell() 在窗口内容挂载时调用一次。
func (a *App) retainedShell() {
	c := ui.Current()
	ui.OnCleanup(registerBridgeOwner(a))
	rt := a.initShellRuntime(c)
	a.installShellDriver(rt)

	// 隐藏状态镜像给后台轮询读（Hidden()）；窗口隐藏 / 恢复时框架通过 Reader
	// 直接唤醒订阅它的岛，这里只同步原子量和字段。
	ui.Watch(func() bool { return rt.hiddenR.Get() }, func(v, _ bool) {
		rt.hidden = v
		a.noteHidden(v)
	})
	// 桌面偏好：高对比 / 减少透明度叠进主题；ReduceMotion 等进 key 快照。
	ui.Watch(func() ui.Preferences { return c.Preferences() }, func(p, _ ui.Preferences) {
		a.applyShellPrefs(rt, p)
	})

	a.syncShellTheme(rt)
	c.Root().Style(style.Background(style.Transparent))
	rt.initializing = false
	rt.ready = true

	// 迷你模式 / 主窗二选一：只在 Mini 翻转时重建分支（不随 rev 重建）。
	ui.DynamicOn(func() bool {
		rt.rev.Get()
		return a.Mini
	}, func(mini bool) {
		if mini {
			a.island(islandMini, true, a.miniKey, func() {
				a.MiniShell()
			})
			return
		}

		// 背景：时段渐变 + 方向光晕 / 时段光罩 + 当前封面的氛围光。
		a.island(islandBackground, false, a.backgroundKey, func() {
			ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
				a.backdrop()
				a.lightField()
				a.ambient()
			})
		})

		// 前景浮在背景之上。
		ui.Column().Style(style.Position(style.Absolute), style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			a.island(islandTitleBar, true, a.titleBarKey, a.titleBar)
			a.island(islandHome, true, a.homeLayoutKey, a.homeStage)
			ui.Box().Style(style.Position(style.Absolute), style.Left(0), style.Right(0), style.Bottom(0)).Children(func() {
				a.island(islandPlayerBar, true, a.playerBarKey, a.playerBar)
			})
			a.island(islandDrawer, true, a.drawerChromeKey, a.drawerChromeBookkeeping)
			a.island(islandModal, true, a.modalKey, a.modal)
			a.island(islandToast, false, a.toastKey, a.toastViewport)
		})
	})
}

// shellHomeFrame 是原来 shellBody 在每帧开头调用的图片缓存帧登记：现在放到
// 主区岛（Retain 头像只在这里）构建时。抽屉岛的预取 priority 清理由
// imagecache 的 PrunePriority 在抽屉构建里负责（见 drawerBookkeeping）。
func (a *App) shellHomeFrame() {
	if f, ok := a.Images.(interface{ BeginFrame() }); ok {
		f.BeginFrame()
	}
	if p, ok := a.Images.(interface{ PrunePriority() }); ok {
		p.PrunePriority()
	}
}
