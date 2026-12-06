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
}

// Client fetches Info. BaseURL is for tests (default the CurseForge site).
type Client struct {
	BaseURL string
	HTTP    *http.Client
}

const defaultBase = "https://www.curseforge.com"

// maxBody caps the JSON answer (a file record is a few KB).
const maxBody = 1 << 20

// File asks CurseForge about mod's file.
func (c Client) File(ctx context.Context, mod, file int) (Info, error) {
	if mod <= 0 || file <= 0 {
		return Info{}, errors.New("curseforge: no mod/file id")
	}
	base := c.BaseURL
	if base == "" {
		base = defaultBase
	}
	hc := c.HTTP
	if hc == nil {
		hc = &http.Client{Timeout: 10 * time.Second}
	}
	url := fmt.Sprintf("%s/api/v1/mods/%d/files/%d", strings.TrimSuffix(base, "/"), mod, file)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return Info{}, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "archivum (https://github.com/ItemRaro/archivum)")
	resp, err := hc.Do(req)
	if err != nil {
		return Info{}, fmt.Errorf("curseforge: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return Info{}, fmt.Errorf("curseforge: HTTP %d", resp.StatusCode)
	}
	var body struct {
		Data struct {
			ID           int       `json:"id"`
			ProjectID    int       `json:"projectId"`
			FileName     string    `json:"fileName"`
			DisplayName  string    `json:"displayName"`
			DateModified time.Time `json:"dateModified"`
			GameVersions []string  `json:"gameVersions"`
		} `json:"data"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxBody)).Decode(&body); err != nil {
		return Info{}, fmt.Errorf("curseforge: %w", err)
	}
	d := body.Data
	if d.ID != file || (d.ProjectID != 0 && d.ProjectID != mod) {
		return Info{}, fmt.Errorf("curseforge: answer is for file %d of mod %d", d.ID, d.ProjectID)
	}
	info := Info{ModID: mod, FileID: file, FileName: clean(d.FileName), DisplayName: clean(d.DisplayName),
		Updated: d.DateModified.UTC().Truncate(time.Second)}
	for _, v := range d.GameVersions {
		if gameVersion.MatchString(v) {
			info.GameVersions = append(info.GameVersions, v)
		}
	}
	return info, nil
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
