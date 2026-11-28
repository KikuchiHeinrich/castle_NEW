package views

import (
	"net/http"

	"github.com/BingyanStudio/backend-template-go/internal/auth"
	"github.com/BingyanStudio/backend-template-go/internal/controller"
	"github.com/BingyanStudio/backend-template-go/internal/controller/param"
	"github.com/labstack/echo/v5"
)

func AuthRoutes(g *echo.Group, client *auth.Client) {
	g.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			c.Response().Header().Set("Cache-Control", "no-store")
			c.Response().Header().Set("Pragma", "no-cache")
			c.Response().Header().Set("Referrer-Policy", "no-referrer")
			if origin := c.Request().Header.Get("Origin"); c.Request().Method == http.MethodPost && origin != "" && origin != client.FrontendOrigin {
				return param.Error(c, http.StatusForbidden, "不允许的请求来源", nil)
			}
			return next(c)
		}
	})
	handler := controller.Auth{Client: client}
	g.GET("/login", handler.Login)
	g.POST("/callback", handler.Callback)
	g.POST("/refresh", handler.RefreshToken)
	g.POST("/logout", handler.Logout)
}
