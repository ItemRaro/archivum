package addons

import (
	"strings"
	"time"
)

// Source kinds: how archivum installed an addon folder.
const (
	SourceZip        = "zip"        // a .zip file the user picked
	SourceCurseForge = "curseforge" // a CurseForge download link (or curseforge:// link)
)

// Source records how archivum installed an addon folder. Folders archivum
// didn't install (copied by hand, another addon manager) have none. It is
// kept in WTF/archivum/addons.json, so it travels with backups and sync.
type Source struct {
	Kind      string    `json:"kind"`              // SourceZip | SourceCurseForge
	File      string    `json:"file,omitempty"`    // zip file name
	Link      string    `json:"link,omitempty"`    // download link (CurseForge)
	ModID     int       `json:"mod_id,omitempty"`  // CurseForge addon (project) id
	FileID    int       `json:"file_id,omitempty"` // CurseForge file id
	SHA256    string    `json:"sha256,omitempty"`  // of the installed zip
	Installed time.Time `json:"installed"`
	// What CurseForge tells about the file (empty when it couldn't be
	// read): file name, its date, the game versions it is made for.
	FileName     string   `json:"file_name,omitempty"`
	Updated      string   `json:"updated,omitempty"` // RFC 3339, UTC
	GameVersions []string `json:"game_versions,omitempty"`
	// InstalledFor is the game it went into: "<flavor> <build>".
	InstalledFor string `json:"installed_for,omitempty"`
	// Page is the CurseForge page (by project id). Image and Summary come
	// with the CurseForge API (not used yet); the fields keep their place.
	Page    string `json:"page,omitempty"`
	Image   string `json:"image,omitempty"`
	Summary string `json:"summary,omitempty"`
}

// Same reports whether two records describe the same install (the time
// left out), so installing the same zip again doesn't rewrite addons.json.
func (s *Source) Same(o *Source) bool {
	if s == nil || o == nil {
		return s == o
	}
	return s.Kind == o.Kind && s.File == o.File && s.Link == o.Link &&
		s.ModID == o.ModID && s.FileID == o.FileID && s.SHA256 == o.SHA256
}

// CarrySources copies the install records of prev onto a fresh scan. A
// record stays only while the folder still holds the version archivum
// installed: an addon updated by hand or by another tool loses it.
func CarrySources(scan, prev []Addon) {
	old := map[string]Addon{}
	for _, a := range prev {
		if a.Source != nil {
			old[strings.ToLower(a.Folder)] = a
		}
	}
	for i := range scan {
		if p, ok := old[strings.ToLower(scan[i].Folder)]; ok && p.Version == scan[i].Version {
			src := *p.Source
			scan[i].Source = &src
		}
	}
}

// SetSource marks folders (case-insensitive) as installed from src. A
// folder that already carries the same record keeps its old time.
func SetSource(list []Addon, folders []string, src Source) {
	want := map[string]bool{}
	for _, f := range folders {
		want[strings.ToLower(f)] = true
	}
	for i := range list {
		if !want[strings.ToLower(list[i].Folder)] {
			continue
		}
		if list[i].Source.Same(&src) {
			continue
		}
		s := src
		list[i].Source = &s
	}
}
