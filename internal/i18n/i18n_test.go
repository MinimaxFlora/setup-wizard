// SPDX-License-Identifier: MIT
package i18n

import (
	"errors"
	"fmt"
	"regexp"
	"sort"
	"testing"
)

var placeholder = regexp.MustCompile(`%[-+ #0-9.]*[sdvqft]`)

func signature(s string) string {
	parts := placeholder.FindAllString(s, -1)
	sort.Strings(parts)
	return fmt.Sprint(parts)
}

// Every language file must carry the identical key set and placeholder
// signature as English, with no empty values: a partial translation
// must never reach a release.
func TestLocaleParity(t *testing.T) {
	en := load("en")
	if len(en) == 0 {
		t.Fatal("en locale empty")
	}
	if len(Languages) != 43 {
		t.Fatalf("languages=%d want 43 (42 LuCI + en)", len(Languages))
	}
	for _, lang := range Languages {
		table := load(lang.Code)
		if table == nil {
			t.Errorf("%s: locale file missing", lang.Code)
			continue
		}
		if len(table) != len(en) {
			t.Errorf("%s: %d keys, en has %d", lang.Code, len(table), len(en))
		}
		for key, want := range en {
			got, ok := table[key]
			if !ok {
				t.Errorf("%s: missing key %s", lang.Code, key)
				continue
			}
			if got == "" {
				t.Errorf("%s: empty value for %s", lang.Code, key)
			}
			if signature(got) != signature(want) {
				t.Errorf("%s: placeholder mismatch %s: %q vs en %q", lang.Code, key, got, want)
			}
		}
	}
}

func TestNormalize(t *testing.T) {
	cases := map[string]string{
		"": "", "auto": "", "C": "", "POSIX": "",
		"zh_cn": "zh-cn", "zh-cn": "zh-cn", "zh_Hans": "zh-cn", "zh": "zh-cn",
		"zh_tw": "zh-tw", "zh-Hant": "zh-tw", "zh_HK": "zh-tw",
		"pt_br": "pt-br", "pt": "pt", "pt_PT": "pt",
		"bn_BD": "bn", "nb_NO": "no", "nb": "no",
		"en_US.UTF-8": "en", "de_DE@euro": "de", "ja": "ja",
		"xx": "", "ml": "", "ur": "",
	}
	for in, want := range cases {
		if got := Normalize(in); got != want {
			t.Errorf("Normalize(%q)=%q want %q", in, got, want)
		}
	}
}

func TestDetectPriority(t *testing.T) {
	if got := Detect("ja", "zh_cn", "de_DE"); got != "ja" {
		t.Errorf("saved choice must win: %s", got)
	}
	if got := Detect("", "zh_tw", "de_DE"); got != "zh-tw" {
		t.Errorf("LuCI language second: %s", got)
	}
	if got := Detect("", "auto", "fr_FR.UTF-8"); got != "fr" {
		t.Errorf("locale third: %s", got)
	}
	if got := Detect("", "auto", ""); got != Default {
		t.Errorf("default last: %s", got)
	}
}

func TestBundleSwitchAndFormat(t *testing.T) {
	b := New("en")
	if b.T("menu.network") != "Network settings" {
		t.Fatalf("en lookup: %q", b.T("menu.network"))
	}
	if !b.Set("zh_cn") || b.Code() != "zh-cn" {
		t.Fatalf("live switch: %s", b.Code())
	}
	if b.T("menu.network") != "网络设置" {
		t.Fatalf("zh lookup: %q", b.T("menu.network"))
	}
	err := Wrap("plugin.download_failed", errors.New("boom"), "OpenClash")
	if got := b.Format(err); got == "" || got == err.Error() {
		t.Fatalf("coded error not translated: %q", got)
	}
	if got := b.Format(errors.New("plain")); got != "plain" {
		t.Fatalf("plain error passthrough: %q", got)
	}
	if got := b.T("no.such.key"); got != "no.such.key" {
		t.Fatalf("missing key fallback: %q", got)
	}
}
