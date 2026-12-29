package config_test

import (
	"testing"

	"github.com/Neukz/code-arena/internal/config"
)

func setRequired(t *testing.T) {
	t.Helper()
	t.Setenv("DATABASE_URL", "postgres://localhost/db")
	t.Setenv("RABBITMQ_URL", "amqp://localhost/")
}

func TestLoad_RateLimitDefaults(t *testing.T) {
	setRequired(t)
	t.Setenv("RATE_LIMIT_PER_MINUTE", "")
	t.Setenv("RATE_LIMIT_BURST", "")

	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.RateLimitPerMinute != 10 || cfg.RateLimitBurst != 5 {
		t.Errorf("rate limit = %d per minute, burst %d; want 10, 5", cfg.RateLimitPerMinute, cfg.RateLimitBurst)
	}
}

func TestLoad_RateLimitFromEnv(t *testing.T) {
	setRequired(t)
	t.Setenv("RATE_LIMIT_PER_MINUTE", "1000")
	t.Setenv("RATE_LIMIT_BURST", "200")

	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.RateLimitPerMinute != 1000 || cfg.RateLimitBurst != 200 {
		t.Errorf("rate limit = %d per minute, burst %d; want 1000, 200", cfg.RateLimitPerMinute, cfg.RateLimitBurst)
	}
}

func TestLoad_RejectsInvalidRateLimits(t *testing.T) {
	valid := map[string]string{"RATE_LIMIT_PER_MINUTE": "10", "RATE_LIMIT_BURST": "5"}
	for _, name := range []string{"RATE_LIMIT_PER_MINUTE", "RATE_LIMIT_BURST"} {
		for _, value := range []string{"ten", "0", "-1"} {
			t.Run(name+"="+value, func(t *testing.T) {
				setRequired(t)
				for k, v := range valid {
					t.Setenv(k, v)
				}
				t.Setenv(name, value)
				if _, err := config.Load(); err == nil {
					t.Errorf("Load accepted %s=%q", name, value)
				}
			})
		}
	}
}
