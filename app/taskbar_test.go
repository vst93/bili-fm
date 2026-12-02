package main

import (
	"bytes"
	"image/color"
	"image/png"
	"slices"
	"testing"
)

// mygo 用固定下标路由点击，并在 Explorer 重建预览时复用最近一次的 PNG。
func TestTaskbarButtons(t *testing.T) {
	for _, dark := range []bool{false, true} {
		for _, playing := range []bool{false, true} {
			for _, nav := range []bool{false, true} {
				s := taskbarState{playing: playing, canNavigate: nav, dark: dark}
				var actions []int
				buttons, err := s.buttons(func(d int) { actions = append(actions, d) }, func() { actions = append(actions, 0) })
				if err != nil || len(buttons) != 3 {
					t.Fatalf("%+v: got %d buttons, err %v", s, len(buttons), err)
				}
				tips := []string{"上一首", "播放", "下一首"}
				if playing {
					tips[1] = "暂停"
				}
				for i, b := range buttons {
					if b.ToolTip != tips[i] || b.Disabled != (i != 1 && !nav) || b.Hidden || b.Click == nil {
						t.Fatalf("%+v button %d: tip %q, disabled %t, hidden %t", s, i, b.ToolTip, b.Disabled, b.Hidden)
					}
					b.Click(&b, nil)
					img, err := png.Decode(bytes.NewReader(b.Icon))
					if err != nil {
						t.Fatal(err)
					}
					// 左键左缘有竖条，右键右缘有竖条。中键中心在播放时留空。
					for j, pt := range [][2]int{{18, 16}, {45, 16}, {32, 32}} {
						want := []bool{i == 0, i == 2, i != 1 || !playing}
						_, _, _, alpha := img.At(pt[0], pt[1]).RGBA()
						if (alpha == 0xffff) != want[j] {
							t.Fatalf("%+v %s: unexpected glyph at %v", s, b.ToolTip, pt)
						}
					}
					// 每个图标的 (24,32) 都落在字形内。通过 PNG 验证系统主题色。
					pixel := color.NRGBAModel.Convert(img.At(24, 32)).(color.NRGBA)
					shade := uint8(32)
					if dark {
						shade = 255
					}
					if pixel != (color.NRGBA{R: shade, G: shade, B: shade, A: 255}) {
						t.Fatalf("%+v %s: icon color %v", s, b.ToolTip, pixel)
					}
				}
				if !slices.Equal(actions, []int{-1, 0, 1}) {
					t.Fatalf("%+v: actions = %v", s, actions)
				}
			}
		}
	}
}
