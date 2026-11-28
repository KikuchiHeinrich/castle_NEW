package controller_test

import (
	"bytes"
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/BingyanStudio/backend-template-go/internal/auth"
	"github.com/BingyanStudio/backend-template-go/internal/config"
	"github.com/BingyanStudio/backend-template-go/internal/views"
	"github.com/golang-jwt/jwt/v5"
	"github.com/labstack/echo/v5"
	"github.com/redis/go-redis/v9"
)

func TestFrontendManagedTokens(t *testing.T) {
	addr := os.Getenv("REDIS_TEST_ADDR")
	if addr == "" {
		t.Skip("set REDIS_TEST_ADDR to run Redis integration tests")
	}
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	const redirect = "https://frontend.example/login/callback"
	var exchanges atomic.Int32
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		issuer := "http://" + r.Host
		w.Header().Set("Content-Type", "application/json")
		write := func(value any) { _ = json.NewEncoder(w).Encode(value) }
		switch r.URL.Path {
		case "/.well-known/openid-configuration":
			write(map[string]any{
				"issuer": issuer, "authorization_endpoint": issuer + "/authorize",
				"token_endpoint": issuer + "/token", "jwks_uri": issuer + "/jwks",
				"id_token_signing_alg_values_supported": []string{"RS256"},
			})
		case "/jwks":
			write(map[string]any{"keys": []any{map[string]any{
				"kty": "RSA", "kid": "provider", "alg": "RS256", "use": "sig",
				"n": base64.RawURLEncoding.EncodeToString(key.N.Bytes()), "e": "AQAB",
			}}})
		case "/token":
			id, secret, ok := r.BasicAuth()
			if r.Method != http.MethodPost || !ok || id != "client" || secret != "secret" || r.ParseForm() != nil ||
				r.Form.Get("redirect_uri") != redirect || r.Form.Get("grant_type") != "authorization_code" {
				http.Error(w, "invalid token request", http.StatusBadRequest)
				return
			}
			exchanges.Add(1)
			token := jwt.NewWithClaims(jwt.SigningMethodRS256, jwt.MapClaims{
				"iss": issuer, "aud": "client", "sub": "user-1", "name": "Alice",
				"nonce": r.Form.Get("code"), "exp": time.Now().Add(time.Minute).Unix(),
			})
			token.Header["kid"] = "provider"
			raw, err := token.SignedString(key)
			if err != nil {
				t.Error(err)
				w.WriteHeader(http.StatusInternalServerError)
				return
			}
			write(map[string]any{"access_token": "upstream-access", "refresh_token": "upstream-refresh", "id_token": raw, "token_type": "Bearer"})
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(provider.Close)
	store := redis.NewClient(&redis.Options{Addr: addr})
	t.Cleanup(func() { store.Close() })
	client, err := auth.NewClient(t.Context(), config.AuthConfig{
		DiscoveryURL: provider.URL + "/.well-known/openid-configuration", RedirectURL: redirect,
		ClientID: "client", ClientSecret: "secret", Scopes: "profile", JWTSecret: "local-service-test-secret-at-least-32-bytes",
	}, store)
	if err != nil {
		t.Fatal(err)
	}
	e := echo.New()
	views.InitViews(e, client)
	type responseData struct {
		auth.LoginParameters
		AccessToken  string `json:"access_token"`
		RefreshToken string `json:"refresh_token"`
		TokenType    string `json:"token_type"`
		ExpiresIn    int    `json:"expires_in"`
	}
	request := func(method, path string, body map[string]string, status int) responseData {
		t.Helper()
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest(method, path, bytes.NewReader(raw))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Origin", client.FrontendOrigin)
		response := httptest.NewRecorder()
		e.ServeHTTP(response, req)
		if response.Code != status {
			t.Fatalf("%s %s: status %d, want %d: %s", method, path, response.Code, status, response.Body)
		}
		if len(response.Header().Values("Set-Cookie")) != 0 {
			t.Fatal("backend wrote a cookie")
		}
		if strings.Contains(response.Body.String(), "upstream-") || strings.Contains(response.Body.String(), `"id_token"`) {
			t.Fatal("backend returned an upstream token")
		}
		if path == "/auth/logout" {
			return responseData{}
		}
		var result struct{ Data responseData }
		if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
			t.Fatal(err)
		}
		return result.Data
	}
	login := request(http.MethodGet, "/auth/login", nil, http.StatusOK)
	if login.ClientID != "client" || login.AuthorizationEndpoint != provider.URL+"/authorize" ||
		login.RedirectURI != redirect || login.ResponseType != "code" || login.Scope != "openid profile" || login.State == "" || login.Nonce == "" {
		t.Fatalf("incorrect login parameters: %+v", login.LoginParameters)
	}
	callback := map[string]string{"code": login.Nonce, "state": login.State}
	tokens := request(http.MethodPost, "/auth/callback", callback, http.StatusOK)
	parsed, err := client.Tokens.Parse(tokens.AccessToken)
	if err != nil {
		t.Fatal(err)
	}
	if parsed.Method.Alg() != "HS256" || parsed.Claims.(*auth.Claims).Subject != "user-1" ||
		tokens.RefreshToken == "" || tokens.TokenType != "Bearer" || tokens.ExpiresIn != 900 {
		t.Fatal("incorrect local token response")
	}
	request(http.MethodPost, "/auth/callback", callback, http.StatusBadRequest)
	refresh := map[string]string{"refresh_token": tokens.RefreshToken}
	next := request(http.MethodPost, "/auth/refresh", refresh, http.StatusOK)
	if next.RefreshToken == "" || next.RefreshToken == tokens.RefreshToken || exchanges.Load() != 1 {
		t.Fatal("refresh did not rotate locally")
	}
	request(http.MethodPost, "/auth/refresh", refresh, http.StatusUnauthorized)
	request(http.MethodPost, "/auth/refresh", map[string]string{"refresh_token": next.RefreshToken}, http.StatusUnauthorized)
	login = request(http.MethodGet, "/auth/login", nil, http.StatusOK)
	request(http.MethodPost, "/auth/callback", map[string]string{"code": "wrong-nonce", "state": login.State}, http.StatusUnauthorized)
	login = request(http.MethodGet, "/auth/login", nil, http.StatusOK)
	tokens = request(http.MethodPost, "/auth/callback", map[string]string{"code": login.Nonce, "state": login.State}, http.StatusOK)
	refresh = map[string]string{"refresh_token": tokens.RefreshToken}
	request(http.MethodPost, "/auth/logout", refresh, http.StatusOK)
	request(http.MethodPost, "/auth/logout", refresh, http.StatusOK)
	request(http.MethodPost, "/auth/refresh", refresh, http.StatusUnauthorized)
	for _, path := range []string{"/auth/callback", "/auth/refresh", "/auth/logout"} {
		request(http.MethodPost, path, nil, http.StatusBadRequest)
	}
}
