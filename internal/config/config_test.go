package config

import (
	"log/slog"
	"os"
	"strings"
	"testing"
	"time"
)

// Each test starts with a complete, valid configuration.
// Setenv restores the original environment when the test finishes.
func setValidEnv(t *testing.T) {
	t.Helper()
	for key, value := range map[string]string{
		"SERVER_ADDR":                ":8080",
		"SERVER_READ_HEADER_TIMEOUT": "5s",
		"SERVER_READ_TIMEOUT":        "10s",
		"SERVER_WRITE_TIMEOUT":       "10s",
		"SERVER_IDLE_TIMEOUT":        "60s",
		"SERVER_SHUTDOWN_TIMEOUT":    "5s",
		"LOG_LEVEL":                  "DEBUG",
	} {
		t.Setenv(key, value)
	}
}

func TestLoadConfig_Valid(t *testing.T) {
	setValidEnv(t)
	got, err := LoadConfig()
	if err != nil {
		t.Fatalf("LoadConfig() error = %v", err)
	}
	want := Config{
		Server: ServerConfig{
			Addr: ":8080", ReadHeaderTimeout: 5 * time.Second,
			ReadTimeout: 10 * time.Second, WriteTimeout: 10 * time.Second,
			IdleTimeout: 60 * time.Second, ShutdownTimeout: 5 * time.Second,
		},
		Log: LogConfig{Level: slog.LevelDebug},
	}
	if got != want {
		t.Errorf("LoadConfig() = %+v; want %+v", got, want)
	}
}

func TestLoadConfig_RequiredEnv(t *testing.T) {
	keys := []string{"SERVER_ADDR", "SERVER_READ_HEADER_TIMEOUT", "SERVER_READ_TIMEOUT", "SERVER_WRITE_TIMEOUT", "SERVER_IDLE_TIMEOUT", "SERVER_SHUTDOWN_TIMEOUT", "LOG_LEVEL"}
	for _, key := range keys {
		t.Run(key, func(t *testing.T) {
			for _, missing := range []bool{true, false} {
				name := "empty"
				if missing {
					name = "missing"
				}
				t.Run(name, func(t *testing.T) {
					setValidEnv(t)
					t.Setenv(key, "")
					if missing {
						// Setenv above registers cleanup even though we now unset the key.
						if err := os.Unsetenv(key); err != nil {
							t.Fatal(err)
						}
					}
					_, err := LoadConfig()
					if err == nil || !strings.Contains(err.Error(), key) {
						t.Errorf("expected error identifying %s; got %v", key, err)
					}
				})
			}
		})
	}
}

func TestLoadConfig_Invalid(t *testing.T) {
	tests := []struct{ name, key, value string }{
		{"malformed duration", "SERVER_READ_TIMEOUT", "abc"},
		{"missing duration unit", "SERVER_READ_TIMEOUT", "10"},
		{"zero duration", "SERVER_READ_TIMEOUT", "0s"},
		{"negative duration", "SERVER_WRITE_TIMEOUT", "-5s"},
		{"missing port", "SERVER_ADDR", "localhost"},
		{"non-numeric port", "SERVER_ADDR", ":abc"},
		{"port out of range", "SERVER_ADDR", ":70000"},
		{"zero port", "SERVER_ADDR", ":0"},
		{"header timeout exceeds read timeout", "SERVER_READ_HEADER_TIMEOUT", "20s"},
		{"unsupported log level", "LOG_LEVEL", "TRACE"},
		{"relative log level", "LOG_LEVEL", "INFO+2"},
		{"lowercase log level", "LOG_LEVEL", "debug"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			setValidEnv(t)
			t.Setenv(tt.key, tt.value)
			_, err := LoadConfig()
			if err == nil {
				t.Fatalf("expected error for %s=%q", tt.key, tt.value)
			}
			if strings.Contains(err.Error(), "%!w(") {
				t.Errorf("malformed error: %v", err)
			}
		})
	}
}

func TestLoadConfig_LogLevels(t *testing.T) {
	tests := []struct {
		value string
		want  slog.Level
	}{
		{"DEBUG", slog.LevelDebug},
		{"INFO", slog.LevelInfo},
		{"WARN", slog.LevelWarn},
		{"ERROR", slog.LevelError},
	}
	for _, tt := range tests {
		t.Run(tt.value, func(t *testing.T) {
			setValidEnv(t)
			t.Setenv("LOG_LEVEL", tt.value)
			got, err := LoadConfig()
			if err != nil {
				t.Fatal(err)
			}
			if got.Log.Level != tt.want {
				t.Errorf("level = %v; want %v", got.Log.Level, tt.want)
			}
		})
	}
}
