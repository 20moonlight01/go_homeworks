package config

import (
	"errors"
	"fmt"
	"math"
	"os"
	"strconv"
	"strings"
	"time"
)

type RetryConfig struct {
	MaxAttempts int32
	Initial     time.Duration
	Max         time.Duration
	Multiplier  float64
	Jitter      float64
}

func loadRetry() (RetryConfig, error) {
	var cfg RetryConfig
	var err error
	if cfg.MaxAttempts, err = getInt32("PUSH_RETRY_MAX_ATTEMPTS"); err != nil {
		return cfg, err
	}
	if cfg.Initial, err = getDuration("PUSH_BACKOFF_INITIAL"); err != nil {
		return cfg, err
	}
	if cfg.Max, err = getDuration("PUSH_BACKOFF_MAX"); err != nil {
		return cfg, err
	}
	if cfg.Initial > cfg.Max {
		return cfg, errors.New("PUSH_BACKOFF_INITIAL must not exceed PUSH_BACKOFF_MAX")
	}
	if cfg.Multiplier, err = getFloat64("PUSH_BACKOFF_MULTIPLIER"); err != nil {
		return cfg, err
	}
	if cfg.Multiplier <= 1 {
		return cfg, errors.New("PUSH_BACKOFF_MULTIPLIER must be greater than 1")
	}
	if cfg.Jitter, err = getFloat64("PUSH_BACKOFF_JITTER"); err != nil {
		return cfg, err
	}
	if cfg.Jitter <= 0 || cfg.Jitter > 1 {
		return cfg, errors.New("PUSH_BACKOFF_JITTER must be in (0, 1]")
	}
	return cfg, nil
}

func getFloat64(key string) (float64, error) {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return 0, fmt.Errorf("%s is required", key)
	}
	v, err := strconv.ParseFloat(raw, 64)
	if err != nil {
		return 0, fmt.Errorf("%s: parse number: %w", key, err)
	}
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, fmt.Errorf("%s: must be finite", key)
	}
	return v, nil
}
