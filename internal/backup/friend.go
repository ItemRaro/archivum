package backup

import (
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"shiva.ddns.net/aerona-bot/archivum/internal/addons"
	"shiva.ddns.net/aerona-bot/archivum/internal/archive"
	"shiva.ddns.net/aerona-bot/archivum/internal/wtf"
)

// Restoring a FRIEND'S backup (Marcus 2026-12-02): someone else's backup
// file, made on another Battle.net account, applied onto this PC's WTF.
// By default only the account-wide addon settings are taken
// (Account/<their account>/SavedVariables/*.lua, mapped onto this PC's
// account folder); on request also Config.wtf and the character folders of
// characters that exist here too (same realm + name). Nothing else of this
// PC's WTF is changed or removed: files are written one by one, never a
// folder swap. The archive is untrusted like every other (archive.List
// limits + paths, wtf.IsGameFile).

// FriendOptions choose what a friend's backup brings.
type FriendOptions struct {
	// To is this PC's account folder (e.g. "300954433#1"); "" = the only
	// one in WTF.
	To string
	// From is the account folder inside the backup; "" = the only one.
	From       string
	Config     bool // also Config.wtf (their graphics, sound, ...)
	Characters bool // also characters that exist here with the same realm + name
	DryRun     bool
	Force      bool // allow a backup of another flavor
}

// FriendResult is the plan (DryRun) or what was written.
type FriendResult struct {
	Manifest *Manifest
	From, To string
	// Files: destination slash paths relative to WTF.
	Files []string
	// Characters taken (realm/name) and the backup's characters that have
	// no match here (skipped).
	Characters, NoMatch []string
	Config              bool
	PreRestore          *Entry
	AddonChanges        []addons.Change
}

// friendSV: a SavedVariables .lua file directly in the account folder.
func friendSV(rest string) bool {
	dir, file := path.Split(rest)
	return dir == "SavedVariables/" && strings.HasSuffix(strings.ToLower(file), ".lua")
}

// RestoreFriend applies parts of a friend's backup file (see FriendOptions).
func (s *Service) RestoreFriend(file string, opt FriendOptions) (*FriendResult, error) {
	m, err := ReadManifest(file)
	if err != nil {
		return nil, err
	}
	if m.Flavor != s.Inst.Flavor && !opt.Force {
		return nil, fmt.Errorf("backup is for %q but this game is %q (use --force to restore anyway)", m.Flavor, s.Inst.Flavor)
	}
	files, err := archive.List(file)
	if err != nil {
		return nil, err
	}
	// Their account folders = what the archive holds under Account/.
	theirs := map[string]bool{}
	for _, f := range files {
		if rel, ok := strings.CutPrefix(f.Name, "WTF/Account/"); ok {
			if acct, rest, ok := strings.Cut(rel, "/"); ok && acct != "SavedVariables" && rest != "" {
				theirs[acct] = true
			}
		}
	}
	from, err := pickAccount(opt.From, theirs, "the backup")
	if err != nil {
		return nil, err
	}
	wtfDir := wtf.Resolve(s.Inst.WTFDir())
	mineList, err := wtf.Accounts(wtfDir)
	if err != nil {
		return nil, err
	}
	mine := map[string]bool{}
	for _, a := range mineList {
		mine[a] = true
	}
	to, err := pickAccount(opt.To, mine, "this PC's WTF")
	if err != nil {
		return nil, err
	}
	// Characters here, by realm/name.
	here := map[string]bool{}
	if opt.Characters {
		chars, err := wtf.Characters(wtfDir)
		if err != nil {
			return nil, err
		}
		for _, c := range chars {
			if c.Account == to {
				here[strings.ToLower(c.ID())] = true
			}
		}
	}

	res := &FriendResult{Manifest: m, From: from, To: to}
	took, missed := map[string]bool{}, map[string]bool{}
	// target maps an archive path to this PC's path ("" = not taken).
	target := func(name string) string {
		rel, ok := strings.CutPrefix(name, "WTF/")
		if !ok || !wtf.IsGameFile(rel) {
			return ""
		}
		if rel == "Config.wtf" {
			if opt.Config {
				return rel
			}
			return ""
		}
		rest, ok := strings.CutPrefix(rel, "Account/"+from+"/")
		if !ok {
			return ""
		}
		if friendSV(rest) {
			return "Account/" + to + "/" + rest
		}
		parts := strings.SplitN(rest, "/", 3)
		if !opt.Characters || len(parts) < 3 || parts[0] == "SavedVariables" {
			return ""
		}
		id := parts[0] + "/" + parts[1]
		if !here[strings.ToLower(id)] {
			missed[id] = true
			return ""
		}
		took[id] = true
		return "Account/" + to + "/" + rest
	}
	for _, f := range files {
		if t := target(f.Name); t != "" {
			res.Files = append(res.Files, t)
			if t == "Config.wtf" {
				res.Config = true
			}
		}
	}
	res.Characters, res.NoMatch = sortedKeys(took), sortedKeys(missed)
	sort.Strings(res.Files)
	if installed, err := addons.Scan(s.Inst.AddOnsDir()); err == nil {
		res.AddonChanges, _ = addons.Check(m.Addons, installed)
	}
	if len(res.Files) == 0 {
		return res, errors.New("nothing in this backup matches what was asked (no addon settings in its account folder?)")
	}
	if opt.DryRun {
		return res, nil
	}
	if st, err := os.Stat(wtfDir); err == nil && st.IsDir() {
		pre, _, err := s.Create(KindPreRestore, "before restoring a friend's backup "+filepath.Base(file), true)
		if err != nil {
			return nil, fmt.Errorf("safety backup failed, nothing was restored: %w", err)
		}
		res.PreRestore = &pre
	}
	if _, err := archive.Extract(file, wtfDir, func(name string) (string, bool) {
		t := target(name)
		return t, t != ""
	}); err != nil {
		return res, err
	}
	return res, nil
}

// pickAccount returns want if it is in have, or the only entry of have.
func pickAccount(want string, have map[string]bool, where string) (string, error) {
	if want != "" {
		if !have[want] {
			return "", fmt.Errorf("account folder %q is not in %s (it has: %s)", want, where, strings.Join(sortedKeys(have), ", "))
		}
		return want, nil
	}
	switch len(have) {
	case 0:
		return "", fmt.Errorf("%s has no account folder (WTF/Account/<account>)", where)
	case 1:
		return sortedKeys(have)[0], nil
	}
	return "", fmt.Errorf("%s has more than one account folder (%s): choose one", where, strings.Join(sortedKeys(have), ", "))
}

func sortedKeys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
