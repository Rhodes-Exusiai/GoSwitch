package switcher

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"GoSwitch/internal/config"
	"GoSwitch/internal/envstore"
	"GoSwitch/internal/junction"
	"GoSwitch/internal/version"
)

// TestEnsureLinkLifecycle 覆盖 current 联接的建、复用、改指、拒绝真实目录。
func TestEnsureLinkLifecycle(t *testing.T) {
	root := t.TempDir()

	v1 := filepath.Join(root, "go1.20")
	v2 := filepath.Join(root, "go1.27.4")
	for _, dir := range []string{v1, v2} {
		if err := os.MkdirAll(filepath.Join(dir, "bin"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	marker := filepath.Join(v1, "bin", "go.exe")
	if err := os.WriteFile(marker, []byte("keep-me"), 0o644); err != nil {
		t.Fatal(err)
	}

	link := filepath.Join(root, version.CurrentDirName)

	changed, err := ensureLink(link, v1)
	if err != nil {
		t.Fatalf("首次创建联接失败：%v", err)
	}
	if !changed {
		t.Fatal("首次创建应返回 changed=true")
	}

	changed, err = ensureLink(link, v1)
	if err != nil {
		t.Fatalf("重复指向同一目标不该报错：%v", err)
	}
	if changed {
		t.Fatal("目标未变时应返回 changed=false")
	}

	changed, err = ensureLink(link, v2)
	if err != nil {
		t.Fatalf("改指失败：%v", err)
	}
	if !changed {
		t.Fatal("改指应返回 changed=true")
	}
	if target := junction.Target(link); filepath.Clean(target) != filepath.Clean(v2) {
		t.Fatalf("联接应指向 %s，实际 %s", v2, target)
	}

	if _, err := os.Stat(marker); err != nil {
		t.Fatalf("改指后旧版本里的文件被删了：%v", err)
	}
}

func TestEnsureLinkRefusesRealDirectory(t *testing.T) {
	root := t.TempDir()
	target := filepath.Join(root, "go1.20")
	if err := os.MkdirAll(target, 0o755); err != nil {
		t.Fatal(err)
	}

	link := filepath.Join(root, version.CurrentDirName)
	if err := os.MkdirAll(link, 0o755); err != nil {
		t.Fatal(err)
	}
	keep := filepath.Join(link, "keep.txt")
	if err := os.WriteFile(keep, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}

	if _, err := ensureLink(link, target); err == nil {
		t.Fatal("current 是真实目录时必须拒绝并提示，而不是动手删")
	}
	if _, err := os.Stat(keep); err != nil {
		t.Fatalf("真实目录内容被删掉了：%v", err)
	}
}

func TestVerifyItemRejectsArm64(t *testing.T) {
	it := version.Item{ID: "go1.99", Bin: filepath.Join(t.TempDir(), "bin"), Arch: version.ArchARM64}
	if err := VerifyItem(it); err == nil {
		t.Skip("本机就是 ARM64，跳过该断言")
	}
}

func TestDetectModeOnWritableDir(t *testing.T) {
	if mode := DetectMode(t.TempDir()); mode != ModeLink {
		t.Fatalf("临时目录可写，应判定为 Link，实际 %s", mode)
	}
}

func TestManagedBinFor(t *testing.T) {
	root := `D:\Go Files\Go`
	it := version.Item{Bin: filepath.Join(root, "go1.27.4", "bin")}

	if got := ManagedBinFor(root, ModeLink, it); got != filepath.Join(root, "current", "bin") {
		t.Fatalf("Link 模式应指向 current\\bin，实际 %s", got)
	}
	if got := ManagedBinFor(root, ModeDirect, it); got != it.Bin {
		t.Fatalf("Direct 模式应指向版本自身 bin，实际 %s", got)
	}
}

// TestLiveSwitchToCurrent 是可选的真机集成测试：走完整切换链路，但目标是
// "当前已经生效的版本"，因此只会把同样的值写回去，不会改变系统状态。
//
// 默认跳过，避免在 GoLand 里一跑测试就动真实环境变量。需要时：
//
//	GOSWITCH_LIVE_TEST=1 go test ./internal/switcher -run TestLiveSwitch -v
func TestLiveSwitchToCurrent(t *testing.T) {
	if os.Getenv("GOSWITCH_LIVE_TEST") == "" {
		t.Skip("未设置 GOSWITCH_LIVE_TEST，跳过真机测试")
	}

	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("读取配置失败：%v", err)
	}
	root := cfg.Root

	items, err := version.Scan(root, nil)
	if err != nil {
		t.Fatalf("扫描失败：%v", err)
	}

	current, source := CurrentID(root, items)
	if current == "" {
		t.Skip("当前没有生效版本，跳过")
	}

	it, err := version.Resolve(items, current)
	if err != nil {
		t.Fatalf("解析当前版本失败：%v", err)
	}

	res, err := Switch(Options{
		Root:   root,
		Item:   it,
		Scopes: []envstore.Scope{envstore.ScopeUser},
		Report: func(s Step) { t.Logf("[%s] %s：%s", s.State, s.Title, s.Detail) },
	})
	if err != nil {
		t.Fatalf("切换失败：%v", err)
	}

	if res.ManagedBin == "" {
		t.Fatal("ManagedBin 为空")
	}
	if !strings.Contains(res.Steps[len(res.Steps)-1].Title, "回读自检") {
		t.Fatalf("最后一步应是回读自检，实际 %q", res.Steps[len(res.Steps)-1].Title)
	}

	after, _ := CurrentID(root, items)
	if !strings.EqualFold(after, current) {
		t.Fatalf("切换后当前版本应仍为 %s，实际 %s（来源 %s）", current, after, source)
	}
}

// TestStaleManaged 是"误报残留"的回归测试：
// 系统级里那条正确条目不能被当成残留，否则点完「应用到系统级」提示永远消不掉。
func TestStaleManaged(t *testing.T) {
	root := `D:/Go Files\Go`
	desired := root + `\current\bin`

	cases := []struct {
		name    string
		entries []string
		want    int
	}{
		{"空列表", nil, 0},
		{"只有正确条目", []string{desired}, 0},
		{"结尾多一个反斜杠", []string{desired + `\`}, 0},
		{"大小写不同", []string{`d:/go files\go\CURRENT\BIN`}, 0},
		{"指向旧版本", []string{root + `\go1.20\bin`}, 1},
		{"正确条目 + 旧版本", []string{desired, root + `\go1.22.12\bin`}, 1},
		{"历史遗留 Program Files 路径", []string{`D:/Develop/Program Files\Go1.20\bin`}, 1},
	}

	for _, c := range cases {
		got := staleManaged(c.entries, desired)
		if len(got) != c.want {
			t.Fatalf("[%s] 期望残留 %d 条，实际 %d 条：%v", c.name, c.want, len(got), got)
		}
	}
}
