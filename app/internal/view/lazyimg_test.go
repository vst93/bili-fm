package view

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// testCoverPNG 是一张够小的封面图，供懒加载测试用。
func testCoverPNG() []byte {
	im := image.NewRGBA(image.Rect(0, 0, 24, 15))
	for i := 0; i < len(im.Pix); i += 4 {
		im.Pix[i], im.Pix[i+1], im.Pix[i+2], im.Pix[i+3] = 200, 100, 50, 255
	}
	var b bytes.Buffer
	_ = png.Encode(&b, im)
	return b.Bytes()
}

// coverServer 记录被请求的封面路径，供测试断言「谁被请求了」。
type coverServer struct {
	*httptest.Server
	mu    sync.Mutex
	paths []string
}

func newCoverServer(t *testing.T) *coverServer {
	t.Helper()
	data := testCoverPNG()
	cs := &coverServer{}
	cs.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cs.mu.Lock()
		cs.paths = append(cs.paths, r.URL.Path)
		cs.mu.Unlock()
		w.Header().Set("Content-Type", "image/png")
		w.Write(data)
	}))
	t.Cleanup(cs.Close)
	return cs
}

func (cs *coverServer) requested(path string) bool {
	cs.mu.Lock()
	defer cs.mu.Unlock()
	for _, p := range cs.paths {
		if p == path {
			return true
		}
	}
	return false
}

func (cs *coverServer) count() int {
	cs.mu.Lock()
	defer cs.mu.Unlock()
	return len(cs.paths)
}

// TestCardGridLazyLoadsVisibleCovers 钉住「只请求可见行的封面」：
//
// 从前 renderCard 在构建时直接 Bitmap()，而 mygo 的 List 在行高还没量到之前
// 用主题估计（heights.def = Space(8)）先把行铺开，于是抽屉刚开、一屏只放得下
// ~5 行时，会一次请求 90+ 张封面。现在改成「构建只读、按可见窗口预取」，
// 屏外卡片（如第 250 张）绝不请求，也不 decode。
func TestCardGridLazyLoadsVisibleCovers(t *testing.T) {
	cs := newCoverServer(t)
	a := NewApp(func() {})
	cards := make([]Card, 300)
	for i := range cards {
		cards[i] = Card{
			Bvid: fmt.Sprintf("BV%04d", i), Title: fmt.Sprintf("标题%d", i),
			Up: "UP主", Cover: fmt.Sprintf("%s/c%d.png", cs.URL, i),
		}
	}
	a.ListFor("feed").Cards = cards
	a.Drawer = "feed"

	tst := ui.NewTester(func() { a.Shell() }, 1400, 900)
	// 等首屏封面抓完（v0.5.5 冻结时钟：逐帧 Advance 让抽屉入场走完、列表布局）。
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		tst.Advance(50 * time.Millisecond)
		tst.Frame()
		if cs.count() > 0 && a.Images.Pending() == 0 {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}

	n := cs.count()
	if n == 0 {
		t.Fatal("首屏可见封面一张都没请求")
	}
	// 一屏约 5 行 × 3 列 = 15 张；给预取留余量，但不该接近全表。
	if n > 60 {
		t.Fatalf("首屏请求了 %d 张封面（屏外卡片也被请求，懒加载失效）", n)
	}
	if cs.requested("/c250.png") {
		t.Fatal("第 250 张在屏外，不该被请求")
	}

	// 滚到底：远处的卡片这时才请求。v0.5.5 冻结时钟，逐帧推时间让虚拟列表重排
	// 触发新可见行的预取；预取后的真实抓取走墙钟 goroutine，所以要等它落库。
	tst.Scroll(700, 700, 0, 100000)
	deadline = time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		tst.Advance(20 * time.Millisecond)
		tst.Frame()
		if cs.requested("/c299.png") {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if !cs.requested("/c299.png") {
		t.Fatal("滚到底后最后一张的封面应被请求")
	}
}

// TestCardGridPrefetchWindow 钉住预取窗口的算法：未布局时只预取初始几行，
// 布局后只覆盖可见行上下各一点，绝不整表铺开。
func TestCardGridPrefetchWindow(t *testing.T) {
	a := NewApp(func() {})
	cards := make([]Card, 300)
	for i := range cards {
		cards[i] = Card{Bvid: fmt.Sprintf("BV%04d", i), Cover: fmt.Sprintf("cover%d", i)}
	}

	// 记录实际被请求的 URL（去重：同 URL 多帧只算一次）。
	asked := newRecordingCache()
	a.Images = asked

	// TODO(mygo 1.0): ui.ListState is gone: List takes items, a key and a row function; selection is a *ui.Signal[K] or a *ui.Set[K]
	var st ui.ListState
	a.ListFor("feed").Cards = cards

	// 未布局（Visible 返回 0,-1）：只预取初始行（含 overscan 余量）。
	const cols = 3
	// TODO(mygo 1.0): prefetchCardCovers reads ui.Current() itself in 1.0, where this call gave it a context taken elsewhere: call it while that window's view, handlers or effects run, or keep the context in a parameter of another type
	a.prefetchCardCovers(&st, nil, cards, cols)
	got := asked.unique()
	want := (initialCardRows + 1) * cols
	if got != want {
		t.Fatalf("未布局时预取 %d 张，want %d", got, want)
	}
	if firstURL := asked.order[0]; firstURL != "cover0" {
		t.Fatalf("应从第一张开始预取，得到 %q", firstURL)
	}
}

// recordingCache 是一个只记录请求的假 Images（实现 ImageStore）。
type recordingCache struct {
	mu    sync.Mutex
	set   map[string]bool
	order []string
	// cancels 记录被 Cancel 退队的 URL（验证滚出窗口取消预取）。
	cancels []string
	// touches 记录被 Touch（本轮可见）的 URL。
	touches []string
	// widths 记录每个 URL 最后一次请求用的宽度；calls 记录全部调用
	//（同一 URL 可能被不同调用点用不同宽度请求，如播放器封面 480 +
	// 氛围光 320）。
	widths map[string]int
	calls  []imgCall
	// retains 记录被 Retain（常驻不淘汰）的 URL：头像这类一直挂在界面上的
	// 小图每帧重申，验证它们真的接上了 Retain。
	retains []string
	// purged 记录 Purge（窗口隐藏到后台）次数。
	purged int
}

type imgCall struct {
	url   string
	width int
}

func newRecordingCache() *recordingCache {
	return &recordingCache{set: map[string]bool{}, widths: map[string]int{}}
}

// record 记录一次访问（URL+宽度）；fetch 为 true 时才算作发起抓取
// （unique/order 只统计抓取路径，Get 是只读探查、不发请求）。
func (r *recordingCache) record(url string, width int, fetch bool) {
	r.mu.Lock()
	if fetch && !r.set[url] {
		r.set[url] = true
		r.order = append(r.order, url)
	}
	r.widths[url] = width
	r.calls = append(r.calls, imgCall{url, width})
	r.mu.Unlock()
}

func (r *recordingCache) Bitmap(url string, width int) *ui.Bitmap {
	if url == "" {
		return nil
	}
	r.record(url, width, true)
	return nil
}

func (r *recordingCache) Get(url string, width int) *ui.Bitmap {
	if url != "" {
		r.record(url, width, false)
	}
	return nil
}

func (r *recordingCache) Pending() int { return 0 }

func (r *recordingCache) Purge() {
	r.mu.Lock()
	r.purged++
	r.mu.Unlock()
}

func (r *recordingCache) Touch(url string, width int) {
	if url == "" {
		return
	}
	r.mu.Lock()
	r.touches = append(r.touches, url)
	r.mu.Unlock()
}

// touchedURL 报告某 URL 是否被 Touch（可见优先）过。
func (r *recordingCache) touchedURL(url string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, u := range r.touches {
		if u == url {
			return true
		}
	}
	return false
}

func (r *recordingCache) Retain(url string, width int) {
	if url == "" {
		return
	}
	r.mu.Lock()
	r.retains = append(r.retains, url)
	r.mu.Unlock()
}

func (r *recordingCache) Cancel(url string, width int) {
	r.mu.Lock()
	r.cancels = append(r.cancels, url)
	r.mu.Unlock()
}

func (r *recordingCache) Ambient(url string, width int, blur bool) *ui.Bitmap {
	if url != "" {
		r.record(url, width, false)
	}
	return nil
}

// widthOf 返回某 URL 最后一次被请求时用的宽度；没请求过返回 0。
func (r *recordingCache) widthOf(url string) int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.widths[url]
}

// sawWidth 报告某 URL 是否被指定宽度请求过。
func (r *recordingCache) sawWidth(url string, width int) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, c := range r.calls {
		if c.url == url && c.width == width {
			return true
		}
	}
	return false
}

// canceledURL 报告某 URL 是否被 Cancel 退队过。
func (r *recordingCache) canceledURL(url string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, u := range r.cancels {
		if u == url {
			return true
		}
	}
	return false
}

// unique 返回被 Bitmap（真正发起抓取）过的 URL 数。Get 是只读探查，
// 不发请求，不算在内——首帧 List 用 32px 行高估计铺开全部行时，Lazy 卡片
// 会对每张封面走一次 Get（返回 nil），那是预期行为，不是网络请求。
func (r *recordingCache) unique() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.set)
}

// TestOffScreenCardsUseGetNotFetch 是算法层面的兜底：Lazy 的卡片只 Get，
// 不会在构建时发请求。配合上面的窗口测试，保证「请求」只来自预取。
func TestOffScreenCardsUseGetNotFetch(t *testing.T) {
	a := NewApp(func() {})
	asked := newRecordingCache()
	a.Images = asked
	cards := make([]Card, 50)
	for i := range cards {
		cards[i] = Card{Bvid: fmt.Sprintf("BV%04d", i), Title: "t", Cover: fmt.Sprintf("cover%d", i)}
	}
	a.ListFor("feed").Cards = cards
	a.Drawer = "feed"

	settleTester(ui.NewTester(func() { a.Shell() }, 1400, 900))
	// 只有预取窗口的卡片被 Bitmap（发起抓取）：不该是 50 张全请求。
	// Lazy 构建期会对全表 Get（只读、零请求），所以这里按 Bitmap 口径断言。
	if got := asked.unique(); got >= len(cards) {
		t.Fatalf("构建期抓取了 %d/%d 张（应为可见窗口；Bitmap 口径）", got, len(cards))
	}
}

// TestScrollCancelsOffscreenPrefetch 钉住「滚出预取窗口的封面请求被 Cancel」：
// 先在第 0 行可见，再滚到列表尾部，早期首屏的封面应进入 Cancel（原版浏览器
// 对滚出 loading=lazy 视口的图取消加载）。
func TestScrollCancelsOffscreenPrefetch(t *testing.T) {
	a := NewApp(func() {})
	asked := newRecordingCache()
	a.Images = asked
	cards := make([]Card, 120)
	for i := range cards {
		cards[i] = Card{Bvid: fmt.Sprintf("BV%04d", i), Title: "t", Cover: fmt.Sprintf("cover%d", i)}
	}
	a.ListFor("feed").Cards = cards
	a.Drawer = "feed"

	tst := settleTester(ui.NewTester(func() { a.Shell() }, 1400, 900))
	// 首屏卡片 0 在预取窗口内（不该被取消）。
	if asked.canceledURL("cover0") {
		t.Fatal("首屏可见的 cover0 不该被 Cancel")
	}
	// 滚到列表远处（远超预取窗口）。
	for i := 0; i < 3; i++ {
		tst.Scroll(700, 400, 0, 720)
		tst.Frame()
	}
	if !asked.canceledURL("cover0") {
		t.Fatal("滚出预取窗口后 cover0 应被 Cancel")
	}
}
