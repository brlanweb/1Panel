package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/1Panel-dev/1Panel/agent/app/dto"
	"github.com/1Panel-dev/1Panel/agent/app/model"
	"github.com/1Panel-dev/1Panel/agent/app/repo"
	"github.com/1Panel-dev/1Panel/agent/app/task"
	"github.com/1Panel-dev/1Panel/agent/buserr"
	"github.com/1Panel-dev/1Panel/agent/constant"
	"github.com/1Panel-dev/1Panel/agent/global"
	"github.com/1Panel-dev/1Panel/agent/utils/compose"
	"github.com/1Panel-dev/1Panel/agent/utils/docker"
	"github.com/1Panel-dev/1Panel/agent/utils/runtimesec"
	terminalai "github.com/1Panel-dev/1Panel/agent/utils/terminal/ai"
	"github.com/containerd/errdefs"
	"github.com/docker/docker/api/types/container"
	"gorm.io/gorm"
)

const (
	runtimeSecurityConfigKey = "RuntimeSecurityConfig"

	securityScanTimeout     = 10 * time.Minute
	securityAnalysisTimeout = 3 * time.Minute
	securityMaxFindings     = 500
	securityMaxEvidence     = 200

	// Automatic analyses cost tokens, so they run at most once per interval.
	// The evidence window is longer to leave no gap between two of them.
	securityAutoAnalysisInterval = 24 * time.Hour
	securityEvidenceWindow       = securityAutoAnalysisInterval + time.Hour
)

type RuntimeSecurityService struct{}

type IRuntimeSecurityService interface {
	LoadStatus(ctx context.Context) (dto.RuntimeSecurityStatus, error)
	LoadConfig() (dto.RuntimeSecurityConfig, error)
	UpdateConfig(req dto.RuntimeSecurityConfig) error
	Install(req dto.RuntimeSecurityInstall) error
	Operate(ctx context.Context, req dto.RuntimeSecurityOperate) error

	SearchEvents(req dto.SecurityEventSearch) (int64, []model.SecurityEvent, error)
	StartScan() error
	SearchScans(req dto.PageInfo) (int64, []dto.SecurityScanInfo, error)
	Analyze(req dto.SecurityAnalyze) (dto.SecurityAnalyzeResult, error)
	SearchAnalyses(req dto.PageInfo) (int64, []dto.SecurityAnalysisInfo, error)
	SearchActions(req dto.SecurityActionSearch) (int64, []model.SecurityAction, error)
	OperateAction(req dto.SecurityActionOperate, operator string, clientIPs []string) error
}

func NewIRuntimeSecurityService() IRuntimeSecurityService {
	return &RuntimeSecurityService{}
}

func runtimeSecurityDir(name string) string {
	return filepath.Join(global.Dir.DataDir, "runtime-security", name)
}

// falcoTracefs checks the kernel features required by the modern eBPF probe.
func falcoTracefs() (string, error) {
	if _, err := os.Stat("/sys/kernel/btf/vmlinux"); err != nil {
		return "", buserr.New("ErrSecurityUnsupported")
	}
	for _, path := range []string{"/sys/kernel/tracing", "/sys/kernel/debug/tracing"} {
		if _, err := os.Stat(filepath.Join(path, "events")); err == nil {
			return path, nil
		}
	}
	return "", buserr.New("ErrSecurityUnsupported")
}

func (u *RuntimeSecurityService) LoadStatus(ctx context.Context) (dto.RuntimeSecurityStatus, error) {
	status := dto.RuntimeSecurityStatus{Version: runtimesec.FalcoVersion, IsReceiving: securityMonitor.receiving.Load()}
	if _, err := falcoTracefs(); err != nil {
		status.Message = err.Error()
	} else {
		status.IsSupported = true
	}
	event, err := runtimeSecurityRepo.LastEvent()
	if err != nil {
		return status, err
	}
	if event.ID != 0 {
		status.LastEventAt = &event.LastSeenAt
	}
	if status.PendingActions, err = runtimeSecurityRepo.CountPending(); err != nil {
		return status, err
	}

	client, err := docker.NewDockerClient()
	if err != nil {
		status.Message = err.Error()
		return status, nil
	}
	defer client.Close()
	info, err := client.ContainerInspect(ctx, runtimesec.FalcoContainer)
	if err != nil {
		if !errdefs.IsNotFound(err) {
			status.Message = err.Error()
		}
		return status, nil
	}
	status.IsExist = true
	if info.State != nil {
		status.IsActive = info.State.Running && !info.State.Restarting
		if !status.IsActive && info.State.Error != "" {
			status.Message = info.State.Error
		}
	}
	return status, nil
}

func (u *RuntimeSecurityService) LoadConfig() (dto.RuntimeSecurityConfig, error) {
	config := dto.RuntimeSecurityConfig{AutoActions: []string{}, TrustedIPs: []string{}}
	value, err := settingRepo.GetValueByKey(runtimeSecurityConfigKey)
	if errors.Is(err, gorm.ErrRecordNotFound) || (err == nil && value == "") {
		return config, nil
	}
	if err != nil {
		return config, err
	}
	err = json.Unmarshal([]byte(value), &config)
	return config, err
}

func (u *RuntimeSecurityService) UpdateConfig(req dto.RuntimeSecurityConfig) error {
	if req.AccountID == 0 && (req.AutoAnalyze || len(req.AutoActions) > 0) {
		return buserr.New("ErrSecurityNoModel")
	}
	if req.AccountID != 0 {
		if _, _, err := terminalai.ResolveGeneratorConfig(req.AccountID); err != nil {
			return err
		}
	}
	value, err := json.Marshal(req)
	if err != nil {
		return err
	}
	return settingRepo.UpdateOrCreate(runtimeSecurityConfigKey, string(value))
}

func (u *RuntimeSecurityService) Install(req dto.RuntimeSecurityInstall) error {
	tracefs, err := falcoTracefs()
	if err != nil {
		return err
	}
	installTask, err := task.NewTaskWithOps("Falco", task.TaskInstall, task.TaskScopeSystem, req.TaskID, 0)
	if err != nil {
		return err
	}
	installTask.AddSubTask("Falco "+runtimesec.FalcoVersion, func(t *task.Task) error {
		composePath, err := runtimesec.WriteFalcoFiles(runtimeSecurityDir("falco"), tracefs)
		if err != nil {
			return err
		}
		if err := compose.UpWithTask(composePath, t, false, runtimesec.FalcoContainer); err != nil {
			return err
		}
		return waitFalcoRunning(t.TaskCtx)
	}, nil)
	go func() {
		if err := installTask.Execute(); err != nil {
			global.LOG.Errorf("install falco failed: %v", err)
		}
	}()
	return nil
}

// waitFalcoRunning watches the container long enough to notice a crash loop,
// for example when the kernel rejects the probe.
func waitFalcoRunning(ctx context.Context) error {
	client, err := docker.NewDockerClient()
	if err != nil {
		return err
	}
	defer client.Close()
	for i := 0; i < 5; i++ {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(3 * time.Second):
		}
		info, err := client.ContainerInspect(ctx, runtimesec.FalcoContainer)
		if err != nil {
			return err
		}
		if info.State == nil || !info.State.Running || info.State.Restarting || info.RestartCount > 0 {
			return fmt.Errorf("falco did not stay running, check the log of container %s", runtimesec.FalcoContainer)
		}
	}
	return nil
}

func (u *RuntimeSecurityService) Operate(ctx context.Context, req dto.RuntimeSecurityOperate) error {
	if req.Operation == "uninstall" {
		dir := runtimeSecurityDir("falco")
		if output, err := compose.Down(filepath.Join(dir, "docker-compose.yml"), runtimesec.FalcoContainer); err != nil {
			return fmt.Errorf("%s: %w", output, err)
		}
		return os.RemoveAll(dir)
	}
	client, err := docker.NewDockerClient()
	if err != nil {
		return err
	}
	defer client.Close()
	switch req.Operation {
	case "start":
		return client.ContainerStart(ctx, runtimesec.FalcoContainer, container.StartOptions{})
	case "stop":
		return client.ContainerStop(ctx, runtimesec.FalcoContainer, container.StopOptions{})
	default:
		return client.ContainerRestart(ctx, runtimesec.FalcoContainer, container.StopOptions{})
	}
}

func (u *RuntimeSecurityService) SearchEvents(req dto.SecurityEventSearch) (int64, []model.SecurityEvent, error) {
	return runtimeSecurityRepo.PageEvents(req.Page, req.PageSize, runtimeSecurityRepo.WithEventInfo(req.Info), runtimeSecurityRepo.WithSeverity(req.Severity))
}

func (u *RuntimeSecurityService) StartScan() error {
	return startSecurityScan(false)
}

// startSecurityScan runs one scan at a time. analyze requests an automatic AI
// analysis afterwards; otherwise it only follows when serious findings exist.
func startSecurityScan(analyze bool) error {
	if !securityMonitor.scanMu.TryLock() {
		return buserr.New("ErrSecurityBusy")
	}
	record := model.SecurityScan{Status: constant.SecurityStatusExecuting}
	if err := runtimeSecurityRepo.Create(&record); err != nil {
		securityMonitor.scanMu.Unlock()
		return err
	}
	go func() {
		serious := runSecurityScan(&record)
		securityMonitor.scanMu.Unlock()
		if !analyze && !serious {
			return
		}
		if err := startAutoAnalysis(record.ID); err != nil {
			global.LOG.Warnf("automatic security analysis was not started: %v", err)
		}
	}()
	return nil
}

// autoAnalysisDue reads the saved records, so restarting the agent does not
// reset the limit. Failed analyses count too: they may have used tokens.
func autoAnalysisDue() (bool, error) {
	last, err := runtimeSecurityRepo.LastAutoAnalysis()
	if err != nil {
		return false, err
	}
	return last.ID == 0 || time.Since(last.CreatedAt) >= securityAutoAnalysisInterval, nil
}

func startAutoAnalysis(scanID uint) error {
	config, err := NewIRuntimeSecurityService().LoadConfig()
	if err != nil || !config.AutoAnalyze {
		return err
	}
	if due, err := autoAnalysisDue(); err != nil || !due {
		return err
	}
	return startSecurityAnalysis(config, scanID, constant.SecurityTriggerAuto, config.Language)
}

func runSecurityScan(record *model.SecurityScan) bool {
	ctx, cancel := context.WithTimeout(context.Background(), securityScanTimeout)
	defer cancel()
	result, scanErr := runtimesec.NewScanner().Scan(ctx)
	if len(result.Findings) > securityMaxFindings {
		result.Warnings = append(result.Warnings, fmt.Sprintf("only the first %d of %d findings were saved", securityMaxFindings, len(result.Findings)))
		result.Findings = result.Findings[:securityMaxFindings]
	}
	findings, _ := json.Marshal(result.Findings)
	warnings, _ := json.Marshal(result.Warnings)
	now := time.Now()
	record.Findings, record.Warnings, record.FinishedAt = string(findings), string(warnings), &now
	record.Status = constant.SecurityStatusSuccess
	if scanErr != nil {
		record.Status, record.Message = constant.SecurityStatusFailed, scanErr.Error()
	}
	if err := runtimeSecurityRepo.Save(record); err != nil {
		global.LOG.Errorf("save security scan failed: %v", err)
		return false
	}
	// Findings are sorted by severity.
	if len(result.Findings) == 0 || !isSerious(result.Findings[0].Severity) {
		return false
	}
	securityMonitor.alert("scan", result.Findings[0].Severity, fmt.Sprintf("%s %s", result.Findings[0].Code, result.Findings[0].Target))
	return true
}

func isSerious(severity string) bool {
	return runtimesec.SeverityRank(severity) >= runtimesec.SeverityRank(runtimesec.SeverityHigh)
}

func (u *RuntimeSecurityService) SearchScans(req dto.PageInfo) (int64, []dto.SecurityScanInfo, error) {
	total, scans, err := runtimeSecurityRepo.PageScans(req.Page, req.PageSize)
	if err != nil {
		return 0, nil, err
	}
	items := make([]dto.SecurityScanInfo, 0, len(scans))
	for _, scan := range scans {
		item := dto.SecurityScanInfo{SecurityScan: scan, Findings: []runtimesec.Finding{}, Warnings: []string{}}
		_ = json.Unmarshal([]byte(scan.Findings), &item.Findings)
		_ = json.Unmarshal([]byte(scan.Warnings), &item.Warnings)
		items = append(items, item)
	}
	return total, items, nil
}

// Analyze reports a host without anything to analyze as a normal result.
func (u *RuntimeSecurityService) Analyze(req dto.SecurityAnalyze) (dto.SecurityAnalyzeResult, error) {
	config, err := u.LoadConfig()
	if err != nil {
		return dto.SecurityAnalyzeResult{}, err
	}
	err = startSecurityAnalysis(config, req.ScanID, constant.SecurityTriggerManual, req.Language)
	var reason buserr.BusinessError
	if errors.As(err, &reason) && reason.Msg == "ErrSecurityNoEvidence" {
		return dto.SecurityAnalyzeResult{}, nil
	}
	return dto.SecurityAnalyzeResult{Started: err == nil}, err
}

func startSecurityAnalysis(config dto.RuntimeSecurityConfig, scanID uint, trigger, language string) error {
	if config.AccountID == 0 {
		return buserr.New("ErrSecurityNoModel")
	}
	events, findings, usedScanID, err := loadSecurityEvidence(scanID)
	if err != nil {
		return err
	}
	if len(events) == 0 && len(findings) == 0 {
		return buserr.New("ErrSecurityNoEvidence")
	}
	if !securityMonitor.analysisMu.TryLock() {
		return buserr.New("ErrSecurityBusy")
	}
	record := model.SecurityAnalysis{ScanID: usedScanID, Trigger: trigger, Status: constant.SecurityStatusExecuting}
	if err := runtimeSecurityRepo.Create(&record); err != nil {
		securityMonitor.analysisMu.Unlock()
		return err
	}
	go func() {
		defer securityMonitor.analysisMu.Unlock()
		verdict, err := requestSecurityVerdict(config.AccountID, events, findings, language, &record)
		if err != nil {
			record.Status, record.Message = constant.SecurityStatusFailed, err.Error()
		} else {
			chain, _ := json.Marshal(verdict.AttackChain)
			record.Status, record.Severity = constant.SecurityStatusSuccess, verdict.Severity
			record.Summary, record.AttackChain = verdict.Summary, string(chain)
		}
		if err := runtimeSecurityRepo.Save(&record); err != nil {
			global.LOG.Errorf("save security analysis failed: %v", err)
			return
		}
		if record.Status == constant.SecurityStatusSuccess {
			handleSecurityVerdict(config, record.ID, verdict)
		}
	}()
	return nil
}

func loadSecurityEvidence(scanID uint) ([]runtimesec.Event, []runtimesec.Finding, uint, error) {
	since := time.Now().Add(-securityEvidenceWindow)
	rows, err := runtimeSecurityRepo.ListEvents(since, securityMaxEvidence)
	if err != nil {
		return nil, nil, 0, err
	}
	events := make([]runtimesec.Event, 0, len(rows))
	for _, row := range rows {
		event := runtimesec.Event{
			Time: row.LastSeenAt, Rule: row.Rule, Severity: row.Severity, Output: row.Output,
			ContainerID: row.ContainerID, ContainerName: row.ContainerName, ProcessName: row.ProcessName,
			CommandLine: row.CommandLine, User: row.User, File: row.File, RemoteIP: row.RemoteIP,
		}
		_ = json.Unmarshal([]byte(row.Tags), &event.Tags)
		events = append(events, event)
	}

	options := []repo.DBOption{repo.WithByStatus(constant.SecurityStatusSuccess)}
	if scanID != 0 {
		options = append(options, repo.WithByID(scanID))
	}
	scan, err := runtimeSecurityRepo.GetScan(options...)
	if errors.Is(err, gorm.ErrRecordNotFound) && scanID == 0 {
		return events, nil, 0, nil
	}
	if err != nil {
		return nil, nil, 0, err
	}
	// Process findings go stale quickly, so an old scan is only used on request.
	if scanID == 0 && scan.CreatedAt.Before(since) {
		return events, nil, 0, nil
	}
	var findings []runtimesec.Finding
	if err := json.Unmarshal([]byte(scan.Findings), &findings); err != nil {
		return nil, nil, 0, err
	}
	return events, findings, scan.ID, nil
}

func requestSecurityVerdict(accountID uint, events []runtimesec.Event, findings []runtimesec.Finding, language string, record *model.SecurityAnalysis) (runtimesec.Verdict, error) {
	config, _, err := terminalai.ResolveGeneratorConfig(accountID)
	if err != nil {
		return runtimesec.Verdict{}, err
	}
	record.Model = config.Model
	client, err := terminalai.NewClient(terminalai.ClientConfig{
		Provider: config.Provider, BaseURL: config.BaseURL, APIKey: config.APIKey, Model: config.Model,
		APIType: config.APIType, AuthMode: config.AuthMode, MaxTokens: 4096, Timeout: securityAnalysisTimeout,
	})
	if err != nil {
		return runtimesec.Verdict{}, err
	}
	candidates := runtimesec.BuildCandidates(events, findings)
	system, user, err := runtimesec.BuildPrompt(events, findings, candidates, language)
	if err != nil {
		return runtimesec.Verdict{}, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), securityAnalysisTimeout)
	defer cancel()
	response, err := client.ChatCompletion(ctx, terminalai.ChatCompletionRequest{
		Messages:  []terminalai.ChatMessage{{Role: "system", Content: system}, {Role: "user", Content: user}},
		MaxTokens: 4096,
	})
	if err != nil {
		return runtimesec.Verdict{}, err
	}
	record.TotalTokens = response.Usage.TotalTokens
	return runtimesec.ParseVerdict(response.Content, candidates)
}

func (u *RuntimeSecurityService) SearchAnalyses(req dto.PageInfo) (int64, []dto.SecurityAnalysisInfo, error) {
	total, analyses, err := runtimeSecurityRepo.PageAnalyses(req.Page, req.PageSize)
	if err != nil {
		return 0, nil, err
	}
	items := make([]dto.SecurityAnalysisInfo, 0, len(analyses))
	for _, analysis := range analyses {
		item := dto.SecurityAnalysisInfo{SecurityAnalysis: analysis, AttackChain: []string{}}
		_ = json.Unmarshal([]byte(analysis.AttackChain), &item.AttackChain)
		items = append(items, item)
	}
	return total, items, nil
}

func (u *RuntimeSecurityService) SearchActions(req dto.SecurityActionSearch) (int64, []model.SecurityAction, error) {
	return runtimeSecurityRepo.PageActions(req.Page, req.PageSize, repo.WithByStatus(req.Status), runtimeSecurityRepo.WithAnalysisID(req.AnalysisID))
}
