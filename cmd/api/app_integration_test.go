package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"testing"
	"time"

	"accessgate/internal/config"
)

func acceptanceEnv(addr string) map[string]string {
	return map[string]string{"SERVER_ADDR": addr, "SERVER_READ_HEADER_TIMEOUT": "2s", "SERVER_READ_TIMEOUT": "5s", "SERVER_WRITE_TIMEOUT": "10s", "SERVER_IDLE_TIMEOUT": "30s", "SERVER_SHUTDOWN_TIMEOUT": "3s", "LOG_LEVEL": "INFO"}
}

func reserveAddress(t *testing.T) net.Listener {
	t.Helper()
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = l.Close() })
	return l
}

func freeAddress(t *testing.T) string {
	t.Helper()
	l := reserveAddress(t)
	addr := l.Addr().String()
	if err := l.Close(); err != nil {
		t.Fatal(err)
	}

	return addr
}

func testApp(t *testing.T, addr string) *App {
	t.Helper()

	for k, v := range acceptanceEnv(addr) {
		t.Setenv(k, v)
	}

	cfg, err := config.LoadConfig()
	if err != nil {
		t.Fatal(err)
	}

	a, err := newApp(cfg)
	if err != nil {
		t.Fatal(err)
	}

	if a.server.Addr != cfg.Server.Addr || a.server.ReadHeaderTimeout != cfg.Server.ReadHeaderTimeout || a.server.ReadTimeout != cfg.Server.ReadTimeout || a.server.WriteTimeout != cfg.Server.WriteTimeout || a.server.IdleTimeout != cfg.Server.IdleTimeout || a.shutdownTimeout != cfg.Server.ShutdownTimeout {
		t.Fatal("configuration not propagated to application")
	}

	return a
}

func startTestApp(t *testing.T, a *App) (context.CancelFunc, <-chan error) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	exited := make(chan struct{})
	go func() { defer close(exited); done <- a.Run(ctx) }()
	t.Cleanup(func() {
		cancel()
		_ = a.server.Close()
		select {
		case <-exited:
		case <-time.After(5 * time.Second):
			t.Error("application did not exit")
		}
	})
	return cancel, done
}

func awaitHealth(t *testing.T, addr string, exited <-chan struct{}) {
	t.Helper()
	client := &http.Client{Timeout: 200 * time.Millisecond}
	defer client.CloseIdleConnections()
	deadline := time.NewTimer(10 * time.Second)
	defer deadline.Stop()
	tick := time.NewTicker(20 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-exited:
			t.Fatal("process exited before readiness")
		case <-deadline.C:
			t.Fatal("health readiness timed out")
		case <-tick.C:
			resp, err := client.Get("http://" + addr + "/health")
			if err == nil {
				resp.Body.Close()
				if resp.StatusCode == 200 {
					return
				}
			}
		}
	}
}

func awaitRun(t *testing.T, done <-chan error) error {
	t.Helper()
	select {
	case err := <-done:
		return err
	case <-time.After(6 * time.Second):
		t.Fatal("Run did not return")
		return nil
	}
}

func TestIntegrationHTTP(t *testing.T) {
	a := testApp(t, freeAddress(t))
	cancel, done := startTestApp(t, a)
	awaitHealth(t, a.server.Addr, nil)
	client := &http.Client{Timeout: 2 * time.Second}
	defer client.CloseIdleConnections()
	for _, tc := range []struct {
		method, path string
		status       int
	}{{"GET", "/health", 200}, {"GET", "/unknown", 404}, {"POST", "/health", 405}} {
		t.Run(tc.method+tc.path, func(t *testing.T) {
			req, err := http.NewRequest(tc.method, "http://"+a.server.Addr+tc.path, nil)
			if err != nil {
				t.Fatal(err)
			}
			resp, err := client.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			defer resp.Body.Close()
			if resp.StatusCode != tc.status {
				t.Fatalf("status=%d want %d", resp.StatusCode, tc.status)
			}
			if tc.status == 200 {
				var body map[string]string
				if resp.Header.Get("Content-Type") != "application/json" {
					t.Fatal("wrong content type")
				}
				if err := json.NewDecoder(resp.Body).Decode(&body); err != nil || body["status"] != "ok" {
					t.Fatalf("health body=%v err=%v", body, err)
				}
			}
		})
	}
	cancel()
	if err := awaitRun(t, done); err != nil {
		t.Fatal(err)
	}
}

func TestIntegrationOccupiedPort(t *testing.T) {
	l := reserveAddress(t)
	a := testApp(t, l.Addr().String())
	_, done := startTestApp(t, a)
	var op *net.OpError
	if err := awaitRun(t, done); !errors.As(err, &op) || op.Op != "listen" {
		t.Fatalf("expected listen error, got %v", err)
	}
}

func TestIntegrationShutdown(t *testing.T) {
	for _, force := range []bool{false, true} {
		name := "drain"
		if force {
			name = "deadline"
		}
		t.Run(name, func(t *testing.T) {
			a := testApp(t, freeAddress(t))
			if force {
				a.shutdownTimeout = 200 * time.Millisecond
			}
			entered := make(chan struct{})
			release := make(chan struct{}, 1)
			handlerDone := make(chan struct{})
			shutdownStarted := make(chan struct{})
			original := a.server.Handler
			a.server.RegisterOnShutdown(func() { close(shutdownStarted) })
			a.server.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/test-block" {
					original.ServeHTTP(w, r)
					return
				}
				close(entered)
				defer close(handlerDone)
				select {
				case <-release:
					w.WriteHeader(200)
					_, _ = w.Write([]byte("finished"))
				case <-r.Context().Done():
				}
			})
			defer close(release)
			cancel, done := startTestApp(t, a)
			awaitHealth(t, a.server.Addr, nil)
			client := &http.Client{Timeout: 5 * time.Second}
			defer client.CloseIdleConnections()
			type result struct {
				status int
				err    error
			}
			response := make(chan result, 1)
			go func() {
				resp, err := client.Get("http://" + a.server.Addr + "/test-block")
				if err != nil {
					response <- result{err: err}
					return
				}
				defer resp.Body.Close()
				b, err := io.ReadAll(resp.Body)
				if err == nil && string(b) != "finished" {
					err = errors.New("unexpected response body")
				}
				response <- result{resp.StatusCode, err}
			}()
			select {
			case <-entered:
			case <-time.After(3 * time.Second):
				t.Fatal("handler not entered")
			}
			cancel()
			select {
			case <-shutdownStarted:
			case <-time.After(3 * time.Second):
				t.Fatal("shutdown not started")
			}
			if !force {
				select {
				case err := <-done:
					t.Fatalf("Run returned before request released: %v", err)
				default:
				}
				release <- struct{}{}
			}
			err := awaitRun(t, done)
			if force {
				if !errors.Is(err, context.DeadlineExceeded) {
					t.Fatalf("expected deadline error: %v", err)
				}
			} else if err != nil {
				t.Fatal(err)
			}
			select {
			case got := <-response:
				if force && got.err == nil {
					t.Fatal("expected connection failure")
				}
				if !force && (got.err != nil || got.status != 200) {
					t.Fatalf("request failed: %+v", got)
				}
			case <-time.After(6 * time.Second):
				t.Fatal("client did not return")
			}
			select {
			case <-handlerDone:
			case <-time.After(2 * time.Second):
				t.Fatal("handler did not exit")
			}
		})
	}
}
