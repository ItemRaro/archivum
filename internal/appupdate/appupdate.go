// Package appupdate checks for and installs new archivum releases from the
// public update server (the selfupdate service, GET
// /updates/v1/archivum/latest). It needs no token. The server's answer
// names the asset's size and SHA-256; the downloaded file must match both
// before it replaces the running binary, and files are only taken from the
// same host as the update URL (https, or plain http to a loopback address
// for tests).
package appupdate

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// DefaultURL is the public update endpoint for archivum (same one the
// installer uses). ARCHIVUM_UPDATES_URL overrides it; empty = off.
const DefaultURL = "https://releases.archivum.occuria.com.br/updates/v1/archivum"

// EnvURL names the environment variable that overrides DefaultURL.
const EnvURL = "ARCHIVUM_UPDATES_URL"

// MaxBinary caps one downloaded binary; release binaries are ~20-40 MB.
const MaxBinary = 200 << 20

// maxManifest caps the /latest answer.
const maxManifest = 64 << 10

// ErrOff is returned when updates are switched off (empty URL).
var ErrOff = errors.New("update checks are off (" + EnvURL + " is set to an empty value)")

// ErrNoAsset is returned when the release has no binary for this platform.
var ErrNoAsset = errors.New("the release has no binary for this platform")

// URL returns the update URL: the environment override if set, else the
// default. "" means updates are off.
func URL() string {
	if v, ok := os.LookupEnv(EnvURL); ok {
		return strings.TrimSpace(v)
	}
	return DefaultURL
}

// AssetName is the release asset for GOOS/GOARCH ("" if there is none:
// releases are linux-amd64 and windows-amd64 only).
func AssetName(goos, goarch string) string {
	if goarch != "amd64" {
		return ""
	}
	switch goos {
	case "linux":
		return "archivum-linux-amd64"
	case "windows":
		return "archivum-windows-amd64.exe"
	}
	return ""
}

// Asset is one file of a release as the server lists it.
type Asset struct {
	Name   string `json:"name"`
	Size   int64  `json:"size"`
	SHA256 string `json:"sha256"`
	URL    string `json:"url"`
}

// Release is the server's /latest answer.
type Release struct {
	App        string  `json:"app"`
	Version    string  `json:"version"`
	Tag        string  `json:"tag"`
	ReleasedAt string  `json:"released_at"`
	Assets     []Asset `json:"assets"`
}

// Info is the result of a check.
type Info struct {
	Current  string // this binary's version ("dev" for source builds)
	Latest   string // newest release on the server
	Released string // its release time, as the server gave it
	Newer    bool   // Latest > Current (never true for dev builds)
	DevBuild bool   // Current isn't a release version
	Asset    *Asset // this platform's binary, nil if none
	base     *url.URL
}

var (
	// X.Y.Z with an optional pre-release: -alpha, -beta, -rc, each with an
	// optional .N (0.6.0-beta, 0.6.0-beta.2). Source builds carry
	// "-dev+<commit>" and never match.
	versionRe = regexp.MustCompile(`^([0-9]{1,6})\.([0-9]{1,6})\.([0-9]{1,6})(?:-(alpha|beta|rc)(?:\.([0-9]{1,6}))?)?$`)
	shaRe     = regexp.MustCompile(`^[0-9a-f]{64}$`)
)

// Version is a parsed release version.
type Version struct {
	Core [3]int // X.Y.Z
	Pre  int    // 0 = final release; 1 alpha, 2 beta, 3 rc
	N    int    // the .N after the pre-release (0 when absent)
}

var preRank = map[string]int{"alpha": 1, "beta": 2, "rc": 3}

// Parse reads "X.Y.Z" or "X.Y.Z-beta[.N]" (also -alpha, -rc); an optional
// leading v is accepted.
func Parse(v string) (Version, bool) {
	var p Version
	m := versionRe.FindStringSubmatch(strings.TrimPrefix(strings.TrimSpace(v), "v"))
	if m == nil {
		return p, false
	}
	for i := range p.Core {
		n, err := strconv.Atoi(m[i+1])
		if err != nil {
			return p, false
		}
		p.Core[i] = n
	}
	if m[4] != "" {
		p.Pre = preRank[m[4]]
		if m[5] != "" {
			n, err := strconv.Atoi(m[5])
			if err != nil {
				return p, false
			}
			p.N = n
		}
	}
	return p, true
}

// Compare returns -1, 0 or +1 (semver order: a pre-release comes before
// its final release; alpha < beta < rc; beta < beta.1 < beta.2).
func (a Version) Compare(b Version) int {
	for i := range a.Core {
		if a.Core[i] != b.Core[i] {
			return cmpInt(a.Core[i], b.Core[i])
		}
	}
	if a.Pre != b.Pre {
		switch {
		case a.Pre == 0:
			return 1
		case b.Pre == 0:
			return -1
		}
		return cmpInt(a.Pre, b.Pre)
	}
	return cmpInt(a.N, b.N)
}

func cmpInt(a, b int) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}

// Newer reports whether version a is newer than b (both release versions).
func Newer(a, b string) bool {
	pa, oka := Parse(a)
	pb, okb := Parse(b)
	return oka && okb && pa.Compare(pb) > 0
}

// Client talks to the update server.
type Client struct {
	URL     string       // update URL, e.g. DefaultURL
	HTTP    *http.Client // nil = a client with a timeout and checked redirects
	GOOS    string       // "" = runtime.GOOS
	GOARCH  string       // "" = runtime.GOARCH
	Timeout time.Duration
}

func (c *Client) base() (*url.URL, error) {
	if strings.TrimSpace(c.URL) == "" {
		return nil, ErrOff
	}
	u, err := url.Parse(strings.TrimRight(strings.TrimSpace(c.URL), "/"))
	if err != nil {
		return nil, fmt.Errorf("bad update URL %q: %w", c.URL, err)
	}
	if err := allowed(u); err != nil {
		return nil, fmt.Errorf("bad update URL %q: %w", c.URL, err)
	}
	return u, nil
}

// allowed: https anywhere, plain http only to loopback; no user info.
func allowed(u *url.URL) error {
	if u.User != nil {
		return errors.New("user info in the URL")
	}
	if u.Hostname() == "" {
		return errors.New("no host")
	}
	switch u.Scheme {
	case "https":
		return nil
	case "http":
		host := u.Hostname()
		if host == "localhost" {
			return nil
		}
		if ip := net.ParseIP(host); ip != nil && ip.IsLoopback() {
			return nil
		}
		return errors.New("plain http is only allowed to this computer (use https)")
	}
	return fmt.Errorf("scheme %q not allowed", u.Scheme)
}

func sameHost(a, b *url.URL) bool {
	return a.Scheme == b.Scheme && strings.EqualFold(a.Host, b.Host)
}

func (c *Client) client(base *url.URL) *http.Client {
	if c.HTTP != nil {
		return c.HTTP
	}
	t := c.Timeout
	if t == 0 {
		t = 10 * time.Minute
	}
	return &http.Client{
		Timeout: t,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 5 {
				return errors.New("too many redirects")
			}
			if !sameHost(req.URL, base) {
				return fmt.Errorf("redirect to another host refused: %s", req.URL.Redacted())
			}
			return nil
		},
	}
}

func (c *Client) goos() string {
	if c.GOOS != "" {
		return c.GOOS
	}
	return runtime.GOOS
}

func (c *Client) goarch() string {
	if c.GOARCH != "" {
		return c.GOARCH
	}
	return runtime.GOARCH
}

// Check asks the server for the newest release and compares it with
// current.
func (c *Client) Check(ctx context.Context, current string) (*Info, error) {
	base, err := c.base()
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base.String()+"/latest", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	resp, err := c.client(base).Do(req)
	if err != nil {
		return nil, fmt.Errorf("update server: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxManifest+1))
	if err != nil {
		return nil, fmt.Errorf("update server: %w", err)
	}
	if len(body) > maxManifest {
		return nil, errors.New("update server: answer too large")
	}
	if resp.StatusCode != http.StatusOK {
		var e struct {
			Error string `json:"error"`
		}
		if json.Unmarshal(body, &e) == nil && e.Error != "" {
			return nil, fmt.Errorf("update server: %s (HTTP %d)", e.Error, resp.StatusCode)
		}
		return nil, fmt.Errorf("update server: HTTP %d", resp.StatusCode)
	}
	var r Release
	if err := json.Unmarshal(body, &r); err != nil {
		return nil, fmt.Errorf("update server: bad answer: %w", err)
	}
	if _, ok := Parse(r.Version); !ok || strings.HasPrefix(r.Version, "v") {
		return nil, fmt.Errorf("update server: bad version %q", r.Version)
	}
	info := &Info{Current: current, Latest: r.Version, Released: r.ReleasedAt, base: base}
	_, release := Parse(current)
	info.DevBuild = !release
	info.Newer = release && Newer(r.Version, current)
	want := AssetName(c.goos(), c.goarch())
	for i := range r.Assets {
		a := r.Assets[i]
		if want == "" || a.Name != want {
			continue
		}
		if a.Size <= 0 || a.Size > MaxBinary || !shaRe.MatchString(a.SHA256) {
			return nil, fmt.Errorf("update server: bad entry for %s", a.Name)
		}
		info.Asset = &a
		break
	}
	return info, nil
}

// fileURL resolves the asset URL and refuses other hosts.
func (info *Info) fileURL() (*url.URL, error) {
	if info.Asset == nil {
		return nil, ErrNoAsset
	}
	ref, err := url.Parse(info.Asset.URL)
	if err != nil {
		return nil, fmt.Errorf("bad asset URL: %w", err)
	}
	u := info.base.ResolveReference(ref)
	if !sameHost(u, info.base) {
		return nil, fmt.Errorf("asset on another host refused: %s", u.Redacted())
	}
	return u, nil
}

// Download fetches this platform's binary into dir (a new temp file,
// mode 0755 once verified) and checks size + SHA-256. Nothing is left
// behind on errors; after success the caller owns the file.
func (c *Client) Download(ctx context.Context, info *Info, dir string) (string, error) {
	u, err := info.fileURL()
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return "", err
	}
	resp, err := c.client(info.base).Do(req)
	if err != nil {
		return "", fmt.Errorf("download: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("download: HTTP %d", resp.StatusCode)
	}
	if resp.ContentLength >= 0 && resp.ContentLength != info.Asset.Size {
		return "", fmt.Errorf("download: size %d, expected %d", resp.ContentLength, info.Asset.Size)
	}
	f, err := os.CreateTemp(dir, ".archivum-update-*")
	if err != nil {
		return "", err
	}
	name := f.Name()
	ok := false
	defer func() {
		if !ok {
			_ = f.Close()
			_ = os.Remove(name)
		}
	}()
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(f, h), io.LimitReader(resp.Body, info.Asset.Size+1))
	if err != nil {
		return "", fmt.Errorf("download: %w", err)
	}
	if n != info.Asset.Size {
		return "", fmt.Errorf("download: got %d bytes, expected %d", n, info.Asset.Size)
	}
	if got := hex.EncodeToString(h.Sum(nil)); got != info.Asset.SHA256 {
		return "", fmt.Errorf("download: SHA-256 mismatch (got %s, expected %s)", got, info.Asset.SHA256)
	}
	if err := f.Chmod(0o755); err != nil {
		return "", err
	}
	if err := f.Sync(); err != nil {
		return "", err
	}
	if err := f.Close(); err != nil {
		return "", err
	}
	ok = true
	return name, nil
}

// Install downloads the release binary and puts it in place of exe (the
// running binary). On Windows a running .exe can't be overwritten but can
// be renamed: the old one becomes <exe>.old (removed by Cleanup on the
// next start).
func (c *Client) Install(ctx context.Context, info *Info, exe string) error {
	if info.Asset == nil {
		return ErrNoAsset
	}
	if !info.Newer {
		return fmt.Errorf("archivum %s is not newer than %s", info.Latest, info.Current)
	}
	exe, err := filepath.EvalSymlinks(exe)
	if err != nil {
		return err
	}
	dir := filepath.Dir(exe)
	tmp, err := c.Download(ctx, info, dir)
	if err != nil {
		return err
	}
	if err := replace(tmp, exe, c.goos()); err != nil {
		return errors.Join(err, os.Remove(tmp))
	}
	return nil
}

// staleTemp is how old a leftover download (.archivum-update-*) must be
// before Cleanup removes it: a younger one may belong to an update that
// is running right now in another archivum process.
const staleTemp = 24 * time.Hour

// Cleanup removes what an earlier update left next to exe: on Windows the
// previous binary <exe>.old (it can only go once that process exited),
// and on every OS downloads (.archivum-update-*) older than a day that a
// killed process never finished. Nothing else is touched. Errors are
// joined; callers treat them as warnings (a still-running old process
// keeps its .old locked until it exits).
func Cleanup(exe, goos string, now time.Time) error {
	exe, err := filepath.EvalSymlinks(exe)
	if err != nil {
		return err
	}
	var errs []error
	if goos == "windows" {
		if err := os.Remove(exe + ".old"); err != nil && !errors.Is(err, os.ErrNotExist) {
			errs = append(errs, err)
		}
	}
	dir := filepath.Dir(exe)
	ents, err := os.ReadDir(dir)
	if err != nil {
		return errors.Join(append(errs, err)...)
	}
	for _, e := range ents {
		if !e.Type().IsRegular() || !strings.HasPrefix(e.Name(), ".archivum-update-") {
			continue
		}
		fi, err := e.Info()
		if err != nil || now.Sub(fi.ModTime()) < staleTemp {
			continue
		}
		if err := os.Remove(filepath.Join(dir, e.Name())); err != nil && !errors.Is(err, os.ErrNotExist) {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

func replace(tmp, exe, goos string) error {
	if goos != "windows" {
		return os.Rename(tmp, exe) // atomic on the same filesystem
	}
	old := exe + ".old"
	if err := os.Remove(old); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("remove %s: %w", old, err)
	}
	if err := os.Rename(exe, old); err != nil {
		return err
	}
	if err := os.Rename(tmp, exe); err != nil {
		return errors.Join(err, os.Rename(old, exe))
	}
	return nil
}
