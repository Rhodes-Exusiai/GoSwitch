package winapi

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

// MessageBox 按钮与图标标志。
const (
	MBOK            = 0x00000000
	MBYesNo         = 0x00000004
	MBIconError     = 0x00000010
	MBIconWarning   = 0x00000030
	MBIconInfo      = 0x00000040
	MBSetForeground = 0x00010000
	MBTopMost       = 0x00040000
)

// MessageBox 弹出系统消息框。
//
// 发布版是 windowsgui 程序，没有控制台，凡是"启动前的致命错误"都要靠它告知用户。
func MessageBox(title, text string, flags uint) int {
	if err := procMessageBoxW.Find(); err != nil {
		return 0
	}

	t, err := windows.UTF16PtrFromString(title)
	if err != nil {
		return 0
	}
	m, err := windows.UTF16PtrFromString(text)
	if err != nil {
		return 0
	}

	r, _, _ := procMessageBoxW.Call(
		0,
		uintptr(unsafe.Pointer(m)),
		uintptr(unsafe.Pointer(t)),
		uintptr(flags),
	)
	return int(r)
}

// Fatal 弹出错误框，用于启动阶段无法继续的场景。
func Fatal(title, text string) {
	MessageBox(title, text, MBIconError|MBTopMost|MBSetForeground)
}
