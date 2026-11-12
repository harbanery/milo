package config

import (
	"context"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/sirupsen/logrus"
	"github.com/spf13/viper"
)

func NewRedisConfig(viper *viper.Viper, log *logrus.Logger) *redis.Client {
	options, err := redis.ParseURL(viper.GetString("redis_url"))
	if err != nil {
		log.Fatalf("invalid REDIS_URL: %v", err)
	}

	client := redis.NewClient(options)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	_, err = client.Ping(ctx).Result()
	if err != nil {
		fmt.Printf("could not connect to Redis: %v (continuing, some features will retry at runtime)\n", err)
	}

	return client
}
