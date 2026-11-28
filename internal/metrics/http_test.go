package metrics

import (
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/BingyanStudio/backend-template-go/internal/auth"
	mymw "github.com/BingyanStudio/backend-template-go/internal/middleware"
	"github.com/labstack/echo/v5"
	"github.com/labstack/echo/v5/middleware"
	"github.com/prometheus/client_golang/prometheus"
)

func TestHTTPMetrics(t *testing.T) {
	e := echo.NewWithConfig(echo.Config{
		HTTPErrorHandler: mymw.CustomHTTPErrorHandler,
		Logger:           slog.New(slog.NewTextHandler(io.Discard, nil)),
	})
	registry := prometheus.NewRegistry()
	e.Use(HTTPMiddleware(registry))
	e.Use(middleware.CORSWithConfig(middleware.CORSConfig{AllowOrigins: []string{"https://frontend.example"}}))
	e.Use(mymw.Logger())
	tokens, err := auth.NewTokenIssuer(strings.Repeat("x", 32), "test", "test")
	if err != nil {
		t.Fatal(err)
	}
	e.Use(mymw.JWTMiddleware(tokens, []string{"/items/", "/fail", "/panic", "/committed"}))
	e.Use(middleware.RecoverWithConfig(middleware.RecoverConfig{DisablePrintStack: true}))
	e.GET("/items/:id", func(c *echo.Context) error { return c.String(http.StatusOK, "ok") })
	e.GET("/protected", func(c *echo.Context) error { return c.NoContent(http.StatusOK) })
	e.GET("/fail", func(*echo.Context) error { return echo.ErrServiceUnavailable })
	e.GET("/panic", func(*echo.Context) error { panic("test") })
	e.GET("/committed", func(c *echo.Context) error {
		if err := c.String(http.StatusAccepted, "accepted"); err != nil {
			return err
		}
		return errors.New("error after response")
	})
	for _, request := range []struct {
		method, path string
		status       int
	}{
		{http.MethodGet, "/items/123?token=secret", 200},
		{http.MethodGet, "/items/456", 200},
		{http.MethodGet, "/missing-one", 404},
		{http.MethodGet, "/missing-two", 404},
		{http.MethodGet, "/protected", 401},
		{http.MethodGet, "/fail", 503},
		{http.MethodGet, "/panic", 500},
		{http.MethodGet, "/committed", 202},
		{http.MethodOptions, "/items/123", 204},
		{"CUSTOM-ONE", "/missing-one", 404},
		{"CUSTOM-TWO", "/missing-two", 404},
	} {
		req := httptest.NewRequest(request.method, request.path, nil)
		req.Host = strings.ReplaceAll(request.path, "/", "-") + ".example"
		req.Header.Set("Origin", "https://frontend.example")
		req.Header.Set("Access-Control-Request-Method", http.MethodGet)
		response := httptest.NewRecorder()
		e.ServeHTTP(response, req)
		if response.Code != request.status {
			t.Fatalf("%s %s returned %d, want %d", request.method, request.path, response.Code, request.status)
		}
	}
	handler := Handler(registry)
	for range 2 {
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/metrics", nil))
		if response.Code != http.StatusOK {
			t.Fatalf("scrape returned %d", response.Code)
		}
		body := response.Body.String()
		for _, sample := range []string{
			`http_requests_total{code="200",host="",method="GET",url="/items/:id"} 2`,
			`http_requests_total{code="404",host="",method="GET",url=""} 2`,
			`http_requests_total{code="401",host="",method="GET",url="/protected"} 1`,
			`http_requests_total{code="503",host="",method="GET",url="/fail"} 1`,
			`http_requests_total{code="500",host="",method="GET",url="/panic"} 1`,
			`http_requests_total{code="202",host="",method="GET",url="/committed"} 1`,
			`http_requests_total{code="204",host="",method="OPTIONS",url="/items/:id"} 1`,
			`http_requests_total{code="404",host="",method="OTHER",url=""} 2`,
			`http_request_duration_seconds_count{code="200",host="",method="GET",url="/items/:id"} 2`,
			`http_request_size_bytes_count{code="200",host="",method="GET",url="/items/:id"} 2`,
			`http_response_size_bytes_sum{code="200",host="",method="GET",url="/items/:id"} 4`,
		} {
			if !strings.Contains(body, sample+"\n") {
				t.Errorf("missing sample %s", sample)
			}
		}
		for _, raw := range []string{"secret", `url="/items/123`, `url="/items/456`, "missing-one", "CUSTOM-", ".example", `url="/metrics"`} {
			if strings.Contains(body, raw) {
				t.Errorf("unbounded or scrape label in metrics: %s", raw)
			}
		}
	}
	response := httptest.NewRecorder()
	e.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	if response.Code != http.StatusNotFound {
		t.Fatalf("business server exposed /metrics: %d", response.Code)
	}
}
