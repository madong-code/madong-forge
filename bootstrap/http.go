package bootstrap

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	svcops "madong/apps/admin/services/ops"
	coreplugin "madong/core/plugin"
)

const (
	// defaultListenHost and defaultListenPort match the project convention
	// (APP_URL http://127.0.0.1:8500, template/admin proxy, nginx examples).
	defaultListenHost = "127.0.0.1"
	// containerListenHost is used when running inside a container: loopback
	// addresses are only reachable from inside the container, so port
	// mappings and the host reverse proxy can't connect unless the process
	// binds every interface.
	containerListenHost = "0.0.0.0"
	defaultListenPort   = 8500
)

// inContainer reports whether the process runs inside a Docker/Podman/K8s
// container, detected by the standard marker files or the CONTAINER/
// KUBERNETES_SERVICE_HOST environment variables.
func inContainer() bool {
	if v, ok := os.LookupEnv("CONTAINER"); ok && strings.TrimSpace(v) != "" {
		return true
	}
	if os.Getenv("KUBERNETES_SERVICE_HOST") != "" {
		return true
	}
	for _, marker := range []string{"/.dockerenv", "/run/.containerenv"} {
		if _, err := os.Stat(marker); err == nil {
			return true
		}
	}
	return false
}

// WrapHandler mounts compile-time raw plugin handlers (such as WebSocket
// upgrades) ahead of the Laravel application, which otherwise owns the whole
// http.Handler and cannot expose http.ResponseWriter to web.Handler.
func WrapHandler(app http.Handler) http.Handler {
	return coreplugin.CORSMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if raw := coreplugin.RawHandlersFor(r.URL.Path); raw != nil {
			raw.ServeHTTP(w, r)
			return
		}
		app.ServeHTTP(w, r)
	}))
}

// listenAddress resolves the bind address for serve. Precedence: --host/--port
// flags, SERVER_HOST/SERVER_PORT from the environment or .env, then the project
// convention 8500 (127.0.0.1 on a host, 0.0.0.0 inside a container; the
// framework's own default is :8000, which leaves APP_URL, the admin SPA proxy
// and nginx examples pointing at the wrong port).
func listenAddress(host string, port int, env *config.Env) string {
	listenHost := defaultListenHost
	if inContainer() {
		listenHost = containerListenHost
	}
	listenPort := defaultListenPort
	if env != nil {
		if v, ok := env.Lookup("SERVER_HOST"); ok {
			listenHost = v
		}
		if v, ok := env.Lookup("SERVER_PORT"); ok {
			if p, err := strconv.Atoi(v); err == nil && p > 0 && p <= 65535 {
				listenPort = p
			}
		}
	}
	if host != "" {
		listenHost = host
	}
	if port != 0 {
		listenPort = port
	}
	// An explicit .env copied from a bare-metal guide sets SERVER_HOST=127.0.0.1,
	// which leaves a container's port mapping and the host reverse proxy
	// unreachable. Inside a container, ignore loopback values unless the
	// caller explicitly passed --host (flags win).
	if host == "" && inContainer() && isLoopbackHost(listenHost) {
		listenHost = containerListenHost
	}
	return net.JoinHostPort(listenHost, fmt.Sprintf("%d", listenPort))
}

func isLoopbackHost(host string) bool {
	h := strings.ToLower(strings.Trim(strings.TrimSpace(host), "[]"))
	return h == "localhost" || h == "::1" || h == "127.0.0.1" || strings.HasPrefix(h, "127.")
}

// Serve starts the HTTP server with WrapHandler so plugins can hijack
// connections for protocols like WebSocket, while keeping laravel.Run for all
// CLI commands.
func Serve(args []string) error {
	// Export .env before Options(): config.Load() runs inside Options and reads
	// MADONG_*/PLAYGROUND_ENABLE from the process environment.
	env := config.ReadEnv(config.Root())
	if err := env.Export(); err != nil {
		return err
	}

	app, err := laravel.New(Options())
	if err != nil {
		return err
	}
	defer app.Close()

	flags := flag.NewFlagSet("serve", flag.ContinueOnError)
	host := flags.String("host", "", "Listen on this address")
	port := flags.Int("port", 0, "Listen on this port")
	if err := flags.Parse(args); err != nil {
		return err
	}

	serverCfg := app.Config().Server
	addr := listenAddress(*host, *port, env)

	listener, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	server := &http.Server{
		Handler:           WrapHandler(app),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       2 * time.Minute,
		ErrorLog:          slog.NewLogLogger(slog.Default().Handler(), slog.LevelWarn),
	}

	errs := make(chan error, 1)
	go func() { errs <- server.Serve(listener) }()
	go svcops.StartCrontabScheduler(app.Context(ctx))
	slog.Info("Server running", "addr", listener.Addr().String())

	select {
	case err := <-errs:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-ctx.Done():
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), serverCfg.ShutdownTimeout)
	defer cancel()
	return server.Shutdown(shutdownCtx)
}
