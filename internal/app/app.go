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

// --- Shutdown wrappers (also implement Healthcheckable where appropriate) ---

type dbCloser struct{ db *sql.DB }

func (d *dbCloser) Shutdown() error { return d.db.Close() }
func (d *dbCloser) HealthCheck() error {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	return d.db.PingContext(ctx)
}

type redisCloser struct{ client *redis.Client }

func (r *redisCloser) Shutdown() error { return r.client.Close() }
func (r *redisCloser) HealthCheck() error {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	return r.client.Ping(ctx).Err()
}

type ServerCloser struct{ srv *http.Server }

func (h *ServerCloser) Shutdown() error {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	return h.srv.Shutdown(ctx)
}

// Addr returns the server's listen address.
func (h *ServerCloser) Addr() string { return h.srv.Addr }

// ListenAndServe starts the HTTP server. It blocks until the server stops.
func (h *ServerCloser) ListenAndServe() error { return h.srv.ListenAndServe() }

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
		repo, err := do.Invoke[domain.UserRepository](i)
		if err != nil {
			return nil, fmt.Errorf("resolve UserRepository: %w", err)
		}
		appCache, err := do.Invoke[cache.Cache](i)
		if err != nil {
			return nil, fmt.Errorf("resolve Cache: %w", err)
		}
		logger, err := do.Invoke[*slog.Logger](i)
		if err != nil {
			return nil, fmt.Errorf("resolve Logger: %w", err)
		}
		return service.NewUserService(repo, appCache, logger), nil
	})

	do.Provide(i, func(i do.Injector) (*service.OrderService, error) {
		orderRepo, err := do.Invoke[domain.OrderRepository](i)
		if err != nil {
			return nil, fmt.Errorf("resolve OrderRepository: %w", err)
		}
		userRepo, err := do.Invoke[domain.UserRepository](i)
		if err != nil {
			return nil, fmt.Errorf("resolve UserRepository: %w", err)
		}
		logger, err := do.Invoke[*slog.Logger](i)
		if err != nil {
			return nil, fmt.Errorf("resolve Logger: %w", err)
		}
		return service.NewOrderService(orderRepo, userRepo, logger), nil
	})

	// Handlers
	do.Provide(i, func(i do.Injector) (*handler.UserHandler, error) {
		svc, err := do.Invoke[*service.UserService](i)
		if err != nil {
			return nil, fmt.Errorf("resolve UserService: %w", err)
		}
		logger, err := do.Invoke[*slog.Logger](i)
		if err != nil {
			return nil, fmt.Errorf("resolve Logger: %w", err)
		}
		return handler.NewUserHandler(svc, logger), nil
	})

	do.Provide(i, func(i do.Injector) (*handler.OrderHandler, error) {
		svc, err := do.Invoke[*service.OrderService](i)
		if err != nil {
			return nil, fmt.Errorf("resolve OrderService: %w", err)
		}
		logger, err := do.Invoke[*slog.Logger](i)
		if err != nil {
			return nil, fmt.Errorf("resolve Logger: %w", err)
		}
		return handler.NewOrderHandler(svc, logger), nil
	})

	// HTTP server (with shutdown wrapper)
	do.Provide(i, func(i do.Injector) (*ServerCloser, error) {
		cfg, err := do.Invoke[*config.Config](i)
		if err != nil {
			return nil, fmt.Errorf("resolve Config: %w", err)
		}
		userHandler, err := do.Invoke[*handler.UserHandler](i)
		if err != nil {
			return nil, fmt.Errorf("resolve UserHandler: %w", err)
		}
		orderHandler, err := do.Invoke[*handler.OrderHandler](i)
		if err != nil {
			return nil, fmt.Errorf("resolve OrderHandler: %w", err)
		}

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
		return &ServerCloser{srv: srv}, nil
	})
}

func registerDevInfra(i do.Injector) {
	do.Provide(i, func(i do.Injector) (*memory.UserRepo, error) {
		logger, err := do.Invoke[*slog.Logger](i)
		if err != nil {
			return nil, fmt.Errorf("resolve Logger: %w", err)
		}
		logger.Info("using in-memory user repo")
		return memory.NewUserRepo(), nil
	})
	if err := do.As[*memory.UserRepo, domain.UserRepository](i); err != nil {
		panic(fmt.Sprintf("alias UserRepository: %v", err))
	}

	do.Provide(i, func(i do.Injector) (*memory.OrderRepo, error) {
		return memory.NewOrderRepo(), nil
	})
	if err := do.As[*memory.OrderRepo, domain.OrderRepository](i); err != nil {
		panic(fmt.Sprintf("alias OrderRepository: %v", err))
	}

	do.Provide(i, func(i do.Injector) (*cache.MemoryCache, error) {
		return cache.NewMemoryCache(), nil
	})
	if err := do.As[*cache.MemoryCache, cache.Cache](i); err != nil {
		panic(fmt.Sprintf("alias Cache: %v", err))
	}
}

func registerProdInfra(i do.Injector) {
	// DB (with health check)
	do.Provide(i, func(i do.Injector) (*dbCloser, error) {
		cfg, err := do.Invoke[*config.Config](i)
		if err != nil {
			return nil, fmt.Errorf("resolve Config: %w", err)
		}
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

	// Redis (with ping verification and health check)
	do.Provide(i, func(i do.Injector) (*redisCloser, error) {
		cfg, err := do.Invoke[*config.Config](i)
		if err != nil {
			return nil, fmt.Errorf("resolve Config: %w", err)
		}
		client := redis.NewClient(&redis.Options{
			Addr:     cfg.RedisAddr,
			Password: cfg.RedisPassword,
		})
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := client.Ping(ctx).Err(); err != nil {
			client.Close()
			return nil, fmt.Errorf("connect to redis: %w", err)
		}
		return &redisCloser{client: client}, nil
	})

	// Repos (invoke closer directly — no separate *sql.DB provider needed)
	do.Provide(i, func(i do.Injector) (*postgres.UserRepo, error) {
		closer, err := do.Invoke[*dbCloser](i)
		if err != nil {
			return nil, fmt.Errorf("resolve dbCloser: %w", err)
		}
		return postgres.NewUserRepo(closer.db), nil
	})
	if err := do.As[*postgres.UserRepo, domain.UserRepository](i); err != nil {
		panic(fmt.Sprintf("alias UserRepository: %v", err))
	}

	do.Provide(i, func(i do.Injector) (*postgres.OrderRepo, error) {
		closer, err := do.Invoke[*dbCloser](i)
		if err != nil {
			return nil, fmt.Errorf("resolve dbCloser: %w", err)
		}
		return postgres.NewOrderRepo(closer.db), nil
	})
	if err := do.As[*postgres.OrderRepo, domain.OrderRepository](i); err != nil {
		panic(fmt.Sprintf("alias OrderRepository: %v", err))
	}

	// Cache (invoke closer directly — no separate *redis.Client provider needed)
	do.Provide(i, func(i do.Injector) (*cache.RedisCache, error) {
		closer, err := do.Invoke[*redisCloser](i)
		if err != nil {
			return nil, fmt.Errorf("resolve redisCloser: %w", err)
		}
		return cache.NewRedisCache(closer.client), nil
	})
	if err := do.As[*cache.RedisCache, cache.Cache](i); err != nil {
		panic(fmt.Sprintf("alias Cache: %v", err))
	}
}
