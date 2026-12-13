package view

import "github.com/egoist/mygo/ui"

// perFrameTester 用 0.11 的每帧重建语义驱动一个无头测试视图：1.0 的 Tester
// 只在挂载时跑一次视图，而本仓库的视图测试都按「每帧重跑」写（0.11 行为）。
func perFrameTester(fn func(), w, h float32) *ui.Tester {
	return ui.NewTester(func() { PerFrameBody(fn) }, w, h)
}

func perFrameTesterWith(fn func(), w, h float32, o ui.TesterOptions) *ui.Tester {
	return perFrameTesterWith(func() { PerFrameBody(fn) }, w, h, o)
}
