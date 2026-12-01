// Package gameinstall detects a World of Warcraft installation from the path
// of its executable. WoW only ships Windows binaries, so on Linux it always
// runs through Wine/Proton and the user points us at a Wow*.exe inside a
// flavor directory such as "_retail_" or "_forever_".
package gameinstall

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// Install describes one registered game flavor on this machine.
type Install struct {
	Name      string `json:"name"`                // user-facing key, e.g. "forever"
	Exe       string `json:"exe"`                 // absolute path to Wow*.exe
	Flavor    string `json:"flavor"`              // detected flavor, e.g. "forever"
	Product   string `json:"product,omitempty"`   // Blizzard product code, e.g. "wowf"
	Version   string `json:"version,omitempty"`   // game build at registration time
	BattleTag string `json:"battletag,omitempty"` // optional label, e.g. "Name#1234"
	// Launcher is the user's own command that opens the game's launcher;
	// empty = auto-detect (internal/launch).
	Launcher []string `json:"launcher,omitempty"`
}

// FlavorDir is the directory holding the exe, WTF/ and Interface/.
func (i Install) FlavorDir() string { return filepath.Dir(i.Exe) }

// GameRoot is the "World of Warcraft" directory holding .build.info.
func (i Install) GameRoot() string { return filepath.Dir(i.FlavorDir()) }

// WTFDir is the game's configuration directory.
func (i Install) WTFDir() string { return filepath.Join(i.FlavorDir(), "WTF") }

// AddOnsDir is where addon folders live.
func (i Install) AddOnsDir() string { return filepath.Join(i.FlavorDir(), "Interface", "AddOns") }

// productFlavor maps Blizzard product codes (from .build.info) to flavor names.
var productFlavor = map[string]string{
	"wow":                 "retail",
	"wowt":                "ptr",
	"wowxptr":             "xptr",
	"wow_beta":            "beta",
	"wow_classic":         "classic",
	"wow_classic_ptr":     "classic_ptr",
	"wow_classic_beta":    "classic_beta",
	"wow_classic_era":     "classic_era",
	"wow_classic_era_ptr": "classic_era_ptr",
	"wowf":                "forever",
}

// dirProduct maps flavor directory names to the product code expected in
// .build.info, used to pick the right row when several flavors share a root.
var dirProduct = map[string]string{
	"_retail_":          "wow",
	"_ptr_":             "wowt",
	"_xptr_":            "wowxptr",
	"_beta_":            "wow_beta",
	"_classic_":         "wow_classic",
	"_classic_ptr_":     "wow_classic_ptr",
	"_classic_beta_":    "wow_classic_beta",
	"_classic_era_":     "wow_classic_era",
	"_classic_era_ptr_": "wow_classic_era_ptr",
	"_forever_":         "wowf",
}

// Detect inspects exe and returns an Install with Flavor/Product/Version
// filled in. Name defaults to the flavor. flavorOverride, when non-empty,
// wins over detection.
func Detect(exe, flavorOverride string) (Install, error) {
	abs, err := filepath.Abs(exe)
	if err != nil {
		return Install{}, err
	}
	st, err := os.Stat(abs)
	if err != nil {
		return Install{}, fmt.Errorf("cannot read executable: %w", err)
	}
	if st.IsDir() || !strings.EqualFold(filepath.Ext(abs), ".exe") {
		return Install{}, fmt.Errorf("%s is not a .exe file", abs)
	}
	inst := Install{Exe: abs}
	dirName := filepath.Base(inst.FlavorDir())

	rows, err := readBuildInfo(filepath.Join(inst.GameRoot(), ".build.info"))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return Install{}, err
	}
	row := pickRow(rows, dirProduct[strings.ToLower(dirName)])
	if row != nil {
		inst.Product = row["Product"]
		inst.Version = row["Version"]
		inst.Flavor = productFlavor[inst.Product]
	}
	if inst.Flavor == "" {
		inst.Flavor = sanitizeFlavor(strings.Trim(dirName, "_"))
	}
	if flavorOverride != "" {
		inst.Flavor = sanitizeFlavor(flavorOverride)
	}
	if inst.Flavor == "" {
		return Install{}, errors.New("could not detect the game flavor; pass --flavor")
	}
	inst.Name = inst.Flavor
	return inst, nil
}

func pickRow(rows []map[string]string, expected string) map[string]string {
	if expected != "" {
		// A known flavor folder only takes its own product's row: with
		// _retail_ next to _forever_ and a .build.info listing only wowf,
		// _retail_ must not be reported as "forever".
		for _, r := range rows {
			if r["Product"] == expected {
				return r
			}
		}
		return nil
	}
	if len(rows) == 1 {
		return rows[0]
	}
	return nil
}

func sanitizeFlavor(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9', r == '_':
			b.WriteRune(r)
		case r == '-' || r == ' ':
			b.WriteRune('_')
		}
	}
	return strings.Trim(b.String(), "_")
}

func readBuildInfo(path string) (rows []map[string]string, err error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, f.Close()) }()
	return ParseBuildInfo(f)
}

// ParseBuildInfo parses Blizzard's pipe-separated .build.info. The header
// row looks like "Branch!STRING:0|Active!DEC:1|...".
func ParseBuildInfo(r io.Reader) ([]map[string]string, error) {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 64*1024), 1024*1024)
	var header []string
	var rows []map[string]string
	for sc.Scan() {
		line := strings.TrimRight(sc.Text(), "\r")
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		cols := strings.Split(line, "|")
		if header == nil {
			for _, c := range cols {
				name, _, _ := strings.Cut(c, "!")
				header = append(header, name)
			}
			continue
		}
		row := map[string]string{}
		for i, c := range cols {
			if i < len(header) {
				row[header[i]] = c
			}
		}
		if a, ok := row["Active"]; ok && a != "1" {
			continue
		}
		rows = append(rows, row)
	}
	return rows, sc.Err()
}
