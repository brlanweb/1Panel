package router

import (
	v2 "github.com/1Panel-dev/1Panel/core/app/api/v2"
	"github.com/1Panel-dev/1Panel/core/middleware"
	"github.com/gin-gonic/gin"
)

type EsimRouter struct{}

func (s *EsimRouter) InitRouter(Router *gin.RouterGroup) {
	esimRouter := Router.Group("esim").
		Use(middleware.SessionAuth()).
		Use(middleware.PasswordExpired())
	baseApi := v2.ApiGroupApp.BaseApi
	{
		esimRouter.POST("", baseApi.CreateEsim)
		esimRouter.POST("/list", baseApi.ListEsim)
		esimRouter.POST("/update", baseApi.UpdateEsim)
		esimRouter.POST("/del", baseApi.DeleteEsim)
		esimRouter.POST("/captcha", baseApi.LoadEsimCaptcha)
		esimRouter.POST("/login", baseApi.LoginEsim)
		esimRouter.POST("/refresh", baseApi.RefreshEsim)
	}
}
