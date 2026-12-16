package envstore

import (
	"os"
	"strings"
)

// RefreshProcess 让当前进程立即看到新的 Path，并清掉 GOROOT。
//
// GOROOT 不再设置：它会把版本钉死，go 改为从可执行文件路径推断，结果是
// <root>\current，天然跟随联接。已启动的其它进程（终端、IDE）仍持有旧环境
// 快照，但它们的 PATH 指向 current\bin，所以切换后它们也能立刻用上新版本。
func RefreshProcess(root, managedBin string) {
	_ = os.Unsetenv("GOROOT")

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
