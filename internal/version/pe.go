package version

import (
	"encoding/binary"
	"os"
)

// PE 文件头 Machine 字段取值。
const (
	peMachineAMD64 = 0x8664
	peMachine386   = 0x14C
	peMachineARM64 = 0xAA64
	peMachineARM   = 0x1C4
)

// PeArch 从 PE 头读取目标架构，失败返回《无法读取》。
//
// 布局：偏移 0x3C 处的 Int32 是 PE 头偏移 e_lfanew；跳过 4 字节 "PE\0\0"
// 签名后（peOff+4）是 IMAGE_FILE_HEADER.Machine（UInt16，小端）。
func PeArch(exePath string) string {
	f, err := os.Open(exePath)
	if err != nil {
		return ArchUnreadable
	}
	defer f.Close()

	var buf [4]byte
	if _, err := f.ReadAt(buf[:], 0x3C); err != nil {
		return ArchUnreadable
	}
	peOff := int64(binary.LittleEndian.Uint32(buf[:]))
	if peOff <= 0 || peOff > 1<<24 {
		return ArchUnreadable
	}

	if _, err := f.ReadAt(buf[:], peOff+4); err != nil {
		return ArchUnreadable
	}

	switch machine := binary.LittleEndian.Uint16(buf[:]); machine {
	case peMachineAMD64:
		return ArchAMD64
	case peMachine386:
		return Arch386
	case peMachineARM64:
		return ArchARM64
	case peMachineARM:
		return ArchARM
	default:
		return "未知(" + hex4(machine) + ")"
	}
}

// hex4 输出 4 位大写十六进制，与 PowerShell 版 `未知(0x%04X)` 的文本保持一致。
func hex4(v uint16) string {
	const digits = "0123456789ABCDEF"
	return "0x" + string([]byte{
		digits[(v>>12)&0xF],
		digits[(v>>8)&0xF],
		digits[(v>>4)&0xF],
		digits[v&0xF],
	})
}
