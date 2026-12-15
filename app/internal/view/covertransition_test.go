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
		`b.Style(style.Background(animColorValue("cover-toggle-bg:"+key,bg,coverToggleAnim))`), "")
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
	// disc 的阴影参数来自 coverShadowAnim(disc, cs)。
	chain := strings.Join(strings.Fields(
		`dy,blur,outer,inset:=coverShadowAnim(disc,cs)`), "")
	if !strings.Contains(flat, chain) {
		t.Errorf("唱片阴影没有用 coverShadowAnim 加 0.3s 过渡：找不到 %q", chain)
	}
	// coverShadowAnim 辅助函数本身必须存在，且用 AnimateTo + AnimateColor。
	animChain := strings.Join(strings.Fields(
		`func coverShadowAnim(el ui.Element, cs coverSurface) (dy, blur float32, outer, inset style.Color)`), "")
	if !strings.Contains(flat, animChain) {
		t.Errorf("coverShadowAnim 辅助函数不存在或签名不对：找不到 %q", animChain)
	}
	// 动画 key 按元素自己的 Key 区分（k）：方形封面与圆形封面是两个元素，
	// 共用 key 会每帧互相重设目标、永不落定，静止时 CPU 被吃满。
	kChain := strings.Join(strings.Fields(`k:=el.AnimKey()`), "")
	if !strings.Contains(flat, kChain) {
		t.Errorf("coverShadowAnim 没有按元素 Key 区分动画 key：找不到 %q", kChain)
	}
	// AnimateTo 用于 y/blur。
	yChain := strings.Join(strings.Fields(
		`dy=animValue("shadow-y:"+k,cs.Dy,anim)`), "")
	if !strings.Contains(flat, yChain) {
		t.Errorf("coverShadowAnim 没有用 AnimateTo 过渡 shadow-y（且 key 未按元素区分）：找不到 %q", yChain)
	}
	blurChain := strings.Join(strings.Fields(
		`blur=animValue("shadow-blur:"+k,cs.Blur,anim)`), "")
	if !strings.Contains(flat, blurChain) {
		t.Errorf("coverShadowAnim 没有用 AnimateTo 过渡 shadow-blur（且 key 未按元素区分）：找不到 %q", blurChain)
	}
	// AnimateColor 用于颜色。
	outerChain := strings.Join(strings.Fields(
		`outer=animColorValue("shadow-color:"+k,cs.Outer,anim)`), "")
	if !strings.Contains(flat, outerChain) {
		t.Errorf("coverShadowAnim 没有用 AnimateColor 过渡 shadow-color（且 key 未按元素区分）：找不到 %q", outerChain)
	}
	insetChain := strings.Join(strings.Fields(
		`inset=animColorValue("inset-shadow:"+k,cs.Inset,anim)`), "")
	if !strings.Contains(flat, insetChain) {
		t.Errorf("coverShadowAnim 没有用 AnimateColor 过渡 inset-shadow（且 key 未按元素区分）：找不到 %q", insetChain)
	}
}

// TestCoverSquareShadowTransition 钉住方形封面（sq）的阴影过渡接线。
// 原版 `#video-cover.cover-square { transition: box-shadow 0.3s ease }`。
func TestCoverSquareShadowTransition(t *testing.T) {
	flat := flattenCover(t)
	// sq 的阴影参数来自 coverShadowAnim(sq, cs)。
	chain := strings.Join(strings.Fields(
		`dy,blur,outer,inset:=coverShadowAnim(sq,cs)`), "")
	if !strings.Contains(flat, chain) {
		t.Errorf("方形封面阴影没有用 coverShadowAnim 加 0.3s 过渡：找不到 %q", chain)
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
