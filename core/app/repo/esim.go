package repo

import (
	"github.com/1Panel-dev/1Panel/core/app/model"
	"github.com/1Panel-dev/1Panel/core/global"
	"gorm.io/gorm"
)

type IEsimRepo interface {
	Get(opts ...global.DBOption) (model.EsimAccount, error)
	GetList(opts ...global.DBOption) ([]model.EsimAccount, error)
	Create(account *model.EsimAccount) error
	Update(id uint, vars map[string]interface{}) error
	Delete(opts ...global.DBOption) error

	WithByMobile(mobile string) global.DBOption
}

func NewIEsimRepo() IEsimRepo {
	return &EsimRepo{}
}

type EsimRepo struct{}

func (u *EsimRepo) Get(opts ...global.DBOption) (model.EsimAccount, error) {
	var account model.EsimAccount
	db := global.DB
	for _, opt := range opts {
		db = opt(db)
	}
	err := db.First(&account).Error
	return account, err
}

func (u *EsimRepo) GetList(opts ...global.DBOption) ([]model.EsimAccount, error) {
	var accounts []model.EsimAccount
	db := global.DB.Model(&model.EsimAccount{})
	for _, opt := range opts {
		db = opt(db)
	}
	err := db.Find(&accounts).Error
	return accounts, err
}

func (u *EsimRepo) Create(account *model.EsimAccount) error {
	return global.DB.Create(account).Error
}

func (u *EsimRepo) Update(id uint, vars map[string]interface{}) error {
	return global.DB.Model(&model.EsimAccount{}).Where("id = ?", id).Updates(vars).Error
}

func (u *EsimRepo) Delete(opts ...global.DBOption) error {
	db := global.DB
	for _, opt := range opts {
		db = opt(db)
	}
	return db.Delete(&model.EsimAccount{}).Error
}

func (u *EsimRepo) WithByMobile(mobile string) global.DBOption {
	return func(g *gorm.DB) *gorm.DB {
		return g.Where("mobile = ?", mobile)
	}
}
