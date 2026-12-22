package view

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/vst93/bili-fm/app/internal/imagecache"
)

// hasher 是岛 key 用的确定性 FNV-1a 混入器：只比较是否相等，不对外暴露，
// 不分配（字符串逐字节混）。
type hasher struct{ h uint64 }

func newHasher() *hasher { return &hasher{h: 14695981039346656037} }

func (h *hasher) u64(v uint64) {
	h.h ^= v
	h.h *= 1099511628211
}

func (h *hasher) i64(v int64)  { h.u64(uint64(v)) }
func (h *hasher) u32(v uint32) { h.u64(uint64(v)) }
func (h *hasher) i(v int)      { h.u64(uint64(v)) }
func (h *hasher) b(v bool) {
	if v {
		h.u64(1)
	} else {
		h.u64(0)
	}
}

func (h *hasher) f32(v float32) { h.u64(uint64(math.Float32bits(v))) }
func (h *hasher) f64(v float64) { h.u64(math.Float64bits(v)) }

func (h *hasher) str(s string) {
	h.i(len(s))
	for i := 0; i < len(s); i++ {
		h.h ^= uint64(s[i])
		h.h *= 1099511628211
	}
}

func (h *hasher) color(c style.Color) {
	h.u64(uint64(c.R) | uint64(c.G)<<8 | uint64(c.B)<<16 | uint64(c.A)<<24)
}

func (h *hasher) theme(t Theme) { h.u64(hashThemeValue(t)) }

func hashThemeValue(t Theme) uint64 {
	h := newHasher()
	h.str(t.Period.Name)
	h.f32(t.Period.Angle)
	h.i(len(t.Period.Stops))
	for _, s := range t.Period.Stops {
		h.f32(s.At)
		h.color(s.C)
	}
	h.str(t.Mode)
	h.f64(t.Transparency)
	h.b(t.Dark)
	h.color(t.Ink)
	h.color(t.Muted)
	h.color(t.Faint)
	h.color(t.Line)
	h.color(t.Glass)
	h.color(t.GlassHover)
	h.color(t.GlassActive)
	h.color(t.GlassBorder)
	h.color(t.GlassBorderBright)
	h.color(t.Highlight)
	h.color(t.LiquidBg)
	h.color(t.LiquidBgHover)
	h.color(t.LiquidBgActive)
	h.color(t.Panel)
	h.color(t.Soft)
	h.color(t.Blue)
	h.color(t.Mint)
	h.color(t.Rose)
	h.color(t.PlayerSurface)
	h.color(t.PlayerBorder)
	h.color(t.PlayerEdgeFade)
	h.color(t.PlayerButton)
	h.color(t.PlayerTime)
	h.b(t.HighContrast)
	h.b(t.ReducedTransparency)
	h.b(t.SystemDark)
	h.b(t.SystemKnown)
	h.color(t.PlayerTrackBorder)
	h.color(t.PlayerTrackRest)
	return h.h
}

func hashPrefs(p ui.Preferences) uint64 {
	h := newHasher()
	h.b(p.HighContrast)
	h.b(p.ReduceTransparency)
	h.b(p.ReduceMotion)
	h.b(p.AlwaysShowScrollbars)
	h.f32(p.TextScale)
	h.color(p.Accent)
	return h.h
}

func hashInfoPtr(i *Info) uint64 {
	h := newHasher()
	if i == nil {
		return h.h
	}
	h.i64(i.Aid)
	h.str(i.Bvid)
	h.i64(i.Cid)
	h.str(i.Title)
	h.str(i.Desc)
	h.str(i.Pic)
	h.i64(i.OwnerMid)
	h.str(i.OwnerName)
	h.str(i.OwnerFace)
	h.i64(i.Like)
	h.i64(i.Coin)
	h.i64(i.Favorite)
	h.i64(i.View)
	h.i(len(i.Parts))
	for _, p := range i.Parts {
		h.i64(p.Cid)
		h.i(p.Page)
		h.str(p.Part)
		h.i64(p.Duration)
		h.str(p.FirstFrame)
	}
	h.i(len(i.Staff))
	for _, s := range i.Staff {
		h.i64(s.Mid)
		h.str(s.Name)
		h.str(s.Title)
		h.str(s.Face)
	}
	return h.h
}

func hashTrackPtr(t *Track) uint64 {
	h := newHasher()
	if t == nil {
		return h.h
	}
	h.i64(t.Aid)
	h.str(t.Bvid)
	h.i64(t.Cid)
	h.str(t.Title)
	h.str(t.Up)
	h.str(t.Cover)
	h.i64(t.Duration)
	h.str(t.Part)
	h.str(t.FirstFrame)
	h.b(t.FromRadio)
	return h.h
}

// hashPlaylistsSummary 只看列表身份与条目数：主区 / 播放栏 / 弹窗只显示名字、
// 当前列表与「有没有歌」，不需要逐条内容（长播放列表上千条时每帧 key 求值
// 会把全部标题都 hash 一遍）。
func hashPlaylistsSummary(ps []Playlist) uint64 {
	h := newHasher()
	h.i(len(ps))
	for _, p := range ps {
		h.str(p.ID)
		h.str(p.Name)
		h.i(len(p.Items))
	}
	return h.h
}

func hashChapters(cs []Chapter) uint64 {
	h := newHasher()
	h.i(len(cs))
	for _, c := range cs {
		h.f64(c.From)
		h.f64(c.To)
		h.str(c.Title)
	}
	return h.h
}

func hashSegments(ss []Segment) uint64 {
	h := newHasher()
	h.i(len(ss))
	for _, s := range ss {
		h.f64(s.Start)
		h.f64(s.End)
		h.f64(s.VideoDuration)
	}
	return h.h
}

func hashHeat(ps []HeatPoint) uint64 {
	h := newHasher()
	h.i(len(ps))
	for _, p := range ps {
		h.f64(p.At)
		h.f32(p.Value)
	}
	return h.h
}

func hashSeriesList(ss []Series) uint64 {
	h := newHasher()
	h.i(len(ss))
	for _, s := range ss {
		h.i64(s.ID)
		h.str(s.Title)
		h.i64(s.Count)
	}
	return h.h
}

func hashFolders(fs []Folder) uint64 {
	h := newHasher()
	h.i(len(fs))
	for _, f := range fs {
		h.i64(f.ID)
		h.str(f.Title)
		h.i64(f.Count)
	}
	return h.h
}

func hashSettings(s *PlayerSettings) uint64 {
	h := newHasher()
	h.f64(s.Volume)
	h.f64(s.LastVolume)
	h.b(s.Muted)
	h.u64(hashSettingsNoVolume(s))
	return h.h
}

// hashSettingsNoVolume 是去掉音量 / 静音后的设置：拖动音量滑杆期间设置岛
// 不重建（滑杆由信号驱动重绘），等到松手那次重建再连同音量一起算。
func hashSettingsNoVolume(s *PlayerSettings) uint64 {
	h := newHasher()
	h.f64(s.Speed)
	h.b(s.EQ)
	h.b(s.Sponsor)
	h.str(s.SponsorStatus)
	h.i(s.SponsorCount)
	h.str(s.SponsorReason)
	return h.h
}

// sliderHeldKey 报告指定 key 的滑块桥是否正被按住。
func (a *App) sliderHeldKey(key string) bool {
	a.bridgeMu.Lock()
	defer a.bridgeMu.Unlock()
	sb := a.sliders[key]
	return sb != nil && sb.held.Peek()
}

// volumeDragHeld 报告主窗 / 迷你 / 视频共享的音量滑杆是否正被按住拖动。
func (a *App) volumeDragHeld() bool {
	a.bridgeMu.Lock()
	defer a.bridgeMu.Unlock()
	for _, k := range [...]string{"volume", "volume-main"} {
		if sb := a.sliders[k]; sb != nil && sb.held.Peek() {
			return true
		}
	}
	return false
}

func hashModal(m *Modal) uint64 {
	h := newHasher()
	if m == nil {
		h.u64(0)
		return h.h
	}
	h.u64(1)
	h.str(m.Kind)
	h.str(m.Type)
	h.str(m.Title)
	h.str(m.Message)
	h.str(m.LinkLabel)
	h.str(m.LinkURL)
	if m.QR != nil {
		h.u64(1)
	} else {
		h.u64(0)
	}
	h.i(len(m.Buttons))
	for _, b := range m.Buttons {
		h.str(b.Label)
		h.b(b.Primary)
	}
	io := m.PlaylistIO
	if io == nil {
		h.u64(0)
		return h.h
	}
	h.u64(1)
	h.str(io.Tab)
	h.str(io.ExportNote)
	h.str(io.ExportError)
	h.str(io.ImportError)
	h.b(io.DragOver)
	h.u64(hashBoolMap(io.ExportSel))
	h.u64(hashBoolMap(io.ImportSel))
	h.i(len(io.ImportFiles))
	for _, f := range io.ImportFiles {
		h.str(f.Path)
		h.str(f.Name)
		h.str(f.Error)
		h.i(len(f.Playlists))
		for _, p := range f.Playlists {
			h.str(p.ID)
			h.str(p.Name)
			h.i(len(p.Items))
		}
	}
	return h.h
}

func hashInt64BoolMap(m map[int64]bool) uint64 {
	var x uint64
	for k, v := range m {
		h := newHasher()
		h.i64(k)
		h.b(v)
		x ^= h.h
	}
	return x
}

func hashBoolMap(m map[string]bool) uint64 {
	// 顺序无关（异或每个 key+val 的混合）。
	var x uint64
	for k, v := range m {
		h := newHasher()
		h.str(k)
		h.b(v)
		if v {
			x ^= h.h
		}
	}
	return x
}

// imageReadiness 是 imagecache.Cache 的可选只读接口：按 URL 判断某个宽度 / 派生
// 氛围光是否已就绪；测试里的假 store 没有实现时回退到 Get()。
type imageReadiness interface {
	Ready(url string, width int) bool
	AmbientReady(url string, width int, blur bool) bool
}
type imageGetter interface {
	Get(url string, width int) *ui.Bitmap
}

func imageReady(a *App, url string, width int) bool {
	if a == nil || a.Images == nil || url == "" {
		return false
	}
	if r, ok := a.Images.(imageReadiness); ok {
		return r.Ready(url, width)
	}
	if g, ok := a.Images.(imageGetter); ok {
		return g.Get(url, width) != nil
	}
	return false
}

func ambientReady(a *App, url string, width int, blur bool) bool {
	if a == nil || a.Images == nil || url == "" {
		return false
	}
	if r, ok := a.Images.(imageReadiness); ok {
		return r.AmbientReady(url, width, blur)
	}
	return false
}

func hashSize(h *hasher, sz ui.Size) {
	h.f32(sz.Width)
	h.f32(sz.Height)
}

func hashTitleBar(h *hasher, tb ui.TitleBar) {
	h.f32(tb.Height)
	h.f32(tb.Left)
	h.f32(tb.Right)
	h.f32(tb.Bottom)
	h.f32(tb.ControlsLeft)
	h.f32(tb.ControlsRight)
}

func hashTime(h *hasher, t time.Time) {
	if t.IsZero() {
		h.u64(0)
		return
	}
	h.u64(1)
	h.i64(t.UnixNano())
}

func hashPartSearch(h *hasher, a *App) {
	h.str(a.PartSearch)
	h.i(a.PartSearchCursor)
	if a.partSearchSig != nil {
		h.str(a.partSearchSig.Get())
	}
	h.str(a.partSearchBound)
	if a.partSearchFocus != nil {
		h.b(a.partSearchFocus.Get())
	}
}

// hashBoolBridges 混入弹层布尔桥的当前信号：Esc / 点外部关闭是框架改信号，
// 必须让岛下一帧重建时 sync 把结论写回 App 的 bool 字段。
func (a *App) hashBoolBridges(h *hasher, keys ...string) {
	a.bridgeMu.Lock()
	bools := a.bools
	for _, k := range keys {
		b := bools[k]
		if b == nil {
			h.b(false)
			continue
		}
		h.b(b.sig.Peek())
		h.b(b.last)
	}
	a.bridgeMu.Unlock()
}

// sliderState 把滑块桥的信号快照混进 key：这些信号在事件处理器里改，
// 由下一帧驱动统一重建（Peek 不订阅，避免事件中途同步重建打断按压）。
func mixSlider(h *hasher, sb *sliderBridge) {
	if sb == nil {
		h.u64(0)
		return
	}
	h.u64(1)
	h.f64(sb.sig.Peek())
	h.b(sb.held.Peek())
	h.b(sb.canceled.Peek())
	h.b(sb.changed.Peek())
	// 指针位置（px）与 ptr 不参与 key：它们只驱动滑杆自己的重绘 / 取走标记
	// 用的（悬停气泡、透明度吸附），每次移动都换 key 会把岛重建变成指针采样器。
}

func (a *App) hashSliders(h *hasher, keys ...string) {
	a.bridgeMu.Lock()
	sliders := a.sliders
	var timeline map[string]*sliderBridge
	for _, k := range keys {
		mixSlider(h, sliders[k])
	}
	for k, sb := range sliders {
		if len(k) >= 9 && k[:9] == "timeline:" {
			if timeline == nil {
				timeline = map[string]*sliderBridge{}
			}
			timeline[k] = sb
		}
	}
	a.bridgeMu.Unlock()
	if len(timeline) > 0 {
		var agg uint64
		for k, sb := range timeline {
			x := newHasher()
			x.str(k)
			mixSlider(x, sb)
			agg ^= x.h
		}
		h.u64(agg)
	}
}

// ---- 各岛的 key 函数 ----

func (a *App) homeCoverKey(h *hasher, rt *shellRuntime) {
	h.b(a.Playing)
	h.str(a.CoverMode)
	h.b(a.Premium)
	h.b(a.Ambient)
	h.b(a.ShowAppearance)
	h.b(a.appearanceHeld)
	h.u64(hashTrackPtr(a.Track))
	h.u64(hashInfoPtr(a.Info))
	url := a.coverURL()
	h.str(url)
	h.b(imageReady(a, url, imagecache.WidthPlayer))
	a.hashBoolBridges(h, "appearance")
	a.hashSliders(h, "appearance-transparency")
}

func (a *App) playerTransportKey(h *hasher, rt *shellRuntime) {
	h.b(a.Playing)
	h.b(a.Buffering)
	h.b(a.Waiting)
	h.u32(uint32(a.VideoBusy))
	h.b(a.VideoOpen)
	h.b(a.VideoOpening)
	h.b(a.RadioOn)
	h.str(a.PlayingPlaylist)
	h.u64(hashPlaylistsSummary(a.Playlists))
	h.i(len(a.Queue))
	h.i(a.Index)
	if cur := a.Current(); cur != nil {
		h.str(cur.Bvid)
		h.str(cur.Title)
	}
	h.u64(hashTrackPtr(a.Track))
	h.u64(hashInfoPtr(a.Info))
}

func (a *App) backgroundKey(h *hasher, rt *shellRuntime) {
	// 背景岛只画背景 / 光场 / 氛围光：主题（通用那几行已混入）之外只有这三
	// 个开关、当前封面（氛围光）与它的图片就绪状态。
	h.b(a.Ambient)
	h.b(a.Premium)
	url := a.coverURL()
	h.str(url)
	h.b(imageReady(a, url, imagecache.WidthPlayer))
	h.b(ambientReady(a, url, imagecache.WidthAmbient, a.Premium))
	h.b(a.shownCoverBmp != nil)
}

func (a *App) titleBarKey(h *hasher, rt *shellRuntime) {
	hashSize(h, rt.sizeR.Get())
	hashTitleBar(h, rt.titleR.Get())
	h.b(a.Incognito)
	h.b(a.ShowSettings)
	h.b(a.Pinned)
	h.b(a.LyricsEnabled)
	h.b(a.LyricsClickThrough)
	h.b(a.NativeVideo)
	h.b(a.HeatOn)
	h.b(a.RadioOn)
	a.hashBoolBridges(h, "settings-menu")
	h.f32(a.settingsMenuOff)
	h.f32(a.settingsMenuContentH)
	h.f32(a.settingsMenuViewH)
}

func (a *App) homeLayoutKey(h *hasher, rt *shellRuntime) {
	hashSize(h, rt.sizeR.Get())
}

func (a *App) homeSearchKey(h *hasher, rt *shellRuntime) {
	// 用户输入只改输入框信号（TextInputBase 自己跟随），不靠重建搜索岛；
	// 只有应用侧外部写了 a.Query（与输入框当前值 / 上次落定值不一致）时才
	// 换 key 让 searchField 把新值同步进输入框 —— 且同步完成后的 key 与
	// 同步前一致（都是「无外部值」），避免多重建一帧。
	if a.querySig != nil {
		v := a.querySig.Peek()
		if a.Query != v && a.Query != a.queryBound {
			h.str(a.Query)
		}
	}
	h.b(a.listLoadingFor(a.Drawer))
	if a.Drawer == "" && a.drawerShown != "" {
		h.b(a.listLoadingFor(a.drawerShown))
	}
	h.str(a.Drawer)
	h.b(a.LoggedIn)
	h.str(a.UName)
	h.str(a.Face)
	h.b(imageReady(a, a.Face, imagecache.WidthAvatar))
}

func (a *App) homeInfoKey(h *hasher, rt *shellRuntime) {
	h.u64(hashInfoPtr(a.Info))
	h.u64(hashTrackPtr(a.Track))
	h.str(a.Face)
	h.b(a.LoggedIn)
	h.str(a.UName)
	h.b(a.Faved)
	h.b(a.FavPending)
	h.b(a.Liked)
	h.b(a.Coined)
	h.i64(a.OnlineCid)
	h.i64(a.OnlineCount)
	h.b(a.RadioOn)
	h.str(a.PlayingPlaylist)
	h.str(a.PlaylistTab)
	h.str(a.PlaylistAddTarget)
	h.u64(hashPlaylistsSummary(a.Playlists))
	h.i64(a.SeriesID)
	// 主区工具条的「搜索结果」入口只按关键词空/非空禁用（见 contextDock），
	// 不必为每个字重建整个信息岛。
	h.b(strings.TrimSpace(a.Query) != "")
	h.i64(a.CollabMid)
	h.str(a.CollabFor)
	h.b(a.CollabOpen)
	h.str(a.CollabOpenFor)
	h.b(a.PlaylistPickerOpen)
	h.str(a.PlaylistPickerMode)
	h.str(a.PlaylistPickerItem)
	h.str(a.PlaylistPickerFrom)
	h.str(a.PlaylistPickerInputMode)
	h.str(a.PlaylistPickerRenameID)
	h.str(a.PlaylistPickerConfirm)
	h.str(a.PlaylistPickerInput)
	h.b(a.ShowAppearance)
	h.b(a.appearanceHeld)
	a.hashBoolBridges(h, "collab-menu", "playlist-picker")
	h.b(imageReady(a, a.ownerFace(), imagecache.WidthAvatar))
	h.b(imageReady(a, a.Face, imagecache.WidthAvatar))
}

func (a *App) listLoadingFor(key string) bool {
	if key == "" {
		return false
	}
	a.listsMu.Lock()
	l := a.Lists[key]
	a.listsMu.Unlock()
	return l != nil && l.Loading
}

func (a *App) playerBarKey(h *hasher, rt *shellRuntime) {
	hashSize(h, rt.sizeR.Get())
	h.f64(a.Dur)
	h.u64(hashHeat(a.DanmakuHeat))
	h.b(a.HeatOn)
	h.u64(a.HeatVersion)
	h.b(a.Mini)
}

func (a *App) playerTimelineKey(h *hasher, rt *shellRuntime) {
	dragSeek := a.sliderHeldKey(fmt.Sprintf("timeline:%p", &a.SeekValue))
	h.f64(a.Dur)
	h.b(a.SeekBusy)
	h.u64(hashChapters(a.Chapters))
	h.u64(hashSegments(a.SponsorSegments))
	h.b(dragSeek)
	if !dragSeek {
		h.f64(a.SeekValue)
		hashTime(h, a.SeekStableAt)
		h.b(a.wasHeld)
		a.hashSliders(h)
	}
}

func (a *App) playerSettingsKey(h *hasher, rt *shellRuntime) {
	dragVol := a.volumeDragHeld()
	if dragVol {
		h.u64(hashSettingsNoVolume(&a.PlayerSettings))
	} else {
		h.u64(hashSettings(&a.PlayerSettings))
	}
	h.b(dragVol)
	h.b(a.ShowSpeed)
	h.b(a.ShowVolume)
	h.b(a.volPopoverOpen)
	h.i(len(a.Queue))
	h.i(a.Index)
	if cur := a.Current(); cur != nil {
		h.str(cur.Bvid)
		h.str(cur.Title)
	}
	h.u64(hashPlaylistsSummary(a.Playlists))
}

func scrollPos(sc *ui.ScrollState) (float32, float32) {
	if sc == nil {
		return 0, 0
	}
	p := ui.Untrack(func() ui.Point { return ui.Point{X: sc.X(), Y: sc.Y()} })
	return p.X, p.Y
}

func hashScrollState(h *hasher, sc *ui.ScrollState) {
	if sc == nil {
		h.u64(0)
		return
	}
	h.u64(1)
	x, y := scrollPos(sc)
	h.f32(x)
	h.f32(y)
}

func hashCard(h *hasher, c *Card) {
	h.str(c.Bvid)
	h.str(c.Cover)
	h.str(c.Title)
	h.str(c.Badge)
	h.str(c.Duration)
	h.str(c.Up)
	h.str(c.Views)
	h.b(c.ViewsDanmaku)
	h.str(c.Pubdate)
	h.str(c.Extra)
}

func hashPlayItem(h *hasher, it *PlayItem) {
	h.str(it.ID)
	h.str(it.Bvid)
	h.i64(it.Aid)
	h.i64(it.Cid)
	h.str(it.Part)
	h.str(it.FirstFrame)
	h.str(it.Title)
	h.str(it.Pic)
}

func hashPlaylistsFull(ps []Playlist) uint64 {
	h := newHasher()
	h.i(len(ps))
	for i := range ps {
		p := &ps[i]
		h.str(p.ID)
		h.str(p.Name)
		h.i(len(p.Items))
		for j := range p.Items {
			hashPlayItem(h, &p.Items[j])
		}
	}
	return h.h
}

func hashDanmakuList(ds []Danmaku) uint64 {
	h := newHasher()
	h.i(len(ds))
	for i := range ds {
		d := &ds[i]
		h.f64(d.Time)
		h.str(d.Text)
		h.i(d.Color)
	}
	return h.h
}

func hashCommentsList(cs []Comment) uint64 {
	h := newHasher()
	h.i(len(cs))
	for i := range cs {
		c := &cs[i]
		h.str(c.User)
		h.str(c.Avatar)
		h.str(c.Content)
		h.i64(c.Likes)
		h.str(c.Time)
		h.i64(c.SendTime)
		h.i(c.Level)
		h.b(c.RepliesMore)
		h.i(len(c.Replies))
		for j := range c.Replies {
			r := &c.Replies[j]
			h.str(r.User)
			h.str(r.Content)
		}
	}
	return h.h
}

func hashSubtitles(ss []SubtitleCue) uint64 {
	h := newHasher()
	h.i(len(ss))
	for i := range ss {
		s := &ss[i]
		h.f64(s.From)
		h.f64(s.To)
		h.str(s.Content)
	}
	return h.h
}

func hashSubtitleTracks(ts []SubtitleTrack) uint64 {
	h := newHasher()
	h.i(len(ts))
	for i := range ts {
		t := &ts[i]
		h.str(t.ID)
		h.str(t.Lan)
		h.str(t.Label)
		h.str(t.URL)
		h.i(t.AIType)
	}
	return h.h
}

// hashDrawerList 把当前抽屉列表的状态与卡片内容混进 key。虚拟列表只建可见
// 行，但卡片数据量不大（上限 retention 后几百张），整份 hash 只用来判断
// 「列表变没变」。
func (a *App) hashDrawerList(h *hasher, l *List, winW float32, skipGridScroll, skipRowsScroll bool) {
	if l == nil {
		h.u64(0)
		return
	}
	h.u64(1)
	h.str(l.Context)
	h.b(l.Loading)
	h.i(l.Page)
	h.b(l.HasMore)
	h.b(l.Initialized)
	h.i(l.Gen)
	h.b(l.Dropped)
	h.b(l.LoadErr)
	h.i(l.Trimmed)
	hashScrollState(h, l.Scroll)
	if !skipGridScroll {
		hashScrollState(h, l.GridScroll)
	}
	if !skipRowsScroll {
		hashScrollState(h, l.RowsScroll)
	}
	h.i(len(l.Cards))
	for i := range l.Cards {
		hashCard(h, &l.Cards[i])
	}
	// 可见卡片的封面就绪状态：封装图回来要重画卡片，屏外预取回来则不该
	// 重建抽屉（旧行为是每张图一次 Update 都整窗重建）。
	if len(l.Cards) > 0 && l.Grid != nil {
		first, last := l.Grid.Visible()
		if last >= first && first >= 0 {
			cols := gridColsFor(winW)
			for r := first; r <= last; r++ {
				start := r * cols
				if start >= len(l.Cards) {
					break
				}
				end := min(start+cols, len(l.Cards))
				for i := start; i < end; i++ {
					u := l.Cards[i].Cover
					if u != "" {
						h.b(imageReady(a, u, imagecache.WidthCard))
					}
				}
			}
		}
	}
}

// drawerChromeKey 是抽屉外壳（遮罩 / 面板 / 表头）的 key：不含列表内容、
// 滚动位置与卡片，滚动或卡片悬停时外壳与表头保持常驻，只重建内嵌正文岛。
func (a *App) drawerChromeKey(h *hasher, rt *shellRuntime) {
	if a.Drawer == "" && a.drawerShown == "" {
		h.str("closed")
		return
	}
	sz := rt.sizeR.Get()
	hashSize(h, sz)
	hashTitleBar(h, rt.titleR.Get())

	h.str(a.Drawer)
	h.str(a.DrawerBack)
	h.str(a.drawerShown)
	h.b(a.drawerClosing)
	h.str(a.drawerOpenKey)
	hashTime(h, a.drawerEnterAt)
	hashTime(h, a.drawerExitAt)
	h.b(a.drawerSlideBusy)
	h.i(a.Section)
	h.b(a.Incognito)
	h.b(a.LoggedIn)
	h.b(a.HeatOn)
	h.b(a.LyricsEnabled)
	h.u64(hashInfoPtr(a.Info))
	h.u64(hashInfoPtr(a.BrowseInfo))
	h.u64(hashTrackPtr(a.Track))
	h.str(a.SortOrder)
	h.str(a.RecTab)
	h.str(a.HistTab)
	h.i64(a.FolderID)
	h.u64(hashFolders(a.Folders))
	h.i64(a.UpMid)
	h.str(a.UpName)
	h.i64(a.UpFans)
	h.b(a.UpFollowPending)
	h.b(a.UpFollowed)
	h.str(a.UpTab)
	h.i64(a.SeriesID)
	h.str(a.SeriesName)
	h.b(a.SeriesPlayAllPending)
	h.b(a.WLRemovePending != nil && len(a.WLRemovePending) > 0)
	h.str(a.PlaylistTab)
	h.str(a.PlaylistAddTarget)
	h.u64(hashPlaylistsSummary(a.Playlists))
	h.b(a.PlaylistPickerOpen)
	h.str(a.PlaylistPickerMode)
	h.str(a.PlaylistPickerItem)
	h.str(a.PlaylistPickerFrom)
	h.str(a.PlaylistPickerInputMode)
	h.str(a.PlaylistPickerRenameID)
	h.str(a.PlaylistPickerConfirm)
	h.str(a.PlaylistPickerInput)
	h.str(a.PartSearch)
	if a.partSearchSig != nil {
		h.str(a.partSearchSig.Peek())
	}
	h.str(a.partSearchBound)
	h.str(a.DanmakuTab)
	h.b(a.DanmakuLoading)
	h.b(a.RepliesLoading)
	h.b(a.ExtrasLoading)
	h.b(a.SubtitlesLoading)
	h.b(a.DanmakuAutoScroll)
	h.b(a.SubtitleFollow)
	h.str(a.SubtitleLang)
	h.str(a.SubtitleTrackID)
	h.str(a.SubtitleTrackURL)
	dk := a.Drawer
	if dk == "" {
		dk = a.drawerShown
	}
	// 表头里真正读 list.Loading 的只有历史抽屉刷新键（图标自转 + 禁用）；
	// 收藏 / 热门推荐等表头不显示加载态，把它们加载中的 Loading 塞进外壳
	// key 会让表头 tablist 无谓重建（Linux 上每次 realize 都刷 GTK critical）。
	if dk == "history" {
		if l := a.peekList(dk); l != nil {
			h.b(l.Loading)
		}
	}
	if a.Drawer == DrawerSeries || a.drawerShown == DrawerSeries {
		if sl := a.peekList(DrawerSeries); sl != nil {
			h.b(len(sl.Cards) > 0)
		} else {
			h.b(false)
		}
	}
}

func (a *App) drawerKey(h *hasher, rt *shellRuntime) {
	if a.Drawer == "" && a.drawerShown == "" {
		h.str("closed")
		return
	}
	sz := rt.sizeR.Get()
	hashSize(h, sz)
	hashTitleBar(h, rt.titleR.Get())

	// 抽屉自身与表头 / 各 tab 的状态。
	h.str(a.Drawer)
	h.str(a.DrawerBack)
	h.str(a.drawerShown)
	h.b(a.drawerClosing)
	h.str(a.drawerOpenKey)
	hashTime(h, a.drawerEnterAt)
	hashTime(h, a.drawerExitAt)
	h.b(a.drawerSlideBusy)
	h.b(a.locateNow)
	renderKey := a.Drawer
	if renderKey == "" {
		renderKey = a.drawerShown
	}
	if !(renderKey == DrawerDanmaku && a.DanmakuTab == TabReply) {
		hashScrollState(h, a.repliesScroll)
	}
	if !(renderKey == DrawerDanmaku && a.DanmakuTab == TabDanmaku) {
		hashScrollState(h, a.danmakuScroll)
	}
	h.i(a.Section)
	h.b(a.Incognito)
	h.b(a.LoggedIn)
	h.b(a.HeatOn)
	h.b(a.LyricsEnabled)
	h.str(a.PlayMode)
	h.str(a.PlayingPlaylist)
	h.u64(hashInfoPtr(a.Info))
	h.u64(hashInfoPtr(a.BrowseInfo))
	h.u64(hashTrackPtr(a.Track))
	h.i(a.BrowseGeneration)
	if a.ProgressNeedsRebuild() {
		h.f64(a.Pos)
	}

	h.str(a.SortOrder)
	h.str(a.RecTab)
	h.str(a.HistTab)
	h.i64(a.FolderID)
	h.u64(hashFolders(a.Folders))
	h.i64(a.UpMid)
	h.str(a.UpName)
	h.i64(a.UpFans)
	h.b(a.UpFollowPending)
	h.b(a.UpFollowed)
	h.str(a.UpTab)
	h.i64(a.SeriesID)
	h.str(a.SeriesName)
	h.u64(hashSeriesList(a.SeriesList))
	h.b(a.SeriesPlayAllPending)
	h.u64(hashInt64BoolMap(a.WLRemovePending))
	h.str(a.PlaylistTab)
	h.str(a.PlaylistAddTarget)
	// 只有播放列表 / 选集抽屉显示具体记录（选集卡上的「已在列表」也要逐条查）；
	// 其余抽屉用摘要就够（长列表不逐条 hash）。
	if a.Drawer == DrawerPlaylist || a.drawerShown == DrawerPlaylist || a.Drawer == DrawerParts || a.drawerShown == DrawerParts {
		h.u64(hashPlaylistsFull(a.Playlists))
	} else {
		h.u64(hashPlaylistsSummary(a.Playlists))
	}
	h.b(a.PlaylistPickerOpen)
	h.str(a.PlaylistPickerMode)
	h.str(a.PlaylistPickerItem)
	h.str(a.PlaylistPickerFrom)
	h.str(a.PlaylistPickerInputMode)
	h.str(a.PlaylistPickerRenameID)
	h.str(a.PlaylistPickerConfirm)
	h.str(a.PlaylistPickerInput)

	// 选集 / 分集搜索。
	hashPartSearch(h, a)
	h.i(a.locatePartIndex)

	// 弹幕 / 章节 / 字幕 / 评论抽屉。
	h.str(a.DanmakuTab)
	h.b(a.DanmakuLoading)
	h.i64(a.DanmakuCid)
	h.i64(a.ReplyOid)
	h.str(a.RepliesError)
	h.b(a.RepliesHasMore)
	h.b(a.RepliesLoadErr)
	h.b(a.RepliesLoading)
	h.i(a.ReplyPage)
	h.i(a.ReplyTotal)
	h.b(a.DanmakuAutoScroll)
	h.b(a.SubtitleFollow)
	h.str(a.SubtitleLang)
	h.str(a.SubtitleTrackID)
	h.str(a.SubtitleTrackURL)
	h.b(a.ExtrasLoading)
	h.b(a.SubtitlesLoading)
	h.u64(hashSubtitleTracks(a.SubtitleTracks))
	h.u64(hashChapters(a.Chapters))
	if a.Drawer == DrawerDanmaku || a.drawerShown == DrawerDanmaku {
		switch a.DanmakuTab {
		case TabDanmaku:
			h.u64(hashDanmakuList(a.Danmaku))
		case TabChapters:
		case TabSubtitle:
			h.u64(hashSubtitles(a.Subtitles))
		default:
			h.u64(hashCommentsList(a.Comments))
			// 评论头像就绪（可见行）。
			if a.repliesList != nil && len(a.Comments) > 0 {
				first, last := a.repliesList.Visible()
				if last >= first && first >= 0 {
					last = min(last, len(a.Comments)-1)
					for i := first; i <= last; i++ {
						if u := a.Comments[i].Avatar; u != "" {
							h.b(imageReady(a, u, imagecache.WidthAvatar))
						}
					}
				}
			}
		}
	}

	// 当前抽屉的列表状态（含内容与滚动位置）。
	dk := a.Drawer
	if dk == "" {
		dk = a.drawerShown
	}
	l := a.peekList(dk)
	dk2 := a.Drawer
	if dk2 == "" {
		dk2 = a.drawerShown
	}
	skipGrid := usesCardGridFor(a, dk2) || dk2 == DrawerParts || (dk2 == DrawerDanmaku && a.DanmakuTab == TabSubtitle)
	skipRows := dk2 == DrawerPlaylist
	a.hashDrawerList(h, l, sz.Width, skipGrid, skipRows)

	// 选集 / 播放列表 tab 的可见封面就绪状态。
	if a.Drawer == DrawerParts || a.Drawer == DrawerPlaylist || a.drawerShown == DrawerParts || a.drawerShown == DrawerPlaylist {
		if l != nil {
			winW := sz.Width
			if a.Drawer == DrawerParts || a.drawerShown == DrawerParts {
				if st := l.Grid; st != nil {
					first, last := st.Visible()
					if last >= first && first >= 0 {
						cols := gridColsFor(winW)
						if bi := a.Browse(); bi != nil && len(bi.Parts) > 0 {
							for r := first; r <= last; r++ {
								start := r * cols
								if start >= len(bi.Parts) {
									break
								}
								end := min(start+cols, len(bi.Parts))
								for i := start; i < end; i++ {
									u := a.partCover(bi.Parts[i])
									if u != "" {
										h.b(imageReady(a, u, imagecache.WidthCard))
									}
								}
							}
						}
					}
				}
			}
			if a.Drawer == DrawerPlaylist || a.drawerShown == DrawerPlaylist {
				if st := l.Rows; st != nil {
					first, last := st.Visible()
					if last >= first && first >= 0 {
						items := a.playlistActive(a.PlaylistTab)
						if len(items) > 0 {
							last = min(last, len(items)-1)
							for i := first; i <= last; i++ {
								u := playlistCoverURL(items[i])
								if u != "" {
									h.b(imageReady(a, u, imagecache.WidthPlaylist))
								}
							}
						}
					}
				}
			}
		}
	}
}

func (a *App) modalKey(h *hasher, rt *shellRuntime) {
	hashSize(h, rt.sizeR.Get())
	a.hashBoolBridges(h, "modal")
	h.u64(hashModal(a.Modal))
	h.u64(hashPlaylistsSummary(a.Playlists))
}

func (a *App) toastKey(h *hasher, rt *shellRuntime) {}

func (a *App) miniKey(h *hasher, rt *shellRuntime) {
	hashSize(h, rt.sizeR.Get())
	hashTitleBar(h, rt.titleR.Get())
	h.u64(hashInfoPtr(a.Info))
	h.u64(hashTrackPtr(a.Track))
	h.i(len(a.Queue))
	h.i(a.Index)
	if cur := a.Current(); cur != nil {
		h.str(cur.Bvid)
		h.str(cur.Title)
		h.i64(cur.Cid)
	}
	h.u64(hashPlaylistsSummary(a.Playlists))
	h.str(a.PlaylistTab)
	h.u64(hashChapters(a.Chapters))
	h.u64(hashSegments(a.SponsorSegments))
	dragVol := a.volumeDragHeld()
	if dragVol {
		h.u64(hashSettingsNoVolume(&a.PlayerSettings))
	} else {
		h.u64(hashSettings(&a.PlayerSettings))
	}
	h.b(dragVol)
	h.f64(a.Dur)
	h.b(a.Playing)
	h.b(a.Buffering)
	h.b(a.Waiting)
	h.u32(uint32(a.VideoBusy))
	h.b(a.VideoOpen)
	h.b(a.VideoOpening)
	h.b(a.SeekBusy)
	dragSeek := a.sliderHeldKey("seek-mini")
	h.b(dragSeek)
	if !dragSeek {
		h.f64(a.SeekValue)
		hashTime(h, a.SeekStableAt)
		h.b(a.wasHeld)
	}
	h.b(a.ShowVolume)
	h.b(a.volPopoverOpen)
	h.str(a.PlayingPlaylist)
	h.b(a.RadioOn)
	h.b(a.Pinned)
	h.b(a.WindowControlPending)
	h.b(a.Hidden())
	if !dragSeek {
		a.hashSliders(h, "seek-mini")
	}
	url := a.coverURL()
	h.str(url)
	h.b(imageReady(a, url, imagecache.WidthPlayer))
	h.b(a.ambientReadyFallback(url))
}

func (a *App) ambientReadyFallback(url string) bool {
	if url == "" {
		return false
	}
	return ambientReady(a, url, imagecache.WidthAmbient, a.Premium)
}

// peekList 只读地查一个抽屉列表（不创建）：key 计算不能改 App 状态。
func (a *App) peekList(key string) *List {
	if key == "" {
		return nil
	}
	a.listsMu.Lock()
	l := a.Lists[key]
	a.listsMu.Unlock()
	return l
}
