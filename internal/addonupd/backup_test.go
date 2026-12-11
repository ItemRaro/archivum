package addonupd

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync/atomic"
	"testing"

	"github.com/ItemRaro/archivum/internal/addons"
	"github.com/ItemRaro/archivum/internal/cffile"
)

func TestHasVersion(t *testing.T) {
	for _, c := range []struct {
		s, v string
		want bool
	}{
		{"DialogKey-1.2.63", "1.2.63", true},
		{"DialogKey-v1.2.63.zip", "1.2.63", true},
		{"OpenMap 1.2.63 (WoW Forever)", "1.2.63", true},
		{"DialogKey-1.2.63", "1.2", false},
		{"DialogKey-1.2.63", "2.63", false},
		{"v11.2.0", "1.2.0", false},
		{"1.2.630", "1.2.63", false},
		{"1.2.63.", "1.2.63", true},
	} {
		if got := hasVersion(c.s, c.v); got != c.want {
			t.Errorf("hasVersion(%q, %q) = %v", c.s, c.v, got)
		}
	}
}

// The version in AddOns is compared with the backup's; when they differ,
// the backup's own install record names the exact file, else a file of
// the project with that version in its name (one for this game first).
func TestAttachBackup(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		switch r.URL.Path {
		case "/api/v1/mods/1/files":
			_, _ = w.Write([]byte(`{"data":[
{"id":13,"displayName":"Foo 1.3","dateCreated":"2026-12-03T00:00:00Z","gameVersions":["1.60.1"],"releaseType":1},
{"id":12,"displayName":"Foo 1.2 classic","dateCreated":"2026-12-02T00:00:00Z","gameVersions":["1.15.7"],"releaseType":1},
{"id":11,"displayName":"Foo 1.2","dateCreated":"2026-12-01T00:00:00Z","gameVersions":["1.60.1"],"releaseType":1}]}`))
		default:
			http.Error(w, "no", http.StatusForbidden)
		}
	}))
	defer srv.Close()
	c := Checker{Files: cffile.Client{BaseURL: srv.URL}, CachePath: filepath.Join(t.TempDir(), "c.json")}
	const build = "1.60.1.71139"
	installed := []Addon{
		{Name: "Foo", Main: "Foo", Version: "1.3", ModID: 1},
		{Name: "Bar", Main: "Bar", Version: "2.0", ModID: 2},
		{Name: "Same", Main: "Same", Version: "v5"},
		{Name: "New", Main: "New", Version: "1"},
		{Name: "Gone", Main: "Gone", Version: "3", ModID: 9},
	}
	rs := c.Check(context.Background(), installed, build, false, false)
	backupList := []addons.Addon{
		{Folder: "Foo", Version: "1.2"},
		{Folder: "Bar", Version: "1.0", Source: &addons.Source{Kind: addons.SourceCurseForge, ModID: 2, FileID: 77, FileName: "Bar-1.0.zip"}},
		{Folder: "same", Version: "5"},
		{Folder: "Gone", Version: "2.9"},
	}
	before := calls.Load()
	c.AttachBackup(context.Background(), rs, "b.tar.gz", backupList, build, true)
	if calls.Load() != before {
		t.Fatal("offline AttachBackup asked CurseForge")
	}
	by := map[string]*BackupVersion{}
	for _, r := range rs {
		by[r.Name] = r.Backup
	}
	if b := by["Foo"]; b == nil || !b.Listed || b.Same || b.Version != "1.2" || b.File == nil || b.File.ID != 11 ||
		b.File.DownloadURL != srv.URL+"/api/v1/mods/1/files/11/download" {
		t.Errorf("Foo: %+v %+v", b, b.File)
	}
	if b := by["Bar"]; b == nil || b.File == nil || b.File.ID != 77 || b.File.Name != "Bar-1.0.zip" ||
		b.File.DownloadURL != srv.URL+"/api/v1/mods/2/files/77/download" {
		t.Errorf("Bar (exact file from the backup's record): %+v", b)
	}
	if b := by["Same"]; b == nil || !b.Same || b.File != nil {
		t.Errorf("Same: %+v", b)
	}
	if b := by["New"]; b == nil || b.Listed || b.Same {
		t.Errorf("New (not in the backup): %+v", b)
	}
	if b := by["Gone"]; b == nil || b.Same || b.File != nil {
		t.Errorf("Gone (project fails): %+v", b)
	}
	// an addon the backup lists but that isn't installed: asks once
	f := c.FindBackupFile(context.Background(), addons.Addon{Folder: "Foo", Version: "1.2", CurseID: 1}, 0, build)
	if f == nil || f.ID != 11 {
		t.Errorf("FindBackupFile: %+v", f)
	}
}
