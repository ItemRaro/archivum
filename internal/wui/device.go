package wui

import (
	"encoding/json"
	"errors"
	"time"
)

// Devices is this PC's sync identity and, with a Cloudsync remote, the
// account's PCs (decoded from `archivum device --json`).
type Devices struct {
	This     DeviceEntry   `json:"this"`
	Cloud    bool          `json:"cloud"`
	CloudErr string        `json:"cloudErr"`
	Devices  []DeviceEntry `json:"devices"`
	Legacy   int           `json:"legacy"`
	Err      string        `json:"err"`
}

// DeviceEntry is one PC. Seen is shown in local time.
type DeviceEntry struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Comment string `json:"comment"`
	Seen    string `json:"seen"`
	Backups int    `json:"backups"`
	Current bool   `json:"current"`
}

// Devices runs `archivum device --json`.
func (a *App) Devices() Devices {
	out, err := a.b.Run("device", "--json")
	if err != nil {
		return Devices{Err: err.Error()}
	}
	var d Devices
	if err := json.Unmarshal([]byte(out), &d); err != nil {
		return Devices{Err: err.Error()}
	}
	for i := range d.Devices {
		if t, err := time.Parse(time.RFC3339, d.Devices[i].Seen); err == nil {
			d.Devices[i].Seen = when(t)
		}
	}
	return d
}

// SetDevice renames this PC and sets its comment (also in the Cloudsync
// account's device list when that is the remote).
func (a *App) SetDevice(name, comment string) Result {
	if name == "" {
		return Result{Err: a.t("device_need_name")}
	}
	return result(a.b.Run("device", "set", "--name", name, "--comment", comment))
}

// ForgetDevice drops another PC from the account's device list; its
// backups stay.
func (a *App) ForgetDevice(id string) Result {
	if id == "" {
		return result("", errors.New("no device id"))
	}
	return result(a.b.Run("device", "forget", id))
}

// SettingsPush saves this PC's settings in the Cloudsync account.
func (a *App) SettingsPush() Result {
	return result(a.b.Run("settings", "push"))
}

// SettingsPull applies the account's shared settings; as != "" also
// adopts that PC (id, name, backup folder, games), e.g. after a
// reinstall. The page reloads afterwards (language may have changed).
func (a *App) SettingsPull(as string) Result {
	args := []string{"settings", "pull"}
	if as != "" {
		args = append(args, "--as", as)
	}
	r := result(a.b.Run(args...))
	if r.Err == "" {
		if cfg, err := a.b.LoadConfig(); err == nil && cfg.Language != "" {
			a.mu.Lock()
			a.lang = cfg.Language
			a.mu.Unlock()
			if a.host != nil {
				a.host.LangChanged()
			}
		}
	}
	return r
}
