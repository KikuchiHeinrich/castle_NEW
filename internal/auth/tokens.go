package auth

import (
	"context"
	"crypto/subtle"
	"errors"
	"fmt"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"
)

func (c *Client) Exchange(ctx context.Context, code, state string) (Identity, error) {
	nonce, err := c.consumeState(ctx, state)
	if err != nil {
		return Identity{}, err
	}
	ctx = oidc.ClientContext(ctx, c.httpClient)
	token, err := c.oauth.Exchange(ctx, code)
	if err != nil {
		return Identity{}, fmt.Errorf("OIDC code exchange: %w", err)
	}
	return c.identity(ctx, token, nonce)
}

func (c *Client) identity(ctx context.Context, token *oauth2.Token, nonce string) (Identity, error) {
	var identity Identity
	raw, _ := token.Extra("id_token").(string)
	if raw != "" {
		idToken, err := c.verifier.Verify(ctx, raw)
		if err != nil {
			return identity, fmt.Errorf("verify OIDC ID token: %w", err)
		}
		if nonce == "" || subtle.ConstantTimeCompare([]byte(idToken.Nonce), []byte(nonce)) != 1 {
			return identity, errors.New("OIDC nonce mismatch")
		}
		if idToken.AccessTokenHash != "" {
			if err := idToken.VerifyAccessToken(token.AccessToken); err != nil {
				return identity, err
			}
		}
		var claims struct {
			Identity
			AuthorizedParty string `json:"azp"`
		}
		if err := idToken.Claims(&claims); err != nil {
			return identity, err
		}
		if claims.Subject == "" {
			return identity, errors.New("OIDC ID token is missing sub")
		}
		if (len(idToken.Audience) > 1 && claims.AuthorizedParty == "") ||
			(claims.AuthorizedParty != "" && claims.AuthorizedParty != c.oauth.ClientID) {
			return identity, errors.New("OIDC authorized party mismatch")
		}
		identity = claims.Identity
	} else {
		return identity, errors.New("OIDC token response is missing id_token")
	}
	if c.provider.UserInfoEndpoint() != "" {
		info, err := c.provider.UserInfo(ctx, oauth2.StaticTokenSource(token))
		if err != nil {
			return identity, fmt.Errorf("OIDC userinfo: %w", err)
		}
		if info.Subject == "" || (identity.Subject != "" && info.Subject != identity.Subject) {
			return identity, errors.New("OIDC userinfo subject mismatch")
		}
		if err := info.Claims(&identity); err != nil {
			return identity, err
		}
	}
	if identity.Subject == "" {
		return identity, errors.New("OIDC response has no verified subject")
	}
	return identity, nil
}
