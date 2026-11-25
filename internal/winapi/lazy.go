// Package winapi 封装本项目用到的少量 Win32 调用。
//
// 全部通过 LazyProc 动态解析，缺失的 API 只降级不崩溃，避免在旧系统上一启动就挂。
package winapi

import "golang.org/x/sys/windows"

var (
	modUser32  = windows.NewLazySystemDLL("user32.dll")
	modShell32 = windows.NewLazySystemDLL("shell32.dll")

	procSendMessageTimeoutW           = modUser32.NewProc("SendMessageTimeoutW")
	procMessageBoxW                   = modUser32.NewProc("MessageBoxW")
	procSetProcessDpiAwarenessContext = modUser32.NewProc("SetProcessDpiAwarenessContext")
	procGetDpiForSystem               = modUser32.NewProc("GetDpiForSystem")
	procShellExecuteW                 = modShell32.NewProc("ShellExecuteW")
)

// IsElevated 报告当前进程是否以管理员权限运行。
func IsElevated() bool {
	return windows.GetCurrentProcessToken().IsElevated()
}
