package backup

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// TestPruneRetentionDays: with Days set the keep counts are a floor
// (never fewer than the newest N per kind, even after a long break) and
// only backups older than Days go; without Days the counts are a cap.
func TestPruneRetentionDays(t *testing.T) {
	s := newService(t)
	now := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	if err := os.MkdirAll(s.Dir(), 0o755); err != nil {
		t.Fatal(err)
	}
	mk := func(daysAgo int, kind string) string {
		n := Name{Flavor: s.Inst.Flavor, Time: now.Add(-time.Duration(daysAgo) * 24 * time.Hour), Kind: kind}
		if err := os.WriteFile(filepath.Join(s.Dir(), n.String()), nil, 0o644); err != nil {
			t.Fatal(err)
		}
		return n.String()
	}
	// manual: 100, 50, 40, 5, 1 days old; auto: 90, 80, 2 days old.
	m100, m50, m40 := mk(100, KindManual), mk(50, KindManual), mk(40, KindManual)
	mk(5, KindManual)
	mk(1, KindManual)
	a90, a80 := mk(90, KindExit), mk(80, KindExit)
	mk(2, KindExit)

	names := func(es []Entry) map[string]bool {
		m := map[string]bool{}
		for _, e := range es {
			m[filepath.Base(e.Path)] = true
		}
		return m
	}
	check := func(r Retention, want ...string) {
		t.Helper()
		got, err := s.Prune(r, true)
		if err != nil {
			t.Fatal(err)
		}
		g := names(got)
		if len(g) != len(want) {
			t.Fatalf("%+v dropped %v, want %v", r, g, want)
		}
		for _, w := range want {
			if !g[w] {
				t.Fatalf("%+v dropped %v, want %v", r, g, want)
			}
		}
	}
	// Cap: only the newest 2 manual / 1 auto stay, whatever their age.
	check(Retention{KeepManual: 2, KeepAuto: 1, Now: now}, m100, m50, m40, a90, a80)
	// 30 days, floor 2/1: the old ones beyond the floor go.
	check(Retention{KeepManual: 2, KeepAuto: 1, Days: 30, Now: now}, m100, m50, m40, a90, a80)
	// 45 days: the 40-day-old manual and nothing newer stays.
	check(Retention{KeepManual: 2, KeepAuto: 1, Days: 45, Now: now}, m100, m50, a90, a80)
	// 85 days: the floor is not the limit any more, age is.
	check(Retention{KeepManual: 1, KeepAuto: 1, Days: 85, Now: now}, m100, a90)
	// Long break: every backup is old, the floor still keeps the newest N.
	later := now.Add(400 * 24 * time.Hour)
	check(Retention{KeepManual: 3, KeepAuto: 2, Days: 30, Now: later}, m100, m50, a90)
	// A floor of 10 keeps everything.
	check(Retention{KeepManual: 10, KeepAuto: 10, Days: 1, Now: later})

	// Really deleting.
	if _, err := s.Prune(Retention{KeepManual: 2, KeepAuto: 1, Days: 45, Now: now}, false); err != nil {
		t.Fatal(err)
	}
	left, _ := s.List()
	if len(left) != 4 {
		t.Fatalf("left %d backups", len(left))
	}
}
