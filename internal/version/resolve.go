package version

import (
	"fmt"
	"regexp"
	"strings"
)

// cleanRe 剔除非版本字符。PowerShell 版用 [^\w.]，等价于保留字母数字下划线与点。
var cleanRe = regexp.MustCompile(`[^0-9A-Za-z_.]+`)

// ErrNotFound 表示输入的版本标识找不到任何匹配。
type ErrNotFound struct {
	Query     string
	Available []string
}

func (e *ErrNotFound) Error() string {
	return fmt.Sprintf("无效版本：%q。可用版本：%s", e.Query, strings.Join(e.Available, "、"))
}

// ErrAmbiguous 表示前缀匹配命中了多个版本。
type ErrAmbiguous struct {
	Query      string
	Candidates []string
}

func (e *ErrAmbiguous) Error() string {
	return fmt.Sprintf("版本 %q 匹配到多个：%s，请写完整版本号", e.Query, strings.Join(e.Candidates, "、"))
}

// Resolve 把用户输入的版本标识解析为具体版本。
//
// 顺序：清洗 → 补 go 前缀 → 精确匹配 → 原串精确匹配 → 版本段前缀匹配。
// 前缀匹配以点号为边界，"1.27" 命中 go1.27.4，但不会命中 go1.270。
func Resolve(items []Item, query string) (Item, error) {
	if len(items) == 0 {
		return Item{}, fmt.Errorf("还没有发现任何版本，请先检查版本根目录")
	}

	q := strings.TrimSpace(cleanRe.ReplaceAllString(query, ""))
	if q == "" {
		return Item{}, fmt.Errorf("请指定版本，例如：go1.27.4")
	}

	norm := q
	if !strings.HasPrefix(strings.ToLower(q), "go") {
		norm = "go" + q
	}

	if it, ok := findByID(items, norm); ok {
		return it, nil
	}
	if it, ok := findByID(items, q); ok {
		return it, nil
	}

	prefix := strings.ToLower(norm) + "."
	cand := make([]Item, 0, 4)
	for _, it := range items {
		if strings.HasPrefix(strings.ToLower(it.ID), prefix) {
			cand = append(cand, it)
		}
	}

	if len(cand) == 1 {
		return cand[0], nil
	}
	if len(cand) > 1 {
		return Item{}, &ErrAmbiguous{Query: query, Candidates: ids(cand)}
	}
	return Item{}, &ErrNotFound{Query: query, Available: ids(items)}
}

func findByID(items []Item, id string) (Item, bool) {
	for _, it := range items {
		if strings.EqualFold(it.ID, id) {
			return it, true
		}
	}
	return Item{}, false
}

func ids(items []Item) []string {
	out := make([]string, 0, len(items))
	for _, it := range items {
		out = append(out, it.ID)
	}
	return out
}
