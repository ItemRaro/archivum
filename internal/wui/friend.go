package wui

import (
	"errors"
	"path/filepath"
)

// Restoring a friend's backup in the window. The file comes ONLY from the
// system file dialog (PickFriendBackup): JS never hands a path to Go, the
// chosen path stays here and later calls just refer to it.

// FriendPick is the file the user chose ("" name = cancelled).
type FriendPick struct {
	Name string `json:"name"`
}

// PickFriendBackup asks for a backup file (.tar.gz) with the system dialog
// and remembers it for FriendRestore.
func (a *App) PickFriendBackup() (FriendPick, error) {
	if a.host == nil {
		return FriendPick{}, errors.New("no window")
	}
	p, err := a.host.OpenFile(a.t("friend_browse"), "*.tar.gz")
	if err != nil || p == "" {
		return FriendPick{}, err
	}
	a.setFriendFile(p)
	return FriendPick{Name: filepath.Base(p)}, nil
}

func (a *App) setFriendFile(p string) {
	a.mu.Lock()
	a.friendFile = p
	a.mu.Unlock()
}

// FriendRestore previews (dryRun) or applies the chosen friend's backup on
// game: by default only the account-wide addon settings; config adds their
// Config.wtf, chars the characters that exist here too.
func (a *App) FriendRestore(game string, config, chars, dryRun bool) Result {
	a.mu.Lock()
	file := a.friendFile
	a.mu.Unlock()
	if file == "" {
		return Result{Err: a.t("friend_none")}
	}
	svc, err := a.service(game)
	if err != nil {
		return result("", err)
	}
	if msg := a.blocked(svc, "blocked_restore"); msg != "" {
		return Result{Err: msg}
	}
	args := []string{"restore-friend", "-g", svc.Inst.Name, file}
	if config {
		args = append(args, "--config")
	}
	if chars {
		args = append(args, "--characters")
	}
	if dryRun {
		args = append(args, "--dry-run")
	} else {
		args = append(args, "--yes")
	}
	return result(a.b.Run(args...))
}
