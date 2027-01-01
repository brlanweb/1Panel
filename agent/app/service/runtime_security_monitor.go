package service

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/1Panel-dev/1Panel/agent/app/dto"
	"github.com/1Panel-dev/1Panel/agent/app/model"
	"github.com/1Panel-dev/1Panel/agent/constant"
	"github.com/1Panel-dev/1Panel/agent/global"
	"github.com/1Panel-dev/1Panel/agent/utils/docker"
	"github.com/1Panel-dev/1Panel/agent/utils/runtimesec"
	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/client"
	"github.com/docker/docker/pkg/stdcopy"
	"gorm.io/gorm"
)

const (
	securityReconnectDelay   = 15 * time.Second
	securityAggregateWindow  = time.Hour
	securityMaxNewPerHour    = 1000
	securityAlertCooldown    = 10 * time.Minute
	securityAnalysisCooldown = 15 * time.Minute
	securityAnalysisDelay    = 30 * time.Second
	securityRetention        = 30 * 24 * time.Hour
	securityMaxLineBytes     = 1 << 20
)

type runtimeSecurityMonitor struct {
	scanMu     sync.Mutex
	analysisMu sync.Mutex
	receiving  atomic.Bool

	mu           sync.Mutex
	alertedAt    map[string]time.Time
	lastAnalysis time.Time

	// Only used by the collector goroutine.
	resumeAt    time.Time
	windowStart time.Time
	windowCount int
}

var securityMonitor = &runtimeSecurityMonitor{alertedAt: make(map[string]time.Time)}

// StartRuntimeSecurity runs until the agent exits.
func StartRuntimeSecurity() {
	if err := runtimeSecurityRepo.InterruptRunning(); err != nil {
		global.LOG.Errorf("reset interrupted security records failed: %v", err)
	}
	restoreBlockedAddresses()
	go securityMonitor.maintain()
	securityMonitor.collect()
}

func (m *runtimeSecurityMonitor) maintain() {
	for {
		if err := runtimeSecurityRepo.Prune(time.Now().Add(-securityRetention)); err != nil {
			global.LOG.Errorf("prune security records failed: %v", err)
		}
		if err := startDueSecurityScan(); err != nil {
			global.LOG.Warnf("scheduled security scan was not started: %v", err)
		}
		if missed, err := hasUnanalyzedSeriousEvent(); err != nil {
			global.LOG.Errorf("check unanalyzed security events failed: %v", err)
		} else if missed {
			securityMonitor.scheduleAnalysis()
		}
		time.Sleep(10 * time.Minute)
	}
}

func startDueSecurityScan() error {
	config, err := NewIRuntimeSecurityService().LoadConfig()
	if err != nil || config.ScanInterval == 0 {
		return err
	}
	last, err := runtimeSecurityRepo.GetScan()
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return err
	}
	if err == nil && time.Since(last.CreatedAt) < time.Duration(config.ScanInterval)*time.Hour {
		return nil
	}
	return startSecurityScan(false)
}

// hasUnanalyzedSeriousEvent finds serious events that arrived while the
// automatic analysis was still waiting for its next interval.
func hasUnanalyzedSeriousEvent() (bool, error) {
	last, err := runtimeSecurityRepo.LastAutoAnalysis()
	if err != nil {
		return false, err
	}
	since := time.Now().Add(-securityEvidenceWindow)
	if last.CreatedAt.After(since) {
		since = last.CreatedAt
	}
	// The most severe event comes first.
	events, err := runtimeSecurityRepo.ListEvents(since, 1)
	return len(events) > 0 && isSerious(events[0].Severity), err
}

func (m *runtimeSecurityMonitor) collect() {
	if last, err := runtimeSecurityRepo.LastEvent(); err == nil {
		m.resumeAt = last.LastSeenAt
	}
	previous := ""
	for {
		err := m.follow(context.Background())
		m.receiving.Store(false)
		// Report a persistent problem once instead of every few seconds.
		if message := errorText(err); message != previous {
			if message != "" {
				global.LOG.Warnf("security event stream stopped: %s", message)
			}
			previous = message
		}
		time.Sleep(securityReconnectDelay)
	}
}

func errorText(err error) string {
	if err == nil || client.IsErrNotFound(err) {
		return ""
	}
	return err.Error()
}

func (m *runtimeSecurityMonitor) follow(ctx context.Context) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	cli, err := docker.NewDockerClient()
	if err != nil {
		return err
	}
	defer cli.Close()
	info, err := cli.ContainerInspect(ctx, runtimesec.FalcoContainer)
	if err != nil {
		return err
	}
	if info.State == nil || !info.State.Running {
		return nil
	}
	resumeAt := m.resumeAt
	options := container.LogsOptions{ShowStdout: true, Follow: true}
	if !resumeAt.IsZero() {
		options.Since = resumeAt.UTC().Format(time.RFC3339Nano)
	}
	stream, err := cli.ContainerLogs(ctx, info.ID, options)
	if err != nil {
		return err
	}
	defer stream.Close()
	m.receiving.Store(true)

	reader, writer := io.Pipe()
	defer reader.Close()
	go func() {
		_, err := stdcopy.StdCopy(writer, io.Discard, stream)
		_ = writer.CloseWithError(err)
	}()
	lines := bufio.NewScanner(reader)
	lines.Buffer(make([]byte, 64<<10), securityMaxLineBytes)
	for lines.Scan() {
		event, err := runtimesec.ParseEvent(lines.Bytes())
		// Falco also prints plain text, and the log may replay the last event.
		if err != nil || !event.Time.After(resumeAt) {
			continue
		}
		m.resumeAt = event.Time
		m.handle(ctx, cli, event)
	}
	if errors.Is(lines.Err(), bufio.ErrTooLong) {
		m.resumeAt = time.Now()
	}
	return lines.Err()
}

func (m *runtimeSecurityMonitor) handle(ctx context.Context, cli *client.Client, event runtimesec.Event) {
	if event.ContainerID != "" {
		inspectCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		if info, err := cli.ContainerInspect(inspectCtx, event.ContainerID); err == nil {
			event.ContainerName = strings.TrimPrefix(info.Name, "/")
		}
		cancel()
	}
	tags, _ := json.Marshal(event.Tags)
	seenAt := event.Time.Local()
	record := model.SecurityEvent{
		Fingerprint: m.fingerprint(event), Rule: event.Rule, Severity: event.Severity, Output: event.Output,
		Tags: string(tags), ContainerID: event.ContainerID, ContainerName: event.ContainerName,
		ProcessName: event.ProcessName, CommandLine: event.CommandLine, User: event.User, File: event.File,
		RemoteIP: event.RemoteIP, Count: 1, FirstSeenAt: seenAt, LastSeenAt: seenAt,
	}
	created, err := runtimeSecurityRepo.SaveEvent(&record, securityAggregateWindow)
	if err != nil {
		global.LOG.Errorf("save security event failed: %v", err)
		return
	}
	if !created {
		return
	}
	m.windowCount++
	if !isSerious(event.Severity) {
		return
	}
	m.alert("event:"+event.Rule, event.Severity, event.Rule)
	m.scheduleAnalysis()
}

// fingerprint groups repeated events. When distinct events arrive in bulk only
// the rule is used, so an attacker cannot fill the disk with variations.
func (m *runtimeSecurityMonitor) fingerprint(event runtimesec.Event) string {
	if time.Since(m.windowStart) > time.Hour {
		m.windowStart, m.windowCount = time.Now(), 0
	}
	parts := []string{event.Rule}
	if m.windowCount < securityMaxNewPerHour {
		parts = append(parts, event.ContainerID, event.ProcessName, event.File, event.RemoteIP)
	}
	sum := sha256.Sum256([]byte(strings.Join(parts, "\x00")))
	return hex.EncodeToString(sum[:])
}

// scheduleAnalysis scans the host shortly after a serious event, so follow-up
// activity is included, and then hands the evidence to the model.
func (m *runtimeSecurityMonitor) scheduleAnalysis() {
	config, err := NewIRuntimeSecurityService().LoadConfig()
	if err != nil || !config.AutoAnalyze {
		return
	}
	if due, err := autoAnalysisDue(); err != nil || !due {
		return
	}
	// The analysis is only recorded after the scan, so also limit the scans.
	m.mu.Lock()
	defer m.mu.Unlock()
	if time.Since(m.lastAnalysis) < securityAnalysisCooldown {
		return
	}
	m.lastAnalysis = time.Now()
	time.AfterFunc(securityAnalysisDelay, func() {
		if err := startSecurityScan(true); err != nil {
			global.LOG.Warnf("security scan after an event was not started: %v", err)
		}
	})
}

func (m *runtimeSecurityMonitor) alert(key, severity, detail string) {
	config, err := NewIRuntimeSecurityService().LoadConfig()
	if err != nil || config.AlertMethod == "" {
		return
	}
	m.mu.Lock()
	for item, at := range m.alertedAt {
		if time.Since(at) >= securityAlertCooldown {
			delete(m.alertedAt, item)
		}
	}
	_, recent := m.alertedAt[key]
	if !recent {
		m.alertedAt[key] = time.Now()
	}
	m.mu.Unlock()
	if recent {
		return
	}
	go func() {
		alert := dto.AlertDTO{
			Type: constant.RuntimeSecurityAlertType, Title: "Runtime security", Method: config.AlertMethod,
			Status: constant.AlertEnable, SendCount: 1,
		}
		sender := NewAlertSender(alert, constant.RuntimeSecurityAlertType)
		sender.skipDailyQuota = true
		sender.ResourceSend(severity, []dto.Param{
			{Index: "1", Key: "level", Value: severity},
			{Index: "2", Key: "detail", Value: runtimesec.Redact(detail)},
		})
	}()
}
