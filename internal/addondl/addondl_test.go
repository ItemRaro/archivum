package addondl

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestSchemeURI(t *testing.T) {
	ok := map[string][2]string{
		"curseforge://install?addonId=61284&fileId=9801507":   {"61284", "9801507"},
		"CurseForge://install/?projectID=1&FILEID=2&game=wow": {"1", "2"},
		"curseforge://wow/install?modId=12&fileId=34":         {"12", "34"},
		" curseforge:install?addonId=5&fileId=6 ":             {"5", "6"},
	}
	for raw, want := range ok {
		l, err := Parse(raw)
		if err != nil || l.ModID != want[0] || l.File != want[1] || l.URL.Host != "www.curseforge.com" || l.URL.Scheme != "https" {
			t.Errorf("%q: %+v %v", raw, l, err)
		}
		if !IsURL(raw) {
			t.Errorf("IsURL(%q) = false", raw)
		}
	}
	for _, raw := range []string{
		"curseforge://install?addonId=1",
		"curseforge://install?fileId=2",
		"curseforge://install?addonId=x&fileId=2",
		"curseforge://install?addonId=1&fileId=2/../../x",
		"curseforge://install?addonId=1234567890123&fileId=2",
		"curseforge://install?addonId=1&fileId=2&" + strings.Repeat("a", 3000),
		"curseforgex://install?addonId=1&fileId=2",
	} {
		if l, err := Parse(raw); err == nil {
			t.Errorf("%q accepted: %+v", raw, l)
		}
	}
}

func TestParse(t *testing.T) {
	ok := map[string][2]string{
		"https://www.curseforge.com/api/v1/mods/1234/files/5678/download":     {"1234", "5678"},
		" https://www.curseforge.com/api/v1/mods/1/files/2/download/ ":        {"1", "2"},
		"https://mediafilez.forgecdn.net/files/9951/88/EllesmereUI-v10.0.zip": {"", ""},
		"https://edge.forgecdn.net/files/1/2/X.zip":                           {"", ""},
	}
	for raw, ids := range ok {
		l, err := Parse(raw)
		if err != nil {
			t.Errorf("%q: %v", raw, err)
			continue
		}
		if l.ModID != ids[0] || l.File != ids[1] {
			t.Errorf("%q: ids %q %q", raw, l.ModID, l.File)
		}
	}
	bad := map[string]error{
		"https://www.curseforge.com/wow/addons/details/install/7144399": ErrInstallPage,
		"https://www.curseforge.com/wow/addons/details":                 ErrNotDownload,
		"https://www.curseforge.com/api/v1/mods/x/files/2/download":     ErrNotDownload,
		"https://mediafilez.forgecdn.net/files/1/2/evil.exe":            ErrNotDownload,
	}
	for raw, want := range bad {
		if _, err := Parse(raw); !errors.Is(err, want) {
			t.Errorf("%q: got %v, want %v", raw, err, want)
		}
	}
	for _, raw := range []string{
		"http://www.curseforge.com/api/v1/mods/1/files/2/download",          // not https
		"https://evil.example/api/v1/mods/1/files/2/download",               // host
		"https://forgecdn.net.evil.example/x.zip",                           // suffix trick
		"https://evilforgecdn.net/x.zip",                                    // no dot
		"https://user:pw@www.curseforge.com/api/v1/mods/1/files/2/download", // userinfo
		"https://www.curseforge.com:8443/api/v1/mods/1/files/2/download",    // port
		"file:///etc/passwd",
		"ftp://edge.forgecdn.net/x.zip",
	} {
		if _, err := Parse(raw); err == nil {
			t.Errorf("%q accepted", raw)
		}
	}
	if !IsURL("HTTPS://x") || !IsURL(" http://x") || IsURL("/home/x.zip") || IsURL(`C:\x.zip`) {
		t.Error("IsURL")
	}
}

func TestFileName(t *testing.T) {
	for in, want := range map[string]string{
		"/files/1/2/EllesmereUI-v10.0.zip": "EllesmereUI-v10.0.zip",
		"/files/1/2/My%20Addon.zip":        "My Addon.zip",
		"/files/1/2/..%2F..%2Fevil.zip":    "evil.zip",
		"/files/1/2/a%5Cb.zip":             "b.zip",
		"/download":                        "addon.zip",
		"/files/.hidden.zip":               "addon.zip",
		"/files/noext":                     "noext.zip",
		"/files/a%0Ab.zip":                 "ab.zip",
	} {
		if got := fileName(&url.URL{Path: in}); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}

// testServer: /api/v1/mods/1/files/2/download -> 307 -> /files/Addon.zip,
// like the real CurseForge -> forgecdn chain.
func testServer(t *testing.T, body []byte, h func(w http.ResponseWriter, r *http.Request) bool) (*httptest.Server, Downloader) {
	t.Helper()
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if h != nil && h(w, r) {
			return
		}
		switch r.URL.Path {
		case "/api/v1/mods/1/files/2/download":
			http.Redirect(w, r, "/files/9/9/Addon%20Pack.zip", http.StatusTemporaryRedirect)
		case "/files/9/9/Addon Pack.zip":
			w.Header().Set("Content-Length", strconv.Itoa(len(body)))
			_, _ = w.Write(body)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	host := strings.TrimPrefix(srv.URL, "https://")
	d := Downloader{Client: srv.Client(), Allowed: func(h string) bool { return h == host || h == "127.0.0.1" }}
	return srv, d
}

// downloads may not leave anything behind on failure
func empty(t *testing.T, dir string) {
	t.Helper()
	ents, _ := os.ReadDir(dir)
	if len(ents) != 0 {
		t.Errorf("left behind: %v", ents)
	}
}

func TestDownload(t *testing.T) {
	body := []byte("PK\x03\x04 fake zip body")
	srv, d := testServer(t, body, nil)
	dir := t.TempDir()
	// the test server's path isn't a curseforge.com host, so the parse rule
	// for it is the ".zip" one; exercise the redirect via a .zip-looking start
	res, err := d.Download(context.Background(), srv.URL+"/files/9/9/Addon%20Pack.zip", dir)
	if err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(res.Path)
	if string(got) != string(body) || res.Name != "Addon Pack.zip" || res.Size != int64(len(body)) {
		t.Fatalf("res %+v body %q", res, got)
	}
	if fi, _ := os.Stat(res.Path); fi.Mode().Perm() != 0o600 {
		t.Errorf("mode %v", fi.Mode())
	}
	if err := Remove(res); err != nil {
		t.Fatal(err)
	}
	empty(t, dir)
}

func TestDownloadRedirects(t *testing.T) {
	body := []byte("zipdata")
	// targets that WOULD answer: a plain-http server and a second https
	// server on a port the policy doesn't allow
	plain := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write(body) }))
	t.Cleanup(plain.Close)
	other := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write(body) }))
	t.Cleanup(other.Close)
	srv, d := testServer(t, body, func(w http.ResponseWriter, r *http.Request) bool {
		switch r.URL.Path {
		case "/start.zip":
			http.Redirect(w, r, "/api/v1/mods/1/files/2/download", http.StatusFound)
		case "/to-http.zip":
			http.Redirect(w, r, plain.URL+"/x.zip", http.StatusFound)
		case "/to-other.zip":
			http.Redirect(w, r, other.URL+"/x.zip", http.StatusFound)
		case "/to-evil.zip":
			http.Redirect(w, r, "https://evil.example/x.zip", http.StatusFound)
		case "/loop.zip":
			http.Redirect(w, r, "/loop.zip", http.StatusFound)
		default:
			return false
		}
		return true
	})
	dir := t.TempDir()
	res, err := d.Download(context.Background(), srv.URL+"/start.zip", dir)
	if err != nil {
		t.Fatalf("two allowed hops: %v", err)
	}
	if !strings.HasSuffix(res.Final, "/files/9/9/Addon%20Pack.zip") {
		t.Errorf("final %q", res.Final)
	}
	if err := Remove(res); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"/to-http.zip", "/to-other.zip", "/to-evil.zip", "/loop.zip"} {
		if _, err := d.Download(context.Background(), srv.URL+p, dir); err == nil {
			t.Errorf("%s: accepted", p)
		}
	}
	empty(t, dir)
}

func TestDownloadLimits(t *testing.T) {
	big := make([]byte, 5000)
	srv, d := testServer(t, big, func(w http.ResponseWriter, r *http.Request) bool {
		switch r.URL.Path {
		case "/chunked.zip": // no Content-Length: the cap applies while reading
			w.(http.Flusher).Flush()
			_, _ = w.Write(big)
		case "/short.zip": // announced more than sent
			w.Header().Set("Content-Length", "100")
			_, _ = w.Write(big[:10])
		case "/gone.zip":
			http.Error(w, "nope", http.StatusForbidden)
		default:
			return false
		}
		return true
	})
	d.Max = 1000
	dir := t.TempDir()
	for _, p := range []string{"/files/9/9/Addon%20Pack.zip", "/chunked.zip", "/short.zip", "/gone.zip"} {
		if _, err := d.Download(context.Background(), srv.URL+p, dir); err == nil {
			t.Errorf("%s: accepted", p)
		}
	}
	empty(t, dir)
}

func TestPrune(t *testing.T) {
	dir := t.TempDir()
	old := filepath.Join(dir, "dl-old")
	fresh := filepath.Join(dir, "dl-new")
	other := filepath.Join(dir, "keep")
	for _, p := range []string{old, fresh, other} {
		if err := os.MkdirAll(p, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	past := time.Now().Add(-48 * time.Hour)
	for _, p := range []string{old, other} {
		if err := os.Chtimes(p, past, past); err != nil {
			t.Fatal(err)
		}
	}
	Prune(dir, 24*time.Hour)
	for p, want := range map[string]bool{old: false, fresh: true, other: true} {
		if _, err := os.Stat(p); (err == nil) != want {
			t.Errorf("%s exists=%v", p, err == nil)
		}
	}
}
