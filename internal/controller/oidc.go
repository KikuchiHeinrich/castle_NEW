package controller

import (
	"errors"
	"net/http"

	"github.com/BingyanStudio/backend-template-go/internal/auth"
	"github.com/BingyanStudio/backend-template-go/internal/controller/param"
	"github.com/labstack/echo/v5"
)

type Auth struct {
	Client *auth.Client
}

type callbackRequest struct {
	Code  string `json:"code" form:"code"`
	State string `json:"state" form:"state"`
}

type refreshRequest struct {
	RefreshToken string `json:"refresh_token" form:"refresh_token"`
}

func (a Auth) Login(c *echo.Context) error {
	params, err := a.Client.StartLogin(c.Request().Context())
	if err != nil {
		return param.Error(c, http.StatusServiceUnavailable, "无法创建登录状态", err)
	}
	return param.Success(c, params)
}

func (a Auth) Callback(c *echo.Context) error {
	var req callbackRequest
	if err := c.Bind(&req); err != nil || req.Code == "" || req.State == "" {
		return param.Error(c, http.StatusBadRequest, "需要 code 和 state", err)
	}
	identity, err := a.Client.Exchange(c.Request().Context(), req.Code, req.State)
	if err != nil {
		if errors.Is(err, auth.ErrInvalidState) {
			return param.Error(c, http.StatusBadRequest, "登录状态无效或已过期", nil)
		}
		if errors.Is(err, auth.ErrStateUnavailable) {
			return param.Error(c, http.StatusServiceUnavailable, "无法读取登录状态", err)
		}
		return param.Error(c, http.StatusUnauthorized, "OIDC 登录失败", err)
	}

	// 如果需要维护自己的 user 数据库，在此处查询/创建用户

	session, err := a.Client.CreateSession(c.Request().Context(), identity)
	if err != nil {
		return param.Error(c, http.StatusServiceUnavailable, "无法创建应用会话", err)
	}
	return a.tokenResponse(c, identity, session)
}

func (a Auth) RefreshToken(c *echo.Context) error {
	var req refreshRequest
	if err := c.Bind(&req); err != nil || req.RefreshToken == "" {
		return param.Error(c, http.StatusBadRequest, "需要 refresh_token", err)
	}
	identity, refreshToken, err := a.Client.RefreshSession(c.Request().Context(), req.RefreshToken)
	if err != nil {
		if errors.Is(err, auth.ErrInvalidSession) {
			return param.Error(c, http.StatusUnauthorized, "应用会话已失效，请重新登录", nil)
		}
		return param.Error(c, http.StatusServiceUnavailable, "无法读取应用会话", err)
	}
	return a.tokenResponse(c, identity, refreshToken)
}

func (a Auth) Logout(c *echo.Context) error {
	var req refreshRequest
	if err := c.Bind(&req); err != nil || req.RefreshToken == "" {
		return param.Error(c, http.StatusBadRequest, "需要 refresh_token", err)
	}
	if err := a.Client.DeleteSession(c.Request().Context(), req.RefreshToken); err != nil {
		return param.Error(c, http.StatusServiceUnavailable, "无法删除应用会话", err)
	}
	return param.Success(c, nil)
}

func (a Auth) tokenResponse(c *echo.Context, identity auth.Identity, refreshToken string) error {
	accessToken, err := a.Client.Tokens.Issue(identity)
	if err != nil {
		return param.Error(c, http.StatusInternalServerError, "签发 JWT 失败", err)
	}
	return param.Success(c, map[string]any{
		"access_token":  accessToken,
		"refresh_token": refreshToken,
		"token_type":    "Bearer",
		"expires_in":    int(auth.AccessTokenLifetime.Seconds()),
		"sub":           identity.Subject,
	})
}
