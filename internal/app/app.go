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

	"orderservice/internal/cache"
	"orderservice/internal/config"
	"orderservice/internal/domain"
	"orderservice/internal/handler"
	"orderservice/internal/repo/memory"
	"orderservice/internal/repo/postgres"
	"orderservice/internal/service"
)

// Build wires all dependencies and returns a ready-to-run HTTP server and a
// cleanup function that must be called after the server shuts down.
func Build(cfg *config.Config, logger *slog.Logger, devMode bool) (*http.Server, func(), error) {
	userRepo, orderRepo, appCache, cleanup, err := buildInfra(cfg, logger, devMode)
	if err != nil {
		return nil, nil, err
	}

	userSvc := service.NewUserService(userRepo, appCache, logger)
	orderSvc := service.NewOrderService(orderRepo, userRepo, logger)

	userHandler := handler.NewUserHandler(userSvc, logger)
	orderHandler := handler.NewOrderHandler(orderSvc, logger)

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

	return srv, cleanup, nil
}

func buildInfra(cfg *config.Config, logger *slog.Logger, devMode bool) (
	domain.UserRepository,
	domain.OrderRepository,
	cache.Cache,
	func(),
	error,
) {
	if devMode {
		logger.Info("running in dev mode with in-memory store")
		return memory.NewUserRepo(),
			memory.NewOrderRepo(),
			cache.NewMemoryCache(),
			func() {},
			nil
	}

	db, err := sql.Open("postgres", cfg.DatabaseURL)
	if err != nil {
		return nil, nil, nil, nil, fmt.Errorf("open database: %w", err)
	}
	db.SetMaxOpenConns(cfg.DBMaxOpenConns)
	db.SetMaxIdleConns(cfg.DBMaxIdleConns)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := db.PingContext(ctx); err != nil {
		db.Close()
		return nil, nil, nil, nil, fmt.Errorf("connect to database: %w", err)
	}

	redisClient := redis.NewClient(&redis.Options{
		Addr:     cfg.RedisAddr,
		Password: cfg.RedisPassword,
	})

	cleanup := func() {
		db.Close()
		redisClient.Close()
	}

	return postgres.NewUserRepo(db),
		postgres.NewOrderRepo(db),
		cache.NewRedisCache(redisClient),
		cleanup,
		nil
}
