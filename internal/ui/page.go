package ui

import (
	"encoding/base64"
	"fmt"
	"io/fs"
	"path"
	"strings"
)

// BuildPage 把 index.html / style.css / app.js 合成一份自包含的单页 HTML。
//
// 为什么合成单文件：页面用 SetHtml（NavigateToString）加载，origin 是
// about:blank，不能用相对路径引用外部资源，也加载不到本地文件。
func BuildPage(fsys fs.FS, dir string) (string, error) {
	read := func(name string) (string, error) {
		data, err := fs.ReadFile(fsys, path.Join(dir, name))
		if err != nil {
			return "", fmt.Errorf("读取界面资源 %s 失败：%w", name, err)
		}
		return string(data), nil
	}

	html, err := read("index.html")
	if err != nil {
		return "", err
	}
	css, err := read("style.css")
	if err != nil {
		return "", err
	}
	js, err := read("app.js")
	if err != nil {
		return "", err
	}

	if !strings.Contains(html, styleMarker) {
		return "", fmt.Errorf("index.html 缺少样式占位符 %s", styleMarker)
	}
	if !strings.Contains(html, scriptMarker) {
		return "", fmt.Errorf("index.html 缺少脚本占位符 %s", scriptMarker)
	}
	if !strings.Contains(html, iconMarker) || !strings.Contains(html, mascotMarker) {
		return "", fmt.Errorf("index.html 缺少图片占位符 %s 或 %s", iconMarker, mascotMarker)
	}

	dataURL := func(rel string) (string, error) {
		data, err := fs.ReadFile(fsys, path.Join(dir, rel))
		if err != nil {
			return "", fmt.Errorf("读取内嵌素材 %s 失败：%w", rel, err)
		}
		return "data:image/png;base64," + base64.StdEncoding.EncodeToString(data), nil
	}
	iconData, err := dataURL("assets/icon.png")
	if err != nil {
		return "", err
	}
	mascotData, err := dataURL("assets/mascot.png")
	if err != nil {
		return "", err
	}

	html = strings.Replace(html, iconMarker, iconData, 1)
	html = strings.Replace(html, mascotMarker, mascotData, 1)
	html = strings.Replace(html, styleMarker, css, 1)
	html = strings.Replace(html, scriptMarker, js, 1)
	return html, nil
}

const (
	styleMarker  = "/*{{STYLE}}*/"
	scriptMarker = "/*{{SCRIPT}}*/"
	iconMarker   = "{{ICON_SRC}}"
	mascotMarker = "{{MASCOT_SRC}}"
)
