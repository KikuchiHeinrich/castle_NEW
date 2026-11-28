package auth

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/BingyanStudio/backend-template-go/internal/config"
	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/redis/go-redis/v9"
	"golang.org/x/oauth2"
)

type Client struct {
	Tokens         *TokenIssuer
	FrontendOrigin string
	provider       *oidc.Provider
	verifier       *oidc.IDTokenVerifier
	oauth          oauth2.Config
	httpClient     *http.Client
	store          *redis.Client
}

func NewClient(ctx context.Context, cfg config.AuthConfig, store *redis.Client) (*Client, error) {
	if cfg.ClientID == "" || cfg.ClientSecret == "" {
		return nil, errors.New("OIDC client_id and client_secret are required")
	}
	if store == nil {
		return nil, errors.New("redis client is required")
	}
	tokens, err := NewTokenIssuer(cfg.JWTSecret, cfg.RedirectURL, cfg.ClientID)
	if err != nil {
		return nil, err
	}
	client := &http.Client{Timeout: 10 * time.Second}
	issuer, ok := strings.CutSuffix(strings.TrimSuffix(cfg.DiscoveryURL, "/"), "/.well-known/openid-configuration")
	if !ok {
		return nil, errors.New("discovery_url must end with /.well-known/openid-configuration")
	}
	ctx = oidc.ClientContext(ctx, client)
	provider, err := oidc.NewProvider(ctx, issuer)
	if err != nil {
		return nil, fmt.Errorf("OIDC discovery: %w", err)
	}
	var metadata struct {
		JWKSURL      string   `json:"jwks_uri"`
		TokenMethods []string `json:"token_endpoint_auth_methods_supported"`
	}
	if err := provider.Claims(&metadata); err != nil {
		return nil, fmt.Errorf("decode OIDC discovery: %w", err)
	}
	endpoint := provider.Endpoint()
	endpoint.AuthStyle, err = clientAuthStyle(metadata.TokenMethods)
	if err != nil {
		return nil, err
	}
	scopes := strings.Fields(cfg.Scopes)
	if !slices.Contains(scopes, oidc.ScopeOpenID) {
		scopes = append([]string{oidc.ScopeOpenID}, scopes...)
	}
	frontend, _ := url.Parse(cfg.RedirectURL)
	return &Client{
		Tokens:         tokens,
		FrontendOrigin: frontend.Scheme + "://" + frontend.Host, store: store,
		provider: provider, verifier: provider.Verifier(&oidc.Config{ClientID: cfg.ClientID}),
		oauth: oauth2.Config{
			ClientID: cfg.ClientID, ClientSecret: cfg.ClientSecret, RedirectURL: cfg.RedirectURL,
			Endpoint: endpoint, Scopes: scopes,
		},
		httpClient: client,
	}, nil
}

func clientAuthStyle(methods []string) (oauth2.AuthStyle, error) {
	if len(methods) == 0 || slices.Contains(methods, "client_secret_basic") {
		return oauth2.AuthStyleInHeader, nil
	}
	if slices.Contains(methods, "client_secret_post") {
		return oauth2.AuthStyleInParams, nil
	}
	return 0, errors.New("OIDC provider must support client_secret_basic or client_secret_post")
}
