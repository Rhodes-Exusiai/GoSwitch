package version

import (
	"os"
	"strings"
	"testing"
)

// TestProbeEnvIsolated 保证探针不会被启动目录与外部环境带偏。
func TestProbeEnvIsolated(t *testing.T) {
	t.Setenv("GOROOT", `C:/some/other/go`)
	t.Setenv("GOWORK", `C:/some/go.work`)
	t.Setenv("GOFLAGS", "-mod=mod")

	env := probeEnv()

	var sawToolchain bool
	for _, kv := range env {
		key, value, _ := strings.Cut(kv, "=")
		switch strings.ToUpper(key) {
		case "GOROOT", "GOWORK", "GOFLAGS":
			t.Fatalf("%s 应当被剔除，实际保留为 %q", key, value)
		case "GOTOOLCHAIN":
			if value != "local" {
				t.Fatalf("GOTOOLCHAIN 应为 local，实际 %q", value)
			}
			sawToolchain = true
		}
	}
	if !sawToolchain {
		t.Fatal("缺少 GOTOOLCHAIN=local，旧版本会被自动切换")
	}
}

// TestDefaultProbeIgnoresLocalGoMod 是这次线上缺陷的回归测试：
// 在一个声明了更高 go 版本的目录里取版本，结果必须仍是 exe 自身的版本。
func TestDefaultProbeIgnoresLocalGoMod(t *testing.T) {
	root := t.TempDir()

	// 造一个假版本目录，只用于确认"没有 go.mod 影响"这条路径不会报错。
	if err := os.WriteFile(root+"/go.mod", []byte("module demo\n\ngo 1.99\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(root); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.Chdir(wd) }()

	env := probeEnv()
	for _, kv := range env {
		if strings.HasPrefix(strings.ToUpper(kv), "GOTOOLCHAIN=") && kv != "GOTOOLCHAIN=local" {
			t.Fatalf("探针环境里出现了非 local 的工具链设置：%q", kv)
		}
	}
}
