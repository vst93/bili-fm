package main

import (
	"errors"
	"time"

	"github.com/vst93/bili-fm/app/internal/bilibili"
	"github.com/vst93/bili-fm/app/internal/media"
)

// 暂停 / 系统挂起后恢复播放的断流兜底。
//
// 背景：B 站音频地址是带时效签名的 CDN URL。应用暂停很久或系统挂起后回来，
// 流水线还握着旧 URL；恢复后播放器先吃几秒已解码缓冲，随后后台 pump 去取
// 下一块 Range 时旧 URL 可能已经 403/410。媒体层（remoteFile）会先尝试原地
// 刷新地址并续读；若刷新也暂时失败（网络尚未就绪 / 刷新接口抖动），流水线
// 会带上 KindNetwork 终止，reportLoop 回调 OnError，界面就会停在错误态。
//
// 这里做第二层兜底：对可分网络错误按当前播放位置自动重新走一遍「取地址 →
// 建流水线 → seek 回原位置 → 继续播放」，带退避重试；成功后用户只看到短暂
// 的起播忙态，不会掉到错误提示。手动再点播放也会走同一条重建路径（见
// togglePlay 的 c.mp.Err() 分支），而不是对错误流水线 Resume。

// audioRecoveryDelays 是自动重连的重试间隔（第一次立即试）。总等待约 5 秒，
// 覆盖系统唤醒后网络/接口短时间未就绪；之后仍失败才弹错误，用户点播放可再试。
var audioRecoveryDelays = []time.Duration{
	0,
	500 * time.Millisecond,
	1500 * time.Millisecond,
	3000 * time.Millisecond,
}

// cancelAudioRecovery 作废所有在途的自动重连（新起播 / 打开视频窗时调用）。
func (c *controller) cancelAudioRecovery() {
	c.audioRecoverGen.Add(1)
}

// isRecoverableAudioError 报告这次播放错误是否值得重取地址续播。只有网络类
// （URL 过期 403/410、CDN 连接失败、读响应中断）会自愈；解码/格式/输出错误
// 换地址也救不了，直接按原错误文案提示。
func isRecoverableAudioError(err error) bool {
	return err != nil && media.KindOf(err) == media.KindNetwork
}

// audioRecoveryPosition 取断流时的续播位置：优先引擎当前位置（包含缓冲里
// 已经播到的那几秒），引擎报 0 时退回界面最后进度。
func (c *controller) audioRecoveryPosition() float64 {
	pos := 0.0
	if c.mp != nil {
		pos = c.mp.Position()
	}
	if pos <= 0 && c.app != nil {
		pos = c.app.Pos
	}
	if pos < 0 {
		pos = 0
	}
	return pos
}

// handleAudioPlaybackError 在界面线程处理音频引擎的运行中错误。
func (c *controller) handleAudioPlaybackError(err error) {
	a := c.app
	if a == nil || c.quitting {
		return
	}
	// 视频窗占着声音时，后台残留音频流水线的错误不该弹提示或把音频抢回来。
	// 关闭视频窗时 applyVideoClose 会恢复音频位置 / 状态。
	if a.VideoOpen {
		return
	}
	// 正在起播初始化或自动重连：旧流水线迟到的错误不能把新流程的状态清掉。
	if a.Buffering {
		return
	}
	if !isRecoverableAudioError(err) || a.Current() == nil {
		c.failAudioPlayback(err)
		return
	}
	c.startAudioRecovery(c.audioRecoveryPosition(), a.PlaybackRequestID, err)
}

// failAudioPlayback 是最终失败：停掉状态并给用户原版的分类提示。
func (c *controller) failAudioPlayback(err error) {
	a := c.app
	if a == nil {
		return
	}
	a.Playing = false
	a.Buffering = false
	a.Waiting = false
	if err != nil {
		a.NotifyType("error", audioErrorMessage(err))
	}
}

// startAudioRecovery 从 pos 处重新取地址并恢复播放。调用方在界面线程。
func (c *controller) startAudioRecovery(pos float64, reqID int, cause error) {
	a := c.app
	if a == nil || a.Current() == nil || c.quitting {
		if cause != nil {
			c.failAudioPlayback(cause)
		}
		return
	}
	track := *a.Current()
	aid, cid := int(track.Aid), int(track.Cid)
	if aid == 0 || cid == 0 {
		c.failAudioPlayback(cause)
		return
	}
	gen := c.audioRecoverGen.Add(1)
	a.Buffering = true
	a.Waiting = false
	a.Playing = false
	a.Buffered = 0
	a.Status = ""
	a.Update(func() {})
	go c.recoverAudioLoop(gen, reqID, aid, cid, pos, cause)
}

// recoverAudioLoop 是后台重连循环：重取 DASH / 合流地址 → 建流水线 →
// 定位回原位置 → 恢复播放。每一步都检查 stale（换集 / 开视频 / 退出）。
func (c *controller) recoverAudioLoop(gen int64, reqID, aid, cid int, pos float64, cause error) {
	a := c.app
	lastErr := cause
	isStale := func() bool {
		if c.quitting || c.audioRecoverGen.Load() != gen || a.PlaybackRequestID != reqID {
			return true
		}
		return a.VideoOpen
	}

	for i, delay := range audioRecoveryDelays {
		if i > 0 && !waitAudioRecovery(delay, isStale) {
			return
		}
		if isStale() {
			return
		}
		played := false
		res := startAudioSource(aid, cid,
			func(aid, cid int) bilibili.PlayURLInfo { return c.bl.GetDashAudioByCid(aid, cid) },
			func(aid, cid int) bilibili.PlayURLInfo { return c.bl.GetUrlByCid(aid, cid) },
			func(url string, refresh audioURLRefresh) error {
				if isStale() {
					return media.ErrSuperseded
				}
				if err := c.mp.PlayWithRefresh(url, audioHeaders, refresh); err != nil {
					return err
				}
				played = true
				return nil
			},
			isStale)
		if res.Err != nil {
			if errors.Is(res.Err, media.ErrSuperseded) {
				// play 已经成功安装又被取代：如果是视频窗/退出造成的，确保
				// 新装的流水线不要出声；换集的情况交给新起播的 Play 覆盖。
				if played && (c.quitting || a.VideoOpen) {
					c.mp.Pause()
				}
				return
			}
			lastErr = res.Err
			// 解码 / 格式 / 空地址等非网络错误换地址救不了，立即失败。
			if !isRecoverableAudioError(res.Err) {
				break
			}
			continue
		}

		// 新流水线默认从 0 起播；先暂停，跳到断流位置，再继续，避免从开头
		// 漏一声。Seek 走新 URL（失败会重试/刷新）。
		c.mp.Pause()
		if pos > 0.5 {
			if err := c.mp.Seek(pos); err != nil {
				lastErr = err
				c.mp.Stop()
				continue
			}
		}
		if isStale() {
			// 已经有更新的起播 / 视频窗接手：不要碰新流水线（Player.Play 的
			// 起播代号也已经让后来者接管旧的被取代）。直接退出。
			return
		}
		c.mp.Resume()

		a.Update(func() {
			if c.quitting || c.audioRecoverGen.Load() != gen || a.PlaybackRequestID != reqID || a.VideoOpen {
				return
			}
			c.applyCurrentPlaybackSettings()
			a.Buffering = false
			a.Waiting = c.audioBuffering()
			a.Playing = c.audioPlaying()
			a.Dur = c.mp.Duration()
			a.Pos, a.SeekValue = pos, pos
			a.Status = ""
			c.syncMediaTrack()
			// 重连刚恢复就再次断流时，OnError 可能因 Buffering 尚未来得及
			// 清掉而被忽略；补查当前引擎错误，继续下一轮恢复。
			if err := c.mp.Err(); err != nil {
				c.handleAudioPlaybackError(err)
				return
			}
			// 重连期间用户拖过进度条：Buffering 期间 seek 已排队，这里补执行。
			if a.HasPendingSeek {
				target := a.PendingSeek
				a.HasPendingSeek = false
				c.seek(target)
			}
		})
		return
	}

	// 所有重试都失败：落回错误态；用户点播放会再次进入 startAudioRecovery。
	a.Update(func() {
		if c.quitting || c.audioRecoverGen.Load() != gen || a.PlaybackRequestID != reqID || a.VideoOpen {
			return
		}
		a.Buffering = false
		a.Waiting = false
		a.Playing = false
		a.Status = ""
		c.syncMediaTrack()
		if lastErr != nil {
			a.NotifyType("error", audioErrorMessage(lastErr))
		}
	})
}

// waitAudioRecovery 等待 d，其间每 200ms 检查一次 stale（换集 / 关窗 / 退出
// 时立即结束等待，不把旧重连拖在后台）。
func waitAudioRecovery(d time.Duration, isStale func() bool) bool {
	if d <= 0 {
		return !isStale()
	}
	deadline := time.Now().Add(d)
	for {
		if isStale() {
			return false
		}
		remain := time.Until(deadline)
		if remain <= 0 {
			return true
		}
		step := 200 * time.Millisecond
		if remain < step {
			step = remain
		}
		time.Sleep(step)
	}
}
