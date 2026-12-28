<p align="center"><img src="winres/deskpair.png" width="76" alt=""></p>
<h1 align="center">DeskPair</h1>
<p align="center">在 Windows、macOS 和 Linux 上接受朋友或 AI Agent 的远程终端协助。默认逐条确认，也能一次授权本次只读诊断。</p>
<p align="center"><a href="https://github.com/JinchengGao-Infty/DeskPair/releases/latest">下载最新版</a> · <a href="#for-agents">Agent 接入</a> · <a href="docs/relay.md">自建中继</a> · <a href="SECURITY.md">安全说明</a></p>

默认使用 **WireGuard 端到端加密**。先通过 DERP（加密中继服务）建立连接，再自动尝试 UDP 打洞。能直连时走 P2P，不能直连时继续走加密中继。两端都无需登录 Tailscale。

## 需要帮助的人

被协助的电脑只需下载对应的文件，无需安装开发环境或 SSH 服务。请使用普通用户账户。

| 系统 | 下载 | 打开方式 |
|---|---|---|
| Windows 10 22H2 / 11 x64 | [DeskPair.exe](https://github.com/JinchengGao-Infty/DeskPair/releases/latest/download/DeskPair.exe) | 双击运行，使用系统内置 Windows PowerShell 5.1 |
| macOS 13+，Apple 芯片与 Intel | [通用版 ZIP](https://github.com/JinchengGao-Infty/DeskPair/releases/latest/download/DeskPair-macOS-universal.zip) | 解压，打开 DeskPair.app |
| Linux x86_64 | [deskpair-linux-amd64](https://github.com/JinchengGao-Infty/DeskPair/releases/latest/download/deskpair-linux-amd64) | 在终端运行下方命令 |
| Linux aarch64 | [deskpair-linux-arm64](https://github.com/JinchengGao-Infty/DeskPair/releases/latest/download/deskpair-linux-arm64) | 将下方文件名中的 amd64 换成 arm64 |

```sh
chmod +x ./deskpair-linux-amd64
./deskpair-linux-amd64
```

1. 在 Windows 和 Mac 窗口点 **复制完整邀请**。在终端复制以 `tailcat ssh` 开头的整行。私发给信任的协助者。
2. 请对方先请求读取时间，Windows 用 `Get-Date`，Mac 和 Linux 用 `date`。通过已知渠道核对对方的 SSH 公钥指纹。
3. 读完命令和指纹，选择 **允许一次**、**拒绝** 或 **授权本次诊断**。只有下方列出的检查可以选择第三项。看不懂就先拒绝。
4. 点 **结束协助**、关闭窗口或在终端输入 `q` 结束。每次协助最多 30 分钟。重新启动会生成新的临时邀请。

Mac 也能在终端运行 `./DeskPair.app/Contents/MacOS/DeskPair --terminal`。终端模式需要同一个交互式终端显示并接收审批，不支持重定向输入输出。在共享机器上使用前，确认当前终端和滚动记录只有自己能看见。

Windows 版暂无 Authenticode 签名。Mac 版使用 ad hoc 本地签名，未经 Apple 公证。系统可能提示未知发布者或阻止打开。请从本项目 Releases 获取或自行构建，保留系统安全防护。

> **请只邀请信任的人。** 批准的命令能以你的权限读写文件、访问网络、运行程序。窗口或终端显示待执行命令和审批记录，命令输出返回协助端。邀请含临时密钥，禁止发布到公开聊天或 Issue。不要用来传密码、令牌或处理机密数据。

## 怎样减少重复确认

默认每条命令都要你确认。若要一次授权多项检查，请协助者用邀请里的原始命令发起请求。确认指纹后点 **授权本次诊断**，核对完整清单，再确认。授权同时允许本次请求。你能在窗口上看到授权状态和每次检查的记录。

| 你的选择 | Windows 和 Mac 窗口 | Mac 和 Linux 终端 |
|---|---|---|
| 只批准当前请求 | 允许一次 | `allow 1` |
| 允许同一位协助者在本次会话内重复执行清单内的检查 | 授权本次诊断 | `session 1` |
| 拒绝当前请求 | 拒绝 | `n` |
| 收回授权，保持连接 | 恢复逐条确认 | `revoke` |
| 断开并结束会话 | 结束协助或关窗 | `q` 或 Ctrl+C |

终端里的 `1` 代表当前请求编号，每次请按提示填写。授权只绑定当前邀请中已批准的 SSH 公钥。每次协助从启动时起最长 30 分钟，重新连接必须再次授权。Upterm 兼容模式只支持逐条确认。

### 可一次授权的只读检查

- **Windows** 可读取本地时间 `Get-Date`、时区 `[TimeZoneInfo]::Local.Id`、系统版本 `[Environment]::OSVersion.VersionString`、是否为 64 位系统 `[Environment]::Is64BitOperatingSystem`、逻辑处理器数 `[Environment]::ProcessorCount` 和 PowerShell 版本 `$PSVersionTable.PSVersion`。
- **Mac 和 Linux** 可读取时间 `date` 和 `date -u`、系统与架构 `uname -sm`、内核版本 `uname -r`、处理器架构 `uname -m`、运行时间与负载 `uptime`、根分区空间 `df -h /`。Mac 另有 `sw_vers -productVersion`。

仅完整匹配的命令可使用本次诊断授权。改动参数、附加管道、拼接第二条命令或执行其他操作，均须另外确认。授权不会让协助者得到交互式终端。

## 选择中继

| 选择方式 | 协助端依赖 | 数据路径 |
|---|---|---|
| DERP 中继留空（默认） | Tailcat + OpenSSH | 自动选公共节点，优先直连 |
| 填入自己的 DERP 域名，如 `derp.example.org:8443` | Tailcat + OpenSSH | 经指定节点建立连接，优先直连 |
| 在窗口选择 Upterm 兼容模式，或在 Mac / Linux 传入 `--upterm` | OpenSSH | Upterm 公共中继可以看到命令和结果 |

改设置后点 **应用并重连**，把新邀请发给对方。先前的地址和密钥随旧会话失效。新的会话不会继承已批准的协助者。切换加密传输路径时无需重新审批同一条命令，应用绝不自动切到兼容模式。

首次连接就要使用自建节点时，可按平台启动。终端模式更换节点前先退出旧会话。

```sh
# Windows PowerShell
./DeskPair.exe --relay derp.example.org:8443
# macOS，在解压目录打开新窗口
open -n ./DeskPair.app --args --relay derp.example.org:8443
# Linux
./deskpair-linux-amd64 --relay derp.example.org:8443
```

自建服务器必须运行 [DERP 服务](docs/relay.md)，不能直接填普通 SSH 或网站地址。窗口或终端显示最近活跃连接的路径，待机时显示等待连接。

<a id="for-agents"></a>
## 协助者和 AI Agent

**只有协助端需要安装 [Tailcat CLI](https://github.com/tailscale/tailcat/blob/v0.8.0/INSTALL.md)** 和 OpenSSH，并准备本地 SSH 密钥。本版使用 Tailcat v0.8.0。以下示例适用于 macOS / Linux，`tcEXAMPLE` 代表收到的完整临时地址。使用前核对邀请格式，不要把陌生人发来的任意文本当命令粘贴。

```sh
# 对方使用 Mac 或 Linux
tailcat ssh deskpair@tcEXAMPLE date
tailcat ssh -i ~/.ssh/id_ed25519 deskpair@tcEXAMPLE 'uname -sm'

# 对方使用 Windows
tailcat ssh deskpair@tcEXAMPLE Get-Date
tailcat ssh -i ~/.ssh/id_ed25519 deskpair@tcEXAMPLE 'Get-Command python -ErrorAction SilentlyContinue | Select-Object Name,Source'
```

通过私聊告诉对方你的 SSH 公钥指纹，供其核对。注意邀请内容可能出现在本地命令历史、进程参数和 Agent 记录中。不要使用公开的 DNS TXT 记录或公共日志分发地址。

兼容模式的邀请形如 `ssh -T -n SESSION@uptermd.upterm.dev Get-Date`。请核对 [Upterm 主机 CA](https://github.com/owenthereal/upterm/blob/v0.41.1/README.md)。在仓库目录可以用 `ssh -T -n -o StrictHostKeyChecking=yes -o UserKnownHostsFile=./known_hosts SESSION@uptermd.upterm.dev Get-Date`。兼容模式下被协助端使用 WSS 443，协助端使用 SSH 22。

- 首次批准后，本次协助只接受同一把 SSH 公钥。换人或换密钥需要重连。私钥留在协助端。
- 替换示例中的 `date` 或 `Get-Date` 即可提交下一条命令。Mac 和 Linux 的清单内检查直接运行固定路径的系统工具。其他请求每次启动独立的 `/bin/sh`（Mac 和 Linux）或 PowerShell（Windows），工作目录为被协助者的用户目录。前一条命令的变量和当前目录不会保留。
- 一次只提交一项可解释的操作，等待本地审批和退出码。最长 60 秒未批准则拒绝。审批超时或拒绝后，先和对方沟通。
- 只接受单行可显示文字，最长 480 个 UTF-16 代码单元。控制字符、组合标记等会被拒绝。不支持交互式 Shell、PTY、来自 SSH 的标准输入、SFTP 或端口转发。

可以把这段话连同邀请一起发给 Agent。

> 使用 DeskPair 帮我排查 Windows 上的 Python 环境。先核实邀请的中继地址和 SSH 密钥。先使用上述只读检查。每次先说明目的，再提交一条简短、可读的 PowerShell 命令。清单以外的命令要等电脑前的人批准。涉及安装、删除或改配置，先说明影响并征得同意。不要读取凭据。收到拒绝就暂停。

## 从源码构建

构建电脑需要 Go 1.27.4、Python 3.9+ 和 Git。首次构建需联网下载依赖。Windows 和 Linux 产物可以交叉编译。打包 Mac 通用应用请使用 macOS、Xcode 命令行工具和 librsvg 提供的 `rsvg-convert`。

```sh
python3 build.py windows
python3 build.py linux
python3 build.py macos
```

产物位于 `dist/`。构建脚本在临时目录导出锁定的 Go 依赖，应用 [Upterm 限制补丁](tools/attended.patch)，然后编译。未打补丁的 Upterm 缺少私有监听接口，直接 `go build` 会失败。更新依赖后用 `python3 tools/notices.py` 刷新第三方许可。

## 实现与许可

- [session.go](session.go) 管理限时会话、指纹绑定和[只读诊断授权](diagnostics.go)。界面分别使用 [Win32](ui_windows.go)、[AppKit](app_darwin.m) 和[交互式终端](console_unix.go)。
- [encrypted.go](encrypted.go) 使用 [Tailcat v0.8.0](https://github.com/tailscale/tailcat/tree/v0.8.0) 建立私有网络，复用 [Upterm v0.41.1](https://github.com/owenthereal/upterm/tree/v0.41.1) 的进程管理与审批机制。只有兼容模式会使用 Upterm 公共中继。
- DeskPair 原创代码、图标和文档采用 [MITNC-1.1 · MIT + No Capture](LICENSE)，属于源码公开许可（Source Available），不符合 OSI 的开源定义。具体授权范围与排除条款见[协议原文](https://github.com/the-shop/mitnc/blob/v1.1/LICENSE)。
- Upterm 原有代码、补丁中的上游内容与中继 CA 文件保留 Apache-2.0 许可。其他第三方组件保留各自许可，详见 [NOTICE](NOTICE) 与 [THIRD_PARTY.txt](THIRD_PARTY.txt)。
