package wui

import (
	"errors"
	"strings"
	"testing"

	"github.com/ItemRaro/archivum/internal/config"
)

// fakeHost records what the bound methods ask from the toolkit.
type fakeHost struct {
	auto     bool
	setErr   error
	relabels int
	notes    []string
	file     string // what OpenFile "chooses"
	save     string // what SaveFile "chooses"
	saveName string // the name SaveFile was offered
	quits    int
	notices  []Notice
	shows    int
}

func (h *fakeHost) Quit()                                   { h.quits++ }
func (h *fakeHost) OpenURL(string) error                    { return nil }
func (h *fakeHost) OpenFile(string, string) (string, error) { return h.file, nil }
func (h *fakeHost) OpenDir(string) (string, error)          { return "", nil }
func (h *fakeHost) SaveFile(_, name string) (string, error) {
	h.saveName = name
	return h.save, nil
}
func (h *fakeHost) LangChanged() { h.relabels++ }
func (h *fakeHost) Notify(n Notice) error {
	h.notes = append(h.notes, n.Title+": "+n.Body)
	h.notices = append(h.notices, n)
	return nil
}
func (h *fakeHost) ShowWindow() { h.shows++ }
func (h *fakeHost) Autostart() (bool, string, error) {
	if h.auto {
		return true, "/home/u/.config/autostart/archivum.desktop", nil
	}
	return false, "", nil
}
func (h *fakeHost) SetAutostart(on bool) error {
	if h.setErr != nil {
		return h.setErr
	}
	h.auto = on
	return nil
}

func testApp(t *testing.T) (*App, *[]string) {
	t.Helper()
	var calls []string
	a := New(Backend{
		Run:        func(args ...string) (string, error) { calls = append(calls, strings.Join(args, " ")); return "", nil },
		LoadConfig: func() (*config.Config, error) { return &config.Config{}, nil },
		Locale:     "en_US.UTF-8",
	})
	return a, &calls
}

func TestAutostartWithoutHost(t *testing.T) {
	a, _ := testApp(t)
	if info := a.Autostart(); info.Supported || info.Enabled {
		t.Fatalf("no host must mean unsupported: %+v", info)
	}
	if r := a.SetAutostart(true); r.Err == "" {
		t.Fatal("SetAutostart without a host must fail")
	}
}

func TestAutostartToggle(t *testing.T) {
	a, _ := testApp(t)
	h := &fakeHost{}
	a.host = h
	if info := a.Autostart(); !info.Supported || info.Enabled {
		t.Fatalf("start state: %+v", info)
	}
	r := a.SetAutostart(true)
	if r.Err != "" || !strings.Contains(r.Out, "archivum.desktop") {
		t.Fatalf("enable: %+v", r)
	}
	if info := a.Autostart(); !info.Enabled || info.Where == "" {
		t.Fatalf("after enable: %+v", info)
	}
	if r := a.SetAutostart(false); r.Err != "" || h.auto {
		t.Fatalf("disable: %+v auto=%v", r, h.auto)
	}
	h.setErr = errors.New("read-only home")
	if r := a.SetAutostart(true); r.Err != "read-only home" {
		t.Fatalf("error not passed on: %+v", r)
	}
}

func TestSetLangRelabelsTray(t *testing.T) {
	a, calls := testApp(t)
	h := &fakeHost{}
	a.host = h
	if r := a.SetLang("pt-BR"); r.Err != "" {
		t.Fatal(r.Err)
	}
	if h.relabels != 1 {
		t.Fatalf("tray relabel calls = %d, want 1", h.relabels)
	}
	if got := a.t("tray_quit"); got != "Sair" {
		t.Fatalf("tray label after switch = %q", got)
	}
	if len(*calls) != 1 || (*calls)[0] != "config language pt-BR" {
		t.Fatalf("config not saved: %v", *calls)
	}
	if r := a.SetLang("xx"); r.Err == "" || h.relabels != 1 {
		t.Fatalf("bad language must not relabel: %+v %d", r, h.relabels)
	}
}
