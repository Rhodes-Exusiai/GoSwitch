// Package switcher 编排"切换版本"的完整动作。
//
// 顺序不可调换：先校验、再判定模式、再改联接、最后写环境变量。
// Link 模式下 PATH 恒为 <root>\current\bin，只要联接改成功就全量生效；
// 反过来先写注册表，一旦建链失败就会留下"PATH 指向不存在的版本"的坏状态。
package switcher

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"GoSwitch/internal/elevate"
	"GoSwitch/internal/envstore"
	"GoSwitch/internal/junction"
	"GoSwitch/internal/version"
	"GoSwitch/internal/winapi"
)

// Mode 是部署模式。
type Mode string

const (
	// ModeLink 表示版本根目录可写，用 current 联接切换。
	ModeLink Mode = "link"
	// ModeDirect 表示版本根目录只读，PATH 直接指向版本目录。
	ModeDirect Mode = "direct"
)

// Display 返回模式的中文说明。
func (m Mode) Display() string {
	if m == ModeLink {
		return "Link（current 联接）"
	}
	return "Direct（PATH 直指）"
}

// StepState 是单步结果状态。
type StepState string

const (
	// StateOK 成功。
	StateOK StepState = "ok"
	// StateWarn 成功但有提醒。
	StateWarn StepState = "warn"
	// StateFail 失败。
	StateFail StepState = "fail"
	// StateInfo 纯信息。
	StateInfo StepState = "info"
)

// Step 是一条可回显给界面的进度。
type Step struct {
	Title  string
	State  StepState
	Detail string
}

// Options 是一次切换的输入。
type Options struct {
	Root   string
	Item   version.Item
	Scopes []envstore.Scope
	Report func(Step)
}

// Result 是一次切换的结果。
type Result struct {
	Target     string
	Mode       Mode
	ManagedBin string
	Goroot     string
	Steps      []Step
	Warnings   []string
}

// Switch 执行用户级切换（不涉及提权）。
func Switch(opts Options) (*Result, error) {
	if len(opts.Scopes) == 0 {
		opts.Scopes = []envstore.Scope{envstore.ScopeUser}
	}

	res := &Result{Target: opts.Item.ID, Goroot: opts.Item.Path}
	report := func(s Step) {
		res.Steps = append(res.Steps, s)
		if s.State == StateWarn || s.State == StateFail {
			res.Warnings = append(res.Warnings, s.Detail)
		}
		if opts.Report != nil {
			opts.Report(s)
		}
	}

	if err := VerifyItem(opts.Item); err != nil {
		report(Step{Title: "校验目标版本", State: StateFail, Detail: err.Error()})
		return res, err
	}
	report(Step{Title: "校验目标版本", State: StateOK, Detail: opts.Item.Actual})

	if writable(opts.Root) {
		res.Mode = ModeLink
		res.ManagedBin = filepath.Join(opts.Root, version.CurrentDirName, "bin")
		report(Step{Title: "判定部署模式", State: StateOK, Detail: "版本根目录可写，使用 current 联接"})
	} else {
		res.Mode = ModeDirect
		res.ManagedBin = opts.Item.Bin
		report(Step{Title: "判定部署模式", State: StateWarn, Detail: "版本根目录只读，PATH 将直接指向版本目录"})
	}

	linkPath := filepath.Join(opts.Root, version.CurrentDirName)
	if res.Mode == ModeLink {
		changed, err := ensureLink(linkPath, opts.Item.Path)
		if err != nil {
			report(Step{Title: "更新 current 联接", State: StateFail, Detail: err.Error()})
			return res, err
		}
		detail := "current -> " + opts.Item.ID
		if !changed {
			detail = "已指向 " + opts.Item.ID + "，无需改动"
		}
		report(Step{Title: "更新 current 联接", State: StateOK, Detail: detail})
	} else {
		report(Step{Title: "更新 current 联接", State: StateInfo, Detail: "Direct 模式不改动 current"})
	}

	for _, sc := range opts.Scopes {
		if err := applyScope(sc, opts.Root, opts.Item, res.ManagedBin, report); err != nil {
			return res, err
		}
	}

	envstore.RefreshProcess(opts.Item.Path, opts.Root, res.ManagedBin)
	report(Step{Title: "刷新当前进程环境", State: StateOK, Detail: "GOROOT 与 PATH 已在本进程生效"})

	if err := winapi.BroadcastEnvironmentChange(); err != nil {
		report(Step{Title: "通知系统环境变更", State: StateWarn, Detail: "广播失败，不影响新开终端读取"})
	} else {
		report(Step{Title: "通知系统环境变更", State: StateOK, Detail: "已广播 WM_SETTINGCHANGE"})
	}

	checkResidual(opts.Root, opts.Item, opts.Scopes, report)

	managedExe := filepath.Join(res.ManagedBin, "go.exe")
	if out, err := version.DefaultProbe(managedExe); err != nil {
		report(Step{Title: "回读自检", State: StateWarn, Detail: "无法通过新入口运行 go.exe：" + err.Error()})
	} else {
		report(Step{Title: "回读自检", State: StateOK, Detail: strings.TrimSpace(out)})
	}

	return res, nil
}

// VerifyItem 双重校验：架构兼容 + 实际能跑起来。
func VerifyItem(it version.Item) error {
	host := version.HostArch()
	if !version.Compatible(it.Arch, host) {
		return fmt.Errorf("该版本是 %s 包，本机为 %s，无法运行。请改用 windows-amd64 发行包", it.Arch, host)
	}

	exe := filepath.Join(it.Bin, "go.exe")
	out, err := version.DefaultProbe(exe)
	if err != nil {
		return fmt.Errorf("该版本无法在本机运行（%s）：%v。常见成因：文件不完整或解压中断，建议重新下载 windows-amd64 包覆盖该目录", it.ID, err)
	}
	if version.ParseGoVersion(out) == "" {
		return fmt.Errorf("该版本的 go.exe 返回异常，已终止。输出：%s", out)
	}
	return nil
}

// ensureLink 保证 linkPath 是指向 target 的联接，返回是否发生了改动。
func ensureLink(linkPath, target string) (bool, error) {
	kind, current, err := junction.Inspect(linkPath)
	if err != nil {
		return false, err
	}

	switch {
	case kind == junction.KindDirectory:
		return false, fmt.Errorf("%q 是真实目录而非联接，为避免误删已停止。请先手动移走该目录", linkPath)
	case kind.IsLink():
		if strings.EqualFold(strings.TrimSuffix(current, `\`), strings.TrimSuffix(target, `\`)) {
			return false, nil
		}
		if err := junction.Delete(linkPath); err != nil {
			return false, fmt.Errorf("删除旧联接失败：%w", err)
		}
	}

	if err := junction.Create(linkPath, target); err != nil {
		return false, err
	}
	return true, nil
}

func applyScope(sc envstore.Scope, root string, it version.Item, managedBin string, report func(Step)) error {
	store := envstore.Store{Scope: sc}

	if sc == envstore.ScopeMachine {
		// 系统级刻意不写 GOROOT：它是个静态值，这次写对了，下次切版本就指向旧版本，
		// 还会盖住用户级设置，导致"go1.20 的 GOROOT 配 go1.27.4 的编译器"这类错误。
		// 系统级 PATH 指向 current\bin，靠联接自然跟随版本，已经足够。
		removed, err := store.DeleteGoroot()
		if err != nil {
			report(Step{Title: sc.DisplayName() + " GOROOT", State: StateFail, Detail: err.Error()})
			return err
		}
		if removed {
			report(Step{Title: sc.DisplayName() + " GOROOT", State: StateOK, Detail: "已移除（它会覆盖后续切换）"})
		} else {
			report(Step{Title: sc.DisplayName() + " GOROOT", State: StateOK, Detail: "本就未设置，无需处理"})
		}
	} else {
		changed, err := store.SetGorootIfChanged(it.Path)
		if err != nil {
			report(Step{Title: sc.DisplayName() + " GOROOT", State: StateFail, Detail: err.Error()})
			return err
		}
		detail := it.Path
		if !changed {
			detail += "（已是该值）"
		}
		report(Step{Title: sc.DisplayName() + " GOROOT", State: StateOK, Detail: detail})
	}

	pathChanged, removed, err := store.ApplyPath(root, managedBin)
	if err != nil {
		report(Step{Title: sc.DisplayName() + " PATH", State: StateFail, Detail: err.Error()})
		return err
	}
	pathDetail := managedBin
	switch {
	case !pathChanged:
		pathDetail += "（已是目标值）"
	case removed > 0:
		pathDetail += fmt.Sprintf("（清理 %d 条旧 Go 条目，其余条目原序保留）", removed)
	default:
		pathDetail += "（新增该条目）"
	}
	report(Step{Title: sc.DisplayName() + " PATH", State: StateOK, Detail: pathDetail})
	return nil
}

// checkResidual 在未写系统级时，提醒系统级里可能存在的旧条目。
func checkResidual(root string, current version.Item, scopes []envstore.Scope, report func(Step)) {
	for _, sc := range scopes {
		if sc == envstore.ScopeMachine {
			return
		}
	}

	for _, w := range ResidualWarnings(root, current) {
		report(Step{Title: "系统级残留检查", State: StateWarn, Detail: w})
	}
}

// writable 通过实际创建临时文件判断目录可写。
func writable(dir string) bool {
	f, err := os.CreateTemp(dir, ".goswitch-probe-*.tmp")
	if err != nil {
		return false
	}
	name := f.Name()
	_ = f.Close()
	_ = os.Remove(name)
	return true
}

// RunElevatedJob 是提权子进程的入口，返回进程退出码。
func RunElevatedJob(jobPath string) int {
	job, err := elevate.ReadJob(jobPath)
	if err != nil {
		// 连任务都读不出来，无法定位结果文件，只能在退出码上体现。
		return 2
	}

	paths := elevate.Paths{
		Job:    jobPath,
		Result: filepath.Join(filepath.Dir(jobPath), "result-"+job.Nonce+".json"),
	}
	res := elevate.Result{Nonce: job.Nonce}

	store := envstore.Store{Scope: envstore.ScopeMachine}

	// 与用户级切换保持一致：系统级只写 PATH，不写 GOROOT。
	removedGoroot, err := store.DeleteGoroot()
	if err != nil {
		res.Error = "清理系统级 GOROOT 失败：" + err.Error()
	} else if changed, removed, err := store.ApplyPath(job.Root, job.ManagedBin); err != nil {
		res.Error = "写入系统级 PATH 失败：" + err.Error()
	} else {
		detail := "系统级 PATH 已指向 " + job.ManagedBin
		if changed {
			detail += fmt.Sprintf("（清理 %d 条旧条目）", removed)
		} else {
			detail += "（本就是目标值）"
		}
		if removedGoroot {
			detail += "；已移除系统级 GOROOT，避免它盖住后续切换"
		}
		res.Detail = append(res.Detail, detail)
		res.OK = true
	}

	if res.OK {
		if err := winapi.BroadcastEnvironmentChange(); err != nil {
			res.Detail = append(res.Detail, "环境变更广播失败，新开终端可能需重新登录")
		}
	}

	if err := elevate.WriteResult(paths, res); err != nil && res.OK {
		return 3
	}
	if !res.OK {
		return 1
	}
	return 0
}

// RequestElevation 请求管理员权限写系统级变量。
func RequestElevation(root string, it version.Item, managedBin string) (*Result, error) {
	job, err := elevate.NewJob(root, it.Path, managedBin)
	if err != nil {
		return nil, err
	}

	paths, err := elevate.Write(job)
	if err != nil {
		return nil, err
	}
	defer elevate.Cleanup(paths)

	code, err := elevate.Launch(paths)
	if err != nil {
		if errors.Is(err, winapi.ErrElevationCancelled) {
			return nil, err
		}
		return nil, fmt.Errorf("启动提权进程失败：%w", err)
	}

	res, err := elevate.ReadResult(paths, job.Nonce)
	if err != nil {
		return nil, err
	}
	if !res.OK {
		return nil, fmt.Errorf("系统级写入失败：%s", res.Error)
	}
	if code != 0 {
		return nil, fmt.Errorf("提权进程异常退出（退出码 %d）", code)
	}

	out := &Result{
		Target:     it.ID,
		Goroot:     it.Path,
		ManagedBin: managedBin,
		Steps: []Step{{
			Title:  "系统级变量",
			State:  StateOK,
			Detail: strings.Join(res.Detail, "；"),
		}},
	}
	return out, nil
}
