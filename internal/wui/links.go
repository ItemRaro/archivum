package wui

import (
	"shiva.ddns.net/aerona-bot/archivum/internal/urihandler"
)

// LinkState is Settings > Addons' "open CurseForge links" option.
type LinkState struct {
	On      bool   `json:"on"`
	Current string `json:"current"` // handler now ("" = none for this user)
	Where   string `json:"where"`
	Err     string `json:"err"`
}

// CurseForgeLinks reports whether archivum opens curseforge:// links.
func (a *App) CurseForgeLinks() LinkState {
	st, err := urihandler.Status()
	if err != nil {
		return LinkState{Err: err.Error()}
	}
	return LinkState{On: st.On, Current: st.Current, Where: st.Where}
}

// SetCurseForgeLinks turns the option on or off (`archivum
// curseforge-links on|off`: off gives the links back to the old handler).
func (a *App) SetCurseForgeLinks(on bool) Result {
	v := "off"
	if on {
		v = "on"
	}
	return result(a.b.Run("curseforge-links", v))
}
