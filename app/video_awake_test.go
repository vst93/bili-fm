package main

import (
	"testing"

	"github.com/egoist/mygo"
	"github.com/vst93/bili-fm/app/internal/view"
)

// TestVideoKeepAwakeLifetime 钉住视频窗播放期间的 KeepAwake：开窗取一次、
// 释放后再开再取，暂停态不叠加，无窗口头测静默跳过。
func TestVideoKeepAwakeLifetime(t *testing.T) {
	old := powerKeepAwake
	defer func() { powerKeepAwake = old }()
	var gets, releases int
	powerKeepAwake = func(reason string, display bool) func() {
		gets++
		if reason == "" || !display {
			t.Errorf("KeepAwake(%q, %v)，想 reason 非空且 display=true", reason, display)
		}
		return func() { releases++ }
	}

	// 无真实窗口（Win==nil）时不能碰平台 API。
	headless := &controller{app: &view.App{}}
	headless.setVideoAwake(true)
	if gets != 0 || headless.videoAwake != nil {
		t.Fatalf("无窗口时不应申请 KeepAwake：gets=%d", gets)
	}

	c := &controller{app: &view.App{Win: &mygo.Window{}}}
	c.setVideoAwake(true)
	c.setVideoAwake(true) // 重入不重复申请
	if gets != 1 || releases != 0 {
		t.Fatalf("首次申请后 gets=%d releases=%d，想 1/0", gets, releases)
	}
	c.setVideoAwake(false)
	c.setVideoAwake(false) // 重复释放安全
	if releases != 1 || c.videoAwake != nil {
		t.Fatalf("释放后 releases=%d videoAwake 非空=%v，想 1/false", releases, c.videoAwake != nil)
	}
	c.setVideoAwake(true)
	if gets != 2 {
		t.Fatalf("再次开视频应重新申请：gets=%d，想 2", gets)
	}
	c.setVideoAwake(false)
	if releases != 2 {
		t.Fatalf("最终应释放：releases=%d，想 2", releases)
	}
}
