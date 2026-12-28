# 使用自己的 DERP 服务器

DeskPair 的加密模式兼容标准 [Tailscale DERP](https://github.com/tailscale/tailscale/tree/main/cmd/derper)。中继负责介绍两端和转发加密数据。SSH、命令执行 和本地审批都留在用户设备上。

## 已经有中继

1. 确认两端都能连接节点，且证书由本机信任的 CA 签发，域名与证书匹配。例如 `curl -fsS https://derp.example.org:8443/derp/probe` 应返回 HTTP 200。
2. 在图形界面的「DERP 中继」填入 `derp.example.org:8443`。默认 TCP 443 可省略。只填 DNS 域名和可选端口，不能包含协议、路径或用户信息。
3. 点「应用并重连」。终端用户启动时加 `--relay derp.example.org:8443`。将新的完整邀请私下发给协助端。节点信息随邀请传递。旧邀请不会迁移。
4. 协助端用邀请中的 `tailcat ssh` 请求 `Get-Date`（Windows）或 `date`（Mac、Linux）。被协助者核对指纹并批准。观察窗口或终端上的「DERP 中继」或「P2P 直连」。HTTP 探测成功只能说明入口可访问，实际命令返回才能确认两端可用。

自动选择使用 Tailcat 公共节点。手动选择只影响应用设置后的新会话。普通双击重启会恢复自动选择。若要让首次连接就走自建节点，在快捷方式的目标路径后面追加 ` --relay derp.example.org:8443`。中继无法访问时会显示错误，不会自动回落到公共节点。

## 部署新节点

准备独立公网域名、有效 TLS 证书和受限访问策略。参考[官方部署说明](https://github.com/tailscale/tailscale/blob/main/cmd/derper/README.md)，让 derper 自己接收 TLS 连接。普通 HTTP 反向代理可能无法处理 DERP 协议升级。

下面是以已配置证书的 Linux 主机为例的最小启动方式。先在防火墙只允许两端可信出口访问 TCP 8443 和 UDP 3478，再以专用非特权用户运行。未配置准入的 derper 可能被他人用作公共中继。

```sh
derper -a :8443 -hostname derp.example.org \
  -certmode manual -certdir /etc/deskpair/certs -http-port -1 \
  -c /var/lib/deskpair/derper.json -stun-port 3478 -home blank
```

证书目录中需要 `derp.example.org.crt`（完整证书链）和 `derp.example.org.key`，密钥仅供服务用户读取。状态目录须可写。更新证书后重启服务。不要把证书私钥、服务端配置或真实会话邀请放进项目仓库。

- TCP 提供初始连接和加密转发，UDP 3478 用于 STUN 地址探测，帮助选择直连路径。网络阻止直连时只要 DERP 可达仍可通信。
- IP 白名单适合固定的网络出口。跨网络或换 IP 后要同步检查双方的准入配置。如果中继启用了 Tailscale 账号验证，独立 Tailcat 客户端通常无法通过该检查。请为其配置独立的访问策略。
- 想核实中继路径时，可在协助端单次使用 `TS_DEBUG_NEVER_DIRECT_UDP=true TS_DEBUG_ALWAYS_USE_DERP=true tailcat ssh deskpair@tcEXAMPLE Get-Date`。这是 v0.8.0 所用的调试选项，正常使用无需设置。
