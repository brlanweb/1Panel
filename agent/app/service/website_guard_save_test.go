package service

import (
	"io"
	"path/filepath"
	"testing"

	"github.com/1Panel-dev/1Panel/agent/app/dto"
	"github.com/1Panel-dev/1Panel/agent/app/model"
	"github.com/1Panel-dev/1Panel/agent/global"
	"github.com/glebarez/sqlite"
	"github.com/sirupsen/logrus"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// Reproduces the UI flow: toggle on -> POST update -> GET reload.
func TestGuardEnableSaveAndReload(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "guard.db")), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&model.Setting{}, &model.App{}, &model.AppInstall{}); err != nil {
		t.Fatal(err)
	}
	oldDB, oldLog := global.DB, global.LOG
	global.DB = db
	global.LOG = logrus.New()
	global.LOG.SetOutput(io.Discard)
	t.Cleanup(func() { global.DB, global.LOG = oldDB, oldLog })

	// fresh state as after agent start
	websiteGuard = &websiteGuardState{bans: map[string]*dto.WebsiteGuardBan{}, tracks: map[string]*guardTrack{}}

	svc := WebsiteService{}
	info, err := svc.GetWebsiteGuard()
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	cfg := info.Config
	cfg.Enable = true
	if err := svc.UpdateWebsiteGuard(cfg); err != nil {
		t.Fatalf("update returned error (UI flips the switch back): %v", err)
	}
	info, err = svc.GetWebsiteGuard()
	if err != nil {
		t.Fatalf("reload: %v", err)
	}
	if !info.Config.Enable {
		t.Fatalf("enable not persisted after reload: %+v", info.Config)
	}
	// and survives an agent restart
	websiteGuard = &websiteGuardState{bans: map[string]*dto.WebsiteGuardBan{}, tracks: map[string]*guardTrack{}}
	info, _ = svc.GetWebsiteGuard()
	if !info.Config.Enable {
		t.Fatalf("enable lost after restart")
	}
}
