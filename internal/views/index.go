package views

import (
	"github.com/BingyanStudio/backend-template-go/internal/auth"
	"github.com/labstack/echo/v5"
)

func InitViews(e *echo.Echo, client *auth.Client) {
	AuthRoutes(e.Group("/auth"), client)
	HealthCheckRoutes(e.Group("/health"))
}

func HealthCheckRoutes(g *echo.Group) {
	g.GET("/", func(c *echo.Context) error {
		return c.JSON(200, map[string]string{
			"status": "ok",
		})
	})
}
