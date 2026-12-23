package view

import "time"

// testerClock 是测试用的「随帧推进」虚拟时钟：1.0 的 ui.Tester 不再暴露
// Now，而 scrollHoldNow 这类注入点需要一个与无头帧同步推进的时间源。
// 每读一次前进 16ms（与 Tester 的 refresh 一致），Advance/Frame 的推进
// 因此与旧版的 tt.Now 等价。
type testerClock struct{ t time.Time }

func newTesterClock() *testerClock { return &testerClock{t: time.Now()} }

func (c *testerClock) Now() time.Time {
	c.t = c.t.Add(16 * time.Millisecond)
	return c.t
}
