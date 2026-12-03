// Package addondl downloads addon zips from links the user pastes into the
// Install field. Only CurseForge links are accepted: the direct download
// API link (no API key needed) and plain forgecdn.net file links. Every
// redirect hop must stay on https and on an allowed host, and the body is
// size-capped while it downloads. The result is an UNTRUSTED zip: callers
// run the normal addoninst checks on it.
package addondl

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// MaxBytes caps one download (compressed). Real addon packs are tens of MB
// (EllesmereUI 10.0 = 28.8 MB); 256 MiB leaves plenty of room.
const MaxBytes = 256 << 20

// ErrInstallPage is returned for CurseForge "Install" page links: they
// carry no mod id and the page is Cloudflare-protected, so archivum can't
// resolve them.
var ErrInstallPage = errors.New("this is a CurseForge Install page link: it has no mod id and the page only opens in a browser. " +
	"Use the file's download link (https://www.curseforge.com/api/v1/mods/<mod id>/files/<file id>/download), " +
	"or download the zip in the browser and pick it here")

// ErrNotDownload is returned for other links on allowed sites.
var ErrNotDownload = errors.New("not an addon download link: use https://www.curseforge.com/api/v1/mods/<mod id>/files/<file id>/download " +
	"or a file link on forgecdn.net")

var (
	apiPath     = regexp.MustCompile(`^/api/v1/mods/([0-9]{1,12})/files/([0-9]{1,12})/download/?$`)
	installPath = regexp.MustCompile(`^/wow/addons/[^/]+/install/[0-9]+/?$`)
)

// IsURL reports whether the Install field text is a link rather than a
// local path (https://, http:// or a curseforge:// link).
func IsURL(s string) bool {
	s = strings.ToLower(strings.TrimSpace(s))
	return strings.HasPrefix(s, "https://") || strings.HasPrefix(s, "http://") || strings.HasPrefix(s, "curseforge:")
}

var numericID = regexp.MustCompile(`^[0-9]{1,12}$`)

// SchemeURI turns a curseforge:// link (what the Install button on the
// CurseForge site opens) into the API download link. Its exact form is
// not documented, so the parsing is lenient about the host/path and the
// key case: the query must carry a numeric addon id (addonId, projectId or
// modId) and a numeric fileId, e.g. curseforge://install?addonId=1&fileId=2.
func SchemeURI(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if len(raw) > 2048 {
		return "", errors.New("curseforge link too long")
	}
	u, err := url.Parse(raw)
	if err != nil || !strings.EqualFold(u.Scheme, "curseforge") {
		return "", fmt.Errorf("not a curseforge:// link: %q", raw)
	}
	var mod, file string
	for k, v := range u.Query() {
		if len(v) == 0 {
			continue
		}
		switch strings.ToLower(k) {
		case "addonid", "projectid", "modid":
			mod = v[0]
		case "fileid":
			file = v[0]
		}
	}
	if !numericID.MatchString(mod) || !numericID.MatchString(file) {
		return "", fmt.Errorf("curseforge link without a numeric addon id and file id: %q", raw)
	}
	return "https://www.curseforge.com/api/v1/mods/" + mod + "/files/" + file + "/download", nil
}

// Link is a checked download link.
type Link struct {
	URL   *url.URL
	ModID string // CurseForge mod id ("" for a forgecdn file link)
	File  string // CurseForge file id ("" for a forgecdn file link)
}

// AllowedHost is the default host policy: www.curseforge.com and any
// forgecdn.net host (the CDN redirects edge -> mediafilez).
func AllowedHost(host string) bool {
	host = strings.ToLower(host)
	return host == "www.curseforge.com" || host == "curseforge.com" ||
		strings.HasSuffix(host, ".forgecdn.net")
}

// Parse checks a pasted link: https only, no user info or port, an allowed
// host and a download path.
func Parse(raw string) (Link, error) {
	return parse(raw, AllowedHost)
}

func parse(raw string, allowed func(string) bool) (Link, error) {
	if strings.HasPrefix(strings.ToLower(strings.TrimSpace(raw)), "curseforge:") {
		api, err := SchemeURI(raw)
		if err != nil {
			return Link{}, err
		}
		raw = api
	}
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return Link{}, fmt.Errorf("bad link: %w", err)
	}
	if err := checkHop(u, allowed); err != nil {
		return Link{}, err
	}
	host := strings.ToLower(u.Hostname())
	if strings.HasSuffix(host, "curseforge.com") {
		if installPath.MatchString(u.Path) {
			return Link{}, ErrInstallPage
		}
		m := apiPath.FindStringSubmatch(u.Path)
		if m == nil {
			return Link{}, ErrNotDownload
		}
		return Link{URL: u, ModID: m[1], File: m[2]}, nil
	}
	if !strings.HasSuffix(strings.ToLower(u.Path), ".zip") {
		return Link{}, ErrNotDownload
	}
	return Link{URL: u}, nil
}

// checkHop is applied to the pasted link and to every redirect target.
func checkHop(u *url.URL, allowed func(string) bool) error {
	if u.Scheme != "https" {
		return fmt.Errorf("only https links are accepted (got %q)", u.Scheme)
	}
	if u.User != nil {
		return errors.New("links with a user name or password are not accepted")
	}
	if u.Port() != "" && !allowed(u.Host) {
		return fmt.Errorf("links with a port are not accepted (%s)", u.Host)
	}
	if !allowed(u.Hostname()) {
		return fmt.Errorf("host %q is not allowed: only www.curseforge.com and forgecdn.net", u.Hostname())
	}
	return nil
}

// Downloader fetches links. The zero value uses AllowedHost, MaxBytes and
// a client with a 10 minute timeout.
type Downloader struct {
	Client  *http.Client      // nil = default; its CheckRedirect is replaced
	Allowed func(string) bool // nil = AllowedHost (tests use their own)
	Max     int64             // 0 = MaxBytes
}

// Result is a finished download.
type Result struct {
	Path  string // the zip, inside its own dl-* folder in dir
	Name  string // file name from the final URL
	Final string // final URL after redirects
	Size  int64
}

// Parse checks a link with the downloader's host policy.
func (d Downloader) Parse(raw string) (Link, error) {
	if d.Allowed == nil {
		return Parse(raw)
	}
	return parse(raw, d.Allowed)
}

// Download fetches the link into a new file in dir (created if missing).
// On any error nothing is left behind.
func (d Downloader) Download(ctx context.Context, raw, dir string) (res Result, err error) {
	allowed := d.Allowed
	if allowed == nil {
		allowed = AllowedHost
	}
	limit := d.Max
	if limit <= 0 {
		limit = MaxBytes
	}
	link, err := parse(raw, allowed)
	if err != nil {
		return res, err
	}
	c := http.Client{Timeout: 10 * time.Minute}
	if d.Client != nil {
		c = *d.Client
	}
	c.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if len(via) >= 10 {
			return errors.New("too many redirects")
		}
		if err := checkHop(req.URL, allowed); err != nil {
			return fmt.Errorf("redirect refused: %w", err)
		}
		return nil
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, link.URL.String(), nil)
	if err != nil {
		return res, err
	}
	req.Header.Set("User-Agent", "archivum (addon download)")
	resp, err := c.Do(req)
	if err != nil {
		return res, fmt.Errorf("download failed: %w", err)
	}
	defer func() {
		if cerr := resp.Body.Close(); err == nil && cerr != nil {
			err = cerr
		}
	}()
	if resp.StatusCode != http.StatusOK {
		return res, fmt.Errorf("download failed: %s", resp.Status)
	}
	if resp.ContentLength > limit {
		return res, fmt.Errorf("download is %d bytes, limit %d", resp.ContentLength, limit)
	}
	res.Final = resp.Request.URL.String()
	res.Name = fileName(resp.Request.URL)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return res, err
	}
	sub, err := os.MkdirTemp(dir, "dl-")
	if err != nil {
		return res, err
	}
	keep := false
	defer func() {
		if !keep {
			err = errors.Join(err, os.RemoveAll(sub))
		}
	}()
	f, err := os.OpenFile(filepath.Join(sub, res.Name), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return res, err
	}
	n, err := io.Copy(f, io.LimitReader(resp.Body, limit+1))
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return res, fmt.Errorf("download failed: %w", err)
	}
	if n > limit {
		return res, fmt.Errorf("download is bigger than the %d byte limit", limit)
	}
	if resp.ContentLength >= 0 && n != resp.ContentLength {
		return res, fmt.Errorf("download incomplete: %d of %d bytes", n, resp.ContentLength)
	}
	keep = true
	res.Path, res.Size = f.Name(), n
	return res, nil
}

// fileName is a safe display name from the URL's last path element.
func fileName(u *url.URL) string {
	name := path.Base(u.Path)
	if un, err := url.PathUnescape(name); err == nil {
		name = un
	}
	name = filepath.Base(strings.ReplaceAll(name, "\\", "/"))
	clean := strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f || strings.ContainsRune(`/\:*?"<>|`, r) {
			return -1
		}
		return r
	}, name)
	if len(clean) > 120 {
		clean = strings.ToValidUTF8(clean[:120], "")
	}
	if clean == "" || clean == "." || clean == ".." || strings.HasPrefix(clean, ".") || clean == "download" {
		return "addon.zip"
	}
	if !strings.HasSuffix(strings.ToLower(clean), ".zip") {
		clean += ".zip"
	}
	return clean
}

// Remove deletes a finished download (its dl-* folder too).
func Remove(res Result) error {
	if res.Path == "" {
		return nil
	}
	return os.RemoveAll(filepath.Dir(res.Path))
}

// Prune removes downloads older than age from dir (best effort, keeps the
// downloads folder from growing when the GUI downloaded but never
// installed).
func Prune(dir string, age time.Duration) {
	ents, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	cut := time.Now().Add(-age)
	for _, e := range ents {
		if !e.IsDir() || !strings.HasPrefix(e.Name(), "dl-") {
			continue
		}
		if info, err := e.Info(); err == nil && info.ModTime().Before(cut) {
			_ = os.RemoveAll(filepath.Join(dir, e.Name()))
		}
	}
}
