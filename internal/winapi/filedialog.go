package winapi

import (
	"errors"
	"unicode/utf16"
	"unsafe"

	"golang.org/x/sys/windows"
)

// openFileNameW 与 Win32 OPENFILENAMEW 布局一致（x64）。
type openFileNameW struct {
	lStructSize     uint32
	hwndOwner       uintptr
	hInstance       uintptr
	lpstrFilter     *uint16
	lpstrCustomFil  *uint16
	nMaxCustFilter  uint32
	nFilterIndex    uint32
	lpstrFile       *uint16
	nMaxFile        uint32
	lpstrFileTitle  *uint16
	nMaxFileTitle   uint32
	lpstrInitialDir *uint16
	lpstrTitle      *uint16
	flags           uint32
	nFileOffset     uint16
	nFileExt        uint16
	lpstrDefExt     *uint16
	lCustData       uintptr
	lpfnHook        uintptr
	lpTemplateName  *uint16
	pvReserved      *byte
	dwReserved      uint32
	flagsEx         uint32
}

var (
	modComdlg32         = windows.NewLazySystemDLL("comdlg32.dll")
	procGetOpenFileName = modComdlg32.NewProc("GetOpenFileNameW")
	procCommDlgError    = modComdlg32.NewProc("CommDlgExtendedError")
)

// PickImageFile 弹出原生文件选择对话框让用户自选壁纸图片。
//
// 用户取消时返回 ("", nil)。带 OFN_NOCHANGEDIR，避免选择其它盘文件后进程工作目录被改掉。
func PickImageFile(owner uintptr, initialDir string) (string, error) {
	parts := []string{
		"图片文件 (*.png;*.jpg;*.jpeg;*.bmp)", "*.png;*.jpg;*.jpeg;*.bmp",
		"所有文件 (*.*)", "*.*",
	}
	var filter []uint16
	for _, s := range parts {
		filter = append(filter, utf16.Encode([]rune(s))...)
		filter = append(filter, 0)
	}
	filter = append(filter, 0)

	title, err := windows.UTF16PtrFromString("选择背景壁纸图片")
	if err != nil {
		return "", err
	}
	defExt, err := windows.UTF16PtrFromString("png")
	if err != nil {
		return "", err
	}

	buf := make([]uint16, 1024)
	ofn := openFileNameW{
		lStructSize:  uint32(unsafe.Sizeof(openFileNameW{})),
		hwndOwner:    owner,
		lpstrFilter:  &filter[0],
		nFilterIndex: 1,
		lpstrFile:    &buf[0],
		nMaxFile:     uint32(len(buf)),
		lpstrTitle:   title,
		lpstrDefExt:  defExt,
		flags:        0x00001000 | 0x00000800 | 0x00000008 | 0x00080000, // FILEMUSTEXIST | PATHMUSTEXIST | NOCHANGEDIR | DONTADDTORECENT
	}
	if initialDir != "" {
		p, uerr := windows.UTF16PtrFromString(initialDir)
		if uerr == nil {
			ofn.lpstrInitialDir = p
		}
	}

	r, _, _ := procGetOpenFileName.Call(uintptr(unsafe.Pointer(&ofn)))
	if r == 0 {
		code, _, _ := procCommDlgError.Call()
		if code == 0 {
			return "", nil // 用户取消
		}
		return "", errors.New("打开文件选择窗口失败（错误码 " + itoaHex(code) + "）")
	}

	// 在第一个 NUL 处截断
	n := 0
	for n < len(buf) && buf[n] != 0 {
		n++
	}
	return windows.UTF16ToString(buf[:n]), nil
}

func itoaHex(v uintptr) string {
	const hex = "0123456789ABCDEF"
	if v == 0 {
		return "0"
	}
	var b [16]byte
	i := len(b)
	for v > 0 {
		i--
		b[i] = hex[v&0xF]
		v >>= 4
	}
	return "0x" + string(b[i:])
}
