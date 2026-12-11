package wui

import (
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/ItemRaro/archivum/internal/addonqueue"
)

// Every addon process the window starts (install, update, update all,
// match the backup, uninstall) is put in the queue first (Marcus: game
// open or not). With the game closed the queue then runs right away in the
// background, so the page stays usable and the Queue page shows it live;
// with the game open the tray app runs it as soon as the game closes,
// after the game-exit backup.

// queueRun is one game's queue run seen by the window.
type queueRun struct {
	running bool
	out     string // the CLI's step-by-step log of the last run
	err     string
	at      time.Time // when the last run ended
}

var reQueue = regexp.MustCompile(`Install queue: installed (\d+), failed (\d+)\.`)

// enqueue runs a CLI command that only queues (--queue), then starts the
// queue when the game is closed. Result.Queue says what happens next.
func (a *App) enqueue(game string, args ...string) Result {
	r := result(a.b.Run(args...))
	if r.Err != "" {
		return r
	}
	// the CLI's hint for --queue ("runs when the game closes, or with
	// `addons queue --run`") is not what happens in the window
	var keep []string
	for _, l := range strings.Split(r.Out, "\n") {
		if !strings.HasPrefix(l, "Runs when the game closes") {
			keep = append(keep, l)
		}
	}
	r.Out = strings.TrimRight(strings.Join(keep, "\n"), "\n")
	r.Queue = a.startQueue(game)
	return r
}

// startQueue runs the game's queue in the background unless the game
// runs: "started" (also when a run is already going on), "waiting" (the
// game is open), "" (nothing queued).
func (a *App) startQueue(game string) string {
	svc, err := a.service(game)
	if err != nil {
		return ""
	}
	if running, _, _ := a.b.Running(svc.Inst.Exe); running {
		return "waiting"
	}
	if items, _ := addonQueue().For(svc.Inst.Name); len(items) == 0 {
		return ""
	}
	if a.claimQueue(svc.Inst.Name) {
		go func() {
			// the Queue page shows the log and the error; stderr too
			if _, _, err := a.queueLoop(svc.Inst.Name); err != nil {
				a.warn("addon queue of " + svc.Inst.Name + ": " + err.Error())
			}
		}()
	}
	return "started"
}

// claimQueue marks the game's queue as running; false = it already is.
func (a *App) claimQueue(game string) bool {
	a.qmu.Lock()
	defer a.qmu.Unlock()
	r := a.qruns[game]
	if r == nil {
		r = &queueRun{}
		a.qruns[game] = r
	}
	if r.running {
		return false
	}
	r.running = true
	return true
}

// queueLoop runs the queue (claimQueue first) until nothing new waits:
// items queued while it ran get their turn too. The log is kept for the
// Queue page; ok/bad count the items done and failed.
func (a *App) queueLoop(game string) (ok, bad int, err error) {
	var logs []string
	defer func() {
		a.qmu.Lock()
		r := a.qruns[game]
		r.running, r.out, r.at = false, strings.Join(logs, "\n\n"), time.Now()
		r.err = ""
		if err != nil {
			r.err = err.Error()
		}
		a.qmu.Unlock()
	}()
	seen := map[string]bool{}
	for round := 0; round < 5; round++ {
		items, _ := addonQueue().For(game)
		fresh := false
		for _, it := range items {
			if !seen[it.ID] {
				fresh = true
			}
			seen[it.ID] = true
		}
		if !fresh {
			break
		}
		out, rerr := a.b.Run("addons", "queue", "-g", game, "--run")
		logs = append(logs, strings.TrimRight(out, "\n"))
		if m := reQueue.FindStringSubmatch(out); m != nil {
			o, _ := strconv.Atoi(m[1])
			b, _ := strconv.Atoi(m[2])
			ok, bad = ok+o, bad+b
		}
		err = rerr
		if rerr != nil && strings.Contains(rerr.Error(), "running") {
			break // the game opened again
		}
	}
	return ok, bad, err
}

// QueueItem is one waiting (or running) addon process for the Queue page.
type QueueItem struct {
	ID       string   `json:"id"`
	Kind     string   `json:"kind"` // install | update | backup | uninstall
	Label    string   `json:"label"`
	Name     string   `json:"name"`
	Added    string   `json:"added"` // local time
	Folders  []string `json:"folders"`
	Replace  bool     `json:"replace"`
	Download bool     `json:"download"` // fetched from CurseForge when it runs
	State    string   `json:"state"`    // "" waiting | running
	Error    string   `json:"error"`
}

// QueueRecord is a finished one.
type QueueRecord struct {
	Kind      string   `json:"kind"`
	Label     string   `json:"label"`
	Finished  string   `json:"finished"` // local time
	Seconds   float64  `json:"seconds"`
	Installed []string `json:"installed"`
	Moved     []string `json:"moved"`
	Trash     string   `json:"trash"`
	Error     string   `json:"error"`
}

// QueueState is the Queue page: what waits, what runs, what was done.
type QueueState struct {
	Running     bool          `json:"running"` // a run is going on now
	GameRunning bool          `json:"gameRunning"`
	PID         int           `json:"pid"`
	Items       []QueueItem   `json:"items"`
	History     []QueueRecord `json:"history"`
	LastOut     string        `json:"lastOut"` // step-by-step log of the last run
	LastErr     string        `json:"lastErr"`
	LastAt      string        `json:"lastAt"`
}

// QueueState reads the queue files directly (no CLI command), so the page
// can poll it while a run goes on.
func (a *App) QueueState(game string) (QueueState, error) {
	st := QueueState{Items: []QueueItem{}, History: []QueueRecord{}}
	svc, err := a.service(game)
	if err != nil {
		return st, err
	}
	st.GameRunning, st.PID, _ = a.b.Running(svc.Inst.Exe)
	items, err := addonQueue().For(svc.Inst.Name)
	for _, it := range items {
		st.Items = append(st.Items, a.queueItem(it))
	}
	hist, herr := addonQueue().History(svc.Inst.Name)
	for i, h := range hist {
		if i >= 20 {
			break
		}
		st.History = append(st.History, QueueRecord{Kind: h.Kind, Label: a.queueLabel(h.Kind, h.Title, h.From, h.To, h.Label), Finished: h.Finished.Local().Format("2006-01-02 15:04:05"),
			Seconds: h.Seconds, Installed: nonNil(h.Installed), Moved: nonNil(h.Moved), Trash: h.Trash, Error: h.Error})
	}
	a.qmu.Lock()
	if r := a.qruns[svc.Inst.Name]; r != nil {
		st.Running, st.LastOut, st.LastErr = r.running, r.out, r.err
		if !r.at.IsZero() {
			st.LastAt = r.at.Local().Format("2006-01-02 15:04:05")
		}
	}
	a.qmu.Unlock()
	if err == nil {
		err = herr
	}
	return st, err
}

func (a *App) queueItem(it addonqueue.Item) QueueItem {
	return QueueItem{ID: it.ID, Kind: it.KindOf(), Label: a.queueLabel(it.KindOf(), it.DisplayName(), it.From, it.To, it.Label()), Name: it.Name, Added: it.Added.Local().Format("2006-01-02 15:04"),
		Folders: nonNil(it.Folders), Replace: it.Replace, Download: it.Download(), State: it.State, Error: it.Error}
}

// queueLabel is a queue item's one-line title in the window's language
// ("Atualizar DialogKey 1.2.62 -> 1.2.63"); english = the CLI's label,
// used for history records from before the title was kept.
func (a *App) queueLabel(kind, name, from, to, english string) string {
	if name == "" {
		return english
	}
	var verb string
	switch kind {
	case addonqueue.KindUpdate:
		verb = a.t("qkind_update")
	case addonqueue.KindBackup:
		verb = a.t("qkind_backup") + ":"
	case addonqueue.KindUninstall:
		verb = a.t("qkind_uninstall")
	default:
		verb = a.t("qkind_install")
	}
	return verb + " " + name + addonqueue.Versions(from, to)
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

// Queue lists the game's queued processes (read-only).
func (a *App) Queue(game string) ([]QueueItem, error) {
	st, err := a.QueueState(game)
	return st.Items, err
}

// QueueRemove drops queued processes (and their zip copies).
func (a *App) QueueRemove(ids []string) Result {
	if len(ids) == 0 {
		return Result{Err: "no queued installs given"}
	}
	return result(a.b.Run(append([]string{"addons", "queue", "--remove", "--"}, ids...)...))
}

// QueueRun starts the game's queue now (game closed only), in the
// background; the Queue page follows it.
func (a *App) QueueRun(game string) Result {
	svc, err := a.service(game)
	if err != nil {
		return result("", err)
	}
	if msg := a.blocked(svc, "blocked_addons"); msg != "" {
		return Result{Err: msg}
	}
	r := Result{Queue: a.startQueue(svc.Inst.Name)}
	if r.Queue == "" {
		r.Out = a.t("queue_empty")
	}
	return r
}

// QueueWait blocks until the game's queue run (if any) is over and
// returns the last run's log (tests and scripts; the page polls instead).
func (a *App) QueueWait(game string, timeout time.Duration) Result {
	deadline := time.Now().Add(timeout)
	for {
		a.qmu.Lock()
		r := a.qruns[game]
		busy := r != nil && r.running
		var out, err string
		if r != nil {
			out, err = r.out, r.err
		}
		a.qmu.Unlock()
		if !busy || time.Now().After(deadline) {
			return Result{Out: out, Err: err}
		}
		time.Sleep(20 * time.Millisecond)
	}
}
