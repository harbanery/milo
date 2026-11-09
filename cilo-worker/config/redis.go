package config

import (
	"context"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/sirupsen/logrus"
)

// NewRedis connects to Redis from REDIS_URL (redis://default:pass@host:6379/0)
// and verifies the connection with a ping.
func NewRedis(cfg *Config, log *logrus.Logger) *redis.Client {
	if cfg.RedisURL == "" {
		log.Fatal("REDIS_URL is required")
	}

	opts, err := redis.ParseURL(cfg.RedisURL)
	if err != nil {
		log.Fatalf("invalid REDIS_URL: %v", err)
	}

	client := redis.NewClient(opts)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := client.Ping(ctx).Err(); err != nil {
		log.Fatalf("failed to connect to redis: %v", err)
	}

	log.Infof("connected to redis at %s (db %d)", opts.Addr, opts.DB)
	return client
}
