//go:build linux && (amd64 || arm64)

package main

import (
	"strings"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/egoist/mygo"
)

// Linux：穿透用 mygo 的 `Window.SetInputRegion`（mygo 1.0 的 Linux 后端是
// GTK4/GDK4，X11 的 SHAPE 扩展 / Wayland 的 wl_surface 输入区域都由它实现），
// 不需要再自己 dlopen 任何窗口库 —— 以前这里 dlopen 了 libgtk-3 / libgdk-3
// 调 GTK3 的 `gtk_window_begin_move_drag`，但进程里运行的是 GTK4：拿 GTK4 的
// GtkWindow 指针去调 GTK3 函数（而且那个函数参数表里根本没有 device），
// 既会搅乱同一进程里的 GObject 类型，也让字幕窗拖动「不跟手、乱飘」。
//
// 本文件只做两件事：
//
//  1. 拖动：Wayland 普通 toplevel 用 GDK4 的 `gdk_toplevel_begin_move`
//     交给合成器（GNOME 这类没有 layer-shell 的合成器）；X11 与 Windows /
//     macOS 一样由 app 用屏幕指针坐标逐帧摆位。Wayland layer surface（带
//     gtk4-layer-shell 的合成器）的 `gdk_toplevel_begin_move` 是空操作，由 app
//     自己按窗口内指针坐标改 layer margin（见 app/lyrics.go）。
//  2. 判断当前字幕窗是不是 layer surface（按运行时 GDK 后端 + gtk4-layer-shell
//     是否真的可用，而不是只看 WAYLAND_DISPLAY 环境变量）。

var (
	lyricsGTKOnce sync.Once
	lyricsGTKOK   bool

	lyricsGDKDisplayGetDefault     func() uintptr
	lyricsGDKDisplayGetDefaultSeat func(display uintptr) uintptr
	lyricsGDKSeatGetPointer        func(seat uintptr) uintptr
	lyricsGDKSurfaceGetDevicePos   func(surface, device uintptr, x, y *float64, mask *uint32) int32
	lyricsGDKSurfaceGetDisplay     func(surface uintptr) uintptr
	lyricsGDKToplevelBeginMove     func(surface, device uintptr, button int32, x, y float64, timestamp uint32)
	lyricsGTKNativeGetSurface      func(native uintptr) uintptr
	lyricsGTypeNameFromInstance    func(instance uintptr) *byte
	// gdk_x11_get_server_time 只在 X11 后端调用；Wayland 下不需要时间戳。
	lyricsGDKX11GetServerTime func(surface uintptr) uint32

	lyricsLayerOnce sync.Once
	lyricsLayerOK   bool
	lyricsLayerFunc func() int32

	lyricsBackendOnce    sync.Once
	lyricsBackendWayland bool
	lyricsBackendX11     bool
)

// lyricsInputRegionAvailable 报告本平台能不能用输入区域实现穿透：Linux 上
// mygo 的 GTK4 后端始终提供 `SetInputRegion`（X11 SHAPE / Wayland input
// region）。库缺失时由 lyricsApplyClickThrough 读回失败再退回整窗穿透。
func lyricsInputRegionAvailable() bool { return true }

// lyricsBindGTK4 惰性绑定 GDK4 / GTK4 的符号。进程已经在跑 mygo 原生 UI，
// libgtk-4 必然已加载；这里 Dlopen 同一个 soname 只是拿句柄取符号。
func lyricsBindGTK4() bool {
	lyricsGTKOnce.Do(func() {
		gtk, err := purego.Dlopen("libgtk-4.so.1", purego.RTLD_NOW|purego.RTLD_GLOBAL)
		if err != nil {
			return
		}
		gobj, err := purego.Dlopen("libgobject-2.0.so.0", purego.RTLD_NOW|purego.RTLD_GLOBAL)
		if err != nil {
			return
		}
		for _, s := range []struct {
			lib  uintptr
			fn   any
			name string
		}{
			{gtk, &lyricsGDKDisplayGetDefault, "gdk_display_get_default"},
			{gtk, &lyricsGDKDisplayGetDefaultSeat, "gdk_display_get_default_seat"},
			{gtk, &lyricsGDKSeatGetPointer, "gdk_seat_get_pointer"},
			{gtk, &lyricsGDKSurfaceGetDevicePos, "gdk_surface_get_device_position"},
			{gtk, &lyricsGDKSurfaceGetDisplay, "gdk_surface_get_display"},
			{gtk, &lyricsGDKToplevelBeginMove, "gdk_toplevel_begin_move"},
			{gtk, &lyricsGTKNativeGetSurface, "gtk_native_get_surface"},
			{gobj, &lyricsGTypeNameFromInstance, "g_type_name_from_instance"},
		} {
			sym, symErr := purego.Dlsym(s.lib, s.name)
			if symErr != nil || sym == 0 {
				return
			}
			purego.RegisterFunc(s.fn, sym)
		}
		if sym, symErr := purego.Dlsym(gtk, "gdk_x11_get_server_time"); symErr == nil && sym != 0 {
			purego.RegisterFunc(&lyricsGDKX11GetServerTime, sym)
		}
		lyricsGTKOK = true
	})
	return lyricsGTKOK
}

// lyricsCString 读 C 字符串（g_type_name_from_instance 的返回值）。
func lyricsCString(p *byte) string {
	if p == nil {
		return ""
	}
	n := 0
	for *(*byte)(unsafe.Add(unsafe.Pointer(p), uintptr(n))) != 0 {
		n++
	}
	return unsafe.String(p, n)
}

// lyricsGDKOnWayland 报告当前 GDK 显示后端是不是 Wayland（而不是 X11）。
// 只读 GdkDisplay 的具体类型名：GDK_BACKEND=x11 + WAYLAND_DISPLAY 这种组合
// 靠环境变量判不出来，按环境变量走错分支就会调错拖动实现。
func lyricsGDKOnWayland() bool {
	lyricsBackendOnce.Do(func() {
		if !lyricsBindGTK4() || lyricsGDKDisplayGetDefault == nil || lyricsGTypeNameFromInstance == nil {
			return
		}
		display := lyricsGDKDisplayGetDefault()
		if display == 0 {
			return
		}
		name := lyricsCString(lyricsGTypeNameFromInstance(display))
		lyricsBackendWayland = strings.HasPrefix(name, "GdkWayland")
		lyricsBackendX11 = strings.HasPrefix(name, "GdkX11")
	})
	return lyricsBackendWayland
}

func lyricsGDKOnX11() bool {
	lyricsGDKOnWayland() // 同一次探测填好两个标志
	return lyricsBackendX11
}

// lyricsLayerShellSupported 报告当前 Wayland 合成器是否支持 gtk4-layer-shell
// （与 mygo 建窗时 initLayer 的判据同源：库存在且 gtk_layer_is_supported()）。
func lyricsLayerShellSupported() bool {
	lyricsLayerOnce.Do(func() {
		if !lyricsGDKOnWayland() {
			return
		}
		lib, err := purego.Dlopen("libgtk4-layer-shell.so.0", purego.RTLD_NOW|purego.RTLD_GLOBAL)
		if err != nil {
			return
		}
		sym, symErr := purego.Dlsym(lib, "gtk_layer_is_supported")
		if symErr != nil || sym == 0 {
			return
		}
		purego.RegisterFunc(&lyricsLayerFunc, sym)
		lyricsLayerOK = true
	})
	return lyricsLayerOK && lyricsLayerFunc != nil && lyricsLayerFunc() != 0
}

// lyricsLayerSurface 报告字幕窗是不是 layer surface（Wayland + gtk4-layer-shell
// 实际生效）：这条路径下 GDK 的原生拖动不生效，必须由 app 自己摆 layer margin。
func lyricsLayerSurface() bool {
	return lyricsLayerShellSupported()
}

// lyricsOwnDragFallback 报告原生拖动没被接受时能不能由 app 自己 SetPosition
// 摆窗口：X11 与 layer surface 可以；Wayland 普通 toplevel 客户端不能定位置。
func lyricsOwnDragFallback() bool {
	return lyricsGDKOnX11() || lyricsLayerSurface()
}

// lyricsBeginWindowDrag 在 Linux 上对非 layer surface 的窗口都用 GDK4 的
// `gdk_toplevel_begin_move` 把移动交给窗口管理器 / 合成器：X11 与 Wayland 普通
// toplevel 都原生跟手（app 自己逐帧 SetPosition 在 X11 上要经过 WM 的异步
// ConfigureRequest，拖起来发涩/滞后）。layer surface 上该调用是空操作，返回
// false 走 app 的窗口坐标拖法。
//
// clickX/clickY 是触发这次拖动的那次按下点在窗口（surface）里的坐标：
// gdk_toplevel_begin_move 要的是**按下点**坐标，不是阈值越过时的当前指针
// 坐标（否则窗口一上来就偏一截）。X11 还要合法的时间戳，用
// gdk_x11_get_server_time 取；Wayland 用 0（实现取的是 device 的隐式 grab serial）。
func lyricsBeginWindowDrag(win *mygo.Window, clickX, clickY float32) bool {
	if win == nil || lyricsLayerSurface() || !lyricsBindGTK4() {
		return false
	}
	native := win.NativeHandle()
	if native == 0 {
		return false
	}
	surface := lyricsGTKNativeGetSurface(native)
	if surface == 0 {
		return false
	}
	display := lyricsGDKSurfaceGetDisplay(surface)
	if display == 0 {
		display = lyricsGDKDisplayGetDefault()
	}
	if display == 0 {
		return false
	}
	seat := lyricsGDKDisplayGetDefaultSeat(display)
	if seat == 0 {
		return false
	}
	device := lyricsGDKSeatGetPointer(seat)
	if device == 0 {
		return false
	}
	x, y := float64(clickX), float64(clickY)
	if x == 0 && y == 0 {
		// 没有收到 Press 坐标（极少）：退回当前指针在 surface 里的位置。
		var dx, dy float64
		var mask uint32
		if lyricsGDKSurfaceGetDevicePos(surface, device, &dx, &dy, &mask) == 0 {
			return false
		}
		x, y = dx, dy
	}
	var timestamp uint32
	if lyricsGDKOnX11() && lyricsGDKX11GetServerTime != nil {
		timestamp = lyricsGDKX11GetServerTime(surface)
	}
	lyricsGDKToplevelBeginMove(surface, device, 1, x, y, timestamp)
	return true
}
