package view

import (
	"fmt"
	"testing"

	"github.com/egoist/mygo/ui"
)

// 抽屉列表的滚轮**双向**滚动（用户 2026-12 报「各个抽屉列表只能往下滚无法往上滚」）。
//
// 视图每帧重建，1.0 的滚轮滑行（ui/wheel.go 的 wheelGlide）按**元素 Key**
// 找回这一帧新建的容器；没有 Key 时它只能按指针位置找，而重建那一帧的容器
// 还没布局，指针下面是窗口自己的树（不滚动），滑行就此中断 —— 表现是往下滚
// 一档就停，往上滚完全不动。这里把「往下滚得动、再往上滚也回得去」钉成断言。
//
// 鼠标滚轮（precise=false，走滑行动画）与触摸板（precise=true，逐帧直接滚）
// 两条路都要能上滚：它们分别由「Key 找容器」与「setRowPlace 不夹掉负偏移」
// 两条框架行为保证（见 app/MYGO_PATCHES.md）。
func TestDrawerGridScrollsBothWays(t *testing.T) {
	for _, precise := range []bool{false, true} {
		name := "滚轮"
		if precise {
			name = "触摸板"
		}
		t.Run(name, func(t *testing.T) {
			a := NewApp(func() {})
			a.Theme = ThemeFor(PeriodAt(12))
			l := a.ListFor("feed")
			for i := 0; i < 60; i++ {
				l.Cards = append(l.Cards, Card{
					Bvid:  fmt.Sprintf("BV%02d", i),
					Title: fmt.Sprintf("卡片%02d", i),
					Up:    "UP",
				})
			}
			a.Drawer = "feed"
			tt := settleTester(ui.NewTester(func() { a.Shell() }, 800, 600))
			p := ui.Point{X: 400, Y: 300}
			sc := l.GridScroll
			notch := func(dy float32) float32 {
				tt.Wheel(p, 0, dy, precise, 0)
				return sc.Y()
			}
			for i := 0; i < 4; i++ {
				notch(100)
			}
			down := sc.Y()
			if down < 200 {
				t.Fatalf("往下滚不动：滚了 4 档只到 %v", down)
			}
			for i := 0; i < 2; i++ {
				notch(-100)
			}
			if up := sc.Y(); up >= down {
				t.Errorf("往上滚不动：往下滚到 %v，往回滚两档仍在 %v", down, up)
			}
		})
	}
}

// 每个抽屉的滚动容器都要有**稳定 Key**：没有 Key，滚轮滑行在视图重建后找不到
// 容器（见上一条）。这里按抽屉逐个开一遍，钉住每一处 TrackScroll 都带了 Key。
func TestDrawerScrollContainersAreKeyed(t *testing.T) {
	// 全部卡片网格抽屉（feed / 热门 / 收藏 / 历史 / 搜索 / UP 合集）。
	// 选集 / 播放列表 / 弹幕各自的列表需要真实数据才滚得动（分 P、播放队列、
	// 弹幕分组），这里只覆盖卡片网格这一族。
	drawers := []string{"feed", "popular", "favorite", "history", DrawerSearch}
	for _, d := range drawers {
		a := NewApp(func() {})
		a.Theme = ThemeFor(PeriodAt(12))
		a.Drawer = d
		if d == DrawerDanmaku {
			a.DanmakuTab = TabReply
			a.Comments = []Comment{{User: "甲", Content: "评论", SendTime: 1}}
		}
		l := a.ListFor(d)
		for i := 0; i < 40; i++ {
			l.Cards = append(l.Cards, Card{Bvid: fmt.Sprintf("BV%02d", i), Title: fmt.Sprintf("卡%02d", i), Up: "UP"})
		}
		tt := settleTester(ui.NewTester(func() { a.Shell() }, 800, 600))
		p := ui.Point{X: 400, Y: 300}
		sc := scrollStateFor(a, d)
		if sc == nil {
			t.Fatalf("%s：没有滚动状态", d)
		}
		for i := 0; i < 4; i++ {
			tt.Wheel(p, 0, 100, false, 0)
		}
		down := sc.Y()
		if down <= 0 {
			t.Errorf("%s：滚轮往下滚不动（Y=%v）", d, down)
			continue
		}
		for i := 0; i < 2; i++ {
			tt.Wheel(p, 0, -100, false, 0)
		}
		if up := sc.Y(); up >= down {
			t.Errorf("%s：滚轮往上滚不动（往下 %v，往回仍在 %v）", d, down, up)
		}
	}
}

// scrollStateFor 返回一个抽屉主滚动容器的状态（卡片网格 / 普通滚动各一处）。
func scrollStateFor(a *App, drawer string) *ui.ScrollState {
	l := a.ListFor(drawer)
	if l == nil {
		return nil
	}
	if drawer == DrawerDanmaku {
		return a.repliesScroll
	}
	if a.usesCardGrid() && drawer != DrawerParts && drawer != DrawerPlaylist {
		return l.GridScroll
	}
	return l.Scroll
}
