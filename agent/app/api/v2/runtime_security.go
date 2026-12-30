package v2

import (
	"net/netip"
	"strings"

	"github.com/1Panel-dev/1Panel/agent/app/api/v2/helper"
	"github.com/1Panel-dev/1Panel/agent/app/dto"
	"github.com/gin-gonic/gin"
)

// @Tags Runtime Security
// @Summary Load runtime security status
// @Success 200 {object} dto.RuntimeSecurityStatus
// @Security ApiKeyAuth
// @Security Timestamp
// @Router /toolbox/security/status [get]
func (b *BaseApi) LoadRuntimeSecurityStatus(c *gin.Context) {
	data, err := runtimeSecurityService.LoadStatus(c.Request.Context())
	if err != nil {
		helper.InternalServer(c, err)
		return
	}
	helper.SuccessWithData(c, data)
}

// @Tags Runtime Security
// @Summary Load runtime security config
// @Success 200 {object} dto.RuntimeSecurityConfig
// @Security ApiKeyAuth
// @Security Timestamp
// @Router /toolbox/security/config [get]
func (b *BaseApi) LoadRuntimeSecurityConfig(c *gin.Context) {
	data, err := runtimeSecurityService.LoadConfig()
	if err != nil {
		helper.InternalServer(c, err)
		return
	}
	helper.SuccessWithData(c, data)
}

// @Tags Runtime Security
// @Summary Update runtime security config
// @Accept json
// @Param request body dto.RuntimeSecurityConfig true "request"
// @Success 200
// @Security ApiKeyAuth
// @Security Timestamp
// @Router /toolbox/security/config/update [post]
// @x-panel-log {"bodyKeys":["autoAnalyze","autoActions"],"paramKeys":[],"BeforeFunctions":[],"formatZH":"修改运行时安全配置 自动分析 [autoAnalyze] 自动处置 [autoActions]","formatEN":"update runtime security config, auto analysis [autoAnalyze], auto actions [autoActions]"}
func (b *BaseApi) UpdateRuntimeSecurityConfig(c *gin.Context) {
	var req dto.RuntimeSecurityConfig
	if err := helper.CheckBindAndValidate(&req, c); err != nil {
		return
	}
	if err := runtimeSecurityService.UpdateConfig(req); err != nil {
		helper.InternalServer(c, err)
		return
	}
	helper.Success(c)
}

// @Tags Runtime Security
// @Summary Install kernel monitoring
// @Accept json
// @Param request body dto.RuntimeSecurityInstall true "request"
// @Success 200
// @Security ApiKeyAuth
// @Security Timestamp
// @Router /toolbox/security/install [post]
// @x-panel-log {"bodyKeys":[],"paramKeys":[],"BeforeFunctions":[],"formatZH":"安装内核行为监控","formatEN":"install kernel behavior monitoring"}
func (b *BaseApi) InstallRuntimeSecurity(c *gin.Context) {
	var req dto.RuntimeSecurityInstall
	if err := helper.CheckBindAndValidate(&req, c); err != nil {
		return
	}
	if err := runtimeSecurityService.Install(req); err != nil {
		helper.InternalServer(c, err)
		return
	}
	helper.Success(c)
}

// @Tags Runtime Security
// @Summary Operate kernel monitoring
// @Accept json
// @Param request body dto.RuntimeSecurityOperate true "request"
// @Success 200
// @Security ApiKeyAuth
// @Security Timestamp
// @Router /toolbox/security/operate [post]
// @x-panel-log {"bodyKeys":["operation"],"paramKeys":[],"BeforeFunctions":[],"formatZH":"[operation] 内核行为监控","formatEN":"[operation] kernel behavior monitoring"}
func (b *BaseApi) OperateRuntimeSecurity(c *gin.Context) {
	var req dto.RuntimeSecurityOperate
	if err := helper.CheckBindAndValidate(&req, c); err != nil {
		return
	}
	if err := runtimeSecurityService.Operate(c.Request.Context(), req); err != nil {
		helper.InternalServer(c, err)
		return
	}
	helper.Success(c)
}

// @Tags Runtime Security
// @Summary Page security events
// @Accept json
// @Param request body dto.SecurityEventSearch true "request"
// @Success 200 {object} dto.PageResult
// @Security ApiKeyAuth
// @Security Timestamp
// @Router /toolbox/security/event/search [post]
func (b *BaseApi) SearchSecurityEvents(c *gin.Context) {
	var req dto.SecurityEventSearch
	if err := helper.CheckBindAndValidate(&req, c); err != nil {
		return
	}
	total, items, err := runtimeSecurityService.SearchEvents(req)
	if err != nil {
		helper.InternalServer(c, err)
		return
	}
	helper.SuccessWithData(c, dto.PageResult{Total: total, Items: items})
}

// @Tags Runtime Security
// @Summary Start intrusion scan
// @Success 200
// @Security ApiKeyAuth
// @Security Timestamp
// @Router /toolbox/security/scan [post]
// @x-panel-log {"bodyKeys":[],"paramKeys":[],"BeforeFunctions":[],"formatZH":"执行入侵扫描","formatEN":"start intrusion scan"}
func (b *BaseApi) StartSecurityScan(c *gin.Context) {
	if err := runtimeSecurityService.StartScan(); err != nil {
		helper.InternalServer(c, err)
		return
	}
	helper.Success(c)
}

// @Tags Runtime Security
// @Summary Page intrusion scans
// @Accept json
// @Param request body dto.PageInfo true "request"
// @Success 200 {object} dto.PageResult
// @Security ApiKeyAuth
// @Security Timestamp
// @Router /toolbox/security/scan/search [post]
func (b *BaseApi) SearchSecurityScans(c *gin.Context) {
	var req dto.PageInfo
	if err := helper.CheckBindAndValidate(&req, c); err != nil {
		return
	}
	total, items, err := runtimeSecurityService.SearchScans(req)
	if err != nil {
		helper.InternalServer(c, err)
		return
	}
	helper.SuccessWithData(c, dto.PageResult{Total: total, Items: items})
}

// @Tags Runtime Security
// @Summary Start AI security analysis
// @Accept json
// @Param request body dto.SecurityAnalyze true "request"
// @Success 200 {object} dto.SecurityAnalyzeResult
// @Security ApiKeyAuth
// @Security Timestamp
// @Router /toolbox/security/analyze [post]
// @x-panel-log {"bodyKeys":[],"paramKeys":[],"BeforeFunctions":[],"formatZH":"执行 AI 安全分析","formatEN":"start AI security analysis"}
func (b *BaseApi) AnalyzeSecurity(c *gin.Context) {
	var req dto.SecurityAnalyze
	if err := helper.CheckBindAndValidate(&req, c); err != nil {
		return
	}
	data, err := runtimeSecurityService.Analyze(req)
	if err != nil {
		helper.InternalServer(c, err)
		return
	}
	helper.SuccessWithData(c, data)
}

// @Tags Runtime Security
// @Summary Page AI security analyses
// @Accept json
// @Param request body dto.PageInfo true "request"
// @Success 200 {object} dto.PageResult
// @Security ApiKeyAuth
// @Security Timestamp
// @Router /toolbox/security/analysis/search [post]
func (b *BaseApi) SearchSecurityAnalyses(c *gin.Context) {
	var req dto.PageInfo
	if err := helper.CheckBindAndValidate(&req, c); err != nil {
		return
	}
	total, items, err := runtimeSecurityService.SearchAnalyses(req)
	if err != nil {
		helper.InternalServer(c, err)
		return
	}
	helper.SuccessWithData(c, dto.PageResult{Total: total, Items: items})
}

// @Tags Runtime Security
// @Summary Page security actions
// @Accept json
// @Param request body dto.SecurityActionSearch true "request"
// @Success 200 {object} dto.PageResult
// @Security ApiKeyAuth
// @Security Timestamp
// @Router /toolbox/security/action/search [post]
func (b *BaseApi) SearchSecurityActions(c *gin.Context) {
	var req dto.SecurityActionSearch
	if err := helper.CheckBindAndValidate(&req, c); err != nil {
		return
	}
	total, items, err := runtimeSecurityService.SearchActions(req)
	if err != nil {
		helper.InternalServer(c, err)
		return
	}
	helper.SuccessWithData(c, dto.PageResult{Total: total, Items: items})
}

// @Tags Runtime Security
// @Summary Operate security action
// @Accept json
// @Param request body dto.SecurityActionOperate true "request"
// @Success 200
// @Security ApiKeyAuth
// @Security Timestamp
// @Router /toolbox/security/action/operate [post]
// @x-panel-log {"bodyKeys":["id","operation"],"paramKeys":[],"BeforeFunctions":[{"input_column":"id","input_value":"id","isList":false,"db":"security_actions","output_column":"target","output_value":"target"}],"formatZH":"[operation] 安全处置 [target]","formatEN":"[operation] security action [target]"}
func (b *BaseApi) OperateSecurityAction(c *gin.Context) {
	var req dto.SecurityActionOperate
	if err := helper.CheckBindAndValidate(&req, c); err != nil {
		return
	}
	if err := runtimeSecurityService.OperateAction(req, loadAuditUser(c), requestAddresses(c)); err != nil {
		helper.InternalServer(c, err)
		return
	}
	helper.Success(c)
}

// requestAddresses lists every address the request claims to come from. It is
// only used to stop administrators from blocking themselves, never for trust.
func requestAddresses(c *gin.Context) []string {
	values := strings.Split(c.GetHeader("X-Forwarded-For"), ",")
	values = append(values, c.GetHeader("X-Real-IP"), c.RemoteIP())
	var addresses []string
	for _, value := range values {
		if addr, err := netip.ParseAddr(strings.TrimSpace(value)); err == nil {
			addresses = append(addresses, addr.Unmap().String())
		}
	}
	return addresses
}
