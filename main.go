// GoSwitch 是一个图形化的 Go 多版本切换器。
//
// 双击运行即可看到本机所有 Go 版本，点一下就能切换 current 联接、GOROOT 与 PATH。
// 详细用法见 README.md。
package main

import (
	"embed"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"runtime/debug"
	"strings"

	"GoSwitch/internal/config"
	"GoSwitch/internal/envstore"
	"GoSwitch/internal/switcher"
	"GoSwitch/internal/ui"
	"GoSwitch/internal/version"
	"GoSwitch/internal/winapi"
)

// webAssets 把界面资源编进 exe，发布版不依赖任何外部文件。
//
//go:embed web
var webAssets embed.FS

func main() {
	applyJob := flag.String("apply-machine", "", "内部参数：以管理员身份写入系统级环境变量")
	dev := flag.Bool("dev", false, "开发模式：从磁盘读取 web/ 资源并打开 DevTools")
	selfTest := flag.Bool("selftest", false, "自检：打印版本扫描与环境状态后退出（不打开窗口）")
	flag.Parse()

	// 提权子进程：不建窗口、不加载 WebView2，只写系统级变量后退出。
	if *applyJob != "" {
		os.Exit(switcher.RunElevatedJob(*applyJob))
	}

	if *selfTest {
		os.Exit(runSelfTest())
	}

	winapi.EnablePerMonitorDPI()

	if f := setupLogging(); f != nil {
		defer f.Close()
	}

	defer func() {
		if r := recover(); r != nil {
			log.Printf("未捕获的 panic：%v\n%s", r, debug.Stack())
			winapi.Fatal("GoSwitch 出错", fmt.Sprintf("程序遇到未处理的错误：\n%v", r))
		}
	}()

	if version := winapi.WebView2Version(); version == "" {
		winapi.Fatal("缺少 WebView2 运行时",
			"GoSwitch 需要 Microsoft Edge WebView2 运行时才能显示界面。\n\n"+
				"请安装后重新打开本程序：\n"+
				"https://developer.microsoft.com/microsoft-edge/webview2/")
		return
	}

	release, first := winapi.AcquireSingleInstance(`Local\GoSwitch.SingleInstance`)
	if !first {
		winapi.Fatal("GoSwitch 已在运行", "已有一个 GoSwitch 窗口正在运行，请切换到那个窗口。")
		return
	}
	defer release()

	page, err := loadPage(*dev)
	if err != nil {
		log.Printf("加载界面资源失败：%v", err)
		winapi.Fatal("界面资源加载失败", err.Error())
		return
	}

	app, err := ui.New(*dev, page)
	if err != nil {
		log.Printf("初始化失败：%v", err)
		winapi.Fatal("初始化失败", err.Error())
		return
	}

	if err := app.Run(); err != nil {
		log.Printf("运行失败：%v", err)
		winapi.Fatal("启动失败", err.Error())
	}
}

// loadPage 合成单页 HTML：开发模式优先读磁盘 web/，找不到时回退内嵌资源；发布模式读嵌入资源。
func loadPage(dev bool) (string, error) {
	if dev {
		cands := []string{"."}
		if exe, err := os.Executable(); err == nil {
			cands = append(cands, filepath.Join(filepath.Dir(exe), ".."))
		}
		for _, base := range cands {
			dir := filepath.Join(base, "web")
			if fi, err := os.Stat(filepath.Join(dir, "index.html")); err == nil && !fi.IsDir() {
				return ui.BuildPage(os.DirFS(base), "web")
			}
		}
	}
	return ui.BuildPage(webAssets, "web")
}

// runSelfTest 在命令行下打印真实扫描结果，用于排查"界面里看不到版本"之类的问题。
func runSelfTest() int {
	cfg, err := config.Load()
	if err != nil {
		fmt.Println("读取配置失败：", err)
	}
	root := cfg.Root

	fmt.Println("版本根目录：", root)
	if err := config.ValidateRoot(root); err != nil {
		fmt.Println("目录不可用：", err)
		return 1
	}

	items, err := version.Scan(root, nil)
	if err != nil {
		fmt.Println("扫描失败：", err)
		return 1
	}

	mode := switcher.DetectMode(root)
	current, source := switcher.CurrentID(root, items)

	var currentItem version.Item
	if current != "" {
		if it, err := version.Resolve(items, current); err == nil {
			currentItem = it
		}
	}
	if current == "" {
		current, source = "（未设置）", "-"
	}

	fmt.Println("部署模式：", mode.Display())
	fmt.Println("当前版本：", current, "  来源：", source)
	fmt.Printf("权限：%v    WebView2：%s\n", winapi.IsElevated(), winapi.WebView2Version())
	fmt.Println("版本列表：")
	for _, it := range items {
		mark := " "
		if strings.EqualFold(it.ID, current) {
			mark = "*"
		}
		fmt.Printf("  %s %-12s %-12s %-8s %s\n", mark, it.ID, it.Label(), it.Arch, it.Status())
	}

	if userPath, err := (envstore.Store{Scope: envstore.ScopeUser}).Path(); err == nil {
		fmt.Println("用户级 PATH 中的 Go 条目：", envstore.FindManaged(userPath.Data, root))
	}
	for _, w := range switcher.ResidualWarnings(root, currentItem) {
		fmt.Println("提示：", w)
	}
	return 0
}

// setupLogging 把日志同时写到标准错误与本地日志文件。
//
// 发布版是 windowsgui 程序，没有控制台，出问题时只能靠这个文件回溯。
func setupLogging() *os.File {
	log.SetFlags(log.LstdFlags | log.Lmicroseconds)

	dir, err := config.LogDir()
	if err != nil {
		return nil
	}

	path := filepath.Join(dir, "app.log")
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return nil
	}

	log.SetOutput(io.MultiWriter(os.Stderr, f))
	return f
}
