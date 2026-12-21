package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	HTTPAddr        string
	GRPCAddr        string
	LogLevel        string
	ShutdownTimeout time.Duration

	HTTPReadTimeout       time.Duration
	HTTPReadHeaderTimeout time.Duration
	HTTPIdleTimeout       time.Duration
	HTTPWriteTimeout      time.Duration

	DatabaseURL       string
	DBMaxConns        int32
	DBMinConns        int32
	DBMaxConnLifetime time.Duration
	DBConnectTimeout  time.Duration
	DBQueryTimeout    time.Duration

	OTELServiceName string

	PositionCheckInterval time.Duration
	PositionStaleAfter    time.Duration
	PositionWorkers       int32
	PositionQueueSize     int32
	PushGRPCAddr          string
	PushRequestTimeout    time.Duration
	PushRateLimitRPS      int32
	PushRateLimitBurst    int32
	Retry                 RetryConfig

	CacheTTL        time.Duration
	CacheMaxEntries int32
	CacheShards     int32

	BrokerBrokers        []string
	BrokerRequestTimeout time.Duration
	TripEventsTopic      string
	TripCommandsTopic    string
	TripCommandsDLQTopic string
	ConsumerGroup        string
}

func Load() (*Config, error) {
	cfg := &Config{
		HTTPAddr:        os.Getenv("HTTP_ADDR"),
		GRPCAddr:        os.Getenv("GRPC_ADDR"),
		DatabaseURL:     os.Getenv("DATABASE_URL"),
		OTELServiceName: os.Getenv("OTEL_SERVICE_NAME"),
		PushGRPCAddr:    os.Getenv("PUSH_GRPC_ADDR"),
	}

	if cfg.HTTPAddr == "" {
		return nil, errors.New("HTTP_ADDR is required")
	}
	if cfg.GRPCAddr == "" {
		return nil, errors.New("GRPC_ADDR is required")
	}
	if cfg.DatabaseURL == "" {
		return nil, errors.New("DATABASE_URL is required")
	}
	if cfg.OTELServiceName == "" {
		return nil, errors.New("OTEL_SERVICE_NAME is required")
	}
	if cfg.PushGRPCAddr == "" {
		return nil, errors.New("PUSH_GRPC_ADDR is required")
	}
	if err := cfg.loadBroker(); err != nil {
		return nil, err
	}

	cfg.LogLevel = "info"
	if v := os.Getenv("LOG_LEVEL"); v != "" {
		cfg.LogLevel = strings.TrimSpace(v)
	}

	var err error

	if cfg.DBMaxConns, err = getInt32("DATABASE_MAX_CONNS"); err != nil {
		return nil, err
	}
	if cfg.DBMinConns, err = getInt32("DATABASE_MIN_CONNS"); err != nil {
		return nil, err
	}
	if cfg.DBMinConns > cfg.DBMaxConns {
		return nil, errors.New("DATABASE_MIN_CONNS must not be greater than DATABASE_MAX_CONNS")
	}

	if cfg.DBMaxConnLifetime, err = getDuration("DATABASE_MAX_CONN_LIFETIME"); err != nil {
		return nil, err
	}
	if cfg.DBConnectTimeout, err = getDuration("DATABASE_CONNECT_TIMEOUT"); err != nil {
		return nil, err
	}
	if cfg.DBQueryTimeout, err = getDuration("DATABASE_QUERY_TIMEOUT"); err != nil {
		return nil, err
	}
	if cfg.ShutdownTimeout, err = getDuration("SHUTDOWN_TIMEOUT"); err != nil {
		return nil, err
	}

	if cfg.HTTPReadTimeout, err = getDurationDefault("HTTP_READ_TIMEOUT", 10*time.Second); err != nil {
		return nil, err
	}
	if cfg.HTTPReadHeaderTimeout, err = getDurationDefault("HTTP_READ_HEADER_TIMEOUT", 5*time.Second); err != nil {
		return nil, err
	}
	if cfg.HTTPIdleTimeout, err = getDurationDefault("HTTP_IDLE_TIMEOUT", 60*time.Second); err != nil {
		return nil, err
	}
	if cfg.HTTPWriteTimeout, err = getDurationDefault("HTTP_WRITE_TIMEOUT", 15*time.Second); err != nil {
		return nil, err
	}

	if err := validateLogLevel(cfg.LogLevel); err != nil {
		return nil, err
	}

	if cfg.PositionCheckInterval, err = getDuration("POSITION_CHECK_INTERVAL"); err != nil {
		return nil, err
	}
	if cfg.PositionStaleAfter, err = getDuration("POSITION_STALE_AFTER"); err != nil {
		return nil, err
	}
	if cfg.PositionWorkers, err = getInt32("POSITION_WORKERS"); err != nil {
		return nil, err
	}
	if cfg.PositionQueueSize, err = getInt32("POSITION_QUEUE_SIZE"); err != nil {
		return nil, err
	}
	if cfg.PushRequestTimeout, err = getDuration("PUSH_REQUEST_TIMEOUT"); err != nil {
		return nil, err
	}
	if cfg.PushRateLimitRPS, err = getInt32("PUSH_RATE_LIMIT_RPS"); err != nil {
		return nil, err
	}
	if cfg.PushRateLimitBurst, err = getInt32("PUSH_RATE_LIMIT_BURST"); err != nil {
		return nil, err
	}
	if cfg.Retry, err = loadRetry(); err != nil {
		return nil, err
	}
	if err := cfg.loadCache(); err != nil {
		return nil, err
	}

	return cfg, nil
}

func (cfg *Config) loadCache() error {
	var err error
	if cfg.CacheTTL, err = getDuration("CACHE_TTL"); err != nil {
		return err
	}
	if cfg.CacheMaxEntries, err = getInt32("CACHE_MAX_ENTRIES"); err != nil {
		return err
	}
	if cfg.CacheShards, err = getInt32("CACHE_SHARDS"); err != nil {
		return err
	}
	if cfg.CacheShards > cfg.CacheMaxEntries {
		return errors.New("CACHE_SHARDS must not exceed CACHE_MAX_ENTRIES")
	}
	return nil
}

func (cfg *Config) loadBroker() error {
	cfg.TripEventsTopic = strings.TrimSpace(os.Getenv("TRIP_EVENTS_TOPIC"))
	cfg.TripCommandsTopic = strings.TrimSpace(os.Getenv("TRIP_COMMANDS_TOPIC"))
	cfg.TripCommandsDLQTopic = strings.TrimSpace(os.Getenv("TRIP_COMMANDS_DLQ_TOPIC"))
	cfg.ConsumerGroup = strings.TrimSpace(os.Getenv("CONSUMER_GROUP"))

	switch {
	case cfg.TripEventsTopic == "":
		return errors.New("TRIP_EVENTS_TOPIC is required")
	case cfg.TripCommandsTopic == "":
		return errors.New("TRIP_COMMANDS_TOPIC is required")
	case cfg.TripCommandsDLQTopic == "":
		return errors.New("TRIP_COMMANDS_DLQ_TOPIC is required")
	case cfg.TripCommandsDLQTopic == cfg.TripCommandsTopic:
		return errors.New("TRIP_COMMANDS_DLQ_TOPIC must differ from TRIP_COMMANDS_TOPIC")
	case cfg.ConsumerGroup == "":
		return errors.New("CONSUMER_GROUP is required")
	}
	for _, broker := range strings.Split(os.Getenv("BROKER_BROKERS"), ",") {
		broker = strings.TrimSpace(broker)
		if broker == "" {
			return errors.New("BROKER_BROKERS must contain a comma-separated list of broker addresses")
		}
		cfg.BrokerBrokers = append(cfg.BrokerBrokers, broker)
	}

	var err error
	cfg.BrokerRequestTimeout, err = getDurationDefault("BROKER_REQUEST_TIMEOUT", 2*time.Second)
	return err
}

func getDuration(key string) (time.Duration, error) {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return 0, fmt.Errorf("%s is required", key)
	}
	d, err := time.ParseDuration(v)
	if err != nil {
		return 0, fmt.Errorf("%s: parse duration: %w", key, err)
	}
	if d <= 0 {
		return 0, fmt.Errorf("%s: must be positive", key)
	}
	return d, nil
}

func getDurationDefault(key string, def time.Duration) (time.Duration, error) {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return def, nil
	}
	d, err := time.ParseDuration(v)
	if err != nil {
		return 0, fmt.Errorf("%s: parse duration: %w", key, err)
	}
	if d <= 0 {
		return 0, fmt.Errorf("%s: must be positive", key)
	}
	return d, nil
}

func getInt32(key string) (int32, error) {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return 0, fmt.Errorf("%s is required", key)
	}
	n, err := strconv.ParseInt(v, 10, 32)
	if err != nil {
		return 0, fmt.Errorf("%s: parse int: %w", key, err)
	}
	if n <= 0 {
		return 0, fmt.Errorf("%s: must be positive", key)
	}
	return int32(n), nil
}

func validateLogLevel(level string) error {
	switch strings.ToLower(strings.TrimSpace(level)) {
	case "debug", "info", "warn", "error":
		return nil
	default:
		return fmt.Errorf("LOG_LEVEL: unknown level %q", level)
	}
}
