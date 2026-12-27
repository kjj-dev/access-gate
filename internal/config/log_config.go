package config

import (
	"fmt"
	"log/slog"
)

type LogConfig struct {
	Level slog.Level
}

func loadLogConfig() (LogConfig, error) {
	value, err := getEnv("LOG_LEVEL")
	if err != nil {
		return LogConfig{}, err
	}

	var level slog.Level

	switch value {
	case "DEBUG":
		level = slog.LevelDebug
	case "INFO":
		level = slog.LevelInfo
	case "WARN":
		level = slog.LevelWarn
	case "ERROR":
		level = slog.LevelError
	default:
		return LogConfig{}, fmt.Errorf("invalid log level %q", value)
	}

	return LogConfig{
		Level: level,
	}, nil
}
