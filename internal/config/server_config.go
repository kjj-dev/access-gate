package config

import (
	"fmt"
	"net"
	"strconv"
	"time"
)

type ServerConfig struct {
	Addr              string
	ReadHeaderTimeout time.Duration
	ReadTimeout       time.Duration
	WriteTimeout      time.Duration
	IdleTimeout       time.Duration
	ShutdownTimeout   time.Duration
}

func loadServerConfig() (ServerConfig, error) {
	addr, err := getEnv("SERVER_ADDR")
	if err != nil {
		return ServerConfig{}, err
	}

	if err := validAddressFormat(addr); err != nil {
		return ServerConfig{}, err
	}

	readHeaderTimeout, err := getDurationEnv("SERVER_READ_HEADER_TIMEOUT")
	if err != nil {
		return ServerConfig{}, err
	}

	readTimeout, err := getDurationEnv("SERVER_READ_TIMEOUT")
	if err != nil {
		return ServerConfig{}, err
	}

	if readHeaderTimeout > readTimeout {
		return ServerConfig{}, fmt.Errorf("SERVER_READ_HEADER_TIMEOUT must not exceed SERVER_READ_TIMEOUT")
	}

	writeTimeout, err := getDurationEnv("SERVER_WRITE_TIMEOUT")
	if err != nil {
		return ServerConfig{}, err
	}

	idleTimeout, err := getDurationEnv("SERVER_IDLE_TIMEOUT")
	if err != nil {
		return ServerConfig{}, err
	}

	shutdownTimeout, err := getDurationEnv("SERVER_SHUTDOWN_TIMEOUT")
	if err != nil {
		return ServerConfig{}, err
	}

	return ServerConfig{
		Addr:              addr,
		ReadHeaderTimeout: readHeaderTimeout,
		ReadTimeout:       readTimeout,
		WriteTimeout:      writeTimeout,
		IdleTimeout:       idleTimeout,
		ShutdownTimeout:   shutdownTimeout,
	}, nil
}

func validAddressFormat(addr string) error {
	_, port, err := net.SplitHostPort(addr)
	if err != nil {
		return fmt.Errorf("invalid SERVER_ADDR: %w", err)
	}

	portNum, err := strconv.Atoi(port)
	if err != nil || portNum < 1 || portNum > 65535 {
		return fmt.Errorf(
			"SERVER_ADDR must contain a port between 1 and 65535",
		)
	}

	return nil
}
