package config

import (
	"fmt"
	"os"
	"time"
)

type Config struct {
	Server ServerConfig
	Log    LogConfig
}

func LoadConfig() (Config, error) {
	serverCfg, err := loadServerConfig()
	if err != nil {
		return Config{}, fmt.Errorf("load server config: %w", err)
	}

	logCfg, err := loadLogConfig()
	if err != nil {
		return Config{}, fmt.Errorf("load log config: %w", err)
	}

	return Config{
		Server: serverCfg,
		Log:    logCfg,
	}, nil
}

func getEnv(key string) (string, error) {
	value, exists := os.LookupEnv(key)
	if !exists || value == "" {
		return "", fmt.Errorf("required environment variable %q is missing or empty", key)
	}

	return value, nil
}

func getDurationEnv(key string) (time.Duration, error) {
	value, err := getEnv(key)
	if err != nil {
		return 0, err
	}

	duration, err := time.ParseDuration(value)
	if err != nil {
		return 0, fmt.Errorf("invalid duration for %q: %w", key, err)
	}

	if duration <= 0 {
		return 0, fmt.Errorf("%q must be a positive duration", key)
	}

	return duration, nil
}
