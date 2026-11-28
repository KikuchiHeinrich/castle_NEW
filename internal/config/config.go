package config

import (
	"fmt"
	"log/slog"
	"os"

	"github.com/BingyanStudio/config-center-next/pkg/bycfg"
)

// type MongoConfig struct {
// 	URI      string `mapstructure:"uri" json:"uri" yaml:"uri"`
// 	Database string `mapstructure:"database" json:"database" yaml:"database"`
// }

type RedisConfig struct {
	Addr     string `mapstructure:"addr" json:"addr" yaml:"addr"`
	Password string `mapstructure:"password" json:"password" yaml:"password"`
	DB       int    `mapstructure:"db" json:"db" yaml:"db"`
}

type AuthConfig struct {
	DiscoveryURL string `mapstructure:"discovery_url" json:"discovery_url" yaml:"discovery_url"`
	RedirectURL  string `mapstructure:"redirect_url" json:"redirect_url" yaml:"redirect_url"`
	Scopes       string `mapstructure:"scopes" json:"scopes" yaml:"scopes"`
	JWTSecret    string `mapstructure:"jwt_secret" json:"jwt_secret" yaml:"jwt_secret"`
	ClientID     string `mapstructure:"client_id" json:"client_id" yaml:"client_id"`
	ClientSecret string `mapstructure:"client_secret" json:"client_secret" yaml:"client_secret"`
}

type AppConfig struct {
	Auth            AuthConfig  `mapstructure:"auth" json:"auth" yaml:"auth"`
	Redis           RedisConfig `mapstructure:"redis" json:"redis" yaml:"redis"`
	NotificationAPI string      `mapstructure:"notification_api" json:"notification_api" yaml:"notification_api"`
	// Mongo        MongoConfig `mapstructure:"mongo" json:"mongo" yaml:"mongo"`
	Debug        bool     `mapstructure:"debug" json:"debug" yaml:"debug"`
	Port         int      `mapstructure:"port" json:"port" yaml:"port"`
	MetricsPort  int      `mapstructure:"metrics_port" json:"metrics_port" yaml:"metrics_port"`
	SkipperPaths []string `mapstructure:"skipper_paths" json:"skipper_paths" yaml:"skipper_paths"`
	SentryDsn    string   `mapstructure:"sentry_dsn" json:"sentry_dsn" yaml:"sentry_dsn"`
}

var C *bycfg.Bycfg[AppConfig]

func LoadConfig() error {
	params := &bycfg.BycfgParams[AppConfig]{
		Logger: slog.Default(),
	}

	var (
		c   *bycfg.Bycfg[AppConfig]
		err error
	)
	if os.Getenv("POD_NAME") != "" {
		if _, err = bycfg.Init("config-center-next.config-center-next:50051"); err != nil {
			return fmt.Errorf("failed to init config center: %w", err)
		}
		c, err = bycfg.New(os.Getenv("APP_NAME"), "config", params)
		if err != nil {
			return fmt.Errorf("failed to read config from config center: %w", err)
		}
	} else {
		slog.Info("本地调试")
		c, err = bycfg.NewLocal("config/default.yaml", params)
		if err != nil {
			return err
		}
	}
	C = c
	return nil
}
