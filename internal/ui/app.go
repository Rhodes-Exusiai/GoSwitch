package ui

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"path/filepath"
	"strings"
	"sync"

	webview "github.com/jchv/go-webview2"

	"GoSwitch/internal/config"
	"GoSwitch/internal/envstore"
	"GoSwitch/internal/junction"
	"GoSwitch/internal/switcher"
	"GoSwitch/internal/version"
	"GoSwitch/internal/winapi"
)

// App 持有窗口、配置与运行时状态。
type App struct {
	dev  bool
	html string

	mu          sync.Mutex
	wv          webview.WebView
	busy        bool
	root        string
	cfg         config.Config
	wpCachePath string
	wpCacheMod  int64
	wpCacheImg  string
	thumbs      map[string]string
}

// New 构造应用。配置读取失败不阻断启动，界面会显示可修正的错误。
func New(dev bool, html string) (*App, error) {
	cfg, err := config.Load()
	if err != nil {
		log.Printf("加载配置：%v", err)
	}
	cfg = cfg.Normalize()
	if err := config.ValidateRoot(cfg.Root); err != nil {
		log.Printf("版本根目录不可用：%v", err)
	}
	return &App{dev: dev, html: html, root: cfg.Root, cfg: cfg}, nil
}

// Run 创建窗口并进入消息循环，直到窗口关闭。
//
// 启动顺序固定：New → Bind → SetHtml → Run。Bind 必须在 SetHtml 之前，
// 因为它靠 AddScriptToExecuteOnDocumentCreated 注入，只对之后创建的文档生效。
func (a *App) Run() error {
	dpi := winapi.SystemDPI()

	w := webview.NewWithOptions(webview.WebViewOptions{
		Debug:     a.dev,
		AutoFocus: true,
		WindowOptions: webview.WindowOptions{
			Title:  "GoSwitch — Go 多版本切换",
			Width:  uint(winapi.Scale(LogicalClientW, dpi)),
			Height: uint(winapi.Scale(LogicalClientW*9/16, dpi)),
			Center: true,
			// rsrc 把 app.ico 编进 exe 时的图标组 ID 是 1；不指定的话标题栏会用
			// 系统默认图标（IDI_APPLICATION），任务栏才显示 exe 图标。
			IconId: 1,
		},
	})
	if w == nil {
		return errors.New("创建窗口失败")
	}
	defer w.Destroy()

	a.mu.Lock()
	a.wv = w
	a.mu.Unlock()

	// 统一为精确 16:9 客户区（不可拉伸，适配壁纸比例，避免任意拉伸破坏排版对齐）。
	if cw, ch, err := winapi.SetFixedClientSize(uintptr(w.Window()), LogicalClientW); err != nil {
		log.Printf("设置 16:9 窗口尺寸失败：%v", err)
	} else {
		log.Printf("窗口客户区尺寸：%dx%d（比例 %.4f）", cw, ch, float64(cw)/float64(ch))
	}

	if err := w.Bind("goswitchCall", a.handleCall); err != nil {
		return fmt.Errorf("注册界面接口失败：%w", err)
	}

	a.startThumbnailWorker()
	w.SetHtml(a.html)
	w.Run()
	return nil
}

// ---------------------------------------------------------------- 协议

type request struct {
	Method string          `json:"method"`
	Params json.RawMessage `json:"params"`
}

type response struct {
	OK    bool   `json:"ok"`
	Error string `json:"error,omitempty"`
	Data  any    `json:"data,omitempty"`
}

func okJSON(v any) string {
	b, err := json.Marshal(response{OK: true, Data: v})
	if err != nil {
		return `{"ok":false,"error":"结果序列化失败"}`
	}
	return string(b)
}

func errJSON(msg string) string {
	b, _ := json.Marshal(response{OK: false, Error: msg})
	return string(b)
}

// handleCall 是前端唯一入口：入参出参都是 JSON 字符串，避免类型映射歧义。
//
// 这个函数运行在 UI 线程上，必须立刻返回；耗时工作一律丢给 goroutine，
// 进度与结果通过 emit 异步推回页面。
func (a *App) handleCall(reqJSON string) (out string, err error) {
	defer func() {
		if r := recover(); r != nil {
			log.Printf("界面调用 panic：%v", r)
			out = errJSON(fmt.Sprintf("内部错误：%v", r))
			err = nil
		}
	}()

	var req request
	if e := json.Unmarshal([]byte(reqJSON), &req); e != nil {
		return errJSON("请求格式错误"), nil
	}

	switch req.Method {
	case "state":
		return okJSON(a.snapshot()), nil

	case "switch":
		var p struct {
			ID string `json:"id"`
		}
		_ = json.Unmarshal(req.Params, &p)
		return a.startSwitch(p.ID), nil

	case "applyMachine":
		return a.startApplyMachine(), nil

	case "openFolder":
		var p struct {
			ID string `json:"id"`
		}
		_ = json.Unmarshal(req.Params, &p)
		return a.openFolder(p.ID), nil

	case "openCurrent":
		return a.openCurrent(), nil

	case "setRoot":
		var p struct {
			Root string `json:"root"`
		}
		_ = json.Unmarshal(req.Params, &p)
		return a.setRoot(p.Root), nil

	case "setWallpaper":
		return a.setWallpaper(req.Params), nil

	case "pickWallpaper":
		return a.pickWallpaper(), nil

	default:
		return errJSON("未知操作：" + req.Method), nil
	}
}

// ---------------------------------------------------------------- 状态快照

type itemPayload struct {
	ID      string `json:"id"`
	Version string `json:"version"`
	Arch    string `json:"arch"`
	Healthy bool   `json:"healthy"`
	State   string `json:"state"`
	Reason  string `json:"reason"`
	Path    string `json:"path"`
	Current bool   `json:"current"`
}

type statePayload struct {
	Root          string           `json:"root"`
	RootValid     bool             `json:"rootValid"`
	RootError     string           `json:"rootError"`
	Mode          string           `json:"mode"`
	ModeLabel     string           `json:"modeLabel"`
	Current       string           `json:"current"`
	CurrentSource string           `json:"currentSource"`
	Items         []itemPayload    `json:"items"`
	Elevated      bool             `json:"elevated"`
	WebView2      string           `json:"webview2"`
	Warnings      []string         `json:"warnings"`
	Wallpaper     wallpaperPayload `json:"wallpaper"`
}

const LogicalClientW = 1024 // 16:9 逻辑客户区宽（1024×576，可完整放进 1138×679 的逻辑工作区）

func (a *App) snapshot() statePayload {
	a.mu.Lock()
	root := a.root
	a.mu.Unlock()

	mode := switcher.DetectMode(root)
	out := statePayload{
		Root:      root,
		Mode:      string(mode),
		ModeLabel: mode.Display(),
		Elevated:  winapi.IsElevated(),
		WebView2:  winapi.WebView2Version(),
		Wallpaper: a.currentWallpaperPayload(),
	}

	if err := config.ValidateRoot(root); err != nil {
		out.RootError = err.Error()
		return out
	}
	out.RootValid = true

	items, err := version.Scan(root, nil)
	if err != nil {
		out.RootError = err.Error()
		return out
	}

	curID, source := switcher.CurrentID(root, items)
	out.Current = curID
	out.CurrentSource = source

	var curItem version.Item
	if curID != "" {
		if it, err := version.Resolve(items, curID); err == nil {
			curItem = it
		}
	}
	out.Warnings = switcher.ResidualWarnings(root, curItem)

	for _, it := range items {
		out.Items = append(out.Items, itemPayload{
			ID:      it.ID,
			Version: it.Label(),
			Arch:    it.Arch,
			Healthy: it.Healthy,
			State:   it.Status(),
			Reason:  it.Reason,
			Path:    it.Path,
			Current: curID != "" && strings.EqualFold(it.ID, curID),
		})
	}
	return out
}

// ---------------------------------------------------------------- 操作

func (a *App) startSwitch(id string) string {
	a.mu.Lock()
	if a.busy {
		a.mu.Unlock()
		return errJSON("正在执行上一个操作，请稍候")
	}
	root := a.root
	a.busy = true
	a.mu.Unlock()

	go func() {
		defer func() {
			a.mu.Lock()
			a.busy = false
			a.mu.Unlock()
		}()
		a.runSwitch(root, id)
	}()

	return okJSON(map[string]string{"target": id})
}

func (a *App) runSwitch(root, id string) {
	items, err := version.Scan(root, nil)
	if err != nil {
		a.finish("switch", false, err.Error())
		return
	}

	it, err := version.Resolve(items, id)
	if err != nil {
		a.finish("switch", false, err.Error())
		return
	}

	_, err = switcher.Switch(switcher.Options{
		Root:   root,
		Item:   it,
		Scopes: []envstore.Scope{envstore.ScopeUser},
		Report: func(s switcher.Step) {
			a.emit(map[string]any{"type": "step", "step": s})
		},
	})
	if err != nil {
		a.finish("switch", false, err.Error())
		return
	}

	a.finish("switch", true, "已切换到 "+it.ID+"，新开的终端与 IDE 才会生效")
}

func (a *App) startApplyMachine() string {
	a.mu.Lock()
	if a.busy {
		a.mu.Unlock()
		return errJSON("正在执行上一个操作，请稍候")
	}
	root := a.root
	a.busy = true
	a.mu.Unlock()

	go func() {
		defer func() {
			a.mu.Lock()
			a.busy = false
			a.mu.Unlock()
		}()
		a.runApplyMachine(root)
	}()

	return okJSON(map[string]string{"task": "applyMachine"})
}

func (a *App) runApplyMachine(root string) {
	items, err := version.Scan(root, nil)
	if err != nil {
		a.finish("applyMachine", false, err.Error())
		return
	}

	curID, _ := switcher.CurrentID(root, items)
	if curID == "" {
		a.finish("applyMachine", false, "还没有选定版本，请先切换到一个版本")
		return
	}
	it, err := version.Resolve(items, curID)
	if err != nil {
		a.finish("applyMachine", false, err.Error())
		return
	}

	mode := switcher.DetectMode(root)
	bin := switcher.ManagedBinFor(root, mode, it)

	if _, err := switcher.RequestElevation(root, it, bin); err != nil {
		if errors.Is(err, winapi.ErrElevationCancelled) {
			a.finish("applyMachine", false, "已取消管理员授权，系统级未做任何修改")
			return
		}
		a.finish("applyMachine", false, err.Error())
		return
	}

	a.finish("applyMachine", true, "系统级环境变量已更新为 "+it.ID)
}

func (a *App) openFolder(id string) string {
	a.mu.Lock()
	root := a.root
	a.mu.Unlock()

	items, err := version.Scan(root, nil)
	if err != nil {
		return errJSON(err.Error())
	}
	it, err := version.Resolve(items, id)
	if err != nil {
		return errJSON(err.Error())
	}
	if err := winapi.OpenFolder(it.Path); err != nil {
		return errJSON(err.Error())
	}
	return okJSON(nil)
}

func (a *App) openCurrent() string {
	a.mu.Lock()
	root := a.root
	a.mu.Unlock()

	target := junction.Target(filepath.Join(root, version.CurrentDirName))
	if target == "" {
		return errJSON("current 还没有指向任何版本，请先切换一次")
	}
	if err := winapi.OpenFolder(target); err != nil {
		return errJSON(err.Error())
	}
	return okJSON(nil)
}

func (a *App) setRoot(root string) string {
	root = strings.TrimSpace(root)
	if err := config.ValidateRoot(root); err != nil {
		return errJSON(err.Error())
	}

	// 保留壁纸等其它配置项，只改 Root。
	a.mu.Lock()
	c := a.cfg
	c.Root = root
	a.mu.Unlock()

	if err := config.Save(c); err != nil {
		return errJSON(err.Error())
	}

	a.mu.Lock()
	a.cfg = c
	a.root = root
	a.mu.Unlock()

	return okJSON(map[string]string{"root": root})
}

// ---------------------------------------------------------------- 事件推送

func (a *App) finish(task string, ok bool, msg string) {
	evt := map[string]any{"type": "done", "task": task, "ok": ok}
	if ok {
		evt["message"] = msg
	} else {
		evt["error"] = msg
	}
	a.emit(evt)
}

// emit 把事件送到页面。Eval 只能在 UI 线程执行，所以统一走 Dispatch。
func (a *App) emit(v any) {
	data, err := json.Marshal(v)
	if err != nil {
		return
	}

	a.mu.Lock()
	w := a.wv
	a.mu.Unlock()
	if w == nil {
		return
	}

	js := "window.__goswitchEvent && window.__goswitchEvent(" + string(data) + ")"
	w.Dispatch(func() {
		defer func() {
			if r := recover(); r != nil {
				log.Printf("推送事件失败：%v", r)
			}
		}()
		w.Eval(js)
	})
}
