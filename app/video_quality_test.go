package main

import (
	"testing"

	"github.com/vst93/bili-fm/app/internal/bilibili"
	"github.com/vst93/bili-fm/app/internal/view"
)

func TestToQualityOptions(t *testing.T) {
	if got := toQualityOptions(nil); got != nil {
		t.Errorf("空列表应返回 nil，得到 %v", got)
	}
	got := toQualityOptions([]bilibili.VideoQuality{
		{QN: 80, Label: "1080P"},
		{QN: 16, Label: "360P"},
	})
	want := []view.QualityOption{{QN: 80, Label: "1080P"}, {QN: 16, Label: "360P"}}
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("转换结果 = %+v，想要 %+v", got, want)
	}
}

func TestVideoTrackSnapshotRememberAndClear(t *testing.T) {
	c := &controller{}
	s := videoTrackSnapshot{aid: 1, cid: 2, quality: 80, combined: "http://local/combined.mp4"}
	c.rememberVideoTracks(s)
	got := c.videoTracksSnapshot()
	if got.aid != s.aid || got.cid != s.cid || got.quality != s.quality || got.combined != s.combined {
		t.Fatalf("快照读回不对：%+v", got)
	}
	gen := c.videoQualityGen.Load()
	c.clearVideoTracks()
	if c.videoQualityGen.Load() != gen+1 {
		t.Error("清缓存时应作废在途的清晰度切换（代号 +1）")
	}
	if got := c.videoTracksSnapshot(); got.cid != 0 || got.aid != 0 {
		t.Errorf("清掉后快照应为空：%+v", got)
	}
}
