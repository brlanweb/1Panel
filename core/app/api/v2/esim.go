package v2

import (
	"github.com/1Panel-dev/1Panel/core/app/api/v2/helper"
	"github.com/1Panel-dev/1Panel/core/app/dto"
	"github.com/gin-gonic/gin"
)

// @Tags Esim
// @Summary List ESIM accounts
// @Success 200 {array} dto.EsimInfo
// @Security ApiKeyAuth
// @Security Timestamp
// @Router /core/esim/list [post]
func (b *BaseApi) ListEsim(c *gin.Context) {
	list, err := esimService.List()
	if err != nil {
		helper.InternalServer(c, err)
		return
	}
	helper.SuccessWithData(c, list)
}

// @Tags Esim
// @Summary Create ESIM account
// @Accept json
// @Param request body dto.EsimCreate true "request"
// @Success 200 {object} dto.EsimInfo
// @Security ApiKeyAuth
// @Security Timestamp
// @Router /core/esim [post]
// @x-panel-log {"bodyKeys":["name"],"paramKeys":[],"BeforeFunctions":[],"formatZH":"添加 ESIM 号码 [name]","formatEN":"add ESIM number [name]"}
func (b *BaseApi) CreateEsim(c *gin.Context) {
	var req dto.EsimCreate
	if err := helper.CheckBindAndValidate(&req, c); err != nil {
		return
	}
	info, err := esimService.Create(req)
	if err != nil {
		helper.InternalServer(c, err)
		return
	}
	helper.SuccessWithData(c, info)
}

// @Tags Esim
// @Summary Update ESIM account
// @Accept json
// @Param request body dto.EsimUpdate true "request"
// @Success 200
// @Security ApiKeyAuth
// @Security Timestamp
// @Router /core/esim/update [post]
// @x-panel-log {"bodyKeys":["name"],"paramKeys":[],"BeforeFunctions":[],"formatZH":"更新 ESIM 号码 [name]","formatEN":"update ESIM number [name]"}
func (b *BaseApi) UpdateEsim(c *gin.Context) {
	var req dto.EsimUpdate
	if err := helper.CheckBindAndValidate(&req, c); err != nil {
		return
	}
	if err := esimService.Update(req); err != nil {
		helper.InternalServer(c, err)
		return
	}
	helper.Success(c)
}

// @Tags Esim
// @Summary Delete ESIM account
// @Accept json
// @Param request body dto.OperateByID true "request"
// @Success 200
// @Security ApiKeyAuth
// @Security Timestamp
// @Router /core/esim/del [post]
// @x-panel-log {"bodyKeys":["id"],"paramKeys":[],"BeforeFunctions":[{"input_column":"id","input_value":"id","isList":false,"db":"esim_accounts","output_column":"name","output_value":"name"}],"formatZH":"删除 ESIM 号码 [name]","formatEN":"delete ESIM number [name]"}
func (b *BaseApi) DeleteEsim(c *gin.Context) {
	var req dto.OperateByID
	if err := helper.CheckBindAndValidate(&req, c); err != nil {
		return
	}
	if err := esimService.Delete(req.ID); err != nil {
		helper.InternalServer(c, err)
		return
	}
	helper.Success(c)
}

// @Tags Esim
// @Summary Load the login captcha of an ESIM account
// @Accept json
// @Param request body dto.OperateByID true "request"
// @Success 200 {object} dto.EsimCaptcha
// @Security ApiKeyAuth
// @Security Timestamp
// @Router /core/esim/captcha [post]
func (b *BaseApi) LoadEsimCaptcha(c *gin.Context) {
	var req dto.OperateByID
	if err := helper.CheckBindAndValidate(&req, c); err != nil {
		return
	}
	captcha, err := esimService.Captcha(req.ID)
	if err != nil {
		helper.InternalServer(c, err)
		return
	}
	helper.SuccessWithData(c, captcha)
}

// @Tags Esim
// @Summary Log in an ESIM account with the captcha answer
// @Accept json
// @Param request body dto.EsimLogin true "request"
// @Success 200 {object} dto.EsimResult
// @Security ApiKeyAuth
// @Security Timestamp
// @Router /core/esim/login [post]
func (b *BaseApi) LoginEsim(c *gin.Context) {
	var req dto.EsimLogin
	if err := helper.CheckBindAndValidate(&req, c); err != nil {
		return
	}
	result, err := esimService.Login(req)
	if err != nil {
		helper.InternalServer(c, err)
		return
	}
	helper.SuccessWithData(c, result)
}

// @Tags Esim
// @Summary Refresh the usage of an ESIM account
// @Accept json
// @Param request body dto.OperateByID true "request"
// @Success 200 {object} dto.EsimResult
// @Security ApiKeyAuth
// @Security Timestamp
// @Router /core/esim/refresh [post]
func (b *BaseApi) RefreshEsim(c *gin.Context) {
	var req dto.OperateByID
	if err := helper.CheckBindAndValidate(&req, c); err != nil {
		return
	}
	result, err := esimService.Refresh(req.ID)
	if err != nil {
		helper.InternalServer(c, err)
		return
	}
	helper.SuccessWithData(c, result)
}
