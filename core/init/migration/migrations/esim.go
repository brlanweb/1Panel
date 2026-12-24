package migrations

import (
	"github.com/1Panel-dev/1Panel/core/app/dto"
	"github.com/1Panel-dev/1Panel/core/app/model"
	"github.com/1Panel-dev/1Panel/core/init/migration/helper"
	"github.com/go-gormigrate/gormigrate/v2"
	"gorm.io/gorm"
)

// AddEsim creates the ESIM account table and adds System → ESIM.
var AddEsim = &gormigrate.Migration{
	ID: "20261224-add-esim",
	Migrate: func(tx *gorm.DB) error {
		if err := tx.AutoMigrate(&model.EsimAccount{}); err != nil {
			return err
		}
		return helper.UpsertChildMenuByLabel(tx, "System-Menu", dto.ShowMenu{
			ID:       "80",
			Disabled: false,
			Title:    "menu.esim",
			IsShow:   true,
			Label:    "Esim",
			Path:     "/hosts/esim",
			Sort:     800,
		}, "NetworkManage")
	},
}
