package main

import (
	"testing"

	"github.com/egoist/mygo"
	"github.com/vst93/bili-fm/app/internal/view"
)

// TestBackgroundKeepRunningLifetime 钉住后台播放 KeepRunning 的生命周期：
// 无窗口（测试头）不触发平台 API；重复申请/释放安全；再申请会重新获取。
func TestBackgroundKeepRunningLifetime(t *testing.T) {
	old := powerKeepRunning
	defer func() { powerKeepRunning = old }()
	var gets, releases int
	powerKeepRunning = func(reason string) func() {
		gets++
		if reason == "" {
			t.Error("KeepRunning 的 reason 不应为空")
		}
		return func() { releases++ }
	}

	headless := &controller{app: &view.App{}}
	headless.setBackgroundRun(true)
	if gets != 0 || headless.bgRun != nil {
		t.Fatalf("无窗口时不应申请 KeepRunning：gets=%d", gets)
	}
	c := &controller{app: &view.App{Win: &mygo.Window{}}}
	c.setBackgroundRun(true)
	c.setBackgroundRun(true)
	if gets != 1 || releases != 0 {
		t.Fatalf("首次申请后 gets=%d releases=%d，想 1/0", gets, releases)
	}
	c.setBackgroundRun(false)
	c.setBackgroundRun(false)
	if releases != 1 || c.bgRun != nil {
		t.Fatalf("释放后 releases=%d bgRun 非空=%v，想 1/false", releases, c.bgRun != nil)
	}
	c.setBackgroundRun(true)
	if gets != 2 {
		t.Fatalf("再次进入后台应重新申请：gets=%d，想 2", gets)
	}
	c.setBackgroundRun(false)
}
