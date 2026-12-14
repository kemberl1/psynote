// Command gateway is the entrypoint for the AI MED API-Gateway service.
//
// Role of this service (see docs/02_system_architecture.md §4):
//   - API-Gateway: "front door" for all frontend requests.
//   - Anonymization gate: strips PII before anything is stored / sent to the LLM.
//   - Export service: builds Word documents.
//   - Orchestration: coordinates RAG (Python) and the OpenAI-compatible LLM with fallback.
//
// Этап 10: wiring admin deps (AdminRepository, AdminRAG) for document upload.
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

	"github.com/aimed/gateway/internal/anonymizer"
	"github.com/aimed/gateway/internal/auth"
	"github.com/aimed/gateway/internal/config"
	"github.com/aimed/gateway/internal/handlers"
	"github.com/aimed/gateway/internal/ragclient"
	"github.com/aimed/gateway/internal/store"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	slog.SetDefault(logger)

	cfg := config.Load()

	// PII-гейт (docs/04). Словари — встроенные (go:embed) или из ANONYMIZER_DICT_DIR.
	anon, err := anonymizer.New(anonymizer.Options{
		DictionaryDir: cfg.AnonymizerDictDir,
		FailClosed:    cfg.AnonymizerFailClosed,
	})
	if err != nil {
		slog.Error("anonymizer init failed", "error", err)
		os.Exit(1)
	}

	// RAG client (оркестрация генерации, docs/02 §3). URL из ENV RAG_URL.
	rag := ragclient.New(ragclient.Options{
		BaseURL:         cfg.RAGBaseURL,
		GenerateTimeout: cfg.RAGGenerateTimeout,
		HealthTimeout:   cfg.RAGHealthTimeout,
	})

	// PostgreSQL persistence (ОБЕЗЛИЧЕННАЯ история, docs/05).
	// Retry on startup to survive VPS/Docker reboot races where gateway starts
	// a few seconds before PostgreSQL finishes recovery (SQLSTATE 57P03 / ECONNREFUSED).
	var repo store.Repository
	var pgRepo *store.PgxRepository
	if cfg.PostgresDSN != "" {
		pr, derr := connectWithRetry(context.Background(), 15, 2*time.Second, func(ctx context.Context) (*store.PgxRepository, error) {
			attemptCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
			defer cancel()
			return store.NewPgxRepository(attemptCtx, cfg.PostgresDSN)
		})
		if derr != nil {
			// Log the error type only (no DSN/password). Auth routes stay registered as 503.
			slog.Error("postgres connect failed; auth/history/generate disabled",
				"error_type", "store", "error", derr.Error())
		} else {
			pgRepo = pr
			repo = pr
			defer pr.Close()
			slog.Info("postgres connected")
		}
	} else {
		slog.Warn("POSTGRES_DSN/PASSWORD empty; auth/history/generate disabled")
	}

	// Auth (Этап 9, docs/09): сервис JWT/refresh.
	var tokens *auth.TokenService
	if cfg.JWTSecret != "" {
		ts, terr := auth.NewTokenService(cfg.JWTSecret, cfg.AccessTokenTTL, cfg.RefreshTokenTTL)
		if terr != nil {
			slog.Error("auth disabled: token service init failed", "error_type", "auth")
		} else {
			tokens = ts
		}
	} else {
		slog.Warn("JWT_SECRET empty; auth disabled (auth routes return 503)")
	}
	slog.Info("auth subsystem",
		"jwt_ready", tokens != nil,
		"postgres_ready", repo != nil,
		"login_enabled", tokens != nil && repo != nil)

	// Admin deps (Этап 10): reuse PgxRepository for admin_document table,
	// reuse the same RAG HTTP client (satisfies AdminIngestClient via IngestFile).
	var adminRepo store.AdminRepository
	var adminRAG ragclient.AdminIngestClient
	if pgRepo != nil {
		adminRepo = pgRepo
	}
	adminRAG = rag

	var supportRepo store.SupportRepository
	var feedbackRepo store.FeedbackRepository
	var newsRepo store.NewsRepository
	if pgRepo != nil {
		supportRepo = pgRepo
		feedbackRepo = pgRepo
		newsRepo = pgRepo
	}

	mux := handlers.NewRouter(cfg, handlers.Deps{
		Anonymizer:   anon,
		RAG:          rag,
		AdminRAG:     adminRAG,
		Repo:         repo,
		AdminRepo:    adminRepo,
		SupportRepo:  supportRepo,
		FeedbackRepo: feedbackRepo,
		NewsRepo:     newsRepo,
		Tokens:       tokens,
	})

	writeTimeout := cfg.RAGGenerateTimeout + 30*time.Second
	if writeTimeout < 90*time.Second {
		writeTimeout = 90 * time.Second
	}

	srv := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           mux,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      writeTimeout,
		IdleTimeout:       120 * time.Second,
	}

	// Graceful shutdown on SIGINT/SIGTERM.
	go func() {
		slog.Info("gateway starting",
			"addr", cfg.HTTPAddr,
			"api_prefix", config.APIPrefix,
			"generate_timeout", cfg.RAGGenerateTimeout.String(),
			"write_timeout", writeTimeout.String(),
		)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			slog.Error("http server failed", "error", err)
			os.Exit(1)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop

	slog.Info("gateway shutting down")
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(ctx); err != nil {
		slog.Error("graceful shutdown failed", "error", err)
	}
}

// connectWithRetry calls fn up to attempts times, waiting delay between failed
// attempts. Used on startup so gateway survives PostgreSQL recovery after VPS
// or Docker daemon reboots.
func connectWithRetry[T any](
	ctx context.Context,
	attempts int,
	delay time.Duration,
	fn func(context.Context) (T, error),
) (T, error) {
	var zero T
	if attempts < 1 {
		attempts = 1
	}
	var lastErr error
	for i := 1; i <= attempts; i++ {
		val, err := fn(ctx)
		if err == nil {
			return val, nil
		}
		lastErr = err
		if i == attempts {
			break
		}
		slog.Warn("postgres connect attempt failed; retrying",
			"attempt", i, "max_attempts", attempts, "retry_in", delay.String())
		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return zero, ctx.Err()
		case <-timer.C:
		}
	}
	return zero, lastErr
}
