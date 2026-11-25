package winapi

import (
	"errors"
	"fmt"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	seeMaskNoCloseProcess = 0x00000040
	swHide                = 0
	errorCancelled        = 1223
)

// ErrElevationCancelled 表示用户在 UAC 对话框里点了"否"。
var ErrElevationCancelled = errors.New("已取消管理员授权")

var procShellExecuteExW = modShell32.NewProc("ShellExecuteExW")

// shellExecuteInfo 对应 SHELLEXECUTEINFOW。
//
// 字段顺序保证 Go 的自动对齐与 Win32 结构一致：int32 之后补齐 4 字节、
// dwHotKey 之后补齐 4 字节，整体 112 字节。
type shellExecuteInfo struct {
	CbSize       uint32
	FMask        uint32
	Hwnd         windows.Handle
	LpVerb       *uint16
	LpFile       *uint16
	LpParameters *uint16
	LpDirectory  *uint16
	NShow        int32
	HInstApp     windows.Handle
	LpIDList     unsafe.Pointer
	LpClass      *uint16
	HkeyClass    windows.Handle
	DwHotKey     uint32
	HIcon        windows.Handle
	HProcess     windows.Handle
}

// RunAsElevated 以管理员权限启动指定程序，阻塞到它退出，返回其退出码。
//
// 用户取消 UAC 时返回 ErrElevationCancelled。
func RunAsElevated(exePath, params string) (int, error) {
	if err := procShellExecuteExW.Find(); err != nil {
		return 0, fmt.Errorf("系统不支持提权调用：%w", err)
	}

	verb, err := windows.UTF16PtrFromString("runas")
	if err != nil {
		return 0, err
	}
	file, err := windows.UTF16PtrFromString(exePath)
	if err != nil {
		return 0, err
	}
	var paramPtr *uint16
	if params != "" {
		paramPtr, err = windows.UTF16PtrFromString(params)
		if err != nil {
			return 0, err
		}
	}

	info := shellExecuteInfo{
		CbSize:       uint32(unsafe.Sizeof(shellExecuteInfo{})),
		FMask:        seeMaskNoCloseProcess,
		LpVerb:       verb,
		LpFile:       file,
		LpParameters: paramPtr,
		NShow:        swHide,
	}

	ok, _, callErr := procShellExecuteExW.Call(uintptr(unsafe.Pointer(&info)))
	if ok == 0 {
		var errno syscall.Errno
		if errors.As(callErr, &errno) && errno == errorCancelled {
			return 0, ErrElevationCancelled
		}
		return 0, fmt.Errorf("请求管理员权限失败：%w", callErr)
	}
	if info.HProcess == 0 {
		return 0, errors.New("未能获取提权进程句柄")
	}
	defer windows.CloseHandle(info.HProcess)

	if _, err := windows.WaitForSingleObject(info.HProcess, windows.INFINITE); err != nil {
		return 0, fmt.Errorf("等待提权进程失败：%w", err)
	}

	var code uint32
	if err := windows.GetExitCodeProcess(info.HProcess, &code); err != nil {
		return 0, fmt.Errorf("读取提权进程退出码失败：%w", err)
	}
	return int(code), nil
}
