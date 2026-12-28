package ui

import (
	"os"
	"strings"
	"testing"
)

func TestBuildPageInlinesAllAssets(t *testing.T) {
	html, err := BuildPage(os.DirFS("../.."), "web")
	if err != nil {
		t.Fatalf("BuildPage 失败：%v", err)
	}
	for _, marker := range []string{styleMarker, scriptMarker, iconMarker, mascotMarker, "{{", "}}"} {
		// style/script 替换后，检查特定占位符是否残留（忽略 CSS 普通花括号：CSS 用单个 {}，模板占位符是双大括号）
		if marker == "{{" || marker == "}}" {
			if strings.Contains(html, "{{") || strings.Contains(html, "}}") {
				t.Fatalf("页面仍残留模板占位符 %q", marker)
			}
			continue
		}
		if strings.Contains(html, marker) {
			t.Fatalf("页面仍残留标记 %q", marker)
		}
	}
	if strings.Count(html, "data:image/png;base64,") < 2 {
		t.Fatalf("图标与立绘应都以 PNG data URL 内嵌")
	}
}
