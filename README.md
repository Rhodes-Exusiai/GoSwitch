# GoSwitch

图形化的 Go 多版本切换器（Windows）。双击打开就能看到本机所有 Go 版本，点一下就切换
`current` 联接与 `Path`（不设置 `GOROOT` 环境变量），不用再记命令行参数。

- 纯 Go + WebView2，**不依赖 cgo**，没有 gcc 也能构建和调试
- 二次元图标 + Q 版看板娘立绘内嵌在单文件 exe 中
- 壁纸库功能：`wallpaper/` 预设缩略图切换、自选本机图片、纯色背景，支持「雾化」「虚化」比例实时调节
- 固定 16:9 界面（逻辑客户区 `1024×576`），玻璃拟态卡片 + 网格对齐排版
- 日常切换只写用户级环境变量，不需要管理员；系统级单独一键提权

---

## 在 GoLand 里运行

### 1. 打开项目

`File → Open` 选择 `E:\Project\GoSwitch`。模块已经初始化好（`module GoSwitch` / `go 1.27`），
打开后等索引跑完即可。

### 2. 确认 GOROOT

`Settings → Go → GOROOT` 必须是：

```
D:\Develop\Work Files\Go Files\Go\go1.27.4
```

**这里有个坑**：你的 Go SDK 候选列表里还留着两条已经失效的路径 ——
`D:\Develop\Program Files\Go`（空目录）和 `D:\Develop\Program Files\Go1.20`（已被删除）。
若不小心选中它们，索引会报 `Cannot find Go SDK`。

### 3. 直接运行

`main.go` 在模块根目录，编辑器左侧会直接出现绿色三角，点它就能跑。
首次运行会自动下载依赖（`GOPROXY` 已在 IDE 里配成 `goproxy.cn`）。

### 4. 预设的运行配置

`.run/` 下有两个配置，重开项目后出现在右上角下拉框：

| 名称 | 用途 |
|---|---|
| `GoSwitch (dev)` | 带 `--dev`：从磁盘读取 `web/`、打开 DevTools，改完界面刷新即见 |
| `GoSwitch (selftest)` | 带 `--selftest`：不开窗口，只打印一次真实扫描结果 |

### 5. 跑测试

`internal/` 下全是标准 `*_test.go`，行号旁绿箭头即可单跑或整包跑。
测试**不需要管理员权限**，也不会碰真实注册表（`envstore` 的纯计算部分单独可测，
`junction` 用 `t.TempDir()`）。整体：

```
go test ./...
```

---

## 调试提示

| 现象 | 说明 |
|---|---|
| 断点下在 `main` 之后就不动了 | 主线程进了 WebView2 的消息循环。业务逻辑都在 goroutine 里，**断点请下在 `internal/switcher`、`internal/envstore`、`internal/version`** |
| 调试器里出现多个 `msedgewebview2.exe` | WebView2 的正常子进程，调试器只挂本进程，忽略即可 |
| 想看日志 | `%LOCALAPPDATA%\GoSwitch\logs\app.log`，无论有没有控制台都会写 |
| 改了 `web/` 没生效 | 用 `--dev` 配置运行；非 dev 模式页面是编译进 exe 的，必须重新构建 |
| 想开 DevTools | 只认 `--dev`，等价于 WebView2 的调试模式 |

---

## 命令行参数

```
GoSwitch.exe                # 正常启动
GoSwitch.exe --dev          # 开发模式：磁盘资源 + DevTools
GoSwitch.exe --selftest     # 自检：打印版本列表与环境状态后退出
GoSwitch.exe --apply-machine <job.json>   # 内部使用，由程序自己以管理员身份调用
```

---

## 构建发布版

```powershell
powershell -ExecutionPolicy Bypass -File .\build.ps1
```

产物：`dist\GoSwitch.exe`（约 4 MB，单文件，无外部依赖）。
脚本里显式关闭 cgo，并用 `-H=windowsgui` 去掉控制台窗口。

---

## 目录结构

```
GoSwitch/
├─ main.go              入口：参数、日志、DPI、单实例、WebView2 预检、提权分支
├─ web/                 界面（index.html / style.css / app.js）与内嵌素材 assets/（icon.png、mascot.png）
├─ wallpaper/           预设壁纸库（png/jpg/bmp，由用户放置）
├─ internal/
│  ├─ version/          版本扫描、PE 架构识别、版本号解析与排序
│  ├─ envstore/         Path 改写算法、注册表读写（保留 REG_EXPAND_SZ）
│  ├─ junction/         目录联接的建/删/读/判型
│  ├─ switcher/         切换编排、当前版本判定、系统级残留检查
│  ├─ elevate/          提权任务文件与结果回传
│  ├─ config/           配置持久化（%LOCALAPPDATA%\GoSwitch\config.json，含壁纸偏好）
│  ├─ wallpaper/        壁纸目录解析、预设枚举、降采样编码与缩略图生成
│  ├─ winapi/           Win32 薄封装（含原生选图对话框、精确 16:9 窗口尺寸）
│  └─ ui/               WebView2 组装、壁纸接口、缩略图后台任务与前后端协议
├─ tools/assetprep/     图标与绿幕立绘加工工具（生成多尺寸 ICO、圆角 PNG、透明立绘）
├─ tools/mkicon/        早期纯几何图标工具（已被 assetprep 取代，保留备查）
├─ assets/              anime-icon.png（原图）、app.ico、icon.png
├─ rsrc.syso            编进 exe 的图标资源（由 rsrc 生成，随仓库提交）
├─ .run/                GoLand 运行配置
├─ .workbuddy/          规划与说明文档
├─ .temp/               临时产物（构建中间文件、提权任务）
└─ dist/                发布产物
```

---

## 二次元图标、立绘与壁纸

### 素材加工与图标嵌入

图标是二次元头像（`assets/anime-icon.png`），立绘是 Q 版猫耳看板娘（绿幕原图 `assets/mascot-green.png`
经 `tools/assetprep` 抠图去绿边、裁边缩放到高 480px 得到 `web/assets/mascot.png`）。

修改原图或参数后重新生成并编进 exe：

```powershell
go run ./tools/assetprep
& "$env:GOPATH\bin\rsrc.exe" -ico assets/app.ico -o rsrc.syso -arch amd64
powershell -ExecutionPolicy Bypass -File .\build.ps1
```

- `rsrc.syso` 必须随仓库提交——`go build` 会自动把它链进 exe，否则任务栏/文件图标会丢。
- 图标组 ID 是 1，对应 `internal/ui/app.go` 的 `WindowOptions.IconId`（窗口标题栏图标）。
- 页眉图标与立绘通过 `ui.BuildPage` 转成 `data:image/png;base64,...` 内联进 HTML（`SetHtml` 的
  `about:blank` origin 不支持相对路径资源）。

### 壁纸功能

- **预设壁纸库不随仓库分发**：`wallpaper/` 已在 `.gitignore` 中忽略（用户本地自备图片，代码库与 Release 均不包含）。
  自行在本地建 `wallpaper/` 放入图片即可获得预设列表；不放也能正常使用「自选图片」或「纯色背景」。
- **预设库目录解析顺序**：`<exe目录>\wallpaper` → `<当前工作目录>\wallpaper` → `<exe父目录>\wallpaper`。
  因此在项目根目录用 GoLand 运行时会自动找到项目里的 `wallpaper/`；直接运行 `dist\GoSwitch.exe`
  也会找到上一级的 `wallpaper/`。拷到别的电脑时，把 `wallpaper` 文件夹放在 exe 旁边即可。
- **切换方式**：右侧面板支持 `‹`/`›` 循环切换、缩略图直接点击、「自选图片…」（原生文件对话框选择
  PNG/JPG/JPEG/BMP，支持任意本机目录）以及「纯色背景」。
- **雾化与虚化**：0–100% 滑块实时预览（拖动时纯前端 CSS 渲染，不经过 Go）：
  - 雾化：与参考实现一致的冷白 `(248,250,253)` 按百分比混合（`rgba(248,250,253,f)` 覆盖层）；
  - 虚化：`0–100%` 映射模糊半径 `0–28px`（壁纸层外扩 40px，消除模糊边缘黑晕）。
- **持久化**：写入 `%LOCALAPPDATA%\GoSwitch\config.json`（`wallpaperMode`、`wallpaperPath`、
  `wallpaperFog`、`wallpaperBlur`），重启自动恢复；修改版本根目录不会影响壁纸设置。

### 16:9 窗口与对齐

客户区固定为精确 16:9（逻辑 `1024×576`，`winapi.FixedClientPixels` 按窗口 DPI 计算物理像素，
保证物理像素与 CSS 视口都是精确 16:9 整数），去掉拉伸边框与最大化按钮，自动在显示器工作区内居中。
前端采用固定网格轨道 + 定宽等高按钮 + inline-flex 几何居中，列头与每行列起点逐像素对齐。

---

## 几个实现上的取舍

**为什么用目录联接而不是符号链接**：创建符号链接需要管理员权限或开发者模式，普通用户必然
失败；目录联接（junction）不需要任何特权。

**为什么删联接只用 `RemoveDirectoryW`**：联接是重解析点目录，任何递归删除都会穿透到目标
目录，把真实的 Go 安装文件删掉。`internal/junction` 因此拒绝删除任何非联接路径，并有专门
的回归测试盯着这条。

**为什么实测版本号时要隔离环境**：`go.exe version` 的结果会被工作目录的 `go.mod` 影响 ——
在声明了 `go 1.27` 的目录里执行 `go1.22.12\bin\go.exe version`，`GOTOOLCHAIN=auto` 会让它
下载并切换到 1.27，输出变成 `go1.27.0`，旧版本就被误判成"无法运行"。所以探针固定在工作
目录为系统临时目录、`GOTOOLCHAIN=local`、清掉 `GOROOT`/`GOWORK`/`GOFLAGS` 的环境里跑。

**为什么先改联接再写环境变量**：Link 模式下 `Path` 恒为 `<root>\current\bin`，联接一致的
瞬间就全量生效；反过来先写注册表，一旦建链失败就会留下"PATH 指向不存在版本"的坏状态。

**为什么不设置 `GOROOT` 环境变量**：`GOROOT` 是"当前版本"的属性，一旦写进环境变量就被
钉死在那个版本上。已打开的终端/IDE 拿的是启动时的快照，切换版本后 `Path` 走 `current`
联接已经指向新版本，`GOROOT` 却还是旧的，于是错位：

```
compile: version "go1.20" does not match go tool version "go1.26.11"
```

所以切换时会**清掉**用户级和系统级的 `GOROOT`（而不是写入）。清掉之后 `go` 从可执行文件
路径推断，推断结果是 `<root>\current`——它本身是个联接，天然跟随切换。好处是连已打开的
终端也能立刻用上新版本，不用重启。`go env GOROOT` 会显示 `...\Go\current`，这是正常的。

**残留提示的判定口径**：只有当系统级里的 Go 条目**不是**当前期望的那一条，或者
用户级/系统级的 `GOROOT` 仍然存在时才提示。系统级里那条正确的 `current\bin` 不算残留——
否则「应用到系统级」成功后提示会永远消不掉。

**为什么切换后已经打开的终端可能还报错**：环境变量是进程启动时的快照。`GOROOT` 现在会被
清掉，但**清掉之前就已经打开的**终端/VS Code 进程里仍留着旧值。完全退出并重开一次即可。

---

## 已知限制

- 只支持 Windows（WebView2 + 重解析点）。
- 不提供版本下载功能，新版本请自己解压到版本根目录。
- 跨屏拖动窗口时不做 DPI 重排（WebView2 宿主未处理 `WM_DPICHANGED`）。
- 切换后需要重开终端与 IDE 才能读到新环境变量，这是 Windows 的机制，程序无法代劳。
