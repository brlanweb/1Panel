package v2

import (
	"github.com/1Panel-dev/1Panel/agent/app/api/v2/helper"
	"github.com/1Panel-dev/1Panel/agent/app/dto"
	"github.com/gin-gonic/gin"
)

// @Tags Website
// @Summary Load website guard (scanner ban) rule and bans
// @Success 200 {object} dto.WebsiteGuardInfo
// @Security ApiKeyAuth
// @Security Timestamp
// @Router /websites/guard [get]
func (b *BaseApi) GetWebsiteGuard(c *gin.Context) {
	res, err := websiteService.GetWebsiteGuard()
	if err != nil {
		helper.InternalServer(c, err)
		return
	}
	helper.SuccessWithData(c, res)
}

// @Tags Website
// @Summary Update website guard rule
// @Accept json
// @Param request body dto.WebsiteGuardConfig true "request"
// @Success 200
// @Security ApiKeyAuth
// @Security Timestamp
// @Router /websites/guard/update [post]
func (b *BaseApi) UpdateWebsiteGuard(c *gin.Context) {
	var req dto.WebsiteGuardConfig
	if err := helper.CheckBindAndValidate(&req, c); err != nil {
		return
	}
	if err := websiteService.UpdateWebsiteGuard(req); err != nil {
		helper.InternalServer(c, err)
		return
	}
	helper.Success(c)
}

// @Tags Website
// @Summary Ban IPs manually
// @Accept json
// @Param request body dto.WebsiteGuardBanReq true "request"
// @Success 200
// @Security ApiKeyAuth
// @Security Timestamp
// @Router /websites/guard/ban [post]
func (b *BaseApi) BanWebsiteGuard(c *gin.Context) {
	var req dto.WebsiteGuardBanReq
	if err := helper.CheckBindAndValidate(&req, c); err != nil {
		return
	}
	if err := websiteService.BanWebsiteGuard(req); err != nil {
		helper.InternalServer(c, err)
		return
	}
	helper.Success(c)
}

// @Tags Website
// @Summary Unban IPs
// @Accept json
// @Param request body dto.WebsiteGuardUnbanReq true "request"
// @Success 200
// @Security ApiKeyAuth
// @Security Timestamp
// @Router /websites/guard/unban [post]
func (b *BaseApi) UnbanWebsiteGuard(c *gin.Context) {
	var req dto.WebsiteGuardUnbanReq
	if err := helper.CheckBindAndValidate(&req, c); err != nil {
		return
	}
	if err := websiteService.UnbanWebsiteGuard(req); err != nil {
		helper.InternalServer(c, err)
		return
	}
	helper.Success(c)
}
