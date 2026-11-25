package winapi

import "golang.org/x/sys/windows/registry"

// webView2ClientGUID 是 Edge WebView2 Runtime 在 EdgeUpdate 下的固定客户端 ID。
const webView2ClientGUID = `{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}`

// WebView2Version 返回已安装的 WebView2 运行时版本，未安装时返回空串。
//
// 三条路径都要查：64 位运行时在 WOW6432Node 下，也有机器装在 64 位视图或
// 当前用户下。缺了它窗口一行代码都跑不起来，所以启动前必须先探测。
func WebView2Version() string {
	candidates := []struct {
		root registry.Key
		path string
	}{
		{registry.LOCAL_MACHINE, `SOFTWARE\WOW6432Node\Microsoft\EdgeUpdate\Clients\` + webView2ClientGUID},
		{registry.LOCAL_MACHINE, `SOFTWARE\Microsoft\EdgeUpdate\Clients\` + webView2ClientGUID},
		{registry.CURRENT_USER, `Software\Microsoft\EdgeUpdate\Clients\` + webView2ClientGUID},
	}

	for _, c := range candidates {
		k, err := registry.OpenKey(c.root, c.path, registry.QUERY_VALUE)
		if err != nil {
			continue
		}
		version, _, err := k.GetStringValue("pv")
		k.Close()
		if err == nil && version != "" {
			return version
		}
	}
	return ""
}

// HasWebView2 表示运行时是否可用。
func HasWebView2() bool {
	return WebView2Version() != ""
}
