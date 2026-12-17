package view

import (
	"os"
	"strings"
	"testing"
	"time"
)

// 与 a11ystate_test.go 相同的 flatten 手法：读源码去掉空白后逐字匹配。
func flattenCover(t *testing.T) string {
	t.Helper()
	src, err := os.ReadFile("home.go")
	if err != nil {
		t.Fatalf("读 home.go 失败：%v", err)
	}
	return strings.Join(strings.Fields(string(src)), "")
}

// TestCoverToggleBackgroundTransition 钉住封面小开关的背景色过渡接线。
// 原版 `.cover-mode-toggle { transition: opacity 0.2s ease, background 0.2s ease }`
// —— 背景色切换有 0.2s 过渡。mygo 用 AnimateColor 给 Background 加同样的过渡。
func TestCoverToggleBackgroundTransition(t *testing.T) {
	flat := flattenCover(t)
	// 外观键与旁边几颗共用 coverToggleAnim，避免一处瞬变、一处渐变。
	anim := strings.Join(strings.Fields(
		`coverToggleAnim=ui.Animation{Duration:200*time.Millisecond,Ease:ui.CubicBezier(0.25,0.5,0.25,1)}`), "")
	if !strings.Contains(flat, anim) {
		t.Errorf("coverToggleAnim 不是 0.2s / cubic-bezier(.25,.5,.25,1)：找不到 %q", anim)
	}
	// coverToggle 函数中 Background 的参数是 b.AnimateColor("cover-toggle-bg:"+key, ...)。
	//
	// key 必须按这颗键区分：三颗小开关（ambient / premium / cover-mode）在同一帧
	// 各建一个，共用 "bg" 会每帧互相重设目标（active 与 hover 底色不同），动画
	// 永不落定 → needFrames 恒真 → 视图永远每帧重建，静止时占满一个核（实测 46%）。
	chain := strings.Join(strings.Fields(
		`bgAnim:=app10().elAnimColorLive(b,"cover-toggle-bg:"+key,"",bg,coverToggleAnim)`), "")
	if !strings.Contains(flat, chain) {
		t.Errorf("coverToggle 背景色没有用 AnimateColor 加 0.2s 过渡、或动画 key 没按元素区分：找不到 %q", chain)
	}
	if coverToggleAnim.Duration != 200*time.Millisecond {
		t.Errorf("coverToggleAnim.Duration = %v，应为 200ms", coverToggleAnim.Duration)
	}
}

// TestCoverDiscShadowTransition 钉住唱片（disc）的阴影过渡接线。
// 原版 `#video-cover { transition: box-shadow 0.3s ease }` —— 三态投影切换有 0.3s 过渡。
// mygo 用 AnimateTo 过渡 y/blur、用 AnimateColor 过渡颜色。
func TestCoverDiscShadowTransition(t *testing.T) {
	flat := flattenCover(t)
	// disc 的阴影走 paint-only 的 coverShadowAttrs（持久动画值 + style.Dynamic）。
	chain := strings.Join(strings.Fields(
		`disc.Style(coverShadowAttrs(disc,cs))`), "")
	if !strings.Contains(flat, chain) {
		t.Errorf("唱片阴影没有用 coverShadowAttrs 加 0.3s 过渡：找不到 %q", chain)
	}
	if !strings.Contains(flat, "coverShadowAttrs") || !strings.Contains(flat, "elAnimColorLive") {
		t.Error("coverShadowAttrs 辅助函数不存在或没走 paint-only 颜色动画")
	}
}

// TestCoverSquareShadowTransition 钉住方形封面（sq）的阴影过渡接线。
// 原版 `#video-cover.cover-square { transition: box-shadow 0.3s ease }`。
func TestCoverSquareShadowTransition(t *testing.T) {
	flat := flattenCover(t)
	// sq 的阴影参数来自 coverShadowAnim(sq, cs)。
	chain := strings.Join(strings.Fields(
		`sq.Style(coverShadowAttrs(sq,cs))`), "")
	if !strings.Contains(flat, chain) {
		t.Errorf("方形封面阴影没有用 coverShadowAttrs 加 0.3s 过渡：找不到 %q", chain)
	}
}

// TestDrawerPanelClip 钉住抽屉面板有 .Clip()——原版抽屉面板的圆角
// （border-radius: 18px 0 0 0）需要裁剪子元素（表头实底背景），
// 否则表头背景会超出圆角边界，在两个上角露出方角。
func TestDrawerPanelClip(t *testing.T) {
	src, err := os.ReadFile("drawer.go")
	if err != nil {
		t.Fatalf("读 drawer.go 失败：%v", err)
	}
	flat := strings.Join(strings.Fields(string(src)), "")
	// panel 的创建链：Radius(18, 18, 0, 0) 之后到第一个 BorderWidth( 之前
	// 必须有 Clip()。不把中间的属性逐个写死：头链上后来又加了 Label，
	// 以后还会加别的 —— 断的是「这条链上有 Clip」，不是「链长这样」。
	// 1.0 的写法：属性都在 Style(style.… ) 里，裁剪是 style.Overflow(style.Clip)，
	// 圆角是 style.Radius(18, 18, 0, 0)。
	prefix := strings.Join(strings.Fields(`panel:=ui.Column().`), "")
	i := strings.Index(flat, prefix)
	if i < 0 {
		t.Fatalf("抽屉面板的创建链变了：找不到 %q", prefix)
	}
	chain := flat[i:]
	if end := strings.Index(chain, "style.BorderWidth("); end >= 0 {
		chain = chain[:end]
	}
	if !strings.Contains(chain, "style.Overflow(style.Clip)") {
		t.Errorf("抽屉面板没有 style.Overflow(style.Clip)：%q", chain)
	}

}
