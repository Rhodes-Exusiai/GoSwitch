package winapi

// dpiAwarenessContextPerMonitorAwareV2 即 DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE_V2 (-4)。
const dpiAwarenessContextPerMonitorAwareV2 = ^uintptr(3)

// EnablePerMonitorDPI 声明进程为 Per-Monitor V2 DPI 感知。
//
// 用运行时调用而不是清单文件，是为了不引入 rsrc 之类的资源编译工具链，
// 保证"只装 Go 就能构建"。旧系统缺少该 API 时静默跳过。
func EnablePerMonitorDPI() bool {
	if err := procSetProcessDpiAwarenessContext.Find(); err != nil {
		return false
	}
	ok, _, _ := procSetProcessDpiAwarenessContext.Call(dpiAwarenessContextPerMonitorAwareV2)
	return ok != 0
}

// SystemDPI 返回系统 DPI，取不到时按 96 处理。
func SystemDPI() int {
	if err := procGetDpiForSystem.Find(); err != nil {
		return 96
	}
	v, _, _ := procGetDpiForSystem.Call()
	if v == 0 {
		return 96
	}
	return int(v)
}

// Scale 按 DPI 缩放尺寸，用于窗口初始大小。
func Scale(v int, dpi int) int {
	if dpi <= 0 {
		dpi = 96
	}
	return v * dpi / 96
}
