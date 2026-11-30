package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"

	"shiva.ddns.net/aerona-bot/archivum/internal/gui"
	"shiva.ddns.net/aerona-bot/archivum/internal/i18n"
	"shiva.ddns.net/aerona-bot/archivum/internal/testutil"
)

type guiTest struct {
	t           *testing.T
	g           *gui.GUI
	running     bool
	unsupported bool // proc check not available (e.g. Windows)
}

func newGUITest(t *testing.T, lang string) (*guiTest, string) {
	t.Helper()
	t.Setenv("ARCHIVUM_CONFIG", filepath.Join(t.TempDir(), "config.json"))
	exe := testutil.Game(t)
	cli(t, "add", exe)
	cli(t, "config", "backup-dir", t.TempDir())
	cli(t, "config", "language", lang)
	gt := &guiTest{t: t}
	a := test.NewTempApp(t)
	gt.g = gui.New(a, gui.Backend{
		Run: cliRun,
		Running: func(string) (bool, int, bool) {
			return gt.running, 4242, !gt.unsupported
		},
		LoadConfig: loadConfig,
		Version:    "test",
		Async:      func(f func()) { f() },
	})
	gt.g.Window().Resize(fyne.NewSize(1000, 700))
	return gt, exe
}

// objects returns everything on screen: the window content and the
// overlays (dialogs) on top of it.
func (gt *guiTest) objects() []fyne.CanvasObject {
	c := gt.g.Window().Canvas()
	objs := test.LaidOutObjects(c.Content())
	for _, o := range c.Overlays().List() {
		objs = append(objs, test.LaidOutObjects(o)...)
	}
	return objs
}

func (gt *guiTest) text() string {
	var b strings.Builder
	for _, o := range gt.objects() {
		switch w := o.(type) {
		case *widget.Label:
			b.WriteString(w.Text + "\n")
		case *widget.Button:
			b.WriteString("[" + w.Text + "]\n")
		case *widget.Card:
			b.WriteString(w.Title + "\n")
		case *widget.Check:
			b.WriteString("[x] " + w.Text + "\n")
		}
	}
	return b.String()
}

func (gt *guiTest) has(s string) bool { return strings.Contains(gt.text(), s) }

func (gt *guiTest) mustHave(s string) {
	gt.t.Helper()
	if !gt.has(s) {
		gt.t.Fatalf("screen lacks %q:\n%s", s, gt.text())
	}
}

// tap taps the last button with this text (dialog buttons sit on top).
func (gt *guiTest) tap(label string) {
	gt.t.Helper()
	var hit *widget.Button
	for _, o := range gt.objects() {
		if b, ok := o.(*widget.Button); ok && b.Text == label && b.Visible() {
			hit = b
		}
	}
	if hit == nil {
		gt.t.Fatalf("no button %q on screen:\n%s", label, gt.text())
	}
	test.Tap(hit)
}

func (gt *guiTest) entries() []*widget.Entry {
	var es []*widget.Entry
	for _, o := range gt.objects() {
		if e, ok := o.(*widget.Entry); ok {
			es = append(es, e)
		}
	}
	return es
}

func TestGUIBackupRestoreDelete(t *testing.T) {
	gt, exe := newGUITest(t, "en")
	gt.mustHave("forever")
	gt.mustHave("Backups: 0")
	gt.tap("Open")
	gt.mustHave("No backups yet.")
	gt.mustHave("flavor") // `archivum status` output in the status pane

	// Backup is blocked while the game runs.
	gt.running = true
	gt.tap("Back up now")
	gt.mustHave("Game is running")
	if gt.has("Saved ") {
		t.Fatal("backup ran while the game was running")
	}
	gt.g.Show(gui.PageGame, "forever")
	gt.running = false

	gt.entries()[0].SetText("before raid")
	gt.tap("Back up now")
	gt.mustHave("Saved ")
	gt.mustHave("before raid")
	gt.mustHave("Restore")

	// Change a file, then restore through the preview dialog.
	sv := filepath.Join(filepath.Dir(exe), "WTF/Account/300954433#1/SavedVariables/Auctionator.lua")
	if err := os.WriteFile(sv, []byte("CHANGED"), 0o644); err != nil {
		t.Fatal(err)
	}
	gt.tap("Restore")
	gt.mustHave("Restore now")
	gt.mustHave("Keep this PC's Config.wtf")
	if gt.has("can't tell") {
		t.Fatal("running-check warning shown although the check works")
	}
	gt.tap("Cancel")
	gt.unsupported = true
	gt.tap("Restore")
	gt.mustHave("can't tell on this system whether the game is running")
	gt.tap("Restore now")
	gt.unsupported = false
	if b, err := os.ReadFile(sv); err != nil || string(b) != "AUCTIONATOR_V1" {
		t.Fatalf("restore did not bring the file back: %q %v", b, err)
	}

	// Delete the manual backup (the restore also left an "undo" auto backup).
	before := cli(t, "list")
	gt.g.Show(gui.PageGame, "forever")
	var dels []*widget.Button
	for _, o := range gt.objects() {
		if b, ok := o.(*widget.Button); ok && b.Text == "" && b.Importance == widget.DangerImportance {
			dels = append(dels, b)
		}
	}
	if len(dels) == 0 {
		t.Fatal("no delete buttons")
	}
	test.Tap(dels[len(dels)-1]) // oldest = the manual backup
	gt.mustHave("This cannot be undone")
	gt.tap("Delete")
	gt.mustHave("Deleted ")
	if after := cli(t, "list"); after == before {
		t.Fatalf("list unchanged after delete:\n%s", after)
	}
}

func TestGUILanguageSwitch(t *testing.T) {
	gt, _ := newGUITest(t, "pt-BR")
	if gt.g.Lang() != i18n.PT {
		t.Fatalf("lang = %q", gt.g.Lang())
	}
	gt.mustHave("[Jogos]")
	gt.mustHave("[Configurações]")
	gt.tap(i18n.Name(i18n.PT)) // flag button shows the current language
	gt.mustHave("[Games]")
	gt.mustHave("[" + i18n.Name(i18n.EN) + "]")
	if out := cli(t, "config"); !strings.Contains(out, "language:    en") {
		t.Fatalf("language not saved:\n%s", out)
	}
	gt.tap("Settings")
	gt.mustHave("Registered games")
	gt.tap(i18n.Name(i18n.EN))
	gt.mustHave("Jogos cadastrados") // same page, now in Portuguese
}

func TestGUISettings(t *testing.T) {
	gt, exe := newGUITest(t, "en")
	gt.tap("Settings")
	gt.mustHave(exe)
	gt.tap("Find")
	gt.mustHave("Searched in:")

	// Entries: [0] Wow.exe path, [1] backup dir, [2] keep, [3] keep-auto.
	es := gt.entries()
	if len(es) != 4 {
		t.Fatalf("want 4 entries, got %d", len(es))
	}
	es[0].SetText(exe)
	gt.tap("Find")
	gt.mustHave(`already registered as "forever"`)
	gt.entries()[2].SetText("7")
	gt.tap("Save")
	gt.mustHave("keep = 7")
	if out := cli(t, "config"); !strings.Contains(out, "7 manual") {
		t.Fatalf("keep not saved:\n%s", out)
	}
	gt.tap("Save")
	gt.mustHave("Nothing changed.")

	gt.tap("Forget")
	gt.tap("Forget") // the dialog's confirm button
	gt.mustHave("No game registered yet.")
}
