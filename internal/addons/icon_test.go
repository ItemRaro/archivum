package addons

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestIconFile(t *testing.T) {
	dir := t.TempDir()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(os.MkdirAll(filepath.Join(dir, "Syndicator", "Assets"), 0o755))
	must(os.WriteFile(filepath.Join(dir, "Syndicator", "Assets", "logo.tga"), []byte("x"), 0o644))
	must(os.MkdirAll(filepath.Join(dir, "Polestar", "Media", "UI"), 0o755))
	must(os.WriteFile(filepath.Join(dir, "Polestar", "Media", "UI", "Logo.TGA"), []byte("x"), 0o644))
	must(os.WriteFile(filepath.Join(dir, "Polestar", "Media", "UI", "only.blp"), []byte("x"), 0o644))
	must(os.Symlink("/etc/hostname", filepath.Join(dir, "Polestar", "evil.tga")))
	must(os.MkdirAll(filepath.Join(dir, "Chattynator", "Assets"), 0o755))
	must(os.WriteFile(filepath.Join(dir, "Chattynator", "Assets", "Logo.png"), []byte("x"), 0o644))
	must(os.MkdirAll(filepath.Join(dir, "DialogKey", "media"), 0o755))
	must(os.WriteFile(filepath.Join(dir, "DialogKey", "media", "icon.jpeg"), []byte("x"), 0o644))
	must(os.WriteFile(filepath.Join(dir, "DialogKey", "media", "both.png"), []byte("x"), 0o644))
	must(os.WriteFile(filepath.Join(dir, "DialogKey", "media", "both.tga"), []byte("x"), 0o644))
	must(os.WriteFile(filepath.Join(dir, "DialogKey", "media", "doc.txt"), []byte("x"), 0o644))
	cases := map[string]string{
		`Interface\AddOns\Syndicator\Assets\logo.tga`:   filepath.Join(dir, "Syndicator", "Assets", "logo.tga"),
		`Interface\Addons\polestar\media\ui\logo`:       filepath.Join(dir, "Polestar", "Media", "UI", "Logo.TGA"),
		`Interface\AddOns\Polestar\Media\UI\only`:       "", // .blp only
		`Interface\Icons\INV_Misc_Book_09`:              "", // game file
		`Interface\AddOns\..\..\etc\passwd`:             "",
		`Interface\AddOns\Polestar\evil`:                "", // symlink
		`Interface\AddOns\Missing\logo`:                 "",
		``:                                              "",
		`Interface\AddOns\Chattynator\Assets\Logo.png`:  filepath.Join(dir, "Chattynator", "Assets", "Logo.png"),
		`Interface\AddOns\Chattynator\Assets\Logo`:      filepath.Join(dir, "Chattynator", "Assets", "Logo.png"),
		`Interface\Addons\DialogKey_Missing\media\icon`: "",
		`Interface\Addons\DialogKey\media\icon`:         filepath.Join(dir, "DialogKey", "media", "icon.jpeg"),
		`Interface\Addons\DialogKey\media\both`:         filepath.Join(dir, "DialogKey", "media", "both.tga"), // .tga first
		`Interface\Addons\DialogKey\media\doc.txt`:      "",
	}
	for icon, want := range cases {
		if got := IconFile(dir, icon); got != want {
			t.Errorf("IconFile(%q) = %q, want %q", icon, got, want)
		}
	}
}

func TestParseTOCNotesIcon(t *testing.T) {
	a, err := ParseTOC(strings.NewReader("## Title: X\n## Notes: |cff00ff00Shows|r loot\n## IconTexture: Interface\\AddOns\\X\\logo\n"))
	if err != nil {
		t.Fatal(err)
	}
	if a.Notes != "Shows loot" || a.Icon != `Interface\AddOns\X\logo` {
		t.Errorf("notes %q icon %q", a.Notes, a.Icon)
	}
	if got := truncate("ééé", 3); got != "é" {
		t.Errorf("truncate split a character: %q", got)
	}
}
