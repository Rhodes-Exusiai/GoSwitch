package version

import (
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSortDescNumericNotLexical(t *testing.T) {
	items := []Item{{ID: "go1.20"}, {ID: "go1.9"}, {ID: "go1.27.4"}, {ID: "go1.22.12"}}
	SortDesc(items)

	want := []string{"go1.27.4", "go1.22.12", "go1.20", "go1.9"}
	for i, w := range want {
		if items[i].ID != w {
			t.Fatalf("第 %d 位应为 %s，实际 %s（完整序列 %v）", i, w, items[i].ID, ids(items))
		}
	}
}

func TestResolve(t *testing.T) {
	items := []Item{
		{ID: "go1.20"},
		{ID: "go1.22.12"},
		{ID: "go1.26.11"},
		{ID: "go1.27.4"},
	}

	hit := map[string]string{
		"1.27":     "go1.27.4",
		"go1.27":   "go1.27.4",
		"1.27.4":   "go1.27.4",
		"GO1.27.4": "go1.27.4",
		"1.22":     "go1.22.12",
		"1.20":     "go1.20",
		"go1.20":   "go1.20",
	}
	for q, want := range hit {
		got, err := Resolve(items, q)
		if err != nil {
			t.Fatalf("Resolve(%q) 不该报错：%v", q, err)
		}
		if got.ID != want {
			t.Fatalf("Resolve(%q) = %s，期望 %s", q, got.ID, want)
		}
	}

	miss := []string{"1.270", "abc", "1.2", "go9"}
	for _, q := range miss {
		if got, err := Resolve(items, q); err == nil {
			t.Fatalf("Resolve(%q) 应当报错，却命中 %s", q, got.ID)
		} else {
			var nf *ErrNotFound
			if !errors.As(err, &nf) {
				t.Fatalf("Resolve(%q) 应返回 ErrNotFound，实际 %T: %v", q, err, err)
			}
		}
	}

	if _, err := Resolve(items, "  *  "); err == nil {
		t.Fatal("清洗后为空的输入应当报错")
	}
}

func TestResolveAmbiguous(t *testing.T) {
	items := []Item{{ID: "go1.26.9"}, {ID: "go1.26.11"}}
	_, err := Resolve(items, "1.26")

	var amb *ErrAmbiguous
	if !errors.As(err, &amb) {
		t.Fatalf("应返回 ErrAmbiguous，实际 %T: %v", err, err)
	}
	if len(amb.Candidates) != 2 {
		t.Fatalf("候选数应为 2，实际 %v", amb.Candidates)
	}
	if !strings.Contains(err.Error(), "请写完整版本号") {
		t.Fatalf("错误文案缺少引导：%v", err)
	}
}

func TestCompatible(t *testing.T) {
	cases := []struct {
		arch, host string
		want       bool
	}{
		{ArchAMD64, ArchAMD64, true},
		{ArchAMD64, Arch386, true},
		{ArchAMD64, ArchARM64, false},
		{Arch386, ArchAMD64, true},
		{Arch386, ArchARM64, true},
		{ArchARM64, ArchARM64, true},
		{ArchARM64, ArchAMD64, false},
		{ArchARM, ArchAMD64, false},
		{ArchUnreadable, ArchAMD64, false},
	}
	for _, c := range cases {
		if got := Compatible(c.arch, c.host); got != c.want {
			t.Fatalf("Compatible(%s,%s) = %v，期望 %v", c.arch, c.host, got, c.want)
		}
	}
}

func TestClassifyPriority(t *testing.T) {
	if ok, reason := classify(ArchARM64, ArchAMD64, "go1.27.4", "go1.27.4"); ok || !strings.Contains(reason, "架构不匹配") {
		t.Fatalf("架构不兼容应优先报警，实际 ok=%v reason=%q", ok, reason)
	}
	if ok, reason := classify(ArchAMD64, ArchAMD64, "", "go1.27.4"); ok || reason != "异常：go.exe 无法运行" {
		t.Fatalf("空版本应报无法运行，实际 ok=%v reason=%q", ok, reason)
	}
	if ok, reason := classify(ArchAMD64, ArchAMD64, "go1.27.4", "go1.26.11"); ok || !strings.Contains(reason, "版本号不一致") {
		t.Fatalf("版本不一致应报警，实际 ok=%v reason=%q", ok, reason)
	}
	if ok, reason := classify(ArchAMD64, ArchAMD64, "go1.27.4", ""); !ok || reason != "" {
		t.Fatalf("无 VERSION 文件不该判为异常，实际 ok=%v reason=%q", ok, reason)
	}
}

func TestPeArch(t *testing.T) {
	dir := t.TempDir()

	if got := PeArch(filepath.Join(dir, "missing.exe")); got != ArchUnreadable {
		t.Fatalf("文件不存在应返回 %s，实际 %s", ArchUnreadable, got)
	}

	arm := writeFakeExe(t, dir, "arm.exe", 0xAA64)
	if got := PeArch(arm); got != ArchARM64 {
		t.Fatalf("期望 arm64，实际 %s", got)
	}

	x64 := writeFakeExe(t, dir, "x64.exe", 0x8664)
	if got := PeArch(x64); got != ArchAMD64 {
		t.Fatalf("期望 amd64，实际 %s", got)
	}

	odd := writeFakeExe(t, dir, "odd.exe", 0x9999)
	if got := PeArch(odd); got != "未知(0x9999)" {
		t.Fatalf("期望 未知(0x9999)，实际 %s", got)
	}

	truncated := filepath.Join(dir, "trunc.exe")
	if err := os.WriteFile(truncated, []byte("MZ"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := PeArch(truncated); got != ArchUnreadable {
		t.Fatalf("截断文件应返回 %s，实际 %s", ArchUnreadable, got)
	}
}

func TestScan(t *testing.T) {
	root := t.TempDir()

	writeVersionDir(t, root, "go1.27.4", 0x8664, "go1.27.4")
	writeVersionDir(t, root, "go1.20", 0x8664, "go1.20")
	writeVersionDir(t, root, "go1.26.0", 0x8664, "go1.26.11") // VERSION 与实际不符
	writeVersionDir(t, root, "go1.99.0", 0xAA64, "")          // arm64 包，本机不可用
	writeVersionDir(t, root, "current", 0x8664, "go1.27.4")   // 必须被跳过

	// 没有 bin\go.exe 的目录不算版本
	if err := os.MkdirAll(filepath.Join(root, "go1.11"), 0o755); err != nil {
		t.Fatal(err)
	}

	probe := func(exe string) (string, error) {
		base := filepath.Base(filepath.Dir(filepath.Dir(exe)))
		if base == "go1.20" {
			return "", errors.New("boom")
		}
		return "go version " + base + " windows/amd64", nil
	}

	items, err := Scan(root, probe)
	if err != nil {
		t.Fatalf("Scan 失败：%v", err)
	}
	if len(items) != 4 {
		t.Fatalf("应发现 4 个版本，实际 %d：%v", len(items), ids(items))
	}
	if items[0].ID != "go1.99.0" {
		t.Fatalf("排序后首位应为 go1.99.0，实际 %s", items[0].ID)
	}

	byID := map[string]Item{}
	for _, it := range items {
		byID[it.ID] = it
	}

	if it := byID["go1.99.0"]; it.Healthy || !strings.Contains(it.Reason, "架构不匹配（arm64 包") {
		t.Fatalf("arm64 包应判为架构不匹配，实际 %+v", it)
	}
	if it := byID["go1.20"]; it.Healthy || it.Reason != "异常：go.exe 无法运行" {
		t.Fatalf("probe 失败应判为无法运行，实际 %+v", it)
	}
	if it := byID["go1.26.0"]; it.Healthy || !strings.Contains(it.Reason, "版本号不一致（VERSION=go1.26.11）") {
		t.Fatalf("VERSION 不符应报警，实际 %+v", it)
	}
	if it := byID["go1.27.4"]; !it.Healthy || it.Reason != "" {
		t.Fatalf("go1.27.4 应健康，实际 %+v", it)
	}
}

func TestScanErrors(t *testing.T) {
	if _, err := Scan(filepath.Join(t.TempDir(), "nope"), nil); err == nil {
		t.Fatal("根目录不存在应当报错")
	}

	empty := t.TempDir()
	if _, err := Scan(empty, nil); err == nil {
		t.Fatal("没有任何版本时应当报错")
	}
}

// writeFakeExe 造一个只含 PE 头的最小文件，供 PeArch 读取。
func writeFakeExe(t *testing.T, dir, name string, machine uint16) string {
	t.Helper()

	buf := make([]byte, 0x100)
	copy(buf[0:], "MZ")
	binary.LittleEndian.PutUint32(buf[0x3C:], 0x80)
	copy(buf[0x80:], "PE\x00\x00")
	binary.LittleEndian.PutUint16(buf[0x84:], machine)

	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, buf, 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func writeVersionDir(t *testing.T, root, name string, machine uint16, declared string) {
	t.Helper()

	dir := filepath.Join(root, name)
	bin := filepath.Join(dir, "bin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	writeFakeExe(t, bin, "go.exe", machine)
	if declared != "" {
		if err := os.WriteFile(filepath.Join(dir, "VERSION"), []byte(declared+"\ntime 2026-01-01T00:00:00Z\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}
