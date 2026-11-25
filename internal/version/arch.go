package version

import (
	"os"
	"strings"
)

// HostArch 返回宿主架构，归一化为 amd64 / arm64 / 386。
func HostArch() string {
	switch strings.ToUpper(strings.TrimSpace(os.Getenv("PROCESSOR_ARCHITECTURE"))) {
	case "AMD64":
		return ArchAMD64
	case "ARM64":
		return ArchARM64
	case "X86", "386":
		return Arch386
	}
	// 32 位进程跑在 64 位系统上时，真实架构在 PROCESSOR_ARCHITEW6432 里。
	switch strings.ToUpper(strings.TrimSpace(os.Getenv("PROCESSOR_ARCHITEW6432"))) {
	case "AMD64":
		return ArchAMD64
	case "ARM64":
		return ArchARM64
	}
	return ""
}

// Compatible 判断该架构的 go.exe 能否在本机运行。
//
// 兼容矩阵与 PowerShell 版一致：
//
//	amd64 包 → 宿主非 ARM64 即可（amd64 宿主、x86 宿主均可）
//	386 包   → 总是可用
//	arm64 包 → 仅 ARM64 宿主
//	其余     → 不可用
func Compatible(arch, host string) bool {
	switch arch {
	case ArchAMD64:
		return !strings.EqualFold(host, ArchARM64)
	case Arch386:
		return true
	case ArchARM64:
		return strings.EqualFold(host, ArchARM64)
	default:
		return false
	}
}
