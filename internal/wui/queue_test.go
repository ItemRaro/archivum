package wui

import (
	"testing"

	"github.com/ItemRaro/archivum/internal/addonqueue"
)

// The Queue page titles follow the window's language; history records
// from before 0.10 (no title kept) show the CLI's English label.
func TestQueueLabel(t *testing.T) {
	pt := &App{lang: "pt-BR"}
	en := &App{lang: "en"}
	it := addonqueue.Item{Kind: addonqueue.KindUpdate, Title: "DialogKey", From: "1.2.62", To: "1.2.63"}
	if got, want := pt.queueItem(it).Label, "Atualizar DialogKey 1.2.62 -> 1.2.63"; got != want {
		t.Errorf("pt-BR label = %q, want %q", got, want)
	}
	if got, want := en.queueItem(it).Label, it.Label(); got != want {
		t.Errorf("en label = %q, want the CLI label %q", got, want)
	}
	backup := addonqueue.Item{Kind: addonqueue.KindBackup, Title: "OpenMap", From: "v0.8.17", To: "v0.8.15"}
	if got, want := pt.queueItem(backup).Label, "Igualar ao backup: OpenMap v0.8.17 -> v0.8.15"; got != want {
		t.Errorf("pt-BR backup label = %q, want %q", got, want)
	}
	if got := pt.queueLabel(addonqueue.KindUpdate, "", "", "", "Update X 1 -> 2"); got != "Update X 1 -> 2" {
		t.Errorf("old record label = %q", got)
	}
}
