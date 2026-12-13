package view

import "github.com/egoist/mygo/ui"

// shortcuts 注册全局快捷键，与原版一致：
//
//	空格       暂停 / 播放
//	← →        上一集 / 下一集
//	↑ ↓        音量 ±5%
//	Esc        关闭面板
//	Ctrl/Cmd+W 最小化（原版 minimize_window）
//	Ctrl/Cmd+Q 退出（原版 quit_app）
//
// 视频弹窗开着时（a.VideoOpen），原版的 isPlayVideo 分支会屏蔽其余快捷键：
// 空格改控弹窗里的视频、Esc 关弹窗，← → ↑ ↓ 全部 return（见下）。
//
// root 是窗口根元素：空格要额外注册在它上面，原因见 bindSpace。
//
// 按住不放时的语义按 mygo 0.8.0 的 `Context.ShortcutRepeated` 分两类：
//
//	音量 ↑ ↓   连续步进（按住就一直加/减，与原生 range 控件一致）
//	← →        只吃首次按下（按住不会一路跳完整个队列）
//	空格       只吃首次按下（自动重复会把暂停/播放来回切）
func (a *App) shortcuts(root ui.Element) {
	// 空格是**开关**：自动重复会把播放/暂停来回切（按住一秒能切十来次），
	// 所以只吃首次按下（mygo 0.8.0 的 ShortcutRepeated，等价 web 的
	// KeyboardEvent.repeat）。
	c := ui.Current()
	bindSpace(root, func() {
		if c.ShortcutRepeated() {
			return
		}
		if a.Act.TogglePlay != nil {
			a.Act.TogglePlay()
		}
	})
	// TODO(mygo 1.0): c.OnShortcut is gone: ui.Shortcut(mods, key, fn), for as long as the component is shown; for the keys while the focus is inside an element, el.OnShortcut(mods, key, fn)
	c.OnShortcut(0, ui.KeyLeft, func() {
		// 原版视频模式（isPlayVideo）分支里对 ← → ↑ ↓ 直接 return（「播放视频时
		// 屏蔽快捷键」）：弹窗自己带进度/音量控件，主窗再切集/调音量会互相打架。
		if a.VideoOpen {
			return
		}
		// 切集是**动作**：按住 ← 不该一路退回整个队列。
		if c.ShortcutRepeated() {
			return
		}
		if a.Act.Prev != nil {
			a.Act.Prev()
		}
	})
	c.OnShortcut(0, ui.KeyRight, func() {
		if a.VideoOpen {
			return
		}
		if c.ShortcutRepeated() {
			return
		}
		if a.Act.Next != nil {
			a.Act.Next()
		}
	})
	// 音量是**步进**：按住 ↑ ↓ 连续加减，与原生 range 控件的手感一致
	//（mygo 文档：an action that steps while the key is held takes every key）。
	c.OnShortcut(0, ui.KeyUp, func() {
		if a.VideoOpen {
			return
		}
		a.nudgeVolume(0.05)
	})
	c.OnShortcut(0, ui.KeyDown, func() {
		if a.VideoOpen {
			return
		}
		a.nudgeVolume(-0.05)
	})
	// 原版 lib 里的窗口快捷键（titleBar.tsx 的 keydown）：
	// Ctrl/Cmd+W 最小化、Ctrl/Cmd+Q 退出。「快捷键」对话框里一直写着这两条，
	// 但原生版此前只有托盘 / 菜单入口 —— 对齐上。
	c.OnShortcut(ui.Cmd, ui.KeyW, func() {
		if a.Act.Minimize != nil {
			a.Act.Minimize()
		}
	})
	c.OnShortcut(ui.Cmd, ui.KeyQ, func() {
		if a.Act.Quit != nil {
			a.Act.Quit()
		}
	})
	c.OnShortcut(0, ui.KeyEscape, func() {
		// 原版视频弹窗打开时 Esc 关弹窗（其余快捷键屏蔽）。
		if a.VideoOpen {
			if a.Act.CloseVideo != nil {
				a.Act.CloseVideo()
			}
			return
		}
		if a.Modal != nil {
			// 模态框开着时 Esc 等价点关闭。
			if a.Modal.Kind == "login" {
				if a.Act.CloseLogin != nil {
					a.Act.CloseLogin()
				}
			} else if a.Act.CloseModal != nil {
				a.Act.CloseModal()
			}
			return
		}
		switch {
		case a.Drawer != "":
			// 走统一入口：从列表点进选集时，Esc 等价于「回到来时的列表」，
			// 而不是直接落回主区（issue #37 ①，见 drawer.go 的 closeDrawer）。
			a.closeDrawer()
		case a.ShowSpeed:
			a.ShowSpeed = false
		case a.ShowVolume:
			a.ShowVolume = false
		}
	})
}

// bindSpace 把空格（播放 / 暂停）同时注册在**窗口**和**窗口根元素**上。
//
// mygo 的规矩是「聚焦的按钮 / 开关保留 Enter 与空格」（docs/ui/input.md）。
// 于是点过任意一个按钮之后，空格会被那个按钮吃掉 —— 等于再点一次那个按钮：
// 点完收藏按空格 = 又收藏一次、点完下一集按空格 = 又切一首、点完搜索按空格
// = 又搜一次，而播放/暂停根本不动。原版应用是反过来的：它在 keydown 的捕获
// 阶段对按钮 preventDefault + stopPropagation，专门把空格从按钮手里抢回来
// 交给播放 / 暂停（src/pages/index.tsx 的 handleSpaceKeyIntercept）。
//
// 怎么抢：mygo 里按钮抢空格看的是 claimedBy(key, false)，它只算**元素级**的
// 登录（窗口级不算）；而按键最终交给谁由 routeKeys 顺着焦点链找最内层的注册，
// 找不到元素级才退回窗口级。所以在根元素上也注册一份空格：聚焦的按钮就抢不
// 到它了，键沿焦点链上浮到根元素执行；窗口级那份保留给「什么都没聚焦」的常态
// （此时焦点链是空的，根元素注册根本不会被找到）。
//
// 文本框不受影响：编辑器在按键路由之前就吃掉了可打印字符（input.go 的
// editor.wants 分支直接 return），所以在搜索框里按空格仍然只是打一个空格。
func bindSpace(root ui.Element, fn func()) {
	c := ui.Current()
	// TODO(mygo 1.0): c.OnShortcut is gone: ui.Shortcut(mods, key, fn), for as long as the component is shown; for the keys while the focus is inside an element, el.OnShortcut(mods, key, fn)
	c.OnShortcut(0, ui.KeySpace, fn)
	root.OnShortcut(0, ui.KeySpace, fn)
}

// nudgeVolume 调整音量，步进与原版一致（5%）。
func (a *App) nudgeVolume(delta float64) {
	v := a.Volume + delta
	if v < 0 {
		v = 0
	}
	if v > 1 {
		v = 1
	}
	// 先写共享设置（引擎由监听落到），再走 Act 兜底（测试里只接了 Act 的
	// 桩也能拿到新值）。反过来先写 a.Volume 再调 SetVolume 会因「值没变」
	// 早退，引擎收不到。
	a.PlayerSettings.SetVolume(v)
	if a.Act.SetVolume != nil {
		a.Act.SetVolume(v)
	}
}
