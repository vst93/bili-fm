package main

import (
	"bytes"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/vst93/bili-fm/app/internal/media"
	"github.com/vst93/bili-fm/app/internal/view"
)

func TestIsRecoverableAudioError(t *testing.T) {
	if isRecoverableAudioError(nil) {
		t.Error("nil 不应触发恢复")
	}
	if isRecoverableAudioError(media.WrapKind(media.KindDecode, errors.New("decode"))) {
		t.Error("解码错误换地址救不了，不该触发恢复")
	}
	if isRecoverableAudioError(media.WrapKind(media.KindUnsupported, errors.New("format"))) {
		t.Error("格式错误不该触发恢复")
	}
	if !isRecoverableAudioError(media.WrapKind(media.KindNetwork, errors.New("media: 取块失败，上游返回 403"))) {
		t.Error("网络 / 地址过期错误应触发恢复")
	}
}

func TestWaitAudioRecoveryAbortsOnStale(t *testing.T) {
	start := time.Now()
	if waitAudioRecovery(time.Second, func() bool { return true }) {
		t.Fatal("stale 时等待应立即返回 false")
	}
	if elapsed := time.Since(start); elapsed > 100*time.Millisecond {
		t.Errorf("stale 后仍等了 %v（应立即退出）", elapsed)
	}
	if waitAudioRecovery(0, func() bool { return false }) != true {
		t.Error("0 延迟且不 stale 应返回 true")
	}
	if waitAudioRecovery(10*time.Millisecond, func() bool { return false }) != true {
		t.Error("正常等待结束应返回 true")
	}
}

func TestCancelAudioRecoveryInvalidatesGeneration(t *testing.T) {
	c := &controller{}
	before := c.audioRecoverGen.Load()
	c.cancelAudioRecovery()
	if got := c.audioRecoverGen.Load(); got <= before {
		t.Fatalf("cancelAudioRecovery 没推进代号：%d → %d", before, got)
	}
}

func TestAudioRecoveryPositionFallsBackToAppPos(t *testing.T) {
	a := view.NewApp(func() {})
	a.Pos = 12.5
	c := &controller{app: a}
	if got := c.audioRecoveryPosition(); got != 12.5 {
		t.Fatalf("无引擎位置时应退回 App.Pos，得到 %v", got)
	}
}

// TestPlaybackRecoveryWiring 反证接线：长时间暂停后 URL 过期要同时有两层
// 兜底——媒体层原地刷新，以及控制器在流水线终止后按原位置重取地址续播。
func TestPlaybackRecoveryWiring(t *testing.T) {
	mainSrc, err := os.ReadFile("main.go")
	if err != nil {
		t.Fatal(err)
	}
	recSrc, err := os.ReadFile("playback_recovery.go")
	if err != nil {
		t.Fatal(err)
	}
	mainS, recS := string(mainSrc), string(recSrc)
	for _, needle := range []string{
		"c.mp.OnError(func(err error) {",
		"c.handleAudioPlaybackError(err)",
		"c.mp.PlayWithRefresh(url, audioHeaders, refresh)",
		"if err := c.mp.Err(); err != nil {",
		"c.cancelAudioRecovery()",
	} {
		if !strings.Contains(mainS, needle) {
			t.Errorf("main.go 缺少恢复接线 %q", needle)
		}
	}
	for _, needle := range []string{
		"func (c *controller) handleAudioPlaybackError(err error)",
		"func (c *controller) startAudioRecovery(",
		"func (c *controller) recoverAudioLoop(",
		"startAudioSource(aid, cid,",
		"c.mp.PlayWithRefresh(url, audioHeaders, refresh)",
		"c.mp.Seek(pos)",
		"audioRecoveryDelays",
	} {
		if !strings.Contains(recS, needle) {
			t.Errorf("playback_recovery.go 缺少恢复逻辑 %q", needle)
		}
	}
	if !bytes.Contains(mainSrc, []byte("c.cancelAudioRecovery()")) {
		t.Error("main.go 未接入取消自动重连")
	}
	// 打开视频窗前必须作废音频重连（避免重连后的音频在视频窗里出声）。
	openVideo := sourceBlock(t, mainSrc, "func (c *controller) openVideo() {")
	if !strings.Contains(openVideo, "c.cancelAudioRecovery()") {
		t.Error("openVideo 没有取消在途音频自动重连")
	}
	startCurrent := sourceBlock(t, mainSrc, "func (c *controller) startCurrent() {")
	if !strings.Contains(startCurrent, "c.cancelAudioRecovery()") {
		t.Error("startCurrent 没有取消旧曲目的自动重连")
	}
}
