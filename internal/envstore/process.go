package envstore

import (
	"os"
	"strings"
)

// RefreshProcess 让当前进程立即看到新的 GOROOT 与 Path。
//
// 已启动的其它进程（终端、IDE）仍持有旧环境快照，必须重开才会读到新值。
func RefreshProcess(goroot, root, managedBin string) {
	_ = os.Setenv("GOROOT", goroot)

	cur := os.Getenv("Path")
	if cur == "" {
		cur = os.Getenv("PATH")
	}
	next, _ := RewritePath(cur, root, managedBin)
	_ = os.Setenv("Path", next)
	_ = os.Setenv("PATH", next)
}

// PathEntries 返回 Path 值里所有非空条目，便于展示与诊断。
func PathEntries(value string) []string {
	out := make([]string, 0, 24)
	for _, entry := range strings.Split(value, ";") {
		if strings.TrimSpace(entry) == "" {
			continue
		}
		out = append(out, entry)
	}
	return out
}

// FindManaged 返回 Path 值里属于本工具管理的条目。
func FindManaged(value, root string) []string {
	out := make([]string, 0, 2)
	for _, entry := range PathEntries(value) {
		if IsManagedBin(entry, root) {
			out = append(out, entry)
		}
	}
	return out
}
