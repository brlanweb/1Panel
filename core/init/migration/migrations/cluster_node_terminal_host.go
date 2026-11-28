package migrations

import (
	"github.com/1Panel-dev/1Panel/core/app/model"
	"github.com/go-gormigrate/gormigrate/v2"
	"gorm.io/gorm"
)

// AddClusterNodeTerminalHost records the Terminal → Hosts entry a node was
// joined from, so the host list hides "Join cluster" for joined hosts.
var AddClusterNodeTerminalHost = &gormigrate.Migration{
	ID:      "20261128-cluster-node-terminal-host",
	Migrate: func(tx *gorm.DB) error { return tx.AutoMigrate(&model.ClusterNode{}) },
}
