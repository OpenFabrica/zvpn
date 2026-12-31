# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

目录结构、基本命令、代码风格和安全要求在 AGENTS.md：

@AGENTS.md

发版时先读 docs/release.md。

## 命令补充

- 如果 `go` 不在 PATH 里，在 `~/.go/*/bin` 中查找。Go 会自动选择 `go.mod` 要求的工具链。
- 运行根目录的单个测试：`go test -race -count=1 -run '^TestConnectedWindow$' .`
- 启动本机模拟网关：`ZVPN_MANUAL_GATEWAY=1 go test -v -count=1 -timeout 30m -run '^TestManualGateway$' ./internal/tunnel`。它输出证书指纹，监听 `127.0.0.1:18543`。用户名是 `demo`，密码是 `sample-only`，验证码是 `123456`。加上 `ZVPN_TEST_LEGACY=1` 可测试旧版协议。
- `make app` 会覆盖 `build/`。用户可能正在用其中的 ZVPN 连着 VPN。覆盖或退出它之前，先问用户。需要验证打包时，在项目副本里运行。

## 架构

### 连接流程

`main.go` 的 `connect()` 在 goroutine 中调用 `tunnel.Run`。`Run` 依次执行：

1. `third_party/univpn/vpn` 登录网关，得到虚拟 IP 和网关下发的网段。
2. `network.Choose` 计算分流网段。它只接受 RFC 1918 网段，并跳过会抢占本机直连网络或网关地址的网段。
3. `serve` 选择一种数据通道。两种通道都实现 `packets` 接口：
   - **系统分流**：`network.Open` 创建 utun 设备（macOS）或 Wintun 网卡（Windows）。
   - **本地代理**：`netstack`（gVisor 用户态网络栈）加 `proxy`（HTTP 和 SOCKS5）。不需要管理员权限。

`Run` 通过 `notify(Status)` 报告进度。验证码通过 `Status.OTP` 通道传回。取消 context 就是断开连接，`Run` 在关闭通道后才返回。

### UI 和线程

- 所有界面状态都在 `application` 结构体里，只在主线程修改。goroutine 必须通过 `a.win.Update` 修改状态。
- 视图是 `func (a *application) xxx(c *ui.Context, p colors)`，每帧重新构建。颜色和主题只在 `view.go` 的 `style()` 中定义。
- `trafficSession` 只属于一次连接。`sampleTraffic` 每秒读取一次 `tunnel.Stats`。断开后 `a.session` 为 `nil`，所以只有状态为 `Connected` 时才能读取它。
- 「已连接」画面有两种布局：`route_map_view.go`（通路图）和 `connection_list_view.go`（清单）。选择保存在 `preferences.ConnectedLayout`。
- 退出时，`disconnectBeforeQuit` 在主线程等待隧道关闭，最多 10 秒。不要改成在 `OnBeforeQuit` 中调用 `PreventDefault`，否则 MyGo 会丢掉升级后的重启标记。

### 管理员辅助程序

在 macOS 上，`cmd/zvpn-net` 以 root 身份运行一次：检查调用方的 pid 和 uid，重新检查网段冲突，创建 utun 和路由，再通过 Unix socket 把文件描述符交给主程序。主程序关闭描述符后，系统会移除接口和路由。

- `make app` 临时生成 `internal/network/helper_generated_darwin.go`，把辅助程序嵌入主程序，结束后删除。直接 `go run .` 时没有辅助程序，`network.HasHelper()` 返回 `false`，只能用本地代理。
- 不要把辅助程序作为单独的 Mach-O 文件放进 `mygo.json` 的 `resources`。MyGo 会对它重新签名。
- root 脚本先把辅助程序复制到自己的目录，核对 SHA-256，再运行它。修改 `authorize` 时要保留这个顺序。

在 Windows 上，普通权限的进程不能接管网卡，所以辅助程序在整个连接期间运行：

- 主程序用 UAC 启动 `zvpn-net.exe`，双方通过命名管道的进程号互相核对。管道用 `WriteFrame` 和 `ReadFrame` 传送设置和数据包。
- 管道关闭时，辅助程序删除网卡并退出。主程序崩溃时也走这条路径，不要让辅助程序脱离管道继续运行。
- `zvpn-net.exe` 和 `wintun.dll` 由 `make windows-helper` 生成到 `resources/windows-amd64/`，不提交。
- `ZVPN_TEST_SYSTEM_TUNNEL=1` 打开真实网卡测试。`.github/workflows/windows.yml` 在安装目录里运行它。

### 凭据和配置

- `Request.Key()` 由网关、用户名、认证域、TLS 名称、指纹和兼容模式算出，用作钥匙串条目名。增加影响登录身份的字段时，要把它加入 `Key()`，避免把旧密码发给新的身份。
- 密码和验证码不能写入 `preferences`，它会保存为 `settings.json`。
- `internal/profile` 编辑 INI 时只替换改动的值，保留注释、未知字段、BOM、换行符和原编码（UTF-8 或 GB18030）。保存前先备份，并检查文件是否被其他程序改过。

### 签名和升级

- 必须使用固定的 Developer ID 签名。临时签名每次构建都不同，钥匙串会反复要求授权。
- 自动升级使用 MyGo 的 updater 插件，更新源和公钥在 `mygo.json` 的 `updates` 中。更换公钥后，已安装的版本无法再升级。
