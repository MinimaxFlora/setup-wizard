// SPDX-License-Identifier: MIT
package mirror

import (
	"context"
	"github.com/MinimaxFlora/setup-wizard/internal/i18n"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestWrap(t *testing.T) {
	src := ByID("gh-proxy")
	got := src.ReleaseAsset("MinimaxFlora/setup-wizard", "package", "luci-app-nikki.run")
	want := "https://gh-proxy.com/https://github.com/MinimaxFlora/setup-wizard/releases/download/package/luci-app-nikki.run"
	if got != want {
		t.Fatalf("got %s want %s", got, want)
	}
	if ByID("direct").Wrap("https://github.com/a/b") != "https://github.com/a/b" {
		t.Fatal("direct must pass through")
	}
	if src.Wrap("https://example.com/x") != "https://example.com/x" {
		t.Fatal("non-github URL must pass through")
	}
	if ByID("evil").ID != "direct" || Valid("evil") {
		t.Fatal("unknown source must fall back to direct")
	}
	for _, s := range Sources {
		if s.Prefix != "" && !strings.HasPrefix(s.Prefix, "https://") {
			t.Fatalf("source %s is not https", s.ID)
		}
	}
}

func TestLatestTagViaRedirect(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Location", "https://github.com/MinimaxFlora/setup-wizard/releases/tag/v9.9.9")
		w.WriteHeader(http.StatusFound)
	}))
	defer srv.Close()
	src := Source{ID: "test", Name: "test", Prefix: srv.URL + "/"}
	tag, err := src.LatestTag(context.Background(), "MinimaxFlora/setup-wizard", i18n.New("en"))
	if err != nil || tag != "v9.9.9" {
		t.Fatalf("tag = %q, %v", tag, err)
	}
}

func TestParseSumsVersion(t *testing.T) {
	tag, err := parseSumsVersion([]byte("abc  setup-wizard_1.0.0-r1_x86_64.apk\n"))
	if err != nil || tag != "v1.0.0" {
		t.Fatalf("parseSumsVersion = %q, %v", tag, err)
	}
	if _, err := parseSumsVersion([]byte("no version here")); err == nil {
		t.Fatal("missing version accepted")
	}
}
