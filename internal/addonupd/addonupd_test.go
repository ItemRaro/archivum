package addonupd

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ItemRaro/archivum/internal/addons"
	"github.com/ItemRaro/archivum/internal/cffile"
)

func TestDecide(t *testing.T) {
	latest := cffile.Info{FileID: 20, DisplayName: "OpenMap v0.8.17 (WoW Forever)", FileName: "OpenMap-v0.8.17.zip"}
	cases := []struct {
		a    Addon
		want string
	}{
		{Addon{FileID: 19}, Update},                      // archivum installed an older file
		{Addon{FileID: 20}, Current},                     // the same file
		{Addon{FileID: 21, Version: "v0.0.1"}, Current},  // a newer (beta) file: file id wins
		{Addon{Version: "v0.8.15"}, Update},              // .toc version older
		{Addon{Version: "0.8.17"}, Current},              // found in the name
		{Addon{Version: "v0.9.0"}, Current},              // installed is newer
		{Addon{Version: ""}, Maybe},                      // nothing to compare
		{Addon{Version: "@project-version@"}, Maybe},     // dev copy
		{Addon{Version: "release-b"}, Maybe},             // no numbers
		{Addon{Version: "1.2.3.4.5"}, Maybe},             // no version of the same shape in the name
		{Addon{Version: "|cff00ff00v0.8.16|r"}, Update},  // colour codes stripped
		{Addon{Version: "v0.8.15", FileID: 20}, Current}, // file id beats the .toc
		{Addon{Version: "v10.0.3"}, Update},              // compared below
		{Addon{Version: "v0.10.0"}, Current},             // 0.10 > 0.8 numerically
	}
	for i, c := range cases {
		l := latest
		if i == 12 {
			l = cffile.Info{DisplayName: "v10.0.9", FileName: "EllesmereUI-v10.0.9.zip"}
		}
		if got := Decide(c.a, l); got != c.want {
			t.Errorf("%d: %+v -> %s, want %s", i, c.a, got, c.want)
		}
	}
	// a game version in the name is not taken for the addon's version
	if got := Decide(Addon{Version: "2.1"}, cffile.Info{DisplayName: "Foo 1.60.1 build 2.3"}); got != Update {
		t.Errorf("game version in the name: %s", got)
	}
}

func TestAddonsLinkOrder(t *testing.T) {
	list := []addons.Addon{
		{Folder: "Ellesmere", Title: "EllesmereUI", Author: "E", Version: "1", CurseID: 5},
		{Folder: "Ellesmere_Bars", Author: "E", Version: "1"},
		{Folder: "Details", Title: "Details!", Version: "2", CurseID: 61284,
			Source: &addons.Source{Kind: addons.SourceCurseForge, ModID: 61284, FileID: 99}},
		{Folder: "Polestar", Version: "0.4"},
		{Folder: "Zipped", Version: "1", Source: &addons.Source{Kind: addons.SourceZip, File: "z.zip"}},
		{Folder: "Hand", Version: "2", CurseID: 9}, // archivum installed project 55, then it changed by hand
	}
	got := Addons(list, map[string]int{"polestar": 777, "ellesmere": 1, "zipped": 0}, map[string]int{"hand": 55, "polestar": 3})
	want := map[string]string{
		"Details!":    "61284/99/archivum",
		"EllesmereUI": "1/0/link", // the user's link beats the .toc id (fixes a wrong one)
		"Polestar":    "777/0/link",
		"Zipped":      "0/0/",
		"Hand":        "55/0/archivum", // archivum's project beats the .toc, the file is unknown
	}
	if len(got) != len(want) {
		t.Fatalf("got %d addons: %+v", len(got), got)
	}
	for _, g := range got {
		if s := fmt.Sprintf("%d/%d/%s", g.ModID, g.FileID, g.Via); s != want[g.Name] {
			t.Errorf("%s: %s, want %s", g.Name, s, want[g.Name])
		}
		if g.Name == "EllesmereUI" && (len(g.Folders) != 2 || g.Main != "Ellesmere") {
			t.Errorf("EllesmereUI folders %v main %s", g.Folders, g.Main)
		}
	}
}

func TestCheckCache(t *testing.T) {
	var calls atomic.Int32
	fail := atomic.Bool{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if fail.Load() {
			http.Error(w, "no", http.StatusForbidden)
			return
		}
		switch r.URL.Path {
		case "/api/v1/mods/1/files":
			_, _ = w.Write([]byte(`{"data":[{"id":11,"projectId":1,"displayName":"v1.1","dateCreated":"2026-12-01T00:00:00Z","gameVersions":["1.60.1"],"releaseType":1}]}`))
		case "/api/v1/mods/2/files":
			_, _ = w.Write([]byte(`{"data":[{"id":21,"projectId":2,"displayName":"v2","dateCreated":"2026-12-01T00:00:00Z","gameVersions":["12.1.7"],"releaseType":1}]}`))
		case "/api/v1/mods/3/files":
			_, _ = w.Write([]byte(`{"data":[]}`))
		default:
			http.Error(w, "no", http.StatusForbidden)
		}
	}))
	defer srv.Close()
	now := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)
	c := Checker{Files: cffile.Client{BaseURL: srv.URL}, CachePath: filepath.Join(t.TempDir(), "c.json"), Now: func() time.Time { return now }}
	list := []Addon{
		{Name: "A", ModID: 1, FileID: 10},
		{Name: "B", ModID: 2, Version: "1"},
		{Name: "C", ModID: 3},
		{Name: "D", ModID: 4},
		{Name: "E"},
	}
	status := func(rs []Result) string {
		var s []string
		for _, r := range rs {
			s = append(s, r.Name+"="+r.Status)
		}
		return strings.Join(s, " ")
	}
	const want = "A=update B=nofile C=unknown D=unknown E=unlinked"
	rs := c.Check(context.Background(), list, "1.60.1.71139", false, false)
	if got := status(rs); got != want || calls.Load() != 4 {
		t.Fatalf("first check: %s (%d calls)", got, calls.Load())
	}
	// B: no file for this game, C: id without files, E: no project ->
	// suggest a link; D: CurseForge failed (try again), A: fine
	var needs []string
	for _, r := range rs {
		if r.NeedsLink {
			needs = append(needs, r.Name)
		}
	}
	if strings.Join(needs, ",") != "B,C,E" {
		t.Errorf("needs link: %v", needs)
	}
	if rs[0].Latest == nil || rs[0].Latest.DownloadURL != srv.URL+"/api/v1/mods/1/files/11/download" {
		t.Errorf("A latest %+v", rs[0].Latest)
	}
	if rs[2].Err != ErrNoFiles.Error() || !strings.Contains(rs[3].Err, "403") {
		t.Errorf("errors: C %q D %q", rs[2].Err, rs[3].Err)
	}
	// within the TTL: all from the cache, even while CurseForge fails
	fail.Store(true)
	now = now.Add(time.Hour)
	if got := status(c.Check(context.Background(), list, "1.60.1.71139", false, false)); got != want || calls.Load() != 4 {
		t.Fatalf("cached check: %s (%d calls)", got, calls.Load())
	}
	// offline never asks
	if got := status(c.Check(context.Background(), list, "1.60.1.71139", true, true)); got != want || calls.Load() != 4 {
		t.Fatalf("offline check: %s (%d calls)", got, calls.Load())
	}
	// another game version is another cache key: offline = not checked yet
	if rs := c.Check(context.Background(), list, "12.1.7.1", false, true); rs[0].Status != Unknown || rs[0].Err != "" {
		t.Errorf("other version offline: %+v", rs[0])
	}
	// refresh asks again; failures replace the answers
	fail.Store(false)
	now = now.Add(7 * time.Hour) // past the TTL
	if got := status(c.Check(context.Background(), list, "1.60.1.71139", false, false)); got != want || calls.Load() != 8 {
		t.Fatalf("expired check: %s (%d calls)", got, calls.Load())
	}
	// the download link is built from the project + file id, never read
	// from the cache file
	c2 := c
	c2.CachePath = filepath.Join(t.TempDir(), "evil.json")
	cf := cacheFile{Mods: map[string]entry{key(1, "1.60"): {Checked: now, Latest: &File{ID: 99, DownloadURL: "https://evil.example/x.zip"}}}}
	c2.save(cf, now)
	if rs := c2.Check(context.Background(), list[:1], "1.60.1.71139", false, true); rs[0].Latest == nil || rs[0].Latest.DownloadURL != srv.URL+"/api/v1/mods/1/files/99/download" {
		t.Errorf("download link from the cache: %+v", rs[0].Latest)
	}
}
