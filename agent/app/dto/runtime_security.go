package dto

import (
	"time"

	"github.com/1Panel-dev/1Panel/agent/app/model"
	"github.com/1Panel-dev/1Panel/agent/utils/runtimesec"
)

type RuntimeSecurityStatus struct {
	IsSupported    bool       `json:"isSupported"`
	IsExist        bool       `json:"isExist"`
	IsActive       bool       `json:"isActive"`
	IsReceiving    bool       `json:"isReceiving"`
	Version        string     `json:"version"`
	Message        string     `json:"message"`
	LastEventAt    *time.Time `json:"lastEventAt"`
	PendingActions int64      `json:"pendingActions"`
}

type RuntimeSecurityConfig struct {
	AccountID   uint     `json:"accountId"`
	AutoAnalyze bool     `json:"autoAnalyze"`
	AutoActions []string `json:"autoActions" validate:"max=3,dive,oneof=block_ip stop_container quarantine_file"`
	TrustedIPs  []string `json:"trustedIps" validate:"max=200,dive,ip|cidr"`
	// ScanInterval is in hours; 0 disables scheduled scans.
	ScanInterval uint   `json:"scanInterval" validate:"max=168"`
	AlertMethod  string `json:"alertMethod" validate:"max=256"`
	Language     string `json:"language" validate:"max=32"`
}

type RuntimeSecurityInstall struct {
	TaskID string `json:"taskID"`
}

type RuntimeSecurityOperate struct {
	Operation string `json:"operation" validate:"required,oneof=start stop restart uninstall"`
}

type SecurityEventSearch struct {
	PageInfo
	Info     string `json:"info"`
	Severity string `json:"severity" validate:"omitempty,oneof=critical high medium low"`
}

type SecurityScanInfo struct {
	model.SecurityScan
	Findings []runtimesec.Finding `json:"findings"`
	Warnings []string             `json:"warnings"`
}

type SecurityAnalyze struct {
	ScanID   uint   `json:"scanId"`
	Language string `json:"language" validate:"max=32"`
}

// SecurityAnalyzeResult has Started false when there is nothing to analyze.
type SecurityAnalyzeResult struct {
	Started bool `json:"started"`
}

type SecurityAnalysisInfo struct {
	model.SecurityAnalysis
	AttackChain []string `json:"attackChain"`
}

type SecurityActionSearch struct {
	PageInfo
	Status     string `json:"status"`
	AnalysisID uint   `json:"analysisId"`
}

type SecurityActionOperate struct {
	ID        uint   `json:"id" validate:"required"`
	Operation string `json:"operation" validate:"required,oneof=execute rollback ignore"`
}
