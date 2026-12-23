module github.com/vst93/bili-fm/app

go 1.27.3

require (
	github.com/ebitengine/oto/v3 v3.5.1
	github.com/ebitengine/purego v0.11.1
	github.com/egoist/mygo v1.0.0-beta.15
	github.com/godbus/dbus/v5 v5.1.0
	github.com/skip2/go-qrcode v0.0.0-20200617195104-da1b6568686e
	github.com/tphakala/go-aac v0.7.1
	github.com/tphakala/go-m4a v0.7.0
	golang.org/x/image v0.46.0
	golang.org/x/sys v0.50.0
)

require (
	github.com/ProtonMail/go-crypto v1.4.1 // indirect
	github.com/cloudflare/circl v1.6.3 // indirect
	github.com/go-text/typesetting v0.3.5 // indirect
	github.com/jfreymuth/pulse v0.1.3 // indirect
	github.com/klauspost/compress v1.20.5 // indirect
	github.com/tphakala/simd v1.16.0 // indirect
	github.com/ulikunitz/xz v0.5.15 // indirect
	go.digitalxero.dev/rpm v0.3.4 // indirect
	golang.org/x/crypto v0.57.0 // indirect
	golang.org/x/net v0.59.0 // indirect
	golang.org/x/text v0.43.0 // indirect
)

tool github.com/egoist/mygo/cmd/mygo

// 补丁分支 vst93/mygo:bili-fm-patches-1.0：三条视频补丁（Windows seek 缓冲、
// macOS fast-rate、macOS fast-start）按 1.0 架构重建，提交 1af2f91d。
// bili.10 另加两处滚轮补丁：滚轮滑行按 Key 找回的容器必须已布局、指针下面
// 什么都还没布局时滑行等下一趟；virtual.setRowPlace 不再夹掉负偏移（触摸板
// 上滚）。bili.11 补每帧重建下的按压身份保持（滑轨松手后不再跟鼠标）与
// 无障碍元素按 Match 复用（Linux 不再每帧重建 GtkAccessible / 刷 GTK
// tab list critical）；bili.12 加 FrameBuildWork（只重绘的动画不触发整窗重建）；
// bili.13 普通指针移动不再唤醒重建视图（悬停处理器自行请求）。
// bili.14-bili.2 基于官方 v1.0.0-beta.14 重放全部补丁，并让滚轮滑行不再
// 要求每帧重建的视图重建（一次滚轮的滑行从 61 次整窗重建降到 1 次）。
// bili.14-bili.3 修每帧重建视图里的悬停离开（按 Key/Label 跨重建认领，
// 抽屉盖住按钮再关掉，白底上浮不再卡住）。
// bili.14-bili.4 滚动条拇指跨重建续拖（每帧重建的视图里拖动不再第一帧就断）。
// bili.14-bili.5 虚拟列表滚动条（拇指拖动 + 轨道翻页）立即写回 ScrollState；
// 每帧重建的文本输入框跨帧保留插入点/选区/输入法组字（中文 IME 不再倒序）。
// bili.14-bili.6 文本输入框跨重建复用同一个 TextInputClient 身份（平台发现
// client 变了会丢弃输入法组字，中文 IME 才能持续组字）。
// bili.14-bili.7 去掉重建兼容视图里「按键自己插入字符」的兜底（它把每个
// 可打印键当成已处理、插到 0,0，中文输入法收不到键、英文全部插到最前面）。
// bili.14-bili.8 给保留式视图加 FocusEpoch（岛 key 可跟焦点）与滚轮滑行等
// 待带 key 的容器布局后再落位；bili.9 回收退休节点的 nodeExt，重建视图不再
// 给每个元素每帧分配一份扩展记录。
// bili.15-bili.3 加 ui.Element.FocusVisibleWithin()（键盘焦点限定在组内，
// 鼠标点击后的焦点不算，用于封面悬停显隐）。bili.15-bili.1/bili.2 基于官方
// v1.0.0-beta.15 重放上述全部补丁：适配
// ui.VideoEngine / ui.VideoState 的公开视频接口、Tester 无障碍接口去掉
// Access()、滚轮滑行与上游 wheelIn 的目标夹取合并、patch 视频补丁继续保留。
// 见 MYGO_PATCHES.md 的 2026-12-23 一节。
replace github.com/egoist/mygo => github.com/vst93/mygo v1.0.0-beta.15-bili.3
