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

// ResidualWarnings 返回系统级里可能盖住用户级设置的残留项。
//
// Windows 合并环境变量的顺序是"系统级在前、用户级在后"，系统级里的旧 Go 条目
// 会让用户级的新设置失效，所以界面要主动提示。
func ResidualWarnings(root string) []string {
	machine := envstore.Store{Scope: envstore.ScopeMachine}
	out := make([]string, 0, 2)

	if v, err := machine.Path(); err == nil {
		if found := envstore.FindManaged(v.Data, root); len(found) > 0 {
			out = append(out, fmt.Sprintf(
				"系统级 PATH 仍有 %d 条 Go 条目且优先级更高，建议点击「应用到系统级」", len(found)))
		}
	}

	if g, err := machine.Goroot(); err == nil && g != "" {
		out = append(out, "系统级 GOROOT 仍指向 "+g+"，会覆盖用户级设置")
	}
	return out
}
