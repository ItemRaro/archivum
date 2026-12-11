package addonupd

import (
	"context"
	"strconv"
	"strings"

	"github.com/ItemRaro/archivum/internal/addons"
	"github.com/ItemRaro/archivum/internal/cffile"
)

// AttachBackup compares each installed addon of rs (its version is always
// the one in the AddOns folder) with the addon list of a backup (name =
// the backup's file name): the version the backup lists and, when the two
// differ, the CurseForge file that holds the backup's version, so the user
// can match the backup instead of updating. offline = cached answers only.
func (c Checker) AttachBackup(ctx context.Context, rs []Result, name string, list []addons.Addon, build string, offline bool) {
	byFolder := map[string]addons.Addon{}
	for _, a := range list {
		byFolder[strings.ToLower(a.Folder)] = a
	}
	cache := c.load()
	for i := range rs {
		r := &rs[i]
		bv := &BackupVersion{Backup: name}
		b, ok := byFolder[strings.ToLower(r.Main)]
		if ok {
			bv.Listed = true
			bv.Version = addons.CleanTitle(b.Version)
			bv.Same = normVersion(b.Version) == normVersion(r.Version)
			if !bv.Same {
				bv.File = c.backupFile(ctx, cache, r.ModID, b, build, offline)
			}
		}
		r.Backup = bv
	}
}

// FindBackupFile finds the CurseForge file of a backup's addon entry b
// (an addon the backup lists but that isn't installed, say). mod is the
// project when known otherwise (a link), 0 = from the entry itself.
// It may ask CurseForge (one request).
func (c Checker) FindBackupFile(ctx context.Context, b addons.Addon, mod int, build string) *File {
	return c.backupFile(ctx, c.load(), mod, b, build, false)
}

// backupFile: the backup's own install record (exact file) first, else a
// file of the project whose name carries the backup's version.
func (c Checker) backupFile(ctx context.Context, cache cacheFile, mod int, b addons.Addon, build string, offline bool) *File {
	if s := b.Source; s != nil && s.Kind == addons.SourceCurseForge && s.ModID > 0 && s.FileID > 0 {
		name := s.FileName
		if name == "" {
			name = "file " + strconv.Itoa(s.FileID)
		}
		return &File{ID: s.FileID, Name: name, FileName: s.FileName, Versions: s.GameVersions,
			DownloadURL: c.Files.DownloadURL(s.ModID, s.FileID)}
	}
	if mod <= 0 {
		mod = b.CurseID
	}
	v := normVersion(b.Version)
	if mod <= 0 || len(v) < 2 {
		return nil
	}
	files := cache.Mods[key(mod, majorMinor(build))].Files
	if len(files) == 0 && !offline {
		got, err := c.Files.Files(ctx, mod, cffile.MaxFiles)
		if err != nil {
			return nil
		}
		files = compact(got)
	}
	// a file made for this game first, then any
	for _, fit := range []bool{true, false} {
		for _, f := range files {
			if ok, _ := cffile.Compatible(f.Versions, build); fit && !ok {
				continue
			}
			if hasVersion(f.Name, v) || hasVersion(strings.TrimSuffix(f.FileName, ".zip"), v) {
				f.DownloadURL = c.Files.DownloadURL(mod, f.ID)
				return &f
			}
		}
	}
	return nil
}

// hasVersion: s contains version v as a whole version ("1.2" is not in
// "1.2.63" nor in "11.2").
func hasVersion(s, v string) bool {
	s = strings.ToLower(s)
	for from := 0; ; {
		i := strings.Index(s[from:], v)
		if i < 0 {
			return false
		}
		i += from
		end := i + len(v)
		if !numberBefore(s, i) && !numberAfter(s, end) {
			return true
		}
		from = i + 1
	}
}

// numberBefore: s[:i] ends with a digit or "<digit>." (the match would be
// the tail of a longer version).
func numberBefore(s string, i int) bool {
	switch {
	case i == 0:
		return false
	case isDigit(s[i-1]):
		return true
	}
	return s[i-1] == '.' && i >= 2 && isDigit(s[i-2])
}

// numberAfter: s[end:] starts with a digit or ".<digit>".
func numberAfter(s string, end int) bool {
	switch {
	case end == len(s):
		return false
	case isDigit(s[end]):
		return true
	}
	return s[end] == '.' && end+1 < len(s) && isDigit(s[end+1])
}

func isDigit(b byte) bool { return b >= '0' && b <= '9' }
