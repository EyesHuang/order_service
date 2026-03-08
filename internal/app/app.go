package app

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	_ "github.com/lib/pq"
	"github.com/redis/go-redis/v9"
	"github.com/samber/do/v2"

	"orderservice/internal/cache"
	"orderservice/internal/config"
	"orderservice/internal/domain"
	"orderservice/internal/handler"
	"orderservice/internal/repo/memory"
	"orderservice/internal/repo/postgres"
	"orderservice/internal/service"
)

// --- Shutdown wrappers ---

type dbCloser struct{ db *sql.DB }

func (d *dbCloser) Shutdown() error { return d.db.Close() }

type redisCloser struct{ client *redis.Client }

func (r *redisCloser) Shutdown() error { return r.client.Close() }

type httpServerCloser struct{ srv *http.Server }

func (h *httpServerCloser) Shutdown() error {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	return h.srv.Shutdown(ctx)
}

// RegisterProviders registers all application providers into the injector.
// *config.Config and *slog.Logger must already be registered via do.ProvideValue.
func RegisterProviders(i do.Injector, devMode bool) {
	if devMode {
		registerDevInfra(i)
	} else {
		registerProdInfra(i)
	}

	// Services
	do.Provide(i, func(i do.Injector) (*service.UserService, error) {
		repo := do.MustInvoke[domain.UserRepository](i)
		appCache := do.MustInvoke[cache.Cache](i)
		logger := do.MustInvoke[*slog.Logger](i)
		return service.NewUserService(repo, appCache, logger), nil
	})

	do.Provide(i, func(i do.Injector) (*service.OrderService, error) {
		orderRepo := do.MustInvoke[domain.OrderRepository](i)
		userRepo := do.MustInvoke[domain.UserRepository](i)
		logger := do.MustInvoke[*slog.Logger](i)
		return service.NewOrderService(orderRepo, userRepo, logger), nil
	})

	// Handlers
	do.Provide(i, func(i do.Injector) (*handler.UserHandler, error) {
		svc := do.MustInvoke[*service.UserService](i)
		logger := do.MustInvoke[*slog.Logger](i)
		return handler.NewUserHandler(svc, logger), nil
	})

	do.Provide(i, func(i do.Injector) (*handler.OrderHandler, error) {
		svc := do.MustInvoke[*service.OrderService](i)
		logger := do.MustInvoke[*slog.Logger](i)
		return handler.NewOrderHandler(svc, logger), nil
	})

	// HTTP server (with shutdown wrapper)
	do.Provide(i, func(i do.Injector) (*httpServerCloser, error) {
		cfg := do.MustInvoke[*config.Config](i)
		userHandler := do.MustInvoke[*handler.UserHandler](i)
		orderHandler := do.MustInvoke[*handler.OrderHandler](i)

		mux := http.NewServeMux()
		mux.HandleFunc("POST /users", userHandler.Create)
		mux.HandleFunc("GET /users/{id}", userHandler.GetByID)
		mux.HandleFunc("GET /users/{id}/orders", orderHandler.GetByUserID)
		mux.HandleFunc("POST /orders", orderHandler.Create)
		mux.HandleFunc("GET /orders/{id}", orderHandler.GetByID)

		srv := &http.Server{
			Addr:         cfg.HTTPAddr,
			Handler:      mux,
			ReadTimeout:  cfg.HTTPReadTimeout,
			WriteTimeout: cfg.HTTPWriteTimeout,
		}
		return &httpServerCloser{srv: srv}, nil
	})

	// *http.Server extracted from closer for main.go
	do.Provide(i, func(i do.Injector) (*http.Server, error) {
		closer := do.MustInvoke[*httpServerCloser](i)
		return closer.srv, nil
	})
}

func registerDevInfra(i do.Injector) {
	do.MustInvoke[*slog.Logger](i).Info("running in dev mode with in-memory store")

	do.Provide(i, func(i do.Injector) (*memory.UserRepo, error) {
		return memory.NewUserRepo(), nil
	})
	do.As[*memory.UserRepo, domain.UserRepository](i)

	do.Provide(i, func(i do.Injector) (*memory.OrderRepo, error) {
		return memory.NewOrderRepo(), nil
	})
	do.As[*memory.OrderRepo, domain.OrderRepository](i)

	do.Provide(i, func(i do.Injector) (*cache.MemoryCache, error) {
		return cache.NewMemoryCache(), nil
	})
	do.As[*cache.MemoryCache, cache.Cache](i)
}

func registerProdInfra(i do.Injector) {
	// DB
	do.Provide(i, func(i do.Injector) (*dbCloser, error) {
		cfg := do.MustInvoke[*config.Config](i)
		db, err := sql.Open("postgres", cfg.DatabaseURL)
		if err != nil {
			return nil, fmt.Errorf("open database: %w", err)
		}
		db.SetMaxOpenConns(cfg.DBMaxOpenConns)
		db.SetMaxIdleConns(cfg.DBMaxIdleConns)

		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := db.PingContext(ctx); err != nil {
			db.Close()
			return nil, fmt.Errorf("connect to database: %w", err)
		}
		return &dbCloser{db: db}, nil
	})

	do.Provide(i, func(i do.Injector) (*sql.DB, error) {
		closer := do.MustInvoke[*dbCloser](i)
		return closer.db, nil
	})

	// Redis
	do.Provide(i, func(i do.Injector) (*redisCloser, error) {
		cfg := do.MustInvoke[*config.Config](i)
		client := redis.NewClient(&redis.Options{
			Addr:     cfg.RedisAddr,
			Password: cfg.RedisPassword,
		})
		return &redisCloser{client: client}, nil
	})

	do.Provide(i, func(i do.Injector) (*redis.Client, error) {
		closer := do.MustInvoke[*redisCloser](i)
		return closer.client, nil
	})

	// Repos
	do.Provide(i, func(i do.Injector) (*postgres.UserRepo, error) {
		db := do.MustInvoke[*sql.DB](i)
		return postgres.NewUserRepo(db), nil
	})
	do.As[*postgres.UserRepo, domain.UserRepository](i)

	do.Provide(i, func(i do.Injector) (*postgres.OrderRepo, error) {
		db := do.MustInvoke[*sql.DB](i)
		return postgres.NewOrderRepo(db), nil
	})
	do.As[*postgres.OrderRepo, domain.OrderRepository](i)

	// Cache
	do.Provide(i, func(i do.Injector) (*cache.RedisCache, error) {
		client := do.MustInvoke[*redis.Client](i)
		return cache.NewRedisCache(client), nil
	})
	do.As[*cache.RedisCache, cache.Cache](i)
}
