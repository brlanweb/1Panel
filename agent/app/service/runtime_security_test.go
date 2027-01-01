package service

import (
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/1Panel-dev/1Panel/agent/app/dto"
	"github.com/1Panel-dev/1Panel/agent/app/model"
	"github.com/1Panel-dev/1Panel/agent/constant"
	"github.com/1Panel-dev/1Panel/agent/global"
	"github.com/1Panel-dev/1Panel/agent/utils/re"
	"github.com/1Panel-dev/1Panel/agent/utils/runtimesec"
	"github.com/glebarez/sqlite"
	"github.com/sirupsen/logrus"
	"gorm.io/gorm"
)

func setupRuntimeSecurityTest(t *testing.T) {
	t.Helper()
	re.Init()
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "test.db")), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&model.Setting{}, &model.SecurityEvent{}, &model.SecurityScan{}, &model.SecurityAnalysis{}, &model.SecurityAction{}); err != nil {
		t.Fatal(err)
	}
	oldDB, oldLog, oldDir := global.DB, global.LOG, global.Dir.DataDir
	global.DB, global.LOG, global.Dir.DataDir = db, logrus.New(), t.TempDir()
	global.LOG.SetOutput(io.Discard)
	t.Cleanup(func() {
		if conn, err := db.DB(); err == nil {
			_ = conn.Close()
		}
		global.DB, global.LOG, global.Dir.DataDir = oldDB, oldLog, oldDir
	})
}

func plantFile(t *testing.T) string {
	t.Helper()
	file, err := os.CreateTemp("/tmp", "1panel-security-test-")
	if err != nil {
		t.Fatal(err)
	}
	_ = file.Close()
	t.Cleanup(func() { _ = os.Remove(file.Name()) })
	return file.Name()
}

func quarantineVerdict(path, severity string) runtimesec.Verdict {
	return runtimesec.Verdict{Severity: severity, Summary: "test", Actions: []runtimesec.Candidate{
		{ID: "A1", Action: runtimesec.ActionQuarantineFile, Target: path, Reason: "privileged_file"},
	}}
}

func onlyAction(t *testing.T) model.SecurityAction {
	t.Helper()
	actions, err := runtimeSecurityRepo.ListActions()
	if err != nil || len(actions) != 1 {
		t.Fatalf("expected one action, got %+v %v", actions, err)
	}
	return actions[0]
}

func exists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

func TestSecurityActionNeedsConfirmationByDefault(t *testing.T) {
	setupRuntimeSecurityTest(t)
	path := plantFile(t)
	handleSecurityVerdict(dto.RuntimeSecurityConfig{}, 1, quarantineVerdict(path, runtimesec.SeverityCritical))
	handleSecurityVerdict(dto.RuntimeSecurityConfig{}, 2, quarantineVerdict(path, runtimesec.SeverityCritical))

	action := onlyAction(t)
	if action.Status != constant.SecurityStatusPending || !exists(path) {
		t.Fatalf("nothing may run without confirmation: %+v", action)
	}

	service := NewIRuntimeSecurityService()
	execute := dto.SecurityActionOperate{ID: action.ID, Operation: "execute"}
	if err := service.OperateAction(execute, "admin", nil); err != nil {
		t.Fatal(err)
	}
	if exists(path) {
		t.Fatal("file was not quarantined")
	}
	if err := service.OperateAction(execute, "admin", nil); err == nil {
		t.Fatal("an executed action must not run twice")
	}
	rollback := dto.SecurityActionOperate{ID: action.ID, Operation: "rollback"}
	if err := service.OperateAction(rollback, "admin", nil); err != nil {
		t.Fatal(err)
	}
	if action = onlyAction(t); !exists(path) || action.Status != constant.SecurityStatusRollback || action.Operator != "admin" {
		t.Fatalf("rollback failed: %+v", action)
	}
}

func TestAutomaticActionFollowsPolicy(t *testing.T) {
	config := dto.RuntimeSecurityConfig{AutoActions: []string{runtimesec.ActionQuarantineFile}}

	t.Run("enabled", func(t *testing.T) {
		setupRuntimeSecurityTest(t)
		path := plantFile(t)
		handleSecurityVerdict(config, 1, quarantineVerdict(path, runtimesec.SeverityHigh))
		if action := onlyAction(t); exists(path) || !action.Automatic || action.Status != constant.SecurityStatusSuccess {
			t.Fatalf("automatic action did not run: %+v", action)
		}
	})
	t.Run("low severity", func(t *testing.T) {
		setupRuntimeSecurityTest(t)
		path := plantFile(t)
		handleSecurityVerdict(config, 1, quarantineVerdict(path, runtimesec.SeverityMedium))
		if action := onlyAction(t); !exists(path) || action.Status != constant.SecurityStatusPending {
			t.Fatalf("low severity must wait for confirmation: %+v", action)
		}
	})
	t.Run("hourly limit", func(t *testing.T) {
		setupRuntimeSecurityTest(t)
		now := time.Now()
		for i := 0; i < securityAutoHourlyLimit; i++ {
			if err := runtimeSecurityRepo.Create(&model.SecurityAction{Action: "x", Target: "x", Status: constant.SecurityStatusSuccess, Automatic: true, ExecutedAt: &now}); err != nil {
				t.Fatal(err)
			}
		}
		path := plantFile(t)
		handleSecurityVerdict(config, 1, quarantineVerdict(path, runtimesec.SeverityCritical))
		if !exists(path) {
			t.Fatal("hourly limit was ignored")
		}
	})
}

func TestBlockTargetProtection(t *testing.T) {
	setupRuntimeSecurityTest(t)
	trusted := []string{"8.8.8.0/24", "1.1.1.1"}
	for _, target := range []string{"8.8.8.8", "1.1.1.1", "127.0.0.1", "not-an-ip"} {
		if err := checkBlockTarget(target, trusted); err == nil {
			t.Errorf("%s must not be blocked", target)
		}
	}
	if err := checkBlockTarget("9.9.9.9", trusted); err != nil {
		t.Error(err)
	}

	action := model.SecurityAction{Action: runtimesec.ActionBlockIP, Target: "9.9.9.9", Status: constant.SecurityStatusPending}
	if err := runtimeSecurityRepo.Create(&action); err != nil {
		t.Fatal(err)
	}
	req := dto.SecurityActionOperate{ID: action.ID, Operation: "execute"}
	if err := NewIRuntimeSecurityService().OperateAction(req, "admin", []string{"9.9.9.9"}); err == nil {
		t.Fatal("administrators must not be able to block themselves")
	}
	if got := onlyAction(t); got.Status != constant.SecurityStatusPending {
		t.Fatalf("refused action changed state: %+v", got)
	}
}

// Needs NET_ADMIN in a disposable network namespace.
func TestBlackholeRoute(t *testing.T) {
	if os.Getenv("RUNTIME_SECURITY_NET_TEST") == "" {
		t.Skip("RUNTIME_SECURITY_NET_TEST is not set")
	}
	setupRuntimeSecurityTest(t)
	action := model.SecurityAction{Action: runtimesec.ActionBlockIP, Target: "9.9.9.9", Status: constant.SecurityStatusPending}
	if err := runtimeSecurityRepo.Create(&action); err != nil {
		t.Fatal(err)
	}
	service := NewIRuntimeSecurityService()
	if err := service.OperateAction(dto.SecurityActionOperate{ID: action.ID, Operation: "execute"}, "admin", nil); err != nil {
		t.Fatal(err)
	}
	if err := changeBlackholeRoute("add", action.Target); err == nil {
		t.Fatal("route was not present after blocking")
	}
	restoreBlockedAddresses()

	// A later analysis of the same events must not record the block again, but
	// it must repair a route that something else removed.
	if err := changeBlackholeRoute("del", action.Target); err != nil {
		t.Fatal(err)
	}
	handleSecurityVerdict(dto.RuntimeSecurityConfig{AutoActions: []string{runtimesec.ActionBlockIP}}, 2, runtimesec.Verdict{
		Severity: runtimesec.SeverityCritical, Summary: "test",
		Actions: []runtimesec.Candidate{{ID: "A1", Action: runtimesec.ActionBlockIP, Target: action.Target, Reason: "r"}},
	})
	if got := onlyAction(t); got.ID != action.ID || got.Status != constant.SecurityStatusSuccess {
		t.Fatalf("block was recorded again: %+v", got)
	}
	if err := service.OperateAction(dto.SecurityActionOperate{ID: action.ID, Operation: "rollback"}, "admin", nil); err != nil {
		t.Fatal(err)
	}
	if err := changeBlackholeRoute("del", action.Target); err == nil {
		t.Fatal("route was still present after rollback")
	}
}

func TestSecurityEventAggregation(t *testing.T) {
	setupRuntimeSecurityTest(t)
	now := time.Now()
	for i, want := range []bool{true, false, true} {
		seenAt := now
		if i == 2 {
			seenAt = now.Add(2 * securityAggregateWindow)
		}
		created, err := runtimeSecurityRepo.SaveEvent(&model.SecurityEvent{Fingerprint: "f", Rule: "r", Severity: "high", Count: 1, LastSeenAt: seenAt}, securityAggregateWindow)
		if err != nil || created != want {
			t.Fatalf("event %d: created=%v err=%v", i, created, err)
		}
	}
	monitor := &runtimeSecurityMonitor{windowStart: now}
	first, second := runtimesec.Event{Rule: "r", File: "/a"}, runtimesec.Event{Rule: "r", File: "/b"}
	if monitor.fingerprint(first) == monitor.fingerprint(second) {
		t.Fatal("different files must be separate events")
	}
	monitor.windowCount = securityMaxNewPerHour
	if monitor.fingerprint(first) != monitor.fingerprint(second) {
		t.Fatal("a flood must collapse into one event per rule")
	}
}

func TestAnalyzeWithoutEvidenceIsNotAnError(t *testing.T) {
	setupRuntimeSecurityTest(t)
	service := NewIRuntimeSecurityService()
	if _, err := service.Analyze(dto.SecurityAnalyze{}); err == nil {
		t.Fatal("a missing model must still be reported")
	}
	if err := settingRepo.UpdateOrCreate(runtimeSecurityConfigKey, `{"accountId":1}`); err != nil {
		t.Fatal(err)
	}
	clean := model.SecurityScan{Status: constant.SecurityStatusSuccess, Findings: "[]", Warnings: "[]"}
	if err := runtimeSecurityRepo.Create(&clean); err != nil {
		t.Fatal(err)
	}
	for _, scanID := range []uint{0, clean.ID} {
		if result, err := service.Analyze(dto.SecurityAnalyze{ScanID: scanID}); err != nil || result.Started {
			t.Fatalf("scan %d: %+v %v", scanID, result, err)
		}
	}
	if total, _, err := service.SearchAnalyses(dto.PageInfo{Page: 1, PageSize: 10}); err != nil || total != 0 {
		t.Fatalf("no analysis may be recorded: %d %v", total, err)
	}
}

func TestAutomaticAnalysisRunsOncePerInterval(t *testing.T) {
	setupRuntimeSecurityTest(t)
	if err := settingRepo.UpdateOrCreate(runtimeSecurityConfigKey, `{"accountId":1,"autoAnalyze":true}`); err != nil {
		t.Fatal(err)
	}
	record := func(trigger, status string, age time.Duration) {
		t.Helper()
		analysis := model.SecurityAnalysis{Trigger: trigger, Status: status}
		analysis.CreatedAt = time.Now().Add(-age)
		if err := runtimeSecurityRepo.Create(&analysis); err != nil {
			t.Fatal(err)
		}
	}
	// Without evidence an analysis that is allowed to start returns an error,
	// while one held back by the limit returns nil.
	check := func(name string, want bool) {
		t.Helper()
		if due, err := autoAnalysisDue(); err != nil || due != want {
			t.Fatalf("%s: due=%v err=%v", name, due, err)
		}
		if err := startAutoAnalysis(0); (err != nil) != want {
			t.Fatalf("%s: unexpected start result: %v", name, err)
		}
	}
	check("first", true)
	record(constant.SecurityTriggerManual, constant.SecurityStatusSuccess, 0)
	check("manual analyses do not count", true)
	record(constant.SecurityTriggerAuto, constant.SecurityStatusSuccess, 25*time.Hour)
	check("interval has passed", true)
	record(constant.SecurityTriggerAuto, constant.SecurityStatusFailed, 23*time.Hour)
	check("within the interval", false)

	monitor := &runtimeSecurityMonitor{}
	monitor.scheduleAnalysis()
	if !monitor.lastAnalysis.IsZero() {
		t.Fatal("an event must not start a scan within the interval")
	}
}

func TestUnanalyzedSeriousEvent(t *testing.T) {
	setupRuntimeSecurityTest(t)
	analysis := model.SecurityAnalysis{Trigger: constant.SecurityTriggerAuto, Status: constant.SecurityStatusSuccess}
	analysis.CreatedAt = time.Now().Add(-24 * time.Hour)
	if err := runtimeSecurityRepo.Create(&analysis); err != nil {
		t.Fatal(err)
	}
	for _, item := range []struct {
		severity string
		age      time.Duration
		want     bool
	}{
		{runtimesec.SeverityCritical, 24*time.Hour + time.Minute, false},
		{runtimesec.SeverityMedium, time.Hour, false},
		{runtimesec.SeverityHigh, 24*time.Hour - time.Minute, true},
	} {
		event := model.SecurityEvent{Fingerprint: "f", Rule: "r", Severity: item.severity, Count: 1, LastSeenAt: time.Now().Add(-item.age)}
		if err := runtimeSecurityRepo.Create(&event); err != nil {
			t.Fatal(err)
		}
		if got, err := hasUnanalyzedSeriousEvent(); err != nil || got != item.want {
			t.Fatalf("%s %v ago: got=%v err=%v", item.severity, item.age, got, err)
		}
	}
}

func TestRuntimeSecurityConfigRequiresModel(t *testing.T) {
	setupRuntimeSecurityTest(t)
	service := NewIRuntimeSecurityService()
	config, err := service.LoadConfig()
	if err != nil || config.AutoAnalyze || len(config.AutoActions) != 0 {
		t.Fatalf("automation must be off by default: %+v %v", config, err)
	}
	if err := service.UpdateConfig(dto.RuntimeSecurityConfig{AutoAnalyze: true}); err == nil {
		t.Fatal("automatic analysis needs a model")
	}
	if err := service.UpdateConfig(dto.RuntimeSecurityConfig{ScanInterval: 24}); err != nil {
		t.Fatal(err)
	}
	if config, err = service.LoadConfig(); err != nil || config.ScanInterval != 24 {
		t.Fatalf("config was not saved: %+v %v", config, err)
	}
}
