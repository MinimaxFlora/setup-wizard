// SPDX-License-Identifier: MIT
package system

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/go-playground/validator/v10"
	"github.com/vishvananda/netlink"
)

const (
	Version     = "2.0.1"
	Repo        = "MinimaxFlora/setup-wizard"
	OpenBoxRepo = "liandu2024/Open-Box"
)

type System struct {
	Root     string
	StateDir string
	UCI      string
	APK      string
	OTA      string
	validate *validator.Validate
}

func New() *System {
	root := os.Getenv("ZW_ROOT")
	state := os.Getenv("ZW_STATE_DIR")
	if state == "" {
		state = "/tmp/zerowrt-wizard"
	}
	return &System{
		Root: root, StateDir: state,
		UCI: envOr("ZW_UCI", "uci"), APK: envOr("ZW_APK", "apk"),
		OTA: envOr("ZW_OTA", "/usr/bin/ota"), validate: validator.New(),
	}
}

func envOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func (s *System) Path(p string) string { return filepath.Join(s.Root, p) }
func (s *System) RollbackDir() string  { return filepath.Join(s.StateDir, "rollback") }
func (s *System) KeepFile() string     { return filepath.Join(s.StateDir, "keep-network") }

func (s *System) Run(ctx context.Context, name string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return string(out), fmt.Errorf("%s %s: %w: %s", name, strings.Join(args, " "), err, strings.TrimSpace(string(out)))
	}
	return string(out), nil
}

func (s *System) RunStdin(ctx context.Context, stdin, name string, args ...string) error {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Stdin = strings.NewReader(stdin)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("%s: %w: %s", name, err, strings.TrimSpace(string(out)))
	}
	return nil
}

// UCI goes through the uci CLI, never direct config edits, so delta
// state and commit semantics stay identical to LuCI.
func (s *System) UCIGet(ctx context.Context, key string) string {
	out, err := exec.CommandContext(ctx, s.UCI, "-q", "get", key).Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

func (s *System) UCISet(ctx context.Context, key, value string) error {
	_, err := s.Run(ctx, s.UCI, "set", key+"="+value)
	return err
}

func (s *System) UCIDel(ctx context.Context, key string) {
	_, _ = s.Run(ctx, s.UCI, "-q", "delete", key)
}

func (s *System) UCIAddList(ctx context.Context, key, value string) error {
	_, err := s.Run(ctx, s.UCI, "add_list", key+"="+value)
	return err
}

func (s *System) UCIShow(ctx context.Context, pkg string) string {
	out, _ := s.Run(ctx, s.UCI, "show", pkg)
	return out
}

func (s *System) UCICommit(ctx context.Context, pkgs ...string) error {
	for _, p := range pkgs {
		if _, err := s.Run(ctx, s.UCI, "commit", p); err != nil {
			return err
		}
	}
	return nil
}

func (s *System) ValidIPv4(ip string) bool {
	return s.validate.Var(ip, "ipv4") == nil && net.ParseIP(ip) != nil
}

func MaskToPrefix(mask string) (int, error) {
	ip := net.ParseIP(mask).To4()
	if ip == nil {
		return 0, fmt.Errorf("子网掩码格式错误")
	}
	ones, bits := net.IPMask(ip).Size()
	if bits == 0 {
		return 0, fmt.Errorf("不支持的掩码")
	}
	return ones, nil
}

func (s *System) ArchRaw(ctx context.Context) string {
	if out, err := exec.CommandContext(ctx, s.APK, "--print-arch").Output(); err == nil {
		if a := strings.TrimSpace(string(out)); a != "" {
			return a
		}
	}
	if b, err := os.ReadFile(s.Path("/etc/apk/arch")); err == nil {
		if a := strings.TrimSpace(string(b)); a != "" {
			return a
		}
	}
	if v := s.releaseField("DISTRIB_ARCH"); v != "" {
		return v
	}
	return runtime.GOARCH
}

func ArchTag(raw string) (string, error) {
	switch {
	case raw == "x86_64" || raw == "amd64":
		return "x64", nil
	case strings.HasPrefix(raw, "aarch64") || raw == "arm64":
		// Rockchip targets report aarch64_*, so they land here unchanged.
		return "arm64", nil
	default:
		return "", fmt.Errorf("不支持的架构: %s", raw)
	}
}

func (s *System) releaseField(key string) string {
	b, err := os.ReadFile(s.Path("/etc/openwrt_release"))
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(b), "\n") {
		if strings.HasPrefix(line, key+"=") {
			return strings.Trim(strings.TrimPrefix(line, key+"="), "'\"")
		}
	}
	return ""
}

func (s *System) FirmwareVersion() string {
	if v := s.releaseField("DISTRIB_RELEASE"); v != "" {
		return v
	}
	return "unknown"
}

func (s *System) LANIP(ctx context.Context) string {
	v := s.UCIGet(ctx, "network.lan.ipaddr")
	if v == "" {
		v = s.UCIGet(ctx, "network.lan.ipaddrs")
	}
	return strings.Split(v, "/")[0]
}

func (s *System) WANProto(ctx context.Context) string {
	return s.UCIGet(ctx, "network.wan.proto")
}

// Ports lists physical ethernet ports via netlink, falling back to sysfs
// when netlink is unavailable (containers, mocked tests).
func (s *System) Ports() []string {
	seen := map[string]bool{}
	var ports []string
	if links, err := netlink.LinkList(); err == nil && s.Root == "" {
		for _, l := range links {
			name := l.Attrs().Name
			if isPort(name) && !seen[name] {
				seen[name] = true
				ports = append(ports, name)
			}
		}
	}
	if len(ports) == 0 {
		entries, _ := os.ReadDir(s.Path("/sys/class/net"))
		for _, e := range entries {
			if isPort(e.Name()) && !seen[e.Name()] {
				seen[e.Name()] = true
				ports = append(ports, e.Name())
			}
		}
	}
	sort.Strings(ports)
	return ports
}

func isPort(name string) bool {
	return strings.HasPrefix(name, "eth") || strings.HasPrefix(name, "en")
}

func (s *System) DefaultGateway() string {
	routes, err := netlink.RouteList(nil, netlink.FAMILY_V4)
	if err == nil && s.Root == "" {
		for _, r := range routes {
			if r.Dst == nil && r.Gw != nil {
				return r.Gw.String()
			}
		}
	}
	return ""
}

var httpClient = &http.Client{Timeout: 10 * time.Minute}

func Download(ctx context.Context, url, out string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("下载失败: %s (%s)", url, resp.Status)
	}
	f, err := os.Create(out)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = io.Copy(f, resp.Body)
	return err
}

func GitHubLatestTag(ctx context.Context, repo string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet,
		"https://api.github.com/repos/"+repo+"/releases/latest", nil)
	if err != nil {
		return "", err
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("GitHub API: %s", resp.Status)
	}
	var body struct {
		TagName string `json:"tag_name"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return "", err
	}
	return body.TagName, nil
}

func VerifySHA256(file, sumFile string) error {
	b, err := os.ReadFile(sumFile)
	if err != nil {
		return err
	}
	want := strings.Fields(string(b))
	if len(want) == 0 {
		return fmt.Errorf("校验文件为空")
	}
	f, err := os.Open(file)
	if err != nil {
		return err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return err
	}
	if hex.EncodeToString(h.Sum(nil)) != want[0] {
		return fmt.Errorf("sha256 校验失败")
	}
	return nil
}
