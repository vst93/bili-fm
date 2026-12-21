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

// TestVideoQualityKeyAndMenu 钉住顶栏的单独清晰度快捷按钮与下拉菜单：
//   - 有可选档位时顶栏多出一颗显示当前档位的按钮（无档位时不出现，老口径
//     五颗键不变）；
//   - 点开下拉列出全部档位、当前档选中；点一档关菜单并回传 OnQualityPick；
//   - Esc 只关菜单（不关窗），再按一次才走原来的关窗分层。
func TestVideoQualityKeyAndMenu(t *testing.T) {
	ch, _, tt := videoSettingsProbe(t, 700, 500)
	ch.Qualities = []QualityOption{
		{QN: 80, Label: "1080P"},
		{QN: 64, Label: "720P"},
		{QN: 32, Label: "480P"},
		{QN: 16, Label: "360P"},
	}
	ch.Quality = 16
	var picks []int
	ch.OnQualityPick = func(qn int) { picks = append(picks, qn) }
	tt.Frame()

	anchor, ok := tt.Find("清晰度 360P")
	if !ok {
		t.Fatalf("顶栏缺少清晰度快捷按钮：%v", tt.Texts())
	}
	if _, ok := tt.Find("切换清晰度 720P"); ok {
		t.Fatal("菜单没点开就已经出现")
	}
	if err := tt.Click("清晰度 360P"); err != nil {
		t.Fatalf("点不到清晰度按钮：%v", err)
	}
	tt.Frame()
	if !ch.showQuality {
		t.Fatal("点清晰度按钮后菜单状态应为开")
	}
	for _, label := range []string{
		"切换清晰度 1080P", "切换清晰度 720P", "切换清晰度 480P", "切换清晰度 360P",
	} {
		if _, ok := tt.Find(label); !ok {
			t.Fatalf("菜单里缺少 %q：%v", label, tt.Texts())
		}
	}
	if info, ok := tt.AccessByRole(ui.RoleToggleButton, "切换清晰度 360P"); !ok || !info.Checked {
		t.Errorf("菜单里当前档 360P 没有选中（ok=%v info=%+v）", ok, info)
	}
	// 菜单在按钮下方、不跑出窗口。
	menu, ok := popupVisibleBounds(tt)
	if !ok {
		t.Fatal("找不到清晰度菜单面板")
	}
	if menu.X < 0 || menu.Y < 0 || menu.X+menu.W > 700.5 || menu.Y+menu.H > 500.5 {
		t.Errorf("菜单超出窗口：%+v", menu)
	}
	if menu.Y < anchor.Y+anchor.H-0.5 {
		t.Errorf("菜单没有出现在按钮下方：anchor=%+v menu=%+v", anchor, menu)
	}

	// 点 720P：关菜单 + 回传 64。
	if err := tt.Click("切换清晰度 720P"); err != nil {
		t.Fatalf("点不到菜单项 720P：%v", err)
	}
	tt.Frame()
	if ch.showQuality {
		t.Error("选了档位后菜单没有关")
	}
	if len(picks) != 1 || picks[0] != 64 {
		t.Fatalf("点击回传 = %v，想要 [64]", picks)
	}

	// 再开一次，Esc 只关菜单。
	if err := tt.Click("清晰度 360P"); err != nil {
		t.Fatalf("再点清晰度按钮失败：%v", err)
	}
	tt.Frame()
	closed := false
	ch.OnClose = func() { closed = true }
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if ch.showQuality {
		t.Error("Esc 没有关掉清晰度菜单")
	}
	if closed {
		t.Error("Esc 关菜单时把整个视频窗也关了")
	}
	// 再按一次 Esc 才按窗口规则关窗。
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if !closed {
		t.Error("菜单关掉后第二下 Esc 应关窗")
	}
}

// TestVideoQualityKeyHiddenWithoutQualities 钉住：没有可选档位（老稿件 /
// DASH 不可用 / 测试默认）时顶栏不画清晰度按钮 —— 原来那五颗键的口径不变。
func TestVideoQualityKeyHiddenWithoutQualities(t *testing.T) {
	ch, _, tt := videoSettingsProbe(t, 700, 500)
	tt.Frame()
	if _, ok := tt.Find("清晰度 清晰度"); ok {
		t.Error("没有档位时不该出现清晰度按钮")
	}
	if _, ok := tt.Find("清晰度 360P"); ok {
		t.Error("没有档位时不该出现清晰度按钮")
	}
	// 直接写进 showQuality 也不该画出空菜单。
	ch.showQuality = true
	tt.Frame()
	if _, ok := popupVisibleBounds(tt); ok {
		t.Error("没有档位时不该弹出空菜单")
	}
}
