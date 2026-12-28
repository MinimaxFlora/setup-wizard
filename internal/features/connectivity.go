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

	"github.com/MinimaxFlora/setup-wizard/internal/i18n"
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
		fmt.Fprint(&b, s.T("conn.gateway_ok", gw))
	} else {
		b.WriteString(s.T("conn.gateway_bad"))
	}
	if ping(ctx, "223.5.5.5") {
		b.WriteString(s.T("conn.internet_ok"))
	} else {
		b.WriteString(s.T("conn.internet_bad"))
	}
	dnsCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	_, err := net.DefaultResolver.LookupHost(dnsCtx, "www.qq.com")
	cancel()
	if err == nil {
		b.WriteString(s.T("conn.dns_ok"))
	} else {
		b.WriteString(s.T("conn.dns_bad"))
	}
	if httpsOK(ctx) {
		b.WriteString(s.T("conn.https_ok"))
	} else {
		b.WriteString(s.T("conn.https_bad"))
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

// SpeedtestInstalled reports whether the Netspeed Test plugin
// (luci-app-netspeedtest, Ookla CLI in speedtest-cli) is present.
func (s *Service) SpeedtestInstalled(ctx context.Context) bool {
	if _, err := s.Sys.Run(ctx, s.Sys.APK, "info", "-e", "luci-app-netspeedtest"); err != nil {
		return false
	}
	_, err := os.Stat(s.Sys.Path("/usr/bin/speedtest"))
	return err == nil
}

// Speedtest runs the Ookla binary from luci-app-netspeedtest and
// streams progress to log. The plugin's own wrapper script produces
// no numbers, so the binary is called directly for JSON results
// (ping.latency ms, download/upload bandwidth in bytes/s).
func (s *Service) Speedtest(ctx context.Context, log func(string)) (string, error) {
	if log == nil {
		log = func(string) {}
	}
	bin := s.Sys.Path("/usr/bin/speedtest")
	if _, err := os.Stat(bin); err != nil {
		return "", i18n.Errf("speed.not_installed")
	}
	log(s.T("speed.running"))
	ctx, cancel := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin,
		"--accept-license", "--accept-gdpr", "--progress=no", "--format=json")
	cmd.Env = append(os.Environ(), "HOME=/etc/speedtest")
	out, err := cmd.Output()
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok && len(ee.Stderr) > 0 {
			log(strings.TrimSpace(string(ee.Stderr)))
		}
		return "", err
	}
	var result struct {
		Ping     struct{ Latency float64 } `json:"ping"`
		Download struct{ Bandwidth int64 } `json:"download"`
		Upload   struct{ Bandwidth int64 } `json:"upload"`
		Server   struct {
			Name     string `json:"name"`
			Location string `json:"location"`
		} `json:"server"`
	}
	if err := json.Unmarshal(out, &result); err != nil {
		return string(out), err
	}
	if result.Server.Name != "" {
		log(result.Server.Name + " " + result.Server.Location)
	}
	text := s.T("speed.result",
		float64(result.Download.Bandwidth)*8/1e6,
		float64(result.Upload.Bandwidth)*8/1e6, result.Ping.Latency)
	log(text)
	return text, nil
}
