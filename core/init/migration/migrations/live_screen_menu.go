package migrations

import (
	"github.com/1Panel-dev/1Panel/core/app/dto"
	"github.com/1Panel-dev/1Panel/core/init/migration/helper"
	"github.com/go-gormigrate/gormigrate/v2"
	"gorm.io/gorm"
)

// liveScreenMenu: parent + its single page. The frontend sidebar keeps only
// routes whose name is listed here, and collapses a one-child parent into
// one entry.
func liveScreenMenu() dto.ShowMenu {
	return dto.ShowMenu{ID: "125", Disabled: false, Title: "menu.liveScreen", IsShow: true,
		Label: "LiveScreen-Menu", Path: "/live-screen", Sort: 410,
		Children: []dto.ShowMenu{
			{ID: "1251", Disabled: false, Title: "menu.liveScreen", IsShow: true, Label: "LiveScreen", Path: "/live-screen/index", Sort: 10},
		}}
}

// AddLiveScreenMenu adds the realtime screen as a top-level sidebar entry,
// placed right after Websites. The sidebar is built from the saved menu, so
// a new page needs an entry there. Idempotent: an existing entry keeps the
// user's show/hide choice.
var AddLiveScreenMenu = &gormigrate.Migration{
	ID: "20261221-add-live-screen-menu",
	Migrate: func(tx *gorm.DB) error {
		return helper.UpdateHideMenu(tx, func(menus []dto.ShowMenu) []dto.ShowMenu {
			for _, m := range menus {
				if m.Label == "LiveScreen-Menu" {
					return menus
				}
			}
			entry := liveScreenMenu()
			at := len(menus)
			for i, m := range menus {
				if m.Label == "Website-Menu" {
					at = i + 1
					break
				}
			}
			menus = append(menus, dto.ShowMenu{})
			copy(menus[at+1:], menus[at:])
			menus[at] = entry
			return menus
		})
	},
}

// EnsureLiveScreenTopLevel moves the realtime screen to a top-level entry
// right after Websites, wherever an older menu layout put it (nested under
// another menu, duplicated or missing), keeping the user's show/hide choice.
var EnsureLiveScreenTopLevel = &gormigrate.Migration{
	ID: "20261222-live-screen-top-level",
	Migrate: func(tx *gorm.DB) error {
		return helper.UpdateHideMenu(tx, ensureLiveScreenTopLevel)
	},
}

func ensureLiveScreenTopLevel(menus []dto.ShowMenu) []dto.ShowMenu {
	isLive := func(m dto.ShowMenu) bool {
		return m.ID == "125" || m.ID == "1251" || m.Label == "LiveScreen-Menu" || m.Label == "LiveScreen" ||
			m.Path == "/live-screen" || m.Path == "/live-screen/index"
	}
	show, found := true, false
	var strip func([]dto.ShowMenu) []dto.ShowMenu
	strip = func(list []dto.ShowMenu) []dto.ShowMenu {
		out := make([]dto.ShowMenu, 0, len(list))
		for _, m := range list {
			if isLive(m) {
				if !found {
					show, found = m.IsShow, true
				}
				continue
			}
			m.Children = strip(m.Children)
			out = append(out, m)
		}
		return out
	}
	menus = strip(menus)
	entry := liveScreenMenu()
	entry.IsShow = show
	entry.Children[0].IsShow = show
	at := len(menus)
	for i, m := range menus {
		if m.Label == "Website-Menu" {
			at = i + 1
			break
		}
	}
	menus = append(menus, dto.ShowMenu{})
	copy(menus[at+1:], menus[at:])
	menus[at] = entry
	return menus
}