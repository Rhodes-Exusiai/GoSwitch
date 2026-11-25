package envstore

import (
	"fmt"

	"golang.org/x/sys/windows/registry"
)

// Scope 表示环境变量的作用域。
type Scope string

const (
	// ScopeUser 是 HKCU\Environment，普通权限即可写。
	ScopeUser Scope = "User"
	// ScopeMachine 是 HKLM 下的系统环境，需要管理员权限。
	ScopeMachine Scope = "Machine"
)

// DisplayName 返回中文作用域名，用于界面与日志。
func (s Scope) DisplayName() string {
	if s == ScopeMachine {
		return "系统级"
	}
	return "用户级"
}

// Value 是一条注册表字符串值及其原始类型。
//
// 保留 Kind 是为了写回时不变形：REG_EXPAND_SZ 一旦被当成 REG_SZ 写回，
// Path 里的 %VAR% 就再也不会被展开了。
type Value struct {
	Data string
	Kind uint32
}

// Store 读写某个作用域下的环境变量。
type Store struct {
	Scope Scope
}

func (s Store) open(write bool) (registry.Key, error) {
	access := uint32(registry.QUERY_VALUE)
	if write {
		access |= registry.SET_VALUE
	}

	base, sub := registry.CURRENT_USER, `Environment`
	if s.Scope == ScopeMachine {
		base = registry.LOCAL_MACHINE
		sub = `SYSTEM\CurrentControlSet\Control\Session Manager\Environment`
	}

	k, err := registry.OpenKey(base, sub, access)
	if err != nil {
		if write {
			return 0, fmt.Errorf("无法写入%s环境变量（系统级需要管理员权限）", s.Scope.DisplayName())
		}
		return 0, fmt.Errorf("无法读取%s环境变量：%w", s.Scope.DisplayName(), err)
	}
	return k, nil
}

// Path 读取 Path 原始值，不做 %VAR% 展开。
func (s Store) Path() (Value, error) {
	k, err := s.open(false)
	if err != nil {
		return Value{}, err
	}
	defer k.Close()

	data, _, err := k.GetStringValue("Path")
	if err != nil {
		if err == registry.ErrNotExist {
			return Value{Kind: registry.SZ}, nil
		}
		return Value{}, fmt.Errorf("读取 Path 失败：%w", err)
	}

	return Value{Data: data, Kind: valueKind(k, "Path")}, nil
}

// valueKind 取注册表值的原始类型（REG_SZ / REG_EXPAND_SZ）。
//
// x/sys/windows/registry 没有直接暴露"取类型"的方法，用 2 字节缓冲调用
// GetValue 时必然返回 ERROR_MORE_DATA，但 valtype 已被正确填充。
func valueKind(k registry.Key, name string) uint32 {
	_, vt, _ := k.GetValue(name, make([]byte, 2))
	if vt == 0 {
		return registry.SZ
	}
	return vt
}

// SetPath 按原始类型写回 Path。
func (s Store) SetPath(v Value) error {
	k, err := s.open(true)
	if err != nil {
		return err
	}
	defer k.Close()

	if v.Kind == registry.EXPAND_SZ {
		return k.SetExpandStringValue("Path", v.Data)
	}
	return k.SetStringValue("Path", v.Data)
}

// ApplyPath 是"读 → 改写 → 写回 → 回读校验"的完整流程，最多重试 3 次。
//
// 返回是否真的发生了变化、清掉了多少条旧 Go 条目。
func (s Store) ApplyPath(root, desired string) (changed bool, removed int, err error) {
	var lastErr error

	for attempt := 0; attempt < 3; attempt++ {
		cur, err := s.Path()
		if err != nil {
			return false, 0, err
		}

		if cur.Data == "" {
			if err := s.SetPath(Value{Data: desired, Kind: registry.SZ}); err != nil {
				lastErr = err
				continue
			}
			return true, 0, nil
		}

		next, n := RewritePath(cur.Data, root, desired)
		if next == cur.Data {
			// 大小写敏感比较：与 PowerShell 版的 -ceq 一致，只有完全相同才算无变化。
			return false, n, nil
		}

		if err := s.SetPath(Value{Data: next, Kind: cur.Kind}); err != nil {
			lastErr = err
			continue
		}
		if back, berr := s.Path(); berr == nil && back.Data == next {
			return true, n, nil
		}
		lastErr = fmt.Errorf("%s Path 写入后回读不一致", s.Scope.DisplayName())
	}

	return false, 0, lastErr
}

// Goroot 读取 GOROOT，不存在时返回空串。
func (s Store) Goroot() (string, error) {
	k, err := s.open(false)
	if err != nil {
		return "", err
	}
	defer k.Close()

	v, _, err := k.GetStringValue("GOROOT")
	if err != nil {
		if err == registry.ErrNotExist {
			return "", nil
		}
		return "", fmt.Errorf("读取 GOROOT 失败：%w", err)
	}
	return v, nil
}

// SetGoroot 写入 GOROOT（统一为 REG_SZ，与 PowerShell 版行为一致）。
func (s Store) SetGoroot(v string) error {
	k, err := s.open(true)
	if err != nil {
		return err
	}
	defer k.Close()
	return k.SetStringValue("GOROOT", v)
}

// SetGorootIfChanged 仅在值不同时写入，返回是否写入。
func (s Store) SetGorootIfChanged(v string) (bool, error) {
	old, err := s.Goroot()
	if err != nil {
		return false, err
	}
	if old == v {
		return false, nil
	}
	return true, s.SetGoroot(v)
}

// DeleteGoroot 删除 GOROOT 值，返回是否真的删掉了东西。
//
// GOROOT 是"当前版本"的属性，写死在系统级会在下次切换后变成错的并覆盖用户级，
// 所以系统级不该保留它。
func (s Store) DeleteGoroot() (bool, error) {
	k, err := s.open(true)
	if err != nil {
		return false, err
	}
	defer k.Close()

	if _, _, err := k.GetStringValue("GOROOT"); err != nil {
		if err == registry.ErrNotExist {
			return false, nil
		}
		return false, fmt.Errorf("读取 GOROOT 失败：%w", err)
	}

	if err := k.DeleteValue("GOROOT"); err != nil && err != registry.ErrNotExist {
		return false, fmt.Errorf("删除 GOROOT 失败：%w", err)
	}
	return true, nil
}
