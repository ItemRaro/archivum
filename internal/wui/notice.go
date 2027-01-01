package wui

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"sync"
	"time"
)

// archivum's own notices (Marcus: a notification of our own, in
// archivum's look). Each notice is a small frameless window in the corner
// of the screen, drawn with the window's theme: emblem, title, text,
// "Open" (shows archivum on the page the notice is about) and "Close".
// It runs as a short-lived second process (`archivum --notice`, JSON on
// stdin, the answer on stdout), so:
//   - on a Wayland desktop it can run through XWayland (GDK_BACKEND=x11),
//     where a window may place itself in the corner and stay on top --
//     Wayland itself lets no app do either;
//   - a broken notice never takes the tray app down.
// When the notice can't be shown, the system notification is used.
// Settings > General can also pick the system notifications for good.

// Notice is one notification.
type Notice struct {
	Title, Body string
	// Page is the window page "Open" goes to: "<tab>/<side>" (see SIDES
	// in app.js), "" = just show the window.
	Page string
	// System: show it as a system notification (config notify-style).
	System bool
}

// NoticeShow is what `archivum --notice` reads on stdin.
type NoticeShow struct {
	Title   string `json:"title"`
	Body    string `json:"body"`
	Theme   string `json:"theme"`
	Open    string `json:"open"`  // button labels, in the window's language
	Close   string `json:"close"` //
	Seconds int    `json:"seconds"`
}

// NoticeArg starts the notice process.
const NoticeArg = "--notice"

// noticeSeconds is how long a notice stays (the pointer over it holds it).
const noticeSeconds = 12

// noticeWait caps one notice process (it closes itself much earlier).
const noticeWait = 2 * time.Minute

// maxNotices is how many notices may wait for their turn; more are shown
// as system notifications instead.
const maxNotices = 8

// errNoticeBusy: too many notices waiting.
var errNoticeBusy = errors.New("too many notices waiting")

// noticer shows the notices one at a time, each in its own process.
type noticer struct {
	exe      string                          // archivum binary
	env      []string                        // the process' environment
	payload  func(Notice) NoticeShow         // texts and theme of the moment
	opened   func(page string)               // the user clicked Open
	fallback func(Notice)                    // the notice process failed
	command  func(context.Context) *exec.Cmd // tests: a fake process

	once sync.Once
	ch   chan Notice
}

// show queues a notice; the queue runs in its own goroutine.
func (q *noticer) show(n Notice) error {
	q.once.Do(func() {
		q.ch = make(chan Notice, maxNotices)
		go q.loop()
	})
	select {
	case q.ch <- n:
		return nil
	default:
		return errNoticeBusy
	}
}

func (q *noticer) loop() {
	for n := range q.ch {
		q.one(n)
	}
}

// one runs the notice process for n and waits for the answer.
func (q *noticer) one(n Notice) {
	ctx, cancel := context.WithTimeout(context.Background(), noticeWait)
	defer cancel()
	raw, err := json.Marshal(q.payload(n))
	if err != nil {
		q.fallback(n)
		return
	}
	var cmd *exec.Cmd
	if q.command != nil {
		cmd = q.command(ctx)
	} else {
		cmd = exec.CommandContext(ctx, q.exe, NoticeArg) // #nosec G204 -- our own binary
		cmd.Env = q.env
	}
	var out bytes.Buffer
	cmd.Stdin = bytes.NewReader(raw)
	cmd.Stdout = &out
	err = cmd.Run()
	switch ans := strings.TrimSpace(out.String()); {
	case ans == "open":
		q.opened(n.Page)
	case ans == "" && err != nil:
		q.fallback(n) // never showed up
	}
}

// noticeEnv is the notice process' environment, or ok=false when an own
// notice can't work here: on Linux it needs X11 -- an X11 desktop, or the
// XWayland of a Wayland one (DISPLAY set). Native Wayland lets no window
// place itself or stay on top, so the system notification is better there.
func noticeEnv(goos string, environ []string) (env []string, ok bool) {
	if goos != "linux" {
		return environ, true
	}
	display := ""
	for _, kv := range environ {
		if v, found := strings.CutPrefix(kv, "DISPLAY="); found {
			display = v
		}
	}
	if display == "" {
		return nil, false
	}
	out := make([]string, 0, len(environ)+1)
	for _, kv := range environ {
		if !strings.HasPrefix(kv, "GDK_BACKEND=") {
			out = append(out, kv)
		}
	}
	return append(out, "GDK_BACKEND=x11"), true
}

// newNoticer prepares archivum's own notices (nil = not possible here:
// the system notifications are used).
func (a *App) newNoticer(system func(Notice)) *noticer {
	exe, err := os.Executable()
	if err != nil {
		return nil
	}
	env, ok := noticeEnv(runtime.GOOS, os.Environ())
	if !ok {
		return nil
	}
	return &noticer{exe: exe, env: env, payload: a.noticePayload, opened: a.openPage, fallback: system}
}

// noticePayload fills in the theme and labels of the moment.
func (a *App) noticePayload(n Notice) NoticeShow {
	p := NoticeShow{Title: n.Title, Body: n.Body, Open: a.t("notice_open"), Close: a.t("notice_close"), Seconds: noticeSeconds}
	if cfg, err := a.b.LoadConfig(); err == nil {
		p.Theme = cfg.Theme
	}
	return p
}

// notify shows a notice about what archivum did by itself (page = where
// "Open" leads). Without a window toolkit it goes to the log.
func (a *App) notify(page, title, body string) {
	n := Notice{Title: title, Body: body, Page: page}
	if cfg, err := a.b.LoadConfig(); err == nil {
		n.System = cfg.NotifySystem
	}
	if a.host != nil {
		if err := a.host.Notify(n); err == nil {
			return
		}
	}
	a.warn(title + ": " + body)
}

// openPage remembers the page a notice's "Open" asked for; the page polls
// it (TakePage) and the host shows the window.
func (a *App) openPage(page string) {
	a.mu.Lock()
	a.page = page
	a.mu.Unlock()
	if a.host != nil {
		a.host.ShowWindow()
	}
}

// TakePage returns (and forgets) the page a notice asked to open ("" =
// none). The window polls it with the curseforge:// links.
func (a *App) TakePage() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	p := a.page
	a.page = ""
	return p
}

// NoticePrefs are Settings > General's notification choices.
type NoticePrefs struct {
	App    bool   `json:"app"`    // daily notice of a new archivum version
	Addons bool   `json:"addons"` // ... of addon updates
	Style  string `json:"style"`  // archivum | system
	// Own: archivum's own notices can show on this desktop (else the
	// system ones are used whatever Style says).
	Own bool `json:"own"`
}

// Notices returns the notification choices.
func (a *App) Notices() NoticePrefs {
	p := NoticePrefs{App: true, Addons: true, Style: "archivum"}
	if cfg, err := a.b.LoadConfig(); err == nil {
		p.App, p.Addons = !cfg.NotifyAppOff, !cfg.NotifyAddonsOff
		if cfg.NotifySystem {
			p.Style = "system"
		}
	}
	_, p.Own = noticeEnv(runtime.GOOS, os.Environ())
	return p
}

// SetNotice saves one choice: key app|addons (value on|off) or style
// (archivum|system).
func (a *App) SetNotice(key, value string) Result {
	k := map[string]string{"app": "notify-app", "addons": "notify-addons", "style": "notify-style"}[key]
	if k == "" {
		return Result{Err: "unknown notification setting " + key}
	}
	return result(a.b.Run("config", k, value))
}

// SampleNotice shows a notice now, in the chosen style, so the user can
// see what they look like.
func (a *App) SampleNotice() Result {
	if a.host == nil {
		return Result{Err: "notifications not available here"}
	}
	n := Notice{Title: a.t("notice_sample_title"), Body: a.t("notice_sample_body"), Page: "settings/general"}
	if cfg, err := a.b.LoadConfig(); err == nil {
		n.System = cfg.NotifySystem
	}
	return result("", a.host.Notify(n))
}

// noticesOn reports the daily-notice choices (both on when the config
// can't be read: the old behavior).
func (a *App) noticesOn() (app, addons bool) {
	cfg, err := a.b.LoadConfig()
	if err != nil {
		return true, true
	}
	return !cfg.NotifyAppOff, !cfg.NotifyAddonsOff
}

// NoticeService is the notice process' bound service (notice.html calls
// it): the notice to draw, its height once drawn, and the user's answer.
type NoticeService struct {
	show NoticeShow
	fit  func(height int)
	done func(answer string)
	once sync.Once
}

// Data is the notice to draw.
func (s *NoticeService) Data() NoticeShow { return s.show }

// Fit sizes the notice to its drawn height and shows it in the corner.
func (s *NoticeService) Fit(height int) {
	if height < 60 {
		height = 60
	}
	if height > 400 {
		height = 400
	}
	if s.fit != nil {
		s.fit(height)
	}
}

// Done ends the notice: "open" (show archivum there) or "close".
func (s *NoticeService) Done(answer string) {
	if answer != "open" {
		answer = "close"
	}
	s.once.Do(func() {
		if s.done != nil {
			s.done(answer)
		}
	})
}

// readNotice reads the notice process' stdin (small, from the parent).
func readNotice(r io.Reader) (NoticeShow, error) {
	var p NoticeShow
	err := json.NewDecoder(io.LimitReader(r, 64<<10)).Decode(&p)
	if p.Seconds <= 0 || p.Seconds > 60 {
		p.Seconds = noticeSeconds
	}
	return p, err
}
