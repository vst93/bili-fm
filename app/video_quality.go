package main

// 视频窗「清晰度」切换：主窗这一侧。
//
// 一次 playurl 已经把账号有权限的 AVC 轨道全给出了（见
// internal/bilibili.GetDashAVByCidQn），所以切档位不用再请求接口：从缓存的
// 轨道里重选一条、起一份新的本地 HLS 会话（dashhls），再让已开着的原生窗
// 原地换源（video.Manager.SwitchSource）—— 保留位置 / 暂停态 / 倍速 / 音量。
//
// 账号权限：B 站按账号权限决定 dash.video 里有哪些轨道；可选档位就是从实际
// 返回的轨道推出来的（bilibili.VideoQualities），所以不会列出点了播不了的
// 档位。万一请求档位没拿到（权限 / 稿件缺档），PickDashVideoTrack 会退到
// 不高于它的最高档，并把**实际**档位回写到设置面板。

import (
	"runtime"
	"strconv"

	"github.com/vst93/bili-fm/app/internal/bilibili"
	"github.com/vst93/bili-fm/app/internal/video"
	"github.com/vst93/bili-fm/app/internal/view"
)

// videoTrackSnapshot 是当前这一集缓存的 DASH 轨道（主窗 goroutine 取地址后
// 记下来，清晰度切换只在本机重选，不重新请求接口）。
type videoTrackSnapshot struct {
	aid, cid int
	duration float64
	audio    bilibili.DashTrack
	videos   []bilibili.DashTrack
	combined string // 合流 mp4 兜底地址（与 Options.SrcFallback 同一条）
	quality  int    // 当前选中的 qn
}

// rememberVideoTracks 记下当前这一集的轨道缓存（切集 / 关窗会清掉）。
func (c *controller) rememberVideoTracks(s videoTrackSnapshot) {
	c.videoTracksMu.Lock()
	c.videoTracks = s
	c.videoTracksMu.Unlock()
}

// clearVideoTracks 清掉轨道缓存并作废在途的清晰度切换。
func (c *controller) clearVideoTracks() {
	c.videoQualityGen.Add(1)
	c.videoTracksMu.Lock()
	c.videoTracks = videoTrackSnapshot{}
	c.videoTracksMu.Unlock()
}

func (c *controller) videoTracksSnapshot() videoTrackSnapshot {
	c.videoTracksMu.Lock()
	defer c.videoTracksMu.Unlock()
	return c.videoTracks
}

// toQualityOptions 把 bilibili 的档位列表翻成设置面板用的类型。
func toQualityOptions(list []bilibili.VideoQuality) []view.QualityOption {
	if len(list) == 0 {
		return nil
	}
	out := make([]view.QualityOption, 0, len(list))
	for _, q := range list {
		out = append(out, view.QualityOption{QN: q.QN, Label: q.Label})
	}
	return out
}

// switchVideoQuality 在界面线程处理设置面板里的清晰度点击：先落盘偏好，再
// 后台换源（不重新请求接口，只重选缓存里的轨道 + 起新的本地 HLS 会话）。
func (c *controller) switchVideoQuality(qn int) {
	a := c.app
	if a == nil {
		return
	}
	// 偏好落盘：用户选的是「以后也按这一档请求」，即使当前账号权限只给到
	// 较低档，也记住他的选择（下次登录 / 大会员生效后直接生效）。
	if a.VideoQuality != qn {
		a.VideoQuality = qn
		if c.kv != nil {
			_ = c.kv.SetString(prefVideoQuality, strconv.Itoa(qn))
		}
	}
	if c.vid == nil || !a.VideoOpen {
		return
	}
	if !c.vid.NativeActive() {
		a.NotifyType("warning", "清晰度切换只支持原生播放（WebView 播放固定使用 360P 合流）")
		a.Update(func() {})
		return
	}
	snap := c.videoTracksSnapshot()
	if snap.cid == 0 || snap.aid == 0 {
		return
	}
	if t := a.Current(); t == nil || int(t.Aid) != snap.aid || int(t.Cid) != snap.cid {
		return
	}
	speed := a.Speed
	openID := c.videoOpenID.Load()
	c.videoQualityGen.Add(1)
	gen := c.videoQualityGen.Load()
	go func() {
		stale := func() bool {
			return c.videoOpenID.Load() != openID || c.videoQualityGen.Load() != gen
		}
		if video.PreferProgressive(runtime.GOOS, speed) {
			runOnUI(a, !a.Hidden(), func() {
				if stale() {
					return
				}
				a.NotifyType("warning", "当前倍速下暂不支持切换清晰度（>2 倍速使用合流播放）")
			})
			return
		}
		v := bilibili.PickDashVideoTrack(snap.videos, qn)
		if !v.Usable() {
			runOnUI(a, !a.Hidden(), func() {
				if stale() {
					return
				}
				a.NotifyType("warning", "这一档清晰度当前不可用（可能受 B 站账号权限限制）")
			})
			return
		}
		if stale() {
			return
		}
		session := c.newVideoHLSSession(v, snap.audio, snap.duration, true, speed)
		if session == nil {
			runOnUI(a, !a.Hidden(), func() {
				if stale() {
					return
				}
				a.NotifyType("error", "切换清晰度失败：分片源不可用")
			})
			return
		}
		// 「换源 + 关旧会话」串行化：连点两档时，前一次可能在等主线程时被
		// 后一次超车，锁内复查代号就能让旧的那个直接放弃、关掉自己的会话。
		c.videoQualityMu.Lock()
		if stale() {
			c.videoQualityMu.Unlock()
			_ = session.Close()
			return
		}
		if err := c.vid.SwitchSource(session.URL(), snap.combined); err != nil {
			c.videoQualityMu.Unlock()
			_ = session.Close()
			runOnUI(a, !a.Hidden(), func() {
				if stale() {
					return
				}
				a.NotifyType("error", actionFailText("切换清晰度", err))
			})
			return
		}
		// 换源成功：新的 HLS 会话接管（旧会话在这里关掉），面板回写实际档位。
		c.setHLSSession(session)
		actual := v.ID
		qualities := toQualityOptions(bilibili.VideoQualities(snap.videos))
		c.rememberVideoTracks(videoTrackSnapshot{
			aid:      snap.aid,
			cid:      snap.cid,
			duration: snap.duration,
			audio:    snap.audio,
			videos:   snap.videos,
			combined: snap.combined,
			quality:  actual,
		})
		c.videoQualityMu.Unlock()
		runOnUI(a, !a.Hidden(), func() {
			if stale() {
				return
			}
			c.vid.SetVideoQuality(actual, qualities)
			if actual != qn {
				for _, q := range qualities {
					if q.QN == actual {
						a.NotifyType("warning", "当前账号无权限观看该清晰度，已切换到 "+q.Label)
						break
					}
				}
			}
			a.Update(func() {})
		})
	}()
}
