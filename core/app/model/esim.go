package model

import "time"

// EsimAccount is one CTExcel number shown on System → ESIM. Password and
// Session (the site cookies) are stored encrypted; Snapshot is the JSON of the
// last successful query, kept so the card still shows data after a logout.
type EsimAccount struct {
	BaseModel
	Name       string     `json:"name" gorm:"not null"`
	Mobile     string     `json:"mobile" gorm:"not null"`
	Password   string     `json:"-"`
	Session    string     `json:"-"`
	Status     string     `json:"status"`
	Snapshot   string     `json:"-"`
	LastSyncAt *time.Time `json:"lastSyncAt"`
}
