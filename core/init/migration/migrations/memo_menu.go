package migrations

import (
	"github.com/1Panel-dev/1Panel/core/app/dto"
	"github.com/1Panel-dev/1Panel/core/init/migration/helper"
	"github.com/go-gormigrate/gormigrate/v2"
	"gorm.io/gorm"
)

// AddMemoMenu adds System → Memo, a full page for the dashboard memo
// (DashboardMemo setting), placed between Firewall and Process.
var AddMemoMenu = &gormigrate.Migration{
	ID: "20261129-add-memo-menu",
	Migrate: func(tx *gorm.DB) error {
		if err := helper.AddMenu(dto.ShowMenu{
			ID:       "79",
			Disabled: false,
			Title:    "home.memo",
			IsShow:   true,
			Label:    "Memo",
			Path:     "/hosts/memo",
			Sort:     350,
		}, "7", tx); err != nil {
			return err
		}
		return helper.UpdateChildMenuSortByLabel(tx, "System-Menu", []dto.MenuLabelSort{
			{Label: "Memo", Sort: 350},
		})
	},
}
