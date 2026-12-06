package addons

import (
	"os"
	"path/filepath"
	"strings"
)

// IconFile finds the image file of an addon's ## IconTexture inside
// addonsDir (Interface/AddOns). The .toc names it like the game does:
// "Interface\AddOns\<Folder>\<path>", backslashes, any case, usually
// without the extension. Only .tga files are returned (the window can
// show those; .blp and game icons like Interface\Icons\... can't be
// read). "" when there is none. Never leaves addonsDir.
func IconFile(addonsDir, icon string) string {
	parts := strings.FieldsFunc(icon, func(r rune) bool { return r == '\\' || r == '/' })
	if len(parts) < 4 || !strings.EqualFold(parts[0], "Interface") || !strings.EqualFold(parts[1], "AddOns") {
		return ""
	}
	rel := parts[2:]
	for _, p := range rel {
		if p == "." || p == ".." || strings.ContainsAny(p, ":\x00") {
			return ""
		}
	}
	last := rel[len(rel)-1]
	ext := strings.ToLower(filepath.Ext(last))
	if ext != "" && ext != ".tga" && ext != ".blp" {
		ext = "" // a dot in the name, not an extension
	}
	switch ext {
	case ".blp":
		return ""
	case "":
		rel[len(rel)-1] = last + ".tga"
	}
	dir := addonsDir
	for i, p := range rel {
		name := findFold(dir, p)
		if name == "" {
			return ""
		}
		dir = filepath.Join(dir, name)
		if i < len(rel)-1 {
			if st, err := os.Lstat(dir); err != nil || !st.IsDir() {
				return ""
			}
		}
	}
	if st, err := os.Lstat(dir); err != nil || !st.Mode().IsRegular() || st.Size() > 8<<20 {
		return ""
	}
	return dir
}

// findFold returns the entry of dir named like name, ignoring case (WoW
// paths are case-insensitive; Linux file systems aren't).
func findFold(dir, name string) string {
	if _, err := os.Lstat(filepath.Join(dir, name)); err == nil {
		return name
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return ""
	}
	for _, e := range entries {
		if strings.EqualFold(e.Name(), name) {
			return e.Name()
		}
	}
	return ""
}
