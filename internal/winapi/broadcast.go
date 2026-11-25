package winapi

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	hwndBroadcast   = 0xFFFF
	wmSettingChange = 0x001A
	smtoAbortIfHung = 0x0002
	broadcastTimeMS = 3000
)

// BroadcastEnvironmentChange 广播 WM_SETTINGCHANGE，让资源管理器与新开的终端
// 重新读取环境变量。
//
// 广播失败并不影响已经写进注册表的值，只是新终端可能要等下次登录才刷新，
// 因此调用方只需记录告警，不必中断流程。
func BroadcastEnvironmentChange() error {
	if err := procSendMessageTimeoutW.Find(); err != nil {
		return err
	}

	param, err := windows.UTF16PtrFromString("Environment")
	if err != nil {
		return err
	}

	var result uintptr
	ok, _, callErr := procSendMessageTimeoutW.Call(
		hwndBroadcast,
		wmSettingChange,
		0,
		uintptr(unsafe.Pointer(param)),
		smtoAbortIfHung,
		broadcastTimeMS,
		uintptr(unsafe.Pointer(&result)),
	)
	if ok == 0 {
		return callErr
	}
	return nil
}
