package migrations

import (
	"github.com/1Panel-dev/1Panel/agent/app/model"
	"github.com/go-gormigrate/gormigrate/v2"
	"gorm.io/gorm"
)

// AddHostSudoPassword adds the (encrypted) sudo password of Terminal →
// Hosts, used when a non-root login user has to elevate (join cluster).
var AddHostSudoPassword = &gormigrate.Migration{
	ID: "20261222-add-host-sudo-password",
	Migrate: func(tx *gorm.DB) error {
		return tx.AutoMigrate(&model.Host{})
	},
}
