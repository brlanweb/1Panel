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
