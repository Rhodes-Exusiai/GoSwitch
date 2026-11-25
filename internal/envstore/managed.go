// Package envstore 负责读写 GOROOT 与 Path，并保证只碰"自己的"那几条 Path 条目。
//
// 纯计算部分（IsManagedBin / RewritePath）可在没有管理员权限、不接触真实注册表的
// 前提下单独测试；真正落盘的代码在 registry.go。
package envstore

import (
	"regexp"
	"strings"
)

// legacyGoBinRe 匹配历史遗留的 <任意目录>\Go1.20\bin 之类失效条目。
var legacyGoBinRe = regexp.MustCompile(`(?i)\\Go1\.\d[\d.]*\\bin$`)

// goVersionDirRe 限定 <root> 下的子目录必须是 go+数字 形式，避免把 GoSwitch 之类的
// 同名前缀目录误判成 Go 版本目录。
var goVersionDirRe = regexp.MustCompile(`(?i)^go\d[\w.]*$`)

// IsManagedBin 判断某个 Path 条目是否属于本工具管理的 Go bin。
//
// 四条规则（与原 PowerShell 脚本一致，但版本目录名收紧为 go+数字）：
//  1. <root>\current\bin
//  2. <root>\bin
//  3. <root>\go<版本>\bin
//  4. 任意 <...>\Go1.<数字>\bin（清理历史遗留）
func IsManagedBin(entry, root string) bool {
	e := strings.TrimSuffix(strings.TrimSpace(entry), `\`)
	if e == "" {
		return false
	}
	r := strings.TrimSuffix(strings.TrimSpace(root), `\`)
	if r == "" {
		return legacyGoBinRe.MatchString(e)
	}

	if strings.EqualFold(e, r+`\current\bin`) {
		return true
	}
	if strings.EqualFold(e, r+`\bin`) {
		return true
	}
	if isVersionBin(e, r) {
		return true
	}
	return legacyGoBinRe.MatchString(e)
}

// isVersionBin 判断 e 是否形如 <root>\go<版本>\bin。
func isVersionBin(e, root string) bool {
	rest, ok := cutPrefixFold(e, root+`\`)
	if !ok {
		return false
	}
	if !strings.HasSuffix(strings.ToLower(rest), `\bin`) {
		return false
	}
	seg := rest[:len(rest)-len(`\bin`)]
	if strings.Contains(seg, `\`) {
		return false
	}
	return goVersionDirRe.MatchString(seg)
}

func cutPrefixFold(s, prefix string) (string, bool) {
	if len(s) < len(prefix) || !strings.EqualFold(s[:len(prefix)], prefix) {
		return "", false
	}
	return s[len(prefix):], true
}

// RewritePath 把一条 Path 值改写成"只保留一条目标 Go 条目"。
//
// 语义：切分 → 丢弃空项 → 摘除归属命中项并记住首个命中的位置 → 其余条目大小写
// 不敏感去重 → 若原本没有 Go 条目则插到最前 → 删掉与目标重复的项 → 原位插入。
// 返回新值与被移除的旧 Go 条目数量；除 Go 条目外，其余条目顺序保持不变。
func RewritePath(value, root, desired string) (string, int) {
	kept := make([]string, 0, 24)
	insertAt := -1
	removed := 0

	for _, entry := range strings.Split(value, ";") {
		if strings.TrimSpace(entry) == "" {
			continue
		}
		if IsManagedBin(entry, root) {
			if insertAt < 0 {
				insertAt = len(kept)
			}
			removed++
			continue
		}
		if containsFold(kept, entry) {
			continue
		}
		kept = append(kept, entry)
	}

	if insertAt < 0 {
		insertAt = 0
	}

	for i := len(kept) - 1; i >= 0; i-- {
		if strings.EqualFold(kept[i], desired) {
			kept = append(kept[:i], kept[i+1:]...)
			if i <= insertAt {
				insertAt--
			}
		}
	}

	if insertAt < 0 {
		insertAt = 0
	}
	if insertAt > len(kept) {
		insertAt = len(kept)
	}

	out := make([]string, 0, len(kept)+1)
	out = append(out, kept[:insertAt]...)
	out = append(out, desired)
	out = append(out, kept[insertAt:]...)
	return strings.Join(out, ";"), removed
}

func containsFold(list []string, want string) bool {
	for _, v := range list {
		if strings.EqualFold(v, want) {
			return true
		}
	}
	return false
}
