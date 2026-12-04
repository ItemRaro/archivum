package main

import (
	"bytes"
	"strings"
	"testing"

	"shiva.ddns.net/aerona-bot/archivum/internal/addons"
)

// TestPrintAddonChangesParts: missing modules of an addon whose main folder
// is installed print as one "<main> parts: ..." line when the backup's list
// is known; without it (or with the main folder missing too) the old
// "+N more folder(s)" form stays.
func TestPrintAddonChangesParts(t *testing.T) {
	ell := func(f string) addons.Addon {
		return addons.Addon{Folder: f, Version: "10.0", Author: "Ellesmere"}
	}
	backupList := []addons.Addon{ell("EllesmereUI"), ell("EllesmereUIActionBars"), ell("EllesmereUINameplates"), ell("EllesmereUIUnitFrames"),
		{Folder: "Details", Version: "1", Author: "Terciob"}}
	installed := []addons.Addon{ell("EllesmereUI"), ell("EllesmereUIUnitFrames"), {Folder: "Details", Version: "1", Author: "Terciob"}}
	changes, _ := addons.Check(backupList, installed)
	if len(changes) != 2 {
		t.Fatalf("changes = %+v", changes)
	}
	out := func(ctx []addons.Addon) string {
		var b bytes.Buffer
		a := &app{out: &b}
		a.printAddonChanges(changes, ctx)
		return b.String()
	}
	got := out(backupList)
	if !strings.Contains(got, "EllesmereUI parts: EllesmereUIActionBars, EllesmereUINameplates") || strings.Count(got, "\n") != 1 {
		t.Errorf("with context:\n%s", got)
	}
	// No context: the two modules don't name each other, so they stay two
	// plain lines (the 2a1ccdc behavior).
	got = out(nil)
	if strings.Count(got, "\n") != 2 || strings.Contains(got, "parts") {
		t.Errorf("without context:\n%s", got)
	}
	// Main folder missing too: it names the line itself.
	changes, _ = addons.Check(backupList, installed[2:])
	got = out(backupList)
	if !strings.Contains(got, "EllesmereUI +3 more folder(s)") || strings.Contains(got, "parts") {
		t.Errorf("main missing:\n%s", got)
	}
}
