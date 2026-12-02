package main

import (
	"embed"
	"log"
	"runtime"

	"github.com/egoist/mygo"
)

// 从原任务栏字形生成的深浅色 PNG，由 mygo 按窗口 DPI 缩放。
//
//go:embed assets/taskbar/*.png
var taskbarIcons embed.FS

type taskbarState struct {
	win                        *mygo.Window
	playing, canNavigate, dark bool
}

// syncTaskbar 在主线程注册或更新按钮。mygo 会在 Explorer 创建或重建
// 任务栏预览时重新提交已注册的按钮，隐藏期间也可以更新播放状态。
func (c *controller) syncTaskbar() {
	if runtime.GOOS != "windows" || c.app == nil || c.app.Win == nil {
		return
	}
	state := taskbarState{win: c.app.Win, playing: c.app.Playing, canNavigate: c.app.CanNavigate(), dark: mygo.Theme.IsDark()}
	if state == c.taskbar {
		return
	}
	buttons, err := state.buttons(c.step, c.togglePlay)
	if err == nil {
		err = state.win.SetThumbBar(buttons)
	}
	if err != nil {
		log.Printf("更新任务栏播放按钮失败: %v", err)
		return
	}
	c.taskbar = state
}

func (s taskbarState) buttons(step func(int), toggle func()) ([]mygo.ThumbButton, error) {
	middleIcon, middleTip := "play", "播放"
	if s.playing {
		middleIcon, middleTip = "pause", "暂停"
	}
	buttons := []mygo.ThumbButton{
		{ToolTip: "上一首", Disabled: !s.canNavigate, Click: func(*mygo.ThumbButton, *mygo.Window) { step(-1) }},
		{ToolTip: middleTip, Click: func(*mygo.ThumbButton, *mygo.Window) { toggle() }},
		{ToolTip: "下一首", Disabled: !s.canNavigate, Click: func(*mygo.ThumbButton, *mygo.Window) { step(1) }},
	}
	theme := "light"
	if s.dark {
		theme = "dark"
	}
	for i, glyph := range []string{"prev", middleIcon, "next"} {
		icon, err := taskbarIcons.ReadFile("assets/taskbar/" + glyph + "-" + theme + ".png")
		if err != nil {
			return nil, err
		}
		buttons[i].Icon = icon
	}
	return buttons, nil
}
