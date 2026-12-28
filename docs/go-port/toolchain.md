# Go 离线工具链（2026-12-23 落地）

## 结论

Go 官方发布的就是**免安装便携压缩包** `go<版本>.windows-amd64.zip`：解压即用，自带完整标准库，没有 Node 那种需要单独下载的离线 npm 包。用标准库（`image/png`、`syscall` 直调 Win32 DLL）写的程序，只需这个 zip，**不需要网络、不需要 gcc、不需要任何第三方模块**，`GOPROXY=off` 即可编译。因此本机装的工具链本身就是 Gemini 说的“离线环境包”。

## 本机实际下载情况

| 项 | 值 |
|---|---|
| 版本 | go1.27.5 windows/amd64（镜像上最新稳定版） |
| 来源 | `https://mirrors.aliyun.com/golang/go1.27.5.windows-amd64.zip`（阿里云镜像，直连 8 分钟下载完） |
| 保存 | `D:\software\go-toolchain\go1.27.5.windows-amd64.zip`（79,174,232 字节） |
| SHA256 | `D32FAC0B088B92C35DF5C230FD5E8A71F3B68C5196C5C53DD349CBCB989E1847` |
| 解压 | `D:\software\go-toolchain\go\`（`go version` 输出 `go version go1.27.5 windows/amd64`） |
| 缓存 | `D:\software\go-toolchain\gocache`、`gopath` |

直连失败记录：`go.dev` 连接超时、`golang.google.cn` DNS 超时、`proxy.golang.org` 连接超时、`goproxy.cn` 证书吊销检查失败（离线环境）、`mirrors.ustc.edu.cn` 同样卡在吊销检查。**阿里云镜像直连可用**，所以没有动用小服务器中转（SSH 跳板这条备选留着，将来镜像也不通时再走 `root@8.137.119.61`）。

## 使用

```powershell
. .\tools\go-env.ps1      # 设置 GOROOT/GOPATH/GOCACHE/GOTOOLCHAIN=local/GOPROXY=off/CGO_ENABLED=0
go version
```

- `GOTOOLCHAIN=local`：禁止 Go 因 `go.mod` 版本更高而联网拉工具链。
- `GOPROXY=off`：禁止任何模块下载；依赖只允许标准库。
- `CGO_ENABLED=0`：不需要 gcc/MinGW，纯 Go 静态链接（Win32 调用走 `syscall.NewLazyDLL`）。
- 换机器使用时把 zip 解压到任意目录，设置 `WHALE_GO_ROOT` 即可。

## 为什么不用 Wails/Fyne 等框架

它们都依赖 cgo 或大堆第三方模块，离线构建麻烦且体积/内存回升。桌宠窗口只有约 260×189 逻辑像素（DPR 自适应），用 `image/png` 解码 + 纯 Go 软件合成 + `UpdateLayeredWindow` 即可，逐像素 alpha 与 WPF 一致。
