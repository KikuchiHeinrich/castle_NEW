package db

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/BingyanStudio/backend-template-go/internal/config"
	"github.com/redis/go-redis/v9"
)

var RedisClient *redis.Client

func InitRedisClient(conf config.RedisConfig) error {
	if conf.Addr == "" {
		return errors.New("redis.addr is required")
	}
	client := redis.NewClient(&redis.Options{
		Addr: conf.Addr, Password: conf.Password, DB: conf.DB, ContextTimeoutEnabled: true,
	})
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := client.Ping(ctx).Err(); err != nil {
		client.Close()
		return fmt.Errorf("connect to Redis: %w", err)
	}
	RedisClient = client
	return nil
}

func CloseRedisClient() error {
	return RedisClient.Close()
}
