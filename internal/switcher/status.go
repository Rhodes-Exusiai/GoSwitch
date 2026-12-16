package switcher

import (
	"fmt"
	"path/filepath"
	"strings"

	"GoSwitch/internal/envstore"
	"GoSwitch/internal/junction"
	"GoSwitch/internal/version"
)

// DetectMode 判断当前根目录会走哪种部署模式。
func DetectMode(root string) Mode {
	if writable(root) {
		return ModeLink
	}
	return ModeDirect
}

// CurrentID 返回当前生效的版本标识及其判定来源。
//
// 判定优先级：current 联接目标 → 用户级 GOROOT → 系统级 GOROOT。
// 都匹配不上时返回空串。
func CurrentID(root string, items []version.Item) (string, string) {
	link := filepath.Join(root, version.CurrentDirName)
	if target := junction.Target(link); target != "" {
		if id := matchPath(items, target); id != "" {
			return id, "current 联接"
		}
	}

	for _, sc := range []envstore.Scope{envstore.ScopeUser, envstore.ScopeMachine} {
		store := envstore.Store{Scope: sc}
		goroot, err := store.Goroot()
		if err != nil || goroot == "" {
			continue
		}
		if id := matchPath(items, goroot); id != "" {
			return id, "GOROOT（" + sc.DisplayName() + "）"
		}
	}
	return "", ""
}

func matchPath(items []version.Item, path string) string {
	want := strings.TrimSuffix(strings.TrimSpace(path), `\`)
	for _, it := range items {
		if strings.EqualFold(strings.TrimSuffix(it.Path, `\`), want) {
			return it.ID
		}
	}
	return ""
}

// ManagedBinFor 返回该模式下应写入 PATH 的目录。
func ManagedBinFor(root string, mode Mode, it version.Item) string {
	if mode == ModeLink {
		return filepath.Join(root, version.CurrentDirName, "bin")
	}
	return it.Bin
}

// ResidualWarnings 返回系统级里"会盖住用户级设置、且指向的不是当前版本"的条目。
//
// Windows 合并环境变量的顺序是"系统级在前、用户级在后"，系统级里的旧 Go 条目
// 会让用户级的新设置失效。但注意：系统级里那条**正确**的条目（current\bin 或当前
// 版本的 bin）不算残留 —— 否则「应用到系统级」成功后提示会永久消不掉。
func ResidualWarnings(root string, current version.Item) []string {
	machine := envstore.Store{Scope: envstore.ScopeMachine}
	out := make([]string, 0, 2)

	desired := filepath.Join(root, version.CurrentDirName, "bin")
	if current.Path != "" {
		desired = ManagedBinFor(root, DetectMode(root), current)
	}

	if v, err := machine.Path(); err == nil {
		if stale := staleManaged(envstore.FindManaged(v.Data, root), desired); len(stale) > 0 {
			out = append(out, fmt.Sprintf(
				"系统级 PATH 还有 %d 条别的 Go 条目（%s），会优先于当前版本，点「应用到系统级」可清理",
				len(stale), strings.Join(stale, "、")))
		}
	}

	if g, err := machine.Goroot(); err == nil && g != "" {
		out = append(out, "系统级 GOROOT 仍指向 "+g+"，它不会跟随切换，会造成版本错配，点「应用到系统级」可清除")
	}

	// 用户级 GOROOT 同样不该存在：已打开的终端/IDE 拿的是启动时的环境快照，
	// 切换后 PATH 走 current 联接已是新版本，GOROOT 却还是旧版本，两边错位。
	if g, err := (envstore.Store{Scope: envstore.ScopeUser}).Goroot(); err == nil && g != "" {
		out = append(out, "用户级 GOROOT 仍指向 "+g+"，它不会跟随切换，会造成版本错配，切换一次版本即可清除")
	}
	return out
}

// staleManaged 从受管条目里挑出与期望值不同的那些。
//
// 比较忽略大小写与结尾反斜杠，避免把同一个路径误判成残留。
func staleManaged(entries []string, desired string) []string {
	out := make([]string, 0, len(entries))
	for _, e := range entries {
		if !samePath(e, desired) {
			out = append(out, e)
		}
	}
	return out
}

func samePath(a, b string) bool {
	return strings.EqualFold(strings.TrimSuffix(strings.TrimSpace(a), `\`), strings.TrimSuffix(strings.TrimSpace(b), `\`))
}
