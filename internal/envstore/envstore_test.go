package envstore

import (
	"strings"
	"testing"
)

const testRoot = `D:\Develop\Work Files\Go Files\Go`

func TestIsManagedBin(t *testing.T) {
	cases := []struct {
		entry string
		want  bool
	}{
		{testRoot + `\current\bin`, true},
		{testRoot + `\current\bin\`, true},
		{testRoot + `\bin`, true},
		{testRoot + `\go1.20\bin`, true},
		{testRoot + `\go1.27.4\bin`, true},
		{testRoot + `\GO1.27.4\BIN`, true},
		{`C:\Go1.22\bin`, true},                       // 历史遗留
		{`D:\Develop\Program Files\Go1.20\bin`, true}, // 历史遗留
		{testRoot + `\GoSwitch\bin`, false},           // 同名前缀，但不是版本目录
		{testRoot + `\go1.20\lib`, false},
		{testRoot + `\go1.20`, false},
		{`C:\Users\Liu\go\bin`, false}, // 用户 GOPATH 的 bin，绝不能误删
		{testRoot + `\current\bin2`, false},
		{``, false},
		{`   `, false},
	}

	for _, c := range cases {
		if got := IsManagedBin(c.entry, testRoot); got != c.want {
			t.Fatalf("IsManagedBin(%q) = %v，期望 %v", c.entry, got, c.want)
		}
	}
}

func TestRewritePath(t *testing.T) {
	desired := testRoot + `\current\bin`

	cases := []struct {
		name        string
		in          string
		want        string
		wantRemoved int
	}{
		{
			name: "空值只留目标",
			in:   "",
			want: desired,
		},
		{
			name: "无 Go 条目时插到最前",
			in:   `C:\Windows;C:\Windows\System32`,
			want: desired + `;C:\Windows;C:\Windows\System32`,
		},
		{
			name:        "替换旧的版本条目并保持原位置",
			in:          `C:\Windows;` + testRoot + `\go1.20\bin;C:\Windows\System32`,
			want:        `C:\Windows;` + desired + `;C:\Windows\System32`,
			wantRemoved: 1,
		},
		{
			name:        "多条旧 Go 条目只留一条",
			in:          `C:\Windows;` + testRoot + `\current\bin;C:\Windows\System32;` + testRoot + `\go1.22.12\bin`,
			want:        `C:\Windows;` + desired + `;C:\Windows\System32`,
			wantRemoved: 2,
		},
		{
			name: "空条目被清理",
			in:   `C:\Windows;;C:\Windows\System32;`,
			want: desired + `;C:\Windows;C:\Windows\System32`,
		},
		{
			name: "大小写重复只留一个",
			in:   `C:\Windows;c:\windows`,
			want: desired + `;C:\Windows`,
		},
		{
			name: "目标已在首位时结果不变",
			in:   desired + `;C:\Windows`,
			want: desired + `;C:\Windows`,
		},
		{
			name: "非 Go 条目顺序完全保留",
			in:   `A;B;C;` + testRoot + `\go1.20\bin;D`,
			want: `A;B;C;` + desired + `;D`,
		},
	}

	for _, c := range cases {
		got, removed := RewritePath(c.in, testRoot, desired)
		if got != c.want {
			t.Fatalf("[%s] 结果不符\n 期望 %q\n 实际 %q", c.name, c.want, got)
		}
		if c.wantRemoved > 0 && removed != c.wantRemoved {
			t.Fatalf("[%s] 移除数应为 %d，实际 %d", c.name, c.wantRemoved, removed)
		}
	}
}

func TestRewritePathKeepsUserGopathBin(t *testing.T) {
	desired := testRoot + `\current\bin`
	in := `C:\Users\Liu\go\bin;` + testRoot + `\go1.20\bin`
	got, _ := RewritePath(in, testRoot, desired)

	if !strings.Contains(got, `C:\Users\Liu\go\bin`) {
		t.Fatalf("GOPATH 的 bin 必须保留，实际 %q", got)
	}
	if strings.Contains(strings.ToLower(got), `go1.20`) {
		t.Fatalf("旧版本条目应被清除，实际 %q", got)
	}
}

func TestFindManaged(t *testing.T) {
	in := `C:\Windows;` + testRoot + `\current\bin;C:\Users\Liu\go\bin`
	got := FindManaged(in, testRoot)
	if len(got) != 1 || !strings.EqualFold(got[0], testRoot+`\current\bin`) {
		t.Fatalf("应只找到 current\\bin，实际 %v", got)
	}
}

func TestPathEntriesDropsEmpty(t *testing.T) {
	got := PathEntries(`A;;B;`)
	if len(got) != 2 || got[0] != "A" || got[1] != "B" {
		t.Fatalf("空条目应被丢弃，实际 %v", got)
	}
}
