<p align="center"><img src="winres/deskpair.png" width="76" alt=""></p>
<h1 align="center">DeskPair</h1>
<p align="center">让朋友或 AI Agent 远程协助排查 Windows 问题。每条 PowerShell 命令都由电脑前的人批准。</p>
<p align="center"><a href="https://github.com/JinchengGao-Infty/DeskPair/releases/latest/download/DeskPair.exe"><strong>下载 DeskPair.exe · Windows x64</strong></a> · <a href="#for-agents">Agent 接入</a> · <a href="SECURITY.md">安全说明</a></p>

默认使用 **WireGuard 端到端加密**。先通过 DERP（加密中继服务）建立连接，再自动尝试 UDP 打洞。能直连时走 P2P，不能直连时继续走加密中继。两端都无需登录 Tailscale。

## 需要帮助的人

1. 从上面的链接下载，双击运行。用普通用户权限打开即可。无需安装 Python、Node、OpenSSH Server 或 Upterm，也不用配置路由器。
2. 等窗口显示「已就绪」，点 **复制完整邀请**，私下发给信任的协助者。每次启动都会得到一个新的随机地址。
3. 通过已知渠道核对协助者的 SSH 公钥指纹。第一次请求可以是 `Get-Date`，这只会读取电脑的时间。读完窗口里的命令，点 **允许一次** 或 **拒绝**。看不懂就先拒绝，让对方解释。
4. 处理完点 **结束协助** 或关闭窗口。会话最多 30 分钟，无需卸载。批准过的文件修改等操作不会自动撤销。

适用于 Windows 10 22H2 / 11 x64，依赖系统内置的 Windows PowerShell 5.1。首版在 Windows 11 x64 实机上验证。发布的 EXE 尚无 Authenticode 签名，Windows 可能提示未知发布者。只从项目 Releases 获取，或自行构建。不要关闭系统防护。

> **请只邀请信任的人。** 批准的命令能以你的权限读写文件、访问网络、运行程序。窗口显示待执行命令和审批记录，命令输出返回协助端。邀请含临时密钥，禁止发布到公开聊天或 Issue。不要用来传密码、令牌或处理机密数据。

## 选择中继

| 窗口设置 | 协助端依赖 | 数据路径 |
|---|---|---|
| DERP 中继留空（默认） | Tailcat + OpenSSH | 自动选公共节点，优先直连 |
| 填入自己的 DERP 域名，如 `derp.example.org:8443` | Tailcat + OpenSSH | 经指定节点建立连接，优先直连 |
| 勾选「使用 Upterm 兼容模式」 | OpenSSH | Upterm 公共中继可以看到命令和结果 |

改设置后点 **应用并重连**，把新邀请发给对方。先前的地址和密钥随旧会话失效。新的会话不会继承已批准的协助者。切换加密传输路径时无需重新审批同一条命令，应用绝不自动切到兼容模式。

要从启动起就只用自建节点，可从 PowerShell 运行 `./DeskPair.exe --relay derp.example.org:8443`，或把参数写入快捷方式。

自建服务器必须运行 [DERP 服务](docs/relay.md)，不能直接填普通 SSH 或网站地址。窗口显示最近活跃连接的路径，待机时显示等待连接。

<a id="for-agents"></a>
## 协助者和 AI Agent

**只有协助端需要安装 [Tailcat CLI](https://github.com/tailscale/tailcat/blob/v0.8.0/INSTALL.md)** 和 OpenSSH，并准备本地 SSH 密钥。本版使用 Tailcat v0.8.0。以下示例适用于 macOS / Linux，`tcEXAMPLE` 代表收到的完整临时地址。使用前核对邀请格式，不要把陌生人发来的任意文本当命令粘贴。

```sh
tailcat ssh deskpair@tcEXAMPLE Get-Date
tailcat ssh -i ~/.ssh/id_ed25519 deskpair@tcEXAMPLE 'Get-Command python -ErrorAction SilentlyContinue | Select-Object Name,Source'
```

通过私聊告诉对方你的 SSH 公钥指纹，供其核对。注意邀请内容可能出现在本地命令历史、进程参数和 Agent 记录中。不要使用公开的 DNS TXT 记录或公共日志分发地址。

兼容模式的邀请形如 `ssh -T -n SESSION@uptermd.upterm.dev Get-Date`。请核对 [Upterm 主机 CA](https://github.com/owenthereal/upterm/blob/v0.41.1/README.md)。在仓库目录可以用 `ssh -T -n -o StrictHostKeyChecking=yes -o UserKnownHostsFile=./known_hosts SESSION@uptermd.upterm.dev Get-Date`。兼容模式下被协助端使用 WSS 443，协助端使用 SSH 22。

- 首次批准后，本次协助只接受同一把 SSH 公钥。换人或换密钥需要重连。私钥留在协助端。
- 替换最后的 `Get-Date` 即可提交下一条命令。每次启动独立的 PowerShell，工作目录为被协助者的用户目录。前一条命令的变量和当前目录不会保留。
- 一次只提交一项可解释的操作，等待本地审批和退出码。最长 60 秒未批准则拒绝。审批超时或拒绝后，先和对方沟通。
- 只接受单行可显示文字，最长 480 个 UTF-16 代码单元。控制字符、组合标记等会被拒绝。不支持交互式 Shell、PTY、来自 SSH 的标准输入、SFTP 或端口转发。

可以把这段话连同邀请一起发给 Agent。

> 使用 DeskPair 帮我排查 Windows 上的 Python 环境。先核实邀请的中继地址和 SSH 密钥。每次先说明目的，再提交一条简短、可读的 PowerShell 命令，等待电脑前的人批准。先做只读检查。涉及安装、删除或改配置，先说明影响并征得同意。不要读取凭据。收到拒绝就暂停。

## 从源码构建

构建电脑需要 Go 1.27.4、Python 3.9+、Git，首次构建需要联网下载开源依赖。可在 macOS、Linux 或 Windows 上交叉编译，目标电脑只需生成的一个文件。

```sh
python3 build.py
```

产物为 `dist/DeskPair.exe`。构建脚本在临时目录生成 Windows 图标、清单和版本资源，导出锁定的 Go 依赖，应用 [Upterm 限制补丁](tools/attended.patch)，然后编译。未打补丁的 Upterm 缺少私有监听接口，直接 `go build` 会失败。更新依赖后用 `python3 tools/notices.py` 刷新第三方许可。

## 实现与许可

- [main_windows.go](main_windows.go) 管理中继连接、限时会话、指纹绑定和逐条审批。[ui_windows.go](ui_windows.go) 使用 Win32 原生控件。
- [encrypted_windows.go](encrypted_windows.go) 使用 [Tailcat v0.8.0](https://github.com/tailscale/tailcat/tree/v0.8.0) 建立私有网络，复用 [Upterm v0.41.1](https://github.com/owenthereal/upterm/tree/v0.41.1) 的进程管理与审批机制。只有兼容模式会使用 Upterm 公共中继。
- DeskPair 原创代码、图标和文档采用 [MITNC-1.1 · MIT + No Capture](LICENSE)，属于源码公开许可（Source Available），不符合 OSI 的开源定义。具体授权范围与排除条款见[协议原文](https://github.com/the-shop/mitnc/blob/v1.1/LICENSE)。
- Upterm 原有代码、补丁中的上游内容与中继 CA 文件保留 Apache-2.0 许可。其他第三方组件保留各自许可，详见 [NOTICE](NOTICE) 与 [THIRD_PARTY.txt](THIRD_PARTY.txt)。
