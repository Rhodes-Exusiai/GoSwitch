// Package version 负责发现、识别与解析本机安装的多个 Go 版本。
//
// 本包不依赖 UI，也不直接修改系统状态，便于在 GoLand 里直接跑单元测试。
package version

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// 架构标识。
const (
	ArchAMD64      = "amd64"
	Arch386        = "386"
	ArchARM64      = "arm64"
	ArchARM        = "arm"
	ArchUnreadable = "无法读取"
)

// Item 描述版本根目录下的一个 Go 版本。
type Item struct {
	ID       string // 目录名，即版本标识，例如 go1.27.4
	Path     string // 版本目录绝对路径
	Bin      string // 版本目录下的 bin
	Arch     string // 由 PE 头解析出的架构
	Declared string // VERSION 文件首行
	Actual   string // 实跑 go.exe version 得到的版本号
	Healthy  bool   // 架构兼容且 go.exe 可运行
	Reason   string // 不健康原因，健康时为空
}

// Label 返回列表里展示的版本号文本。
func (it Item) Label() string {
	if it.Actual != "" {
		return it.Actual
	}
	return "-"
}

// Status 返回列表里展示的状态文本。
func (it Item) Status() string {
	if it.Healthy {
		return "可用"
	}
	return it.Reason
}

// parseVersion 把 "1.27.4" 解析为 [1,27,4]，非法返回 false。
func parseVersion(s string) ([]int, bool) {
	s = strings.TrimSpace(strings.TrimPrefix(strings.ToLower(strings.TrimSpace(s)), "go"))
	if s == "" {
		return nil, false
	}
	parts := strings.Split(s, ".")
	out := make([]int, 0, len(parts))
	for _, p := range parts {
		if p == "" {
			return nil, false
		}
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			return nil, false
		}
		out = append(out, n)
	}
	return out, true
}

// compareVersion 按数值比较，不足位补 0：1.9 < 1.20。
func compareVersion(a, b []int) int {
	n := len(a)
	if len(b) > n {
		n = len(b)
	}
	for i := 0; i < n; i++ {
		var av, bv int
		if i < len(a) {
			av = a[i]
		}
		if i < len(b) {
			bv = b[i]
		}
		if av != bv {
			if av < bv {
				return -1
			}
			return 1
		}
	}
	return 0
}

// SortDesc 按版本号数值降序排列，无法解析的排在最后。
func SortDesc(items []Item) {
	sort.SliceStable(items, func(i, j int) bool {
		a, aok := parseVersion(items[i].ID)
		b, bok := parseVersion(items[j].ID)
		switch {
		case aok && bok:
			return compareVersion(a, b) > 0
		case aok:
			return true
		case bok:
			return false
		default:
			return items[i].ID < items[j].ID
		}
	})
}

// Describe 返回一句话描述，用于日志与错误信息。
func (it Item) Describe() string {
	return fmt.Sprintf("%s [%s] %s", it.ID, it.Arch, it.Path)
}
