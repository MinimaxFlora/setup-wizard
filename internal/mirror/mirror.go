// SPDX-License-Identifier: MIT
// Package mirror builds GitHub download URLs through an allowlisted
// acceleration source, for networks where github.com is unreachable.
package mirror

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/MinimaxFlora/setup-wizard/internal/i18n"
)

// Source is one selectable download route. Prefix is prepended to the
// original https://github.com/... URL; empty means direct.
type Source struct {
	ID     string
	Name   string
	Prefix string
}

// Sources is the allowlist, taken from OpenClash's bundled CDN list
// (usr/share/openclash/res/cdn.list) and verified against a real
// release asset; entries that failed the probe are excluded. Persisted
// config stores only the ID, so a tampered config can never redirect
// downloads to an arbitrary host.
var Sources = []Source{
	{ID: "direct", Name: "mirror.direct", Prefix: ""},
	{ID: "gh-proxy", Name: "gh-proxy.com", Prefix: "https://gh-proxy.com/"},
	{ID: "git-yylx", Name: "git.yylx.win", Prefix: "https://git.yylx.win/"},
	{ID: "gh-acmsz", Name: "gh.acmsz.top", Prefix: "https://gh.acmsz.top/"},
	{ID: "gh-jjj", Name: "gh.jjj.gv.uy", Prefix: "https://gh.jjj.gv.uy/"},
	{ID: "g-blfrp", Name: "g.blfrp.cn", Prefix: "https://g.blfrp.cn/"},
	{ID: "github-chenc", Name: "github.chenc.dev", Prefix: "https://github.chenc.dev/"},
	{ID: "g-z321", Name: "g.z321.cc.cd", Prefix: "https://g.z321.cc.cd/"},
	{ID: "xsadwsd", Name: "xsadwsd.kdns.fr", Prefix: "https://xsadwsd.kdns.fr/"},
	{ID: "777-z321", Name: "777.z321.cc.cd", Prefix: "https://777.z321.cc.cd/"},
}

// DisplayName renders the source name; only the direct route has a
// translatable name (its Name field is an i18n key), mirrors show hostnames.
func (s Source) DisplayName(tr *i18n.Bundle) string {
	if s.ID == "direct" && tr != nil {
		return tr.T("mirror.direct")
	}
	if s.ID == "direct" {
		return "Direct GitHub"
	}
	return s.Name
}

// ByID resolves a persisted ID, falling back to direct.
func ByID(id string) Source {
	for _, s := range Sources {
		if s.ID == id {
			return s
		}
	}
	return Sources[0]
}

// Valid reports whether id is on the allowlist.
func Valid(id string) bool {
	for _, s := range Sources {
		if s.ID == id {
			return true
		}
	}
	return false
}

// Wrap routes a github.com URL through the source. Non-GitHub URLs and
// the direct source pass through unchanged.
func (s Source) Wrap(raw string) string {
	if s.Prefix == "" {
		return raw
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Host != "github.com" {
		return raw
	}
	return s.Prefix + raw
}

// ReleaseAsset builds the download URL for one release asset.
func (s Source) ReleaseAsset(repo, tag, asset string) string {
	return s.Wrap(fmt.Sprintf("https://github.com/%s/releases/download/%s/%s", repo, tag, asset))
}

var httpClient = &http.Client{Timeout: 30 * time.Second}

// LatestTag resolves the newest release tag. The API is tried first on a
// direct route; mirrors cannot proxy api.github.com and most mangle the
// /releases/latest redirect, so the version is primarily parsed from the
// fixed sha256sums asset of the latest release (probe-verified through
// the allowlisted sources), with the redirect as a last resort.
func (s Source) LatestTag(ctx context.Context, repo string, tr *i18n.Bundle) (string, error) {
	var errs []string
	if s.Prefix == "" {
		if tag, err := latestViaAPI(ctx, repo); err == nil {
			return tag, nil
		} else {
			errs = append(errs, tr.Format(err))
		}
	}
	if tag, err := s.latestViaSums(ctx, repo); err == nil {
		return tag, nil
	} else {
		errs = append(errs, tr.Format(err))
	}
	if tag, err := s.latestViaRedirect(ctx, repo); err == nil {
		return tag, nil
	} else {
		errs = append(errs, tr.Format(err))
	}
	if s.Prefix != "" {
		if tag, err := latestViaAPI(ctx, repo); err == nil {
			return tag, nil
		} else {
			errs = append(errs, tr.Format(err))
		}
	}
	return "", i18n.Errf("mirror.latest_failed", s.DisplayName(tr), strings.Join(errs, "; "))
}

func latestViaAPI(ctx context.Context, repo string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet,
		"https://api.github.com/repos/"+repo+"/releases/latest", nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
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
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&body); err != nil {
		return "", err
	}
	if body.TagName == "" {
		return "", i18n.Errf("mirror.api_no_version")
	}
	return body.TagName, nil
}

func (s Source) latestViaRedirect(ctx context.Context, repo string) (string, error) {
	target := s.Wrap(fmt.Sprintf("https://github.com/%s/releases/latest", repo))
	client := &http.Client{
		Timeout: 30 * time.Second,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return "", err
	}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	loc := resp.Header.Get("Location")
	if loc == "" {
		return "", i18n.Errf("mirror.no_redirect", s.DisplayName(nil), resp.Status)
	}
	// Location looks like .../releases/tag/v1.0.0, possibly mirror-prefixed.
	idx := strings.LastIndex(loc, "/releases/tag/")
	if idx < 0 {
		return "", i18n.Errf("mirror.bad_redirect", loc)
	}
	tag := strings.Trim(loc[idx+len("/releases/tag/"):], "/")
	if tag == "" || strings.ContainsAny(tag, "/?# ") {
		return "", i18n.Errf("mirror.bad_redirect", loc)
	}
	return tag, nil
}

var sumsVersion = regexp.MustCompile(`setup-wizard_([0-9]+\.[0-9]+\.[0-9]+)-`)

// latestViaSums downloads releases/latest/download/sha256sums through the
// source and extracts the version from the package file names inside.
func (s Source) latestViaSums(ctx context.Context, repo string) (string, error) {
	target := s.Wrap(fmt.Sprintf("https://github.com/%s/releases/latest/download/sha256sums", repo))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return "", err
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("sha256sums: %s", resp.Status)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return "", err
	}
	return parseSumsVersion(body)
}

func parseSumsVersion(body []byte) (string, error) {
	m := sumsVersion.FindSubmatch(body)
	if m == nil {
		return "", i18n.Errf("mirror.no_version_in_sums")
	}
	return "v" + string(m[1]), nil
}
