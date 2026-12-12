// Command norviq-mcp is the remote MCP server that lets external AI clients
// operate on a user's norviq account over Streamable HTTP.
package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"runtime"
	"syscall"
	"time"

	"github.com/FinancePlanner/norviq-mcp/internal/auth"
	"github.com/FinancePlanner/norviq-mcp/internal/server"
)

// How long to let in-flight MCP calls finish after SIGTERM.
//
// Must stay comfortably under the pod's terminationGracePeriodSeconds — the
// chart does not set one, so it is Kubernetes' default of 30s. Overshooting
// only converts a clean drain back into the SIGKILL this exists to avoid.
const shutdownTimeout = 20 * time.Second

func main() {
	cfg, err := loadSettings()
	if err != nil {
		log.Fatal(err)
	}

	handler := server.New(server.Config{
		BackendURL:       cfg.backendURL,
		BackendPublicURL: cfg.backendPublicURL,
		PublicURL:        cfg.publicURL,
		Introspector:     auth.NewIntrospector(cfg.backendURL, cfg.introspectionSecret),
	})

	srv := &http.Server{Addr: cfg.addr, Handler: handler}
	metricsSrv := &http.Server{Addr: cfg.metricsAddr, Handler: server.MetricsHandler()}

	// Kubernetes sends SIGTERM and waits before SIGKILL. With no handler the Go
	// runtime exits 143 immediately, which surfaces as an `Error` pod on every
	// single deploy and drops whatever tool call was mid-flight — an agent sees
	// a truncated response rather than a result. Draining turns both into a
	// clean exit 0.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	serveErr := make(chan error, 2)
	go func() {
		// gomaxprocs is what the runtime took from the container's CPU limit. The
		// two variables are logged because either can override it.
		procs := runtime.GOMAXPROCS(0) //nolint:forbidigo // 0 reads the value, it sets nothing
		log.Printf("norviq-mcp listening on %s (backend=%s gomaxprocs=%d GOMAXPROCS=%q GODEBUG=%q)",
			cfg.addr, cfg.backendURL, procs, os.Getenv("GOMAXPROCS"), os.Getenv("GODEBUG"))
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			serveErr <- err
		}
	}()
	go func() {
		log.Printf("norviq-mcp metrics listening on %s", cfg.metricsAddr)
		if err := metricsSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			serveErr <- err
		}
	}()

	select {
	case err := <-serveErr:
		log.Fatal(err)
	case <-ctx.Done():
		// Restore default signal handling, so a second SIGTERM from an
		// impatient operator kills the process instead of being swallowed.
		stop()
		log.Print("norviq-mcp received shutdown signal, draining")
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		// Streamable HTTP holds long-lived responses open, so a session still
		// streaming when the signal arrives will hit the deadline. Worth a line
		// in the log, but not worth a non-zero exit: the drain still ran.
		log.Printf("norviq-mcp shutdown did not complete cleanly: %v", err)
	}
	if err := metricsSrv.Shutdown(shutdownCtx); err != nil {
		log.Printf("norviq-mcp metrics shutdown did not complete cleanly: %v", err)
	}
	log.Print("norviq-mcp stopped")
}
