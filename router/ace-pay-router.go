package router

import (
	"github.com/QuantumNous/new-api/controller"
	"github.com/QuantumNous/new-api/middleware"

	"github.com/gin-gonic/gin"
)

func registerAcePayRoutes(apiRouter *gin.RouterGroup) {
	acePayUserRoute := apiRouter.Group("/ace-pay")
	acePayUserRoute.Use(middleware.DisableCache(), middleware.UserAuth())
	{
		acePayUserRoute.GET("/info", controller.GetAcePayInfo)
		acePayUserRoute.POST("/crypto/orders",
			middleware.CriticalRateLimit(),
			middleware.UserCriticalRateLimit("ace-pay-order"),
			controller.CreateAcePayCryptoOrder,
		)
		acePayUserRoute.GET("/crypto/orders", controller.ListUserAcePayCryptoOrders)
		acePayUserRoute.GET("/crypto/orders/:trade_no", controller.GetUserAcePayCryptoOrder)
		acePayUserRoute.POST("/crypto/orders/:trade_no/cancel", controller.CancelUserAcePayCryptoOrder)
	}

	acePayAdminRoute := apiRouter.Group("/ace-pay/admin")
	acePayAdminRoute.Use(middleware.DisableCache())
	{
		acePayAdminRoute.GET("/config", middleware.RootAuth(), controller.GetAcePayAdminConfig)
		acePayAdminRoute.PUT("/config", middleware.RootAuth(), controller.UpdateAcePayAdminConfig)
		acePayAdminRoute.GET("/orders", middleware.AdminAuth(), controller.ListAdminAcePayOrders)
		acePayAdminRoute.POST("/orders/:trade_no/complete", middleware.RootAuth(), controller.AdminCompleteAcePayOrder)
		acePayAdminRoute.POST("/cny/redemptions", middleware.RootAuth(), controller.CreateAcePayCNYRedemptions)
	}
}
