// Package testutil builds fake WoW installs for tests.
package testutil

import (
	"os"
	"path/filepath"
	"testing"
)

// BuildInfo mirrors the real header format of .build.info.
const BuildInfo = "Branch!STRING:0|Active!DEC:1|Build Key!HEX:16|Version!STRING:0|Product!STRING:0\n" +
	"us|1|7a16decda3672d84db0d34d0784fda98|1.60.1.71139|wowf\n"

// Write creates files (slash paths relative to root) with the given content.
func Write(t testing.TB, root string, files map[string]string) {
	t.Helper()
	for rel, content := range files {
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// Game creates "<tmp>/World of Warcraft/_forever_" with a realistic WTF and
// two addons, returning the path to Wow.exe.
func Game(t testing.TB) string {
	t.Helper()
	root := filepath.Join(t.TempDir(), "World of Warcraft")
	Write(t, root, map[string]string{
		".build.info":              BuildInfo,
		"_forever_/Wow.exe":        "MZ",
		"_forever_/WTF/Config.wtf": "SET graphicsQuality \"0\"\r\nSET portal \"US\"\r\n",
		"_forever_/WTF/SavedVariables/Blizzard_Console.lua":                                  "x=1",
		"_forever_/WTF/Account/SavedVariables/Blizzard_SavedSets.lua":                        "x=1",
		"_forever_/WTF/Account/300954433#1/bindings-cache.wtf":                               "bind",
		"_forever_/WTF/Account/300954433#1/macros-cache.txt":                                 "macros",
		"_forever_/WTF/Account/300954433#1/SavedVariables/Auctionator.lua":                   "AUCTIONATOR_V1",
		"_forever_/WTF/Account/300954433#1/SavedVariables/Baganator.lua":                     "BAGANATOR_V1",
		"_forever_/WTF/Account/300954433#1/91/Lylleen-Cappin/AddOns.txt":                     "Auctionator: enabled",
		"_forever_/WTF/Account/300954433#1/91/Lylleen-Cappin/SavedVariables/Auctionator.lua": "CHAR_AUCT_V1",
		"_forever_/WTF/Account/300954433#1/91/Eark-Delf/AddOns.txt":                          "Baganator: enabled",
		"_forever_/Interface/AddOns/Auctionator/Auctionator.toc":                             "## Interface: 16001\r\n## Title: |cff00ff00Auctionator|r\r\n## Version: 354\r\n## X-Curse-Project-ID: 21500\r\n",
		"_forever_/Interface/AddOns/Baganator/Baganator_Mainline.toc":                        "\ufeff## Title: Baganator\n## Version: 1.2\n",
		"_forever_/Interface/AddOns/Blizzard_Foo/Blizzard_Foo.toc":                           "## Title: Foo\n",
	})
	return filepath.Join(root, "_forever_", "Wow.exe")
}
