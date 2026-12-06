// Command app is the Brick Layout Manager application (Go proof of concept).
//
// One binary serves the static frontend and the JSON API under /api.
//
//	app              run migrations, then serve (the default)
//	app healthcheck  HEAD /api/health on the local server; exit 0 if healthy
//
// Configuration comes only from environment variables (tech/04):
//
//	DATABASE_URL  PostgreSQL connection URI (required for serving)
//	PORT          port to listen on (default 8080; set the same port in apply.build's app settings)
//	TEST_MODE     "on" shows the test-server banner and fills an empty database
//	              with demo data (default off)
//	FRONTEND_DIR  folder with the static frontend (default /app/frontend/public)
//	SESSION_ABSOLUTE_DAYS
//	              a session ends this many days after sign-in, however much it
//	              is used (whole days, 1–3650; default 60 = 2 months)
//	CLIENT_IP_HEADER
//	              the header the edge puts the client's address in, e.g.
//	              X-Forwarded-For (last entry used); empty = the connection's
//	              address. Rate limits count per client address.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/InfamousQ/brick_layout_manager/internal/auth"
	"github.com/InfamousQ/brick_layout_manager/internal/db"
	"github.com/InfamousQ/brick_layout_manager/internal/seed"
	"github.com/InfamousQ/brick_layout_manager/internal/web"
)

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))

	cmd := "serve"
	if len(os.Args) > 1 {
		cmd = os.Args[1]
	}

	var err error
	switch cmd {
	case "serve":
		err = serve(log)
	case "healthcheck":
		err = healthcheck()
	default:
		err = fmt.Errorf("unknown command %q (use: serve, healthcheck)", cmd)
	}
	if err != nil {
		log.Error("exiting", "command", cmd, "error", err)
		os.Exit(1)
	}
}

func port() string {
	if p := os.Getenv("PORT"); p != "" {
		return p
	}
	return "8080"
}

func serve(log *slog.Logger) error {
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		return errors.New("DATABASE_URL is not set")
	}
	sessionAbsolute, err := auth.SessionAbsoluteFromDays(os.Getenv("SESSION_ABSOLUTE_DAYS"))
	if err != nil {
		return err
	}
	clientIPHeader := strings.TrimSpace(os.Getenv("CLIENT_IP_HEADER"))
	if strings.ContainsAny(clientIPHeader, " :,") {
		return fmt.Errorf("CLIENT_IP_HEADER must be a header name such as X-Forwarded-For, got %q", clientIPHeader)
	}
	if clientIPHeader == "" {
		log.Warn("CLIENT_IP_HEADER is not set: rate limits count by the connection's address, which behind an edge is the edge's for every visitor")
	}
	frontendDir := os.Getenv("FRONTEND_DIR")
	if frontendDir == "" {
		frontendDir = "/app/frontend/public"
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	pool, err := db.Connect(ctx, dbURL, 30*time.Second, log)
	if err != nil {
		return err
	}
	defer pool.Close()

	// Migrations run at every start; if they fail the container doesn't start (tech/04).
	if err := db.Migrate(ctx, pool, log); err != nil {
		return fmt.Errorf("migrations: %w", err)
	}

	store := db.NewStore(pool)

	// Part of tech/01's clean-up, run at start-up: expired sessions are refused
	// anyway, this keeps the table small. (The once-a-day run isn't built yet.)
	if n, err := store.DeleteExpiredSessions(ctx); err != nil {
		log.Error("deleting expired sessions", "error", err)
	} else {
		log.Info("deleted expired sessions", "count", n)
	}
	if _, err := store.DeleteOldRateLimits(ctx, time.Now().Add(-25*time.Hour)); err != nil {
		log.Error("deleting old rate-limit counters", "error", err)
	}
	testMode := os.Getenv("TEST_MODE") == "on"
	if testMode {
		if err := seed.Run(ctx, store, log); err != nil {
			return fmt.Errorf("demo data: %w", err)
		}
	}

	handler := web.NewHandler(web.Config{
		FrontendDir: frontendDir,
		TestMode:    testMode,
		DB:          store,
		Store:       store,
		Log:         log,

		SessionAbsolute: sessionAbsolute,
		ClientIPHeader:  clientIPHeader,
	})

	srv := &http.Server{
		Addr:              ":" + port(),
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second, // apply.build cuts requests at 60 s
		IdleTimeout:       120 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		log.Info("listening", "addr", srv.Addr, "frontend", frontendDir, "session_absolute_days", int(sessionAbsolute.Hours()/24),
			"client_ip_header", clientIPHeader)
		errCh <- srv.ListenAndServe()
	}()

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
		log.Info("shutting down")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		return srv.Shutdown(shutdownCtx)
	}
}

// healthcheck does what apply.build's check does: a HEAD request that must
// get a 2xx answer within 3 seconds. Used by the Dockerfile's HEALTHCHECK,
// because the minimal runtime image has no curl or shell.
func healthcheck() error {
	client := &http.Client{Timeout: 3 * time.Second}
	req, err := http.NewRequest(http.MethodHead, "http://127.0.0.1:"+port()+"/api/health", nil)
	if err != nil {
		return err
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return fmt.Errorf("health check answered %d", resp.StatusCode)
	}
	return nil
}
