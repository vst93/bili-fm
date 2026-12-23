package view

import (
	"image"
	"math"
	"sync"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// ---------------------------------------------------------------- `::before` 的玻璃光泽
//
// 原版每颗 `#player .player-button::before` 除了纯色 `background-color` 之外，
// 还铺一条 `background-image`。它随（浅色/烟熏玻璃）×（工具键/播放键）×
// （播放态/悬停）×（主窗/迷你窗）切换：
//
//	浅色通用（含暂停的播放键）--glass-sheen-static：
//	  radial-gradient(140% 80% at 22% -5%, rgba(255,255,255,.24), transparent 48%),
//	  linear-gradient(170deg, rgba(255,255,255,.07), rgba(255,255,255,.015) 35%, transparent 60%)
//	烟熏玻璃（深色）          --player-sheen：
//	  radial-gradient(120% 90% at 18% -20%, rgba(255,255,255,.2), transparent 48%),
//	  linear-gradient(170deg, rgba(255,255,255,.055), transparent 56%)
//	主窗播放键（浅色·播放中）  radial(100% 76% at 30% 0%, 白 .78, transparent 58%) +
//	                          linear(145deg, rgba(14,165,233,.06), rgba(125,211,252,.03))
//	  （悬停时抬到白 .86 / 天蓝 .08/.04）
//	迷你窗播放键（浅色）      radial(100% 76% at 30% 0%, 白 .8, transparent 58%) +
//	                          linear(165deg, rgba(14,165,233,.12), rgba(125,211,252,.06))
//
// 此前原生版只在烟熏玻璃时段画了 --player-sheen，浅色键面比原版平一档——本轮
// 把浅色那套也接上，并按层叠把播放键 / 迷你窗的专属渐变一并区分。
//
// mygo 没有径向渐变接口（见 bloom.go），所以整条 background-image 在这里按像素
// 算成一张位图，每条渐变进程内只烘焙一次（渐变按盒比例定义，与按钮尺寸无关，
// 画时拉伸即可）。列表靠前的径向在上层，按 source-over 合成到线性层上。
const (
	// playerSheenSide 是烘焙的边长基准：方形盒与近方盒（短边算出来 ≥
	// sheenMinShort）都烘成 128×128。
	playerSheenSide = 128

	// sheenMinShort 是短边的最低烘焙像素数。sheen 的线性层角度是设备空间
	// 固定值，靠「位图宽高比 == 盒宽高比」才不被拉偏；宽扁盒（选集胶囊 /
	// 搜索框）按 128 长边算出的短边只有 15–20px，拉伸回盒时行采样量化会
	// 在浅色渐变里留下可见的条带（实测峰值预乘差 24）。短边低于这个值时，
	// 按宽高比把长边一起放大，直到短边够采样。
	sheenMinShort = 48

	// sheenMaxLong 是放大后的长边上限：把短边抬到 sheenMinShort 会让极扁
	// 的盒把长边放到几千像素，这里封顶（此时宽高比仍按盒保持），保证缓存
	// 与内存有界。
	sheenMaxLong = 512

	// sheenBakeCacheMax 是**单条** sheen 的位图缓存上限。播放栏本体的宽度
	// 跟着窗口走：拖拽改窗口大小时每 1px 宽度就是一个新尺寸，按宽高比烘的
	// 位图（512×29 约 59KB）不封顶的话一次拖拽能攒下上千张。这里到上限就
	// 整表清空重来 —— 只是缓存，重烘一张（512×29 的逐像素插值）< 0.2ms。
	sheenBakeCacheMax = 64
)

// sheenStop 是线性渐变的一个色停（At 是 0..1 的位置）。
type sheenStop struct {
	At  float32
	Col style.Color
}

// sheenSpec 描述一条 `::before` 的 background-image：一条可选的径向层 + 一条
// 可选的线性层（径向在上）。几何全部相对盒宽/高表示，与 CSS 的百分比写法对应。
// Background 是 ::before 的 background-color（透明则不铺底色）。
type sheenSpec struct {
	Background                style.Color // ::before 的 background-color（ui.Transparent 则不铺）
	Radial                    bool
	RCX, RCY, RRX, RRY, RStop float32
	RCol                      style.Color

	Linear bool
	LAngle float32
	LStops []sheenStop
}

var (
	// 浅色通用（原版 --glass-sheen-static）。
	sheenGlass = sheenSpec{
		Radial: true, RCX: 0.22, RCY: -0.05, RRX: 1.40, RRY: 0.80, RStop: 0.48,
		RCol:   style.Hex("#ffffff").Alpha(0.24),
		Linear: true, LAngle: 170,
		LStops: []sheenStop{
			{At: 0, Col: style.Hex("#ffffff").Alpha(0.07)},
			{At: 0.35, Col: style.Hex("#ffffff").Alpha(0.015)},
			{At: 0.60, Col: style.Transparent},
		},
	}
	// 烟熏玻璃（深色，原版 --player-sheen）。
	sheenDark = sheenSpec{
		Radial: true, RCX: 0.18, RCY: -0.20, RRX: 1.20, RRY: 0.90, RStop: 0.48,
		RCol:   style.Hex("#ffffff").Alpha(0.20),
		Linear: true, LAngle: 170,
		LStops: []sheenStop{
			{At: 0, Col: style.Hex("#ffffff").Alpha(0.055)},
			{At: 0.56, Col: style.Transparent},
		},
	}
	// 主窗播放键·浅色·播放中。
	sheenPlay = sheenSpec{
		Radial: true, RCX: 0.30, RCY: 0, RRX: 1.00, RRY: 0.76, RStop: 0.58,
		RCol:   style.Hex("#ffffff").Alpha(0.78),
		Linear: true, LAngle: 145,
		LStops: []sheenStop{
			{At: 0, Col: style.Hex("#0ea5e9").Alpha(0.06)},
			{At: 1, Col: style.Hex("#7dd3fc").Alpha(0.03)},
		},
	}
	// 主窗播放键·浅色·播放中且悬停（比常态再亮一档）。
	sheenPlayHover = sheenSpec{
		Radial: true, RCX: 0.30, RCY: 0, RRX: 1.00, RRY: 0.76, RStop: 0.58,
		RCol:   style.Hex("#ffffff").Alpha(0.86),
		Linear: true, LAngle: 145,
		LStops: []sheenStop{
			{At: 0, Col: style.Hex("#0ea5e9").Alpha(0.08)},
			{At: 1, Col: style.Hex("#7dd3fc").Alpha(0.04)},
		},
	}
	// 迷你窗播放键·浅色（原版 body.mini-mode 规则）。
	sheenMiniPlay = sheenSpec{
		Background: style.Hex("#bae6fd").Alpha(0.35),
		Radial:     true, RCX: 0.30, RCY: 0, RRX: 1.00, RRY: 0.76, RStop: 0.58,
		RCol:   style.Hex("#ffffff").Alpha(0.80),
		Linear: true, LAngle: 165,
		LStops: []sheenStop{
			{At: 0, Col: style.Hex("#0ea5e9").Alpha(0.12)},
			{At: 1, Col: style.Hex("#7dd3fc").Alpha(0.06)},
		},
	}
)

// sheenBaked 是一条 sheen 的位图缓存。正方形那张（`bitmap()`）进程内共用一张；
// 非正方形按盒的宽高比另烘一张，`bitmapFor` 里按尺寸缓存。
type sheenBaked struct {
	spec sheenSpec
	once sync.Once
	bmp  *ui.Bitmap

	mu    sync.Mutex
	byBox map[[2]int]*ui.Bitmap
}

func (s *sheenBaked) bitmap() *ui.Bitmap {
	s.once.Do(func() {
		s.bmp = ui.NewBitmap(sheenPixels(s.spec, playerSheenSide, playerSheenSide))
	})
	return s.bmp
}

// sheenBakeSize 按目标盒的宽高比给出烘焙尺寸。基准是长边 128（playerSheenSide）：
// 短边按比例算出来若 ≥ sheenMinShort 就直接用 128×短边；否则按宽高比把长边
// 一起放大到「短边 = sheenMinShort」为止（长边封顶 sheenMaxLong）。两种情况
// 下 w/h 都等于盒的宽高比，把位图拉伸回盒时线性渐变的角度与 CSS 一致。
//
// 为什么必须按宽高比烘：sheen 的径向层按盒的百分比定义（RRX/RRY 是盒宽/盒高的
// 倍数），等比拉伸后与 CSS 完全一致；但线性层的角度（LAngle）是**设备空间**
// 固定值，把一张正方形位图非等比拉到一个宽盒上，线性层的角度就跟着被拉偏了
// （实测 300×36 的胶囊上，预乘通道平均差 ~9.5、峰值 ~48，按比例烘后降到
// ~2.4 / ~24）。
//
// 为什么还要抬短边：宽扁盒按 128 长边算出的短边只有 15–20px（300×36 → 128×15），
// 线性层沿盒高每 2–3 个设备像素才换一次采样，拉伸回盒就是可见的行采样条带。
// 把短边抬到 sheenMinShort（48）后，四条真实盒的峰值预乘差从 24 降到 8。
func sheenBakeSize(boxW, boxH float32) (int, int) {
	if !(boxW > 0) || !(boxH > 0) {
		return playerSheenSide, playerSheenSide
	}
	long, short := boxW, boxH
	vertical := boxH > boxW
	if vertical {
		long, short = boxH, boxW
	}
	lw := float64(playerSheenSide)
	sw := lw * float64(short) / float64(long)
	if sw < float64(sheenMinShort) {
		lw = float64(sheenMinShort) * float64(long) / float64(short)
		if lw > float64(sheenMaxLong) {
			lw = float64(sheenMaxLong)
		}
		sw = lw * float64(short) / float64(long)
	}
	li, si := sheenBakeDim(lw), sheenBakeDim(sw)
	if vertical {
		return si, li
	}
	return li, si
}

// sheenBakeDim 把一个烘焙边长夹到 [1, sheenMaxLong]（四舍五入到整数）。
func sheenBakeDim(v float64) int {
	n := int(math.Round(v))
	if n < 1 {
		n = 1
	}
	if n > sheenMaxLong {
		n = sheenMaxLong
	}
	return n
}

// bitmapFor 返回这条 sheen 铺在 boxW×boxH 的盒上时该用的位图：正方形盒直接用
// 共用那张，其余按宽高比烘一张并缓存（同尺寸只烘一次）。
func (s *sheenBaked) bitmapFor(boxW, boxH float32) *ui.Bitmap {
	w, h := sheenBakeSize(boxW, boxH)
	if w == playerSheenSide && h == playerSheenSide {
		return s.bitmap()
	}
	key := [2]int{w, h}
	s.mu.Lock()
	defer s.mu.Unlock()
	if b, ok := s.byBox[key]; ok {
		return b
	}
	if len(s.byBox) >= sheenBakeCacheMax {
		// 宽高比随窗口尺寸连续变化（播放栏本体），缓存必须封顶：清空重来，
		// 比按 LRU 淘汰简单且够用（同尺寸下一帧只会再烘一次）。
		s.byBox = nil
	}
	b := ui.NewBitmap(sheenPixels(s.spec, w, h))
	if s.byBox == nil {
		s.byBox = make(map[[2]int]*ui.Bitmap)
	}
	s.byBox[key] = b
	return b
}

var (
	sheenGlassBaked     = &sheenBaked{spec: sheenGlass}
	sheenDarkBaked      = &sheenBaked{spec: sheenDark}
	sheenPlayBaked      = &sheenBaked{spec: sheenPlay}
	sheenPlayHoverBaked = &sheenBaked{spec: sheenPlayHover}
	sheenMiniPlayBaked  = &sheenBaked{spec: sheenMiniPlay}
)

// playerSheenBitmap 返回深色 --player-sheen 的位图（历史入口，测试沿用）。
func playerSheenBitmap() *ui.Bitmap { return sheenDarkBaked.bitmap() }

// playerSheenPixels 把深色 --player-sheen 算成一张位图（历史入口，测试沿用）。
func playerSheenPixels(w, h int) *image.NRGBA { return sheenPixels(sheenDark, w, h) }

// premulScaled 把颜色按 alpha 系数 f 缩放后转成预乘 alpha 的 RGBA（各分量 0..1）。
func premulScaled(c style.Color, f float32) (r, g, b, a float32) {
	a = float32(c.A) / 255 * f
	return float32(c.R) / 255 * a, float32(c.G) / 255 * a, float32(c.B) / 255 * a, a
}

// sheenStopsAt 在色停序列上按 CSS 的预乘 alpha 规则插值，返回预乘 RGBA。
func sheenStopsAt(stops []sheenStop, t float32) (r, g, b, a float32) {
	if len(stops) == 0 {
		return 0, 0, 0, 0
	}
	if t <= stops[0].At {
		return premulScaled(stops[0].Col, 1)
	}
	for i := 1; i < len(stops); i++ {
		if t <= stops[i].At {
			span := stops[i].At - stops[i-1].At
			f := float32(0)
			if span > 0 {
				f = (t - stops[i-1].At) / span
			}
			r0, g0, b0, a0 := premulScaled(stops[i-1].Col, 1)
			r1, g1, b1, a1 := premulScaled(stops[i].Col, 1)
			return r0 + (r1-r0)*f, g0 + (g1-g0)*f, b0 + (b1-b0)*f, a0 + (a1-a0)*f
		}
	}
	return premulScaled(stops[len(stops)-1].Col, 1)
}

// sheenPixels 把一条 sheenSpec 算成一张 NRGBA 位图。几何与 CSS 一致：径向是
// 「椭圆尺寸 RRX×RRY、中心 (RCX,RCY)、RStop 处淡到透明」；线性沿 LAngle（与
// mygo 的 LinearGradient 同约定：0° 朝上、90° 向右）按色停插值。径向层在上，
// 按 source-over 合成到线性层上。
func sheenPixels(spec sheenSpec, w, h int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	if w <= 0 || h <= 0 {
		return img
	}
	fw, fh := float32(w), float32(h)
	la := spec.LAngle * math.Pi / 180
	ldx, ldy := float32(math.Sin(float64(la))), float32(-math.Cos(float64(la)))
	lhalf := (abs32(fw*ldx) + abs32(fh*ldy)) / 2
	lx0, ly0 := fw/2-ldx*lhalf, fh/2-ldy*lhalf
	// ::before 的 background-color 底色（原版 sheenMiniPlay 有 rgba(186,230,253,.35)）。
	bgA := float32(spec.Background.A) / 255
	bgR := float32(spec.Background.R) / 255 * bgA
	bgG := float32(spec.Background.G) / 255 * bgA
	bgB := float32(spec.Background.B) / 255 * bgA
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			px, py := float32(x)+0.5, float32(y)+0.5
			// 线性层（底层）。
			var lr, lg, lb, lalpha float32
			if spec.Linear && len(spec.LStops) > 0 {
				lt := float32(0)
				if lhalf > 0 {
					lt = ((px-lx0)*ldx + (py-ly0)*ldy) / (2 * lhalf)
				}
				lr, lg, lb, lalpha = sheenStopsAt(spec.LStops, lt)
			}
			// 径向层（上层）。
			var rr, rg, rb, ralpha float32
			if spec.Radial && spec.RStop > 0 {
				rdx := (px - spec.RCX*fw) / (spec.RRX * fw)
				rdy := (py - spec.RCY*fh) / (spec.RRY * fh)
				rd := float32(math.Hypot(float64(rdx), float64(rdy)))
				if rd < spec.RStop {
					rr, rg, rb, ralpha = premulScaled(spec.RCol, 1-rd/spec.RStop)
				}
			}
			// 径向 over 线性（预乘合成），再 over background-color 底色。
			a := ralpha + lalpha*(1-ralpha)
			i := img.PixOffset(x, y)
			if a > 0 {
				pr := (rr + lr*(1-ralpha)) / a
				pg := (rg + lg*(1-ralpha)) / a
				pb := (rb + lb*(1-ralpha)) / a
				img.Pix[i+0], img.Pix[i+1], img.Pix[i+2] = to8(pr), to8(pg), to8(pb)
			}
			// 合成 over 底色。
			alpha := a + bgA*(1-a)
			if alpha > 0 {
				cr := float32(img.Pix[i+0]) / 255
				cg := float32(img.Pix[i+1]) / 255
				cb := float32(img.Pix[i+2]) / 255
				dr := (cr*a + bgR*(1-a)) / alpha
				dg := (cg*a + bgG*(1-a)) / alpha
				db := (cb*a + bgB*(1-a)) / alpha
				img.Pix[i+0], img.Pix[i+1], img.Pix[i+2] = to8(dr), to8(dg), to8(db)
			} else {
				img.Pix[i+0], img.Pix[i+1], img.Pix[i+2] = to8(bgR), to8(bgG), to8(bgB)
			}
			img.Pix[i+3] = to8(alpha)
		}
	}
	return img
}

// playerSheenKind 区分 `::before` 上该铺哪一条 background-image。
type playerSheenKind int

const (
	sheenKindStatic   playerSheenKind = iota // 工具键 / 静音键 / 暂停的播放键
	sheenKindPlay                            // 主窗播放键
	sheenKindMiniPlay                        // 迷你窗播放键
)

// playerSheenFor 解析某颗按钮这一帧的 `::before` 光泽，对齐原版 background-image
// 在（浅色/深色）×（工具/播放/mini）×（播放态/悬停）之间的层叠结果。
func playerSheenFor(kind playerSheenKind, dark, playing, hovered bool) *sheenBaked {
	// 播放键的 hover 规则（暂停 :hover 1,3,1 / 播放中 [data-playing]:hover 1,4,1）
	// 在浅色与深色下都盖过基态，mini 也一样——悬停时按主窗播放键的 hover 光泽走。
	if kind == sheenKindPlay || kind == sheenKindMiniPlay {
		if hovered {
			if playing {
				return sheenPlayHoverBaked
			}
			return sheenGlassBaked
		}
	}
	if dark {
		// 烟熏玻璃时段 `#player .player-button::before`（1,2,2）统一铺 --player-sheen。
		return sheenDarkBaked
	}
	switch kind {
	case sheenKindMiniPlay:
		// mini 规则 (1,2,2) 盖过 [data-playing] 与 :not([data-playing])，浅色下
		// 与播放态无关，恒用 mini 专属渐变。
		return sheenMiniPlayBaked
	case sheenKindPlay:
		if playing {
			return sheenPlayBaked
		}
	}
	return sheenGlassBaked
}

// playerSheenForTheme 是 playerSheenFor 的视图入口：除时段 / 键族 / 播放态 / 悬停
// 外，还接受「减少透明度」。原版在 `@media (prefers-reduced-transparency: reduce)`
// 下把键面 `::before` 的 `background-image` 整条撤掉（`background-color: …;
// background-image: none`，通用规则 (1,3,2) 盖过所有键自己的光泽），所以那里
// 恒返回 nil——不铺任何 ::before 光泽。拆出来是为了让纯函数 playerSheenFor
// 保持五参、测试不动。
func playerSheenForTheme(t Theme, kind playerSheenKind, playing, hovered bool) *sheenBaked {
	if t.ReducedTransparency {
		return nil
	}
	if t.Mode == "dark" {
		return sheenDarkBaked
	}
	return playerSheenFor(kind, t.Dark, playing, hovered)
}

// playerSheenPaint 是视图画 sheen 的入口（测试可换桩关掉做反证）。
var playerSheenPaint = paintPlayerSheen

// paintPlayerSheen 把 sheen 位图裁到按钮圆角内、拉满整个矩形。
func paintPlayerSheen(p *ui.Painter, r ui.Rect, radius float32, bmp *ui.Bitmap) {
	if r.W < 2 || r.H < 2 || bmp == nil {
		return
	}
	p.Clip(r, radius, func() {
		p.Image(bmp, r, ui.FillBox)
	})
}

// paintBakedSheen 是各组件铺 sheen 的入口：按目标盒的宽高比取位图（bitmapFor）
// 再交给 paintPlayerSheen 画。正方形盒与旧行为逐字节相同，非正方形盒不再把线性
// 层的角度拉偏。
func paintBakedSheen(p *ui.Painter, r ui.Rect, radius float32, baked *sheenBaked) {
	if baked == nil {
		return
	}
	playerSheenPaint(p, r, radius, baked.bitmapFor(r.W, r.H))
}

// playerRim 把 `::before` 的玻璃光泽（按时段/键族/播放态选一条）与 `::after` 的
// 聚光描边接在按钮上，都画在 1px 边框之上、图标之下。radius 必须与按钮自己的
// 圆角一致，否则描边会离边框错位。整圈 opacity 由 playerRimOpacityFn 按
// （dark, tool）给出；sheen 由 playerSheenForTheme 按（时段偏好 + kind + 播放态 +
// 悬停）给出（减少透明度下不铺 ::before 光泽）。
func playerRim(t Theme, b ui.Element, radius float32, tool bool, kind playerSheenKind, playing, hovered bool) ui.Element {
	// 原版 `#player .player-button:focus-visible`（含迷你窗的同一批键）：
	// `outline: 2px solid var(--studio-blue); outline-offset: 2px`。聚光描边
	// 与它互不影响（一个是 ::after、一个是 outline），所以无条件接线。
	b = focusOutline(b, radius, focusStudio)
	opacity := playerRimOpacityFn(t.Dark, tool)
	sheen := playerSheenForTheme(t, kind, playing, hovered)
	if opacity <= 0 && sheen == nil {
		return b
	}
	return b.Draw(func(p *ui.Painter, r ui.Rect) {
		if sheen != nil {
			paintBakedSheen(p, r, radius, sheen)
		}
		if opacity > 0 {
			paintPlayerRim(p, r, radius, opacity)
		}
	})
}

// playerRimLive 是播放键聚光的静默悬停版本：sheen 随 hover 信号在
// Draw 里选择（播放键浅色悬停会换一条光泽），由 Effect 请求重绘，不重建岛。
func playerRimLive(t Theme, b ui.Element, radius float32, tool bool, kind playerSheenKind, playing bool, hov *ui.Signal[bool]) ui.Element {
	b = focusOutline(b, radius, focusStudio)
	opacity := playerRimOpacityFn(t.Dark, tool)
	b = b.Draw(func(p *ui.Painter, r ui.Rect) {
		hovered := false
		if hov != nil {
			hovered = hov.Peek()
		}
		if sheen := playerSheenForTheme(t, kind, playing, hovered); sheen != nil {
			paintBakedSheen(p, r, radius, sheen)
		}
		if opacity > 0 {
			paintPlayerRim(p, r, radius, opacity)
		}
	})
	if hov != nil {
		ui.Effect(func() {
			hov.Get()
			b.Repaint()
		})
	}
	return b
}

// 图标压印的白色不透明度（原版 svg 的 drop-shadow 颜色）。
const (
	playerIconShadowInk     = 0.70 // #player .player-button svg
	playerPlayIconShadowInk = 0.60 // #player .player-play-button svg
)

// playerIconShadowFn 是视图给图标挂压印的入口（测试可换桩做反证）。
var playerIconShadowFn = playerIconShadow

// playerIconShadow 给图标补原版 `filter: drop-shadow(...)` 的白色压印：在真图标
// 画出来之前，先在 (dx, dy) 处画一份白图标（paintFn 跑在图标之前）。白色副本被
// 真图标盖住，只从下缘露出约 1px 的白边。paintFn 在元素自己的 world 变换下绘制，
// 所以图标自身的 Translate（play 键的 translateX(.5px)）会一并作用到副本上，
// dx/dy 只需表达 drop-shadow 的偏移（play 与其余键都是 (0, 1)）。
// playerIconShadow 给图标画一道下移的同形压印（原版 `.player-button svg
// { filter: drop-shadow(0 1px 0 …) }`）。
//
// 注意：1.0 的元素只有一个 Draw，`Icon` 的字形就是画在它自己的 Draw 里；
// 直接 `icon.Draw(fn)` 会把字形**换掉**（只留白色压印）。所以这里合成一个
// Draw：先画白色压印、再画图标本身（ink 为图标墨色，由调用方传入）。
func playerIconShadow(b ui.Element, svg *ui.SVG, dx, dy, opacity float32, ink any) ui.Element {
	if opacity <= 0 || svg == nil {
		return b
	}
	inkFn, dynamic := ink.(func() style.Color)
	if !dynamic {
		c := ink.(style.Color)
		inkFn = func() style.Color { return c }
	}
	b = b.Draw(func(p *ui.Painter, r ui.Rect) {
		shadow := ui.Rect{X: r.X + dx, Y: r.Y + dy, W: r.W, H: r.H}
		shadowInk := style.Hex("#ffffff").Alpha(opacity)
		if p.Theme().Dark {
			shadowInk = style.Hex("#020914").Alpha(opacity * .35)
		}
		p.Icon(svg, shadow, shadowInk)
		p.Icon(svg, r, inkFn())
	})
	if dynamic {
		ui.Effect(func() {
			inkFn()
			b.Repaint()
		})
	}
	return b
}

// transport 是第 1 列（80px）：播放/暂停（42） + 下一集（32）。
// appPlayerBind 把主窗的播放栏绑到音频引擎：传输键走 App 的播放状态与
// Actions，设置类键走与视频窗共享的 PlayerSettings。视频窗那边是
// videochrome.go 的 videoPlayerBind —— 同一组 player*Items，两个绑定。
func (a *App) appPlayerBind() PlayerBarBind {
	a.PlayerSettings.Ensure()
	return PlayerBarBind{
		Theme:    a.Theme,
		Set:      &a.PlayerSettings,
		Playing:  a.Playing,
		Busy:     a.playerBusy(),
		OnPlay:   a.Act.TogglePlay,
		HasSrc:   a.hasSource(),
		Pos:      a.shownPos(),
		Dur:      a.Dur,
		Buffered: a.Buffered,
		// 稳态的进度文本与填充由进度信号驱动（心跳只重绘那几处，不重建整窗）。
		Live:      a.ensureProgress(),
		SeekValue: &a.SeekValue,
		OnSeek: func(sec float64) {
			if a.Act.Seek != nil {
				a.Act.Seek(sec)
			}
		},
		OnFrame: a.seekFrame,
		// 热力对齐用的进度条句柄：不绑就取不到轨道矩形（见 playerHeatPainter）。
		TimelineHandle: &a.progressHandle,
		Segments:       a.SponsorSegments,
		Chapters:       a.chapterMarks(),
		NextTip:        nextTip(),
		CanNext:        a.canNavigate(),
		OnNext:         a.Act.Next,
		ShowVolume:     a.ShowVolume,
		ShowSpeed:      a.ShowSpeed,
		OnVolumeKey: func() {
			a.ShowVolume = !a.ShowVolume
			a.ShowSpeed = false
		},
		OnSpeedKey: func() {
			a.ShowSpeed = !a.ShowSpeed
			a.ShowVolume = false
		},
		ShowPos: true, ShowDur: true, ShowNext: true, ShowEQ: true, ShowSponsor: true,
		Bubble: &a.seekBubbleState,
		Heat:   a.heatBarBind(),
	}
}

// seekFrame 是主窗进度条的状态机：拖动中停在目标值、seek 未落地时等、
// 松手后回落（progressPlan）。视频窗的 OnFrame 是直通播放器，两者共用
// playerTimeline 的输入接线，只有这一段不同。
func (a *App) seekFrame(in PlayerTimelineInput) (bool, float64) {
	if in.Held != a.wasHeld {
		a.SeekStableAt = time.Now() // 交接点：按下 / 松手
	}
	seek, next := progressPlan(progressInput{
		held:    in.Held,
		changed: in.Changed,
		cancel:  in.Cancel,
		busy:    a.SeekBusy,
		settle:  time.Since(a.SeekStableAt),
		pos:     a.Pos,
	}, a.SeekValue, a.wasHeld, seekSettle)
	a.SeekValue = next
	a.wasHeld = in.Held
	return seek, next
}

// chapterMarks 是进度条上的章节分界（0 秒那一条不画）。
func (a *App) chapterMarks() []float64 {
	var marks []float64
	for _, ch := range a.Chapters {
		if ch.From > 0 {
			marks = append(marks, ch.From)
		}
	}
	return marks
}

// shownPos 是进度条左侧时间该显示的位置：操作中显示滑块停的值，
// 其余时候显示真实播放位置。
func (a *App) shownPos() float64 {
	if a.wasHeld || a.SeekBusy {
		return a.SeekValue
	}
	return a.Pos
}

// playerTimeWeight 是原版 `#player .player-time` 的字重（600）。时间列要等宽
// 且比正文实一点：普通字重压在浅色玻璃上看着发虚。
const playerTimeWeight = 600

// timeText 是第 2 / 第 4 列（56px）的时间文本。
func (a *App) timeText(sec float64) { a.timeTextAt(sec, 11, 56) }

// timeTextAt 画一个时间标签：原版 .player-time 是 11px / 600 / 居中 /
// color var(--player-time-color)，mini 下字号收成 9px、列宽 44（其余不变）。
// 主窗与迷你窗共用，字重与颜色只有一处。
//
// 居中必须用 TextAlign(Center)，不是 .Center()：后者只是把**盒子**在父级里
// 摆到居中（justify/align），字号栅格里的文字仍然左对齐，于是同一列里的
// “1:05” 贴左、"1:23:45" 也贴左，看上去两端时间没有水平居中——原版靠
// `text-align: center` 让每一行文字在盒内居中。
//
// 行盒：原版 `#player .player-time { line-height: 18px }`（mini 覆写只改
// font-size 9px，行高仍是 18px）。行高比框架的自然行盒（11px≈17）**高**，
// 正是 LineHeight() 能放大的方向（linebox.go 的显式盒高 + 位移是为「压矮」
// 准备的，把字形推到半像素上会摊薄墨迹）；这里直接给行高倍数 18/字号。
func (a *App) timeTextAt(sec float64, size, width float32) {
	playerTimeText(a.Theme, sec, size, width)
}

// timeTextLive 是 timeTextAt 的信号驱动版（迷你窗用）：文案跟着进度信号变，
// 心跳不再整窗重建。
func (a *App) timeTextLive(sec func() float64, size, width float32) {
	playerTimeTextLive(a.Theme, sec, size, width)
}

// playerTimeInk 是 #player .player-time 的墨色，即原版
// `color: var(--player-time-color, #64748b)`：浅色时段该令牌未定义，落到兜底
// #64748b；烟熏玻璃时段定义为 rgba(51,65,85,.72)。拆成 var 便于测试换桩，
// 无头反证视图真的把按时段取的令牌送到两处时间文本（主窗 11px + mini 9px）。
var playerTimeInk = func(t Theme) style.Color { return t.PlayerTime }

// progress 是第 3 列（1fr）的可拖动进度条，上面叠广告段标记。
// seekSettle 是松手/seek 完成后滑块停在目标值、不跟随播放位置的时长。
const seekSettle = 250 * time.Millisecond

// thumbScaleAnim 是滑块 transform 过渡动画参数（原版
// `transition: transform 100ms ease`，globals.css:3277）。
var thumbScaleAnim = ui.Animation{
	Duration: 100 * time.Millisecond,
	Ease:     ui.CubicBezier(0.25, 0.1, 0.25, 1), // ease ≈ CSS ease
}

// progressDisabledOpacity 是进度条禁用态的目标 opacity（原版
// `#player input[type="range"]:disabled { opacity: 0.42; }`）。
// mygo 0.8.0 的 `DimDisabled(false)` 关掉框架对禁用节点的减半，这里就是最终值。
const progressDisabledOpacity = 0.42

// sponsorTolerance 是广告段标记与实际媒体时长的允许差（原版同名常量）。
const sponsorTolerance = 2.0

// playerHeatPainter 返回控件条上弹幕热力的绘制回调，交给栏的 Draw（在栏
// 底色之后、全部子元素之前）。主窗与视频窗共用这一份实现：数据（Points /
// On / Dur）来自各自的绑定，绘制只有 paintHeatBackdrop 一处。
//
// 几何只量一次：热力的横向范围是**进度条轨道**，不是整条栏。进度条是外层
// 24px 盒、轨道左右各内缩 timelineInset，且起点在第一列传输键 / 时间之后；
// 热力必须跟它同一段宽度（左右边界对齐），否则就是一条横跨整窗的背景带
// （用户 2026-11 报的「热力被拉成整个播放栏」）。轨道矩形只能从**已布局**
// 的进度条句柄上取（绑定里的 Track）；还没有布局时就不画 —— 退回整条栏宽
// 的那种「兜底」正是那次回归的成因。
func playerHeatPainter(h *PlayerHeatBind) func(*ui.Painter, ui.Rect) {
	if h == nil || !h.On || h.Dur <= 0 || len(h.Points) == 0 || h.Track == nil {
		return nil
	}
	points, dur, dark := h.Points, h.Dur, h.Dark
	version, seen, painted := h.Version, h.Seen, h.Painted
	return func(p *ui.Painter, r ui.Rect) {
		// 轨道句柄的 Bounds 在布局后才有效：保留式视图只构建一次，必须画时读，
		// 否则首次构建拿到的零矩形会让热力永远不画。
		track := ui.Rect{}
		if h.Track != nil {
			if b := h.Track.Bounds(); b.W > 0 {
				track = rangeTrackRect(b, timelineGeom)
			}
		}
		// 0.7.0 的局部重绘可能漏掉 Draw 里的热力层：数据版本一变就请一次
		// 整窗重绘，确保新热力画出来。版本不变时不做任何额外请求。
		if seen != nil && *seen != version {
			*seen = version
			p.AnimationFrame()
		}
		out := paintHeatBackdrop(p, r, track, points, dur, dark)
		if painted != nil {
			*painted = out
		}
	}
}

// heatBarBind 是主窗这一帧的热力绑定：只在主窗、开关打开、有数据与时长时
// 存在（迷你窗保持干净）。视频窗在 videochrome.go 里用同一份结构体装它自己
// 的进度条句柄与同一份热力数据。
func (a *App) heatBarBind() *PlayerHeatBind {
	if a.Mini || !a.HeatOn || a.Dur <= 0 || len(a.DanmakuHeat) == 0 {
		return nil
	}
	return &PlayerHeatBind{
		On:      true,
		Points:  a.DanmakuHeat,
		Dur:     a.Dur,
		Dark:    a.Theme.Dark,
		Track:   &a.progressHandle,
		Painted: &a.heatTrack,
		Version: a.HeatVersion,
		Seen:    &a.heatPainted,
	}
}

// heatBarTopInset 是热力面积距播放栏顶边的最小留白（DIP）。播放栏高
// 56：留 24 之后，面积最高只到进度条中线附近，不再顶到栏的描边和上方
// 的时间胶囊；它始终是一条贴底的背景带，而不是一张占满整栏的图表。
const heatBarTopInset = float32(24)

// heatEdge 是热力顶部轮廓的折线缓存；StrokePolyline 会立刻把点拷进
// painter 自己的缓冲，所以这条切片可以跨帧复用。
type heatEdge struct{ pts [][2]float32 }

var heatEdgePool = sync.Pool{New: func() any {
	return &heatEdge{pts: make([][2]float32, 0, 256)}
}}

// paintHeatBackdrop 把弹幕热力画成一条贴底的面积带：高度 = 该时刻的
// 弹幕密度，纯色填充 + 1px 顶边。返回值是实际画出的矩形（没有可画的轨道
// 时为零值），调用方拿它做布局几何断言（见 App.heatTrack）。
//
// 只有一个视觉：面积本身。此前面积按热度逐条变亮、再叠一条独立的折线，
// 看起来像「柱状图 + 折线图 + 热力图」三张图；现在面积用同一个 alpha，
// 顶边只是它的轮廓，不再单独画线。章节分界是另一回事，见 paintTimeline
// 的短刻线。
func paintHeatBackdrop(p *ui.Painter, r, track ui.Rect, points []HeatPoint, dur float64, dark bool) ui.Rect {
	if len(points) == 0 || r.H < 12 || dur <= 0 {
		return ui.Rect{}
	}
	// 深色播放栏会把青色面积吃掉；暗模式换成更亮的青，并抬高透明度。
	fillColor := style.Hex("#38bdf8")
	fillBase, fillGain := float32(0.022), float32(0.070)
	if dark {
		fillColor = style.Hex("#67e8f9")
		fillBase, fillGain = 0.045, 0.12
	}
	// 没有轨道矩形（进度条还没布局 / 这一帧没画）就**不画**：从前退回整条
	// 播放栏宽度，就是用户报的「热力被拉成整个播放栏」（进度条搬进共享
	// 控件条时漏了句柄绑定，这里就总是走那条兜底）。
	if track.W <= 0 {
		return ui.Rect{}
	}
	// 轨道夹进播放栏：两者本应重合，窗口缩放动画中间帧也不会画到栏外。
	x0 := max32(track.X, r.X)
	x1 := min32(track.X+track.W, r.X+r.W)
	if x1 <= x0 {
		return ui.Rect{}
	}
	track = ui.Rect{X: x0, Y: r.Y, W: x1 - x0, H: r.H}
	base := r.Y + r.H - 1
	height := r.H - heatBarTopInset - 1
	if height < 2 {
		height = r.H - 2
	}
	const step = float32(2)
	last := track.X + track.W
	// 先采样顶部轮廓：面积和它的顶边共用同一组点，避免两条曲线错位。
	edge := heatEdgePool.Get().(*heatEdge)
	defer heatEdgePool.Put(edge)
	pts := edge.pts[:0]
	pts = append(pts, [2]float32{track.X, base - height*clamp01(heatAt(points, 0))})
	for x := track.X + step; x < last; x += step {
		frac := clampF(float64((x-track.X)/track.W), 0, 1)
		v := clamp01(heatAt(points, frac))
		pts = append(pts, [2]float32{x, base - height*v})
	}
	pts = append(pts, [2]float32{last, base - height*clamp01(heatAt(points, 1))})
	edge.pts = pts

	// 面积用**等宽 2px 竖条**铺满：旧版就是这么画的，0.7.0 的局部重绘/
	// GPU 路径最稳；颜色用同一个 alpha（不再按热度逐条变亮），整块看起来
	// 是一张面积图，而不是一排深浅不一的柱子。高度仍由热度决定。
	fillAlpha := fillBase + fillGain*1.1
	for x := track.X; x < last; x += step {
		frac := clampF(float64((x-track.X)/track.W), 0, 1)
		v := clamp01(heatAt(points, frac))
		h := height * v
		if h <= 0.5 {
			continue
		}
		w := min32(step, last-x)
		p.Fill(ui.Rect{X: x, Y: base - h, W: w, H: h}, fillColor.Alpha(fillAlpha), 0)
	}
	// 顶边只是同一块面积的轮廓（不是第二组数据）。此前把轮廓整个去掉，
	// 面积太淡看起来像没开；保留一条 1px 的顶边让峰形清楚。
	edgeAlpha := float32(0.38)
	if dark {
		edgeAlpha = 0.55
	}
	p.StrokePolyline(pts, 1, fillColor.Alpha(edgeAlpha))
	return track
}

// paintTimeline 画进度条的轨道、已播进度与滑块。轨道与滑块的画法在
// rangeslider.go（与音量条共用），这里只多出缓冲区与广告段两层。
//
// 原版这套外观是纯 CSS（6px 轨道 + 1px 白边 + 青→蓝渐变填充 + 14px 玻璃
// 滑块），框架默认的 Slider 只有一条素色轨道，所以这里用 SliderBase + 自绘。
//
// 层序与原版的 z-index 一致：外投影 → 缓冲（z-index 0）→ 广告段（z-index 0，
// 在缓冲之上）→ 轨道本体（z-index 1）→ 滑块。缓冲与广告段都**不在**轨道底色
// 之上，而是透过半透明底色显出来（原版就是这么叠的）。
func max32(a, b float32) float32 {
	if a > b {
		return a
	}
	return b
}

// heatAt 在热力桶之间线性插值。
func heatAt(points []HeatPoint, frac float64) float32 {
	if len(points) == 0 {
		return 0
	}
	// HeatPoint.At 是秒，调用方给的 frac 是时间比例；拿不到总时长时
	// 用点索引近似（等价于把最后一个点视为结尾）。
	t := frac * float64(points[len(points)-1].At)
	lo, hi := 0, len(points)-1
	for lo < hi {
		mid := (lo + hi + 1) / 2
		if float64(points[mid].At) <= t {
			lo = mid
		} else {
			hi = mid - 1
		}
	}
	if lo >= len(points)-1 {
		return points[len(points)-1].Value
	}
	a, b := points[lo], points[lo+1]
	span := b.At - a.At
	if span <= 0 {
		return a.Value
	}
	r := float32((t - float64(a.At)) / float64(span))
	return a.Value + (b.Value-a.Value)*r
}

func paintTimeline(p *ui.Painter, r ui.Rect, rp rangePaint) {
	track := rangeTrackRect(r, rp.Geom)
	s := rangeSkinFor(rp.Dark, rp.Hovered)
	if rp.Skin != nil {
		s = *rp.Skin
	}
	paintRangeShadow(p, track, rp.Hovered, s)

	buffered := clamp01(rp.Buffered)
	// 缓冲层最先画：原版这一层 z-index 0，在轨道（z-index 1）之下，
	// 所以是透过 32% 白的轨道底色显出来的青→天蓝，而不是实色。
	if buffered > 0.001 {
		bw := track.W * buffered
		p.FillGradient(ui.Rect{X: track.X, Y: track.Y, W: bw, H: track.H}, ui.LinearGradient{
			From:  rp.bufferedFrom(),
			To:    rp.bufferedTo(),
			Angle: 90,
		}, track.H/2)
		// 缓冲末端的 1px 收尾标记（原版 .player-timeline-buffered::after）。
		p.Fill(ui.Rect{X: track.X + bw - 0.5, Y: track.Y, W: 1, H: track.H},
			rp.bufferedEdge(), 0)
	}
	// 章节分界：轨道顶端的 2px 小刻线。它不是弹幕热力（热力是播放栏
	// 底部那条面积带），画满整个轨道会被误读成另一组柱状数据。
	if rp.Dur > 0 {
		for _, at := range rp.ChapterMarks {
			frac := clampF(at/rp.Dur, 0, 1)
			x := track.X + track.W*float32(frac)
			p.Fill(ui.Rect{X: x, Y: track.Y, W: 1, H: min(2, track.H)},
				style.Hex("#ffffff").Alpha(0.55), 0)
		}
	}
	// 广告段标记：原版这一层是 z-index 0（在轨道 z-index 1 之下，但在缓冲层
	// 之上），所以红色是透过半透明轨道透出来的淡红，而不是压在轨道上的实红。
	if rp.Dur > 0 {
		for _, seg := range rp.Segs {
			if seg.VideoDuration > 0 && abs(seg.VideoDuration-rp.Dur) > sponsorTolerance {
				continue // 分段属于另一版视频，位置对不上，丢掉
			}
			lo := clampF(float64(seg.Start)/rp.Dur, 0, 1)
			hi := clampF(float64(seg.End)/rp.Dur, 0, 1)
			if hi <= lo {
				continue
			}
			x0 := track.X + track.W*float32(lo)
			x1 := track.X + track.W*float32(hi)
			p.Fill(ui.Rect{X: x0, Y: track.Y, W: x1 - x0, H: track.H},
				style.Hex("#f87171").Alpha(0.35), 0)
		}
	}

	paintRangeFill(p, track, rp.Frac, rp.Colors, s)
	if rp.HideIdleThumb && !rp.Hovered && !rp.Held {
		return
	}
	paintRangeThumb(p, rangeThumbX(track, rp.Geom, rp.Frac), r.Y+r.H/2, rp.Hovered, rp.Held, rp.ThumbScale, s)
}

// bufferedFrac 把「已预读的媒体秒数」换算成进度轨道的 0..1 比例。
func bufferedFrac(buffered, dur float64) float32 {
	if dur <= 0 || buffered <= 0 {
		return 0
	}
	return float32(clampF(buffered/dur, 0, 1))
}

// timelinePaint 收集进度条这一帧的绘制输入：悬停 / 拖动态取自框架的指针
// 状态（主窗与迷你窗各有一条进度条，两条共用同一套外观与状态机），
// 缓冲区比例与广告段数据取自 App。thumbScale 由调用方用 AnimateTo 过渡后
// 传入（原版 `transition: transform 100ms ease`）。
func (a *App) timelinePaint(s ui.Element, frac float32, held bool, thumbScale float32, hovered bool) rangePaint {
	var marks []float64
	for _, ch := range a.Chapters {
		if ch.From > 0 {
			marks = append(marks, ch.From)
		}
	}
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	return rangePaint{
		Frac:         frac,
		Buffered:     bufferedFrac(a.Buffered, a.Dur),
		Segs:         a.SponsorSegments,
		Dur:          a.Dur,
		ChapterMarks: marks,
		Hovered:      hovered,
		Held:         held,
		Dark:         a.Theme.Dark,
		Colors:       rangeColorsFor(a.Theme),
		Geom:         timelineGeom,
		ThumbScale:   thumbScale,
	}
}

// playerSlot 是播放栏的定宽列——原版 #player .player-controls 是
// grid-template-columns: 80px 56px 1fr 56px 34px 40px 34px 40px，
// 列宽由列容器决定，**里面按钮一律 32×32**（.player-button）。
// 返回列容器本身：音量 / 倍速弹层要挂在它上面当锚点。
// playerSlot 是控件条里的一列：宽 width、高 height（由键令牌给），build 在
// 其中建键。键居中放在列里，列宽与键宽一致时两键之间就正好是行间距。
func playerSlot(width, height float32, build func()) ui.Element {
	return ui.Box().Style(style.Width(width), style.Height(height), style.NoShrink(true), style.Align(style.Center), style.Justify(style.Center)).Children(build)
}

// volumeButton 是第 5 列（34px）：点开音量弹层。
// sponsorDotColor 把 SponsorBlock 状态映射成状态点颜色。
func sponsorDotColor(status string) style.Color {
	switch status {
	case "loading":
		return style.Hex("#f59e0b")
	case "ok":
		return style.Hex("#22c55e")
	case "error":
		return style.Hex("#ef4444")
	default:
		return style.Hex("#94a3b8")
	}
}
