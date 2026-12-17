//go:build perfmeasure

package view

import (
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// 播放进度心跳的分配 / 耗时基线：
//
//	go test -tags perfmeasure -run '^$' -bench 'Benchmark(ProgressHeartbeat|FullRebuildFrame)$' -benchtime=20x ./internal/view
//
// 心跳走 ProgressTick（只重绘时间文本与进度条），FullRebuildFrame 是对照组
// （旧的 Win.Update → 整窗重建 + 布局 + 绘制）。实测心跳 ~129µs / 1.1KB / 32
// allocs，整窗重建 ~2.0ms / 1.0MB / 2103 allocs。
func progressProbeApp(b *testing.B) (*App, *ui.Tester) {
	b.Helper()
	owner := NewApp(func() {})
	owner.Win = &mygo.Window{}
	owner.Info = &Info{Bvid: "BV1", Title: "标题", Desc: "简介", OwnerName: "UP主"}
	owner.CoverMode = "disc"
	owner.Pos, owner.Dur, owner.Playing = 10, 300, true
	owner.Track = &Track{Title: "曲目", Up: "UP主", Duration: 300}
	tt := ui.NewTester(func() {
		PerFrameBodyOwner(owner, func() { owner.shellBody() })
	}, 900, 640)
	for i := 0; i < 10; i++ {
		tt.Advance(16 * time.Millisecond)
	}
	return owner, tt
}

// 一次 500ms 进度心跳的代价（ProgressTick → 只重绘时间文本与进度条）。
func BenchmarkProgressHeartbeat(b *testing.B) {
	owner, tt := progressProbeApp(b)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		owner.ProgressTick(func() { owner.Pos += 0.5 })
		tt.Advance(16 * time.Millisecond)
	}
}

// 对照：一次整窗重建（旧行为：Win.Update → 重建 + 布局 + 绘制）。
func BenchmarkFullRebuildFrame(b *testing.B) {
	owner, tt := progressProbeApp(b)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		owner.Pos += 0.5
		owner.contexts[0].Post(func() {})
		tt.Advance(16 * time.Millisecond)
	}
}
