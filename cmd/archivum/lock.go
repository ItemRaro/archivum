package main

import (
	"errors"

	"github.com/ItemRaro/archivum/internal/backup"
	"github.com/ItemRaro/archivum/internal/wtflock"
)

// lockGame takes the game's WTF lock (WTF/archivum/archivum.lock) for op,
// so two archivum processes never write the same WTF / AddOns at once (the
// tray app's game-exit routine and a terminal command, say). Use:
//
//	unlock, err := a.lockGame(s, "backup")
//	if err != nil { return err }
//	defer unlock(&err)
//
// unlock joins a failed release into *err. Nested commands of the same
// run (sync -> restore) reuse the held lock.
func (a *app) lockGame(s *backup.Service, op string) (func(*error), error) {
	key := wtflock.Path(s.Inst.WTFDir())
	if a.locks[key] {
		return func(*error) {}, nil
	}
	l, err := wtflock.Acquire(s.Inst.WTFDir(), op)
	if err != nil {
		return nil, err
	}
	if l == nil { // no WTF folder yet: nothing to lock
		return func(*error) {}, nil
	}
	if l.Stale != "" {
		a.printf("note: %s.\n", l.Stale)
	}
	if a.locks == nil {
		a.locks = map[string]bool{}
	}
	a.locks[key] = true
	return func(err *error) {
		delete(a.locks, key)
		if rerr := l.Release(); rerr != nil {
			*err = errors.Join(*err, rerr)
		}
	}, nil
}
