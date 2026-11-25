// Package junction 创建、删除并识别 Windows 目录联接（junction）。
//
// 为什么不用 os.Symlink：创建符号链接需要管理员权限或开发者模式，普通用户必然
// 失败；目录联接不需要任何特权，且与原 PowerShell 脚本的行为一致。
//
// 为什么删除只走 RemoveDirectoryW：联接是一个"重解析点目录"，对它做任何递归
// 删除都会穿透到目标目录，把真实的 Go 安装文件删掉。RemoveDirectory 只移除
// 链接本身。本包因此拒绝删除任何非联接路径。
package junction

import (
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	ioReparseTagMountPoint = 0xA0000003 // IO_REPARSE_TAG_MOUNT_POINT
	ioReparseTagSymlink    = 0xA000000C // IO_REPARSE_TAG_SYMLINK

	// REPARSE_DATA_BUFFER 头部 8 字节 + mount point 字段 8 字节。
	mountPointHeaderSize = 16
)

// Kind 描述一个路径的实体类型。
type Kind int

const (
	// KindMissing 表示路径不存在。
	KindMissing Kind = iota
	// KindJunction 表示目录联接。
	KindJunction
	// KindSymlink 表示符号链接。
	KindSymlink
	// KindDirectory 表示真实目录。
	KindDirectory
	// KindOther 表示其它类型（文件、未知重解析点等）。
	KindOther
)

func (k Kind) String() string {
	switch k {
	case KindMissing:
		return "不存在"
	case KindJunction:
		return "目录联接"
	case KindSymlink:
		return "符号链接"
	case KindDirectory:
		return "真实目录"
	default:
		return "其它"
	}
}

// IsLink 表示该类型是可安全替换的链接。
func (k Kind) IsLink() bool {
	return k == KindJunction || k == KindSymlink
}

// fileAttributeTagInfo 对应 FILE_ATTRIBUTE_TAG_INFO。
type fileAttributeTagInfo struct {
	FileAttributes uint32
	ReparseTag     uint32
}

// Inspect 返回路径类型，若为链接则同时返回其目标。
func Inspect(path string) (Kind, string, error) {
	if _, err := os.Lstat(path); err != nil {
		if os.IsNotExist(err) {
			return KindMissing, "", nil
		}
		return KindOther, "", err
	}

	ptr, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return KindOther, "", err
	}

	h, err := windows.CreateFile(
		ptr,
		windows.FILE_READ_ATTRIBUTES,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE,
		nil,
		windows.OPEN_EXISTING,
		windows.FILE_FLAG_BACKUP_SEMANTICS|windows.FILE_FLAG_OPEN_REPARSE_POINT,
		0,
	)
	if err != nil {
		return KindOther, "", fmt.Errorf("打开 %s 失败：%w", path, err)
	}
	defer windows.CloseHandle(h)

	var info fileAttributeTagInfo
	if err := windows.GetFileInformationByHandleEx(
		h,
		windows.FileAttributeTagInfo,
		(*byte)(unsafe.Pointer(&info)),
		uint32(unsafe.Sizeof(info)),
	); err != nil {
		return KindOther, "", fmt.Errorf("读取 %s 属性失败：%w", path, err)
	}

	switch info.ReparseTag {
	case ioReparseTagMountPoint:
		return KindJunction, readlink(path), nil
	case ioReparseTagSymlink:
		return KindSymlink, readlink(path), nil
	}

	if info.FileAttributes&windows.FILE_ATTRIBUTE_DIRECTORY != 0 {
		return KindDirectory, "", nil
	}
	return KindOther, "", nil
}

func readlink(path string) string {
	target, err := os.Readlink(path)
	if err != nil {
		return ""
	}
	return target
}

// Create 在 linkPath 处创建指向 target 的目录联接。
//
// 返回前会回读校验：确认类型为联接且目标一致，避免留下坏链接。
func Create(linkPath, target string) error {
	absTarget, err := filepath.Abs(target)
	if err != nil {
		return err
	}
	absTarget = strings.TrimSuffix(absTarget, `\`)

	fi, err := os.Stat(absTarget)
	if err != nil || !fi.IsDir() {
		return fmt.Errorf("联接目标不存在或不是目录：%s", absTarget)
	}

	absLink, err := filepath.Abs(linkPath)
	if err != nil {
		return err
	}

	if kind, _, err := Inspect(absLink); err == nil && kind != KindMissing {
		return fmt.Errorf("%s 已存在（%s），请先删除后再创建", absLink, kind)
	}

	if err := os.Mkdir(absLink, 0o755); err != nil && !os.IsExist(err) {
		return fmt.Errorf("创建联接目录失败：%w", err)
	}

	if err := setReparsePoint(absLink, absTarget); err != nil {
		_ = windows.RemoveDirectory(mustPtr(absLink))
		return err
	}

	kind, got, err := Inspect(absLink)
	if err != nil {
		return err
	}
	if kind != KindJunction {
		return fmt.Errorf("联接创建后类型异常：%s（%s）", absLink, kind)
	}
	if got != "" && !strings.EqualFold(strings.TrimSuffix(got, `\`), absTarget) {
		return fmt.Errorf("联接创建后目标不一致：期望 %s，实际 %s", absTarget, got)
	}
	return nil
}

// Delete 只删除联接本身，绝不触碰目标内容。
//
// 路径不存在视为成功；路径是真实目录时返回错误而不是删除。
func Delete(linkPath string) error {
	kind, _, err := Inspect(linkPath)
	if err != nil {
		return err
	}
	switch kind {
	case KindMissing:
		return nil
	case KindJunction, KindSymlink:
		return windows.RemoveDirectory(mustPtr(linkPath))
	default:
		return fmt.Errorf("%q 是%s而非联接，为避免误删已停止。请先手动移走该目录。", linkPath, kind)
	}
}

// Target 返回联接目标；不是联接时返回空串。
func Target(linkPath string) string {
	kind, target, err := Inspect(linkPath)
	if err != nil || !kind.IsLink() {
		return ""
	}
	return target
}

// setReparsePoint 写入 mount point 重解析数据。
//
// 布局（小端），与系统自己创建的联接逐字节对齐：
//
//	0  ReparseTag           = IO_REPARSE_TAG_MOUNT_POINT
//	4  ReparseDataLength    = 8 + 路径区字节数
//	6  Reserved             = 0
//	8  SubstituteNameOffset = 0
//	10 SubstituteNameLength = 名称字符数*2（**不含**结尾 NUL）
//	12 PrintNameOffset      = SubstituteNameLength + 2（跳过中间的 NUL）
//	14 PrintNameLength      = 名称字符数*2（不含 NUL）
//	16 PathBuffer           = SubstituteName + NUL + PrintName + NUL
//
// 长度字段若把结尾 NUL 算进去，FSCTL_SET_REPARSE_POINT 会返回
// ERROR_INVALID_REPARSE_DATA。
func setReparsePoint(linkPath, target string) error {
	substitute := `\??\` + target
	printName := target

	sub16, err := windows.UTF16FromString(substitute)
	if err != nil {
		return fmt.Errorf("目标路径无法转为 UTF-16：%w", err)
	}
	pri16, err := windows.UTF16FromString(printName)
	if err != nil {
		return fmt.Errorf("目标路径无法转为 UTF-16：%w", err)
	}

	// UTF16FromString 返回的切片含结尾 NUL，长度字段要把它排除。
	subLen := (len(sub16) - 1) * 2
	priLen := (len(pri16) - 1) * 2
	printOffset := subLen + 2
	pathBufLen := subLen + 2 + priLen + 2

	reparseDataLen := 8 + pathBufLen
	total := 8 + reparseDataLen

	buf := make([]byte, total)
	binary.LittleEndian.PutUint32(buf[0:], ioReparseTagMountPoint)
	binary.LittleEndian.PutUint16(buf[4:], uint16(reparseDataLen))
	binary.LittleEndian.PutUint16(buf[6:], 0)
	binary.LittleEndian.PutUint16(buf[8:], 0)
	binary.LittleEndian.PutUint16(buf[10:], uint16(subLen))
	binary.LittleEndian.PutUint16(buf[12:], uint16(printOffset))
	binary.LittleEndian.PutUint16(buf[14:], uint16(priLen))

	offset := mountPointHeaderSize
	for _, u := range sub16 {
		binary.LittleEndian.PutUint16(buf[offset:], u)
		offset += 2
	}
	for _, u := range pri16 {
		binary.LittleEndian.PutUint16(buf[offset:], u)
		offset += 2
	}

	h, err := windows.CreateFile(
		mustPtr(linkPath),
		windows.GENERIC_WRITE,
		0,
		nil,
		windows.OPEN_EXISTING,
		windows.FILE_FLAG_BACKUP_SEMANTICS|windows.FILE_FLAG_OPEN_REPARSE_POINT,
		0,
	)
	if err != nil {
		return fmt.Errorf("打开 %s 失败：%w", linkPath, err)
	}
	defer windows.CloseHandle(h)

	var returned uint32
	if err := windows.DeviceIoControl(
		h,
		windows.FSCTL_SET_REPARSE_POINT,
		&buf[0],
		uint32(total),
		nil,
		0,
		&returned,
		nil,
	); err != nil {
		return fmt.Errorf("写入重解析点失败：%w", err)
	}
	return nil
}

func mustPtr(s string) *uint16 {
	p, err := windows.UTF16PtrFromString(s)
	if err != nil {
		return nil
	}
	return p
}
