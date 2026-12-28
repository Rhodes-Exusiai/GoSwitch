package winapi

import (
	"fmt"
	"math"
	"unsafe"
)

const (
	gwlStyle      = -16
	gwlExStyle    = -20
	wsThickFrame  = 0x00040000
	wsMaximizeBox = 0x00010000

	swpNoZOrder     = 0x0004
	swpNoActivate   = 0x0010
	swpFrameChanged = 0x0020

	monitorDefaultToNearest = 2
)

type winRect struct {
	Left, Top, Right, Bottom int32
}

type monitorInfo struct {
	CbSize    uint32
	RcMonitor winRect
	RcWork    winRect
	DwFlags   uint32
}

var (
	procGetWindowLongW    = modUser32.NewProc("GetWindowLongW")
	procSetWindowLongW    = modUser32.NewProc("SetWindowLongW")
	procAdjustWindowRect  = modUser32.NewProc("AdjustWindowRectEx")
	procSetWindowPos      = modUser32.NewProc("SetWindowPos")
	procGetClientRect     = modUser32.NewProc("GetClientRect")
	procMonitorFromWindow = modUser32.NewProc("MonitorFromWindow")
	procGetMonitorInfoW   = modUser32.NewProc("GetMonitorInfoW")
	procGetDpiForWindow   = modUser32.NewProc("GetDpiForWindow")
)

// FixedClientPixels 计算指定逻辑宽度下、严格 16:9 的物理客户区像素尺寸。
//
// 物理宽对齐到 unit = 16 * dpi/gcd(96,dpi) 的整数倍，高 = 宽×9/16，从而同时满足：
//  1. 任意 DPI 下物理像素 w*9 == h*16；
//  2. 换算回 CSS 像素（w*96/dpi、h*96/dpi）也是整数。
func FixedClientPixels(logicalW int, dpi uint) (int, int) {
	if logicalW <= 0 {
		logicalW = 1024
	}
	if dpi == 0 {
		dpi = 96
	}
	g := gcdInt(uint(96), dpi)
	k := dpi / g
	unit := 16 * int(k)
	targetW := float64(logicalW) * float64(dpi) / 96.0
	cw := int(math.Round(targetW/float64(unit))) * unit
	if cw < unit {
		cw = unit
	}
	ch := cw * 9 / 16
	return cw, ch
}

func gcdInt(a, b uint) uint {
	for b != 0 {
		a, b = b, a%b
	}
	return a
}

// SetFixedClientSize 把窗口设为不可拉伸的精确 16:9 客户区，并在所在显示器工作区内居中。
//
// go-webview2 自带的 SetSize 硬编码了 WS_OVERLAPPEDWINDOW 来计算边框，移除拉伸样式后
// 算出的客户区会偏小、比例不准，所以这里直接用 AdjustWindowRectEx + 二次回读校正。
func SetFixedClientSize(hwnd uintptr, logicalW int) (int, int, error) {
	if hwnd == 0 {
		return 0, 0, fmt.Errorf("窗口句柄为空")
	}

	dpi := uint(SystemDPI())
	if err := procGetDpiForWindow.Find(); err == nil {
		if v, _, _ := procGetDpiForWindow.Call(hwnd); v != 0 {
			dpi = uint(v)
		}
	}

	cw, ch := FixedClientPixels(logicalW, dpi)

	style, _, _ := procGetWindowLongW.Call(hwnd, uintptr(int32ToUintptr(gwlStyle)))
	exStyle, _, _ := procGetWindowLongW.Call(hwnd, uintptr(int32ToUintptr(gwlExStyle)))
	newStyle := style &^ uintptr(wsThickFrame|wsMaximizeBox)
	procSetWindowLongW.Call(hwnd, uintptr(int32ToUintptr(gwlStyle)), newStyle)

	// 先算外框尺寸以居中（后续二次校正 client 时保持中心不变）
	ow, oh := outerSizeFor(cw, ch, newStyle, exStyle)
	x, y := centerInWorkArea(hwnd, ow, oh)

	moveWindow(hwnd, x, y, ow, oh)
	actualW, actualH := clientSize(hwnd)
	if actualW != cw || actualH != ch {
		// 用真实差值微调外框宽高，确保 GetClientRect 精确等于目标值
		ow += cw - actualW
		oh += ch - actualH
		moveWindow(hwnd, x, y, ow, oh)
		actualW, actualH = clientSize(hwnd)
	}
	return actualW, actualH, nil
}

func outerSizeFor(cw, ch int, style, exStyle uintptr) (int, int) {
	r := winRect{Left: 0, Top: 0, Right: int32(cw), Bottom: int32(ch)}
	procAdjustWindowRect.Call(uintptr(unsafe.Pointer(&r)), style, 0, exStyle)
	return int(r.Right - r.Left), int(r.Bottom - r.Top)
}

func centerInWorkArea(hwnd uintptr, ow, oh int) (int32, int32) {
	hMon, _, _ := procMonitorFromWindow.Call(hwnd, monitorDefaultToNearest)
	var mi monitorInfo
	mi.CbSize = uint32(unsafe.Sizeof(mi))
	r, _, _ := procGetMonitorInfoW.Call(hMon, uintptr(unsafe.Pointer(&mi)))
	if r == 0 {
		return 0, 0
	}
	wl, wt, wr, wb := mi.RcWork.Left, mi.RcWork.Top, mi.RcWork.Right, mi.RcWork.Bottom
	workW, workH := int(wr-wl), int(wb-wt)
	x := int(wl) + (workW-ow)/2
	y := int(wt) + (workH-oh)/2
	if x < int(wl) {
		x = int(wl)
	}
	if y < int(wt) {
		y = int(wt)
	}
	return int32(x), int32(y)
}

func moveWindow(hwnd uintptr, x, y int32, ow, oh int) {
	procSetWindowPos.Call(
		hwnd, 0,
		uintptr(x), uintptr(y),
		uintptr(ow), uintptr(oh),
		swpNoZOrder|swpNoActivate|swpFrameChanged,
	)
}

func clientSize(hwnd uintptr) (int, int) {
	var r winRect
	procGetClientRect.Call(hwnd, uintptr(unsafe.Pointer(&r)))
	return int(r.Right - r.Left), int(r.Bottom - r.Top)
}

func int32ToUintptr(v int32) uintptr {
	// GetWindowLongW 的索引参数是 int，负值在 64 位下符号扩展
	return uintptr(uint64(v))
}
