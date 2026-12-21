package video

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/vst93/bili-fm/app/internal/view"
)

// TestSwitchSourcePreservesPlaybackState 钉住清晰度切换的换源语义：保留进度 /
// 暂停态 / 倍速 / 静音 / 音量，关闭旧播放器，并把新源写进 opts（失败处理按
// 新地址退回合流）。
func TestSwitchSourcePreservesPlaybackState(t *testing.T) {
	for _, playing := range []bool{false, true} {
		old := &stubPlayer{ready: true, playing: playing, pos: 37 * time.Second}
		next := &stubPlayer{ready: true}
		m := New()
		var opened string
		m.openNative = func(src string) (playerAPI, error) {
			opened = src
			return next, nil
		}
		o := Options{Src: "http://old/master.m3u8", SrcFallback: "http://local/combined.mp4", Title: "一集", Speed: 2}
		n := stubNativeWindow(o, old)
		n.settings.Speed = 2
		n.settings.Muted = true
		n.settings.Volume = 0.4
		n.qualities = []view.QualityOption{{QN: 16, Label: "360P"}, {QN: 80, Label: "1080P"}}
		n.quality = 16
		m.wireNativeSource(n, o, "linux")
		m.native = n

		if err := m.SwitchSource("http://new/master.m3u8", o.SrcFallback); err != nil {
			t.Fatalf("SwitchSource: %v", err)
		}
		if opened != "http://new/master.m3u8" {
			t.Errorf("打开的是 %q，想要新分片源", opened)
		}
		if n.pl != next || !old.closed {
			t.Fatal("没有换上新的播放器 / 没关掉旧的")
		}
		if next.playing != playing {
			t.Errorf("播放态没接上：旧 %v 新 %v", playing, next.playing)
		}
		if next.rate != 2 || !next.muted || next.vol != 0.4 {
			t.Errorf("播放参数没接上：rate=%v muted=%v vol=%v", next.rate, next.muted, next.vol)
		}
		if !slices.Equal(next.seeks, []time.Duration{37 * time.Second}) {
			t.Errorf("进度没接上：%v", next.seeks)
		}
		if n.opts.Src != "http://new/master.m3u8" || n.opts.SrcFallback != o.SrcFallback {
			t.Errorf("换源后 opts 没更新：%+v", n.opts)
		}
	}
}

// TestSwitchSourceKeepsOldOnOpenFailure 打不开新源时保留旧播放器与旧源。
func TestSwitchSourceKeepsOldOnOpenFailure(t *testing.T) {
	old := &stubPlayer{ready: true, playing: true, pos: 10 * time.Second}
	m := New()
	m.openNative = func(string) (playerAPI, error) { return nil, errors.New("打不开") }
	o := Options{Src: "http://old/master.m3u8", SrcFallback: "http://local/combined.mp4"}
	n := stubNativeWindow(o, old)
	m.wireNativeSource(n, o, "linux")
	m.native = n
	if err := m.SwitchSource("http://new/master.m3u8", o.SrcFallback); err == nil {
		t.Fatal("新源打不开时应报错")
	}
	if n.pl != old || old.closed {
		t.Error("失败时不该动旧播放器")
	}
	if n.opts.Src != "http://old/master.m3u8" {
		t.Errorf("失败时 opts 不该被改：%+v", n.opts)
	}
}

// TestSwitchSourceWithoutNative 没有原生窗（webview 回退）时返回哨兵错误。
func TestSwitchSourceWithoutNative(t *testing.T) {
	m := New()
	if err := m.SwitchSource("http://new/master.m3u8", ""); !errors.Is(err, ErrNoNativeWindow) {
		t.Fatalf("想要 ErrNoNativeWindow，得到 %v", err)
	}
}

// TestSetVideoQualityWritesBack 钉住主窗换源成功后的回写：档位列表与当前
// 选中 qn 都要落到外壳（面板下一帧就按实际档位显示）。
func TestSetVideoQualityWritesBack(t *testing.T) {
	n := &nativeWindow{pl: &stubPlayer{playing: true, ready: true}}
	ch := &view.VideoChrome{}
	n.chrome = ch
	m := New()
	m.native = n
	qs := []view.QualityOption{{QN: 80, Label: "1080P"}, {QN: 64, Label: "720P"}}
	m.SetVideoQuality(64, qs)
	if n.quality != 64 || len(n.qualities) != 2 {
		t.Fatalf("窗口状态没更新：quality=%d qualities=%v", n.quality, n.qualities)
	}
	if ch.Quality != 64 || len(ch.Qualities) != 2 {
		t.Fatalf("外壳没收到回写：quality=%d qualities=%v", ch.Quality, ch.Qualities)
	}
}

// TestSwitchSourceRebuildsVideoLayer 钉住画面层随播放器换代重建：ui.Video
// 只认创建时的 *ui.VideoPlayer，换源后必须推 plSig 让 Dynamic 重挂画面层，
// 否则新播放器的帧不会进渲染树（画面冻在旧播放器最后一帧 —— 用户报的
// 「切清晰度卡住，关窗重开才生效」）。
func TestSwitchSourceRebuildsVideoLayer(t *testing.T) {
	old := &stubPlayer{ready: true, playing: true, pos: 12 * time.Second}
	next := &stubPlayer{ready: true}
	m := New()
	m.openNative = func(string) (playerAPI, error) { return next, nil }
	o := Options{Src: "http://old/master.m3u8", SrcFallback: "http://local/combined.mp4"}
	n := stubNativeWindow(o, old)
	n.title = "一集"
	m.wireNativeSource(n, o, "linux")
	m.native = n

	tt := ui.NewTester(n.viewAll, 320, 200)
	tt.Frame()
	if n.plSig == nil {
		t.Fatal("viewAll 没有建出播放器换代信号")
	}
	before := n.plSig.Peek()
	if err := m.SwitchSource("http://new/master.m3u8", o.SrcFallback); err != nil {
		t.Fatalf("SwitchSource: %v", err)
	}
	if got := n.plSig.Peek(); got <= before {
		t.Errorf("换源后 plSig 没推进（%d → %d），画面层不会重建", before, got)
	}
	tt.Frame()
}
