package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/BingyanStudio/backend-template-go/internal/auth"
	"github.com/BingyanStudio/backend-template-go/internal/config"
	"github.com/BingyanStudio/backend-template-go/internal/controller/param"
	"github.com/BingyanStudio/backend-template-go/internal/db"
	"github.com/BingyanStudio/backend-template-go/internal/metrics"
	mymw "github.com/BingyanStudio/backend-template-go/internal/middleware"
	"github.com/BingyanStudio/backend-template-go/internal/views"
	"github.com/getsentry/sentry-go"
	sentryecho "github.com/getsentry/sentry-go/echo"
	"github.com/labstack/echo/v5"
	"github.com/labstack/echo/v5/middleware"
)

func main() {
	// 初始化配置
	err := config.LoadConfig()
	if err != nil {
		slog.Error("配置初始化失败", "error", err)
		panic(err)
	}

	// 初始化日志
	level := slog.LevelWarn
	if config.C.Get().Debug {
		level = slog.LevelDebug
	}
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{
		AddSource: true,
		Level:     level,
	}))
	slog.SetDefault(logger)

	// 初始化数据库
	// err = db.InitMongoDB(config.C.Mongo)
	// if err != nil {
	// 	slog.Error("数据库初始化失败", "error", err)
	// 	panic(err)
	// }
	// slog.Warn("MongoDB 连接成功")
	if err := db.InitRedisClient(config.C.Get().Redis); err != nil {
		slog.Error("Redis 客户端初始化失败", "error", err)
		panic(err)
	}
	defer db.CloseRedisClient()

	// 初始化 OIDC 与本服务的 JWT 签名密钥
	authClient, err := auth.NewClient(context.Background(), config.C.Get().Auth, db.RedisClient)
	if err != nil {
		slog.Error("OIDC 初始化失败", "error", err)
		panic(err)
	}
	slog.Warn("OIDC 初始化成功")

	// 启动数据维护和修补任务

	e := echo.NewWithConfig(echo.Config{
		HTTPErrorHandler: mymw.CustomHTTPErrorHandler,
		Validator:        param.GetValidator(),
		IPExtractor: func(r *http.Request) string {
			xri := r.Header.Get(echo.HeaderXRealIP)
			if xri != "" {
				return xri
			}
			xff := r.Header.Get(echo.HeaderXForwardedFor)
			if xff != "" {
				return xff
			}
			return r.RemoteAddr
		},
		Logger: logger,
	})

	registry := metrics.Register(db.RedisClient)
	e.Use(metrics.HTTPMiddleware(registry))

	env := os.Getenv("ENV")

	if env != "dev" {
		sampleRate := 0.3
		if err := sentry.Init(sentry.ClientOptions{
			Dsn:              config.C.Get().SentryDsn,
			EnableTracing:    true,
			TracesSampleRate: sampleRate,
		}); err != nil {
			slog.Error("Sentry initialization failed", "error", err)
		}

		e.Use(middleware.CORSWithConfig(middleware.CORSConfig{
			AllowOrigins: []string{authClient.FrontendOrigin},
		}))
	}

	e.Use(middleware.RequestID())

	e.Use(mymw.Logger())
	e.Use(mymw.JWTMiddleware(authClient.Tokens, config.C.Get().SkipperPaths))

	e.Use(middleware.Recover())

	if env != "dev" {
		e.Use(sentryecho.New(sentryecho.Options{
			Repanic: true,
		}))
		e.Use(mymw.SentryUserMiddleware())
	}

	e.Use(middleware.Gzip())

	// defer db.CloseMongoDB()

	views.InitViews(e, authClient)

	// 启动服务器
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	err = serve(ctx, config.C.Get(), e, metrics.Handler(registry))
	if err != nil {
		slog.Error("服务器启动失败", "error", err)
		panic(err)
	}
}

func serve(ctx context.Context, conf config.AppConfig, app, exporter http.Handler) error {
	metricsPort := conf.MetricsPort
	if metricsPort == 0 {
		metricsPort = 9090
	}
	if metricsPort < 1 || metricsPort > 65535 || metricsPort == conf.Port {
		return errors.New("metrics_port must be between 1 and 65535 and differ from port")
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	results := make(chan error, 2)
	for _, server := range []struct {
		port    int
		handler http.Handler
	}{{conf.Port, app}, {metricsPort, exporter}} {
		go func() {
			start := echo.StartConfig{
				Address: ":" + strconv.Itoa(server.port),
				BeforeServeFunc: func(s *http.Server) error {
					s.ReadHeaderTimeout = 5 * time.Second
					return nil
				},
			}
			results <- start.Start(ctx, server.handler)
		}()
	}
	err := <-results
	cancel()
	return errors.Join(err, <-results)
}
