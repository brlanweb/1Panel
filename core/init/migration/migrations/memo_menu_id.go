package migrations

import (
	"github.com/1Panel-dev/1Panel/core/app/dto"
	"github.com/1Panel-dev/1Panel/core/init/migration/helper"
	"github.com/go-gormigrate/gormigrate/v2"
	"gorm.io/gorm"
)

const (
	memoMenuLabel = "Memo"
	memoMenuPath  = "/hosts/memo"
	// Upstream added System -> NetworkManage with ID 78, which this fork had
	// already used for System -> Memo. Keeping both on 78 makes AddMenu skip
	// the network entry, so the Memo entry is moved to its own ID.
	memoMenuID          = "79"
	upstreamNetworkID   = "78"
	upstreamNetworkPath = "/hosts/network"
)

// ReassignMemoMenuID moves the fork's System -> Memo entry from ID 78 to 79 so
// it no longer collides with upstream's System -> NetworkManage (ID 78).
var ReassignMemoMenuID = &gormigrate.Migration{
	ID: "20261206-reassign-memo-menu-id",
	Migrate: func(tx *gorm.DB) error {
		return helper.UpdateHideMenu(tx, func(menus []dto.ShowMenu) []dto.ShowMenu {
			reassignMemoMenuID(menus)
			return menus
		})
	},
}

func reassignMemoMenuID(menus []dto.ShowMenu) {
	for i := range menus {
		menu := &menus[i]
		if isMemoMenu(*menu) {
			menu.ID = memoMenuID
		}
		if len(menu.Children) > 0 {
			reassignMemoMenuID(menu.Children)
		}
	}
}

func isMemoMenu(menu dto.ShowMenu) bool {
	if menu.Label != memoMenuLabel && menu.Path != memoMenuPath {
		return false
	}
	// Only the entry that actually is Memo; never touch upstream's network menu.
	return menu.Path != upstreamNetworkPath
}
