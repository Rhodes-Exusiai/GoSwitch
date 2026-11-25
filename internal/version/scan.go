package version

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"time"
)

// CurrentDirName 是"当前版本"联接的固定名称，扫描时必须跳过。
const CurrentDirName = "current"

// probeTimeout 是执行 go.exe version 的超时，避免残缺文件把扫描卡死。
const probeTimeout = 5 * time.Second

var goVersionRe = regexp.MustCompile(`^go version (\S+)`)

// ProbeFunc 执行 go.exe version 并返回原始输出。
type ProbeFunc func(exePath string) (string, error)

// Scan 扫描版本根目录，返回按版本号降序排列的结果。
//
// 判定依据与原 PowerShell 脚本一致：必须是子目录、名字不是 current、
// 不是联接、且存在 bin\go.exe。
func Scan(root string, probe ProbeFunc) ([]Item, error) {
	if probe == nil {
		probe = DefaultProbe
	}

	st, err := os.Stat(root)
	if err != nil {
		return nil, fmt.Errorf("版本根目录不存在：%s", root)
	}
	if !st.IsDir() {
		return nil, fmt.Errorf("版本根目录不是文件夹：%s", root)
	}

	entries, err := os.ReadDir(root)
	if err != nil {
		return nil, fmt.Errorf("读取版本根目录失败：%w", err)
	}

	host := HostArch()
	items := make([]Item, 0, len(entries))

	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		if strings.EqualFold(e.Name(), CurrentDirName) {
			continue
		}

		dir := filepath.Join(root, e.Name())
		if isLink(dir) {
			continue
		}

		exe := filepath.Join(dir, "bin", "go.exe")
		if fi, err := os.Stat(exe); err != nil || fi.IsDir() {
			continue
		}

		it := Item{
			ID:   e.Name(),
			Path: dir,
			Bin:  filepath.Join(dir, "bin"),
			Arch: PeArch(exe),
		}
		it.Declared = readDeclared(filepath.Join(dir, "VERSION"))

		if Compatible(it.Arch, host) {
			if out, err := probe(exe); err == nil {
				it.Actual = ParseGoVersion(out)
			}
		}

		it.Healthy, it.Reason = classify(it.Arch, host, it.Actual, it.Declared)
		items = append(items, it)
	}

	if len(items) == 0 {
		return nil, fmt.Errorf("在 %s 下未发现任何含 bin\\go.exe 的版本目录", root)
	}

	SortDesc(items)
	return items, nil
}

// classify 按优先级给出健康状态与原因，顺序不能调整。
func classify(arch, host, actual, declared string) (bool, string) {
	if !Compatible(arch, host) {
		return false, fmt.Sprintf("架构不匹配（%s 包，本机 %s）", arch, host)
	}
	if actual == "" {
		return false, "异常：go.exe 无法运行"
	}
	if declared != "" && !strings.EqualFold(actual, declared) {
		return false, fmt.Sprintf("版本号不一致（VERSION=%s）", declared)
	}
	return true, ""
}

// isLink 判断目录是否为联接或符号链接。
// Go 在 Windows 上把 junction 也报告为 ModeSymlink。
func isLink(path string) bool {
	fi, err := os.Lstat(path)
	if err != nil {
		return false
	}
	return fi.Mode()&os.ModeSymlink != 0
}

func readDeclared(versionFile string) string {
	b, err := os.ReadFile(versionFile)
	if err != nil {
		return ""
	}
	line, _, _ := strings.Cut(string(b), "\n")
	return strings.TrimSpace(line)
}

// ParseGoVersion 从 `go version go1.27.4 windows/amd64` 里取出 go1.27.4。
func ParseGoVersion(out string) string {
	if m := goVersionRe.FindStringSubmatch(strings.TrimSpace(out)); m != nil {
		return m[1]
	}
	return ""
}

// DefaultProbe 启动 go.exe 取版本，最多等 5 秒，不弹控制台窗口。
//
// 必须在"干净环境"里执行，否则结果会被启动目录污染：
//   - 工作目录若含 go.mod（例如 go 1.27），GOTOOLCHAIN=auto 会让 go1.22 自己去
//     下载并切换到 1.27，输出变成 go1.27.0，导致旧版本被误判为"无法运行"，
//     甚至触发一次不必要的联网下载。故工作目录固定为系统临时目录。
//   - 环境里残留的 GOROOT 指向别的版本会让 go 直接拒绝运行，故清掉。
//   - GOWORK 同理，可能强制切到工作区指定的工具链。
func DefaultProbe(exePath string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), probeTimeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, exePath, "version")
	cmd.Dir = os.TempDir()
	cmd.Env = probeEnv()
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: 0x08000000, // CREATE_NO_WINDOW
	}
	out, err := cmd.Output()
	return strings.TrimSpace(string(out)), err
}

// probeEnv 构造探针用的干净环境：去掉会干扰版本判定的变量，并关掉工具链自动切换。
func probeEnv() []string {
	drop := map[string]bool{
		"GOROOT":  true,
		"GOWORK":  true,
		"GOFLAGS": true,
	}

	src := os.Environ()
	env := make([]string, 0, len(src)+1)
	for _, kv := range src {
		key, _, _ := strings.Cut(kv, "=")
		if drop[strings.ToUpper(key)] {
			continue
		}
		env = append(env, kv)
	}
	return append(env, "GOTOOLCHAIN=local")
}
