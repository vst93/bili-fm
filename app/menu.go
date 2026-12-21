package main

import (
	"runtime"

	"github.com/egoist/mygo"
)

// setupAppMenu 装 macOS 顶端的**原生菜单栏**，对齐 Tauri 原版
// （main:src-tauri/src/lib.rs 的 setup_native_menu）。
//
// 原版在 macOS 上装两个子菜单：
//
//	编辑  剪切 / 复制 / 粘贴 / 全选（Tauri 的四个 PredefinedMenuItem）
//	设置  关于应用 / 快捷键 / 检查更新 / 退出应用（Cmd+Q，四项紧排、无分隔线）
//
// 其中「关于应用 / 快捷键 / 检查更新」点击后通知前端弹对应对话框，「退出应用」
// 走 Cmd+Q。Tauri 在 macOS 上会再补一个标准的应用菜单（App 名 / 隐藏 / 退出），
// 这里用 mygo 的 RoleAppMenu 同款。
//
// 不装的话，mygo 在 darwin 上会装它自带的默认菜单（App / File / Edit / View /
// Window，全是英文），和原版对不上 —— 这正是用户报的「菜单栏不一样」。
//
// 非 macOS 不装：原版那里就是 no-op，菜单由窗口内自绘的标题栏「设置」下拉承担；
// mygo 在非 darwin 的默认菜单本来就是 nil，什么都不做即可。
func (c *controller) setupAppMenu() {
	items := appMenuTemplate(runtime.GOOS, c)
	if items == nil {
		return
	}
	mygo.App.SetMenu(mygo.NewMenu(items))
}

// appMenuTemplate 返回原生应用菜单的模板；非 macOS 返回 nil（不装）。
//
// 拆成纯函数便于跨平台断言结构（菜单内容不依赖运行时窗口，Click 也只在
// 真正点击时才用到 c）。
func appMenuTemplate(goos string, c *controller) []*mygo.MenuItem {
	if goos != "darwin" {
		return nil
	}
	return []*mygo.MenuItem{
		// 标准应用菜单（About / 服务 / 隐藏 / 退出），与 macOS 惯例一致，
		// 也是 Tauri 在 macOS 上自动补的那一块。
		{Role: mygo.RoleAppMenu},
		{Label: "编辑", Submenu: []*mygo.MenuItem{
			// 角色给出的是原生剪切/复制/粘贴/全选动作；标题按 macOS 中文
			// 菜单的惯用译法写（AppKit 会把原版的 PredefinedMenuItem 本地
			// 化成这几个词，mygo 的角色标题固定英文，这里显式对齐）。
			{Label: "剪切", Role: mygo.RoleCut},
			{Label: "拷贝", Role: mygo.RoleCopy},
			{Label: "粘贴", Role: mygo.RolePaste},
			{Label: "全选", Role: mygo.RoleSelectAll},
		}},
		// 原版的「设置」子菜单：四个动作条目 + Cmd+Q 退出。macOS 没有
		// 窗口内自绘设置下拉，所以主窗自己的偏好（桌面字幕 / 穿透 / 原生
		// 视频播放 / 热力 / 顺着听 / 隐身）必须在这里以原生复选框出现；
		// Windows / Linux 由 settingsmenu.go 的手绘菜单承担。
		//
		// 「原生视频播放」与主窗设置下拉同源：回退到 WebView 后视频窗没有
		// 齿轮面板，菜单栏是切回原生播放的兜底入口（用户 2026-12 报 macOS
		// 原生菜单漏了这颗开关）。弹幕 5 项仍然只在视频窗齿轮面板里。
		{Label: "设置", Submenu: []*mygo.MenuItem{
			{Label: "关于应用", Click: func(*mygo.MenuItem, *mygo.Window) { c.menuAbout() }},
			{Label: "快捷键", Click: func(*mygo.MenuItem, *mygo.Window) { c.menuShortcuts() }},
			{Label: "检查更新", Click: func(*mygo.MenuItem, *mygo.Window) { c.menuCheckUpdate() }},
			mygo.Separator(),
			c.menuCheckbox("桌面字幕", c.app != nil && c.app.LyricsEnabled, c.menuToggleLyrics),
			// 鼠标穿透：桌面字幕窗挡住下面窗口的鼠标手势时用得上。入口
			// 必须在主窗 —— 穿透后字幕窗自己的设置键之外都不响应。
			// 三平台统一走 mygo 的 Window.SetInputRegion（见
			// lyrics_clickthrough.go 的 lyricsApplyClickThrough）。
			c.menuCheckbox("字幕鼠标穿透", c.app != nil && c.app.LyricsClickThrough, c.menuToggleLyricsClickThrough),
			c.menuCheckbox("弹幕热力", c.app != nil && c.app.HeatOn, c.menuToggleHeat),
			c.menuCheckbox("原生视频播放", c.app != nil && c.app.NativeVideo, c.menuToggleNativeVideo),
			c.menuCheckbox("顺着听", c.app != nil && c.app.RadioOn, c.menuToggleRadio),
			c.menuCheckbox("低内存模式", c.app != nil && c.app.LowMemory, c.menuToggleLowMemory),
			mygo.Separator(),
			// 隐身入口上移（见 app/internal/view/settingsmenu.go）：它影响所有
			// 列表的云端进度同步，藏在历史抽屉里太深；历史抽屉原开关保留。
			{Label: "隐身模式", Type: mygo.MenuItemCheckbox, Checked: c.app != nil && c.app.Incognito,
				Click: func(it *mygo.MenuItem, _ *mygo.Window) { c.menuToggleIncognito(it) }},
			mygo.Separator(),
			{Label: "退出应用", Accelerator: "CmdOrCtrl+Q",
				Click: func(*mygo.MenuItem, *mygo.Window) { c.quit() }},
		}},
	}
}

// menuCheckbox 建一个原生复选框并记下指针，供其它入口切换后同步勾选态。
func (c *controller) menuCheckbox(label string, checked bool, click func(*mygo.MenuItem)) *mygo.MenuItem {
	it := &mygo.MenuItem{
		Label: label, Type: mygo.MenuItemCheckbox, Checked: checked,
		Click: func(mi *mygo.MenuItem, _ *mygo.Window) { click(mi) },
	}
	switch label {
	case "桌面字幕":
		c.menuLyrics = it
	case "字幕鼠标穿透":
		c.menuLyricsClickThrough = it
	case "弹幕热力":
		c.menuHeat = it
	case "顺着听":
		c.menuRadio = it
	case "原生视频播放":
		c.menuNativeVideo = it
	case "低内存模式":
		c.menuLowMemory = it
	}
	return it
}

// syncMenuToggles 把 App 的真实状态同步回 macOS 原生菜单。菜单勾选是
// 原生控件，不会自己知道用户在抽屉/标题栏里改了什么。
func (c *controller) syncMenuToggles() {
	if c.app == nil {
		return
	}
	if c.menuLyrics != nil {
		c.menuLyrics.SetChecked(c.app.LyricsEnabled)
	}
	if c.menuLyricsClickThrough != nil {
		c.menuLyricsClickThrough.SetChecked(c.app.LyricsClickThrough)
	}
	if c.menuHeat != nil {
		c.menuHeat.SetChecked(c.app.HeatOn)
	}
	if c.menuRadio != nil {
		c.menuRadio.SetChecked(c.app.RadioOn)
	}
	if c.menuNativeVideo != nil {
		c.menuNativeVideo.SetChecked(c.app.NativeVideo)
	}
	if c.menuLowMemory != nil {
		c.menuLowMemory.SetChecked(c.app.LowMemory)
	}
}

// menuToggleLyrics / menuToggleLyricsClickThrough / menuToggleHeat /
// menuToggleRadio 是 macOS 原生菜单复选框的点击回调。框架在调用 Click 前已
// 翻转 Checked，所以以 want 为准；动作失败（例如没播放时开电台）再把勾选态
// 拉回真实状态。
func (c *controller) menuToggleLyrics(it *mygo.MenuItem) {
	if c.app == nil || it == nil {
		return
	}
	want := it.IsChecked()
	if c.app.LyricsEnabled != want {
		c.toggleDesktopLyrics()
	}
	it.SetChecked(c.app.LyricsEnabled)
}

func (c *controller) menuToggleLyricsClickThrough(it *mygo.MenuItem) {
	if c.app == nil || it == nil {
		return
	}
	want := it.IsChecked()
	if c.app.LyricsClickThrough != want {
		c.toggleLyricsClickThrough()
	}
	it.SetChecked(c.app.LyricsClickThrough)
}

func (c *controller) menuToggleHeat(it *mygo.MenuItem) {
	if c.app == nil || it == nil {
		return
	}
	c.setHeatOn(it.IsChecked())
	it.SetChecked(c.app.HeatOn)
}

func (c *controller) menuToggleRadio(it *mygo.MenuItem) {
	if c.app == nil || it == nil {
		return
	}
	want := it.IsChecked()
	if c.app.RadioOn != want {
		c.toggleRadio()
	}
	it.SetChecked(c.app.RadioOn)
}

// menuToggleNativeVideo 是 macOS 原生菜单里「原生视频播放」复选框的回调：
// 与主窗设置下拉走同一个 setNativeVideo（落盘 nativeVideoPlayer + Manager
// 立即生效）。
func (c *controller) menuToggleNativeVideo(it *mygo.MenuItem) {
	if c.app == nil || it == nil {
		return
	}
	want := it.IsChecked()
	if c.app.NativeVideo != want {
		c.setNativeVideo(want)
	}
	it.SetChecked(c.app.NativeVideo)
}

// menuToggleLowMemory 是 macOS 原生菜单里「低内存模式」复选框的回调：
// 与设置菜单走同一个 setLowMemory（落盘 lowMemoryMode，重启后生效）。
func (c *controller) menuToggleLowMemory(it *mygo.MenuItem) {
	if c.app == nil {
		return
	}
	want := it != nil && it.IsChecked()
	if c.app.LowMemory != want {
		c.setLowMemory(want)
	}
	if it != nil {
		it.SetChecked(c.app.LowMemory)
	}
}

// menuToggleIncognito 是 macOS 原生菜单里「隐身模式」复选框的点击回调。
// 复选框的 Checked 由框架在调 Click 前自动翻转，所以这里只需校验并落盘。
func (c *controller) menuToggleIncognito(it *mygo.MenuItem) {
	if c.app == nil {
		return
	}
	c.app.Incognito = it != nil && it.IsChecked()
	_ = c.kv.SetString("incognito", map[bool]string{true: "true", false: "false"}[c.app.Incognito])
	c.app.Update(func() {})
}

// 下面三个小包装把原生菜单动作接到 App 的 Actions 上（与窗口内「设置」下拉
// chooseSettingsItem 走的是同一组入口，保证两条路径行为一致）。
func (c *controller) menuAbout() {
	if c.app != nil && c.app.Act.ShowAbout != nil {
		c.app.Act.ShowAbout()
	}
}

func (c *controller) menuShortcuts() {
	if c.app != nil && c.app.Act.ShowShortcuts != nil {
		c.app.Act.ShowShortcuts()
	}
}

func (c *controller) menuCheckUpdate() {
	if c.app != nil && c.app.Act.CheckUpdate != nil {
		c.app.Act.CheckUpdate()
	}
}
