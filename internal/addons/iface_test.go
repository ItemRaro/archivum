package addons

import (
	"strings"
	"testing"
)

func TestInterfaceFits(t *testing.T) {
	for _, c := range []struct {
		values    []string
		build     string
		ok, known bool
	}{
		{[]string{"16001"}, "1.60.1.71139", true, true},
		{[]string{"16000"}, "1.60.3.80000", true, true}, // patch doesn't matter
		{[]string{"120000, 120001, 16001"}, "1.60.1.71139", true, true},
		{[]string{"11508"}, "1.60.1.71139", false, true}, // Classic Era
		{[]string{"11508", "20506"}, "1.60.1.71139", false, true},
		{[]string{"11508", "16001"}, "1.60.1.71139", true, true}, // a second .toc fits
		{[]string{"110205"}, "11.2.5.63000", true, true},
		{[]string{"110105"}, "11.2.5.63000", false, true},
		{[]string{"11200"}, "1.12.1.5875", true, true},
		{nil, "1.60.1.71139", false, false},
		{[]string{"", "abc", "-1", "99999999"}, "1.60.1.71139", false, false},
		{[]string{"16001"}, "", false, false},
		{[]string{"16001"}, "1", false, false},
		{[]string{"16001"}, "x.60", false, false},
	} {
		ok, known := InterfaceFits(c.values, c.build)
		if ok != c.ok || known != c.known {
			t.Errorf("InterfaceFits(%q, %q) = %v, %v; want %v, %v", c.values, c.build, ok, known, c.ok, c.known)
		}
	}
	if got := strings.Join(InterfaceList([]string{"11508, 20506", "11508", "x", "16001"}), ","); got != "11508,20506,16001" {
		t.Errorf("InterfaceList = %s", got)
	}
}
