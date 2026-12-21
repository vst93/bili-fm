package view

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestVideoSettingsQualityChoices 钉住设置面板里的清晰度档位：列出主窗下发的
// 可选档位、选中态跟着 Quality、点击回传 OnQualityPick 且不乐观改选中态
// （换源可能失败 / 账号权限可能降档，实际档位由主窗回写）。
func TestVideoSettingsQualityChoices(t *testing.T) {
	ch, _, tt := videoSettingsProbe(t, 700, 900)
	ch.Qualities = []QualityOption{
		{QN: 1080, Label: "1080P"},
		{QN: 80, Label: "1080P"},
		{QN: 64, Label: "720P"},
		{QN: 32, Label: "480P"},
		{QN: 16, Label: "360P"},
	}
	ch.Qualities[0].QN = 120
	ch.Qualities[0].Label = "4K"
	ch.Quality = 16
	var picks []int
	ch.OnQualityPick = func(qn int) { picks = append(picks, qn) }
	tt.Frame()

	openVideoSettings(t, tt)
	for _, label := range []string{
		"视频设置：清晰度 4K",
		"视频设置：清晰度 1080P",
		"视频设置：清晰度 720P",
		"视频设置：清晰度 480P",
		"视频设置：清晰度 360P",
	} {
		if _, ok := tt.Find(label); !ok {
			t.Fatalf("面板里找不到 %q：%v", label, tt.Texts())
		}
	}
	if !tt.HasText("账号权限") {
		t.Error("缺少账号权限说明（B 站按账号权限下发清晰度）")
	}
	if info, ok := tt.AccessByRole(ui.RoleToggleButton, "视频设置：清晰度 360P"); !ok || !info.Checked {
		t.Errorf("当前档位 360P 没有选中（ok=%v info=%+v）", ok, info)
	}
	if info, ok := tt.AccessByRole(ui.RoleToggleButton, "视频设置：清晰度 720P"); !ok || info.Checked {
		t.Errorf("720P 不该选中（ok=%v info=%+v）", ok, info)
	}

	// 点 720P：回调一次 64；选中态留给主窗换源成功后回写。
	clickVideoSetting(t, tt, "视频设置：清晰度 720P")
	if len(picks) != 1 || picks[0] != 64 {
		t.Fatalf("点击回传 = %v，想要 [64]", picks)
	}
	if ch.Quality != 16 {
		t.Errorf("点击时不该直接改 Quality（当前 %d）", ch.Quality)
	}
	if info, ok := tt.AccessByRole(ui.RoleToggleButton, "视频设置：清晰度 360P"); !ok || !info.Checked {
		t.Error("主窗还没回写时选中态不该跳")
	}

	// 主窗换源成功回写 720P：下一帧 720P 选中。
	ch.Quality = 64
	tt.Frame()
	if info, ok := tt.AccessByRole(ui.RoleToggleButton, "视频设置：清晰度 720P"); !ok || !info.Checked {
		t.Errorf("回写 720P 后面板没有选中 720P（ok=%v info=%+v）", ok, info)
	}
	if info, ok := tt.AccessByRole(ui.RoleToggleButton, "视频设置：清晰度 360P"); !ok || info.Checked {
		t.Error("回写 720P 后 360P 仍选中")
	}

	// 再点当前档位（720P）不重复回传。
	clickVideoSetting(t, tt, "视频设置：清晰度 720P")
	if len(picks) != 1 {
		t.Errorf("点当前档位不该再回传：%v", picks)
	}
}
