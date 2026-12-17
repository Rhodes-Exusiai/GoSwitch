GoSwitch 内嵌的第三方组件及许可
================================

GoSwitch.exe 是单个可执行文件，下列组件已编译/嵌入其中，分发时请保留本目录的许可文本。

1. github.com/jchv/go-webview2  —  MIT License
   用途：WebView2 的纯 Go 绑定（界面宿主）
   许可文本：go-webview2-LICENSE.txt

2. github.com/jchv/go-winloader  —  ISC License
   用途：从内存加载内嵌的 WebView2Loader.dll
   许可文本：go-winloader-LICENSE.md

3. golang.org/x/sys  —  BSD-3-Clause
   用途：Windows API 封装（注册表、进程、令牌等）
   许可文本：golang-x-sys-LICENSE.txt

4. Microsoft Edge WebView2Loader.dll（内嵌于 go-webview2 模块）
   用途：加载系统 WebView2 运行时
   版权：Copyright (C) Microsoft Corporation
   许可文本：WebView2Loader-LICENSE.txt

另外，界面图标与前端资源（web/）为本项目原创，随项目一同分发。
