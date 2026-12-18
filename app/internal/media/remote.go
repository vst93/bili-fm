package media

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// remoteFile 把一个支持 Range 的 HTTP 资源包成 io.ReadSeeker，
// 供 MP4 解封装器随机访问。
//
// B 站的音频是渐进式 MP4，解封装要先读 moov，再按需读 mdat；直接每次
// Read 都发一个请求会慢得没法用，所以这里按块缓冲：一次抓 512KB，
// 顺序读时几乎不产生额外请求。
//
// **跨块的下一块是异步预取的**：同步取块要等一次 HTTP 往返（B 站 CDN 抖动时
// 几百 ms 到几秒），一旦正好赶上就绪队列见底，听感就是「这一段播完了、下一段
// 还没来」的卡顿。现在每取到一块就顺手把紧随其后的那块在后台抓下来，读到块尾
// 时直接换上；网络抖动只影响「再下一块」，被 5 秒的解码水位吸收。
type remoteFile struct {
	client *http.Client
	// url 可能在播放途中过期：refresh 回调用于重新取同一资源的签名地址，
	// urlMu 保护浏览器 goroutine 与后台预取同时读到一致的新 URL。
	urlMu     sync.RWMutex
	url       string
	refresh   func() (string, error)
	refreshMu sync.Mutex
	headers   map[string]string
	ctx       context.Context
	cancel    context.CancelFunc
	closeOnce sync.Once

	// chunk 是单次 Range 请求的字节数。默认 remoteChunk；fMP4 起播时
	// newFMP4Stream 会把它调小，避免为了一次 512KB 请求在慢网下等到超时。
	chunk int64

	// noRange 为真表示上游不支持 Range，只能顺序读。
	noRange bool

	mu    sync.Mutex
	size  int64
	buf   []byte // 当前块
	start int64  // 当前块在资源里的起始偏移
	pos   int64  // 逻辑读位置
	err   error

	// 异步预取的「下一块」。pfGen 是代号：seek / 换块会让在途的预取结果作废。
	// 锁序：任何地方都先拿 f.mu 再拿 pfMu（预取 goroutine 只拿 pfMu）。
	pfMu    sync.Mutex
	pfStart int64
	pfBuf   []byte
	pfBusy  bool
	pfGen   uint64

	// readHigh 是「已经从远端取到的最高字节偏移」，给进度条的缓冲段用。
	// 用原子量而不是 f.mu：f.mu 在网络读期间是被 held 住的，界面线程
	// 不能为了读一个进度数字去等一次 HTTP 往返（见 PLAN 的「锁里做 I/O」）。
	readHigh atomic.Int64
}

// remoteChunk 是一块的大小。B 站音频 128kbps 时 512KB ≈ 32 秒，块边界很少；
// 顺序读时预取又让跨块不产生同步等待。fMP4 起播会把它调小（见 fmp4.go），
// 所以读块大小一律走 f.chunk，不要再写死这个常量。
const remoteChunk = 512 << 10

// remoteChunkRetries 是同步/预取取块遇到网络错误或 5xx 时的重试次数
// （不含首次）。CDN 抖动是常态，一次失败就整首报错太脆。
const remoteChunkRetries = 2

// remoteChunkRefreshLimit 是单次取块遇到 403/404/410 时最多换几次新
// 签名地址。B 站 CDN 的 playurl 地址有时效（长时间暂停 / 系统挂起后
// 恢复，旧链接再取后续 Range 就 403）；换新地址成功应当继续读同一份
// 流，而不是让解码流水线永久出错。限制次数防止刷新回调自身返回旧地址
// 时死循环。
const remoteChunkRefreshLimit = 2

// errNoURLRefresh 表示这个 remoteFile 没有配置刷新回调（例如探针 / 测试）。
var errNoURLRefresh = errors.New("media: 没有可用的播放地址刷新器")

// currentURL 读取当前签名地址（fetchChunkOnce 与刷新回调可能并发）。
func (f *remoteFile) currentURL() string {
	f.urlMu.RLock()
	u := f.url
	f.urlMu.RUnlock()
	return u
}

// setRefresh 配置「重新获取同一资源地址」的回调。Player.PlayWithRefresh
// 在开始建流水线之前调用；其它调用方（blprobe）可不配。
func (f *remoteFile) setRefresh(fn func() (string, error)) {
	f.urlMu.Lock()
	f.refresh = fn
	f.urlMu.Unlock()
}

// refreshURLIf 在 usedURL 收到过期类状态（401/403/404/410）时向回调要
// 新地址。多个并发取块同时撞 403 时只让第一个真正调用回调，其余复用
// 已经换好的地址；refreshMu 串行化刷新，urlMu 只保护字段读写，刷新回调
// 本身在锁外执行（它可能发一次 playurl HTTP 请求，不能阻塞读 URL）。
func (f *remoteFile) refreshURLIf(usedURL string) (string, error) {
	f.refreshMu.Lock()
	defer f.refreshMu.Unlock()
	if cur := f.currentURL(); cur != "" && cur != usedURL {
		return cur, nil
	}
	f.urlMu.RLock()
	fn := f.refresh
	f.urlMu.RUnlock()
	if fn == nil {
		return "", errNoURLRefresh
	}
	next, err := fn()
	if err != nil {
		return "", err
	}
	if err := f.ctx.Err(); err != nil {
		return "", err
	}
	next = strings.TrimSpace(next)
	if next == "" {
		return "", errors.New("media: 刷新后的播放地址为空")
	}
	f.urlMu.Lock()
	f.url = next
	f.urlMu.Unlock()
	return next, nil
}

// isExpiredStatus 报告上游状态码是否属于「签名播放地址过期 / 资源已换位置」。
// 这类状态码重试旧 URL 没有意义，但重新取一次 playurl 地址后通常能继续。
func isExpiredStatus(code int) bool {
	switch code {
	case http.StatusUnauthorized, http.StatusForbidden, http.StatusNotFound, http.StatusGone:
		return true
	}
	return false
}

// newRemoteFile 先发一个 Range: bytes=0-0 探出总长度与是否支持 Range。
func newRemoteFile(url string, headers map[string]string) (*remoteFile, error) {
	client := &http.Client{Timeout: 30 * time.Second}
	ctx, cancel := context.WithCancel(context.Background())
	f := &remoteFile{client: client, url: url, headers: headers, ctx: ctx, cancel: cancel, size: -1, chunk: remoteChunk}

	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		cancel()
		return nil, err
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	req.Header.Set("Range", "bytes=0-0")
	resp, err := client.Do(req)
	if err != nil {
		cancel()
		return nil, WrapKind(KindNetwork, err)
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<20))

	switch resp.StatusCode {
	case http.StatusPartialContent:
		cr := resp.Header.Get("Content-Range")
		if i := lastIndexByte(cr, '/'); i >= 0 {
			if n, err := strconv.ParseInt(cr[i+1:], 10, 64); err == nil {
				f.size = n
			}
		}
		if f.size < 0 {
			cancel()
			return nil, WrapKind(KindNetwork, errors.New("media: 上游 Range 响应缺少总长度"))
		}
	case http.StatusOK:
		// 上游不支持 Range：只能顺序读，长度取 Content-Length。
		if n, err := strconv.ParseInt(resp.Header.Get("Content-Length"), 10, 64); err == nil {
			f.size = n
		}
		f.noRange = true
	default:
		// 最常见的一类：CDN 给了 403/404（链接过期、需要 Referer）。
		cancel()
		return nil, WrapKind(KindNetwork, fmt.Errorf("media: 上游返回 %d", resp.StatusCode))
	}
	return f, nil
}

// Size 返回资源总长度（-1 表示未知）。
func (f *remoteFile) Size() int64 { return f.size }

// Close 取消这个文件所有在途 / 后续的 HTTP 请求，并清掉当前块与预取块。
//
// 切歌时旧 pipeline 会立刻被换掉；如果不取消，上一首的预取请求还会在后台
// 跑最多 30 秒，并各自押着 512KB 块。连续切歌时这些「已经没人听的数据」
// 会叠起来，正是用户观察到的「越播内存越高」的一部分（见 player.close）。
func (f *remoteFile) Close() {
	f.closeOnce.Do(func() {
		if f.cancel != nil {
			f.cancel()
		}
		f.mu.Lock()
		f.buf = nil
		f.err = context.Canceled
		f.mu.Unlock()
		f.pfMu.Lock()
		f.pfGen++
		f.pfBuf = nil
		f.pfStart = -1
		f.pfBusy = false
		f.pfMu.Unlock()
	})
}

func (f *remoteFile) Seek(offset int64, whence int) (int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var abs int64
	switch whence {
	case io.SeekStart:
		abs = offset
	case io.SeekCurrent:
		abs = f.pos + offset
	case io.SeekEnd:
		if f.size < 0 {
			return 0, errors.New("media: 长度未知，无法从末尾定位")
		}
		abs = f.size + offset
	default:
		return 0, errors.New("media: 非法的 whence")
	}
	if abs < 0 {
		return 0, errors.New("media: 定位到负偏移")
	}
	f.pos = abs
	// 缓冲读数要跟着走：跳到现存块之外时旧数据已经被丢掉，读数必须
	// 回退（否则进度条的缓冲段会显示一段其实已经没有的数据）。
	// 落在现存块内则保持不变——那块数据还在，缓冲确实延伸到它末尾。
	if f.buf == nil || abs < f.start || abs >= f.start+int64(len(f.buf)) {
		f.readHigh.Store(abs)
		// 跳到当前块之外：除非落点正好在「已经预取 / 正在预取」的那块里，
		// 否则在途的预取是给旧位置准备的，作废。
		if !f.prefetchCoversLocked(abs) {
			f.invalidatePrefetchLocked()
		}
	}
	return abs, nil
}

func (f *remoteFile) Read(p []byte) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err != nil {
		return 0, f.err
	}
	if f.size >= 0 && f.pos >= f.size {
		return 0, io.EOF
	}
	// 命中当前块就直接从里面取。
	if f.buf != nil && f.pos >= f.start && f.pos < f.start+int64(len(f.buf)) {
		off := f.pos - f.start
		n := copy(p, f.buf[off:])
		f.pos += int64(n)
		return n, nil
	}
	if err := f.fillLocked(); err != nil {
		f.err = err
		return 0, err
	}
	if len(f.buf) == 0 {
		return 0, io.EOF
	}
	off := f.pos - f.start
	if off < 0 || off >= int64(len(f.buf)) {
		return 0, io.EOF
	}
	n := copy(p, f.buf[off:])
	f.pos += int64(n)
	return n, nil
}

// fetchChunk 从 start 起抓一块（带重试）。不碰 f 的锁，供同步取块与
// 后台预取共用。
//
// 遇到签名地址过期（401/403/404/410）先调用 refresh 换新地址再重试同一块；
// 其它网络错误 / 5xx / 429 按原节奏重试。刷新失败也保留最后一次错误给上层，
// 由上层决定是否做完整流水线重连。
func (f *remoteFile) fetchChunk(start int64) ([]byte, error) {
	var lastErr error
	refreshes := 0
	for attempt := 0; attempt <= remoteChunkRetries; {
		if attempt > 0 {
			if !sleepCtx(f.ctx, time.Duration(150*(1<<uint(attempt-1)))*time.Millisecond) {
				return nil, f.ctx.Err()
			}
		}
		if err := f.ctx.Err(); err != nil {
			return nil, err
		}
		data, retry, expired, usedURL, err := f.fetchChunkOnce(start)
		if err == nil {
			return data, nil
		}
		lastErr = err
		if expired {
			if refreshes >= remoteChunkRefreshLimit {
				return nil, lastErr
			}
			if next, rerr := f.refreshURLIf(usedURL); rerr == nil && next != "" {
				refreshes++
				// 新地址不消耗普通网络重试次数，立即再试同一块。
				continue
			} else if rerr != nil {
				if ctxErr := f.ctx.Err(); ctxErr != nil {
					return nil, ctxErr
				}
				lastErr = WrapKind(KindNetwork, fmt.Errorf("media: 刷新过期播放地址失败: %w", rerr))
				retry = true
			}
		}
		if !retry || attempt == remoteChunkRetries {
			return nil, lastErr
		}
		attempt++
	}
	return nil, lastErr
}

// fetchChunkOnce 发一次 Range 请求。返回的 retry 表示这个错误值得重试
// （网络错误 / 5xx / 429 / 过期状态），expired 表示需要先刷新签名地址；
// usedURL 供刷新判重（并发请求可能已经换过地址）。
func (f *remoteFile) fetchChunkOnce(start int64) (data []byte, retry, expired bool, usedURL string, err error) {
	usedURL = f.currentURL()
	req, err := http.NewRequestWithContext(f.ctx, "GET", usedURL, nil)
	if err != nil {
		return nil, false, false, usedURL, err
	}
	for k, v := range f.headers {
		req.Header.Set(k, v)
	}
	if !f.noRange {
		chunk := f.chunk
		if chunk <= 0 {
			chunk = remoteChunk
		}
		end := start + chunk - 1
		if f.size > 0 && end >= f.size {
			end = f.size - 1
		}
		req.Header.Set("Range", fmt.Sprintf("bytes=%d-%d", start, end))
	}
	resp, err := f.client.Do(req)
	if err != nil {
		return nil, true, false, usedURL, WrapKind(KindNetwork, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusPartialContent && resp.StatusCode != http.StatusOK {
		expired := isExpiredStatus(resp.StatusCode)
		retry := expired || resp.StatusCode >= 500 || resp.StatusCode == http.StatusTooManyRequests ||
			resp.StatusCode == http.StatusRequestTimeout
		return nil, retry, expired, usedURL, WrapKind(KindNetwork, fmt.Errorf("media: 取块失败，上游返回 %d", resp.StatusCode))
	}
	data, err = io.ReadAll(resp.Body)
	if err != nil {
		return nil, true, false, usedURL, WrapKind(KindNetwork, err)
	}
	return data, false, false, usedURL, nil
}

// sleepCtx 等 d 或 ctx 取消；取消返回 false（调用方立即退出，不再发请求）。
func sleepCtx(ctx context.Context, d time.Duration) bool {
	if d <= 0 {
		return ctx.Err() == nil
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
		return true
	}
}

// fillLocked 从 f.pos 起取一块：优先用后台预取好的那块（不产生同步等待），
// 否则同步取，取到之后再把下一块排进预取。
func (f *remoteFile) fillLocked() error {
	if data, ok := f.takePrefetchLocked(); ok {
		f.adoptLocked(data)
		f.prefetchNextLocked()
		return nil
	}
	// 预取没命中（首次、seek 之后、或预取还在路上）：作废在途结果，同步取。
	f.invalidatePrefetchLocked()
	data, err := f.fetchChunk(f.pos)
	if err != nil {
		return err
	}
	f.adoptLocked(data)
	f.prefetchNextLocked()
	return nil
}

// adoptLocked 把一块数据装成当前块（调用方持有 f.mu）。
func (f *remoteFile) adoptLocked(data []byte) {
	f.buf, f.start = data, f.pos
	if end := f.start + int64(len(data)); end > f.readHigh.Load() {
		f.readHigh.Store(end)
	}
}

// takePrefetchLocked 取走「正好覆盖 f.pos」的预取块（调用方持有 f.mu）。
func (f *remoteFile) takePrefetchLocked() ([]byte, bool) {
	f.pfMu.Lock()
	defer f.pfMu.Unlock()
	if f.pfBuf == nil || f.pfStart != f.pos {
		return nil, false
	}
	data := f.pfBuf
	f.pfBuf = nil
	f.pfStart = -1
	return data, true
}

// prefetchNextLocked 把当前块之后的那块排进后台抓取（调用方持有 f.mu）。
func (f *remoteFile) prefetchNextLocked() {
	if f.noRange || f.buf == nil {
		return
	}
	next := f.start + int64(len(f.buf))
	if f.size >= 0 && next >= f.size {
		return
	}
	f.pfMu.Lock()
	if f.pfStart == next && (f.pfBuf != nil || f.pfBusy) {
		f.pfMu.Unlock()
		return
	}
	f.pfGen++
	gen := f.pfGen
	f.pfStart, f.pfBuf, f.pfBusy = next, nil, true
	f.pfMu.Unlock()
	go func() {
		data, err := f.fetchChunk(next)
		if f.ctx.Err() != nil {
			return
		}
		f.pfMu.Lock()
		if gen == f.pfGen {
			f.pfBusy = false
			if err == nil {
				f.pfBuf = data
				if end := next + int64(len(data)); end > f.readHigh.Load() {
					f.readHigh.Store(end)
				}
			} else {
				f.pfStart = -1
			}
		}
		f.pfMu.Unlock()
	}()
}

// prefetchCoversLocked 报告 abs 是否落在预取（已完成或在途）的那块里。
// 调用方持有 f.mu。
func (f *remoteFile) prefetchCoversLocked(abs int64) bool {
	f.pfMu.Lock()
	defer f.pfMu.Unlock()
	if f.pfStart < 0 {
		return false
	}
	if f.pfBuf != nil {
		return abs >= f.pfStart && abs < f.pfStart+int64(len(f.pfBuf))
	}
	chunk := f.chunk
	if chunk <= 0 {
		chunk = remoteChunk
	}
	return f.pfBusy && abs >= f.pfStart && abs < f.pfStart+chunk
}

// invalidatePrefetchLocked 让在途的预取结果作废（调用方持有 f.mu）。
func (f *remoteFile) invalidatePrefetchLocked() {
	f.pfMu.Lock()
	f.pfGen++
	f.pfBuf = nil
	f.pfStart = -1
	f.pfMu.Unlock()
}

// ReadAhead 返回已从远端取到的最高字节偏移（0..Size）。
// 只读原子量，不拿 f.mu，界面线程可以直接调。
func (f *remoteFile) ReadAhead() int64 { return f.readHigh.Load() }

func lastIndexByte(s string, b byte) int {
	for i := len(s) - 1; i >= 0; i-- {
		if s[i] == b {
			return i
		}
	}
	return -1
}
