package bilibili

import "testing"

// TestPickDashVideoTrackForQN 钉住按清晰度挑轨：精确匹配优先；拿不到就退到
// 不高于请求的最高档（B 站无权限时只会降档下发）；请求档位低于全部可用档
// 时取最低可用档；非 AVC / 缺索引的轨道一律不选。
func TestPickDashVideoTrackForQN(t *testing.T) {
	list := []DashTrack{
		track(16, 7, "avc1.640033", 202553, 640, 360, "u", "0-1", "2-3"),
		track(32, 7, "avc1.640033", 289636, 852, 480, "u", "0-1", "2-3"),
		track(80, 7, "avc1.640033", 2319850, 1920, 1080, "u", "0-1", "2-3"),
		track(80, 12, "hvc1.1.6.L150.90", 1800000, 1920, 1080, "u", "0-1", "2-3"),
		track(64, 7, "avc1.640033", 1136346, 1280, 720, "u", "", ""), // 缺索引，不可用
	}
	cases := []struct {
		wantQN  int
		wantID  int
		wantCid int
	}{
		{0, 16, 7},   // 旧默认：360P 优先
		{16, 16, 7},  // 精确匹配
		{80, 80, 7},  // 精确匹配（且只认 AVC）
		{64, 32, 7},  // 720P 修理不可用 → 退到 480P（不高于它）
		{120, 80, 7}, // 4K 没有 → 退到最高可用 1080P
		{8, 16, 7},   // 比全部档位都低 → 取最低可用档
	}
	for _, c := range cases {
		got := PickDashVideoTrack(list, c.wantQN)
		if got.ID != c.wantID || got.CodecID != c.wantCid {
			t.Errorf("wantQN=%d：挑到 id=%d codecid=%d，想要 id=%d codecid=%d",
				c.wantQN, got.ID, got.CodecID, c.wantID, c.wantCid)
		}
	}
}

// TestVideoQualitiesOnlyActualAVCTracks 钉住可选档位只从实际返回的 AVC 轨推：
// 去重、忽略 HEVC/AV1、忽略缺索引的轨道、按清晰度从高到低排，并给出短标签。
// 这样未登录 / 非大会员看不到自己播不了的档位。
func TestVideoQualitiesOnlyActualAVCTracks(t *testing.T) {
	list := []DashTrack{
		track(16, 7, "avc1.640033", 202553, 640, 360, "u", "0-1", "2-3"),
		track(32, 7, "avc1.640033", 289636, 852, 480, "u", "0-1", "2-3"),
		track(32, 12, "hvc1.1.6.L120.90", 213893, 852, 480, "u", "0-1", "2-3"),
		track(64, 12, "hvc1.1.6.L120.90", 150160, 1280, 720, "u", "0-1", "2-3"), // 只有 HEVC
		track(80, 7, "avc1.640033", 2319850, 1920, 1080, "u", "", ""),           // 缺索引
		track(112, 7, "avc1.640033", 3000000, 1920, 1080, "u", "0-1", "2-3"),
		track(120, 7, "avc1.640033", 8000000, 3840, 2160, "u", "0-1", "2-3"),
		track(999, 7, "avc1.640033", 1000, 1000, 600, "u", "0-1", "2-3"), // 未知 qn
	}
	got := videoQualities(list)
	want := []VideoQuality{
		{QN: 120, Label: "4K"},
		{QN: 112, Label: "1080P+"},
		{QN: 32, Label: "480P"},
		{QN: 16, Label: "360P"},
		{QN: 999, Label: "600P"},
	}
	if len(got) != len(want) {
		t.Fatalf("档位数 = %d，想要 %d：%+v", len(got), len(want), got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("第 %d 档 = %+v，想要 %+v", i, got[i], want[i])
		}
	}
	if len(videoQualities(nil)) != 0 {
		t.Error("空输入应返回空列表")
	}
}
