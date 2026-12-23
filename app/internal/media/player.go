package media

import (
	"errors"
	"fmt"
	"io"
	"log"
	"math"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/ebitengine/oto/v3"
	aacpcm "github.com/tphakala/go-aac/pcm"
	m4a "github.com/tphakala/go-m4a"
)

// Player 是 bili-FM 的音频播放器：HTTP 流 → AAC 解码 → WSOLA 变速 →
// 音量均衡 → 声卡输出。全程纯 Go，CGO_ENABLED=0 也能交叉编译。
type Player struct {
	mu sync.Mutex

	ctx     *oto.Context
	ctxRate int
	ctxCh   int

	op  *oto.Player
	cur *pipeline

	speed float64
	eqOn  bool
	vol   float64

	onProgress func(pos, dur float64)
	onEnded    func()
	onError    func(error)

	stopProgress chan struct{}

	// gen 是起播代号，见 Play。
	gen atomic.Uint64
}

// NewPlayer 建一个播放器。
func NewPlayer() *Player {
	return &Player{speed: 1, vol: 1}
}

// OnProgress 设置进度回调，约每 500ms 一次（pos/dur 单位秒）。
func (p *Player) OnProgress(fn func(pos, dur float64)) { p.onProgress = fn }

// OnEnded 设置播放结束回调。
func (p *Player) OnEnded(fn func()) { p.onEnded = fn }

// OnError 设置错误回调。
func (p *Player) OnError(fn func(error)) { p.onError = fn }

// Play 开始播放一个音频地址。headers 会附加到每个请求上（B 站 CDN 需要
// Referer 与 User-Agent）。不带地址刷新（探针 / 测试用）；播放器正常起播走
// PlayWithRefresh。
func (p *Player) Play(url string, headers map[string]string) error {
	return p.play(url, headers, nil)
}

// PlayWithRefresh 同 Play，并给 remoteFile 配置一个地址刷新回调：长时间
// 暂停 / 系统挂起后恢复，旧签名 URL 取后续 Range 可能 403/410；media 层
// 会在同一条流水线里换新地址继续读，不打断解码进度与缓冲。
func (p *Player) PlayWithRefresh(url string, headers map[string]string, refresh func() (string, error)) error {
	return p.play(url, headers, refresh)
}

func (p *Player) play(url string, headers map[string]string, refresh func() (string, error)) error {
	p.Stop()
	// 给这次起播一个代号。建流水线要发 HTTP（几秒级），期间用户完全可能
	// 又切了一首 —— 那时这一次的结果必须作废，否则两个 oto player 会
	// **同时**在拉数据（两首歌叠着放），而且先前那个永远关不掉。
	gen := p.gen.Add(1)

	rf, err := newRemoteFile(url, headers)
	if err != nil {
		return err
	}
	if refresh != nil {
		rf.setRefresh(refresh)
	}

	// 建流水线要发 HTTP 请求解析 MP4 头（几秒级），**绝不能握着 p.mu**：
	// UI 线程上的 SetSpeed/SetVolume 会一起干等（实测倍速切换卡过 22 秒）。
	// 先在锁外建好，再进锁只做一次交换。
	p.mu.Lock()
	rate, speed, eqOn := p.ctxRate, p.speed, p.eqOn
	p.mu.Unlock()

	pipe, err := newPipeline(rf, rate, speed, eqOn, p.ensureContext)
	if err != nil {
		// 建流水线失败时没人再持有 rf：不关的话这次起播的 context 和
		// 连接要挂到 30 秒超时才回收（HE-AAC 换流重试会连着发生两次）。
		rf.Close()
		return err
	}

	p.mu.Lock()
	defer p.mu.Unlock()
	if p.ctx == nil || p.gen.Load() != gen {
		// 上下文没建好，或期间已有更新的起播：关掉这次建好的，
		// 什么都不装。
		p.mu.Unlock()
		pipe.close()
		p.mu.Lock()
		return ErrSuperseded
	}
	// 安装前先关掉上一个（并发的起播可能在这之前装上了自己的）。
	if p.op != nil {
		p.op.Close()
		p.op = nil
	}
	if p.cur != nil {
		p.cur.close()
		p.cur = nil
	}
	if p.stopProgress != nil {
		close(p.stopProgress)
		p.stopProgress = nil
	}
	// 建流水线期间用户可能改过倍速/均衡，以**当前**值为准，
	// 不然这几秒里的改动会被建的时候那份快照吃掉。
	pipe.ws.SetSpeed(p.speed)
	pipe.eq.SetEnabled(p.eqOn)
	p.cur = pipe
	p.op = p.ctx.NewPlayer(pipe)
	p.op.SetVolume(p.vol)
	p.op.Play()

	p.stopProgress = make(chan struct{})
	go p.reportLoop(p.stopProgress)
	return nil
}

// ensureContext 保证有一个 oto 上下文，返回输出采样率。
//
// oto 明确不支持创建多个 context，所以上下文只在第一次播放时按当时流的
// 采样率建立；之后采样率不同的流由 pipeline 内的重采样器转换。
func (p *Player) ensureContext(rate, channels int) (int, error) {
	// Play 现在在锁外建流水线，所以这里自己加锁读已有的上下文。
	// oto.NewContext（开音频设备）本身也在锁外做，不然又会卡住 UI 线程。
	p.mu.Lock()
	have, ctxRate, ctxCh := p.ctx != nil, p.ctxRate, p.ctxCh
	p.mu.Unlock()
	if have {
		if channels != ctxCh {
			return 0, WrapKind(KindUnsupported, fmt.Errorf("media: 声道数从 %d 变成 %d，暂不支持", ctxCh, channels))
		}
		return ctxRate, nil
	}
	ctx, ready, err := oto.NewContext(&oto.NewContextOptions{
		SampleRate:   rate,
		ChannelCount: channels,
		Format:       oto.FormatSignedInt16LE,
		// 设备缓冲给足 150ms：底层驱动默认只有几十毫秒，网络抖一下就见底。
		// 我们的预读队列（1.5s）负责"不出现欠载"，这个缓冲负责"万一欠载了
		// 也不至于立刻爆音"。150ms 的延迟对音乐播放器无感知。
		BufferSize: 150 * time.Millisecond,
	})
	if err != nil {
		return 0, WrapKind(KindOutput, fmt.Errorf("media: 打开音频输出失败: %w", err))
	}
	<-ready
	p.mu.Lock()
	// 两个 goroutine 同时第一次起播时，先到的赢，后来者用已建好的。
	if p.ctx == nil {
		p.ctx, p.ctxRate, p.ctxCh = ctx, rate, channels
	} else {
		rate = p.ctxRate
	}
	p.mu.Unlock()
	return rate, nil
}

// Pause 暂停。
func (p *Player) Pause() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.op != nil {
		p.op.Pause()
	}
}

// Resume 继续。
func (p *Player) Resume() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.op != nil {
		p.op.Play()
	}
}

// Playing 报告是否正在播放。
func (p *Player) Playing() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.op != nil && p.op.IsPlaying()
}

// Stop 停止并释放当前流。
func (p *Player) Stop() {
	p.mu.Lock()
	stop := p.stopProgress
	p.stopProgress = nil
	op, cur := p.op, p.cur
	p.op, p.cur = nil, nil
	p.mu.Unlock()

	if stop != nil {
		close(stop)
	}
	if op != nil {
		op.Close()
	}
	if cur != nil {
		cur.close()
	}
}

// Close 停止播放。oto 的 context 不能关闭，随进程结束回收。
func (p *Player) Close() { p.Stop() }

// Ended 报告当前流水线是否已经读到流末尾（自然播完后 oto 的取数回调拿到
// EOF）。用于「播完后点播放」时判断应从头重播，而不是对已 EOF 的 oto player
// 调 Play（oto 的 mux 在 eof 且缓冲为空时会直接拒绝，进度就卡在末尾）。
func (p *Player) Ended() bool {
	p.mu.Lock()
	cur := p.cur
	p.mu.Unlock()
	if cur == nil {
		return false
	}
	return cur.ended()
}

// Err 返回当前流水线的终止错误（EOF / 解码失败 / 网络失败）；正常播放与
// 已停止返回 nil。只供上层决定「错误流水线上点播放要重建，不是 Resume」，
// 与 Position/Buffering 一样不拿 procMu/outMu。
func (p *Player) Err() error {
	p.mu.Lock()
	cur := p.cur
	p.mu.Unlock()
	if cur == nil {
		return nil
	}
	_, err := cur.state()
	return err
}

// Replay 从当前曲目的开头重新播放。用于自然播完后用户再点播放：
// 先重建解码位置（pipeline.seek(0) 会清掉 eof/done 与旧队列），再换一个新的
// oto player —— 旧 player 已经处于 eof 状态，直接 Play 会被 oto 拒绝。
func (p *Player) Replay() error {
	p.mu.Lock()
	cur, ctx := p.cur, p.ctx
	p.mu.Unlock()
	if cur == nil || ctx == nil {
		return errors.New("media: 当前没有在播放")
	}
	if err := cur.seek(0); err != nil {
		return err
	}

	p.mu.Lock()
	if p.cur != cur || p.ctx != ctx {
		p.mu.Unlock()
		return ErrSuperseded
	}
	old := p.op
	p.op = p.ctx.NewPlayer(cur)
	p.op.SetVolume(p.vol)
	p.op.Play()
	if p.stopProgress != nil {
		close(p.stopProgress)
	}
	stop := make(chan struct{})
	p.stopProgress = stop
	p.mu.Unlock()
	if old != nil {
		old.Close() // oto v3 里是 no-op；保留调用表达「旧播放器不再使用」
	}
	go p.reportLoop(stop)
	return nil
}

// SetSpeed 设置播放速度（0.5 ~ 3.0），变速不变调。
func (p *Player) SetSpeed(v float64) {
	if v <= 0 {
		return
	}
	p.mu.Lock()
	p.speed = v
	cur := p.cur
	p.mu.Unlock()
	if cur != nil {
		cur.ws.SetSpeed(v)
	}
}

// Speed 返回当前速度。
func (p *Player) Speed() float64 {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.speed
}

// SetEQ 开关音量均衡。
func (p *Player) SetEQ(on bool) {
	p.mu.Lock()
	p.eqOn = on
	cur := p.cur
	p.mu.Unlock()
	if cur != nil {
		cur.setEQ(on)
	}
}

// EQ 报告音量均衡是否开启。
func (p *Player) EQ() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.eqOn
}

// Volume 返回当前音量 0..1。
func (p *Player) Volume() float64 {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.vol
}

// SetVolume 设置音量 0..1。
func (p *Player) SetVolume(v float64) {
	p.mu.Lock()
	p.vol = math.Max(0, math.Min(1, v))
	op := p.op
	p.mu.Unlock()
	if op != nil {
		op.SetVolume(p.vol)
	}
}

// Position 返回当前播放位置（源音频的秒数）。
func (p *Player) Position() float64 {
	p.mu.Lock()
	cur := p.cur
	p.mu.Unlock()
	if cur == nil {
		return 0
	}
	return cur.position()
}

// Duration 返回总时长（秒）。
func (p *Player) Duration() float64 {
	p.mu.Lock()
	cur := p.cur
	p.mu.Unlock()
	if cur == nil {
		return 0
	}
	return cur.duration()
}

// Buffering 报告声卡此刻是否在等数据（起播、seek 后、或播放中欠载）。
// 暂停、播完、出错与已停止都不算：只问 oto player 是否还在播，并且只读
// 流水线的原子等待位，不碰网络/解码锁。
func (p *Player) Buffering() bool {
	// 与 Playing 一样握着 p.mu 读 op：Stop/Play 会在锁外 Close 旧 player，
	// 把 op.IsPlaying 放到锁外就有与 Close 并发调用的风险。p.mu 只保护指针
	// 与标量（不是网络/解码锁），这里等的是微秒级。
	p.mu.Lock()
	defer p.mu.Unlock()
	return bufferingNow(p.op != nil && p.op.IsPlaying(), p.cur)
}

// bufferingNow 把「oto 在播」与「流水线在等数据」合成一个只读结论。
// 抽成纯函数便于单测：暂停（playing=false）永远不忙，没有流水线也不忙。
func bufferingNow(playing bool, cur *pipeline) bool {
	return playing && cur != nil && cur.waitingForData()
}

// Buffered 返回当前曲目已预读到本地的媒体秒数（0 表示未知或还没开始）。
// 对应旧版 Web Audio 的 audio.buffered 末段，用于进度条上的缓冲段。
// 只读原子量，不会因为一次网络读而阻塞调用方。
func (p *Player) Buffered() float64 {
	p.mu.Lock()
	cur := p.cur
	p.mu.Unlock()
	if cur == nil {
		return 0
	}
	return cur.buffered()
}

// Underruns 返回当前曲目的欠载次数：就绪队列被声卡吃空、只能补静音的
// 次数。诊断「播着播着停一下」用（-memstats 会打出来）。
func (p *Player) Underruns() int {
	p.mu.Lock()
	cur := p.cur
	p.mu.Unlock()
	if cur == nil {
		return 0
	}
	return cur.Underruns()
}

// Seek 跳到指定秒数。
func (p *Player) Seek(seconds float64) error {
	p.mu.Lock()
	cur := p.cur
	p.mu.Unlock()
	if cur == nil {
		return errors.New("media: 当前没有在播放")
	}
	return cur.seek(seconds)
}

func (p *Player) reportLoop(stop chan struct{}) {
	t := time.NewTicker(500 * time.Millisecond)
	defer t.Stop()
	for {
		select {
		case <-stop:
			return
		case <-t.C:
			// 只握着 p.mu 取指针就放开：cur.state()/cur.position() 要拿
			// 流水线的锁，而那把锁会被 otor 取数据的 goroutine 在网络读时
			// 长期持有 —— 在 p.mu 里等它，UI 线程的 SetSpeed/SetVolume
			// 又会一起卡住（和 Play 那次是同一类问题）。
			p.mu.Lock()
			cur := p.cur
			p.mu.Unlock()
			ended, err := false, error(nil)
			if cur != nil {
				ended, err = cur.state()
			}
			if err != nil && p.onError != nil {
				p.onError(err)
				return
			}
			if cur == nil {
				continue
			}
			if p.onProgress != nil {
				p.onProgress(cur.position(), cur.duration())
			}
			if ended {
				if p.onEnded != nil {
					p.onEnded()
				}
				return
			}
		}
	}
}

// pipeline 是「解码 → 变速 → 均衡 → s16le 字节」的流水线，
// 实现 io.Reader 供 oto 拉取。
type pipeline struct {
	// ── 并发模型（这是播放不卡的关键）──────────────────────────
	//
	//   后台生产者 goroutine ──► 就绪队列（s16le 字节）──► oto 的取数回调
	//        拿 procMu，做网络 I/O      只拿 mu            只拿 mu，永不碰网络
	//
	// 取数回调是声卡饿了才来叫的，**绝不能让它碰网络**：一碰，网络抖动就
	// 直接变成爆音/卡顿（oto 的设备缓冲只有几十毫秒，一次 HTTP 往返就够
	// 让它见底）。所以解码提前在后台做，队列里始终留着约 1.5 秒的数据，
	// 回调只负责把字节搬走。
	//
	// 四把锁各管一块，互不嵌套等待：
	//   procMu —— 解码与它的输入缓冲、seek 重建
	//   outMu  —— 「变速→重采样→均衡→s16le」输出链与 WSOLA/重采样器的状态
	//   mu     —— 队列与对外状态（done/err/欠载计数）
	//   wsMu   —— 只有 ws 指针（position() 要读它，不能等 procMu/outMu）
	procMu sync.Mutex
	outMu  sync.Mutex

	rf   *remoteFile
	rd   streamDemuxer
	dec  *aacpcm.Decoder
	info m4a.Info
	// fragmented 表示这条流可以原地 seek（fMP4 / DASH），不用重开解析器。
	// fMP4 的 ftyp brand 常常是 isom（B 站 DASH 就是这样），不能只看 brand。
	fragmented bool

	channels int
	wsMu     sync.Mutex
	ws       *WSOLA
	eq       *Compressor
	// rs 在输出采样率与流的采样率不同时做转换，nil 表示不需要。
	rs *resampler

	// 处理链的临时缓冲（只在 procMu 内用）。
	src []byte
	flt []float32
	enc []byte
	// procEOF 表示输入已到末端（生产者在 procMu 内读写）。
	procEOF bool

	mu      sync.Mutex
	ready   []byte
	readyAt int

	// raw 是**解码后、变速/重采样/均衡之前**的源采样 float32 队列（大缓冲，
	// 约等于 5 秒的**输出**时长）。WSOLA 与重采样放在紧挨声卡的 finish 段
	// （只保留 eqTargetBytes ≈ 200ms 的输出），所以改倍速/开关均衡都只影响
	// 这 200ms，而不是等整段 5 秒缓冲播完。
	//
	// 之前 raw 存的是「已经按旧倍速变速过」的数据：用户调倍速后，新速度要等
	// 这段 5 秒播完才听得见。把 WSOLA 移到 finish 之后，源采样队列与倍速无关，
	// 改速度立刻作用于下一次输出（与均衡开关同一条 200ms 延迟）。
	raw       []float32
	rawAt     int
	rawEOF    bool
	wsFlushed bool
	eqWake    chan struct{}

	started bool
	eof     bool
	err     error
	done    bool
	under   int
	// waiting 表示声卡此刻在等数据：起播后尚未拿到第一块 PCM、seek 清空
	// 队列之后、或 Read 等到 readWait 仍没取到数据（欠载）。它是**只读状态**
	// 供界面显示，不参与播放/seek 的决策，也不拿 procMu/outMu —— 那两把锁
	// 会在网络读时被长期持有，界面线程等它们会卡住（见 PLAN 的锁模型）。
	waiting atomic.Bool
	// terminal 在流到末尾 / 出错 / 关闭后置真：界面读等待位时用它把残留的
	// waiting 收掉，不需要拿 procMu/outMu 去读 eof/err。它只作为只读闸门，
	// 观察 terminal 不会回写 waiting（见 waitingForData）。
	terminal atomic.Bool

	stop chan struct{}
	// wake 用来把生产者从「队列已满」的等待里叫醒（seek 之后要立刻续产）。
	wake chan struct{}
	once sync.Once
}

// aacProfileErr 给 HE-AAC（SBR/PS）解码错误挂上 media.ErrHEAAC 标记。
// 上层据此换一条 AAC-LC 音轨重试；其他解码错误原样返回。
func aacProfileErr(err error) error {
	if err != nil && errors.Is(err, aacpcm.ErrUnsupportedSBR) {
		// 两个 %w：既能 errors.Is(ErrHEAAC)，也保留 go-aac 的原始错误链。
		return fmt.Errorf("%w: %w", ErrHEAAC, err)
	}
	return err
}

// streamDemuxer 是流水线需要的解封装能力。*m4a.Reader 和 fmp4Stream 都
// 实现它：前者是通用 MP4（含无 sidx 的 fMP4），后者是 B 站 DASH 的
// 流式 fMP4（只下需要的分片，不在起播时扫描整条音轨）。
type streamDemuxer interface {
	Info() m4a.Info
	RawStream() io.Reader
	SeekTime(time.Duration) (int, int64, error)
	SeekSample(int) error
}

// openDemuxer 优先按带 sidx 的 fMP4 打开；不是这种流时退回 go-m4a。
func openDemuxer(rf *remoteFile) (streamDemuxer, error) {
	if st, err := newFMP4Stream(rf); err == nil {
		return st, nil
	} else if KindOf(err) == KindNetwork {
		// 网络错误重试一次 go-m4a 也没有意义，直接报给上层。
		return nil, err
	}
	if _, err := rf.Seek(0, io.SeekStart); err != nil {
		return nil, err
	}
	rd, err := m4a.NewReader(rf)
	if err != nil {
		return nil, WrapKind(KindUnsupported, fmt.Errorf("media: 解析 MP4 失败: %w", err))
	}
	return rd, nil
}

// newPipeline 建流水线。outRate 是音频上下文的采样率（0 表示还没建立，
// 此时用流的采样率）；ensure 负责在需要时建立上下文并返回它用的采样率。
func newPipeline(rf *remoteFile, outRate int, speed float64, eqOn bool, ensure func(rate, ch int) (int, error)) (*pipeline, error) {
	rd, err := openDemuxer(rf)
	if err != nil {
		return nil, err
	}
	info := rd.Info()
	dec, err := aacpcm.NewDecoder(rd.RawStream(), aacpcm.WithRawStream(info.ASC))
	if err != nil {
		return nil, WrapKind(KindDecode, fmt.Errorf("media: 打开 AAC 解码器失败: %w", aacProfileErr(err)))
	}
	rate, err := ensure(info.SampleRate, info.Channels)
	if err != nil {
		return nil, err
	}
	fragmented := fragmentedBrand(info.Brand)
	if _, ok := rd.(*fmp4Stream); ok {
		fragmented = true
	}
	p := &pipeline{
		rf: rf, rd: rd, dec: dec, info: info,
		fragmented: fragmented,
		channels:   info.Channels,
		ws:         NewWSOLA(info.Channels, speed, 0),
		// 均衡在重采样之后跑，采样率用**输出**采样率。
		eq:     NewCompressor(info.Channels, rate),
		eqWake: make(chan struct{}, 1),
	}
	if info.SampleRate != rate {
		p.rs = newResampler(info.Channels, info.SampleRate, rate)
	}
	if eqOn {
		p.eq.SetEnabled(true)
	}
	p.stop, p.wake = make(chan struct{}), make(chan struct{}, 1)
	// 起播时队列是空的：在拿到第一块真正的 PCM 之前都算等待（不是按
	// 「样本是否为零」判断——静音音频也是有效数据）。
	p.waiting.Store(true)
	go p.pump()
	go p.finish()
	return p, nil
}

// readAheadFrames 是 raw 源采样队列维持的水位：约 5 秒的**输出**时长。
//
// 原来是 1.5 秒，用户报「这一段播完了、下一段还没加载」的停顿：跨 512KB
// 块边界时要等一次 HTTP 往返，CDN 抖一下（几百 ms 到几秒）就够把缓冲吃空，
// oto 只好补静音。5 秒 × 48kHz × 2ch × 4B ≈ 1.9MB，代价可以忽略；
// seek/切歌会重建流水线，不会因此变钝。
//
// raw 现在是源采样（变速之前），所以按当前倍速换算：3x 时多存 3 倍源采样，
// 才能保证听感上仍有 5 秒的输出缓冲；0.5x 时少存，内存反而更省。倍速有
// 正常档位上限（0.5~3），这里再夹一道防止外部 MPRIS 传进离谱值。
func (p *pipeline) readAheadFrames() int {
	speed := 1.0
	if ws := p.wsNow(); ws != nil {
		speed = ws.Speed()
	}
	if speed < 0.25 {
		speed = 0.25
	} else if speed > 4 {
		speed = 4
	}
	frames := int(float64(p.info.SampleRate) * 5 * speed)
	// 倍速越高，5 秒输出对应的源采样越多。给源缓冲一个 10 秒上限（48k
	// 立体声 float32 约 3.8MB），避免 3x/4x 时为了 5 秒输出把内存翻几倍。
	if limit := p.info.SampleRate * 10; frames > limit {
		frames = limit
	}
	return frames
}

// eqRate 是输出采样率（均衡/重采样之后的采样率）。
func (p *pipeline) eqRate() int {
	if p.rs != nil {
		return p.rs.outRate
	}
	return p.info.SampleRate
}

// eqTargetBytes 是「已过均衡、等着被声卡搬走」的 s16le 字节数：约 200ms。
// 均衡开关只对这段生效，所以切换延迟 ≈ 200ms（原版 Web Audio 是实时图，
// 0 延迟；200ms 以内听感上就是「立刻」）。
func (p *pipeline) eqTargetBytes() int {
	return p.eqRate() * p.channels * 2 / 5
}

// pump 是后台生产者：把解码后的源采样填进 raw 队列到水位。变速、重采样
// 与均衡都在 finish 段贴近声卡做（见 finish）。
//
// 解码（含网络读）在 procMu 里做，但输出链不再等这把锁：finish 只用 outMu，
// 所以网络抖动不会让已经解码好的音频停住。seek 会同时拿 procMu + outMu，
// 保证重建解码器/变速器时没有旧数据的追加或处理在进行。
func (p *pipeline) pump() {
	for {
		water := p.readAheadFrames()
		p.mu.Lock()
		pending := (len(p.raw) - p.rawAt) / p.channels
		idle := pending >= water || p.rawEOF
		p.mu.Unlock()
		if p.stopped() {
			return
		}
		if idle {
			select {
			case <-p.stop:
				return
			case <-p.wake:
			case <-time.After(20 * time.Millisecond):
			}
			continue
		}

		// procMu 包住「解码 + 入队」：seek 在这把锁上等，就不会出现
		// 「produce 返回后、append 之前 seek 清空了队列，旧块又被追加回来」
		// 的竞态（旧实现有这个窗口）。
		p.procMu.Lock()
		chunk, ended, err := p.produceLocked()
		if err != nil {
			p.mu.Lock()
			// 没带类别的都当解码失败：网络类的错误在 remote.go 里已带
			// KindNetwork（WrapKind 会保留根因，不会被这里盖掉）。
			// aacProfileErr 只给 HE-AAC 挂标记，其他错误不动。
			p.err, p.rawEOF = WrapKind(KindDecode, aacProfileErr(err)), true
			p.terminal.Store(true)
			p.mu.Unlock()
			p.procMu.Unlock()
			p.nudgeEQ()
			return
		}
		if len(chunk) > 0 {
			p.mu.Lock()
			p.raw = append(p.raw, chunk...)
			p.mu.Unlock()
		}
		if ended {
			// 流真的到头了（不是"这块还没攒够"——那种情况 chunk 也是空的，
			// 但后面还有数据）。之后进 idle 分支等 seek 唤醒。
			p.mu.Lock()
			p.rawEOF = true
			p.mu.Unlock()
		}
		p.procMu.Unlock()
		if len(chunk) > 0 || ended {
			p.nudgeEQ()
		}
	}
}

// finish 是「变速 → 重采样 → 均衡 → s16le」这一段：从 raw 源采样队列取
// 一小段，处理完放进 ready。它保持 ready 只有 eqTargetBytes（约 200ms），
// 所以改倍速 / 开关均衡都只影响这一段，不会等 5 秒大缓冲播完。
//
// WSOLA 必须**单线程**推进（它的输入游标、OLA 缓冲、相似度模板都是状态），
// 这里由 outMu 串行化；seek 也拿 outMu 后重建 WSOLA，避免处理到一半被换掉。
func (p *pipeline) finish() {
	const maxFrames = 1024
	for {
		p.mu.Lock()
		pending := (len(p.raw) - p.rawAt) / p.channels
		readyBytes := len(p.ready) - p.readyAt
		rawEOF, wsFlushed := p.rawEOF, p.wsFlushed
		if readyBytes >= p.eqTargetBytes() || (pending == 0 && !rawEOF) ||
			(pending == 0 && rawEOF && wsFlushed) {
			if pending == 0 && rawEOF && wsFlushed {
				p.eof = true
				p.terminal.Store(true)
			}
			p.mu.Unlock()
			if p.stopped() {
				return
			}
			select {
			case <-p.stop:
				return
			case <-p.eqWake:
			case <-time.After(10 * time.Millisecond):
			}
			continue
		}
		p.mu.Unlock()

		p.outMu.Lock()
		// outMu 等到以后重新读一次：pump 可能刚追加了新的一批。
		p.mu.Lock()
		pending = (len(p.raw) - p.rawAt) / p.channels
		readyBytes = len(p.ready) - p.readyAt
		rawEOF, wsFlushed = p.rawEOF, p.wsFlushed
		if readyBytes >= p.eqTargetBytes() || (pending == 0 && !rawEOF) ||
			(pending == 0 && rawEOF && wsFlushed) {
			p.mu.Unlock()
			p.outMu.Unlock()
			continue
		}

		var chunk []float32
		if pending > 0 {
			// 只取到「补满 ready 目标」为止，绝不把大缓冲一次全过完。
			wantFrames := (p.eqTargetBytes() - readyBytes) / (p.channels * 2)
			if wantFrames < 1 {
				wantFrames = 1
			}
			if wantFrames > pending {
				wantFrames = pending
			}
			if wantFrames > maxFrames {
				wantFrames = maxFrames
			}
			n := wantFrames * p.channels
			chunk = make([]float32, n)
			copy(chunk, p.raw[p.rawAt:p.rawAt+n])
			p.rawAt += n
			if p.rawAt >= len(p.raw) {
				p.raw, p.rawAt = p.raw[:0], 0
			} else if p.rawAt > 1<<19 {
				p.raw = append(p.raw[:0], p.raw[p.rawAt:]...)
				p.rawAt = 0
			}
		}
		flush := pending == 0 && rawEOF && !wsFlushed
		if flush {
			p.wsFlushed = true
		}
		p.mu.Unlock()

		ws := p.wsNow()
		if ws == nil {
			p.outMu.Unlock()
			continue
		}
		var out []float32
		switch {
		case len(chunk) > 0:
			out = ws.Push(chunk)
		case flush:
			out = ws.Flush()
		}
		if p.rs != nil && len(out) > 0 {
			out = p.rs.Push(out)
		}
		if len(out) > 0 {
			if p.eq != nil {
				p.eq.Process(out)
			}
			p.mu.Lock()
			p.ready = append(p.ready, appendS16(nil, out)...)
			p.started = true
			p.mu.Unlock()
		}
		p.outMu.Unlock()
	}
}

// nudgeEQ 把 finish 从等待里叫醒。
func (p *pipeline) nudgeEQ() {
	select {
	case p.eqWake <- struct{}{}:
	default:
	}
}

// stopped 报告 stop 是否已关闭。
func (p *pipeline) stopped() bool {
	select {
	case <-p.stop:
		return true
	default:
		return false
	}
}

// nudge 把生产者从等待里叫醒（seek 之后要立刻接着产）。
func (p *pipeline) nudge() {
	select {
	case p.wake <- struct{}{}:
	default:
	}
}

func (p *pipeline) close() {
	// 先叫停生产者：它可能在网络读里，等它把 procMu 让出来再动解码器；
	// 输出链也停下来，避免 close 之后 finish 还在推进 WSOLA。
	p.once.Do(func() { close(p.stop) })
	// 已关闭的流水线不再「等数据」：旧界面的转圈不能挂在这里。
	p.terminal.Store(true)
	p.waiting.Store(false)
	// 取消远端在途请求要放在等 procMu 之前：pump 可能正卡在一次 HTTP
	// 读里，先取消才能让它立即返回，而不是最多等 30 秒超时。
	if p.rf != nil {
		p.rf.Close()
	}
	p.procMu.Lock()
	p.outMu.Lock()
	defer p.outMu.Unlock()
	defer p.procMu.Unlock()
	if p.dec != nil {
		_ = p.dec.Reset(nil)
	}
	// 切歌后旧 pipeline 马上不可达，但大缓冲要等 GC 才还；主动清掉引用，
	// 让下一次 GC（播放路径上的 trimMemory）能立刻把这几 MB 收回。只有
	// 在 pump/finish 都已停下、两把处理锁都在手里时才清，避免读到半截。
	p.mu.Lock()
	p.raw, p.rawAt = nil, 0
	p.ready, p.readyAt = nil, 0
	p.mu.Unlock()
	p.src, p.flt, p.enc = nil, nil, nil
	p.setWS(nil)
	p.eq, p.rs, p.rd = nil, nil, nil
}

func (p *pipeline) duration() float64 {
	return p.info.Duration.Seconds()
}

// buffered 返回已预读到本地的媒体秒数：远端下载到的字节占比 × 总时长。
// B 站音频是 AAC（近似恒定码率），字节占比与时长占比基本一致，用来画
// 进度条上的缓冲段足够（原版 Web Audio 的 buffered 也是按块跳的）。
// 只读原子量与不可变字段，不碰 procMu/mu，界面线程可以直接调。
func (p *pipeline) buffered() float64 {
	if p.rf == nil {
		return 0
	}
	dur := p.info.Duration.Seconds()
	total := p.rf.Size()
	if dur <= 0 || total <= 0 {
		return 0
	}
	end := p.rf.ReadAhead()
	if end < 0 {
		end = 0
	} else if end > total {
		end = total
	}
	return dur * float64(end) / float64(total)
}

// wsNow 取当前的变速器指针（不阻塞在流水线锁上）。
func (p *pipeline) wsNow() *WSOLA {
	p.wsMu.Lock()
	ws := p.ws
	p.wsMu.Unlock()
	return ws
}

// setWS 换变速器（seek 重建时）。
func (p *pipeline) setWS(ws *WSOLA) {
	p.wsMu.Lock()
	p.ws = ws
	p.wsMu.Unlock()
}

func (p *pipeline) position() float64 {
	ws := p.wsNow()
	if ws == nil {
		return 0
	}
	return float64(ws.SourcePosition()) / float64(p.info.SampleRate)
}

// waitingForData 是界面线程读的等待位：原子量 + stop channel 的非阻塞读，
// 不拿 procMu/outMu/mu。它是**只读谓词**：关闭 / EOF / 出错之后返回 false，
// 但不清 waiting —— 并发 seek 可能刚在 p.mu 里复位 terminal 并置上 waiting，
// 这里回写就会把新 seek 的信号吃掉。状态清理由各写点在 p.mu 里完成。
func (p *pipeline) waitingForData() bool {
	if !p.waiting.Load() {
		return false
	}
	return !p.stopped() && !p.terminal.Load()
}

func (p *pipeline) state() (ended bool, err error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.done, p.err
}

// ended 报告这条流水线是否已经读到末尾（Read 已经返回过 io.EOF）。
func (p *pipeline) ended() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.done
}

// seek 跳到指定秒数：重建解封装器，用 ReadFrame 跳过前面若干帧
// （只定位不decoding，比解码丢弃快得多），再重建解码器。
// setEQ 切换均衡。
//
// **不要拿流水线的锁**：Compressor 自己就有锁（SetEnabled/Process 都走它），
// 而流水线锁会被 Read（oto 取数据的 goroutine）在网络读时长期持有 —— 在它
// 上面等，UI 线程会一起卡住（实测 toggleEQ 卡过 22 秒）。
func (p *pipeline) setEQ(on bool) {
	p.eq.SetEnabled(on)
}

// seekFrameSamples 估算每帧的源采样数，仅用于 SeekTime 不可用时的回退定位。
// 用**媒体总采样数**（presented Duration + EncoderDelay priming）除以帧数：
// 只除以 presented 会在有 edit list 时偏小，按平均帧长折算帧号就会系统性偏移。
// AAC-LC 帧长固定 1024，这里只是兜底。
func seekFrameSamples(info m4a.Info) int {
	frameSamples := 1024
	if info.FrameCount > 0 {
		mediaSamples := info.Duration.Seconds()*float64(info.SampleRate) + float64(info.EncoderDelay)
		frameSamples = int(math.Round(mediaSamples / float64(info.FrameCount)))
	}
	return frameSamples
}

// seekFrame 选 seek 目标所在的源帧下标。
//
// 优先用 demuxer 的 SeekTime：go-m4a 按 presentation time 在 stts 的**精确
// 帧长**上定位（不是平均帧长），并且感知 edit list 的 priming；流式 fMP4
// （fmp4Stream）则用 sidx 分片 + trun 采样时长定位。两者成功时内部都已经
// 把读游标移到目标帧，调用方不用再 SeekSample；ok=false 表示 SeekTime 不可用
// （无 timing / edit list 形状不规整 / 时间越界），frame 是按平均帧长估算的，
// 调用方需自行 SeekSample 定位。
func seekFrame(rd streamDemuxer, seconds float64, frameSamples int) (frame int, ok bool) {
	if sample, _, err := rd.SeekTime(time.Duration(seconds * float64(time.Second))); err == nil {
		return sample, true
	}
	return int(seconds * float64(rd.Info().SampleRate) / float64(frameSamples)), false
}

// seekStartSample 返回 WSOLA 的起始 SourcePosition，单位是**呈现采样**。
//
// WSOLA 的 skip 只是「输入流第 0 个采样对应的绝对位置」这个坐标系原点，改它
// 不会丢/补任何音频（WSOLA 永远从输入的第 0 个采样开始合成），只影响
// SourcePosition 报出来的进度。WSOLA 的输入是**源采样**（变速/重采样之前），
// 所以除以源采样率；而原版（HTMLAudio 的 currentTime）报的是呈现时间，所以
// 这里用 seconds × 源采样率、**不加** EncoderDelay —— 加了进度条会比原版快
// 一个 priming（AAC-LC 约 21ms），seek 落点也会比点击位置偏后。
func seekStartSample(seconds float64, sampleRate int) int {
	return int(seconds * float64(sampleRate))
}

// fragmentedBrand 报告 ftyp major brand 是不是分片 MP4（CMAF / DASH）。
//
// go-m4a 没有导出「是否分片」，但 B 站 DASH 音轨实测是 iso5；合流 mp4 是
// isom / mp42 / M4A 。认错不会播错：分片流误判成普通流只是多一次重解析，
// 普通流误判成分片流则走原地 SeekTime（库明确支持任意位置重定位）。
func fragmentedBrand(brand string) bool {
	switch strings.TrimRight(brand, "\x00 ") {
	case "iso5", "iso6", "dash", "msdh", "msix", "cmfc", "cmff":
		return true
	}
	return false
}

func (p *pipeline) seek(seconds float64) error {
	// 同时拿 procMu 与 outMu：前者停住解码/入队，后者停住 WSOLA 输出链。
	// 顺序固定 procMu → outMu（pump 只拿 procMu，finish 只拿 outMu），
	// 不会互相等成死锁。取数回调只碰 mu，不受影响。
	p.procMu.Lock()
	p.outMu.Lock()
	defer p.outMu.Unlock()
	defer p.procMu.Unlock()

	if seconds < 0 {
		seconds = 0
	}
	dur := p.info.Duration.Seconds()
	if dur > 0 && seconds >= dur {
		// SeekTime 不接受「呈现区间的最后半 tick」（go-m4a 文档），拖到
		// 最右端会定位失败、退回平均帧长估算；fMP4 的原地 seek 还可能
		// 从旧游标继续读。留 1ms 余量，落点仍在最后一帧里。
		seconds = dur - 0.001
		if seconds < 0 {
			seconds = 0
		}
	}

	frameSamples := seekFrameSamples(p.info)

	// fMP4（DASH 音轨）重新 m4a.NewReader 会把整条流的 moof 再扫一遍：
	// 4 分钟的歌约 5MB、几小时的视频几百 MB，而且是在 procMu/outMu 里
	// 同步做（拖动一次进度条就等一次）。有 sidx 的流由 fmp4Stream 直接
	// 按分片原地 SeekTime；无 sidx 的 go-m4a fMP4 也支持任意位置原地
	// SeekTime（含 EOF 之后），这类流都不必重开。合流 mp4 保持原来的
	// 「重开 + 重新解析」路径不变。
	rd := p.rd
	if rd == nil || !p.fragmented {
		if _, err := p.rf.Seek(0, io.SeekStart); err != nil {
			return err
		}
		var err error
		rd, err = m4a.NewReader(p.rf)
		if err != nil {
			return WrapKind(KindUnsupported, fmt.Errorf("media: 重新解析失败: %w", err))
		}
	}
	// 先把读游标定位到目标所在帧。优先 SeekTime（内部已 SeekSample，且按
	// presentation time 感知 priming），不可用时退回按平均帧长估算 + SeekSample
	// ——之前是逐帧 ReadFrame 跳过，跳一小时要发 ~15 万个请求，seek 卡死就卡在这。
	frame, ok := seekFrame(rd, seconds, frameSamples)
	if !ok {
		log.Printf("SeekTime 不可用（退回按平均帧长估算）")
		// 估算可能因 priming/滤镜舍入落到最后一帧之后；夹进帧表再定位，
		// 免得 SeekSample 报错后从旧游标继续读（fMP4 原地 seek 时尤其明显）。
		if frame < 0 {
			frame = 0
		}
		if n := p.info.FrameCount; n > 0 && frame >= n {
			frame = n - 1
		}
		if frame > 0 {
			if err := rd.SeekSample(frame); err != nil {
				log.Printf("seek 定位到帧 %d 失败（退回顺序读）: %v", frame, err)
			}
		}
	}
	dec, err := aacpcm.NewDecoder(rd.RawStream(), aacpcm.WithRawStream(p.info.ASC))
	if err != nil {
		return WrapKind(KindDecode, fmt.Errorf("media: 重新打开解码器失败: %w", aacProfileErr(err)))
	}

	p.rd, p.dec = rd, dec
	p.procEOF = false
	outRate := p.eqRate()
	p.setWS(NewWSOLA(p.channels, p.wsNow().Speed(), seekStartSample(seconds, p.info.SampleRate)))
	// 重采样器也带跨块历史；seek 后必须重建，否则旧位置尾巴会混进新位置。
	if p.info.SampleRate != outRate {
		p.rs = newResampler(p.channels, p.info.SampleRate, outRate)
	} else {
		p.rs = nil
	}
	if p.eq.Enabled() {
		p.eq.SetEnabled(true)
	}
	// 丢掉跳转前解码/变速/均衡好的数据：不清的话会先把旧位置的声音放出来。
	p.mu.Lock()
	p.ready, p.readyAt = p.ready[:0], 0
	p.raw, p.rawAt = p.raw[:0], 0
	p.wsFlushed = false
	p.eof, p.done, p.err, p.rawEOF = false, false, nil, false
	p.terminal.Store(false)
	// 队列已清空：在下一块真正的 PCM 被取走之前，界面应显示等待。
	// terminal 与 waiting 必须在同一个 p.mu 临界区里改：take 在锁内清
	// waiting，锁外写会让「清掉后又置真」的顺序反过来，丢掉这次 seek 的
	// 等待信号。
	p.waiting.Store(true)
	p.mu.Unlock()
	p.nudge()
	p.nudgeEQ()
	return nil
}

// Read 实现 io.Reader，供 oto 拉取 s16le 字节。
//
// 用循环而不是让 fillLocked 自我递归：WSOLA 可能一次读不满一帧（倍速越高、
// 每次要的输入越多；流式源每次只给一块也很常见），递归会在这种时候一直
// 压栈。这里循环到有产出、或读到流末端为止。
// readWait 是队列空时取数回调最多等多久。到此为止就是欠载 ——
// 宁可补一小段静音让声卡继续走，也不要让设备缓冲彻底见底（那是爆音）。
const readWait = 120 * time.Millisecond

// Read 实现 io.Reader，供 oto 拉取。**只碰就绪队列，绝不做 I/O。**
func (p *pipeline) Read(b []byte) (int, error) {
	// 零长度读不是「等数据」：直接返回，别白等一个 readWait 再补零。
	if len(b) == 0 {
		return 0, nil
	}
	if n := p.take(b); n > 0 {
		return n, nil
	}
	deadline := time.Now().Add(readWait)
	for {
		p.mu.Lock()
		eof, err := p.eof, p.err
		p.mu.Unlock()
		if eof {
			p.mu.Lock()
			p.done = true
			// 播完 / 出错不是缓冲：转圈必须立刻收掉。与 done 同一个临界区，
			// 免得并发的 seek 在中间复位 terminal / 置上 waiting 又被这里清掉。
			p.terminal.Store(true)
			p.waiting.Store(false)
			p.mu.Unlock()
			if err != nil {
				return 0, err
			}
			return 0, io.EOF
		}
		if n := p.take(b); n > 0 {
			return n, nil
		}
		if !time.Now().Before(deadline) {
			break
		}
		select {
		case <-p.stop:
			p.waiting.Store(false)
			return 0, io.EOF
		case <-time.After(4 * time.Millisecond):
		}
	}
	// 欠载：补静音。这样声卡的节奏不被打断，网络恢复后声音自然接上。
	// 到这里才标记「在等数据」：普通缓冲边界上 finish 会在 readWait 内补上，
	// 不会闪一下转圈。
	p.waiting.Store(true)
	for i := range b {
		b[i] = 0
	}
	p.mu.Lock()
	p.under++
	p.mu.Unlock()
	return len(b), nil
}

// take 从就绪队列搬走至多 len(b) 字节。
func (p *pipeline) take(b []byte) int {
	p.mu.Lock()
	defer p.mu.Unlock()
	n := copy(b, p.ready[p.readyAt:])
	p.readyAt += n
	if n > 0 {
		// 真正的 PCM 字节被取走（哪怕全是零样本）就不再等待。
		p.waiting.Store(false)
	}
	// 队列读完就归零；长期运行则偶尔压缩一次，避免底层数组无限增长。
	switch {
	case p.readyAt >= len(p.ready):
		p.ready, p.readyAt = p.ready[:0], 0
	case p.readyAt > 1<<18:
		p.ready = append(p.ready[:0], p.ready[p.readyAt:]...)
		p.readyAt = 0
	}
	return n
}

// Underruns 报告欠载次数（诊断用：数字大说明预读水位不够或网络太差）。
func (p *pipeline) Underruns() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.under
}

// produceLocked 解码一块源采样（s16le → float32），不做变速/重采样。
// 调用方必须持有 procMu。ended 表示输入已到末端；变速器由 finish 在
// 输出侧推进（这样改倍速不用等已经变速好的大缓冲播完）。
func (p *pipeline) produceLocked() ([]float32, bool, error) {
	const want = 4096 // 每次解码的采样帧数
	if p.procEOF {
		return nil, true, nil
	}
	if len(p.src) < want*p.channels*2 {
		p.src = make([]byte, want*p.channels*2)
	}
	n, err := io.ReadFull(p.dec, p.src)
	if n == 0 && err != nil {
		p.procEOF = true
		p.flt = nil
		return nil, true, nil
	}
	frames := n / (p.channels * 2)
	if frames == 0 {
		return nil, false, nil
	}

	if cap(p.flt) < frames*p.channels {
		p.flt = make([]float32, frames*p.channels)
	}
	p.flt = p.flt[:frames*p.channels]
	for i := 0; i < frames*p.channels; i++ {
		p.flt[i] = float32(int16(uint16(p.src[2*i])|uint16(p.src[2*i+1])<<8)) / 32768
	}
	return p.flt, false, nil
}

// appendS16 把交错 float32 转成 s16le 字节。
func appendS16(dst []byte, src []float32) []byte {
	for _, v := range src {
		x := v * 32767
		if x > 32767 {
			x = 32767
		} else if x < -32768 {
			x = -32768
		}
		u := uint16(int16(x))
		dst = append(dst, byte(u), byte(u>>8))
	}
	return dst
}
