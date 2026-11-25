package winapi

import (
	"fmt"
	"os"
	"unsafe"

	"golang.org/x/sys/windows"
)

const swShowNormal = 1

// OpenFolder 用资源管理器打开一个文件夹。
func OpenFolder(path string) error {
	if fi, err := os.Stat(path); err != nil || !fi.IsDir() {
		return fmt.Errorf("文件夹不存在：%s", path)
	}

	verb, err := windows.UTF16PtrFromString("open")
	if err != nil {
		return err
	}
	target, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return err
	}

	if err := procShellExecuteW.Find(); err != nil {
		return err
	}

	r, _, _ := procShellExecuteW.Call(
		0,
		uintptr(unsafe.Pointer(verb)),
		uintptr(unsafe.Pointer(target)),
		0,
		0,
		swShowNormal,
	)
	// ShellExecuteW 约定返回值 > 32 才算成功。
	if r <= 32 {
		return fmt.Errorf("打开文件夹失败（ShellExecute 返回 %d）：%s", r, path)
	}
	return nil
}
