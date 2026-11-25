# 依赖 API 核对记录

核对时间：2026-11-25
依赖版本：`github.com/jchv/go-webview2 v0.0.0-20260205173254-56598839c808`

## 构造函数

```go
func New(debug bool) WebView
func NewWindow(debug bool, window unsafe.Pointer) WebView
func NewWithOptions(options WebViewOptions) WebView

type WebViewOptions struct {
    Window        unsafe.Pointer
    Debug         bool
    DataPath      string
    AutoFocus     bool
    WindowOptions WindowOptions
}

type WindowOptions struct {
    Title  string
    Width  uint      // 注意是 uint，不是 int
    Height uint
    IconId uint
    Center bool
}
```

本项目用 `NewWithOptions`，以便一次设定标题、尺寸（含 DPI 缩放）与居中。

## Bind 的真实语义（读 webview.go:450-482 与 139-215 确认）

- `Bind(name string, f interface{}) error`，`f` 的参数个数必须与 JS 传入的实参个数**完全相等**（非变参时）。
- 每个参数由 `json.Unmarshal(d.Params[i], arg)` 逐个解码。
- 返回值：单返回值或 `(value, error)`；结果 `json.Marshal` 后 `resolve` 给 JS Promise；`error` 非空则 `reject`。
- JS 侧调用形式：`window[name](arg1, arg2)`，内部包成 `{id, method, params}` 走 `window.external.invoke`。

因此本项目统一采用**单参数、单字符串**协议，避免类型映射歧义：

```go
func call(reqJSON string) (string, error)   // 入参出参都是 JSON 字符串
w.Bind("goswitchCall", call)
```

## 线程模型（决定 UI 不能阻塞）

- `msgcb` → `callbinding` 在 WebView2 消息回调中**同步执行**，即运行在 UI 线程上。
- 绑定函数里做耗时操作会冻结窗口。本项目约定：绑定函数只做解码与校验，立刻返回 `{taskId}`，实际工作放到 goroutine，进度用 `Dispatch(func(){ Eval(...) })` 推回。
- `Eval` 必须在 UI 线程调用，跨 goroutine 调用前必须包一层 `Dispatch`。
- `SetHtml` 走 `NavigateToString`，页面 origin 是 `about:blank`（opaque origin）：不能用 `localStorage`、不能用 ES module、不能引用相对路径资源，故 CSS/JS 全部内联。

## 版本约束

`golang.org/x/sys v0.50.0` 要求 go >= 1.25；本项目 `go.mod` 为 `go 1.27`，SDK 为 go1.27.4，满足要求，不会触发 toolchain 自动下载。
