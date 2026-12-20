package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"sync/atomic"
	"syscall"
	"time"
	_ "time/tzdata"

	"github.com/jackc/pgx/v5/pgxpool"

	"qiezi/internal/database"
	"qiezi/internal/sdk"
	"qiezi/internal/sites"
	"qiezi/internal/statistics"
	"qiezi/qiezi_front"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func env(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func run() error {
	listenAddr := env("LISTEN_ADDR", ":8080")
	if len(os.Args) == 2 && os.Args[1] == "healthcheck" {
		return healthcheck(listenAddr)
	}

	enabled := true
	if value, ok := os.LookupEnv("REGISTRATION_ENABLED"); ok {
		var err error
		enabled, err = strconv.ParseBool(value)
		if err != nil {
			return fmt.Errorf("REGISTRATION_ENABLED: %w", err)
		}
	}
	config, err := readPublicConfig(enabled)
	if err != nil {
		return err
	}
	zone, err := time.LoadLocation(env("STATISTICS_TIMEZONE", "Asia/Shanghai"))
	if err != nil {
		return fmt.Errorf("STATISTICS_TIMEZONE: %w", err)
	}
	interval, err := time.ParseDuration(env("FLUSH_INTERVAL", "30s"))
	if err != nil || interval <= 0 {
		return errors.New("FLUSH_INTERVAL must be a positive duration")
	}
	proxies, err := statistics.ParseProxies(os.Getenv("TRUSTED_PROXIES"))
	if err != nil {
		return fmt.Errorf("TRUSTED_PROXIES: %w", err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	db, err := pgxpool.New(ctx, env("DATABASE_URL", "postgres://postgres:postgres@localhost:5432/qiezi_dev?sslmode=disable"))
	if err != nil {
		return err
	}
	defer db.Close()

	listener, err := net.Listen("tcp", listenAddr)
	if err != nil {
		return err
	}
	var ready atomic.Bool
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintln(w, "ready")
	})
	server := &http.Server{
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !ready.Load() {
				http.Error(w, "recovering", http.StatusServiceUnavailable)
				return
			}
			mux.ServeHTTP(w, r)
		}),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
	}
	serveErr := make(chan error, 1)
	go func() { serveErr <- server.Serve(listener) }()
	defer server.Close()
	log.Printf("listening on %s", listener.Addr())

	if err := database.Migrate(ctx, db); err != nil {
		return fmt.Errorf("initialize database: %w", err)
	}
	store, err := statistics.Restore(ctx, db, zone, time.Now)
	if err != nil {
		return fmt.Errorf("restore statistics: %w", err)
	}
	mux.HandleFunc("GET /qiezi/api/config", config.serve)
	frontend.RegisterRoutes(mux)
	sdk.RegisterRoutes(mux)
	sites.RegisterRoutes(mux, db, enabled, store)
	store.RegisterRoutes(mux, proxies)
	ready.Store(true)

	flusherDone := make(chan struct{})
	go func() {
		defer close(flusherDone)
		periodicallyFlush(ctx, store, interval)
	}()
	select {
	case <-ctx.Done():
	case err = <-serveErr:
	}
	stop()
	// Close listeners, wait for active handlers, then retry until durable.
	err = errors.Join(err, server.Shutdown(context.Background()))
	<-flusherDone
	for {
		saveErr := flush(context.Background(), store)
		if saveErr == nil {
			return err
		}
		log.Printf("save on shutdown: %v; retrying", saveErr)
		time.Sleep(time.Second)
	}
}

func periodicallyFlush(ctx context.Context, store *statistics.Store, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := flush(ctx, store); err != nil && ctx.Err() == nil {
				log.Printf("save statistics: %v; retrying next interval", err)
			}
		}
	}
}

func flush(ctx context.Context, store *statistics.Store) error {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	return store.Flush(ctx)
}

// The scratch image uses the service binary itself as its HTTP probe.
func healthcheck(addr string) error {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return err
	}
	if host == "" || host == "0.0.0.0" {
		host = "127.0.0.1"
	} else if host == "::" {
		host = "::1"
	}
	client := http.Client{Timeout: 2 * time.Second, Transport: &http.Transport{}}
	resp, err := client.Get("http://" + net.JoinHostPort(host, port) + "/health")
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return errors.New(resp.Status)
	}
	return nil
}
