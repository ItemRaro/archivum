package appupdate

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type fakeServer struct {
	version string
	body    []byte // served binary
	listed  []byte // what the manifest describes (size/sha)
	url     string // asset url override
	status  int
}

func (f *fakeServer) handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/updates/v1/archivum/latest":
			if f.status != 0 {
				w.WriteHeader(f.status)
				_, _ = w.Write([]byte(`{"error":"no release mirrored yet"}`))
				return
			}
			sum := sha256.Sum256(f.listed)
			u := f.url
			if u == "" {
				u = "/updates/v1/archivum/" + f.version + "/archivum-linux-amd64"
			}
			_, _ = fmt.Fprintf(w, `{"app":"archivum","version":%q,"tag":"v%s","released_at":"2026-12-03T04:00:00Z",
"assets":[{"name":"archivum-windows-amd64.exe","size":3,"sha256":"%064d","url":"/x"},
{"name":"archivum-linux-amd64","size":%d,"sha256":%q,"url":%q}]}`,
				f.version, f.version, 0, len(f.listed), hex.EncodeToString(sum[:]), u)
		case "/updates/v1/archivum/" + f.version + "/archivum-linux-amd64":
			_, _ = w.Write(f.body)
		default:
			http.NotFound(w, r)
		}
	})
}

func newServer(t *testing.T, f *fakeServer) *Client {
	t.Helper()
	srv := httptest.NewServer(f.handler())
	t.Cleanup(srv.Close)
	return &Client{URL: srv.URL + "/updates/v1/archivum", GOOS: "linux", GOARCH: "amd64"}
}

func TestNewer(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{
		{"0.6.0", "0.5.2", true}, {"0.5.10", "0.5.9", true}, {"1.0.0", "0.99.99", true},
		{"0.5.2", "0.5.2", false}, {"0.5.1", "0.5.2", false}, {"0.6.0", "dev", false},
		{"0.6.0-rc1", "0.5.0", false}, {"v0.6.0", "0.5.0", true},
		// pre-releases
		{"0.6.0-beta", "0.5.2", true}, {"0.6.0", "0.6.0-beta", true}, {"0.6.0-beta", "0.6.0", false},
		{"0.6.0-beta.1", "0.6.0-beta", true}, {"0.6.0-beta.10", "0.6.0-beta.9", true},
		{"0.6.0-rc", "0.6.0-beta.3", true}, {"0.6.0-beta", "0.6.0-alpha.5", true},
		{"0.6.0-beta", "0.6.0-beta", false}, {"0.6.1-alpha", "0.6.0", true},
		{"0.6.0-gamma", "0.5.0", false}, {"0.6.0-beta-dev+abc", "0.5.0", false},
		{"0.6.0", "0.6.0-beta-dev+abc", false}, {"0.6.0-beta.", "0.5.0", false},
	} {
		if got := Newer(c.a, c.b); got != c.want {
			t.Errorf("Newer(%q, %q) = %v", c.a, c.b, got)
		}
	}
	if AssetName("linux", "arm64") != "" || AssetName("darwin", "amd64") != "" ||
		AssetName("windows", "amd64") != "archivum-windows-amd64.exe" {
		t.Error("AssetName")
	}
}

func TestCheckAndInstall(t *testing.T) {
	bin := []byte("#!/bin/sh\necho new\n")
	c := newServer(t, &fakeServer{version: "0.6.0", body: bin, listed: bin})
	ctx := context.Background()

	info, err := c.Check(ctx, "0.5.2")
	if err != nil {
		t.Fatal(err)
	}
	if !info.Newer || info.Latest != "0.6.0" || info.Asset == nil || info.Asset.Name != "archivum-linux-amd64" {
		t.Fatalf("info = %+v", info)
	}
	dir := t.TempDir()
	exe := filepath.Join(dir, "archivum")
	if err := os.WriteFile(exe, []byte("old"), 0o755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "link")
	if err := os.Symlink(exe, link); err != nil {
		t.Fatal(err)
	}
	if err := c.Install(ctx, info, link); err != nil { // via a symlink: the target is replaced
		t.Fatal(err)
	}
	got, _ := os.ReadFile(exe)
	if string(got) != string(bin) {
		t.Fatalf("exe = %q", got)
	}
	if st, _ := os.Stat(exe); st.Mode().Perm() != 0o755 {
		t.Fatalf("mode %v", st.Mode())
	}
	if fi, _ := os.Lstat(link); fi.Mode()&os.ModeSymlink == 0 {
		t.Fatal("symlink replaced instead of its target")
	}
	assertOnly(t, dir, "archivum", "link")

	// same version / dev build: nothing newer
	if info, err := c.Check(ctx, "0.6.0"); err != nil || info.Newer {
		t.Fatalf("same: %+v %v", info, err)
	}
	info, err = c.Check(ctx, "dev")
	if err != nil || info.Newer || !info.DevBuild {
		t.Fatalf("dev: %+v %v", info, err)
	}
	if err := c.Install(ctx, info, exe); err == nil {
		t.Fatal("dev build was replaced")
	}
	// no binary for this platform
	c.GOARCH = "arm64"
	if info, err := c.Check(ctx, "0.5.2"); err != nil || info.Asset != nil {
		t.Fatalf("arm64: %+v %v", info, err)
	} else if err := c.Install(ctx, info, exe); !errors.Is(err, ErrNoAsset) {
		t.Fatalf("arm64 install: %v", err)
	}
}

func TestDownloadRefusals(t *testing.T) {
	ctx := context.Background()
	good := []byte("good binary")
	// a different host (another port) that serves the right bytes: only
	// the host check can refuse it
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write(good)
	}))
	defer other.Close()
	for name, f := range map[string]*fakeServer{
		"tampered":  {version: "0.6.0", body: []byte("evil binary"), listed: good},
		"short":     {version: "0.6.0", body: good[:4], listed: good},
		"long":      {version: "0.6.0", body: append(append([]byte{}, good...), "xx"...), listed: good},
		"otherhost": {version: "0.6.0", body: good, listed: good, url: other.URL + "/archivum-linux-amd64"},
	} {
		t.Run(name, func(t *testing.T) {
			c := newServer(t, f)
			info, err := c.Check(ctx, "0.5.2")
			if err != nil {
				t.Fatal(err)
			}
			dir := t.TempDir()
			exe := filepath.Join(dir, "archivum")
			if err := os.WriteFile(exe, []byte("old"), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := c.Install(ctx, info, exe); err == nil {
				t.Fatal("install accepted")
			}
			if got, _ := os.ReadFile(exe); string(got) != "old" {
				t.Fatalf("exe changed: %q", got)
			}
			assertOnly(t, dir, "archivum")
		})
	}
}

func TestRedirectOffHost(t *testing.T) {
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("x"))
	}))
	defer other.Close()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, other.URL+"/latest", http.StatusFound)
	}))
	defer srv.Close()
	// 127.0.0.1 vs localhost = different hosts
	c := &Client{URL: strings.Replace(srv.URL, "127.0.0.1", "localhost", 1)}
	if _, err := c.Check(context.Background(), "0.5.2"); err == nil || !strings.Contains(err.Error(), "another host") {
		t.Fatalf("redirect: %v", err)
	}
}

func TestCheckErrors(t *testing.T) {
	ctx := context.Background()
	c := newServer(t, &fakeServer{version: "0.6.0", status: 404})
	if _, err := c.Check(ctx, "0.5.2"); err == nil || !strings.Contains(err.Error(), "no release mirrored yet") {
		t.Fatalf("404: %v", err)
	}
	c = newServer(t, &fakeServer{version: "0.6.0-rc1", body: []byte("a"), listed: []byte("a")})
	if _, err := c.Check(ctx, "0.5.2"); err == nil {
		t.Fatal("odd version accepted")
	}
	for _, u := range []string{"", "http://example.com/updates/v1/archivum", "ftp://x/y", "https://u:p@x/y"} {
		if _, err := (&Client{URL: u}).Check(ctx, "0.5.2"); err == nil {
			t.Errorf("URL %q accepted", u)
		}
	}
	if _, err := (&Client{URL: ""}).Check(ctx, "0.5.2"); !errors.Is(err, ErrOff) {
		t.Errorf("empty URL: %v", err)
	}
	t.Setenv(EnvURL, "")
	if URL() != "" {
		t.Error("env empty not honored")
	}
}

func assertOnly(t *testing.T, dir string, names ...string) {
	t.Helper()
	ents, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(ents) != len(names) {
		var got []string
		for _, e := range ents {
			got = append(got, e.Name())
		}
		t.Fatalf("dir has %v, want %v", got, names)
	}
}
