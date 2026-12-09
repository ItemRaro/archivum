// Package cffile reads what CurseForge tells about one addon file without
// an API key: its date and the game versions it was made for. It uses the
// same public endpoint as the CurseForge site
// (https://www.curseforge.com/api/v1/mods/<mod>/files/<file>), which is not
// documented: callers must treat every error as "unknown" and go on.
package cffile

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Info is one CurseForge file.
type Info struct {
	ModID        int
	FileID       int
	FileName     string
	DisplayName  string
	Updated      time.Time // dateModified
	GameVersions []string  // e.g. "1.60.1" (WoW Forever), "12.1.5" (Retail)
	// Created (dateCreated) and ReleaseType (1 release, 2 beta, 3 alpha).
	Created     time.Time
	ReleaseType int
}

// Release is CurseForge's releaseType of a normal (non beta/alpha) file.
const Release = 1

// fileJSON is one file record of the public endpoints.
type fileJSON struct {
	ID           int       `json:"id"`
	ProjectID    int       `json:"projectId"`
	FileName     string    `json:"fileName"`
	DisplayName  string    `json:"displayName"`
	DateCreated  time.Time `json:"dateCreated"`
	DateModified time.Time `json:"dateModified"`
	GameVersions []string  `json:"gameVersions"`
	ReleaseType  int       `json:"releaseType"`
}

func (d fileJSON) info(mod int) Info {
	info := Info{ModID: mod, FileID: d.ID, FileName: clean(d.FileName), DisplayName: clean(d.DisplayName),
		Updated: d.DateModified.UTC().Truncate(time.Second), Created: d.DateCreated.UTC().Truncate(time.Second),
		ReleaseType: d.ReleaseType}
	for _, v := range d.GameVersions {
		if gameVersion.MatchString(v) {
			info.GameVersions = append(info.GameVersions, v)
		}
	}
	return info
}

// Client fetches Info. BaseURL is for tests (default the CurseForge site).
type Client struct {
	BaseURL string
	HTTP    *http.Client
	Version string // archivum's version, for the User-Agent
}

const defaultBase = "https://www.curseforge.com"

// maxBody caps the JSON answer (a file record is a few KB).
const maxBody = 1 << 20

// File asks CurseForge about mod's file.
func (c Client) File(ctx context.Context, mod, file int) (Info, error) {
	if mod <= 0 || file <= 0 {
		return Info{}, errors.New("curseforge: no mod/file id")
	}
	var body struct {
		Data fileJSON `json:"data"`
	}
	if err := c.get(ctx, fmt.Sprintf("/api/v1/mods/%d/files/%d", mod, file), &body); err != nil {
		return Info{}, err
	}
	d := body.Data
	if d.ID != file || (d.ProjectID != 0 && d.ProjectID != mod) {
		return Info{}, fmt.Errorf("curseforge: answer is for file %d of mod %d", d.ID, d.ProjectID)
	}
	return d.info(mod), nil
}

// MaxFiles caps how many of an addon's newest files Files asks for.
const MaxFiles = 50

// Files lists mod's newest files (newest first, at most n). Records of
// another mod are dropped; a file without an id is refused.
func (c Client) Files(ctx context.Context, mod, n int) ([]Info, error) {
	if mod <= 0 {
		return nil, errors.New("curseforge: no mod id")
	}
	if n <= 0 || n > MaxFiles {
		n = MaxFiles
	}
	var body struct {
		Data []fileJSON `json:"data"`
	}
	path := fmt.Sprintf("/api/v1/mods/%d/files?pageIndex=0&pageSize=%d&sort=dateCreated&sortDescending=true", mod, n)
	if err := c.get(ctx, path, &body); err != nil {
		return nil, err
	}
	out := make([]Info, 0, len(body.Data))
	for _, d := range body.Data {
		if d.ID <= 0 {
			return nil, errors.New("curseforge: file without an id in the answer")
		}
		if d.ProjectID != 0 && d.ProjectID != mod {
			continue
		}
		out = append(out, d.info(mod))
	}
	sort.SliceStable(out, func(i, j int) bool { return newer(out[i], out[j]) })
	if len(out) > n {
		out = out[:n]
	}
	return out, nil
}

// newer orders files newest first: by creation date, then by id (ids grow).
func newer(a, b Info) bool {
	if !a.Created.Equal(b.Created) {
		return a.Created.After(b.Created)
	}
	return a.FileID > b.FileID
}

// Newest picks the newest file made for the game at build (Compatible),
// releases only unless betas is set. ok is false when none fits.
func Newest(files []Info, build string, betas bool) (Info, bool) {
	var best Info
	found := false
	for _, f := range files {
		if !betas && f.ReleaseType != Release {
			continue
		}
		if fits, known := Compatible(f.GameVersions, build); !known || !fits {
			continue
		}
		if !found || newer(f, best) {
			best, found = f, true
		}
	}
	return best, found
}

// DownloadURL is the API download link of a file (what archivum installs
// from), on the client's site.
func (c Client) DownloadURL(mod, file int) string {
	base := c.BaseURL
	if base == "" {
		base = defaultBase
	}
	return fmt.Sprintf("%s/api/v1/mods/%d/files/%d/download", strings.TrimSuffix(base, "/"), mod, file)
}

// get fetches base+path as JSON into v.
func (c Client) get(ctx context.Context, path string, v any) error {
	base := c.BaseURL
	if base == "" {
		base = defaultBase
	}
	hc := c.HTTP
	if hc == nil {
		hc = &http.Client{Timeout: 15 * time.Second}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimSuffix(base, "/")+path, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	ua := "archivum (https://github.com/ItemRaro/archivum)"
	if c.Version != "" {
		ua = "archivum/" + c.Version + " (https://github.com/ItemRaro/archivum)"
	}
	req.Header.Set("User-Agent", ua)
	resp, err := hc.Do(req)
	if err != nil {
		return fmt.Errorf("curseforge: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("curseforge: HTTP %d", resp.StatusCode)
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxBody)).Decode(v); err != nil {
		return fmt.Errorf("curseforge: %w", err)
	}
	return nil
}

var gameVersion = regexp.MustCompile(`^[0-9]{1,3}\.[0-9]{1,3}(\.[0-9]{1,4})?$`)

// clean keeps a short single-line text from the answer.
func clean(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if len(s) > 200 {
		s = s[:200]
	}
	return s
}

// Compatible tells whether a file made for versions fits a game at build
// (e.g. "1.60.1.71139"): the same major.minor, like the game itself
// matches addons. known is false when there's nothing to compare.
func Compatible(versions []string, build string) (ok, known bool) {
	gm, gn, has := majorMinor(build)
	if !has || len(versions) == 0 {
		return false, false
	}
	for _, v := range versions {
		if m, n, ok := majorMinor(v); ok && m == gm && n == gn {
			return true, true
		}
	}
	return false, true
}

func majorMinor(v string) (int, int, bool) {
	parts := strings.Split(strings.TrimSpace(v), ".")
	if len(parts) < 2 {
		return 0, 0, false
	}
	m, err1 := strconv.Atoi(parts[0])
	n, err2 := strconv.Atoi(parts[1])
	return m, n, err1 == nil && err2 == nil
}
