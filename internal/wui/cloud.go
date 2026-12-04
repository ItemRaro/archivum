package wui

import (
	"context"
	"errors"
	"strings"
	"time"

	"shiva.ddns.net/aerona-bot/archivum/internal/cloudsync"
)

// CloudState is what the Settings > Cloudsync page shows.
type CloudState struct {
	SignedIn      bool   `json:"signedIn"`
	DefaultServer string `json:"defaultServer"`
	Device        string `json:"device"` // this PC's name (Settings > This PC) = the session name
	Server        string `json:"server"`
	Username      string `json:"username"`
	DeviceID      string `json:"deviceId"`
	Since         string `json:"since"`
	Used          string `json:"used"`
	Quota         string `json:"quota"`
	Backups       int    `json:"backups"`
	Err           string `json:"err"` // account could not be read (offline, signed out elsewhere)
}

// CloudDevice is one signed-in PC.
type CloudDevice struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	LastUsed string `json:"lastUsed"`
	Current  bool   `json:"current"`
}

// CloudResult is a sign-in/sign-up outcome. Recovery is set only right
// after a sign-up and must be shown once.
type CloudResult struct {
	Result
	Recovery string `json:"recovery"`
}

func (a *App) cloudCtx() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), 3*time.Minute)
}

// cloudClient loads this PC's session and a client that uses it.
func (a *App) cloudClient() (*cloudsync.Session, *cloudsync.Client, string, error) {
	if a.b.SessionPath == nil {
		return nil, nil, "", errors.New("cloudsync is not available in this build")
	}
	path, err := a.b.SessionPath()
	if err != nil {
		return nil, nil, "", err
	}
	s, err := cloudsync.LoadSession(path)
	if err != nil {
		return nil, nil, path, err
	}
	c, err := cloudsync.NewClient(s.Server)
	if err != nil {
		return nil, nil, path, err
	}
	c.Token = s.Token
	return s, c, path, nil
}

func when(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.Local().Format("2006-01-02 15:04")
}

// CloudStatus reports whether this PC is signed in, and the account usage.
func (a *App) CloudStatus() (CloudState, error) {
	st := CloudState{DefaultServer: cloudsync.DefaultServer}
	if cfg, err := a.b.LoadConfig(); err == nil {
		st.Device = cfg.PCName()
	}
	s, c, _, err := a.cloudClient()
	if errors.Is(err, cloudsync.ErrNoSession) {
		return st, nil
	}
	if err != nil {
		return st, err
	}
	st.SignedIn, st.Server, st.Username, st.DeviceID, st.Since = true, s.Server, s.Username, s.DeviceID, when(s.Since)
	ctx, cancel := a.cloudCtx()
	defer cancel()
	acc, err := c.Account(ctx)
	if err != nil {
		st.Err = err.Error()
		return st, nil
	}
	st.Used, st.Quota, st.Backups = humanSize(acc.UsedBytes), humanSize(acc.QuotaBytes), acc.Backups
	return st, nil
}

// CloudSignIn signs in (or signs up) with a password typed in the window.
// The password is used to derive the keys and then dropped. The session
// is named after this PC (Settings > This PC), never a separate name.
func (a *App) CloudSignIn(server, username, password string, signup bool, email, invite string) CloudResult {
	if a.b.SessionPath == nil {
		return CloudResult{Result: Result{Err: "cloudsync is not available in this build"}}
	}
	path, err := a.b.SessionPath()
	if err != nil {
		return CloudResult{Result: result("", err)}
	}
	if s, err := cloudsync.LoadSession(path); err == nil {
		return CloudResult{Result: Result{Err: a.t("cloud_already", s.Username, s.Server)}}
	}
	if username == "" || password == "" {
		return CloudResult{Result: Result{Err: a.t("cloud_need_user_pw")}}
	}
	if server == "" {
		server = cloudsync.DefaultServer
	}
	c, err := cloudsync.NewClient(server)
	if err != nil {
		return CloudResult{Result: result("", err)}
	}
	ctx, cancel := a.cloudCtx()
	defer cancel()
	if _, err := c.Info(ctx); err != nil {
		return CloudResult{Result: result("", err)}
	}
	device, err := a.pcDevice()
	if err != nil {
		return CloudResult{Result: result("", err)}
	}
	var s *cloudsync.Session
	var rec string
	if signup {
		s, rec, err = c.SignUp(ctx, username, password, email, invite, device)
	} else {
		s, err = c.SignIn(ctx, username, password, device)
	}
	if err != nil {
		return CloudResult{Result: result("", err)}
	}
	if err := cloudsync.SaveSession(path, s); err != nil {
		return CloudResult{Result: result("", errors.Join(err, c.SignOut(ctx)))}
	}
	out := a.t("cloud_signed_in", s.Username, s.Server)
	// Signing in makes the account the sync target and syncs the settings
	// once (`archivum cloud use`); the language may come from the account.
	if a.b.Run != nil {
		use, err := a.b.Run("cloud", "use")
		out = strings.TrimRight(out+"\n"+strings.TrimRight(use, "\n"), "\n")
		if err != nil {
			out += "\n" + err.Error()
		}
		a.followConfigLang()
	}
	return CloudResult{Result: Result{Out: out}, Recovery: rec}
}

// pcDevice is this PC's name for the session; the first sign-in creates
// the device (id + host name) like the CLI does.
func (a *App) pcDevice() (string, error) {
	cfg, err := a.b.LoadConfig()
	if err != nil {
		return "", err
	}
	d, changed, err := cfg.EnsureDevice()
	if err != nil {
		return "", err
	}
	if changed {
		if err := cfg.Save(); err != nil {
			return "", err
		}
	}
	return d.Name, nil
}

// followConfigLang switches the window to the config's language when a
// settings sync changed it.
func (a *App) followConfigLang() {
	cfg, err := a.b.LoadConfig()
	if err != nil || cfg.Language == "" {
		return
	}
	a.mu.Lock()
	changed := a.lang != cfg.Language
	a.lang = cfg.Language
	a.mu.Unlock()
	if changed && a.host != nil {
		a.host.LangChanged()
	}
}

// CloudSignOut ends the session here and tells the server.
func (a *App) CloudSignOut() Result {
	s, c, path, err := a.cloudClient()
	if err != nil {
		return result("", err)
	}
	ctx, cancel := a.cloudCtx()
	defer cancel()
	serr := c.SignOut(ctx)
	if err := cloudsync.RemoveSession(path); err != nil {
		return result("", err)
	}
	if serr != nil && !cloudsync.IsCode(serr, "unauthorized") {
		return Result{Out: a.t("cloud_signed_out_local", serr.Error())}
	}
	return Result{Out: a.t("cloud_signed_out", s.Server)}
}

// CloudDevices lists the account's signed-in PCs.
func (a *App) CloudDevices() ([]CloudDevice, error) {
	_, c, _, err := a.cloudClient()
	if err != nil {
		return nil, err
	}
	ctx, cancel := a.cloudCtx()
	defer cancel()
	ds, err := c.Devices(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]CloudDevice, 0, len(ds))
	for _, d := range ds {
		out = append(out, CloudDevice{ID: d.ID, Name: d.Name, LastUsed: when(d.LastUsed), Current: d.Current})
	}
	return out, nil
}

// CloudRemoveDevice signs another PC out.
func (a *App) CloudRemoveDevice(id string) Result {
	_, c, _, err := a.cloudClient()
	if err != nil {
		return result("", err)
	}
	ctx, cancel := a.cloudCtx()
	defer cancel()
	if err := c.RemoveDevice(ctx, id); err != nil {
		return result("", err)
	}
	return Result{Out: a.t("cloud_device_removed", id)}
}
