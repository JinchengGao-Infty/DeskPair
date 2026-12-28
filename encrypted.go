package main

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/owenthereal/upterm/host"
	"github.com/tailscale/tailcat"
	"tailscale.com/tailcfg"
	"tailscale.com/types/logger"
	"tailscale.com/util/dnsname"
)

// A single explicit region keeps both peers off the public discovery map.
// Tailcat embeds the hostname, custom port and the ephemeral keys in the invite.
func privateRegion(ctx context.Context, endpoint string) (*tailcfg.DERPRegion, error) {
	name, portText, hasPort := strings.Cut(strings.ToLower(endpoint), ":")
	if !strings.Contains(name, ".") || dnsname.ValidHostname(name) != nil || net.ParseIP(name) != nil {
		return nil, errors.New("请填写 DERP 域名，可附端口，不含协议或路径")
	}
	port := 443
	if hasPort {
		n, err := strconv.ParseUint(portText, 10, 16)
		if err != nil || n == 0 {
			return nil, errors.New("中继端口应为 1 至 65535")
		}
		port = int(n)
	}
	// Server.Listen can succeed before the first DERP handshake. Surface
	// common TLS, DNS and firewall mistakes before offering the invitation.
	url := "https://" + net.JoinHostPort(name, strconv.Itoa(port)) + "/derp/probe"
	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return nil, err
	}
	client := http.Client{Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("中继探测失败 %w", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("中继探测返回 %s", resp.Status)
	}
	node := &tailcfg.DERPNode{Name: "1a", RegionID: 1, HostName: name, DERPPort: port}
	return &tailcfg.DERPRegion{RegionID: 1, RegionCode: "private", RegionName: name, Nodes: []*tailcfg.DERPNode{node}}, nil
}

func (a *approvals) encrypted(h *host.Host, stop context.CancelFunc, relay string) error {
	tc := &tailcat.Server{Logf: logger.Discard}
	initCtx, cancel := context.WithTimeout(a.ctx, 20*time.Second)
	defer cancel()
	var err error
	if relay != "" {
		tc.Region, err = privateRegion(initCtx, relay)
		if err != nil {
			return err
		}
	}
	h.HostKey, err = host.NewHostKey()
	if err != nil {
		return err
	}
	// This listener exists exclusively inside the WireGuard network. It does
	// not open the system SSH port or forward to any local daemon.
	ln, err := tc.Listen(initCtx, "tcp", ":22")
	if err != nil {
		return err
	}
	defer tc.Close()
	defer ln.Close()
	cancel()
	h.CommandStartedCallback = func() {
		a.send(event{kind: "ready", text: "tailcat ssh deskpair@" + string(tc.TailcatAddr()) + " " + exampleCommand})
	}
	h.OnGuestServerStopped = func(error) { stop() }
	ctx, finish := context.WithCancel(a.ctx)
	done := make(chan struct{})
	go func() { defer close(done); a.route(ctx, tc) }()
	err = h.ServeWireGuard(ctx, ln)
	finish()
	<-done
	return err
}

// Report the last active encrypted peer's path. A newly created tunnel may
// start on DERP, then move to direct UDP without opening a second session.
func (a *approvals) route(ctx context.Context, tc *tailcat.Server) {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	previous := ""
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			path := "等待连接"
			var last time.Time
			for _, p := range tc.Status().Peer {
				if p.LastHandshake.IsZero() || !p.LastWrite.After(last) || now.Sub(p.LastWrite) > time.Minute {
					continue
				}
				last = p.LastWrite
				if p.CurAddr != "" {
					path = "P2P 直连"
				} else if p.Relay != "" {
					path = "DERP 中继"
				} else {
					path = "正在选路"
				}
			}
			if path != previous {
				a.send(event{kind: "path", text: path})
				previous = path
			}
		}
	}
}
