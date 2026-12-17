package view

import (
	"math"
	"sync"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// ---------------------------------------------------------------- 聚光描边 / 图标压印
//
// 原版每颗 `#player .player-button` 上还有两层此前原生版没画：
//
//	::after  1px 聚光描边（--liquid-rim 的白色 conic-gradient 蒙在 1px 边框上，
//	         光聚在上边、往下渐淡）+ --liquid-chromatic 色散边；
//	svg      filter: drop-shadow(0 1px 0 rgba(255,255,255,.7))（图标下方 1px 的
//	         白色压印；play 键是 drop-shadow(0 1px 1px rgba(255,255,255,.6))
//	         + transform: translateX(.5px)）。
//
// mygo 画不了 conic-gradient，也没有 svg 滤镜，这里各取一个等价近似：描边用
// 「上边最亮、左右次之、下边最淡」四条边带（圆角裁剪收尾）；图标压印用 paintFn
// 在下方 1px 先画一份白图标（paintFn 跑在真图标之前，白色副本被真图标盖住，
// 只从下缘露出约 1px 的白边，正是 drop-shadow 的效果）。

// playerRimOpacity 是聚光描边整圈的不透明度：工具键（下一集/音量/倍速/均衡/
// 恰饭）原版 `::after { opacity: .52 }`；播放键与静音键不吃这条覆写（1.0）；
// 烟熏玻璃（深色）时段原版把所有 `#player .player-button::after` 统一压到 .3
// （那条规则特异度 (1,2,2) 盖过 .52 的 (1,2,1)）。
func playerRimOpacity(dark, tool bool) float32 {
	switch {
	case dark:
		return 0.30
	case tool:
		return 0.52
	}
	return 1.0
}

// playerRimPaint 是一圈聚光描边在各方向的颜色与宽度。
//
// 原版 --liquid-rim 是 conic-gradient：`from 215deg at 30% -5%`，停靠点
// 白 1 → .3@65° → .05@140° → .08@225° → .55@305° → 1@360°。它的最亮点不在
// 正上方（0deg），而是被 215° 的起点与 30% -5% 的圆心推到**左上偏**；正上方落在
// 起点后 145° 的谷底附近（≈.05）。v0.5.5 起框架提供
// `Painter.FillPathConicGradient` + `ui.ConicGradient`（语义与 CSS 的
// `conic-gradient(from A at X% Y%)` 逐值相等，实测偏差 ≤0.005 alpha），于是
// 描边改成真正的 conic 环，不再是「上亮下淡」的四边线性近似
// （那个近似把最亮点放错到正上方、整圈缺了 conic 的定向光）。
//
// `playerRimPaintFor` 保留的是旧的四边线性取值：**已不作为生产画法**，只留给
// 测试做对照与反证（见 TestPlayerRimLinearApproximationPutLightOnTop、
// TestPlayerRimPaintFor）。小控件走整幅 conic 环，大表面走
// `paintPlayerRimDirectional`（同一圈环按几何拆成 8 块、逐块 conic）—— 两条
// 画法逐像素一致，区别只在「几份掩码」。
//
// 色散边（--liquid-chromatic 的暖/冷 0.5px 亚像素）仍按整 1px × 半不透明度近似，
// 画在描边之外（见 paintPlayerChromatic）。
type playerRimPaint struct {
	Top, SideTop, SideBottom, Bottom style.Color
	Width                            float32
}

// playerRimPaintFor 由整圈 opacity 算出「四边线性近似」的描边色（历史口径，
// 已不作为生产画法，保留给测试做对照）。抽成纯函数便于钉值。
func playerRimPaintFor(opacity float32) playerRimPaint {
	return playerRimPaint{
		Top:        style.Hex("#ffffff").Alpha(0.85 * opacity),
		SideTop:    style.Hex("#ffffff").Alpha(0.40 * opacity),
		SideBottom: style.Hex("#ffffff").Alpha(0.10 * opacity),
		Bottom:     style.Hex("#ffffff").Alpha(0.08 * opacity),
		Width:      1,
	}
}

// playerRimConicColorAt 按 CSS conic 的语义采出 --liquid-rim 在某点的颜色：
// `conic-gradient(from A at X% Y%)` 的角度顺时针从正上方起算，所以某点的位置
// `t = ((atan2(dx,-dy) · 180/π − A) / 360) mod 1`，dx/dy 是相对圆心的设备偏移。
// 与框架 `FillPathConicGradient` 同一套语义（见 TestPlayerRimConicDirection 的
// 实测标定）。
func playerRimConicColorAt(r ui.Rect, px, py, opacity float32) style.Color {
	cx := r.X + r.W*playerRimConicCenter.X
	cy := r.Y + r.H*playerRimConicCenter.Y
	dx, dy := px-cx, py-cy
	theta := float32(math.Atan2(float64(dx), float64(-dy))) * 180 / math.Pi
	t := (theta - playerRimConicAngle) / 360
	t -= float32(math.Floor(float64(t)))
	return playerRimConicColorAtT(t, opacity)
}

// playerRimConicColorAtT 是 conic 停靠点在位置 t（0..1，已归一）的插值色。
func playerRimConicColorAtT(t float32, opacity float32) style.Color {
	stops := playerRimConicStops(opacity)
	for i := 0; i+1 < len(stops); i++ {
		a, b := stops[i], stops[i+1]
		if t >= a.At && t <= b.At {
			if b.At <= a.At {
				return b.Color
			}
			k := (t - a.At) / (b.At - a.At)
			// TODO(mygo 1.0): style.Color{…} literals are ignored by style attributes in 1.0 (unexported set flag): use s.RGB, s.RGBA or s.Hex
			return style.Color{
				R: uint8(float32(a.Color.R) + k*(float32(b.Color.R)-float32(a.Color.R))),
				G: uint8(float32(a.Color.G) + k*(float32(b.Color.G)-float32(a.Color.G))),
				B: uint8(float32(a.Color.B) + k*(float32(b.Color.B)-float32(a.Color.B))),
				A: uint8(float32(a.Color.A) + k*(float32(b.Color.A)-float32(a.Color.A))),
			}
		}
	}
	return stops[len(stops)-1].Color
}

// paintPlayerRimDirectional 画大表面（抽屉面板整幅、视频信息栏）的定向光描边。
//
// 原版 --liquid-rim 是**真 conic**（逐像素按角度取值）。大表面此前为了省光栅
// 成本改成「四条 1px 线性渐变带 + 端点色按 12px 步长从 conic 采样」，留下三处
// 用户可感知的偏差（2026-10-23 起挂着、10-29 仍列为残留①）：
//
//  1. **圆角处整段没有描边**：四条直带的并集只覆盖「离横边或竖边 ≤1px」的两条
//     条带，而圆角弧在 45° 方向离两条直带都有 ≈0.29·R 的距离（R=16 时 5.4px）
//     —— 面板圆角上那圈光断了，直边与圆角之间出现两个豁口（反证实测：圆角
//     45° 处的亮度是 0，真 conic 环是 61）。
//  2. **采样误差**：12px 步长线性插值，900 宽顶边的最大 alpha 偏差 0.05 ——
//     顶边在圆心正上方那处「~10% 边长的亮斑 + 紧跟的尖谷」被插值抹圆。
//  3. **>32 停靠点要切段**：段边界又是一次线性近似（框架 `scene.MaxStops=32`）。
//
// 现在的画法不再近似：把 1px 环按**几何**拆成 8 块（4 条直边 + 4 个 90° 环形
// 扇区），每块各喂一次 `FillPathConicGradient`，圆心按「块包围盒的归一坐标」
// 换算回真圆心（见 `playerRimFillPathConic`）。于是：
//
//   - 每个像素仍走 `atan2` + `stopsAt` 的真 conic 取色，**与整幅环逐像素一致**
//     （`TestPlayerRimPathConicMatchesTrueRing` 量整圈最大差 = 0 灰阶）；
//   - 掩码只有「周长 × 1px」那么大，而不是整幅 W×H —— 2560×1400 面板从
//     6.15ms/帧降到 0.30ms/帧（实测表见 `playerRimConicMaxArea`）。
//
// 8 块的拼缝落在整数设备坐标上，两侧像素各归一侧（解析覆盖率），不会出现
// 「叠两层 ⇒ 1-(1-a)(1-b) 变亮」或漏边（实测拼缝处与整幅环同值）。
func paintPlayerRimDirectional(p *ui.Painter, r ui.Rect, radius, opacity float32) {
	if r.W < 2 || r.H < 2 || opacity <= 0 {
		return
	}
	parts := rimRingParts(r, radius, 1)
	if len(parts) == 0 {
		// 半径 < 1px：内圈圆弧退化成一个点，直边与圆角不再共享同一条缝，拆八块
		// 会留细缝。这种圆角在界面上不存在（最小 2px），退回整幅环。
		paintPlayerRimConic(p, r, radius, opacity)
		return
	}
	cx := r.X + r.W*playerRimConicCenter.X
	cy := r.Y + r.H*playerRimConicCenter.Y
	for i := range parts {
		// 拷一份再交给 Painter：缓存里的路径只读，不让 flatten 之外的东西碰到。
		part := parts[i]
		playerRimFillPathConic(p, &part, cx, cy, opacity)
	}
}

// playerRimFillPathConic 用 --liquid-rim 的 conic（圆心在绝对坐标 cx/cy）填充
// 环的一块。
//
// 框架的 `ConicGradient.Center` 是**路径包围盒的归一坐标**
// （`ui/paint.go` 的 `conic`：`op.Rect.X + op.Rect.W*Center.X`），所以要把真圆心
// 换算回块内。归一值跑出 [0,1] 是合法的：1px 高的直边段里圆心的 y 归一值就是
// -0.05H（面板上几百），采样仍是逐像素的 `atan2(px-cx, cy-py)`
// （`internal/raster` 的 `conicT`），与整幅环同一套算术。
func playerRimFillPathConic(p *ui.Painter, path *ui.Path, cx, cy, opacity float32) {
	b := path.Bounds()
	if b.W <= 0 || b.H <= 0 {
		return
	}
	p.FillPathConicGradient(path, ui.ConicGradient{
		Stops:  playerRimConicStops(opacity),
		Center: ui.Point{X: (cx - b.X) / b.W, Y: (cy - b.Y) / b.H},
		Angle:  playerRimConicAngle,
	})
}

// playerRimRingSplitMax 是一块直边的最长长度（DIP）。
//
// 框架 `drawPathPaint` 在掩码宽或高 > 4096 时**静默返回**
// （`ui/path.go`：`if w <= 0 || h <= 0 || w > 4096 || h > 4096 { return }`），
// 于是「一条边一次填」在超宽/超高的表面（4K 全屏、多屏拼接）上会把整条描边
// 丢掉。切成 ≤2048 的块后任何尺寸都画得出来；块与块的掩码形状完全相同（同一个
// 矩形），掩码缓存的 key 命中同一份（key 是形状相对像素网格的哈希，与位置无关）。
const playerRimRingSplitMax = 2048

// playerRimRingParts 把 `playerRimRingPathWidth(r, radius, width)` 那圈环拆成
// 几何上与整圈环**逐像素重合**的若干子路径：4 条直边（各按
// playerRimRingSplitMax 再切）+ 4 个 90° 环形扇区。
//
// 拆点选在**切点**上：直边止于外圈弧的切点（x0+rad … x1-rad），而扇区的两条
// 直边正好是那两条径向线段（内半径 = rad-width 时内圈切点与外圈切点在同一条
// 竖线/横线上）。所以拼起来既无缝、也不重叠。
//
// radius < width 时返回 nil（内圈圆弧退化成一个点，直边与圆角不再共缝 ——
// 见 paintPlayerRimDirectional 的退回分支）。
func playerRimRingParts(r ui.Rect, radius, width float32) []ui.Path {
	if width <= 0 || r.W < 2*width || r.H < 2*width {
		return nil
	}
	rad := min(radius, min(r.W, r.H)/2)
	if rad > 0 && rad < width {
		// 内圈圆弧退化成一个点，直边与圆角不再共缝（见函数注释）。
		return nil
	}
	x0, y0 := r.X, r.Y
	x1, y1 := r.X+r.W, r.Y+r.H
	ix0, iy0 := x0+width, y0+width
	ix1, iy1 := x1-width, y1-width
	radI := rad - width
	const k = 0.5522847498

	parts := make([]ui.Path, 0, 12)
	// 四条直边（横边按 x 切、竖边按 y 切）。
	for _, s := range playerRimSplits(x0+rad, x1-rad) {
		var top, bottom ui.Path
		top.MoveTo(s[0], y0).LineTo(s[1], y0).LineTo(s[1], y0+width).LineTo(s[0], y0+width).Close()
		bottom.MoveTo(s[0], y1).LineTo(s[1], y1).LineTo(s[1], y1-width).LineTo(s[0], y1-width).Close()
		parts = append(parts, top, bottom)
	}
	for _, s := range playerRimSplits(y0+rad, y1-rad) {
		var left, right ui.Path
		left.MoveTo(x0, s[0]).LineTo(x0, s[1]).LineTo(x0+width, s[1]).LineTo(x0+width, s[0]).Close()
		right.MoveTo(x1, s[0]).LineTo(x1, s[1]).LineTo(x1-width, s[1]).LineTo(x1-width, s[0]).Close()
		parts = append(parts, left, right)
	}
	// 四个圆角：外弧**正向**（与整圈环的外圈同向）、内弧**反向**，两端用直线
	// 接到切点上 —— 闭合后正好是那条 90° 环形扇区（不需要挖洞）。
	// 半径 0（直角框）没有圆角可拆：直边已经铺满整条边。
	if rad == 0 {
		return parts
	}
	{
		var p ui.Path // 左上
		p.MoveTo(x0, y0+rad)
		p.CubeTo(x0, y0+rad-rad*k, x0+rad-rad*k, y0, x0+rad, y0)
		p.LineTo(ix0+radI, iy0)
		p.CubeTo(ix0+radI-radI*k, iy0, ix0, iy0+radI-radI*k, ix0, iy0+radI)
		p.Close()
		parts = append(parts, p)
	}
	{
		var p ui.Path // 右上
		p.MoveTo(x1-rad, y0)
		p.CubeTo(x1-rad+rad*k, y0, x1, y0+rad-rad*k, x1, y0+rad)
		p.LineTo(ix1, iy0+radI)
		p.CubeTo(ix1, iy0+radI-radI*k, ix1-radI+radI*k, iy0, ix1-radI, iy0)
		p.Close()
		parts = append(parts, p)
	}
	{
		var p ui.Path // 右下
		p.MoveTo(x1, y1-rad)
		p.CubeTo(x1, y1-rad+rad*k, x1-rad+rad*k, y1, x1-rad, y1)
		p.LineTo(ix1-radI, iy1)
		p.CubeTo(ix1-radI+radI*k, iy1, ix1, iy1-radI+radI*k, ix1, iy1-radI)
		p.Close()
		parts = append(parts, p)
	}
	{
		var p ui.Path // 左下
		p.MoveTo(x0+rad, y1)
		p.CubeTo(x0+rad-rad*k, y1, x0, y1-rad+rad*k, x0, y1-rad)
		p.LineTo(ix0, iy1-radI)
		p.CubeTo(ix0, iy1-radI+radI*k, ix0+radI-radI*k, iy1, ix0+radI, iy1)
		p.Close()
		parts = append(parts, p)
	}
	return parts
}

// playerRimSplits 把 [a, b] 切成若干段，每段不超过 playerRimRingSplitMax，
// 切点吸到该常量的整数倍（于是块边界永远是整数坐标、跨帧稳定）。
func playerRimSplits(a, b float32) [][2]float32 {
	if b <= a {
		return nil
	}
	var out [][2]float32
	for a < b {
		e := min(b, (float32(math.Floor(float64(a/playerRimRingSplitMax)))+1)*playerRimRingSplitMax)
		if e <= a {
			e = b
		}
		out = append(out, [2]float32{a, e})
		a = e
	}
	return out
}

// playerRimDirectionalFn 是定向光带绘制的入口（测试可换桩关掉做反证）。
var playerRimDirectionalFn = paintPlayerRimDirectional

// rimWhite 是 --liquid-rim 的基色（#fff）：描边每帧都要算停靠点，别每次
// 重新解析一遍十六进制串（ui.Hex 内部还有 strconv）。
var rimWhite = style.Hex("#ffffff")

// playerRimConicCenter / playerRimConicAngle 是 --liquid-rim 的圆心与起始角
// （原版 `conic-gradient(from 215deg at 30% -5%)`）。
var (
	playerRimConicCenter         = ui.Point{X: 0.30, Y: -0.05}
	playerRimConicAngle  float32 = 215
)

// playerRimConicStops 返回 --liquid-rim 的 conic 停靠点（原版 globals.css:987）。
// 各点的 alpha 再乘整圈 opacity（原版 ::after 的 `opacity: .52` / 深色时段 `.3`）。
//
// 按 opacity 缓存：同一帧里大表面的一圈环要拆成 12 块，每块都得给渐变一份
// 停靠点切片（gradient 按值持有切片），而 opacity 在同一帧内是同一个值
// （只在抽屉/悬停动画里逐帧变）。不缓存就是每帧几十次六元素切片分配。
func playerRimConicStops(opacity float32) []ui.GradientStop {
	if stops, ok := rimStopsCache.lookup(opacity); ok {
		return stops
	}
	stops := buildPlayerRimConicStops(opacity)
	rimStopsCache.store(opacity, stops)
	return stops
}

// buildPlayerRimConicStops 是停靠点的纯计算（缓存未命中时走它）。
func buildPlayerRimConicStops(opacity float32) []ui.GradientStop {
	clamp := func(a float64) float64 { return min(max(a, 0), 1) }
	a := func(v float64) style.Color {
		return rimWhite.Alpha(float32(clamp(v) * float64(opacity)))
	}
	return []ui.GradientStop{
		{Color: a(1.0), At: 0},
		{Color: a(0.3), At: 65.0 / 360},
		{Color: a(0.05), At: 140.0 / 360},
		{Color: a(0.08), At: 225.0 / 360},
		{Color: a(0.55), At: 305.0 / 360},
		{Color: a(1.0), At: 1},
	}
}

// playerRimRingPath 构造「1px 环」路径：外圈顺时针、内圈逆时针绕行，靠
// non-zero 填充规则挖空 —— 等价于原版 ::after 的 `inset:0` + `padding:1px` +
// `mask-composite:exclude`（只留下边缘那一圈 1px）。
func playerRimRingPath(r ui.Rect, radius float32) ui.Path {
	return playerRimRingPathWidth(r, radius, 1)
}

// playerRimRingPathWidth 同上，环宽可调（色散边/加粗场景备用）。
//
// radius 按 CSS 的 border-radius 规则钳到「短边的一半」：原版大量元素用
// `border-radius: 999px`（胶囊 / 圆形按钮），不钳的话外圈弧的圆心会跑到盒外，
// 两条同向绕行的边界会跨过盒外，掩码出现残边。
//
// ⚠️ 两条同向绕行在 non-zero 规则下**不会**互相抵消（winding 2 在 `Mask` 里
// 仍是 1），内圈必须**真反向**。此前内圈的头三条指令是
// `MoveTo(ix0+rad, iy0)` → `LineTo(ix0, iy0+rad)` → `CubeTo(… → ix0+rad, iy0)`
// —— 起点/终点重合，整条内圈其实与外圈同向（换了个起点而已），于是
// non-zero 下直接把**整个元素**填成 conic 渐变色：每个走 `paintPlayerRimConic`
// 的控件（播放键/工具键、抽屉 tab、搜索框、选集胶囊）都被铺上一层
// 「内部渐变洗色」，而不是原版那条 1px 聚光描边。无头实测（26×26 r6 白填充）：
// 改前中心=255（实心）、改后中心=0（空心环）。
func playerRimRingPathWidth(r ui.Rect, radius, width float32) ui.Path {
	var p ui.Path
	if r.W < 2*width || r.H < 2*width {
		return p
	}
	radius = min(radius, min(r.W, r.H)/2)
	const k = 0.5522847498
	// 外圈：顺时针（y 向下的屏幕坐标里 = 视觉顺时针）。
	{
		x0, y0, x1, y1 := r.X, r.Y, r.X+r.W, r.Y+r.H
		rad := radius
		p.MoveTo(x0+rad, y0)
		p.LineTo(x1-rad, y0)
		p.CubeTo(x1-rad+rad*k, y0, x1, y0+rad-rad*k, x1, y0+rad)
		p.LineTo(x1, y1-rad)
		p.CubeTo(x1, y1-rad+rad*k, x1-rad+rad*k, y1, x1-rad, y1)
		p.LineTo(x0+rad, y1)
		p.CubeTo(x0+rad-rad*k, y1, x0, y1-rad+rad*k, x0, y1-rad)
		p.LineTo(x0, y0+rad)
		p.CubeTo(x0, y0+rad-rad*k, x0+rad-rad*k, y0, x0+rad, y0)
		p.Close()
	}
	// 内圈：矩形内缩 width、半径相应减小，**严格逆时针**（外圈顶点序列的逆序）：
	// 左边下 → 左下弧 → 下边右 → 右下弧 → 右边上 → 右上弧 → 上边左 → 左上弧。
	// 起点取「左边、左上弧之下」（对应外圈起点 (x0+rad, y0) 的逆序顶点 (x0, y0+rad)）。
	{
		x0, y0 := r.X+width, r.Y+width
		x1, y1 := r.X+r.W-width, r.Y+r.H-width
		rad := max(radius-width, 0)
		p.MoveTo(x0, y0+rad)
		p.LineTo(x0, y1-rad)
		p.CubeTo(x0, y1-rad+rad*k, x0+rad-rad*k, y1, x0+rad, y1)
		p.LineTo(x1-rad, y1)
		p.CubeTo(x1-rad+rad*k, y1, x1, y1-rad+rad*k, x1, y1-rad)
		p.LineTo(x1, y0+rad)
		p.CubeTo(x1, y0+rad-rad*k, x1-rad+rad*k, y0, x1-rad, y0)
		p.LineTo(x0+rad, y0)
		p.CubeTo(x0+rad-rad*k, y0, x0, y0+rad-rad*k, x0, y0+rad)
		p.Close()
	}
	return p
}

// rimPathKey 是聚光环路径的几何键：同一元素在同一位置画同一圈环时，路径命令
// 逐字节相同。
type rimPathKey struct {
	r      ui.Rect
	radius float32
	width  float32
}

// rimPathCacheLimit 是每种缓存最多留几圈环。一个界面里同时存在的描边控件是
// 二十来个（播放栏 8 键 + 抽屉面板 + 表头 tab + 搜索药丸 + 卡片角标…），
// 64 条足够覆盖稳态；超出时按 map 的随机顺序扔一条 —— 被扔掉的下一帧重建一次
// 而已，缓存不会无界增长（两条缓存合计常驻上限约 150KB）。
const rimPathCacheLimit = 64

// rimPathCache 缓存聚光环的几何（整圈环 + 拆块后的 8~12 块）。
//
// 为什么值得缓存：`Draw` / `DrawOver` 回调在**每一帧**都跑（唱片旋转这种只
// 重绘、不重建的帧也一样），而一圈环是外圈 + 内圈两条闭合路径（20 条 pathCmd，
// 每条 32 字节），大表面还要拆成 12 块、每块一条路径。无头 profile（800×600、
// 抽屉 300 卡）里 `ui.(*Path).CubeTo` 占总分配量的 22%、`playerRimRingParts`
// 再占 14% —— 它们都是每帧重新 append 出来的。
//
// 只缓存几何、不缓存颜色：conic 停靠点随 opacity 变（抽屉/悬停动画里每帧都
// 不同），尺寸却不变。路径是只读的（`ui.Path.flatten` 不改命令），所以缓存里
// 的副本可以反复画；取用方每次按值拷一份再交给 Painter，不给别人改写命令的
// 机会。
type rimPathCache[T any] struct {
	mu sync.Mutex
	m  map[rimPathKey]T
}

func (c *rimPathCache[T]) lookup(k rimPathKey) (T, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	v, ok := c.m[k]
	return v, ok
}

func (c *rimPathCache[T]) store(k rimPathKey, v T) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.m) >= rimPathCacheLimit {
		for old := range c.m {
			delete(c.m, old)
			break
		}
	}
	c.m[k] = v
}

func (c *rimPathCache[T]) len() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.m)
}

var (
	rimRingPathCache  = &rimPathCache[ui.Path]{m: map[rimPathKey]ui.Path{}}
	rimRingPartsCache = &rimPathCache[[]ui.Path]{m: map[rimPathKey][]ui.Path{}}
)

// rimStopsCache 是 conic 停靠点的小缓存（按整圈 opacity）。上限故意很小：
// 动画里 opacity 逐帧变，缓存只需要盖住「同一帧的几十次调用」。每条 6 个
// 停靠点（≈120 字节），32 条 ≈4KB。
type rimStopsCacheT struct {
	mu sync.Mutex
	m  map[float32][]ui.GradientStop
}

const rimStopsCacheLimit = 32

func (c *rimStopsCacheT) lookup(opacity float32) ([]ui.GradientStop, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	stops, ok := c.m[opacity]
	return stops, ok
}

func (c *rimStopsCacheT) store(opacity float32, stops []ui.GradientStop) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.m) >= rimStopsCacheLimit {
		for old := range c.m {
			delete(c.m, old)
			break
		}
	}
	c.m[opacity] = stops
}

var rimStopsCache = &rimStopsCacheT{m: map[float32][]ui.GradientStop{}}

// rimRingPath 取（或建）一圈 1px 环路径。
func rimRingPath(r ui.Rect, radius, width float32) ui.Path {
	k := rimPathKey{r: r, radius: radius, width: width}
	if p, ok := rimRingPathCache.lookup(k); ok {
		return p
	}
	p := playerRimRingPathWidth(r, radius, width)
	rimRingPathCache.store(k, p)
	return p
}

// rimRingParts 取（或建）拆块后的环路径。返回的切片与缓存共享，只读。
func rimRingParts(r ui.Rect, radius, width float32) []ui.Path {
	k := rimPathKey{r: r, radius: radius, width: width}
	if ps, ok := rimRingPartsCache.lookup(k); ok {
		return ps
	}
	ps := playerRimRingParts(r, radius, width)
	rimRingPartsCache.store(k, ps)
	return ps
}

// paintPlayerRim 画一圈聚光描边：真正的 --liquid-rim conic 环（1px，圆角与元素
// 一致），在 1px 边框之上、图标之下；色散边画在描边之外。
func paintPlayerRim(p *ui.Painter, r ui.Rect, radius, opacity float32) {
	if r.W < 2 || r.H < 2 {
		return
	}
	if p.Theme().Dark {
		paintDarkGlassRim(p, r, radius, opacity)
		return
	}
	// 色散边画在描边之外（clip 之前）：暖边紧贴下缘外、冷边紧贴上缘外。
	// opacity 也要传下去：原版这两条和聚光描边同在 `::after` 上，跟着它的
	// opacity 一起缩放（工具键 .52、搜索框常态 .5、烟熏玻璃时段 .3）。
	paintPlayerChromaticFn(p, r, radius, opacity)
	if opacity <= 0 {
		return
	}
	// 面积闸门：两条画法**逐像素一致**（都是真 conic），区别只在掩码份数与
	// 一次 op 的开销。小控件（按钮 / 胶囊 / tab / 搜索框）面积小，一份整幅环的
	// 掩码最省（1 次 FillPathConicGradient）；**大表面**（抽屉面板整幅、视频
	// 信息栏）改走 `paintPlayerRimDirectional`：同一圈环拆成 8 块，掩码从
	// 「整幅 W×H」降到「周长×1px」——2560×1400 面板实测整幅环 +70ms/帧、
	// 拆块 +0ms（噪声内），见 playerRimConicMaxArea 的表。
	// 为什么不用旧的四边线性近似：它把最亮点放在**正上沿**（白 .85）、圆角处
	// 整段不画，与原版 conic 的左上亮相**反**（见
	// TestPlayerRimLinearApproximationPutLightOnTop、TestPlayerRimPathConicMatchesTrueRing）。
	if r.W*r.H <= playerRimConicMaxArea {
		paintPlayerRimConicFn(p, r, radius, opacity)
		return
	}
	playerRimDirectionalFn(p, r, radius, opacity)
}

// paintPlayerRimConic 用路径 + conic 渐变填充画出 1px 聚光环。
func paintPlayerRimConic(p *ui.Painter, r ui.Rect, radius, opacity float32) {
	path := rimRingPath(r, radius, 1)
	if path.Bounds().W <= 0 || path.Bounds().H <= 0 {
		return
	}
	p.FillPathConicGradient(&path, ui.ConicGradient{
		Stops:  playerRimConicStops(opacity),
		Center: playerRimConicCenter,
		Angle:  playerRimConicAngle,
	})
}

// paintPlayerRimConicFn 是 conic 描边绘制的入口（测试可换桩关掉做反证）。
var paintPlayerRimConicFn = paintPlayerRimConic

// playerRimConicMaxArea 是「整幅环一次填」的面积上限（DIP²）。
//
// 两条画法的**颜色逐像素相同**（都按真 conic 的角度取色），差别只在掩码：
//
//   - 整幅环（`paintPlayerRimConic`）：一条环形路径 ⇒ **一份 W×H 的 α 掩码**，
//     光栅成本与面积成正比，1 次 `FillPathConicGradient`；
//   - 拆块（`paintPlayerRimDirectional`）：同一圈环按几何拆成 8 块（4 直边 +
//     4 圆角扇区）⇒ 掩码只有「周长×1px」，9 次 `FillPathConicGradient`（每次
//     仍是一份小掩码 + 一次 conic 采样）。
//
// 小控件（按钮 / 胶囊 / tab / 搜索框，面积 ≤ 2 万 DIP²，最大也就 200×36=7200）
// 整幅环的掩码本来就只有几千像素，一次 op 比 9 次 op 划算；大表面（抽屉面板
// 整幅、视频信息栏，几十万 DIP²）整幅环的掩码涨到几十万像素，拆块几乎免费。
//
// 实测（无头软渲染，整帧含 1 块背景盒；每帧换 0.25px 偏移 ⇒ 掩码 key 变、
// 缓存不命中，即动画时的最坏情况）：
//
//	1200×800  none 13.67ms  拆块 +1.17ms   整幅环 +15.45ms（13× 拆块）
//	2560×1400 none 38.87ms  拆块 -0.00ms   整幅环 +70.25ms
//
// 即：拆块的成本落在整帧噪声里，整幅环在大面板上每帧多花 ~70ms（4 个刷新周期）。
// 这替代了 2026-10-23…10-29 记的「定向带 1.54ms vs 真 conic 6.15ms、色差 ≤3%」
// 那张表 —— 当时的「定向带」是 12px 采样的线性近似（色差、圆角缺口都在），现在
// 的拆块画法把近似彻底去掉，且仍是两条里便宜的那条。
const playerRimConicMaxArea = 20000

// playerChromaticWarm / Cool 是 --liquid-chromatic 的暖/冷色散边颜色
// （原版 globals.css:996 的 `0 0.5px 0 rgba(255,250,240,.5)` /
// `0 -0.5px 0 rgba(200,220,240,.2)`）。声明成 var 便于测试换桩反证。
//
// 注意 ui.RGBA 的 alpha 是 **0..1 的浮点**（`ui.RGBA(255,250,240,0.5)` →
// A=128），不是 0..255 的字节。此前这里误传了字节值 128 / 51，被
// `alphaByte` 判成 `a >= 1` 一律钳成 **255** —— 两条色散边于是以**满不透明**
// 画出：`p.Fill` 一条 `rgb(200,220,240)` / `rgb(255,250,240)` 的实色 1px 直线，
// 盖在元素边缘上。这正是用户 2026-10-18 ①「很多按钮的上下边有**带颜色的线条**，
// 超出了圆角的范围……抽屉顶部的圆角上方也有一个**直角边的虚线细线**」的根因：
// 原版那两条是 `box-shadow`，只有 .5 / .2 的透明度，肉眼是「紧贴边缘的一线
// 极淡暖/冷色」；画成满不透明就成了一条扎眼的实色描边（还是直角直线）。
// 圆的裁切（见 paintPlayerChromatic）此前已经补上，但色值本身才是主因。
var (
	playerChromaticWarm = func() style.Color { return style.Hex("#fffaf0").Alpha(0.5) } // rgba(255,250,240,.5)
	playerChromaticCool = func() style.Color { return style.Hex("#c8dcf0").Alpha(0.2) } // rgba(200,220,240,.2)
)

// paintPlayerChromatic 画 --liquid-chromatic 的亚像素色散边：一个 0.5px 的暖
// （米白）描边**下偏**、一个 0.5px 的冷（冷蓝）描边**上偏**（原版 ::after 的
// `box-shadow: 0 0.5px 0 warm, 0 -0.5px 0 cool`）。框架的 Fill 吸附到设备像素，
// 画不出半像素；用「整 1px 带 × 半不透明度」近似 —— 观感上是紧贴边缘、比主描边
// 更暗的一线暖/冷色，落在元素外侧（box-shadow 不带 spread、偏移半像素时只在
// 边缘外露出那半条）。裁到 r 的圆角外一圈。
func paintPlayerChromatic(p *ui.Painter, r ui.Rect, radius, opacity float32) {
	if r.W < 2 || r.H < 2 {
		return
	}
	if radius < 0 {
		radius = 0
	}
	// 暖边在下缘外 0.5px、冷边在上缘外 0.5px。原版这两条是 box-shadow：形状
	// 是**元素自己的圆角矩形平移半像素**，只从边缘外露出半条，因此**必然跟着
	// 圆角弯曲**。此前直接画两条横贯整宽的 1px 直线（不裁圆角），在四个圆角处
	// 就成了一条超出圆角范围的直角色线（用户报「上下边的彩色线条超出圆角范围」）。
	//
	// 这里两件事一起做，缺一件都还会留一小截直线：
	//
	//	1. 带只画到两端**切点**（元素底/顶边的平直段就是 [x+radius, x+W-radius]）。
	//	   只裁圆角是不够的：外扩 1px 的圆角矩形在带所在那一行的弧上要到
	//	   x + radius - √(2·radius) 处才交，比切点还要外 ~3px，看起来就是「线
	//	   从圆角里探出一小截」（用户 2026-11-10 报「搜索栏 / 播放键底部多一条
	//	   高光线，还超出两端圆角」；GPU 裁剪是硬边的 Linux/Windows 上尤其明显，
	//	   macOS 的掩码带抗锯齿，同一几何看着才不那么扎眼）。
	//	2. 裁剪改成「只向两端各外 1px、半径不变」：这样带所在的行正是扩出矩形的
	//	   首/末行，两端落在圆心（= 元素的切点）上；就算某个渲染后端把圆角裁剪
	//	   退化成矩形，带本身也已经窄到切点以内。
	x0, x1 := r.X+radius, r.X+r.W-radius
	if x1-x0 < 1 {
		x0, x1 = r.X, r.X+r.W
	}
	// 两条带还要跟着 `::after` 的 opacity 缩放（见 paintPlayerRim 的调用点）：
	// 不缩放就等于把 0.5px 的 box-shadow 按**满不透明**画成一条 1px 白线 ——
	// 工具键本该是 52%、搜索框常态 50%，于是浅色下那条「底部高光线」看着就是
	// 凭空多出来的一条实线（用户 2026-11-10 第二轮反馈）。
	warm := scaleAlpha(playerChromaticWarm(), opacity*chromaticHalfPixel)
	cool := scaleAlpha(playerChromaticCool(), opacity*chromaticHalfPixel)
	p.Clip(ui.Rect{X: r.X, Y: r.Y - 1, W: r.W, H: r.H + 2}, radius, func() {
		p.Fill(ui.Rect{X: x0, Y: r.Y + r.H, W: x1 - x0, H: 1}, warm, 0)
		p.Fill(ui.Rect{X: x0, Y: r.Y - 1, W: x1 - x0, H: 1}, cool, 0)
	})
}

// chromaticHalfPixel 是「框架画不出半像素」的补偿系数。
//
// 原版那两条是 box-shadow 的半像素偏移（`0 0.5px 0` / `0 -0.5px 0`）：露出一条
// **半个像素**高的边，也就是约一半的曝光量。原生版只能画整 1px 带，所以 alpha
// 要乘这个系数 —— 不乘就是按双倍亮度画出去，浅色下就是用户 2026-11-10 两轮都
// 提到的「底部多出来一条很突兀的高光线」。2× 屏上按设备像素看会比原版略淡
// 一点（原版那 0.5px 在 2× 屏正好是一整颗设备像素），但绝不会比原版更亮。
const chromaticHalfPixel = 0.5

// scaleAlpha 把颜色的不透明度按 f（0..1）缩放，用于「同一条令牌跟着宿主
// `::after` 的 opacity 一起淡」的场合（色散边 / 玻璃洗光等）。
func scaleAlpha(c style.Color, f float32) style.Color {
	if f >= 1 {
		return c
	}
	if f < 0 {
		f = 0
	}
	c.A = uint8(float32(c.A)*f + 0.5)
	return c
}

// paintPlayerChromaticFn 是视图取色散边绘制的入口（测试可换桩关掉做反证）。
var paintPlayerChromaticFn = paintPlayerChromatic

// playerRimOpacityFn 是视图取整圈 opacity 的入口（测试可换桩关掉描边做反证）。
var playerRimOpacityFn = playerRimOpacity
