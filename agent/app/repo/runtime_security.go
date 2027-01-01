package repo

import (
	"time"

	"github.com/1Panel-dev/1Panel/agent/app/model"
	"github.com/1Panel-dev/1Panel/agent/constant"
	"github.com/1Panel-dev/1Panel/agent/global"
	"gorm.io/gorm"
)

type RuntimeSecurityRepo struct{}

type IRuntimeSecurityRepo interface {
	SaveEvent(event *model.SecurityEvent, window time.Duration) (bool, error)
	PageEvents(page, size int, opts ...DBOption) (int64, []model.SecurityEvent, error)
	ListEvents(since time.Time, limit int) ([]model.SecurityEvent, error)
	LastEvent() (model.SecurityEvent, error)
	WithEventInfo(info string) DBOption
	WithSeverity(severity string) DBOption

	PageScans(page, size int, opts ...DBOption) (int64, []model.SecurityScan, error)
	GetScan(opts ...DBOption) (model.SecurityScan, error)
	PageAnalyses(page, size int, opts ...DBOption) (int64, []model.SecurityAnalysis, error)
	LastAutoAnalysis() (model.SecurityAnalysis, error)
	PageActions(page, size int, opts ...DBOption) (int64, []model.SecurityAction, error)
	ListActions(opts ...DBOption) ([]model.SecurityAction, error)
	GetAction(id uint) (model.SecurityAction, error)
	ClaimAction(id uint, from []string, operator string) (bool, error)
	CountAutomatic(since time.Time) (int64, error)
	CountPending() (int64, error)
	WithAnalysisID(id uint) DBOption
	WithAction(action string) DBOption

	Create(record interface{}) error
	Save(record interface{}) error
	InterruptRunning() error
	Prune(before time.Time) error
}

func NewIRuntimeSecurityRepo() IRuntimeSecurityRepo {
	return &RuntimeSecurityRepo{}
}

func pageSecurityRecords[T any](page, size int, order string, opts ...DBOption) (int64, []T, error) {
	db := global.DB.Model(new(T))
	for _, opt := range opts {
		db = opt(db)
	}
	var (
		count   int64
		records []T
	)
	if err := db.Count(&count).Error; err != nil {
		return 0, nil, err
	}
	err := db.Order(order).Limit(size).Offset(size * (page - 1)).Find(&records).Error
	return count, records, err
}

// SaveEvent adds to a recent event with the same fingerprint, or creates one.
// It reports whether a new record was created.
func (r *RuntimeSecurityRepo) SaveEvent(event *model.SecurityEvent, window time.Duration) (bool, error) {
	result := global.DB.Model(&model.SecurityEvent{}).
		Where("fingerprint = ? AND last_seen_at >= ?", event.Fingerprint, event.LastSeenAt.Add(-window)).
		Updates(map[string]interface{}{
			"count":        gorm.Expr("count + 1"),
			"last_seen_at": event.LastSeenAt,
			"output":       event.Output,
		})
	if result.Error != nil || result.RowsAffected > 0 {
		return false, result.Error
	}
	return true, global.DB.Create(event).Error
}

func (r *RuntimeSecurityRepo) PageEvents(page, size int, opts ...DBOption) (int64, []model.SecurityEvent, error) {
	return pageSecurityRecords[model.SecurityEvent](page, size, "last_seen_at desc", opts...)
}

func (r *RuntimeSecurityRepo) ListEvents(since time.Time, limit int) ([]model.SecurityEvent, error) {
	var events []model.SecurityEvent
	err := global.DB.Where("last_seen_at >= ?", since).
		Order("CASE severity WHEN 'critical' THEN 0 WHEN 'high' THEN 1 WHEN 'medium' THEN 2 ELSE 3 END, last_seen_at desc").
		Limit(limit).Find(&events).Error
	return events, err
}

func (r *RuntimeSecurityRepo) LastEvent() (model.SecurityEvent, error) {
	var event model.SecurityEvent
	err := global.DB.Order("last_seen_at desc").Limit(1).Find(&event).Error
	return event, err
}

func (r *RuntimeSecurityRepo) WithEventInfo(info string) DBOption {
	return func(db *gorm.DB) *gorm.DB {
		if info == "" {
			return db
		}
		like := "%" + info + "%"
		return db.Where("rule LIKE ? OR output LIKE ? OR container_name LIKE ? OR remote_ip LIKE ?", like, like, like, like)
	}
}

func (r *RuntimeSecurityRepo) WithSeverity(severity string) DBOption {
	return func(db *gorm.DB) *gorm.DB {
		if severity == "" {
			return db
		}
		return db.Where("severity = ?", severity)
	}
}

func (r *RuntimeSecurityRepo) PageScans(page, size int, opts ...DBOption) (int64, []model.SecurityScan, error) {
	return pageSecurityRecords[model.SecurityScan](page, size, "id desc", opts...)
}

func (r *RuntimeSecurityRepo) GetScan(opts ...DBOption) (model.SecurityScan, error) {
	var scan model.SecurityScan
	db := global.DB
	for _, opt := range opts {
		db = opt(db)
	}
	err := db.Order("id desc").First(&scan).Error
	return scan, err
}

func (r *RuntimeSecurityRepo) PageAnalyses(page, size int, opts ...DBOption) (int64, []model.SecurityAnalysis, error) {
	return pageSecurityRecords[model.SecurityAnalysis](page, size, "id desc", opts...)
}

// LastAutoAnalysis returns an empty record when none exists.
func (r *RuntimeSecurityRepo) LastAutoAnalysis() (model.SecurityAnalysis, error) {
	var analysis model.SecurityAnalysis
	err := global.DB.Where(&model.SecurityAnalysis{Trigger: constant.SecurityTriggerAuto}).
		Order("id desc").Limit(1).Find(&analysis).Error
	return analysis, err
}

func (r *RuntimeSecurityRepo) PageActions(page, size int, opts ...DBOption) (int64, []model.SecurityAction, error) {
	return pageSecurityRecords[model.SecurityAction](page, size, "id desc", opts...)
}

func (r *RuntimeSecurityRepo) ListActions(opts ...DBOption) ([]model.SecurityAction, error) {
	var actions []model.SecurityAction
	db := global.DB
	for _, opt := range opts {
		db = opt(db)
	}
	err := db.Find(&actions).Error
	return actions, err
}

func (r *RuntimeSecurityRepo) GetAction(id uint) (model.SecurityAction, error) {
	var action model.SecurityAction
	err := global.DB.Where("id = ?", id).First(&action).Error
	return action, err
}

// ClaimAction moves an action to Executing only from an expected status, so
// two requests can never run the same action twice.
func (r *RuntimeSecurityRepo) ClaimAction(id uint, from []string, operator string) (bool, error) {
	result := global.DB.Model(&model.SecurityAction{}).
		Where("id = ? AND status IN ?", id, from).
		Updates(map[string]interface{}{"status": constant.SecurityStatusExecuting, "operator": operator, "message": ""})
	return result.RowsAffected == 1, result.Error
}

func (r *RuntimeSecurityRepo) CountAutomatic(since time.Time) (int64, error) {
	var count int64
	err := global.DB.Model(&model.SecurityAction{}).Where("automatic = ? AND executed_at >= ?", true, since).Count(&count).Error
	return count, err
}

func (r *RuntimeSecurityRepo) CountPending() (int64, error) {
	var count int64
	err := global.DB.Model(&model.SecurityAction{}).Where("status = ?", constant.SecurityStatusPending).Count(&count).Error
	return count, err
}

func (r *RuntimeSecurityRepo) WithAnalysisID(id uint) DBOption {
	return func(db *gorm.DB) *gorm.DB {
		if id == 0 {
			return db
		}
		return db.Where("analysis_id = ?", id)
	}
}

func (r *RuntimeSecurityRepo) WithAction(action string) DBOption {
	return func(db *gorm.DB) *gorm.DB {
		return db.Where("action = ?", action)
	}
}

func (r *RuntimeSecurityRepo) Create(record interface{}) error {
	return global.DB.Create(record).Error
}

func (r *RuntimeSecurityRepo) Save(record interface{}) error {
	return global.DB.Save(record).Error
}

func (r *RuntimeSecurityRepo) InterruptRunning() error {
	for _, record := range []interface{}{&model.SecurityScan{}, &model.SecurityAnalysis{}, &model.SecurityAction{}} {
		if err := global.DB.Model(record).Where("status = ?", constant.SecurityStatusExecuting).
			Updates(map[string]interface{}{"status": constant.SecurityStatusFailed, "message": constant.InterruptedMsg}).Error; err != nil {
			return err
		}
	}
	return nil
}

// Prune keeps response actions: they hold the data needed for a rollback.
func (r *RuntimeSecurityRepo) Prune(before time.Time) error {
	if err := global.DB.Where("last_seen_at < ?", before).Delete(&model.SecurityEvent{}).Error; err != nil {
		return err
	}
	if err := global.DB.Where("created_at < ?", before).Delete(&model.SecurityScan{}).Error; err != nil {
		return err
	}
	return global.DB.Where("created_at < ?", before).Delete(&model.SecurityAnalysis{}).Error
}
