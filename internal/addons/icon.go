package addons

import (
	"os"
	"path/filepath"
	"strings"
)

// IconFile finds the image file of an addon's ## IconTexture inside
// addonsDir (Interface/AddOns). The .toc names it like the game does:
// "Interface\AddOns\<Folder>\<path>", backslashes, any case, usually
// without the extension (then the first of .tga, .png, .jpg, .jpeg that
// exists, like the game). Only .tga/.png/.jpg/.jpeg files are returned
// (the window can show those; .blp and game icons like Interface\Icons\...
// can't be read). "" when there is none. Never leaves addonsDir.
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
	switch strings.ToLower(filepath.Ext(last)) {
	case ".blp":
		return ""
	case ".tga", ".png", ".jpg", ".jpeg":
		return iconPath(addonsDir, rel)
	}
	// no extension (or a dot in the name, not an extension)
	for _, ext := range IconExts {
		rel[len(rel)-1] = last + ext
		if f := iconPath(addonsDir, rel); f != "" {
			return f
		}
	}
	return ""
}

// IconExts are the image types IconFile returns, in the order tried for
// an IconTexture without extension.
var IconExts = []string{".tga", ".png", ".jpg", ".jpeg"}

// iconPath resolves rel (case-insensitive) to a regular file under
// addonsDir, no symlinks, at most 8 MiB.
func iconPath(addonsDir string, rel []string) string {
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
