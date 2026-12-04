// Package cloudsynctest is a small in-memory stand-in for an
// archivum-cloudsync server (one account), for tests. It stores what the
// client sends and checks the auth key and bearer token; it does no crypto,
// which is the point: everything secret is derived on the client.
package cloudsynctest

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"time"
)

// Server is the fake. Fields are read by tests after the calls.
type Server struct {
	*httptest.Server
	mu         sync.Mutex
	KDF        json.RawMessage
	Auth       []byte
	Wrapped    []byte
	RecAuth    []byte
	RecWrapped []byte
	Username   string
	Devices    map[string]string // token -> device id
	Names      map[string]string // device id -> name
	LoggedOut  int
	// NoRename makes the fake answer like a server before
	// archivum-cloudsync 0.3.0 (no PATCH /devices/{id}).
	NoRename bool
	// Sync: sealed manifest + its version, sealed backups by id.
	Manifest    []byte
	ManifestVer int
	Blobs       map[string][]byte
	n           int
}

// New starts the fake; Close it when done.
func New() *Server {
	f := &Server{Devices: map[string]string{}, Names: map[string]string{}, Blobs: map[string][]byte{}}
	f.Server = httptest.NewServer(http.HandlerFunc(f.serve))
	return f
}

func reply(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func fail(w http.ResponseWriter, code int, c, msg string) {
	reply(w, code, map[string]string{"error": c, "message": msg})
}

func (f *Server) serve(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var in struct {
		Username   string          `json:"username"`
		Device     string          `json:"device_name"`
		KDF        json.RawMessage `json:"kdf"`
		Auth       []byte          `json:"auth_key"`
		Wrapped    []byte          `json:"wrapped_key"`
		RecAuth    []byte          `json:"recovery_auth_key"`
		RecWrapped []byte          `json:"recovery_key"`
		Invite     string          `json:"invite"`
		Name       string          `json:"name"`
	}
	var body []byte
	if r.Header.Get("Content-Type") == "application/octet-stream" {
		body, _ = io.ReadAll(r.Body)
	} else {
		_ = json.NewDecoder(r.Body).Decode(&in)
	}
	token := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	dev, authed := f.Devices[token]
	session := func(code int) {
		f.n++
		tok := "tok" + string(rune('a'+f.n))
		id := "d_" + string(rune('a'+f.n))
		f.Devices[tok], f.Names[id] = id, in.Device
		reply(w, code, map[string]any{"token": tok, "device_id": id, "user_id": "u_1",
			"username": f.Username, "wrapped_key": f.Wrapped, "kdf": f.KDF})
	}
	switch p := r.URL.Path; {
	case p == "/api/v1/info":
		reply(w, 200, map[string]any{"api": 1, "envelope_magic": "ARCVENC1", "registration": "invite"})
	case p == "/api/v1/register":
		if in.Invite != "good-invite" {
			fail(w, 403, "invite_required", "an invite code is required to register on this server")
			return
		}
		f.Username, f.KDF, f.Auth, f.Wrapped, f.RecAuth, f.RecWrapped = in.Username, in.KDF, in.Auth, in.Wrapped, in.RecAuth, in.RecWrapped
		session(201)
	case p == "/api/v1/prelogin":
		reply(w, 200, map[string]any{"kdf": f.KDF})
	case p == "/api/v1/login":
		if in.Username != f.Username || f.Auth == nil || !bytes.Equal(in.Auth, f.Auth) {
			fail(w, 401, "invalid_credentials", "wrong username or password")
			return
		}
		session(200)
	case !authed:
		fail(w, 401, "unauthorized", "sign in first")
	case p == "/api/v1/logout":
		delete(f.Devices, token)
		f.LoggedOut++
		w.WriteHeader(http.StatusNoContent)
	case p == "/api/v1/account":
		reply(w, 200, map[string]any{"user_id": "u_1", "username": f.Username, "quota_bytes": 1 << 30,
			"used_bytes": 0, "backups": 0, "device_id": dev})
	case p == "/api/v1/devices":
		var ds []map[string]any
		for _, id := range f.Devices {
			ds = append(ds, map[string]any{"id": id, "name": f.Names[id], "last_used": time.Now().UTC(), "current": id == dev})
		}
		reply(w, 200, map[string]any{"devices": ds})
	case strings.HasPrefix(p, "/api/v1/devices/") && r.Method == http.MethodDelete:
		id := strings.TrimPrefix(p, "/api/v1/devices/")
		for tok, d := range f.Devices {
			if d == id {
				delete(f.Devices, tok)
				w.WriteHeader(http.StatusNoContent)
				return
			}
		}
		fail(w, 404, "not_found", "no such device")
	case strings.HasPrefix(p, "/api/v1/devices/") && r.Method == http.MethodPatch && !f.NoRename:
		id := strings.TrimPrefix(p, "/api/v1/devices/")
		name := strings.TrimSpace(in.Name)
		if name == "" || len(name) > 64 {
			fail(w, 400, "bad_request", "bad name")
			return
		}
		for _, d := range f.Devices {
			if d == id {
				f.Names[id] = name
				w.WriteHeader(http.StatusNoContent)
				return
			}
		}
		fail(w, 404, "not_found", "no such device")
	case p == "/api/v1/manifest" && r.Method == http.MethodGet:
		w.Header().Set("ETag", fmt.Sprintf(`"v%d"`, f.ManifestVer))
		if f.ManifestVer == 0 {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		_, _ = w.Write(f.Manifest)
	case p == "/api/v1/manifest" && r.Method == http.MethodPut:
		if r.Header.Get("If-Match") != fmt.Sprintf(`"v%d"`, f.ManifestVer) {
			fail(w, 412, "conflict", "another device wrote first")
			return
		}
		f.ManifestVer++
		f.Manifest = body
		w.Header().Set("ETag", fmt.Sprintf(`"v%d"`, f.ManifestVer))
		w.WriteHeader(http.StatusNoContent)
	case p == "/api/v1/backups" && r.Method == http.MethodPost:
		f.n++
		id := fmt.Sprintf("b_%d", f.n)
		f.Blobs[id] = body
		reply(w, 201, map[string]any{"id": id})
	case strings.HasPrefix(p, "/api/v1/backups/"):
		id := strings.TrimPrefix(p, "/api/v1/backups/")
		b, ok := f.Blobs[id]
		switch {
		case !ok:
			fail(w, 404, "not_found", "no such backup")
		case r.Method == http.MethodDelete:
			delete(f.Blobs, id)
			w.WriteHeader(http.StatusNoContent)
		default:
			_, _ = w.Write(b)
		}
	default:
		fail(w, 404, "not_found", "not found")
	}
}
