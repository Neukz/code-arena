// Package config loads environment-based configuration shared by api and worker.
package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
)

// Config holds environment variables shared by the API gateway and worker.
type Config struct {
	APIPort            string
	DatabaseURL        string
	RabbitMQURL        string
	LogLevel           string
	CORSAllowedOrigins []string
	RateLimitPerMinute int
	RateLimitBurst     int
}

// Load reads configuration from environment variables.
// Required variables return an error when missing; optional variables use sensible defaults.
func Load() (*Config, error) {
	port := os.Getenv("API_PORT")
	if port == "" {
		port = "8080"
	}

	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		return nil, fmt.Errorf("DATABASE_URL environment variable is required")
	}

	rmqURL := os.Getenv("RABBITMQ_URL")
	if rmqURL == "" {
		return nil, fmt.Errorf("RABBITMQ_URL environment variable is required")
	}

	logLevel := os.Getenv("LOG_LEVEL")
	if logLevel == "" {
		logLevel = "info"
	}

	var corsOrigins []string
	if v := strings.TrimSpace(os.Getenv("CORS_ALLOWED_ORIGINS")); v != "" {
		corsOrigins = strings.Split(v, ",")
		for i := range corsOrigins {
			corsOrigins[i] = strings.TrimSpace(corsOrigins[i])
		}
	}

	perMinute, err := positiveInt("RATE_LIMIT_PER_MINUTE", 10)
	if err != nil {
		return nil, err
	}
	burst, err := positiveInt("RATE_LIMIT_BURST", 5)
	if err != nil {
		return nil, err
	}

	return &Config{
		APIPort:            port,
		DatabaseURL:        dbURL,
		RabbitMQURL:        rmqURL,
		LogLevel:           logLevel,
		CORSAllowedOrigins: corsOrigins,
		RateLimitPerMinute: perMinute,
		RateLimitBurst:     burst,
	}, nil
}

// positiveInt reads a positive integer variable, or returns def when it is unset.
func positiveInt(name string, def int) (int, error) {
	v := strings.TrimSpace(os.Getenv(name))
	if v == "" {
		return def, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil || n <= 0 {
		return 0, fmt.Errorf("%s must be a positive integer, got %q", name, v)
	}
	return n, nil
}
