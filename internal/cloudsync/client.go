package cloudsync

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// DefaultServer is used when the user doesn't pick one.
const DefaultServer = "https://sync.archivum.occuria.com.br"

// NormalizeServer checks a server URL: https, or http only for this
// machine (self-hosting tests). Returns scheme://host[:port][/path] without
// a trailing slash.
func NormalizeServer(raw string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return "", fmt.Errorf("%q is not a server address like https://sync.example.com", raw)
	}
	switch u.Scheme {
	case "https":
	case "http":
		h := u.Hostname()
		if ip := net.ParseIP(h); h != "localhost" && (ip == nil || !ip.IsLoopback()) {
			return "", errors.New("plain http is only allowed for localhost; use https")
		}
	default:
		return "", fmt.Errorf("%q: use an https:// address", raw)
	}
	return strings.TrimRight(u.Scheme+"://"+u.Host+u.EscapedPath(), "/"), nil
}

// APIError is an error answer of the server.
type APIError struct {
	Status     int
	Code       string `json:"error"`
	Message    string `json:"message"`
	RetryAfter string
}

func (e *APIError) Error() string {
	msg := e.Message
	if msg == "" {
		msg = http.StatusText(e.Status)
	}
	if e.RetryAfter != "" {
		msg += " (retry after " + e.RetryAfter + " s)"
	}
	return fmt.Sprintf("server: %s [%s]", msg, e.Code)
}

// IsCode reports whether err is an APIError with that code.
func IsCode(err error, code string) bool {
	var e *APIError
	return errors.As(err, &e) && e.Code == code
}

// Client talks to one server. Token is empty until signed in.
type Client struct {
	Server string // normalized, see NormalizeServer
	Token  string
	HTTP   *http.Client
}

// NewClient returns a client with sane timeouts.
func NewClient(server string) (*Client, error) {
	s, err := NormalizeServer(server)
	if err != nil {
		return nil, err
	}
	return &Client{Server: s, HTTP: &http.Client{Timeout: 60 * time.Second}}, nil
}

const maxJSON = 1 << 20

// do sends a JSON request (in may be nil) and decodes a JSON answer into
// out (may be nil). Answers are size-limited: the server is not trusted.
func (c *Client) do(ctx context.Context, method, path string, in, out any) (err error) {
	var body io.Reader
	if in != nil {
		b, err := json.Marshal(in)
		if err != nil {
			return err
		}
		body = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.Server+"/api/v1"+path, body)
	if err != nil {
		return err
	}
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if c.Token != "" {
		req.Header.Set("Authorization", "Bearer "+c.Token)
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, resp.Body.Close()) }()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxJSON+1))
	if err != nil {
		return err
	}
	if len(raw) > maxJSON {
		return errors.New("server answer too large")
	}
	if resp.StatusCode >= 300 {
		e := &APIError{Status: resp.StatusCode, RetryAfter: resp.Header.Get("Retry-After")}
		if json.Unmarshal(raw, e) != nil || e.Code == "" {
			e.Code = "http_" + fmt.Sprint(resp.StatusCode)
		}
		return e
	}
	if out == nil || resp.StatusCode == http.StatusNoContent {
		return nil
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return fmt.Errorf("bad server answer: %w", err)
	}
	return nil
}

// raw sends a request with an optional raw body and returns the response
// of a 2xx answer; the caller closes its body. Error answers are turned
// into an APIError (size-limited).
func (c *Client) raw(ctx context.Context, method, path string, body io.Reader, size int64, hdr map[string]string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, method, c.Server+"/api/v1"+path, body)
	if err != nil {
		return nil, err
	}
	if body != nil {
		req.ContentLength = size
		req.Header.Set("Content-Type", "application/octet-stream")
	}
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	if c.Token != "" {
		req.Header.Set("Authorization", "Bearer "+c.Token)
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 300 {
		return resp, nil
	}
	raw, rerr := io.ReadAll(io.LimitReader(resp.Body, maxJSON))
	e := &APIError{Status: resp.StatusCode, RetryAfter: resp.Header.Get("Retry-After")}
	if json.Unmarshal(raw, e) != nil || e.Code == "" {
		e.Code = "http_" + fmt.Sprint(resp.StatusCode)
	}
	return nil, errors.Join(e, rerr, resp.Body.Close())
}

// Info is GET /info.
type Info struct {
	Server        string `json:"server"`
	Version       string `json:"version"`
	API           int    `json:"api"`
	Registration  string `json:"registration"` // open, invite, closed
	MaxBackupSize int64  `json:"max_backup_size"`
	EnvelopeMagic string `json:"envelope_magic"`
}

// Info asks the server what it is.
func (c *Client) Info(ctx context.Context) (Info, error) {
	var i Info
	if err := c.do(ctx, http.MethodGet, "/info", nil, &i); err != nil {
		return i, err
	}
	if i.API != 1 || i.EnvelopeMagic != Magic {
		return i, fmt.Errorf("not an archivum-cloudsync server with API 1 (api %d)", i.API)
	}
	return i, nil
}

type wireSession struct {
	Token      string `json:"token"`
	DeviceID   string `json:"device_id"`
	UserID     string `json:"user_id"`
	Username   string `json:"username"`
	WrappedKey []byte `json:"wrapped_key"`
	KDF        KDF    `json:"kdf"`
}

// Session is what this machine keeps after signing in (0600 file). The
// password is never stored; the data key is, so backups can be encrypted
// and decrypted without asking for the password every time.
type Session struct {
	Server   string    `json:"server"`
	Username string    `json:"username"`
	UserID   string    `json:"user_id"`
	DeviceID string    `json:"device_id"`
	Token    string    `json:"token"`
	DataKey  []byte    `json:"data_key"`
	Since    time.Time `json:"since"`
	// Manifest is the highest manifest counter seen; an older manifest
	// from the server is refused (rollback protection).
	Manifest uint64 `json:"manifest_counter,omitempty"`
}

func (c *Client) session(w wireSession, kek []byte) (*Session, error) {
	if w.Token == "" {
		return nil, errors.New("server sent no session token")
	}
	dk, err := UnwrapDataKey(kek, w.WrappedKey)
	if err != nil {
		return nil, fmt.Errorf("data key: %w", err)
	}
	c.Token = w.Token
	return &Session{Server: c.Server, Username: w.Username, UserID: w.UserID, DeviceID: w.DeviceID,
		Token: w.Token, DataKey: dk, Since: time.Now().UTC()}, nil
}

// SignUp creates an account. It returns the session and the recovery key
// text, which must be shown to the user exactly once.
func (c *Client) SignUp(ctx context.Context, username, password, email, invite, device string) (*Session, string, error) {
	kdf, err := NewKDF()
	if err != nil {
		return nil, "", err
	}
	keys, err := DeriveKeys(password, kdf)
	if err != nil {
		return nil, "", err
	}
	dataKey, err := NewSecret()
	if err != nil {
		return nil, "", err
	}
	wrapped, err := WrapDataKey(keys.KEK, dataKey)
	if err != nil {
		return nil, "", err
	}
	rec, err := NewSecret()
	if err != nil {
		return nil, "", err
	}
	rk, err := RecoveryKeys(rec)
	if err != nil {
		return nil, "", err
	}
	recWrapped, err := WrapDataKey(rk.KEK, dataKey)
	if err != nil {
		return nil, "", err
	}
	req := map[string]any{"username": username, "email": email, "invite": invite, "device_name": device,
		"kdf": kdf, "auth_key": keys.Auth, "wrapped_key": wrapped,
		"recovery_auth_key": rk.Auth, "recovery_key": recWrapped}
	var w wireSession
	if err := c.do(ctx, http.MethodPost, "/register", req, &w); err != nil {
		return nil, "", err
	}
	s, err := c.session(w, keys.KEK)
	if err != nil {
		return nil, "", err
	}
	return s, FormatRecovery(rec), nil
}

// SignIn signs in with username + password (prelogin, derive, login).
func (c *Client) SignIn(ctx context.Context, username, password, device string) (*Session, error) {
	var pre struct {
		KDF KDF `json:"kdf"`
	}
	if err := c.do(ctx, http.MethodPost, "/prelogin", map[string]string{"username": username}, &pre); err != nil {
		return nil, err
	}
	keys, err := DeriveKeys(password, pre.KDF)
	if err != nil {
		return nil, err
	}
	var w wireSession
	if err := c.do(ctx, http.MethodPost, "/login", map[string]any{"username": username, "auth_key": keys.Auth, "device_name": device}, &w); err != nil {
		return nil, err
	}
	return c.session(w, keys.KEK)
}

// SignOut ends this device's token on the server.
func (c *Client) SignOut(ctx context.Context) error {
	return c.do(ctx, http.MethodPost, "/logout", nil, nil)
}

// Account is GET /account.
type Account struct {
	UserID     string    `json:"user_id"`
	Username   string    `json:"username"`
	Email      string    `json:"email"`
	Created    time.Time `json:"created"`
	QuotaBytes int64     `json:"quota_bytes"`
	UsedBytes  int64     `json:"used_bytes"`
	Backups    int       `json:"backups"`
	DeviceID   string    `json:"device_id"`
}

// Account returns the signed-in account.
func (c *Client) Account(ctx context.Context) (Account, error) {
	var a Account
	return a, c.do(ctx, http.MethodGet, "/account", nil, &a)
}

// Device is one signed-in device.
type Device struct {
	ID       string    `json:"id"`
	Name     string    `json:"name"`
	Created  time.Time `json:"created"`
	LastUsed time.Time `json:"last_used"`
	LastIP   string    `json:"last_ip"`
	Current  bool      `json:"current"`
}

// Devices lists the account's devices.
func (c *Client) Devices(ctx context.Context) ([]Device, error) {
	var r struct {
		Devices []Device `json:"devices"`
	}
	return r.Devices, c.do(ctx, http.MethodGet, "/devices", nil, &r)
}

// RemoveDevice signs a device out.
func (c *Client) RemoveDevice(ctx context.Context, id string) error {
	if id == "" || strings.ContainsAny(id, "/?#%") {
		return fmt.Errorf("bad device id %q", id)
	}
	return c.do(ctx, http.MethodDelete, "/devices/"+url.PathEscape(id), nil, nil)
}

// RenameDevice renames one of the account's sessions (PATCH
// /devices/{id}, archivum-cloudsync 0.3.0+). Older servers answer 404
// not_found for the unknown endpoint, like for an unknown id.
func (c *Client) RenameDevice(ctx context.Context, id, name string) error {
	if id == "" || strings.ContainsAny(id, "/?#%") {
		return fmt.Errorf("bad device id %q", id)
	}
	return c.do(ctx, http.MethodPatch, "/devices/"+url.PathEscape(id), map[string]string{"name": name}, nil)
}

// ---- local session file ---------------------------------------------------

// ErrNoSession means this machine is not signed in.
var ErrNoSession = errors.New("not signed in to a cloudsync server")

// LoadSession reads the session file.
func LoadSession(path string) (*Session, error) {
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, ErrNoSession
	}
	if err != nil {
		return nil, err
	}
	var s Session
	if err := json.Unmarshal(b, &s); err != nil || s.Token == "" || len(s.DataKey) != keyLen {
		return nil, fmt.Errorf("%s is damaged; sign in again", path)
	}
	return &s, nil
}

// SaveSession writes the session file with mode 0600 (atomic rename).
func SaveSession(path string, s *Session) (err error) {
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".cloudsync-*.json")
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, os.Remove(f.Name()))
		}
	}()
	if err := f.Chmod(0o600); err != nil {
		return errors.Join(err, f.Close())
	}
	if _, err := f.Write(b); err != nil {
		return errors.Join(err, f.Close())
	}
	if err := f.Sync(); err != nil {
		return errors.Join(err, f.Close())
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}

// RemoveSession deletes the session file (missing is fine).
func RemoveSession(path string) error {
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}
