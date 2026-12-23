package view

import (
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// TestOwnerGlassFadesInRetainedIsland 钉住保留式主窗下 UP 主头像玻璃罩的
// 悬停淡出。原先 ownerGlassOverlay 在构建体里读 hovered.Get()（未订阅），
// 而信息岛在悬停时不重建 —— 保留式岛里悬停永远改不到动画目标。现在初始
// 目标读 Peek、悬停翻转由 Watch 更新持久动画目标（只重绘，不重建信息岛）。
func TestOwnerGlassFadesInRetainedIsland(t *testing.T) {
	a := NewApp(func() {})
	a.Win = &mygo.Window{}
	a.Theme = ThemeFor(PeriodAt(12))
	a.Info = &Info{Bvid: "BV1owner", OwnerMid: 1, OwnerName: "示例 UP", OwnerFace: ""}
	a.Images = solidImageStore{bmp: solidBitmap(style.RGB(24, 32, 44))}
	tt := ui.NewTester(func() { a.Shell() }, 1000, 700)
	settleTester(tt)
	base := a.shellTestIslandBuilds(islandHomeInfo)
	name, ok := tt.Find("示例 UP")
	if !ok {
		t.Fatal("找不到 UP 主名字")
	}
	tt.MoveTo(ui.Point{X: name.X + name.W/2, Y: name.Y + name.H/2})
	tt.Advance(250 * time.Millisecond)
	if got := a.shellTestIslandBuilds(islandHomeInfo); got != base {
		t.Fatalf("悬停 UP 主重建了信息岛：%d -> %d", base, got)
	}
	a.bridgeMu.Lock()
	var target float32
	found := false
	for k, v := range a.elPoses {
		if k.base == "owner-glass-fade" {
			target, found = v.Target(), true
		}
	}
	a.bridgeMu.Unlock()
	if !found {
		t.Fatal("没有 owner-glass-fade 动画通道")
	}
	if target > 0.75 || target < 0.65 {
		t.Fatalf("悬停后玻璃罩目标不透明度 = %v，应为 0.7", target)
	}
	tt.MoveTo(ui.Point{X: 800, Y: 500})
	tt.Advance(250 * time.Millisecond)
	a.bridgeMu.Lock()
	for k, v := range a.elPoses {
		if k.base == "owner-glass-fade" {
			target = v.Target()
		}
	}
	a.bridgeMu.Unlock()
	if target < 0.99 {
		t.Fatalf("移开后玻璃罩目标不透明度 = %v，应为 1", target)
	}
}
