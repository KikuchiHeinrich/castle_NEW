package auth

import (
	"errors"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

const AccessTokenLifetime = 15 * time.Minute

type Identity struct {
	Subject           string `json:"sub"`
	Name              string `json:"name"`
	Nickname          string `json:"nickname"`
	PreferredUsername string `json:"preferred_username"`
	Picture           string `json:"picture"`
	Avatar            string `json:"avatar"`
	Role              any    `json:"role"`
}

type Claims struct {
	jwt.RegisteredClaims
	Name   string `json:"name"`
	Avatar string `json:"avatar,omitempty"`
	Role   any    `json:"role,omitempty"`
}

func (c Claims) Validate() error {
	if c.Subject == "" {
		return errors.New("JWT subject is required")
	}
	return nil
}

type TokenIssuer struct {
	key      []byte
	issuer   string
	audience string
}

func NewTokenIssuer(secret, issuer, audience string) (*TokenIssuer, error) {
	if len(secret) < 32 {
		return nil, errors.New("jwt_secret must contain at least 32 bytes")
	}
	return &TokenIssuer{key: []byte(secret), issuer: issuer, audience: audience}, nil
}

func (i *TokenIssuer) Issue(identity Identity) (string, error) {
	if identity.Subject == "" {
		return "", errors.New("OIDC subject is required")
	}
	name := identity.Name
	if name == "" {
		name = identity.Nickname
	}
	if name == "" {
		name = identity.PreferredUsername
	}
	if name == "" {
		name = identity.Subject
	}
	avatar := identity.Picture
	if avatar == "" {
		avatar = identity.Avatar
	}
	now := time.Now()
	claims := Claims{
		Issuer: i.issuer, Subject: identity.Subject, Audience: jwt.ClaimStrings{i.audience},
		IssuedAt: jwt.NewNumericDate(now), ExpiresAt: jwt.NewNumericDate(now.Add(AccessTokenLifetime)),
		Name: name, Avatar: avatar, Role: identity.Role,
	}
	return jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(i.key)
}

func (i *TokenIssuer) Parse(raw string) (*jwt.Token, error) {
	return jwt.ParseWithClaims(raw, &Claims{}, func(*jwt.Token) (any, error) {
		return i.key, nil
	}, jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithIssuer(i.issuer), jwt.WithAudience(i.audience), jwt.WithExpirationRequired(), jwt.WithIssuedAt())
}
