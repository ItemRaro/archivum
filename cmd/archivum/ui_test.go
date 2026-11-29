package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"shiva.ddns.net/aerona-bot/archivum/internal/testutil"
)

type uiClient struct {
	t      *testing.T
	s      *uiServer
	cookie *http.Cookie
}

func newUITest(t *testing.T) (*uiClient, string) {
	t.Helper()
	t.Setenv("ARCHIVUM_CONFIG", filepath.Join(t.TempDir(), "config.json"))
	exe := testutil.Game(t)
	cli(t, "config", "backup-dir", t.TempDir())
	s, err := newUIServer("127.0.0.1:4242")
	if err != nil {
		t.Fatal(err)
	}
	s.running = func(string) (bool, int, bool) { return false, 0, true }
	c := &uiClient{t: t, s: s}
	rec := c.do(httptest.NewRequest("GET", "/?t="+s.token, nil))
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("login: %d", rec.Code)
	}
	for _, ck := range rec.Result().Cookies() {
		if ck.Name == sessionCookie {
			c.cookie = ck
		}
	}
	if c.cookie == nil || !c.cookie.HttpOnly || c.cookie.SameSite != http.SameSiteStrictMode {
		t.Fatalf("bad session cookie %+v", c.cookie)
	}
	return c, exe
}

func (c *uiClient) do(r *http.Request) *httptest.ResponseRecorder {
	if r.Host == "example.com" {
		r.Host = "127.0.0.1:4242"
	}
	if c.cookie != nil {
		r.AddCookie(c.cookie)
	}
	rec := httptest.NewRecorder()
	c.s.ServeHTTP(rec, r)
	return rec
}

func (c *uiClient) get(path string) (int, string) {
	rec := c.do(httptest.NewRequest("GET", path, nil))
	return rec.Code, rec.Body.String()
}

// post submits a form like the browser does and follows the redirect.
func (c *uiClient) post(path string, form url.Values) (int, string) {
	c.t.Helper()
	form.Set("csrf", c.s.csrf)
	r := httptest.NewRequest("POST", path, strings.NewReader(form.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r.Header.Set("Sec-Fetch-Site", "same-origin")
	r.Header.Set("Origin", "null") // what Chrome sends under no-referrer
	rec := c.do(r)
	if rec.Code == http.StatusSeeOther {
		return c.get(rec.Header().Get("Location"))
	}
	return rec.Code, rec.Body.String()
}

func TestUISecurity(t *testing.T) {
	c, _ := newUITest(t)
	if h := c.do(httptest.NewRequest("GET", "/settings", nil)).Header().Get("Content-Security-Policy"); !strings.Contains(h, "default-src 'none'") {
		t.Fatalf("CSP %q", h)
	}
	anon := &uiClient{t: t, s: c.s}
	if code, _ := anon.get("/settings"); code != http.StatusForbidden {
		t.Fatalf("no cookie: %d", code)
	}
	if code, _ := anon.get("/?t=wrong"); code != http.StatusForbidden {
		t.Fatalf("bad token: %d", code)
	}
	r := httptest.NewRequest("GET", "/settings", nil)
	r.Host = "evil.example:4242" // DNS rebinding
	if rec := c.do(r); rec.Code != http.StatusForbidden {
		t.Fatalf("foreign host: %d", rec.Code)
	}
	cases := []struct {
		name   string
		mutate func(*http.Request, url.Values)
	}{
		{"no csrf", func(_ *http.Request, f url.Values) { f.Del("csrf") }},
		{"wrong csrf", func(_ *http.Request, f url.Values) { f.Set("csrf", "x") }},
		{"cross-site", func(r *http.Request, _ url.Values) { r.Header.Set("Sec-Fetch-Site", "cross-site") }},
		{"foreign origin", func(r *http.Request, _ url.Values) { r.Header.Set("Origin", "http://evil.example") }},
	}
	for _, tc := range cases {
		form := url.Values{"csrf": {c.s.csrf}, "keep": {"3"}}
		r := httptest.NewRequest("POST", "/settings", nil)
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		tc.mutate(r, form)
		r.Body = httpBody(form.Encode())
		if rec := c.do(r); rec.Code != http.StatusForbidden {
			t.Errorf("%s: %d", tc.name, rec.Code)
		}
	}
	if out := cli(t, "config"); !strings.Contains(out, "keep:        20 ") {
		t.Fatalf("a refused POST changed the config:\n%s", out)
	}
}

func httpBody(s string) io.ReadCloser { return io.NopCloser(strings.NewReader(s)) }

func TestUIFlow(t *testing.T) {
	c, exe := newUITest(t)
	root := filepath.Dir(filepath.Dir(exe))

	// No game yet: home sends to settings; Detect finds the exe from the root.
	if rec := c.do(httptest.NewRequest("GET", "/", nil)); rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/settings" {
		t.Fatalf("home without games: %d %s", rec.Code, rec.Header().Get("Location"))
	}
	code, body := c.post("/detect", url.Values{"path": {root}})
	if code != 200 || !strings.Contains(body, exe) || !strings.Contains(body, "1.60.1.71139") {
		t.Fatalf("detect: %d\n%s", code, body)
	}
	if _, body = c.post("/add", url.Values{"exe": {exe}}); !strings.Contains(body, "Registered &#34;forever&#34;") {
		t.Fatalf("add:\n%s", body)
	}
	if _, body = c.post("/settings", url.Values{"keep": {"5"}, "keep_auto": {"0"}}); !strings.Contains(body, "keep = 5") || !strings.Contains(body, "keep values must be a number") {
		t.Fatalf("settings:\n%s", body)
	}

	// Backup, then change WTF and preview a restore.
	if _, body = c.post("/backup", url.Values{"g": {"forever"}, "note": {"<b>first</b>"}}); !strings.Contains(body, "Saved ") || !strings.Contains(body, "&lt;b&gt;first&lt;/b&gt;") {
		t.Fatalf("backup:\n%s", body)
	}
	file := regexp.MustCompile(`forever_\d{4}-\d{2}-\d{2}_\d{6}Z\.tar\.gz`).FindString(body)
	if file == "" {
		t.Fatal("no backup in the list")
	}
	sv := filepath.Join(filepath.Dir(exe), "WTF", "Account", "300954433#1", "SavedVariables", "Auctionator.lua")
	if err := os.WriteFile(sv, []byte("CHANGED"), 0o644); err != nil {
		t.Fatal(err)
	}
	code, body = c.get("/restore?g=forever&f=" + url.QueryEscape(file) + "&noconf=1")
	if code != 200 || !strings.Contains(body, "Scope:") || !strings.Contains(body, "Dry run: nothing changed.") {
		t.Fatalf("preview: %d\n%s", code, body)
	}
	if data, _ := os.ReadFile(sv); string(data) != "CHANGED" {
		t.Fatal("preview wrote to WTF")
	}

	// Blocked while the game runs.
	c.s.running = func(string) (bool, int, bool) { return true, 4321, true }
	if _, body = c.post("/restore", url.Values{"g": {"forever"}, "f": {file}}); !strings.Contains(body, "the game is running (pid 4321)") {
		t.Fatalf("restore while running:\n%s", body)
	}
	if _, body = c.post("/backup", url.Values{"g": {"forever"}}); !strings.Contains(body, "the game is running (pid 4321)") {
		t.Fatalf("backup while running:\n%s", body)
	}
	if data, _ := os.ReadFile(sv); string(data) != "CHANGED" {
		t.Fatal("restore ran while the game was running")
	}
	c.s.running = func(string) (bool, int, bool) { return false, 0, true }

	if _, body = c.post("/restore", url.Values{"g": {"forever"}, "f": {file}}); !strings.Contains(body, "Restored ") {
		t.Fatalf("restore:\n%s", body)
	}
	if data, _ := os.ReadFile(sv); string(data) != "AUCTIONATOR_V1" {
		t.Fatalf("restore did not restore: %q", data)
	}
	if !strings.Contains(body, "auto:prerestore") {
		t.Fatalf("no safety backup listed:\n%s", body)
	}

	// Only plain names of this game's backups are accepted.
	for _, f := range []string{"../" + file, exe, "/etc/passwd", ""} {
		if _, body = c.get("/restore?g=forever&f=" + url.QueryEscape(f)); !strings.Contains(body, "no backup named") {
			t.Fatalf("restore %q accepted:\n%s", f, body)
		}
		if _, body = c.post("/delete", url.Values{"g": {"forever"}, "f": {f}}); !strings.Contains(body, "no backup named") {
			t.Fatalf("delete %q accepted:\n%s", f, body)
		}
	}
	if code, body = c.get("/delete?g=forever&f=" + url.QueryEscape(file)); code != 200 || !strings.Contains(body, "cannot be undone") {
		t.Fatalf("delete confirm: %d\n%s", code, body)
	}
	if _, body = c.post("/delete", url.Values{"g": {"forever"}, "f": {file}}); !strings.Contains(body, "Deleted "+file) {
		t.Fatalf("delete:\n%s", body)
	}
	if _, err := os.Stat(filepath.Join(cfgBackupDir(t), "forever", file)); !os.IsNotExist(err) {
		t.Fatalf("backup file still there: %v", err)
	}
	if _, body = c.post("/forget", url.Values{"g": {"forever"}}); !strings.Contains(body, "Forgot") {
		t.Fatalf("forget:\n%s", body)
	}
}

func cfgBackupDir(t *testing.T) string {
	cfg, err := loadConfig()
	if err != nil {
		t.Fatal(err)
	}
	return cfg.BackupDir
}
