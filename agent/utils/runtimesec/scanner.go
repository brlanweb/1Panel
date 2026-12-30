package runtimesec

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	CategoryAccount   = "account"
	CategoryPreload   = "preload"
	CategoryCron      = "cron"
	CategoryService   = "service"
	CategorySSHKey    = "ssh_key"
	CategoryProcess   = "process"
	CategoryPrivilege = "privileged_file"

	maxScanFileBytes = 1 << 20
	maxWalkEntries   = 50000
	recentKeyWindow  = 7 * 24 * time.Hour
)

var errWalkLimit = errors.New("scan entry limit reached")

var tempDirs = []string{"/tmp", "/var/tmp", "/dev/shm"}

var suspiciousCommands = []struct {
	pattern  *regexp.Regexp
	severity string
	code     string
}{
	{regexp.MustCompile(`(?i)\b(curl|wget)\b[^\n;]*\|\s*(sudo\s+)?(/\S*/)?(ba|z|da|k)?sh\b`), SeverityCritical, "remote_script_execution"},
	{regexp.MustCompile(`(?i)/dev/(tcp|udp)/`), SeverityCritical, "shell_network_connection"},
	{regexp.MustCompile(`(?i)\bbase64\s+(-d|-D|--decode)\b[^\n;]*\|\s*(/\S*/)?(ba|z|da|k)?sh\b`), SeverityCritical, "encoded_script_execution"},
	{regexp.MustCompile(`(?i)\b(nc|ncat|netcat)\b[^\n;]*\s(-e|-c|--exec)\s`), SeverityCritical, "network_backdoor"},
	{regexp.MustCompile(`(^|[\s'"=:@-])/(tmp|var/tmp|dev/shm)/[^\s'"]+`), SeverityMedium, "temporary_file_reference"},
}

type Finding struct {
	Category string `json:"category"`
	Severity string `json:"severity"`
	Code     string `json:"code"`
	Target   string `json:"target"`
	Detail   string `json:"detail"`
	// PID and StartTicks identify one process instance, so a reused PID is
	// never mistaken for the process that was reported.
	PID           int32  `json:"pid,omitempty"`
	StartTicks    uint64 `json:"startTicks,omitempty"`
	Quarantinable bool   `json:"quarantinable"`
}

type ScanResult struct {
	Findings []Finding `json:"findings"`
	// Warnings lists checks that could not be completed. A scan with warnings
	// must not be presented as clean.
	Warnings []string `json:"warnings"`
}

type Scanner struct {
	Root string
	Now  func() time.Time

	result ScanResult
}

func NewScanner() *Scanner {
	return &Scanner{Root: "/", Now: time.Now}
}

// Scan is read-only.
func (s *Scanner) Scan(ctx context.Context) (ScanResult, error) {
	s.result = ScanResult{Findings: []Finding{}, Warnings: []string{}}
	for _, check := range []func(context.Context){
		s.scanAccounts, s.scanPreload, s.scanCron, s.scanServices,
		s.scanSSHKeys, s.scanProcesses, s.scanPrivilegedFiles,
	} {
		if err := ctx.Err(); err != nil {
			return s.result, err
		}
		check(ctx)
	}
	if err := ctx.Err(); err != nil {
		return s.result, err
	}
	sort.SliceStable(s.result.Findings, func(i, j int) bool {
		return SeverityRank(s.result.Findings[i].Severity) > SeverityRank(s.result.Findings[j].Severity)
	})
	return s.result, nil
}

func (s *Scanner) host(path string) string {
	return filepath.Join(s.Root, path)
}

func (s *Scanner) add(finding Finding) {
	// A name that cleaning changes could point at a different file.
	if cleaned := CleanText(finding.Target); cleaned != finding.Target {
		finding.Target, finding.Quarantinable = cleaned, false
	}
	finding.Detail = CleanText(finding.Detail)
	s.result.Findings = append(s.result.Findings, finding)
}

func (s *Scanner) warn(path string, err error) {
	if err == nil || errors.Is(err, fs.ErrNotExist) {
		return
	}
	s.result.Warnings = append(s.result.Warnings, CleanText(fmt.Sprintf("%s: %v", path, err)))
}

// read returns the content of a regular file. Symlinks and special files are
// skipped so that a planted link or FIFO cannot redirect or hang the scan.
func (s *Scanner) read(path string) (string, bool) {
	info, err := os.Lstat(s.host(path))
	if err != nil {
		s.warn(path, err)
		return "", false
	}
	if !info.Mode().IsRegular() {
		return "", false
	}
	file, err := os.Open(s.host(path))
	if err != nil {
		s.warn(path, err)
		return "", false
	}
	defer file.Close()
	content, err := io.ReadAll(io.LimitReader(file, maxScanFileBytes+1))
	if err != nil {
		s.warn(path, err)
		return "", false
	}
	if len(content) > maxScanFileBytes {
		s.warn(path, errors.New("file is too large, only the first 1 MiB was checked"))
		content = content[:maxScanFileBytes]
	}
	return string(content), true
}

func (s *Scanner) list(dir string) []string {
	entries, err := os.ReadDir(s.host(dir))
	if err != nil {
		s.warn(dir, err)
		return nil
	}
	paths := make([]string, 0, len(entries))
	for _, entry := range entries {
		paths = append(paths, filepath.Join(dir, entry.Name()))
	}
	return paths
}

func (s *Scanner) scanAccounts(context.Context) {
	if content, ok := s.read("/etc/passwd"); ok {
		for _, line := range activeLines(content) {
			fields := strings.Split(line, ":")
			if len(fields) >= 7 && fields[2] == "0" && fields[0] != "root" {
				s.add(Finding{Category: CategoryAccount, Severity: SeverityCritical, Code: "extra_root_account", Target: fields[0], Detail: "/etc/passwd"})
			}
		}
	}
	if content, ok := s.read("/etc/shadow"); ok {
		for _, line := range activeLines(content) {
			fields := strings.Split(line, ":")
			if len(fields) >= 2 && fields[0] != "" && fields[1] == "" {
				s.add(Finding{Category: CategoryAccount, Severity: SeverityHigh, Code: "empty_password", Target: fields[0], Detail: "/etc/shadow"})
			}
		}
	}
}

func (s *Scanner) scanPreload(context.Context) {
	const path = "/etc/ld.so.preload"
	content, ok := s.read(path)
	if !ok {
		return
	}
	for _, line := range activeLines(content) {
		s.add(Finding{Category: CategoryPreload, Severity: SeverityCritical, Code: "global_library_preload", Target: path, Detail: line})
	}
}

func (s *Scanner) scanCron(context.Context) {
	s.scanCommands("/etc/crontab", CategoryCron, false)
	for _, dir := range []string{"/etc/cron.d", "/etc/cron.hourly", "/etc/cron.daily"} {
		for _, path := range s.list(dir) {
			s.scanCommands(path, CategoryCron, true)
		}
	}
	// User crontabs mix legitimate and planted jobs in one file, so they are
	// reported but never offered for quarantine.
	for _, dir := range []string{"/var/spool/cron", "/var/spool/cron/crontabs"} {
		for _, path := range s.list(dir) {
			s.scanCommands(path, CategoryCron, false)
		}
	}
}

func (s *Scanner) scanServices(context.Context) {
	for _, path := range s.list("/etc/systemd/system") {
		if strings.HasSuffix(path, ".service") || strings.HasSuffix(path, ".timer") {
			s.scanCommands(path, CategoryService, false)
		}
	}
	s.scanCommands("/etc/rc.local", CategoryService, false)
}

func (s *Scanner) scanCommands(path, category string, quarantinable bool) {
	content, ok := s.read(path)
	if !ok {
		return
	}
	for _, line := range activeLines(content) {
		for _, rule := range suspiciousCommands {
			if rule.pattern.MatchString(line) {
				s.add(Finding{Category: category, Severity: rule.severity, Code: rule.code, Target: path, Detail: line, Quarantinable: quarantinable})
				break
			}
		}
	}
}

func (s *Scanner) scanSSHKeys(context.Context) {
	homes := append([]string{"/root"}, s.list("/home")...)
	for _, home := range homes {
		for _, name := range []string{"authorized_keys", "authorized_keys2"} {
			path := filepath.Join(home, ".ssh", name)
			info, err := os.Lstat(s.host(path))
			if err != nil {
				s.warn(path, err)
				continue
			}
			if info.Size() > 0 && s.Now().Sub(info.ModTime()) < recentKeyWindow {
				s.add(Finding{Category: CategorySSHKey, Severity: SeverityMedium, Code: "recent_ssh_key_change", Target: path, Detail: info.ModTime().Format(time.RFC3339)})
			}
		}
	}
}

func (s *Scanner) scanProcesses(ctx context.Context) {
	entries, err := os.ReadDir(s.host("/proc"))
	if err != nil {
		s.warn("/proc", err)
		return
	}
	for _, entry := range entries {
		if ctx.Err() != nil {
			return
		}
		pid, err := strconv.ParseInt(entry.Name(), 10, 32)
		if err != nil || pid <= 1 {
			continue
		}
		base := filepath.Join(s.host("/proc"), entry.Name())
		executable, err := os.Readlink(filepath.Join(base, "exe"))
		if err != nil {
			continue // kernel thread, or the process has already exited
		}
		code, severity := suspiciousExecutable(executable)
		if code == "" {
			continue
		}
		startTicks, err := ProcessStartTicks(s.host("/proc"), int32(pid))
		if err != nil {
			continue
		}
		cmdline, _ := os.ReadFile(filepath.Join(base, "cmdline"))
		if len(cmdline) > 4096 {
			cmdline = cmdline[:4096]
		}
		s.add(Finding{
			Category: CategoryProcess, Severity: severity, Code: code, Target: executable,
			Detail: strings.ReplaceAll(string(cmdline), "\x00", " "), PID: int32(pid), StartTicks: startTicks,
		})
	}
}

func suspiciousExecutable(path string) (string, string) {
	deleted := strings.HasSuffix(path, " (deleted)")
	switch {
	case strings.HasPrefix(path, "/memfd:"):
		// Container runtimes legitimately re-execute themselves from memory.
		if strings.HasPrefix(path, "/memfd:runc") || strings.HasPrefix(path, "/memfd:crun") {
			return "", ""
		}
		return "memory_only_process", SeverityHigh
	case inTempDir(path) && deleted:
		return "deleted_temporary_process", SeverityCritical
	case inTempDir(path):
		return "temporary_process", SeverityHigh
	default:
		// A deleted binary elsewhere is normal after a package upgrade.
		return "", ""
	}
}

func (s *Scanner) scanPrivilegedFiles(ctx context.Context) {
	for _, dir := range append(append([]string{}, tempDirs...), "/home") {
		count := 0
		root := s.host(dir)
		err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if err != nil {
				s.warn(path, err)
				return nil
			}
			if count++; count > maxWalkEntries {
				return errWalkLimit
			}
			if !entry.Type().IsRegular() {
				return nil
			}
			info, err := entry.Info()
			if err != nil || info.Mode()&(os.ModeSetuid|os.ModeSetgid) == 0 {
				return nil
			}
			relative, err := filepath.Rel(root, path)
			if err != nil {
				return nil
			}
			s.add(Finding{Category: CategoryPrivilege, Severity: SeverityHigh, Code: "privileged_file", Target: filepath.Join(dir, relative), Detail: info.Mode().String(), Quarantinable: true})
			return nil
		})
		s.warn(dir, err)
	}
}

// ProcessStartTicks reads field 22 of /proc/<pid>/stat. The command name may
// contain spaces and parentheses, so fields are counted after the last ')'.
func ProcessStartTicks(procRoot string, pid int32) (uint64, error) {
	content, err := os.ReadFile(filepath.Join(procRoot, strconv.Itoa(int(pid)), "stat"))
	if err != nil {
		return 0, err
	}
	stat := string(content)
	fields := strings.Fields(stat[strings.LastIndex(stat, ")")+1:])
	if len(fields) < 20 {
		return 0, fmt.Errorf("unexpected stat format for pid %d", pid)
	}
	return strconv.ParseUint(fields[19], 10, 64)
}

func inTempDir(path string) bool {
	for _, dir := range tempDirs {
		if strings.HasPrefix(path, dir+"/") {
			return true
		}
	}
	return false
}

func activeLines(content string) []string {
	var lines []string
	for _, line := range strings.Split(content, "\n") {
		line = strings.TrimSpace(line)
		if line != "" && !strings.HasPrefix(line, "#") {
			lines = append(lines, line)
		}
	}
	return lines
}
