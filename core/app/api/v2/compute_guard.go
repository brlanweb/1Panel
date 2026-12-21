package v2

import (
	"github.com/1Panel-dev/1Panel/core/app/dto"
	"github.com/gin-gonic/gin"
)

// @Tags Compute
// @Summary AI model traffic for the realtime screen
// @Success 200 {object} dto.ComputeLive
// @Security ApiKeyAuth
// @Security Timestamp
// @Router /core/compute/live [get]
func (b *BaseApi) ComputeLive(c *gin.Context) {
	computeReply(c, computeService.Live(), nil)
}

// @Tags Compute
// @Summary Load the ai call guard rule and blocks
// @Success 200 {object} dto.ComputeGuardInfo
// @Security ApiKeyAuth
// @Security Timestamp
// @Router /core/compute/guard [get]
func (b *BaseApi) ComputeGetGuard(c *gin.Context) {
	computeReply(c, computeService.GetGuard(), nil)
}

// @Tags Compute
// @Summary Update the ai call guard rule
// @Accept json
// @Param request body dto.ComputeGuardConfig true "request"
// @Success 200
// @Security ApiKeyAuth
// @Security Timestamp
// @Router /core/compute/guard/update [post]
func (b *BaseApi) ComputeUpdateGuard(c *gin.Context) {
	req, ok := computeBind[dto.ComputeGuardConfig](c)
	if !ok {
		return
	}
	computeReply(c, nil, computeService.UpdateGuard(req))
}

// @Tags Compute
// @Summary Block IPs or keys manually
// @Accept json
// @Param request body dto.ComputeGuardBanReq true "request"
// @Success 200
// @Security ApiKeyAuth
// @Security Timestamp
// @Router /core/compute/guard/ban [post]
func (b *BaseApi) ComputeBanGuard(c *gin.Context) {
	req, ok := computeBind[dto.ComputeGuardBanReq](c)
	if !ok {
		return
	}
	computeReply(c, nil, computeService.BanGuard(req))
}

// @Tags Compute
// @Summary Unblock IPs or keys
// @Accept json
// @Param request body dto.ComputeGuardUnbanReq true "request"
// @Success 200
// @Security ApiKeyAuth
// @Security Timestamp
// @Router /core/compute/guard/unban [post]
func (b *BaseApi) ComputeUnbanGuard(c *gin.Context) {
	req, ok := computeBind[dto.ComputeGuardUnbanReq](c)
	if !ok {
		return
	}
	computeReply(c, nil, computeService.UnbanGuard(req))
}
