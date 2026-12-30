package migrations

import (
	"github.com/1Panel-dev/1Panel/agent/app/model"
	"github.com/go-gormigrate/gormigrate/v2"
	"gorm.io/gorm"
)

var AddRuntimeSecurity = &gormigrate.Migration{
	ID: "20261230-add-runtime-security",
	Migrate: func(tx *gorm.DB) error {
		return tx.AutoMigrate(&model.SecurityEvent{}, &model.SecurityScan{}, &model.SecurityAnalysis{}, &model.SecurityAction{})
	},
}
