package gui

import (
	"fmt"
	"net/url"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/widget"

	"shiva.ddns.net/aerona-bot/archivum/internal/addons"
	"shiva.ddns.net/aerona-bot/archivum/internal/backup"
)

// addonGroup is one addon as the user knows it. Addons made of many folders
// (DBM, ElvUI, WeakAuras) share a CurseForge ID and are shown once.
type addonGroup struct {
	Name      string
	Folders   int
	Expected  string // version in the backup
	Installed string // installed version ("" when missing)
	CurseID   int
}

// groupAddons merges folders with the same CurseForge ID (folders without an
// ID are never merged). The group is named after its shortest folder, which
// is the main one for the usual "Addon", "Addon_Options" layouts.
func groupAddons(list []addons.Addon, installed func(addons.Addon) string) []addonGroup {
	type acc struct {
		g    addonGroup
		main string
	}
	byKey := map[string]*acc{}
	var order []string
	for _, a := range list {
		k := "f:" + strings.ToLower(a.Folder)
		if a.CurseID != 0 {
			k = "c:" + strconv.Itoa(a.CurseID)
		}
		x := byKey[k]
		if x == nil {
			x = &acc{main: a.Folder, g: addonGroup{CurseID: a.CurseID, Expected: a.Version}}
			if installed != nil {
				x.g.Installed = installed(a)
			}
			x.g.Name = displayName(a)
			byKey[k] = x
			order = append(order, k)
		} else if len(a.Folder) < len(x.main) {
			x.main = a.Folder
			x.g.Name = displayName(a)
			x.g.Expected = a.Version
			if installed != nil {
				x.g.Installed = installed(a)
			}
		}
		x.g.Folders++
	}
	out := make([]addonGroup, 0, len(order))
	for _, k := range order {
		out = append(out, byKey[k].g)
	}
	sort.SliceStable(out, func(i, j int) bool { return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name) })
	return out
}

func displayName(a addons.Addon) string {
	if t := addons.CleanTitle(a.Title); t != "" {
		return t
	}
	return a.Folder
}

// curseLink points at the addon on CurseForge: the project page when the
// .toc carries an ID, a search by name otherwise.
func curseLink(g addonGroup) *url.URL {
	if g.CurseID != 0 {
		return &url.URL{Scheme: "https", Host: "www.curseforge.com", Path: "/projects/" + strconv.Itoa(g.CurseID)}
	}
	return &url.URL{Scheme: "https", Host: "www.curseforge.com", Path: "/wow/search", RawQuery: url.Values{"search": {g.Name}}.Encode()}
}

// addonsTab compares the addons a backup expects with Interface/AddOns:
// what is missing (with a CurseForge link to get it), what needs an update,
// what is already there, and what is installed but not in the backup.
func (g *GUI) addonsTab(svc *backup.Service, entries []backup.Entry) fyne.CanvasObject {
	if len(entries) == 0 {
		return widget.NewLabel(g.t("no_backups"))
	}
	// Backups newest first; default = the newest one.
	labels := make([]string, 0, len(entries))
	byLabel := map[string]backup.Entry{}
	chosen := ""
	for i := len(entries) - 1; i >= 0; i-- {
		e := entries[i]
		kind := g.t("kind_manual")
		if e.Name.Kind != backup.KindManual {
			kind = g.t("kind_auto", e.Name.Kind)
		}
		l := fmt.Sprintf("%s  %s", e.Name.Time.Local().Format("2006-01-02 15:04:05"), kind)
		labels = append(labels, l)
		byLabel[l] = e
		if filepath.Base(e.Path) == g.addonsBackup {
			chosen = l
		}
	}
	if chosen == "" {
		chosen = labels[0]
	}
	pick := widget.NewSelect(labels, nil)
	pick.SetSelected(chosen)
	pick.OnChanged = func(l string) {
		g.addonsBackup = filepath.Base(byLabel[l].Path)
		g.refresh()
	}
	top := container.NewVBox(
		container.NewBorder(nil, nil, widget.NewLabel(g.t("addons_compare_with")), nil, pick),
		widget.NewLabel(g.t("addons_dir", svc.Inst.AddOnsDir())),
	)

	body := container.NewVBox()
	m, err := backup.ReadManifest(byLabel[chosen].Path)
	if err != nil {
		body.Add(widget.NewLabel(g.t("error_prefix") + err.Error()))
		return container.NewBorder(top, nil, nil, nil, container.NewVScroll(body))
	}
	installed, err := addons.Scan(svc.Inst.AddOnsDir())
	if err != nil {
		body.Add(widget.NewLabel(g.t("error_prefix") + err.Error()))
		return container.NewBorder(top, nil, nil, nil, container.NewVScroll(body))
	}
	if len(m.Addons) == 0 {
		body.Add(widget.NewLabel(g.t("addons_none_in_backup")))
	}
	changes, extra := addons.Check(m.Addons, installed)

	var missing, update []addons.Addon
	have := map[string]string{}
	for _, in := range installed {
		have[strings.ToLower(in.Folder)] = in.Version
	}
	changed := map[string]bool{}
	for _, c := range changes {
		changed[strings.ToLower(c.Expected.Folder)] = true
		if c.Status == addons.Missing {
			missing = append(missing, c.Expected)
		} else {
			update = append(update, c.Expected)
		}
	}
	var ok []addons.Addon
	for _, e := range m.Addons {
		if !changed[strings.ToLower(e.Folder)] {
			ok = append(ok, e)
		}
	}
	installedVer := func(a addons.Addon) string { return have[strings.ToLower(a.Folder)] }
	gMissing := groupAddons(missing, nil)
	gUpdate := groupAddons(update, installedVer)
	gOK := groupAddons(ok, installedVer)
	gExtra := groupAddons(extra, installedVer)

	summary := widget.NewLabelWithStyle(g.t("addons_summary", len(gMissing), len(gUpdate), len(gOK), len(gExtra)),
		fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	summary.Wrapping = fyne.TextWrapWord
	body.Add(summary)

	section := func(title string, groups []addonGroup, row func(addonGroup) fyne.CanvasObject) {
		if len(groups) == 0 {
			return
		}
		body.Add(widget.NewSeparator())
		body.Add(widget.NewLabelWithStyle(title, fyne.TextAlignLeading, fyne.TextStyle{Bold: true}))
		for _, x := range groups {
			body.Add(row(x))
		}
	}
	name := func(x addonGroup) string {
		if x.Folders > 1 {
			return x.Name + "  " + g.t("addons_folders", x.Folders)
		}
		return x.Name
	}
	link := func(x addonGroup) fyne.CanvasObject {
		text := g.t("addons_get")
		if x.CurseID == 0 {
			text = g.t("addons_search")
		}
		return widget.NewHyperlink(text, curseLink(x))
	}
	section(g.t("addons_missing", len(gMissing)), gMissing, func(x addonGroup) fyne.CanvasObject {
		return container.NewBorder(nil, nil, nil, link(x), widget.NewLabel(name(x)+"   "+dash(x.Expected)))
	})
	section(g.t("addons_update", len(gUpdate)), gUpdate, func(x addonGroup) fyne.CanvasObject {
		return container.NewBorder(nil, nil, nil, link(x),
			widget.NewLabel(name(x)+"   "+g.t("addons_versions", dash(x.Installed), dash(x.Expected))))
	})
	section(g.t("addons_ok", len(gOK)), gOK, func(x addonGroup) fyne.CanvasObject {
		return widget.NewLabel(name(x) + "   " + dash(x.Installed))
	})
	section(g.t("addons_extra", len(gExtra)), gExtra, func(x addonGroup) fyne.CanvasObject {
		return widget.NewLabel(name(x) + "   " + dash(x.Installed))
	})
	return container.NewBorder(top, nil, nil, nil, container.NewVScroll(body))
}
