package view

import (
	"math"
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

func hashPlaylistsSummary(ps []Playlist) uint64 {
	h := newHasher()
	h.i(len(ps))
	for _, p := range ps {
		h.str(p.ID)
		h.str(p.Name)
		h.i(len(p.Items))
		for _, it := range p.Items {
			h.str(it.ID)
			h.str(it.Bvid)
			h.i64(it.Cid)
			h.str(it.Title)
		}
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
	h.f64(s.Speed)
	h.b(s.EQ)
	h.b(s.Sponsor)
	h.str(s.SponsorStatus)
	h.i(s.SponsorCount)
	h.str(s.SponsorReason)
	return h.h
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
	h.f32(sb.px.Peek())
	h.b(sb.ptr)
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

func (a *App) homeKey(h *hasher, rt *shellRuntime) {
	hashSize(h, rt.sizeR.Get())
	h.u64(hashInfoPtr(a.Info))
	h.u64(hashTrackPtr(a.Track))
	h.str(a.Face)
	h.b(a.LoggedIn)
	h.str(a.UName)
	h.b(a.Ambient)
	h.b(a.Premium)
	h.str(a.CoverMode)
	h.b(a.Playing)
	h.b(a.Buffering)
	h.b(a.Waiting)
	h.u32(uint32(a.VideoBusy))
	h.b(a.VideoOpen)
	h.b(a.VideoOpening)
	h.str(a.Appearance)
	h.b(a.ShowAppearance)
	h.b(a.appearanceHeld)
	h.i64(a.CollabMid)
	h.str(a.CollabFor)
	h.b(a.CollabOpen)
	h.str(a.CollabOpenFor)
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
	h.str(a.Drawer)
	h.str(a.DrawerBack)
	h.str(a.drawerShown)
	h.i(a.Section)
	h.i64(a.UpMid)
	h.str(a.UpTab)
	h.b(a.UpFollowed)
	h.b(a.UpFollowPending)
	h.i64(a.SeriesID)
	h.i64(a.FolderID)
	h.str(a.HistTab)
	h.str(a.RecTab)
	h.str(a.SortOrder)
	h.str(a.Query)
	if a.querySig != nil {
		h.str(a.querySig.Get())
	}
	h.str(a.queryBound)
	h.b(a.ShowSettings)
	h.b(a.Incognito)
	// 搜索提交键的 spinner 读 a.list().Loading（当前抽屉或退场抽屉的列表）。
	h.b(a.listLoadingFor(a.Drawer))
	if a.Drawer == "" && a.drawerShown != "" {
		h.b(a.listLoadingFor(a.drawerShown))
	}
	// 播放列表选择器（主区按钮打开）/ 添加目标。
	h.b(a.PlaylistPickerOpen)
	h.str(a.PlaylistPickerMode)
	h.str(a.PlaylistPickerItem)
	h.str(a.PlaylistPickerFrom)
	h.str(a.PlaylistPickerInputMode)
	h.str(a.PlaylistPickerRenameID)
	h.str(a.PlaylistPickerConfirm)
	h.str(a.PlaylistPickerInput)
	a.hashBoolBridges(h, "appearance", "collab-menu", "playlist-picker")
	a.hashSliders(h, "appearance-transparency")
	// 图片就绪：封面 / 登录头像 / UP 主头像。
	url := a.coverURL()
	h.b(imageReady(a, url, imagecache.WidthPlayer))
	h.b(imageReady(a, a.Face, imagecache.WidthAvatar))
	h.b(imageReady(a, a.ownerFace(), imagecache.WidthAvatar))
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
	h.f32(rt.sizeR.Get().Width)
	h.f32(rt.sizeR.Get().Height)
	h.f64(a.Dur)
	h.b(a.Playing)
	h.b(a.Buffering)
	h.b(a.Waiting)
	h.u32(uint32(a.VideoBusy))
	h.b(a.VideoOpen)
	h.b(a.VideoOpening)
	h.b(a.SeekBusy)
	h.f64(a.SeekValue)
	hashTime(h, a.SeekStableAt)
	h.b(a.ShowSpeed)
	h.b(a.ShowVolume)
	h.b(a.volPopoverOpen)
	h.b(a.wasHeld)
	h.b(a.wasVolHeld)
	h.u64(hashSettings(&a.PlayerSettings))
	h.u64(hashTrackPtr(a.Track))
	h.str(a.PlayingPlaylist)
	h.b(a.RadioOn)
	h.b(a.Mini)
	h.u64(hashChapters(a.Chapters))
	h.u64(hashSegments(a.SponsorSegments))
	h.u64(hashHeat(a.DanmakuHeat))
	h.b(a.HeatOn)
	h.u64(a.HeatVersion)
	a.hashSliders(h, "volume-main", "volume")
	h.u64(hashPlaylistsSummary(a.Playlists))
}

func (a *App) drawerKey(h *hasher, rt *shellRuntime) {
	// 抽屉先走粗粒度（全局 rev 已在 islandCoarse 里混入）：与旧语义一致，
	// 只补上尺寸 / 焦点这些独立于 rev 的输入。
	hashSize(h, rt.sizeR.Get())
	hashTitleBar(h, rt.titleR.Get())
	hashPartSearch(h, a)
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
	h.u64(hashTrackPtr(a.Track))
	h.u64(hashChapters(a.Chapters))
	h.u64(hashSegments(a.SponsorSegments))
	h.u64(hashSettings(&a.PlayerSettings))
	h.f64(a.Dur)
	h.b(a.Playing)
	h.b(a.Buffering)
	h.b(a.Waiting)
	h.u32(uint32(a.VideoBusy))
	h.b(a.VideoOpen)
	h.b(a.VideoOpening)
	h.b(a.SeekBusy)
	h.f64(a.SeekValue)
	hashTime(h, a.SeekStableAt)
	h.b(a.ShowVolume)
	h.b(a.volPopoverOpen)
	h.b(a.wasHeld)
	h.b(a.wasVolHeld)
	h.str(a.PlayingPlaylist)
	h.b(a.RadioOn)
	h.b(a.Pinned)
	h.b(a.WindowControlPending)
	h.b(a.Hidden())
	a.hashSliders(h, "seek-mini", "volume-main", "volume")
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
