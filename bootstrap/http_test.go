package bootstrap

import (
	"testing"

	"go.laravel.com/config"
)

func testEnv(t *testing.T) *config.Env {
	t.Helper()
	return config.ReadEnv(t.TempDir())
}

func TestListenAddressDefaultsToProjectPort(t *testing.T) {
	if got := listenAddress("", 0, testEnv(t)); got != "127.0.0.1:8500" {
		t.Fatalf("default listen address = %q, want 127.0.0.1:8500", got)
	}
}

func TestListenAddressHonorsEnvAndFlags(t *testing.T) {
	t.Setenv("SERVER_HOST", "0.0.0.0")
	t.Setenv("SERVER_PORT", "9001")
	env := config.ReadEnv(t.TempDir())
	if got := listenAddress("", 0, env); got != "0.0.0.0:9001" {
		t.Fatalf("env listen address = %q, want 0.0.0.0:9001", got)
	}
	if got := listenAddress("127.0.0.2", 9002, env); got != "127.0.0.2:9002" {
		t.Fatalf("flag listen address = %q, want 127.0.0.2:9002", got)
	}
}

func TestListenAddressIgnoresInvalidEnvPort(t *testing.T) {
	t.Setenv("SERVER_PORT", "not-a-port")
	env := config.ReadEnv(t.TempDir())
	if got := listenAddress("", 0, env); got != "127.0.0.1:8500" {
		t.Fatalf("invalid SERVER_PORT listen address = %q, want 127.0.0.1:8500", got)
	}
}

func TestListenAddressContainerBindsAllInterfaces(t *testing.T) {
	t.Setenv("CONTAINER", "1")
	env := config.ReadEnv(t.TempDir())
	if got := listenAddress("", 0, env); got != "0.0.0.0:8500" {
		t.Fatalf("container default = %q, want 0.0.0.0:8500", got)
	}

	// A loopback SERVER_HOST from a bare-metal .env must not make the
	// container unreachable from port mappings.
	t.Setenv("SERVER_HOST", "127.0.0.1")
	env = config.ReadEnv(t.TempDir())
	if got := listenAddress("", 0, env); got != "0.0.0.0:8500" {
		t.Fatalf("container loopback env = %q, want 0.0.0.0:8500", got)
	}

	// Explicit --host still wins.
	if got := listenAddress("127.0.0.1", 0, env); got != "127.0.0.1:8500" {
		t.Fatalf("container explicit host = %q, want 127.0.0.1:8500", got)
	}
}

func TestInContainerDetectsEnvironmentMarkers(t *testing.T) {
	t.Setenv("CONTAINER", "")
	t.Setenv("KUBERNETES_SERVICE_HOST", "10.0.0.1")
	if !inContainer() {
		t.Fatal("KUBERNETES_SERVICE_HOST must enable container mode")
	}
	t.Setenv("KUBERNETES_SERVICE_HOST", "")
	t.Setenv("CONTAINER", "1")
	if !inContainer() {
		t.Fatal("CONTAINER env must enable container mode")
	}
}
