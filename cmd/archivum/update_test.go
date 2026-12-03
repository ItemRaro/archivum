package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"shiva.ddns.net/aerona-bot/archivum/internal/appupdate"
)

// fakeUpdates serves /updates/v1/archivum like the selfupdate service and
// points the update command at it and at a temp "binary".
func fakeUpdates(t *testing.T, latest string, bin []byte) (exe string) {
	t.Helper()
	sum := sha256.Sum256(bin)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/updates/v1/archivum/latest":
			_, _ = fmt.Fprintf(w, `{"app":"archivum","version":%q,"tag":"v%s","released_at":"2026-12-03T04:00:00Z","assets":[{"name":"archivum-linux-amd64","size":%d,"sha256":%q,"url":"/updates/v1/archivum/%s/archivum-linux-amd64"}]}`,
				latest, latest, len(bin), hex.EncodeToString(sum[:]), latest)
		case "/updates/v1/archivum/" + latest + "/archivum-linux-amd64":
			_, _ = w.Write(bin)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	oldC, oldE, oldV := updateClient, updateExe, version
	t.Cleanup(func() { updateClient, updateExe, version = oldC, oldE, oldV })
	updateClient = func() *appupdate.Client {
		return &appupdate.Client{URL: srv.URL + "/updates/v1/archivum", GOOS: "linux", GOARCH: "amd64"}
	}
	exe = filepath.Join(t.TempDir(), "archivum")
	if err := os.WriteFile(exe, []byte("old"), 0o755); err != nil {
		t.Fatal(err)
	}
	updateExe = func() (string, error) { return exe, nil }
	return exe
}

func TestUpdateCommand(t *testing.T) {
	bin := []byte("new archivum")
	exe := fakeUpdates(t, "0.6.0", bin)

	version = "0.5.2"
	if out := cli(t, "update"); !strings.Contains(out, "Latest release: 0.6.0") || !strings.Contains(out, "archivum update install") {
		t.Fatalf("check:\n%s", out)
	}
	var j UpdateJSON
	if err := json.Unmarshal([]byte(cli(t, "update", "--json")), &j); err != nil || !j.Newer || !j.CanApply || j.Latest != "0.6.0" {
		t.Fatalf("json: %+v %v", j, err)
	}
	if got, _ := os.ReadFile(exe); string(got) != "old" {
		t.Fatal("check changed the binary")
	}
	out := cli(t, "update", "install")
	if !strings.Contains(out, "Updated to 0.6.0") {
		t.Fatalf("install:\n%s", out)
	}
	if got, _ := os.ReadFile(exe); string(got) != string(bin) {
		t.Fatalf("binary = %q", got)
	}

	version = "0.6.0"
	if out := cli(t, "update", "install"); !strings.Contains(out, "up to date") {
		t.Fatalf("same version:\n%s", out)
	}
	version = "dev"
	var dbuf bytes.Buffer
	if err := run([]string{"update", "install"}, &dbuf, strings.NewReader("")); err == nil || !strings.Contains(dbuf.String(), "development build") {
		t.Fatalf("dev install: %v\n%s", err, dbuf.String())
	}
	if got, _ := os.ReadFile(exe); string(got) != string(bin) {
		t.Fatal("dev build replaced the binary")
	}
	var buf bytes.Buffer
	if err := run([]string{"update", "bogus"}, &buf, strings.NewReader("")); err == nil {
		t.Fatal("bad argument accepted")
	}
	// server unreachable: --json carries the error, plain check fails
	updateClient = func() *appupdate.Client { return &appupdate.Client{URL: "http://127.0.0.1:1/updates/v1/archivum"} }
	if err := json.Unmarshal([]byte(cli(t, "update", "--json")), &j); err != nil || j.Error == "" || j.Newer {
		t.Fatalf("json unreachable: %+v %v", j, err)
	}
	if err := run([]string{"update"}, &buf, strings.NewReader("")); err == nil {
		t.Fatal("unreachable server: no error")
	}
}
