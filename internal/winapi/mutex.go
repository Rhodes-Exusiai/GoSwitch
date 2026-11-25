package winapi

import "golang.org/x/sys/windows"

// AcquireSingleInstance 用命名互斥体保证只跑一个实例。
//
// 返回的释放函数需在退出时调用；第二个参数为 false 表示已有实例在运行。
// 创建失败时放行（返回 true），不因为系统异常挡住程序启动。
func AcquireSingleInstance(name string) (func(), bool) {
	noop := func() {}

	ptr, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return noop, true
	}

	h, err := windows.CreateMutex(nil, false, ptr)
	if err != nil {
		if err == windows.ERROR_ALREADY_EXISTS {
			if h != 0 {
				windows.CloseHandle(h)
			}
			return noop, false
		}
		return noop, true
	}

	return func() { windows.CloseHandle(h) }, true
}
