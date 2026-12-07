package cffile

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestFile(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v1/mods/61284/files/9801507":
			_, _ = w.Write([]byte(`{"data":{"id":9801507,"projectId":61284,"fileName":"Details-1.zip","displayName":"Details 1",
				"dateModified":"2026-11-24T23:01:05.523Z","gameVersions":["1.60.1","12.1.5","Retail","<script>"]}}`))
		case "/api/v1/mods/1/files/2":
			_, _ = w.Write([]byte(`{"data":{"id":3,"projectId":1}}`))
		default:
			http.Error(w, "no", http.StatusForbidden)
		}
	}))
	defer srv.Close()
	c := Client{BaseURL: srv.URL}
	info, err := c.File(context.Background(), 61284, 9801507)
	if err != nil {
		t.Fatal(err)
	}
	if info.FileName != "Details-1.zip" || !info.Updated.Equal(time.Date(2026, 11, 24, 23, 1, 5, 0, time.UTC)) {
		t.Errorf("info = %+v", info)
	}
	if len(info.GameVersions) != 2 || info.GameVersions[0] != "1.60.1" || info.GameVersions[1] != "12.1.5" {
		t.Errorf("versions = %v (only x.y[.z] kept)", info.GameVersions)
	}
	if _, err := c.File(context.Background(), 1, 2); err == nil {
		t.Error("answer for another file accepted")
	}
	if _, err := c.File(context.Background(), 5, 6); err == nil {
		t.Error("HTTP 403 accepted")
	}
	if _, err := c.File(context.Background(), 0, 6); err == nil {
		t.Error("no mod id accepted")
	}
}

func TestCompatible(t *testing.T) {
	cases := []struct {
		versions []string
		build    string
		ok, kn   bool
	}{
		{[]string{"1.60.1", "12.1.5"}, "1.60.1.71139", true, true},  // Forever
		{[]string{"1.60.0"}, "1.60.1.71139", true, true},            // same major.minor
		{[]string{"1.15.9", "12.1.5"}, "1.60.1.71139", false, true}, // Classic Era + Retail only
		{[]string{"12.1.5"}, "12.1.7.12345", true, true},
		{nil, "1.60.1.71139", false, false},
		{[]string{"1.60.1"}, "", false, false},
	}
	for _, c := range cases {
		ok, kn := Compatible(c.versions, c.build)
		if ok != c.ok || kn != c.kn {
			t.Errorf("Compatible(%v, %q) = %v,%v want %v,%v", c.versions, c.build, ok, kn, c.ok, c.kn)
		}
	}
}
