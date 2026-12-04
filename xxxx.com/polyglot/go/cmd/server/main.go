// Command server is the Go re-implementation of Java's ticket detail V2 flow
// (GET /ticket/{ticketId}/detail-v2/{detailId}), default port 1123.
// Env overrides: PORT, DB_DSN, REDIS_ADDR.
package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"

	"ticketbench/internal/httpapi"
	"ticketbench/internal/infra"
	"ticketbench/internal/ticket"
)

const lang = "go"

func envOr(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func main() {
	if err := run(); err != nil {
		slog.Error("server failed", "err", err)
		os.Exit(1)
	}
}

func run() error {
	port := envOr("PORT", "1123")

	db, err := infra.OpenMySQL(envOr("DB_DSN", infra.DefaultDSN))
	if err != nil {
		return err
	}
	defer db.Close()

	rdb := infra.NewRedisClient(envOr("REDIS_ADDR", infra.DefaultRedisAddr))
	defer rdb.Close()
	if err := rdb.Ping(context.Background()).Err(); err != nil {
		return err
	}

	reg := prometheus.NewRegistry()
	reg.MustRegister(collectors.NewGoCollector(), collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}))
	metrics := httpapi.NewMetrics(reg)

	svc := ticket.NewService(infra.NewL1(), infra.NewRedisStore(rdb), infra.NewRedisLocker(rdb),
		infra.NewMySQLRepo(db), metrics, lang)

	srv := &http.Server{
		Addr:              ":" + port,
		Handler:           httpapi.NewRouter(svc, metrics, reg),
		ReadHeaderTimeout: 10 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	errCh := make(chan error, 1)
	go func() {
		slog.Info("listening", "port", port, "lang", lang)
		errCh <- srv.ListenAndServe()
	}()

	select {
	case err := <-errCh:
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
		return nil
	case <-ctx.Done():
	}
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return srv.Shutdown(shutdownCtx)
}
