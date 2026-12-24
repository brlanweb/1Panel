package migrations

import (
	"encoding/json"
	"testing"

	"github.com/1Panel-dev/1Panel/core/app/dto"
	"github.com/1Panel-dev/1Panel/core/app/model"
	"github.com/1Panel-dev/1Panel/core/init/migration/helper"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

func TestAddEsimPutsMenuUnderSystem(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&model.Setting{}); err != nil {
		t.Fatal(err)
	}
	menus, _ := json.Marshal(systemMenuWith(
		dto.ShowMenu{ID: "78", Label: "NetworkManage", Path: "/hosts/network", Sort: 700, IsShow: true},
	))
	if err := db.Create(&model.Setting{Key: "HideMenu", Value: string(menus)}).Error; err != nil {
		t.Fatal(err)
	}

	// Running twice must not duplicate the entry.
	for i := 0; i < 2; i++ {
		if err := AddEsim.Migrate(db); err != nil {
			t.Fatal(err)
		}
	}

	var setting model.Setting
	if err := db.Where("key = ?", "HideMenu").First(&setting).Error; err != nil {
		t.Fatal(err)
	}
	var got []dto.ShowMenu
	if err := json.Unmarshal([]byte(setting.Value), &got); err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || len(got[0].Children) != 2 || got[0].Children[1].Path != "/hosts/esim" || !got[0].Children[1].IsShow {
		t.Fatalf("menus: %+v", got)
	}
	if !db.Migrator().HasTable(&model.EsimAccount{}) {
		t.Fatal("esim_accounts was not created")
	}
}

func TestDefaultMenusHaveUniqueEsimID(t *testing.T) {
	var defaults []dto.ShowMenu
	if err := json.Unmarshal([]byte(helper.LoadMenus()), &defaults); err != nil {
		t.Fatal(err)
	}
	count := 0
	var walk func([]dto.ShowMenu)
	walk = func(items []dto.ShowMenu) {
		for _, item := range items {
			if item.ID == "80" {
				count++
			}
			walk(item.Children)
		}
	}
	walk(defaults)
	if count != 1 || findMenuByPath(defaults, "/hosts/esim") == nil {
		t.Fatalf("menu ID 80 is used %d times", count)
	}
}
