package view

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func pick[T any](cond bool, a, b T) T {
	if cond {
		return a
	}
	return b
}

// compactCount 把数量转成「1.2万」这样的短文本（原版 formatCompactCount）。
// compactCount 是三键数值（点赞/投币/收藏）的显示（原版
// formatCompactCount）：≥1亿 → x.x亿，≥100万 → 整数 w，≥1万 → x.x w。
func compactCount(n int64) string {
	switch {
	case n >= 100000000:
		return fmt.Sprintf("%.1f亿", float64(n)/1e8)
	case n >= 1000000:
		return fmt.Sprintf("%dw", n/10000)
	case n >= 10000:
		return fmt.Sprintf("%.1fw", float64(n)/1e4)
	default:
		return fmt.Sprint(n)
	}
}

// fanCount 是 UP 空间表头的粉丝数（原版 upVideoList 的 formatNumber）：
// ≥1万 显示「x.x万」——注意这里用的是「万」，与 compactCount 的「w」不同，
// 原版两个函数就是两套写法。
func fanCount(n int64) string {
	if n >= 10000 {
		return fmt.Sprintf("%.1f万", float64(n)/1e4)
	}
	return fmt.Sprint(n)
}

// onlineCountText 是「N 人在看」里的 N（对齐 B 站网页播放器那个气泡）。
// 不足一万给确切数字 —— 实时量，缩小了就看不出人在动；一万以上才缩写。
// 与 compactCount 不同（那是三个互动键的固定格式，≥100万 用「w」），
// 也与 fanCount 不同（粉丝数从不展示确切值）。
func onlineCountText(n int64) string {
	if n >= 10000 {
		return fmt.Sprintf("%.1f万", float64(n)/1e4)
	}
	return fmt.Sprint(n)
}

// pubdateCandidates 把卡片里的发布时间字符串展开成「具体 → 抽象」的候选阶梯
// （原版 pubdateCandidates / dateFormLadder，轮 30）。
//
// 只有完整的 yyyy-MM-DD 可能放不下、需要按列宽降级；其余形态（今天 / 昨天 /
// N天前 / MM-DD / 无法解析的原串）都足够短，作为唯一候选原样显示。
func pubdateCandidates(value string, now time.Time) []string {
	raw := strings.TrimSpace(value)
	if raw == "" {
		return nil
	}
	// 快路径：卡片里的发布时间绝大多数是短形态（09-11 / 昨天 / 3天前），而
	// layout "2006-01-02" 只接受**正好 10 位、第 4/7 位是连字符**的串（1 位
	// 月份/日期它也拒绝）。先挡掉它们，就不会为每张卡每帧白建一个
	// time.ParseError —— 那是一次 fmt 级别的分配，无头 profile 里曾占全部
	// 对象的 ~11%（卡片 meta 行每帧都重算）。
	if len(raw) != 10 || raw[4] != '-' || raw[7] != '-' {
		return []string{raw}
	}
	target, err := time.ParseInLocation("2006-01-02", raw, now.Location())
	if err != nil {
		return []string{raw} // 已是别的形态：原样作唯一候选
	}
	// 自然月差（当月同日没到就少算一个月），夹到 ≥1。
	monthDiff := (now.Year()-target.Year())*12 + int(now.Month()-target.Month())
	if now.Day() < target.Day() {
		monthDiff--
	}
	if monthDiff < 1 {
		monthDiff = 1
	}
	cands := []string{raw, target.Format("2006-01")}
	// N个月前 / N年前 是「必定放得下」的兜底（原版 dateFormLadder 的 floor）。
	cands = append(cands, fmt.Sprintf("%d个月前", monthDiff))
	if years := now.Year() - target.Year(); years >= 1 {
		cands = append(cands, fmt.Sprintf("%d年前", years))
	}
	return cands
}

// pickDateForm 取候选阶梯里第一个 fits 的形态；都不满足时取最后一档（兜底，
// 保证绝不返回空）。原版 pickDateForm 的 Go 版。
func pickDateForm(candidates []string, fits func(string) bool) string {
	for _, c := range candidates {
		if fits(c) {
			return c
		}
	}
	if len(candidates) == 0 {
		return ""
	}
	return candidates[len(candidates)-1]
}

// iconDiscSheen 是唱片高光：一条穿过圆心的宽光带 + 两道细弧（旋转时像
// 唱片表面在反光）。viewBox 0 0 100 100。
// 不用 opacity 属性（解析器不认），透明度用浅色模拟。
// 高光弧：整圆环但用两段三次贝塞尔（解析器不支持 A 弧命令），配合
// 旋转时一侧的粗/细不对称，看起来像唱片表面反光。为了"缺口"效果，
// 用一段 270° 弧 + 一段 90° 直线收口（全部 C 命令）。
var iconDiscSheen = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 100 100" fill="none" stroke="currentColor" stroke-linecap="round"><path d="M50 6 C76 6 94 26 94 50 C94 76 76 94 50 94 C26 94 6 76 6 50 C6 26 26 6 50 6" stroke-width="7"/><path d="M50 6 C64 6 76 14 82 26" stroke-width="10"/></svg>`))

// progressInput 是进度条一帧的输入（都是框架/引擎给的外部状态）。
type progressInput struct {
	held    bool          // 指针是否按在进度条上（Dragged 的 ok）
	changed bool          // 框架本帧是否改了值（键盘/快速点击）
	cancel  bool          // 这次按下被系统取消（PressCanceled），不是用户松手
	busy    bool          // 一次 seek 还在跑
	settle  time.Duration // 距最近一次交接点（按下/松手/seek 完成）的时间
	pos     float64       // 播放位置
}

// progressPlan 是进度条每帧的决策：是否提交 seek、滑块值该是多少。
//
// 抽成纯函数是为了把下面四条不变量钉死（这块反复出过问题）：
//  1. 按住时不跟随播放位置——否则每 500ms 的进度上报会把滑块拽回去；
//  2. 松手当帧提交 seek，且**用用户放下的值**（调用方必须先读 value
//     再写新值，这里通过返回值分离做到结构上不可能写反）；
//  3. seek 在跑 / 刚过交接点时停在目标值，不跟随（Pos 慢半拍，跟随会弹回）；
//  4. 其余时间跟随播放位置。
//
// mygo 0.8.0 起「被系统取消的按下什么都不提交」（#1365）：窗口失去鼠标捕获、
// 触摸被浏览器当成滚动、菜单拿走了释放 —— 这些都**不再算松手**，Clicked /
// DragEnded 也不会触发，而是 PressCanceled() 报告。此时必须撤销预览而不是
// 提交：滑块回到真实播放位置，绝不能 seek 到用户根本没选的值。
func progressPlan(in progressInput, value float64, wasHeld bool, settle time.Duration) (seek bool, next float64) {
	next = value
	if in.cancel {
		// 取消：不提交，回落到真实播放位置（等同一次没有发生过的拖动）。
		return false, in.pos
	}
	if wasHeld && !in.held {
		seek = true // 松手：拖动结束 / 点击的按下-松开
	}
	if in.changed && !in.held && !wasHeld {
		seek = true // 键盘方向键改值
	}
	if !seek && !in.held && !in.busy && in.settle > settle {
		next = in.pos // 跟随播放
	}
	return seek, next
}

// ResetSeek 把进度条的 seek 状态机复位（换歌后跟随新进度），并让唱片
// 重新取一次位置基准——否则换歌时 Pos 从旧位置跳到 0 会被当成快退。
func (a *App) ResetSeek() {
	a.wasHeld, a.SeekBusy, a.SeekStableAt = false, false, time.Time{}
	a.discLast, a.discLastPos = time.Time{}, 0
}

// circleHitTest 让一个正圆按钮只在圆内吃指针（mygo 0.8.0 的
// Element.HitTest，语义同 SVG 的 pointer-events: visiblePainted）。
//
// 圆外的点落到它下面那层（唱片的玻璃环 / 头像的玻璃罩），那里没有动作 ——
// 等价原版 CSS 的 border-radius 只是视觉裁切、命中仍是方盒**但**原版那些
// 键的可点区域本来就贴着圆形外框（外框只有 1px 的缝），方盒四角落进去
// 只多出 0.29×r² 的「死角」，用户报的是「点封面边角也能暂停」这类误触。
func circleHitTest(x, y float32, r ui.Rect) bool {
	cx, cy := r.X+r.W/2, r.Y+r.H/2
	// 用外接正方形半径判：椭圆（宽高不等）时取短边，保证不会伸到圆外。
	rad := min(r.W, r.H) / 2
	dx, dy := x-cx, y-cy
	return dx*dx+dy*dy <= rad*rad
}

// sameSlice 报告两个切片是不是同一段数据：长度相同且（非空时）底层数组首
// 元素地址相同。配合调用方持有旧切片（续命，见 App.dmGroupsSrc），指针
// 身份就不会被 GC 回收后的地址复用干扰。空切片一律视为相同。
func sameSlice[T any](a, b []T) bool {
	if len(a) != len(b) {
		return false
	}
	return len(a) == 0 || &a[0] == &b[0]
}

// Seeking 报告用户是否正在拖动进度条（供 OnProgress 跳过副作用）。
// Seeking 表示用户正在操作进度条，或一次 seek 还在跑——这期间
// OnProgress 的进度副作用（断点/KV/恰饭判定）要跳过。
func (a *App) Seeking() bool { return a.wasHeld || a.SeekBusy }

// pressable 是按钮的按压反馈。原版是 `.player-button:active` 的
// `transform: scale(0.93)`，mygo 没有缩放变换（Rotate 只管角度），
// 退而求其次：按住时底色加深一档，给出「按下了」的反馈。
func pressable(e ui.Element, rest, pressed style.Color) ui.Element {
	// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
	if elPressed(e, "state.go:2089") {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		return e.Style(style.Background(pressed))
	}
	// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
	return e.Style(style.Background(rest))
}

// pressFeedback 是按钮的 hover/press 组合反馈：rest 平时、hover 悬停、
// pressed 按住（mygo 无缩放变换，用底色表达「按下」，见 pressable）。
func pressFeedback(e ui.Element, rest, hover, pressed style.Color) style.Color {
	// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	switch {
	case elPressed(e, "state.go:2103"):
		return pressed
	case elHovered(e, "state.go:2105"):
		return hover
	}
	return rest
}

// scrollHoldEnabled 是「滚动时锁住上浮」的总开关。生产恒为 true；测试把它
// 置 false 复现改动前的行为（每帧都重建 lift 动画），供无头计数器做改前/
// 改后对照（见 liftscroll_hold_test.go）。测试改完必须还原。
var scrollHoldEnabled = true

// scrollHold 是「滚动进行中锁住选中/悬停上浮」的状态机：滚动期间不渲染
// 卡片上浮（renderCard 只让最后悬停的那张卡把已有上浮收回，其余卡不重建
// lift 动画 / 悬停光晕）。位置一变就按住；最后一次位移后再保持
// scrollHoldSettle，等触摸板的惯性滚动真正停下，再松开并恢复悬停。
type scrollHold struct {
	last       float64 // 上一帧的滚动位置（float64：长列表首行 * 2^20 + 偏移不失真）
	set        bool    // last 是否有效（容器上一帧在不在视图里）
	held       bool    // 当前是否按住（滚动中）
	lastChange time.Time
}

// scrollHoldSettle 是最后一次滚动位移之后继续按住悬停的时长。触摸板的
// 惯性滚动在事件之间常有一两帧没有位移，若第一帧静止就松开，悬停上浮会
// 在滚动末尾反复亮/灭，看起来就是卡顿。留一个落定窗口，等滚动真正停下
// 再恢复；窗口内只多求几帧（卡片仍按常态画，不重建光晕/上浮）。
var scrollHoldSettle = 140 * time.Millisecond

// scrollHoldNow 可在测试里换成虚拟时钟，避免依赖真实时间。
var scrollHoldNow = time.Now

// observe 上报这一帧容器的滚动位置与可见性，返回 locked（这一帧要不要锁
// 住上浮）与 needFrame（是否要再求一帧）。
//
// 位置一变就立刻锁住：滚轮/拖拽的偏移在事件里已同步写回 ScrollState，
// 本帧构建就能读到（见 ui.scrollBy → state.scrollTo），所以滚动的第一帧
// 也拿得到锁定，无需再等一帧。位置恢复不变的那一帧返回 unlocked 并停帧，
// 让 renderCard 在同一帧把上浮画回去。
//
// needFrame 为真时调用方必须 c.AnimationFrame()：位移帧要主动求下一帧，
// 否则滚动停下后没有自然帧来到，锁会挂住不解除。
func (s *scrollHold) observe(offset float64, shown bool) (locked, needFrame bool) {
	now := scrollHoldNow()
	locked = s.held
	if !shown {
		// 容器不在视图里（抽屉关着 / 换 tab）：位置观测无效，但保持锁定
		// 状态 —— 下次出现时若位置没变就当从未滚动，变了立刻按住。
		s.set = false
		return locked, false
	}
	switch {
	case !s.set:
		// 首次观测只建基线，不算滚动。
		s.last, s.set, s.lastChange = offset, true, now
	case offset != s.last:
		// 位移发生的本帧就锁住，并求下一帧来判定「停下 & 恢复」。
		s.last, s.held, s.lastChange = offset, true, now
		locked, needFrame = true, true
	case s.held:
		if now.Sub(s.lastChange) < scrollHoldSettle {
			// 落定窗口内：保持锁定并继续求帧，等窗口结束再恢复悬停。
			locked, needFrame = true, true
		} else {
			// 窗口结束：本帧恢复渲染上浮（不再求帧）。
			s.held = false
			locked = false
		}
	}
	return locked, needFrame
}

// holding 报告状态机当前是否按住（供测试断言）。
func (s *scrollHold) holding() bool { return s.held }
