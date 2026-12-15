module github.com/vst93/bili-fm/app

go 1.27.3

require (
	github.com/ebitengine/oto/v3 v3.5.1
	github.com/ebitengine/purego v0.11.1
	github.com/egoist/mygo v1.0.0-beta.12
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
	github.com/klauspost/compress v1.18.7 // indirect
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
// 上滚）。见 MYGO_PATCHES.md 的 2026-12-15 一节。
replace github.com/egoist/mygo => github.com/vst93/mygo v1.0.0-beta.12-bili.10
