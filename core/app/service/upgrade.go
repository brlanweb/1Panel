package service

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/1Panel-dev/1Panel/core/app/dto"
	"github.com/1Panel-dev/1Panel/core/app/model"
	"github.com/1Panel-dev/1Panel/core/app/repo"
	"github.com/1Panel-dev/1Panel/core/buserr"
	"github.com/1Panel-dev/1Panel/core/constant"
	"github.com/1Panel-dev/1Panel/core/global"
	"github.com/1Panel-dev/1Panel/core/utils/cmd"
	"github.com/1Panel-dev/1Panel/core/utils/common"
	"github.com/1Panel-dev/1Panel/core/utils/controller"
	"github.com/1Panel-dev/1Panel/core/utils/ctl_conf"
	"github.com/1Panel-dev/1Panel/core/utils/files"
	"github.com/1Panel-dev/1Panel/core/utils/req_helper"
	upgradeUtil "github.com/1Panel-dev/1Panel/core/utils/upgrade"
	"golang.org/x/net/html"
)

type serviceInfo struct {
	basePath     string
	coreName     string
	agentName    string
	selCoreName  string
	selAgentName string
}

const minUpgradeFreeSpace = 500 << 20 // 500MB

func loadServiceInfo() (serviceInfo, error) {
	basePath, err := controller.GetServicePath("")
	if err != nil {
		global.LOG.Errorf("get service path failed: %v", err)
		return serviceInfo{}, err
	}
	coreName, err := controller.LoadServiceName("1panel-core")
	if err != nil {
		global.LOG.Errorf("load core service name failed: %v", err)
		return serviceInfo{}, err
	}
	agentName, err := controller.LoadServiceName("1panel-agent")
	if err != nil {
		global.LOG.Errorf("load agent service name failed: %v", err)
		return serviceInfo{}, err
	}
	selCoreName, err := controller.SelectInitScript("1panel-core")
	if err != nil {
		global.LOG.Errorf("select core init script failed: %v", err)
		return serviceInfo{}, err
	}
	selAgentName, err := controller.SelectInitScript("1panel-agent")
	if err != nil {
		global.LOG.Errorf("select agent init script failed: %v", err)
		return serviceInfo{}, err
	}
	return serviceInfo{
		basePath:     basePath,
		coreName:     coreName,
		agentName:    agentName,
		selCoreName:  selCoreName,
		selAgentName: selAgentName,
	}, nil
}

type UpgradeService struct{}

type IUpgradeService interface {
	Upgrade(req dto.Upgrade) error
	Rollback(req dto.OperateByID) error
	LoadNotes(req dto.Upgrade) (string, error)
	SearchUpgrade() (*dto.UpgradeInfo, error)
	LoadRelease() ([]dto.ReleasesNotes, error)
	LoadUpgradeStatus() dto.UpgradeStatus
	LoadUpgradeProxyOptions() dto.UpgradeProxyOptions
}

func NewIUpgradeService() IUpgradeService {
	return &UpgradeService{}
}

func (u *UpgradeService) SearchUpgrade() (*dto.UpgradeInfo, error) {
	if global.CONF.Base.IsOffline {
		return &dto.UpgradeInfo{}, nil
	}
	currentVersion, err := settingRepo.Get(repo.WithByKey("SystemVersion"))
	if err != nil {
		return nil, err
	}
	DeveloperMode, err := settingRepo.Get(repo.WithByKey("DeveloperMode"))
	if err != nil {
		return nil, err
	}
	// Fork build: only the fork's own release channel is consulted (see
	// fork_release.go). The upstream latest / latest.current lookup is
	// never used, so an upstream release can never be offered here.
	developer := global.CONF.Base.Mode == "dev" || DeveloperMode.Value == constant.StatusEnable
	info, err := forkUpgradeInfo(currentVersion.Value, developer)
	if err != nil {
		// Report the failure: answering "no update" here made an
		// unreachable / rate-limited release channel look like "already
		// the latest version".
		// Do not fail the request (the dashboard checks silently on every
		// load) but report it, so an explicit "Update" click can tell
		// "check failed" apart from "already the latest version".
		logForkReleaseError(err)
		return &dto.UpgradeInfo{CheckError: err.Error()}, nil
	}
	return info, nil
}

func (u *UpgradeService) LoadNotes(req dto.Upgrade) (string, error) {
	release, err := findForkRelease(req.Version)
	if err != nil {
		return "", fmt.Errorf("load releases-notes of version %s failed, err: %v", req.Version, err)
	}
	return release.Body, nil
}

func (u *UpgradeService) Upgrade(req dto.Upgrade) error {
	global.LOG.Info("start to upgrade now...")
	itemArch, err := loadArch()
	if err != nil {
		return err
	}
	svcInfo, err := loadServiceInfo()
	if err != nil {
		return err
	}
	if err := checkUpgradeSpace(); err != nil {
		return err
	}

	baseDir := path.Join(global.CONF.Base.InstallDir, fmt.Sprintf("1panel/tmp/upgrade/%s", req.Version))
	downloadDir := path.Join(baseDir, "downloads")
	_ = os.RemoveAll(baseDir)
	originalDir := path.Join(baseDir, "original")
	if err := os.MkdirAll(downloadDir, os.ModePerm); err != nil {
		return err
	}
	if err := os.MkdirAll(originalDir, os.ModePerm); err != nil {
		return err
	}

	// Fork build: the package comes from the fork's own release assets,
	// never from the upstream package repository.
	if compareForkVersion(req.Version, global.CONF.Base.Version) <= 0 {
		return fmt.Errorf("version %s is not newer than the running %s", req.Version, global.CONF.Base.Version)
	}
	var (
		transport   *http.Transport
		downloadURL string
		fileName    string
		pushedPkg   string
	)
	if strings.TrimSpace(req.PackagePath) != "" {
		// Package pushed by the cluster master: no release lookup, no
		// download (the node may have no internet access at all).
		pushedPkg, fileName, err = checkPushedPackage(req, itemArch)
		if err != nil {
			return err
		}
	} else {
		// Resolve the download route before claiming the upgrade slot so a
		// stopped subscription proxy is reported right away.
		transport, err = upgradeTransport(req.Proxy)
		if err != nil {
			return err
		}
		resetForkReleaseCache() // the release may have just been published
		downloadURL, fileName, err = forkPackageURL(req.Version, itemArch)
		if err != nil {
			return err
		}
	}
	if err := beginUpgrade(req.Version); err != nil {
		return err
	}
	_ = settingRepo.UpdateOrCreate(settingUpgradeLastResult, "")
	go func() {
		oldLang := ctl_conf.Load("LANGUAGE")
		// Phase 1 (panel stays usable): download, verify, unpack, check.
		pkgPath := downloadDir + "/" + fileName
		if pushedPkg != "" {
			setUpgradeState(func(s *dto.UpgradeStatus) { s.Stage = upgradeStageVerifying })
			if err := takePushedPackage(pushedPkg, pkgPath, req.PackageSha256); err != nil {
				failUpgrade(req.Version, err)
				_ = os.RemoveAll(baseDir)
				return
			}
			global.LOG.Infof("using the upgrade package pushed by the cluster master: %s", fileName)
		} else {
			if err := downloadForkPackage(downloadURL, pkgPath, transport, reportDownload); err != nil {
				failUpgrade(req.Version, err)
				_ = os.RemoveAll(baseDir)
				return
			}
			global.LOG.Info("download all file successful!")
			setUpgradeState(func(s *dto.UpgradeStatus) { s.Stage = upgradeStageVerifying })
			if err := verifyForkPackageChecksum(req.Version, fileName, pkgPath, transport); err != nil {
				failUpgrade(req.Version, err)
				_ = os.RemoveAll(baseDir)
				return
			}
		}
		defer func() {
			_ = os.Remove(downloadDir)
		}()
		if err := files.HandleUnTar(pkgPath, downloadDir, ""); err != nil {
			failUpgrade(req.Version, fmt.Errorf("decompress package failed: %v", err))
			_ = os.RemoveAll(baseDir)
			return
		}
		tmpDir := downloadDir + "/" + strings.ReplaceAll(fileName, ".tar.gz", "")
		if err := checkForkPackageLayout(tmpDir, svcInfo); err != nil {
			failUpgrade(req.Version, err)
			_ = os.RemoveAll(baseDir)
			return
		}

		// Phase 2: replace files; the UI switches to the global
		// "upgrading" overlay and waits for the restart.
		setUpgradeState(func(s *dto.UpgradeStatus) { s.Stage = upgradeStageInstalling })
		_ = settingRepo.Update("SystemStatus", "Upgrading")
		if err := u.handleBackup(originalDir, svcInfo); err != nil {
			failUpgrade(req.Version, fmt.Errorf("backup current version failed: %v", err))
			return
		}
		itemLog := model.UpgradeLog{NodeID: 0, OldVersion: global.CONF.Base.Version, NewVersion: req.Version, BackupFile: baseDir}
		_ = upgradeLogRepo.Create(&itemLog)

		global.LOG.Info("backup original data successful, now start to upgrade!")

		if err := files.CopyFileWithRename(path.Join(tmpDir, "1panel-core"), "/usr/local/bin/1panel-core"); err != nil {
			failUpgrade(req.Version, fmt.Errorf("upgrade 1panel-core failed, err: %v", err))
			u.handleRollback(originalDir, 1, svcInfo)
			return
		}
		if err := files.CopyFileWithRename(path.Join(tmpDir, "1panel-agent"), "/usr/local/bin/1panel-agent"); err != nil {
			failUpgrade(req.Version, fmt.Errorf("upgrade 1panel-agent failed, err: %v", err))
			u.handleRollback(originalDir, 1, svcInfo)
			return
		}

		if err := files.CopyFileWithRename(path.Join(tmpDir, "1pctl"), "/usr/local/bin/1pctl"); err != nil {
			failUpgrade(req.Version, fmt.Errorf("upgrade 1pctl failed, err: %v", err))
			u.handleRollback(originalDir, 2, svcInfo)
			return
		}
		if err := ctl_conf.UpdateInFile("/usr/local/bin/1pctl", "BASE_DIR", global.CONF.Base.InstallDir); err != nil {
			failUpgrade(req.Version, fmt.Errorf("upgrade basedir in 1pctl failed, err: %v", err))
			u.handleRollback(originalDir, 2, svcInfo)
			return
		}
		if err := ctl_conf.UpdateInFile("/usr/local/bin/1pctl", "LANGUAGE", oldLang); err != nil {
			failUpgrade(req.Version, fmt.Errorf("upgrade language in 1pctl failed, err: %v", err))
			u.handleRollback(originalDir, 2, svcInfo)
			return
		}
		// The panel reads its version from ORIGINAL_VERSION in 1pctl at
		// startup (init/viper) and the startup hook syncs SystemVersion to
		// it. Pin it to the installed fork tag, otherwise a package whose
		// 1pctl carries another version would make the panel report (and
		// keep offering) the wrong version after the restart.
		if err := ctl_conf.UpdateInFile("/usr/local/bin/1pctl", "ORIGINAL_VERSION", req.Version); err != nil {
			failUpgrade(req.Version, fmt.Errorf("upgrade version in 1pctl failed, err: %v", err))
			u.handleRollback(originalDir, 2, svcInfo)
			return
		}
		initScriptPath := path.Join(tmpDir, "initscript")

		if err := files.CopyItem(false, true, path.Join(initScriptPath, svcInfo.selCoreName), svcInfo.basePath); err != nil {
			failUpgrade(req.Version, fmt.Errorf("upgrade %s failed, err: %v", svcInfo.coreName, err))
			u.handleRollback(originalDir, 3, svcInfo)
			return
		}
		if err := files.CopyItem(false, true, path.Join(initScriptPath, svcInfo.selAgentName), svcInfo.basePath); err != nil {
			failUpgrade(req.Version, fmt.Errorf("upgrade %s failed, err: %v", svcInfo.agentName, err))
			u.handleRollback(originalDir, 3, svcInfo)
			return
		}

		if err := files.CopyItem(true, true, path.Join(tmpDir, "lang"), "/usr/local/bin"); err != nil {
			failUpgrade(req.Version, fmt.Errorf("update language files failed: %v", err))
			u.handleRollback(originalDir, 4, svcInfo)
			return
		}
		if err := files.CopyFileWithRename(path.Join(tmpDir, "GeoIP.mmdb"), path.Join(global.CONF.Base.InstallDir, "1panel/geo/GeoIP.mmdb")); err != nil {
			failUpgrade(req.Version, fmt.Errorf("update GeoIP database failed: %v", err))
			u.handleRollback(originalDir, 4, svcInfo)
			return
		}

		global.LOG.Info("upgrade successful!")
		dropBackupCopies()
		// No upstream node auto-upgrade and no upstream install-statistics
		// script: both would pull upstream packages / scripts.
		resetForkReleaseCache()
		_ = settingRepo.Update("SystemVersion", req.Version)
		_ = global.AgentDB.Model(&model.Setting{}).Where("key = ?", "SystemVersion").Updates(map[string]interface{}{"value": req.Version}).Error
		global.CONF.Base.Version = req.Version
		_ = os.RemoveAll(downloadDir)
		_ = settingRepo.Update("SystemStatus", "Free")

		controller.RestartPanel(true, true, true)
	}()
	return nil
}

func (u *UpgradeService) Rollback(req dto.OperateByID) error {
	log, _ := upgradeLogRepo.Get(repo.WithByID(req.ID), upgradeLogRepo.WithByNodeID(0))
	if log.ID == 0 {
		return buserr.New("ErrRecordNotFound")
	}
	svcInfo, err := loadServiceInfo()
	if err != nil {
		return err
	}
	u.handleRollback(log.BackupFile, 3, svcInfo)
	return nil
}

type noteHelper struct {
	Docs []noteDetailHelper `json:"docs"`
}
type noteDetailHelper struct {
	Location string `json:"location"`
	Text     string `json:"text"`
	Title    string `json:"title"`
}

func (u *UpgradeService) LoadRelease() ([]dto.ReleasesNotes, error) {
	// Fork build: the changelog is the fork's GitHub release list.
	return forkReleaseNotesList()
}

func parseReleaseHTML(reader io.Reader) ([]dto.ReleasesNotes, error) {
	doc, err := html.Parse(reader)
	if err != nil {
		return nil, err
	}
	var article *html.Node
	for node := range doc.Descendants() {
		if node.Type == html.ElementNode && node.Data == "article" {
			article = node
			break
		}
	}
	if article == nil {
		return nil, fmt.Errorf("release notes article not found")
	}
	textContent := func(node *html.Node) string {
		var text strings.Builder
		for child := range node.Descendants() {
			if child.Type == html.TextNode {
				text.WriteString(child.Data)
			}
		}
		return strings.TrimSpace(strings.ReplaceAll(text.String(), "\u200b", ""))
	}
	var notes []dto.ReleasesNotes
	for heading := range article.Descendants() {
		if heading.Type != html.ElementNode || heading.Data != "h3" {
			continue
		}
		version := textContent(heading)
		if !strings.HasPrefix(version, "v") {
			continue
		}
		item := dto.ReleasesNotes{Version: version}
		var content strings.Builder
		section := ""
		for node := heading.NextSibling; node != nil; node = node.NextSibling {
			if node.Type != html.ElementNode {
				continue
			}
			if node.Data == "h1" || node.Data == "h2" || node.Data == "h3" {
				break
			}
			if item.CreatedAt == "" {
				date := textContent(node)
				if _, err := time.Parse("2006年1月2日", date); node.Data != "p" || err != nil {
					return nil, fmt.Errorf("release date not found for %s", version)
				}
				item.CreatedAt = date
				continue
			}
			if node.Data == "p" {
				section = textContent(node)
			}
			for child := range node.Descendants() {
				if child.Type != html.ElementNode || child.Data != "li" {
					continue
				}
				switch section {
				case "新增功能":
					item.NewCount++
				case "功能优化":
					item.OptimizationCount++
				case "问题修复":
					item.FixCount++
				}
			}
			if err := html.Render(&content, node); err != nil {
				return nil, err
			}
		}
		if item.CreatedAt == "" || content.Len() == 0 {
			return nil, fmt.Errorf("release notes content not found for %s", version)
		}
		item.Content = content.String()
		notes = append(notes, item)
	}
	if len(notes) == 0 {
		return nil, fmt.Errorf("release notes versions not found")
	}
	return notes, nil
}

func analyzeDoc(version, content string) dto.ReleasesNotes {
	var item dto.ReleasesNotes
	parts := strings.Split(content, "<p>")
	if len(parts) < 3 {
		return item
	}
	item.CreatedAt = strings.ReplaceAll(strings.TrimSpace(parts[1]), "</p>", "")
	for i := 1; i < len(parts); i++ {
		if strings.Contains(parts[i], "问题修复") || strings.Contains(parts[i], "Bug Fixes") {
			item.FixCount = strings.Count(parts[i], "<li>")
		}
		if strings.Contains(parts[i], "新增功能") || strings.Contains(parts[i], "New Features") {
			item.NewCount = strings.Count(parts[i], "<li>")
		}
		if strings.Contains(parts[i], "功能优化") || strings.Contains(parts[i], "Improvements") {
			item.OptimizationCount = strings.Count(parts[i], "<li>")
		}
	}
	item.Content = strings.Replace(content, fmt.Sprintf("<p>%s</p>", item.CreatedAt), "", 1)
	item.Version = version
	return item
}

func checkUpgradeSpace() error {
	dir := global.CONF.Base.InstallDir
	var stat syscall.Statfs_t
	if err := syscall.Statfs(dir, &stat); err != nil {
		return err
	}
	avail := stat.Bavail * uint64(stat.Bsize)
	if avail < minUpgradeFreeSpace {
		return fmt.Errorf("available space of %s is %d MB, less than required 500MB", dir, avail>>20)
	}
	return nil
}

func (u *UpgradeService) handleBackup(originalDir string, svcInfo serviceInfo) error {
	if err := files.CopyItem(false, true, "/usr/local/bin/1panel-core", originalDir); err != nil {
		return err
	}
	if err := files.CopyItem(false, true, "/usr/local/bin/1panel-agent", originalDir); err != nil {
		return err
	}
	if err := files.CopyItem(false, true, "/usr/local/bin/1pctl", originalDir); err != nil {
		return err
	}
	if err := files.CopyItem(true, true, "/usr/local/bin/lang", originalDir); err != nil {
		return err
	}
	if err := files.CopyItem(false, true, path.Join(svcInfo.basePath, svcInfo.coreName), originalDir); err != nil {
		return err
	}
	if err := files.CopyItem(false, true, path.Join(svcInfo.basePath, svcInfo.agentName), originalDir); err != nil {
		return err
	}
	if err := files.CopyItem(true, true, path.Join(global.CONF.Base.InstallDir, "1panel/db"), originalDir); err != nil {
		return err
	}
	if err := files.CopyItem(false, true, path.Join(global.CONF.Base.InstallDir, "1panel/geo/GeoIP.mmdb"), originalDir); err != nil {
		return err
	}
	return nil
}

func (u *UpgradeService) handleRollback(originalDir string, errStep int, svcInfo serviceInfo) {
	_ = settingRepo.Update("SystemStatus", "Free")
	dbPath := path.Join(global.CONF.Base.InstallDir, "1panel")
	if _, err := os.Stat(path.Join(originalDir, "db")); err == nil {
		if err := os.Chmod(path.Join(originalDir, "db"), 0700); err != nil {
			global.LOG.Errorf("set rollback db dir permissions failed, err: %v", err)
		} else if err := files.CopyItem(true, true, path.Join(originalDir, "db"), dbPath); err != nil {
			global.LOG.Errorf("rollback 1panel db failed, err: %v", err)
		}
	}
	if err := files.CopyFileWithRename(path.Join(originalDir, "1panel-core"), "/usr/local/bin/1panel-core"); err != nil {
		global.LOG.Errorf("rollback 1panel-core failed, err: %v", err)
	}
	if err := files.CopyFileWithRename(path.Join(originalDir, "1panel-agent"), "/usr/local/bin/1panel-agent"); err != nil {
		global.LOG.Errorf("rollback 1panel-agent failed, err: %v", err)
	}
	if errStep == 1 {
		return
	}
	if err := files.CopyFileWithRename(path.Join(originalDir, "1pctl"), "/usr/local/bin/1pctl"); err != nil {
		global.LOG.Errorf("rollback 1pctl failed, err: %v", err)
	}
	if errStep == 2 {
		return
	}
	if err := files.CopyFileWithRename(path.Join(originalDir, svcInfo.coreName), path.Join(svcInfo.basePath, svcInfo.coreName)); err != nil {
		global.LOG.Errorf("rollback %s failed, err: %v", svcInfo.coreName, err)
	}
	if err := files.CopyFileWithRename(path.Join(originalDir, svcInfo.agentName), path.Join(svcInfo.basePath, svcInfo.agentName)); err != nil {
		global.LOG.Errorf("rollback %s failed, err: %v", svcInfo.agentName, err)
	}
	if errStep == 3 {
		return
	}
	if err := files.CopyItem(true, true, path.Join(originalDir, "lang"), "/usr/local/bin"); err != nil {
		global.LOG.Errorf("rollback language files failed, err: %v", err)
	}
	if err := files.CopyFileWithRename(path.Join(originalDir, "GeoIP.mmdb"), path.Join(global.CONF.Base.InstallDir, "1panel/geo/GeoIP.mmdb")); err != nil {
		global.LOG.Errorf("rollback GeoIP database failed, err: %v", err)
	}
}

func (u *UpgradeService) loadVersionByMode(developer, currentVersion string) (string, string, string) {
	var current, latest string
	if global.CONF.Base.Mode == "dev" {
		devVersionLatest := u.loadVersion(true, currentVersion, "dev")
		return devVersionLatest, "", ""
	}

	betaVersionLatest := ""
	latest = u.loadVersion(true, currentVersion, "stable")
	current = u.loadVersion(false, currentVersion, "stable")
	if developer == constant.StatusEnable {
		betaVersionLatest = u.loadVersion(true, currentVersion, "beta")
	}
	if current != latest {
		return betaVersionLatest, current, latest
	}

	versionPart := strings.Split(current, ".")
	if len(versionPart) < 3 {
		return betaVersionLatest, "", latest
	}
	num, _ := strconv.Atoi(versionPart[1])
	if num == 0 {
		return betaVersionLatest, "", latest
	}
	if num >= 10 {
		if current[:6] == currentVersion[:6] {
			return betaVersionLatest, current, ""
		}
		return betaVersionLatest, "", latest
	}
	if current[:5] == currentVersion[:5] {
		return betaVersionLatest, "", ""
	}
	return betaVersionLatest, "", latest
}

func (u *UpgradeService) loadVersion(isLatest bool, currentVersion, mode string) string {
	path := fmt.Sprintf("%s/%s/latest", global.RepoURL(), mode)
	if !isLatest {
		path = fmt.Sprintf("%s/%s/latest.current", global.RepoURL(), mode)
	}
	_, latestVersionRes, err := req_helper.HandleRequestWithProxy(path, http.MethodGet, constant.TimeOut20s)
	if err != nil {
		global.LOG.Errorf("load latest version from oss failed, err: %v", err)
		return ""
	}
	version := string(latestVersionRes)
	if strings.Contains(version, "<") {
		global.LOG.Errorf("load latest version from oss failed, err: %v", version)
		return ""
	}
	if isLatest {
		return u.checkVersion(version, currentVersion)
	}

	versionMap := make(map[string]string)
	if err := json.Unmarshal(latestVersionRes, &versionMap); err != nil {
		global.LOG.Errorf("load latest version from oss failed (error unmarshal), err: %v", err)
		return ""
	}

	versionPart := strings.Split(currentVersion, ".")
	if len(versionPart) < 3 {
		global.LOG.Errorf("current version is error format: %s", currentVersion)
		return ""
	}
	num, _ := strconv.Atoi(versionPart[1])
	if num >= 10 {
		if version, ok := versionMap[currentVersion[0:5]]; ok {
			return u.checkVersion(version, currentVersion)
		}
		return ""
	}
	if version, ok := versionMap[currentVersion[0:4]]; ok {
		return u.checkVersion(version, currentVersion)
	}
	return ""
}

func (u *UpgradeService) checkVersion(v2, v1 string) string {
	addSuffix := false
	if !strings.Contains(v1, "-") {
		v1 = v1 + "-lts"
	}
	if !strings.Contains(v2, "-") {
		addSuffix = true
		v2 = v2 + "-lts"
	}
	if common.ComparePanelVersion(v2, v1) {
		if addSuffix {
			return strings.TrimSuffix(v2, "-lts")
		}
		return v2
	}
	return ""
}

func (u *UpgradeService) loadReleaseNotes(path string) (string, error) {
	_, releaseNotes, err := req_helper.HandleRequestWithProxy(path, http.MethodGet, constant.TimeOut20s)
	if err != nil {
		return "", err
	}
	return string(releaseNotes), nil
}

func loadArch() (string, error) {
	std, err := cmd.NewCommandMgr().RunWithStdout("uname", "-a")
	if err != nil {
		return "", fmt.Errorf("std: %s, err: %s", std, err.Error())
	}
	if strings.Contains(std, "x86_64") {
		return "amd64", nil
	}
	if strings.Contains(std, "arm64") || strings.Contains(std, "aarch64") {
		return "arm64", nil
	}
	if strings.Contains(std, "armv7l") {
		return "armv7", nil
	}
	if strings.Contains(std, "ppc64le") {
		return "ppc64le", nil
	}
	if strings.Contains(std, "s390x") {
		return "s390x", nil
	}
	if strings.Contains(std, "riscv64") {
		return "riscv64", nil
	}
	return "", fmt.Errorf("unsupported such arch: %s", std)
}

func dropBackupCopies() {
	backupCopies, _ := settingRepo.GetValueByKey("UpgradeBackupCopies")
	if err := upgradeUtil.DropBackupCopies(global.CONF.Base.InstallDir, backupCopies); err != nil {
		global.LOG.Errorf("read upgrade dir failed, err: %v", err)
	}
}
