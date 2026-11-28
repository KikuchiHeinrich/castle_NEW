package middleware

import (
	"net/http"
	"regexp"
	"slices"
	"strings"

	"github.com/BingyanStudio/backend-template-go/internal/auth"
	"github.com/golang-jwt/jwt/v5"
	echojwt "github.com/labstack/echo-jwt/v5"
	"github.com/labstack/echo/v5"
)

func JWTMiddleware(tokens *auth.TokenIssuer, skipperPaths []string) echo.MiddlewareFunc {
	return echojwt.WithConfig(echojwt.Config{
		TokenLookup: "header:Authorization:Bearer ",
		ParseTokenFunc: func(_ *echo.Context, raw string) (any, error) {
			return tokens.Parse(raw)
		},
		SuccessHandler: func(c *echo.Context) error {
			claims := c.Get("user").(*jwt.Token).Claims.(*auth.Claims)
			c.Set("oauth_id", claims.Subject)
			c.Set("name", claims.Name)
			c.Set("avatar", claims.Avatar)
			c.Set("role", claims.Role)
			return nil
		},
		Skipper: CustomSkipper(slices.Clone(skipperPaths)),
	})
}

func CustomSkipper(skipperPaths []string) func(c *echo.Context) bool {
	for i := range skipperPaths {
		skipperPaths[i] = "(?:^" + skipperPaths[i] + ")" // 前缀匹配
	}

	regexStr := strings.Join(skipperPaths, "|")
	r := regexp.MustCompile(regexStr)

	return func(c *echo.Context) bool {
		// 404 请求在 Echo 路由阶段不会设置 Path，直接跳过 JWT。
		if c.Path() == "" {
			return true
		}

		if c.Request().Method == http.MethodOptions {
			return true
		}

		path := c.Request().URL.Path

		// internal use only path
		if strings.HasPrefix(path, "/internal/") || path == "/health" {
			return true
		}

		// auth callback and refresh path
		if strings.HasPrefix(path, "/auth/") {
			return true
		}

		if len(skipperPaths) > 0 && r.MatchString(path) && c.Request().Method == http.MethodGet {
			return !strings.HasPrefix(c.Request().Header.Get("Authorization"), "Bearer ")
		}

		return false
	}
}
