package i18n

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func TestCatalogComplete(t *testing.T) {
	verbs := regexp.MustCompile(`%[-+# 0-9.]*[a-zA-Z%]`)
	for _, k := range Keys() {
		m := catalog[k]
		if strings.TrimSpace(m.en) == "" || strings.TrimSpace(m.pt) == "" {
			t.Errorf("key %q: missing text in en or pt-BR", k)
		}
		if a, b := verbs.FindAllString(m.en, -1), verbs.FindAllString(m.pt, -1); strings.Join(a, " ") != strings.Join(b, " ") {
			t.Errorf("key %q: format verbs differ: en %v, pt-BR %v", k, a, b)
		}
	}
}

// TestKeysUsedExist scans the window sources (Fyne gui, Wails wui and its
// HTML/JS) for t("key") calls and data-t="key" attributes: every key must
// be in the catalog, and every catalog key must be used somewhere.
func TestKeysUsedExist(t *testing.T) {
	var files []string
	for _, pat := range []string{"../gui/*.go", "../wui/*.go", "../wui/frontend/*.js", "../wui/frontend/*.html"} {
		m, err := filepath.Glob(pat)
		if err != nil || len(m) == 0 {
			t.Fatalf("no sources for %s: %v", pat, err)
		}
		files = append(files, m...)
	}
	re := regexp.MustCompile(`(?:\bt\(|data-t=)"([a-z_]+)"`)
	used := map[string]bool{}
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range re.FindAllSubmatch(b, -1) {
			used[string(m[1])] = true
		}
		// keys passed by name, e.g. guardRunning(svc, "blocked_backup")
		for _, m := range regexp.MustCompile(`"(blocked_[a-z]+)"`).FindAllSubmatch(b, -1) {
			used[string(m[1])] = true
		}
	}
	for k := range used {
		if _, ok := catalog[k]; !ok {
			t.Errorf("key %q used in the GUI but missing from the catalog", k)
		}
	}
	for _, k := range Keys() {
		if !used[k] {
			t.Errorf("catalog key %q is never used", k)
		}
	}
}

func TestParseAndLocale(t *testing.T) {
	for in, want := range map[string]string{"en": EN, "EN-us": EN, "pt": PT, "pt_BR": PT, "pt-PT": PT, "auto": "", "": ""} {
		if got, ok := Parse(in); !ok || got != want {
			t.Errorf("Parse(%q) = %q, %v; want %q", in, got, ok, want)
		}
	}
	if _, ok := Parse("de"); ok {
		t.Error("Parse(de) accepted")
	}
	for in, want := range map[string]string{"pt-BR": PT, "pt_PT.UTF-8": PT, "en-US": EN, "de-DE": EN, "": EN} {
		if got := FromLocale(in); got != want {
			t.Errorf("FromLocale(%q) = %q, want %q", in, got, want)
		}
	}
	if T(PT, "game_running", 7) != "jogo aberto (pid 7)" || T(EN, "nope") != "nope" {
		t.Error("T formatting/fallback broken")
	}
}
