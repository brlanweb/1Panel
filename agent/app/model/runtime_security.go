package model

import "time"

// SecurityEvent aggregates repeated Falco events with the same fingerprint, so
// a noisy or malicious process cannot flood the database.
type SecurityEvent struct {
	BaseModel
	Fingerprint   string    `gorm:"type:varchar(64);not null;index" json:"-"`
	Rule          string    `gorm:"type:text;not null" json:"rule"`
	Severity      string    `gorm:"type:varchar(16);not null;index" json:"severity"`
	Output        string    `gorm:"type:text" json:"output"`
	Tags          string    `gorm:"type:text" json:"tags"`
	ContainerID   string    `gorm:"type:varchar(64)" json:"containerId"`
	ContainerName string    `gorm:"type:text" json:"containerName"`
	ProcessName   string    `gorm:"type:text" json:"processName"`
	CommandLine   string    `gorm:"type:text" json:"commandLine"`
	User          string    `gorm:"type:text" json:"user"`
	File          string    `gorm:"type:text" json:"file"`
	RemoteIP      string    `gorm:"type:varchar(64)" json:"remoteIp"`
	Count         uint      `gorm:"not null;default:1" json:"count"`
	FirstSeenAt   time.Time `json:"firstSeenAt"`
	LastSeenAt    time.Time `gorm:"index" json:"lastSeenAt"`
}

type SecurityScan struct {
	BaseModel
	Status     string     `gorm:"type:varchar(16);not null" json:"status"`
	Message    string     `gorm:"type:text" json:"message"`
	Findings   string     `gorm:"type:text" json:"-"`
	Warnings   string     `gorm:"type:text" json:"-"`
	FinishedAt *time.Time `json:"finishedAt"`
}

type SecurityAnalysis struct {
	BaseModel
	ScanID      uint   `gorm:"index" json:"scanId"`
	Trigger     string `gorm:"type:varchar(16);not null" json:"trigger"`
	Status      string `gorm:"type:varchar(16);not null" json:"status"`
	Message     string `gorm:"type:text" json:"message"`
	Severity    string `gorm:"type:varchar(16)" json:"severity"`
	Summary     string `gorm:"type:text" json:"summary"`
	AttackChain string `gorm:"type:text" json:"-"`
	Model       string `gorm:"type:varchar(256)" json:"model"`
	TotalTokens int    `json:"totalTokens"`
}

// SecurityAction is one response step. Target, PID and StartTicks always come
// from evidence collected by the panel, never from model output.
type SecurityAction struct {
	BaseModel
	AnalysisID   uint       `gorm:"index" json:"analysisId"`
	Action       string     `gorm:"type:varchar(32);not null" json:"action"`
	Target       string     `gorm:"type:text;not null" json:"target"`
	Reason       string     `gorm:"type:text" json:"reason"`
	PID          int32      `json:"pid"`
	StartTicks   uint64     `json:"-"`
	Status       string     `gorm:"type:varchar(16);not null;index" json:"status"`
	Message      string     `gorm:"type:text" json:"message"`
	Automatic    bool       `gorm:"not null;default:false" json:"automatic"`
	Operator     string     `gorm:"type:varchar(256)" json:"operator"`
	RollbackData string     `gorm:"type:text" json:"-"`
	ExecutedAt   *time.Time `json:"executedAt"`
}
