package view

import (
	"math"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// 本轮（卡片页脚对齐）的测试。
//
// 原版卡片页脚 `[data-slot="footer"]` 有两条此前没对齐的取值：
//   - 洗色 `background: rgba(255,255,255,.22)`（悬停随 --hover-strength=1 涨到
//     `.22 + 1×.14 = .36`）；原生版误写成 `.12`（漏了一位），页脚暗一档。
//   - 标题是 HeroUI 的 text-small（14px / 20px 行高），meta 行是 Tailwind 的
//     text-xs（12px / 16px 行高）；框架的自然行盒是 22 / 18（实测字体度量），
//     页脚因此比原版高 4px，每张卡都偏高。用显式盒高 + 字形上移压回（linebox.go）。
// 带标题前胶囊（feed 的「充电专属」）时胶囊也不再单独把标题行顶高 6px。

func TestCardFooterBG(t *testing.T) {
	if got := cardFooterBG(false); got != s.Hex("#ffffff").Alpha(0.22) {
		t.Errorf("常态页脚洗色 = %v，应为白 .22", got)
	}
	if got := cardFooterBG(true); got != s.Hex("#ffffff").Alpha(0.36) {
		t.Errorf("悬停页脚洗色 = %v，应为白 .36（.22 + --hover-strength 1×.14）", got)
	}
}

// TestCardFooterWashPixel 是无头渲染实测：把一张卡放在纯灰 90 的底上，页脚
// 内部（空处）的合成色 = 90×(1−.24)×(1−.22) + 255×(1−(1−.24)×(1−.22)) ≈ 157。
// 若页脚洗色退回 .12，同一点只有 ≈145（相差 12），本测试会红。
func TestCardFooterWashPixel(t *testing.T) {
	a := NewApp(func() {})
	a.Theme = ThemeFor(PeriodAt(12))
	spec := cardSpec{
		Key:    "footer-card",
		Title:  "标题",
		Fields: [cardFieldsMax]cardField{{Kind: fieldAuthor, Text: "UP主"}}, NFields: 1,
	}
	tst := perFrameTester(func() {
		c := ui.Current()
		c.Root().Style(s.Background(s.RGB(90, 90, 90)))
		ui.Box().Style(s.Position(s.Absolute), s.Left(20), s.Top(20), s.Width(220), s.Height(170)).Children(func() {
			a.renderCard(spec)
		})
	}, 300, 260)
	tst.Frame()
	img := tst.Image()
	// 卡在 (20,20) 220×170：封面占上 100，页脚从 y=120 起；y=180 落在页脚
	// 空处（标题/ meta 之下、下内边距之上），不会采到文字。
	got := rgbAt(img, 120, 180)
	const want = 157
	if math.Abs(float64(got[0]-want)) > 2 || got[0] != got[1] || got[1] != got[2] {
		t.Errorf("页脚洗色像素 = %v，应为中性灰 ≈%d（白 .22 合成）", got, want)
	}
}

// TestCardFooterLineBox 真实跑一遍列表抽屉，量标题与 meta 行的盒高：原版标题
// text-small 14/20 ⇒ 20，meta text-xs 12/16 ⇒ 16。此前分别是 22 / 18（自然行盒），
// 页脚比原版高 4px。
func TestCardFooterLineBox(t *testing.T) {
	a := NewApp(func() {})
	a.ListFor("feed").Cards = []Card{{Bvid: "BV1", Title: "标题标题", Up: "UP主名字"}}
	a.Drawer = "feed"
	tt := settleTester(ui.NewTester(func() { a.Shell() }, 980, 720))

	title, ok := tt.Find("标题标题")
	if !ok {
		t.Fatal("找不到卡片标题")
	}
	if math.Abs(float64(title.H-20)) > 0.01 {
		t.Errorf("标题盒高 %v，want 20（text-small 14/20）", title.H)
	}
	meta, ok := tt.Find("UP主名字")
	if !ok {
		t.Fatal("找不到 meta 行的作者名")
	}
	if math.Abs(float64(meta.H-16)) > 0.01 {
		t.Errorf("meta 行盒高 %v，want 16（text-xs 12/16）", meta.H)
	}
	// 标题在页脚内、meta 在标题下：meta 盒顶 = 标题盒底 + 4（原版 mt-1）。
	if gap := meta.Y - (title.Y + title.H); math.Abs(float64(gap-4)) > 0.5 {
		t.Errorf("标题与 meta 的间距 %v，应为 4（mt-1）", gap)
	}
}

// TestCardTitleBadgeLineBox 钉住带标题前胶囊的卡片：胶囊与标题在同一行盒里
// （原版胶囊是 <b> 内的 inline span，padding 不影响行高），胶囊不再单独把标题
// 行顶高 6px（此前 26 vs 标题 22）。
func TestCardTitleBadgeLineBox(t *testing.T) {
	a := NewApp(func() {})
	a.ListFor("feed").Cards = []Card{{Bvid: "BV1", Title: "充电视频", Badge: "充电专属", Up: "UP主"}}
	a.Drawer = "feed"
	tt := settleTester(ui.NewTester(func() { a.Shell() }, 980, 720))

	badge, ok := tt.Find("充电专属")
	if !ok {
		t.Fatal("找不到标题前胶囊")
	}
	if math.Abs(float64(badge.H-20)) > 0.01 {
		t.Errorf("胶囊盒高 %v，want 20（与标题同一行盒）", badge.H)
	}
	title, ok := tt.Find("充电视频")
	if !ok {
		t.Fatal("找不到标题")
	}
	if math.Abs(float64(title.H-20)) > 0.01 {
		t.Errorf("标题盒高 %v，want 20", title.H)
	}
	if math.Abs(float64(badge.Y-title.Y)) > 0.5 {
		t.Errorf("胶囊与标题不在同一行：胶囊 Y=%v 标题 Y=%v", badge.Y, title.Y)
	}
}

// TestCardTitleBadgeTextCentered 钉住标题前胶囊里的文字**上下居中**。
//
// 用户 2026-11-11 报「类似『合作视频』这类标签文字没有上下居中」。根因是上一版
// 给胶囊写死了 `Padding(cardTitleBadgePadY+tsh, …)` —— 那个 tsh 是**拉丁**字体的
// half-leading，而徽标是中文（自然行盒 22 > 拉丁 20），字形于是被顶到胶囊下沿。
// 现在按**这段文字自己的**自然行盒算 half-leading（halfLeading(textLineBoxFor(...))）。
//
// 判法：只看胶囊**中间那一列**（避开四角圆角外的底色），量白字墨迹的最上/最下
// 一行，两者到盒边的留白应相等（允许 1px 的字形不对称）。
func TestCardTitleBadgeTextCentered(t *testing.T) {
	for _, badge := range []string{"合作", "充电专属"} {
		a := NewApp(func() {})
		a.Theme = ThemeFor(PeriodAt(12))
		a.ListFor("feed").Cards = []Card{{Bvid: "BV1", Title: "标题", Badge: badge, Up: "UP主"}}
		a.Drawer = "feed"
		tt := settleTester(ui.NewTester(func() { a.Shell() }, 980, 720))
		b, ok := tt.Find(badge)
		if !ok {
			t.Fatalf("%s：找不到标题前胶囊", badge)
		}
		img := tt.Image()
		// 只看胶囊**内部**（躲开圆角外的卡片底色与盒边那一行）：胶囊底是
		// #f87171，白字三通道都接近 255。
		x0, x1 := int(b.X)+4, int(b.X+b.W)-4
		y0, y1 := int(b.Y)+2, int(b.Y+b.H)-2
		top, bot := -1, -1
		for y := y0; y < y1; y++ {
			ink := false
			for x := x0; x < x1; x++ {
				p := img.RGBAAt(x, y)
				if p.R > 200 && p.G > 200 && p.B > 200 {
					ink = true
					break
				}
			}
			if ink {
				if top < 0 {
					top = y
				}
				bot = y
			}
		}
		if top < 0 {
			t.Fatalf("%s：胶囊中间那一列没有字形墨迹", badge)
		}
		above, below := top-int(b.Y), int(b.Y+b.H)-1-bot
		t.Logf("%s：盒 %.0f..%.0f（高 %.0f），墨迹 %d..%d，上留白 %d / 下留白 %d",
			badge, b.Y, b.Y+b.H, b.H, top, bot, above, below)
		if d := above - below; d > 1 || d < -1 {
			t.Errorf("%s：字形没有上下居中（上留白 %d / 下留白 %d，差 %d）", badge, above, below, d)
		}
	}
}
