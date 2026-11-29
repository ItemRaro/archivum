package main

// archivum ui: a small local web UI over the same code paths as the CLI.
// Security model: listens on 127.0.0.1 only; a random token in the start
// URL is exchanged for an HttpOnly SameSite=Strict cookie; every request
// must carry it and a loopback Host header (DNS rebinding); every POST
// needs the per-run CSRF token and a same-origin Sec-Fetch-Site/Origin;
// strict CSP with no scripts at all.

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"embed"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"html/template"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"shiva.ddns.net/aerona-bot/archivum/internal/backup"
	"shiva.ddns.net/aerona-bot/archivum/internal/config"
	"shiva.ddns.net/aerona-bot/archivum/internal/gameinstall"
	"shiva.ddns.net/aerona-bot/archivum/internal/proc"
)

//go:embed ui
var uiFiles embed.FS

const sessionCookie = "archivum_session"

type uiServer struct {
	token, csrf string
	hosts       map[string]bool
	tmpl        *template.Template
	css         []byte
	// running is proc.Running; tests replace it.
	running func(exe string) (bool, int, bool)

	mu    sync.Mutex // serializes actions (backup, restore, config writes)
	fmu   sync.Mutex
	flash map[string]flash
}

// flash is the result of a POST, shown once on the page it redirects to.
type flash struct {
	Output string
	Err    string
}

func randHex(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic(err) // crypto/rand never fails on supported platforms
	}
	return hex.EncodeToString(b)
}

func newUIServer(addr string) (*uiServer, error) {
	_, port, err := net.SplitHostPort(addr)
	if err != nil {
		return nil, err
	}
	tmpl, err := template.ParseFS(uiFiles, "ui/*.html")
	if err != nil {
		return nil, err
	}
	css, err := uiFiles.ReadFile("ui/style.css")
	if err != nil {
		return nil, err
	}
	return &uiServer{
		token:   randHex(32),
		csrf:    randHex(32),
		hosts:   map[string]bool{"127.0.0.1:" + port: true, "localhost:" + port: true},
		tmpl:    tmpl,
		css:     css,
		running: proc.Running,
		flash:   map[string]flash{},
	}, nil
}

func (a *app) ui(args []string) error {
	fs := flag.NewFlagSet("ui", flag.ContinueOnError)
	port := fs.Int("port", 0, "port on 127.0.0.1 (default: random)")
	noBrowser := fs.Bool("no-browser", false, "only print the URL")
	if _, err := parse(fs, args); err != nil {
		return err
	}
	ln, err := net.Listen("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(*port)))
	if err != nil {
		return err
	}
	s, err := newUIServer(ln.Addr().String())
	if err != nil {
		return errors.Join(err, ln.Close())
	}
	link := fmt.Sprintf("http://%s/?t=%s", ln.Addr(), s.token)
	a.printf("archivum UI running at\n  %s\nPress Ctrl-C to stop.\n", link)
	if !*noBrowser {
		if err := openBrowser(link); err != nil {
			a.printf("(could not open a browser: %v; open the link above)\n", err)
		}
	}
	srv := &http.Server{Handler: s, ReadHeaderTimeout: 10 * time.Second}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	errc := make(chan error, 1)
	go func() { errc <- srv.Serve(ln) }()
	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
	}
	sctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	err = srv.Shutdown(sctx) // waits for a running backup/restore to finish
	a.println("archivum UI stopped.")
	return err
}

func openBrowser(link string) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", link)
	case "darwin":
		cmd = exec.Command("open", link)
	default:
		cmd = exec.Command("xdg-open", link)
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }() // reap; the opener's exit status doesn't matter
	return nil
}

func (s *uiServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	h.Set("Content-Security-Policy", "default-src 'none'; style-src 'self'; img-src 'self'; form-action 'self'; frame-ancestors 'none'; base-uri 'none'")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("X-Frame-Options", "DENY")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("Cache-Control", "no-store")
	if !s.hosts[r.Host] {
		http.Error(w, "forbidden host", http.StatusForbidden)
		return
	}
	if t := r.URL.Query().Get("t"); t != "" && r.Method == http.MethodGet {
		if !equal(t, s.token) {
			http.Error(w, "invalid link; use the one printed by archivum ui", http.StatusForbidden)
			return
		}
		http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: s.token, Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode})
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	if c, err := r.Cookie(sessionCookie); err != nil || !equal(c.Value, s.token) {
		http.Error(w, "not signed in; open the link printed by archivum ui", http.StatusForbidden)
		return
	}
	if r.Method == http.MethodPost {
		if !s.sameOrigin(r) {
			http.Error(w, "cross-site request refused", http.StatusForbidden)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
		if err := r.ParseForm(); err != nil || !equal(r.PostForm.Get("csrf"), s.csrf) {
			http.Error(w, "invalid form token; reload the page", http.StatusForbidden)
			return
		}
	} else if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	s.route(w, r)
}

func equal(a, b string) bool { return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1 }

// sameOrigin trusts Sec-Fetch-Site when the browser sends it (Chrome posts
// forms with "Origin: null" under Referrer-Policy no-referrer), else Origin.
func (s *uiServer) sameOrigin(r *http.Request) bool {
	if sfs := r.Header.Get("Sec-Fetch-Site"); sfs != "" {
		return sfs == "same-origin"
	}
	o := r.Header.Get("Origin")
	return o == "" || o == "http://"+r.Host
}

func (s *uiServer) route(w http.ResponseWriter, r *http.Request) {
	post := r.Method == http.MethodPost
	switch {
	case r.URL.Path == "/style.css" && !post:
		w.Header().Set("Content-Type", "text/css; charset=utf-8")
		_, _ = w.Write(s.css) // a failed write means the browser went away
	case r.URL.Path == "/favicon.ico" && !post:
		w.WriteHeader(http.StatusNoContent)
	case r.URL.Path == "/" && !post:
		s.home(w, r)
	case r.URL.Path == "/settings" && !post:
		s.settings(w, r, nil)
	case r.URL.Path == "/settings" && post:
		s.saveSettings(w, r)
	case r.URL.Path == "/detect" && post:
		s.detect(w, r)
	case r.URL.Path == "/add" && post:
		s.action(w, r, "/settings", "add", r.PostForm.Get("exe"))
	case r.URL.Path == "/forget" && post:
		s.action(w, r, "/settings", "forget", r.PostForm.Get("g"))
	case r.URL.Path == "/game" && !post:
		s.game(w, r)
	case r.URL.Path == "/backup" && post:
		s.backupNow(w, r)
	case r.URL.Path == "/restore":
		s.restore(w, r)
	case r.URL.Path == "/delete":
		s.deleteBackup(w, r)
	default:
		http.NotFound(w, r)
	}
}

// cli runs an archivum command in-process and returns its output, so the
// UI shows exactly what the CLI would print.
func cliRun(args ...string) (string, error) {
	var buf bytes.Buffer
	err := run(args, &buf, strings.NewReader(""))
	return buf.String(), err
}

func loadConfig() (*config.Config, error) {
	p, err := config.DefaultPath()
	if err != nil {
		return nil, err
	}
	return config.Load(p)
}

type page struct {
	Title string
	CSRF  string
	Flash *flash
	Data  any
}

func (s *uiServer) render(w http.ResponseWriter, r *http.Request, name, title string, data any) {
	p := page{Title: title, CSRF: s.csrf, Data: data}
	if id := r.URL.Query().Get("m"); id != "" {
		s.fmu.Lock()
		if f, ok := s.flash[id]; ok {
			p.Flash = &f
			delete(s.flash, id)
		}
		s.fmu.Unlock()
	}
	var buf bytes.Buffer
	if err := s.tmpl.ExecuteTemplate(&buf, name, p); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write(buf.Bytes()) // a failed write means the browser went away
}

func (s *uiServer) fail(w http.ResponseWriter, r *http.Request, err error) {
	s.render(w, r, "error.html", "Error", err.Error())
}

// redirect stores the result of an action and sends the browser to target
// (post/redirect/get, so reloading never repeats an action).
func (s *uiServer) redirect(w http.ResponseWriter, r *http.Request, target string, out string, err error) {
	f := flash{Output: strings.TrimRight(out, "\n")}
	if err != nil {
		f.Err = err.Error()
	}
	id := randHex(8)
	s.fmu.Lock()
	if len(s.flash) > 100 { // never read (tab closed): don't grow forever
		s.flash = map[string]flash{}
	}
	s.flash[id] = f
	s.fmu.Unlock()
	sep := "?"
	if strings.Contains(target, "?") {
		sep = "&"
	}
	http.Redirect(w, r, target+sep+"m="+id, http.StatusSeeOther)
}

func (s *uiServer) action(w http.ResponseWriter, r *http.Request, target string, args ...string) {
	s.mu.Lock()
	out, err := cliRun(args...)
	s.mu.Unlock()
	s.redirect(w, r, target, out, err)
}

type gameSummary struct {
	Name, Flavor, Version, Exe string
	Running                    bool
	PID                        int
	Backups                    int
	Last                       string
}

func (s *uiServer) home(w http.ResponseWriter, r *http.Request) {
	cfg, err := loadConfig()
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if len(cfg.Installs) == 0 {
		http.Redirect(w, r, "/settings", http.StatusSeeOther)
		return
	}
	var games []gameSummary
	for _, in := range cfg.Installs {
		g := gameSummary{Name: in.Name, Flavor: in.Flavor, Version: in.Version, Exe: in.Exe, Last: "never"}
		g.Running, g.PID, _ = s.running(in.Exe)
		svc := &backup.Service{Cfg: cfg, Inst: in, Version: version}
		entries, _ := svc.List()
		g.Backups = len(entries)
		for i := len(entries) - 1; i >= 0; i-- {
			if entries[i].Name.Kind == backup.KindManual {
				g.Last = entries[i].Name.Time.Local().Format("2006-01-02 15:04")
				break
			}
		}
		games = append(games, g)
	}
	s.render(w, r, "home.html", "Games", games)
}

type candidate struct {
	Exe, Flavor, Version, Err string
	Registered                string // name it is registered under
}

type settingsData struct {
	Cfg        *config.Config
	Path       string
	Searched   bool
	Locations  []string
	Candidates []candidate
}

func (s *uiServer) settings(w http.ResponseWriter, r *http.Request, extra *settingsData) {
	cfg, err := loadConfig()
	if err != nil {
		s.fail(w, r, err)
		return
	}
	d := settingsData{}
	if extra != nil {
		d = *extra
	}
	d.Cfg = cfg
	s.render(w, r, "settings.html", "Settings", d)
}

func (s *uiServer) saveSettings(w http.ResponseWriter, r *http.Request) {
	cfg, err := loadConfig()
	if err != nil {
		s.fail(w, r, err)
		return
	}
	var out strings.Builder
	var errs []error
	for _, k := range []struct{ field, key, cur string }{
		{"backup_dir", "backup-dir", cfg.BackupDir},
		{"keep", "keep", strconv.Itoa(cfg.KeepManual)},
		{"keep_auto", "keep-auto", strconv.Itoa(cfg.KeepAuto)},
	} {
		v := strings.TrimSpace(r.PostForm.Get(k.field))
		if v == "" || v == k.cur {
			continue
		}
		s.mu.Lock()
		o, err := cliRun("config", k.key, v)
		s.mu.Unlock()
		out.WriteString(o)
		if err != nil {
			errs = append(errs, err)
		}
	}
	if out.Len() == 0 && len(errs) == 0 {
		out.WriteString("Nothing changed.")
	}
	s.redirect(w, r, "/settings", out.String(), errors.Join(errs...))
}

func (s *uiServer) detect(w http.ResponseWriter, r *http.Request) {
	cfg, err := loadConfig()
	if err != nil {
		s.fail(w, r, err)
		return
	}
	d := settingsData{Searched: true, Path: strings.TrimSpace(r.PostForm.Get("path"))}
	roots := gameinstall.CommonLocations()
	if d.Path != "" {
		roots = append([]string{d.Path}, roots...)
	}
	for _, in := range cfg.Installs {
		roots = append(roots, in.GameRoot())
	}
	seen := map[string]bool{}
	for _, root := range roots {
		if !seen[root] {
			seen[root] = true
			d.Locations = append(d.Locations, root)
		}
		for _, exe := range gameinstall.FindExes(root) {
			if seen[exe] {
				continue
			}
			seen[exe] = true
			c := candidate{Exe: exe}
			if inst, err := gameinstall.Detect(exe, ""); err != nil {
				c.Err = err.Error()
			} else {
				c.Flavor, c.Version = inst.Flavor, inst.Version
			}
			for _, in := range cfg.Installs {
				if in.Exe == exe {
					c.Registered = in.Name
				}
			}
			d.Candidates = append(d.Candidates, c)
		}
	}
	s.settings(w, r, &d)
}

type backupRow struct {
	N                             int
	File, Date, Kind, Build, Size string
	Note                          string
}

type gameData struct {
	Name, Exe, Status string
	Running           bool
	PID               int
	Backups           []backupRow
}

// service finds the game named in the request.
func (s *uiServer) service(name string) (*backup.Service, error) {
	cfg, err := loadConfig()
	if err != nil {
		return nil, err
	}
	in, err := cfg.Find(name)
	if err != nil {
		return nil, err
	}
	return &backup.Service{Cfg: cfg, Inst: in, Version: version}, nil
}

// entry resolves a backup by its plain file name only: never a path, never
// something outside this game's backup folder.
func entry(svc *backup.Service, file string) (backup.Entry, error) {
	entries, err := svc.List()
	if err != nil {
		return backup.Entry{}, err
	}
	for _, e := range entries {
		if filepath.Base(e.Path) == file {
			return e, nil
		}
	}
	return backup.Entry{}, fmt.Errorf("no backup named %q", file)
}

func (s *uiServer) game(w http.ResponseWriter, r *http.Request) {
	name := r.URL.Query().Get("g")
	svc, err := s.service(name)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	d := gameData{Name: svc.Inst.Name, Exe: svc.Inst.Exe}
	d.Running, d.PID, _ = s.running(svc.Inst.Exe)
	if out, err := cliRun("status", "-g", svc.Inst.Name); err != nil {
		d.Status = out + "error: " + err.Error()
	} else {
		d.Status = out
	}
	entries, err := svc.List()
	if err != nil {
		s.fail(w, r, err)
		return
	}
	for i := len(entries) - 1; i >= 0; i-- {
		e := entries[i]
		row := backupRow{N: len(entries) - i, File: filepath.Base(e.Path), Date: e.Name.Time.Local().Format("2006-01-02 15:04:05"), Kind: e.Name.Kind, Build: "?"}
		if row.Kind != backup.KindManual {
			row.Kind = "auto:" + row.Kind
		}
		if st, err := os.Stat(e.Path); err == nil {
			row.Size = size(st)
		}
		if m, err := backup.ReadManifest(e.Path); err == nil {
			row.Build, row.Note = dash(m.GameVersion), m.Note
		}
		d.Backups = append(d.Backups, row)
	}
	s.render(w, r, "game.html", svc.Inst.Name, d)
}

func gameURL(name string) string { return "/game?g=" + url.QueryEscape(name) }

func (s *uiServer) backupNow(w http.ResponseWriter, r *http.Request) {
	svc, err := s.service(r.PostForm.Get("g"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	target := gameURL(svc.Inst.Name)
	if running, pid, _ := s.running(svc.Inst.Exe); running {
		s.redirect(w, r, target, "", fmt.Errorf("the game is running (pid %d); quit it first so WoW has written your latest settings", pid))
		return
	}
	args := []string{"backup", "-g", svc.Inst.Name}
	if note := strings.TrimSpace(r.PostForm.Get("note")); note != "" {
		args = append(args, "--note", note)
	}
	s.action(w, r, target, args...)
}

type restoreData struct {
	Game, File, Plan string
	NoConf           bool
	Running          bool
	PID              int
}

func (s *uiServer) restore(w http.ResponseWriter, r *http.Request) {
	form := r.URL.Query()
	if r.Method == http.MethodPost {
		form = r.PostForm
	}
	svc, err := s.service(form.Get("g"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	e, err := entry(svc, form.Get("f"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	d := restoreData{Game: svc.Inst.Name, File: filepath.Base(e.Path), NoConf: form.Get("noconf") == "1"}
	args := []string{"restore", "-g", svc.Inst.Name, e.Path}
	if d.NoConf {
		args = append(args, "--no-conf")
	}
	d.Running, d.PID, _ = s.running(svc.Inst.Exe)
	if r.Method == http.MethodPost {
		if d.Running {
			s.redirect(w, r, gameURL(svc.Inst.Name), "", fmt.Errorf("the game is running (pid %d); quit it first: WoW rewrites WTF on exit and would undo the restore", d.PID))
			return
		}
		s.action(w, r, gameURL(svc.Inst.Name), append(args, "--yes")...)
		return
	}
	out, err := cliRun(append(args, "--dry-run")...)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	d.Plan = out
	s.render(w, r, "restore.html", "Restore", d)
}

func (s *uiServer) deleteBackup(w http.ResponseWriter, r *http.Request) {
	form := r.URL.Query()
	if r.Method == http.MethodPost {
		form = r.PostForm
	}
	svc, err := s.service(form.Get("g"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	e, err := entry(svc, form.Get("f"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if r.Method != http.MethodPost {
		s.render(w, r, "delete.html", "Delete backup", restoreData{Game: svc.Inst.Name, File: filepath.Base(e.Path)})
		return
	}
	s.mu.Lock()
	err = os.Remove(e.Path)
	s.mu.Unlock()
	out := ""
	if err == nil {
		out = "Deleted " + filepath.Base(e.Path)
	}
	s.redirect(w, r, gameURL(svc.Inst.Name), out, err)
}
