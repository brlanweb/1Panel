package v2

import "github.com/1Panel-dev/1Panel/core/app/service"

type ApiGroup struct {
	BaseApi
}

var ApiGroupApp = new(ApiGroup)

var (
	runtimeDiagnosticsService   = service.NewIRuntimeDiagnosticsService()
	authService                 = service.NewIAuthService()
	backupService               = service.NewIBackupService()
	settingService              = service.NewISettingService()
	logService                  = service.NewILogService()
	upgradeService              = service.NewIUpgradeService()
	groupService                = service.NewIGroupService()
	clusterNodeService          = service.NewIClusterNodeService()
	clusterSyncService          = service.NewIClusterSyncService()
	clusterMonitorService       = service.NewIClusterMonitorService()
	clusterDbReplicationService = service.NewIClusterDbReplicationService()
	computeService              = service.NewIComputeService()
	commandService              = service.NewICommandService()
	scriptService               = service.NewIScriptService()
	esimService                 = service.NewIEsimService()
)
