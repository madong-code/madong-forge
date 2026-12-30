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
	"syscall"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	svcops "madong/apps/admin/services/ops"
	coreplugin "madong/core/plugin"
)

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

// Serve starts the HTTP server with WrapHandler so plugins can hijack
// connections for protocols like WebSocket, while keeping laravel.Run for all
// CLI commands.
func Serve(args []string) error {
	app, err := laravel.New(Options())
	if err != nil {
		return err
	}
	defer app.Close()

	if err := config.ReadEnv(config.Root()).Export(); err != nil {
		return err
	}

	flags := flag.NewFlagSet("serve", flag.ContinueOnError)
	host := flags.String("host", "", "Listen on this address")
	port := flags.Int("port", 0, "Listen on this port")
	if err := flags.Parse(args); err != nil {
		return err
	}

	serverCfg := app.Config().Server
	listenHost := serverCfg.Host
	if *host != "" {
		listenHost = *host
	}
	listenPort := serverCfg.Port
	if *port != 0 {
		listenPort = *port
	}
	addr := net.JoinHostPort(listenHost, fmt.Sprintf("%d", listenPort))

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
