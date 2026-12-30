package service

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/netip"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/1Panel-dev/1Panel/agent/app/dto"
	"github.com/1Panel-dev/1Panel/agent/app/model"
	"github.com/1Panel-dev/1Panel/agent/app/repo"
	"github.com/1Panel-dev/1Panel/agent/buserr"
	"github.com/1Panel-dev/1Panel/agent/constant"
	"github.com/1Panel-dev/1Panel/agent/global"
	"github.com/1Panel-dev/1Panel/agent/utils/cmd"
	"github.com/1Panel-dev/1Panel/agent/utils/docker"
	"github.com/1Panel-dev/1Panel/agent/utils/runtimesec"
	"github.com/docker/docker/api/types/container"
	"github.com/shirou/gopsutil/v4/host"
)

const (
	securityAutoOperator    = "AI"
	securityAutoHourlyLimit = 10
)

// handleSecurityVerdict records the recommended actions. The model only picks
// from candidates; whether one runs without confirmation is decided here.
func handleSecurityVerdict(config dto.RuntimeSecurityConfig, analysisID uint, verdict runtimesec.Verdict) {
	open, err := runtimeSecurityRepo.ListActions(repo.WithByStatus(constant.SecurityStatusPending))
	if err != nil {
		global.LOG.Errorf("load pending security actions failed: %v", err)
		return
	}
	blocked, err := listBlockedAddresses()
	if err != nil {
		global.LOG.Errorf("load blocked addresses failed: %v", err)
		return
	}
	for _, candidate := range verdict.Actions {
		// Old events keep naming an address after it was blocked. Make sure the
		// block is still in place instead of recording it again.
		if candidate.Action == runtimesec.ActionBlockIP && slices.Contains(blocked, candidate.Target) {
			restoreBlockedAddress(candidate.Target)
			continue
		}
		action := model.SecurityAction{
			AnalysisID: analysisID, Action: candidate.Action, Target: candidate.Target, Reason: candidate.Reason,
			PID: candidate.PID, StartTicks: candidate.StartTicks, Status: constant.SecurityStatusPending,
		}
		if slices.ContainsFunc(open, func(item model.SecurityAction) bool {
			return item.Action == action.Action && item.Target == action.Target && item.PID == action.PID && item.StartTicks == action.StartTicks
		}) {
			continue
		}
		if err := runtimeSecurityRepo.Create(&action); err != nil {
			global.LOG.Errorf("save security action failed: %v", err)
			continue
		}
		if !isSerious(verdict.Severity) || !slices.Contains(config.AutoActions, action.Action) {
			continue
		}
		if reason := automaticActionBlocked(action); reason != "" {
			action.Message = reason
			_ = runtimeSecurityRepo.Save(&action)
			continue
		}
		action.Automatic = true
		if err := runtimeSecurityRepo.Save(&action); err != nil {
			continue
		}
		if err := executeSecurityAction(config, action, securityAutoOperator); err != nil {
			global.LOG.Errorf("automatic security action %s failed: %v", action.Action, err)
		}
	}
	if isSerious(verdict.Severity) {
		securityMonitor.alert("analysis", verdict.Severity, verdict.Summary)
	}
}

// automaticActionBlocked returns why an action needs a person. The hourly
// limit contains the damage if someone triggers false events on purpose.
func automaticActionBlocked(action model.SecurityAction) string {
	count, err := runtimeSecurityRepo.CountAutomatic(time.Now().Add(-time.Hour))
	if err != nil {
		return err.Error()
	}
	if count >= securityAutoHourlyLimit {
		return "the hourly limit for automatic actions was reached"
	}
	if action.Action == runtimesec.ActionBlockIP {
		users, err := host.Users()
		if err != nil {
			return "login sessions could not be checked: " + err.Error()
		}
		if slices.ContainsFunc(users, func(user host.UserStat) bool { return user.Host == action.Target }) {
			return "this address has an active login session"
		}
	}
	return ""
}

func (u *RuntimeSecurityService) OperateAction(req dto.SecurityActionOperate, operator string, clientIPs []string) error {
	action, err := runtimeSecurityRepo.GetAction(req.ID)
	if err != nil {
		return err
	}
	switch req.Operation {
	case "execute":
		if action.Action == runtimesec.ActionBlockIP && slices.Contains(clientIPs, action.Target) {
			return buserr.New("ErrSecurityTrustedIP")
		}
		config, err := u.LoadConfig()
		if err != nil {
			return err
		}
		return executeSecurityAction(config, action, operator)
	case "rollback":
		return rollbackSecurityAction(action, operator)
	default:
		if err := claimSecurityAction(action.ID, operator, constant.SecurityStatusPending, constant.SecurityStatusFailed); err != nil {
			return err
		}
		action.Status, action.Operator = constant.SecurityStatusIgnored, operator
		return runtimeSecurityRepo.Save(&action)
	}
}

func claimSecurityAction(id uint, operator string, from ...string) error {
	claimed, err := runtimeSecurityRepo.ClaimAction(id, from, operator)
	if err != nil {
		return err
	}
	if !claimed {
		return buserr.New("ErrSecurityActionState")
	}
	return nil
}

func executeSecurityAction(config dto.RuntimeSecurityConfig, action model.SecurityAction, operator string) error {
	if err := claimSecurityAction(action.ID, operator, constant.SecurityStatusPending, constant.SecurityStatusFailed); err != nil {
		return err
	}
	rollbackData, actionErr := runSecurityAction(config, action)
	now := time.Now()
	action.Operator, action.ExecutedAt, action.RollbackData = operator, &now, rollbackData
	action.Status, action.Message = constant.SecurityStatusSuccess, ""
	if actionErr != nil {
		action.Status, action.Message = constant.SecurityStatusFailed, actionErr.Error()
	}
	if err := runtimeSecurityRepo.Save(&action); err != nil {
		return err
	}
	return actionErr
}

func runSecurityAction(config dto.RuntimeSecurityConfig, action model.SecurityAction) (string, error) {
	switch action.Action {
	case runtimesec.ActionBlockIP:
		if err := checkBlockTarget(action.Target, config.TrustedIPs); err != nil {
			return "", err
		}
		return "", changeBlackholeRoute("add", action.Target)
	case runtimesec.ActionStopContainer:
		return "", operateSecurityContainer(action.Target, false)
	case runtimesec.ActionKillProcess:
		return "", runtimesec.KillProcess(action.PID, action.StartTicks)
	case runtimesec.ActionQuarantineFile:
		record, err := runtimesec.QuarantineFile(action.Target, runtimeSecurityDir("quarantine"))
		if err != nil {
			return "", err
		}
		data, err := json.Marshal(record)
		return string(data), err
	default:
		return "", runtimesec.ErrTargetForbidden
	}
}

func rollbackSecurityAction(action model.SecurityAction, operator string) error {
	if action.Action == runtimesec.ActionKillProcess {
		return buserr.New("ErrSecurityNoRollback")
	}
	if err := claimSecurityAction(action.ID, operator, constant.SecurityStatusSuccess); err != nil {
		return err
	}
	var rollbackErr error
	switch action.Action {
	case runtimesec.ActionBlockIP:
		rollbackErr = changeBlackholeRoute("del", action.Target)
	case runtimesec.ActionStopContainer:
		rollbackErr = operateSecurityContainer(action.Target, true)
	case runtimesec.ActionQuarantineFile:
		var record runtimesec.QuarantineRecord
		if rollbackErr = json.Unmarshal([]byte(action.RollbackData), &record); rollbackErr == nil {
			rollbackErr = runtimesec.RestoreFile(record)
		}
	default:
		rollbackErr = runtimesec.ErrTargetForbidden
	}
	action.Operator, action.Status, action.Message = operator, constant.SecurityStatusRollback, ""
	if rollbackErr != nil {
		// The action is still in effect, so it must stay available for rollback.
		action.Status, action.Message = constant.SecurityStatusSuccess, rollbackErr.Error()
	}
	if err := runtimeSecurityRepo.Save(&action); err != nil {
		return err
	}
	return rollbackErr
}

// checkBlockTarget refuses addresses whose loss would cut off the host or its
// administrators.
func checkBlockTarget(target string, trusted []string) error {
	addr, err := netip.ParseAddr(target)
	if err != nil {
		return runtimesec.ErrTargetForbidden
	}
	for _, item := range trusted {
		if prefix, err := netip.ParsePrefix(item); err == nil && prefix.Contains(addr) {
			return buserr.New("ErrSecurityTrustedIP")
		}
		if ip, err := netip.ParseAddr(item); err == nil && ip.Unmap() == addr {
			return buserr.New("ErrSecurityTrustedIP")
		}
	}
	local, err := net.InterfaceAddrs()
	if err != nil {
		return err
	}
	for _, item := range local {
		if prefix, err := netip.ParsePrefix(item.String()); err == nil && prefix.Addr().Unmap() == addr {
			return buserr.New("ErrSecurityTrustedIP")
		}
	}
	content, err := os.ReadFile("/etc/resolv.conf")
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	for _, line := range strings.Split(string(content), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 || fields[0] != "nameserver" {
			continue
		}
		if ip, err := netip.ParseAddr(fields[1]); err == nil && ip.Unmap() == addr {
			return buserr.New("ErrSecurityTrustedIP")
		}
	}
	return nil
}

// changeBlackholeRoute drops everything the host or its containers send to an
// address. An input firewall rule would not stop a reverse shell: that
// connection starts on this host, so its replies count as established.
func changeBlackholeRoute(operation, target string) error {
	addr, err := netip.ParseAddr(target)
	if err != nil {
		return runtimesec.ErrTargetForbidden
	}
	args := []string{"route", operation, "blackhole", netip.PrefixFrom(addr, addr.BitLen()).String()}
	if addr.Is6() {
		args = append([]string{"-6"}, args...)
	}
	output, err := cmd.NewCommandMgr(cmd.WithTimeout(10*time.Second), cmd.WithEnv("LC_ALL=C")).RunWithOptionalSudoAndStdout("ip", args...)
	if err != nil {
		return fmt.Errorf("%s route for %s failed: %s %w", operation, target, strings.TrimSpace(output), err)
	}
	return nil
}

func operateSecurityContainer(id string, start bool) error {
	client, err := docker.NewDockerClient()
	if err != nil {
		return err
	}
	defer client.Close()
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	info, err := client.ContainerInspect(ctx, id)
	if err != nil {
		return err
	}
	// Inspect also matches names, so make sure this is the reported ID.
	if !strings.HasPrefix(info.ID, id) || strings.TrimPrefix(info.Name, "/") == runtimesec.FalcoContainer {
		return runtimesec.ErrTargetForbidden
	}
	if start {
		return client.ContainerStart(ctx, info.ID, container.StartOptions{})
	}
	return client.ContainerStop(ctx, info.ID, container.StopOptions{})
}

// restoreBlockedAddresses re-adds routes that were lost in a reboot.
func restoreBlockedAddresses() {
	blocked, err := listBlockedAddresses()
	if err != nil {
		global.LOG.Errorf("load blocked addresses failed: %v", err)
		return
	}
	for _, target := range blocked {
		restoreBlockedAddress(target)
	}
}

func restoreBlockedAddress(target string) {
	if err := changeBlackholeRoute("add", target); err != nil && !strings.Contains(err.Error(), "File exists") {
		global.LOG.Errorf("restore blocked address failed: %v", err)
	}
}

func listBlockedAddresses() ([]string, error) {
	actions, err := runtimeSecurityRepo.ListActions(repo.WithByStatus(constant.SecurityStatusSuccess), runtimeSecurityRepo.WithAction(runtimesec.ActionBlockIP))
	if err != nil {
		return nil, err
	}
	targets := make([]string, 0, len(actions))
	for _, action := range actions {
		targets = append(targets, action.Target)
	}
	return targets, nil
}
