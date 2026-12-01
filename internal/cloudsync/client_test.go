package cloudsync

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNormalizeServer(t *testing.T) {
	good := map[string]string{
		"https://sync.example.com/":      "https://sync.example.com",
		" https://h.example:8443/acs ":   "https://h.example:8443/acs",
		"http://localhost:18443":         "http://localhost:18443",
		"http://127.0.0.1:18443/":        "http://127.0.0.1:18443",
		"http://[::1]:9":                 "http://[::1]:9",
		"HTTPS://Sync.Example.com/path/": "https://Sync.Example.com/path",
	}
	for in, want := range good {
		got, err := NormalizeServer(in)
		if err != nil || got != want {
			t.Errorf("NormalizeServer(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, in := range []string{"", "sync.example.com", "http://example.com", "http://10.0.0.1",
		"ftp://x", "https://u:p@x.example", "https://x.example/?a=1", "https://x.example/#f", "file:///etc"} {
		if got, err := NormalizeServer(in); err == nil {
			t.Errorf("NormalizeServer(%q) = %q, want error", in, got)
		}
	}
}

// fakeServer implements just enough of the API to sign up, in and out.
type fakeServer struct {
	kdf              KDF
	auth, wrapped    []byte
	recAuth, recWrap []byte
	loggedOut        bool
}

func (f *fakeServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	reply := func(code int, v any) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(code)
		_ = json.NewEncoder(w).Encode(v)
	}
	var in struct {
		Username   string `json:"username"`
		KDF        KDF    `json:"kdf"`
		Auth       []byte `json:"auth_key"`
		Wrapped    []byte `json:"wrapped_key"`
		RecAuth    []byte `json:"recovery_auth_key"`
		RecWrapped []byte `json:"recovery_key"`
	}
	if r.Body != nil {
		_ = json.NewDecoder(r.Body).Decode(&in)
	}
	session := map[string]any{"token": "tok", "device_id": "d_1", "user_id": "u_1",
		"username": in.Username, "wrapped_key": f.wrapped, "kdf": f.kdf}
	switch r.URL.Path {
	case "/api/v1/info":
		reply(200, map[string]any{"api": 1, "envelope_magic": Magic, "registration": "open"})
	case "/api/v1/register":
		f.kdf, f.auth, f.wrapped, f.recAuth, f.recWrap = in.KDF, in.Auth, in.Wrapped, in.RecAuth, in.RecWrapped
		session["wrapped_key"] = f.wrapped
		reply(201, session)
	case "/api/v1/prelogin":
		reply(200, map[string]any{"kdf": f.kdf})
	case "/api/v1/login":
		if !bytes.Equal(in.Auth, f.auth) {
			reply(401, map[string]string{"error": "invalid_credentials", "message": "wrong username or password"})
			return
		}
		reply(200, session)
	case "/api/v1/logout":
		if r.Header.Get("Authorization") != "Bearer tok" {
			reply(401, map[string]string{"error": "unauthorized"})
			return
		}
		f.loggedOut = true
		w.WriteHeader(http.StatusNoContent)
	case "/api/v1/big":
		reply(200, strings.Repeat("x", maxJSON+10))
	default:
		http.NotFound(w, r)
	}
}

func TestSignUpInOut(t *testing.T) {
	f := &fakeServer{}
	srv := httptest.NewServer(f)
	defer srv.Close()
	ctx := context.Background()
	c, err := NewClient(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.Info(ctx); err != nil {
		t.Fatal(err)
	}
	s, rec, err := c.SignUp(ctx, "alice", "correct horse", "", "", "pc")
	if err != nil {
		t.Fatal(err)
	}
	if s.Token != "tok" || len(s.DataKey) != keyLen {
		t.Fatalf("session %+v", s)
	}
	if err := f.kdf.Check(); err != nil {
		t.Fatalf("sign-up sent weak kdf: %v", err)
	}
	// The recovery key printed to the user opens the recovery-wrapped data key.
	secret, err := ParseRecovery(strings.ToLower(rec))
	if err != nil {
		t.Fatal(err)
	}
	rk, err := RecoveryKeys(secret)
	if err != nil {
		t.Fatal(err)
	}
	if dk, err := UnwrapDataKey(rk.KEK, f.recWrap); err != nil || !bytes.Equal(dk, s.DataKey) {
		t.Fatalf("recovery key does not open the data key: %v", err)
	}
	if bytes.Equal(rk.Auth, f.auth) {
		t.Fatal("recovery auth key equals password auth key")
	}

	c2, _ := NewClient(srv.URL)
	if _, err := c2.SignIn(ctx, "alice", "wrong", "pc2"); !IsCode(err, "invalid_credentials") {
		t.Fatalf("wrong password: %v", err)
	}
	s2, err := c2.SignIn(ctx, "alice", "correct horse", "pc2")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(s2.DataKey, s.DataKey) {
		t.Fatal("sign-in returned another data key")
	}
	if err := c2.SignOut(ctx); err != nil || !f.loggedOut {
		t.Fatalf("sign out: %v", err)
	}
	var big string
	if err := c2.do(ctx, http.MethodGet, "/big", nil, &big); err == nil {
		t.Fatal("oversized answer accepted")
	}
}

func TestSignInRefusesHostileKDF(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"kdf": KDF{Alg: "argon2id", Salt: make([]byte, 16),
			Time: 3, MemKiB: 64 << 20, Threads: 4}})
	}))
	defer srv.Close()
	c, _ := NewClient(srv.URL)
	if _, err := c.SignIn(context.Background(), "alice", "pw", "pc"); err == nil || !strings.Contains(err.Error(), "out of range") {
		t.Fatalf("64 GiB argon2 accepted: %v", err)
	}
}

func TestSessionFile(t *testing.T) {
	p := filepath.Join(t.TempDir(), "sub", "cloudsync.json")
	if _, err := LoadSession(p); !errors.Is(err, ErrNoSession) {
		t.Fatalf("missing: %v", err)
	}
	s := &Session{Server: "https://x.example", Username: "alice", Token: "t", DataKey: make([]byte, keyLen)}
	if err := SaveSession(p, s); err != nil {
		t.Fatal(err)
	}
	if fi, err := os.Stat(p); err != nil || (fi.Mode().Perm()&0o077 != 0 && os.PathSeparator == '/') {
		t.Fatalf("mode: %v %v", fi.Mode(), err)
	}
	got, err := LoadSession(p)
	if err != nil || got.Username != "alice" {
		t.Fatalf("load: %+v %v", got, err)
	}
	if err := os.WriteFile(p, []byte(`{"token":"t","data_key":"AAAA"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadSession(p); err == nil {
		t.Fatal("short data key accepted")
	}
	if err := RemoveSession(p); err != nil {
		t.Fatal(err)
	}
	if err := RemoveSession(p); err != nil {
		t.Fatalf("second remove: %v", err)
	}
	if left, _ := filepath.Glob(filepath.Join(filepath.Dir(p), ".cloudsync-*")); len(left) != 0 {
		t.Fatalf("temp files left: %v", left)
	}
}
