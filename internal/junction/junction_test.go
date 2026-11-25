package junction

import (
	"os"
	"path/filepath"
	"testing"
)

// TestCreateInspectDelete 覆盖核心安全属性：删掉联接后目标目录与文件必须原封不动。
func TestCreateInspectDelete(t *testing.T) {
	root := t.TempDir()
	target := filepath.Join(root, "go1.27.4")
	marker := filepath.Join(target, "bin", "go.exe")

	if err := os.MkdirAll(filepath.Join(target, "bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(marker, []byte("not a real exe"), 0o644); err != nil {
		t.Fatal(err)
	}

	link := filepath.Join(root, "current")
	if err := Create(link, target); err != nil {
		t.Fatalf("创建联接失败：%v", err)
	}

	kind, got, err := Inspect(link)
	if err != nil {
		t.Fatalf("Inspect 失败：%v", err)
	}
	if kind != KindJunction {
		t.Fatalf("类型应为目录联接，实际 %s", kind)
	}
	if filepath.Clean(got) != filepath.Clean(target) {
		t.Fatalf("目标应为 %s，实际 %s", target, got)
	}

	// 通过联接能读到目标里的文件
	if _, err := os.Stat(filepath.Join(link, "bin", "go.exe")); err != nil {
		t.Fatalf("通过联接访问目标文件失败：%v", err)
	}

	if err := Delete(link); err != nil {
		t.Fatalf("删除联接失败：%v", err)
	}

	if _, err := os.Stat(marker); err != nil {
		t.Fatalf("删除联接后目标文件不见了，这是最严重的数据事故：%v", err)
	}
	if kind, _, _ := Inspect(link); kind != KindMissing {
		t.Fatalf("删除后联接应不存在，实际 %s", kind)
	}
	if kind, _, _ := Inspect(target); kind != KindDirectory {
		t.Fatalf("目标应仍是真实目录，实际 %s", kind)
	}
}

// TestDeleteRefusesRealDirectory 是防误删的最后一道闸门。
func TestDeleteRefusesRealDirectory(t *testing.T) {
	dir := t.TempDir()
	real := filepath.Join(dir, "current")
	keep := filepath.Join(real, "keep.txt")

	if err := os.MkdirAll(real, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(keep, []byte("keep"), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := Delete(real); err == nil {
		t.Fatal("真实目录必须拒绝删除")
	}
	if _, err := os.Stat(keep); err != nil {
		t.Fatalf("真实目录里的文件被删掉了：%v", err)
	}
}

func TestCreateRejectsExistingLink(t *testing.T) {
	root := t.TempDir()
	target := filepath.Join(root, "go1.20")
	if err := os.MkdirAll(target, 0o755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(root, "current")
	if err := Create(link, target); err != nil {
		t.Fatal(err)
	}

	if err := Create(link, target); err == nil {
		t.Fatal("联接已存在时不应静默覆盖")
	}
}

func TestCreateRejectsMissingTarget(t *testing.T) {
	root := t.TempDir()
	link := filepath.Join(root, "current")
	if err := Create(link, filepath.Join(root, "nope")); err == nil {
		t.Fatal("目标不存在时应当报错")
	}
	if _, err := os.Lstat(link); err == nil {
		t.Fatal("失败后不应残留空目录")
	}
}

func TestDeleteMissingIsNoop(t *testing.T) {
	if err := Delete(filepath.Join(t.TempDir(), "nope")); err != nil {
		t.Fatalf("删除不存在的路径应视作成功，实际 %v", err)
	}
}

func TestInspectRealDirectory(t *testing.T) {
	dir := t.TempDir()
	kind, target, err := Inspect(dir)
	if err != nil {
		t.Fatal(err)
	}
	if kind != KindDirectory || target != "" {
		t.Fatalf("应识别为真实目录且无目标，实际 %s / %q", kind, target)
	}
}
