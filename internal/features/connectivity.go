// SPDX-License-Identifier: MIT
package features

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"time"
)

func ping(ctx context.Context, host string) bool {
	ctx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	return exec.CommandContext(ctx, "ping", "-c2", "-W2", host).Run() == nil
}

// Connectivity runs read-only reachability checks, each with its own
// timeout so a dead network cannot hang the wizard.
func (s *Service) Connectivity(ctx context.Context) (string, error) {
	var b strings.Builder
	if gw := s.Sys.DefaultGateway(); gw != "" && ping(ctx, gw) {
		fmt.Fprintf(&b, "[OK] 网关 %s 可达\n", gw)
	} else {
		b.WriteString("[X] 网关不可达\n")
	}
	if ping(ctx, "223.5.5.5") {
		b.WriteString("[OK] 外网 IP 可达\n")
	} else {
		b.WriteString("[X] 外网 IP 不可达\n")
	}
	dnsCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	_, err := net.DefaultResolver.LookupHost(dnsCtx, "www.qq.com")
	cancel()
	if err == nil {
		b.WriteString("[OK] DNS 解析正常\n")
	} else {
		b.WriteString("[X] DNS 解析失败\n")
	}
	if httpsOK(ctx) {
		b.WriteString("[OK] HTTPS 访问正常\n")
	} else {
		b.WriteString("[X] HTTPS 访问失败\n")
	}
	return b.String(), nil
}

func httpsOK(ctx context.Context) bool {
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, "https://www.qq.com", nil)
	if err != nil {
		return false
	}
	resp, err := (&http.Client{}).Do(req)
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	return resp.StatusCode < 500
}

// Speedtest runs the Ookla binary from luci-app-netspeedtest when present.
func (s *Service) Speedtest(ctx context.Context) (string, error) {
	bin := "/usr/libexec/netspeedtest/speedtest"
	if _, err := os.Stat(s.Sys.Path(bin)); err != nil {
		var lookErr error
		if bin, lookErr = exec.LookPath("speedtest"); lookErr != nil {
			return "", fmt.Errorf("未找到 Ookla 测速程序（请先在 LuCI 网络测速页下载）")
		}
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	out, err := s.Sys.Run(ctx, bin, "--accept-license", "--accept-gdpr", "--format=json")
	if err != nil {
		return out, err
	}
	var result struct {
		Ping     struct{ Latency float64 } `json:"ping"`
		Download struct{ Bandwidth int64 } `json:"download"`
		Upload   struct{ Bandwidth int64 } `json:"upload"`
	}
	if err := json.Unmarshal([]byte(out), &result); err != nil {
		return out, err
	}
	// Ookla reports bandwidth in bytes/s.
	return fmt.Sprintf("下载: %.1f Mbps\n上传: %.1f Mbps\n延迟: %.1f ms",
		float64(result.Download.Bandwidth)*8/1e6,
		float64(result.Upload.Bandwidth)*8/1e6, result.Ping.Latency), nil
}
