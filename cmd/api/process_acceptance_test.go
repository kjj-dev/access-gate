//go:build unix

package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

func processEnv(values map[string]string) []string {
	env := []string{}
	for _, entry := range os.Environ() {
		key, _, _ := strings.Cut(entry, "=")
		if _, ok := acceptanceEnv("")[key]; !ok {
			env = append(env, entry)
		}
	}
	for k, v := range values {
		env = append(env, k+"="+v)
	}
	return env
}
func TestProcessAcceptance(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "accessgate")
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	if out, err := exec.CommandContext(ctx, "go", "build", "-o", bin, ".").CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, out)
	}
	for _, sig := range []syscall.Signal{syscall.SIGINT, syscall.SIGTERM} {
		t.Run(sig.String(), func(t *testing.T) {
			addr := freeAddress(t)
			cmd := exec.Command(bin)
			cmd.Env = processEnv(acceptanceEnv(addr))
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			done := make(chan error, 1)
			exited := make(chan struct{})
			go func() { defer close(exited); done <- cmd.Wait() }()
			t.Cleanup(func() {
				_ = cmd.Process.Kill()
				select {
				case <-exited:
				case <-time.After(5 * time.Second):
					t.Error("child did not exit")
				}
			})
			awaitHealth(t, addr, exited)
			if err := cmd.Process.Signal(sig); err != nil {
				t.Fatal(err)
			}
			if err := awaitRun(t, done); err != nil {
				t.Fatalf("expected exit 0: %v", err)
			}
		})
	}
	for _, tc := range []struct {
		name, key, value, want string
		missing                bool
	}{{"missing", "SERVER_ADDR", "", "SERVER_ADDR", true}, {"invalid", "SERVER_READ_TIMEOUT", "bad", "SERVER_READ_TIMEOUT", false}, {"log level", "LOG_LEVEL", "TRACE", "invalid log level", false}} {
		t.Run(tc.name, func(t *testing.T) {
			env := acceptanceEnv("127.0.0.1:8080")
			if tc.missing {
				delete(env, tc.key)
			} else {
				env[tc.key] = tc.value
			}
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, bin)
			cmd.Env = processEnv(env)
			out, err := cmd.CombinedOutput()
			exit, ok := err.(*exec.ExitError)
			if !ok || exit.ExitCode() != 1 || !strings.Contains(string(out), tc.want) {
				t.Fatalf("expected exit 1 and %q; got %v: %s", tc.want, err, out)
			}
		})
	}
}
