package service_test

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"testing"
	"time"

	"orderservice/internal/domain"
	"orderservice/internal/service"
)

type mockUserRepo struct {
	findByIDFunc func(ctx context.Context, id string) (*domain.User, error)
}

func (m *mockUserRepo) FindByID(ctx context.Context, id string) (*domain.User, error) {
	return m.findByIDFunc(ctx, id)
}

func (m *mockUserRepo) Save(ctx context.Context, user *domain.User) error {
	return nil
}

type mockCache struct{}

func (m *mockCache) Get(ctx context.Context, key string) ([]byte, error) {
	return nil, fmt.Errorf("cache miss")
}

func (m *mockCache) Set(ctx context.Context, key string, val []byte, ttl time.Duration) error {
	return nil
}

func (m *mockCache) Delete(ctx context.Context, key string) error {
	return nil
}

func TestUserService_GetUser(t *testing.T) {
	svc := service.NewUserService(
		&mockUserRepo{
			findByIDFunc: func(ctx context.Context, id string) (*domain.User, error) {
				return &domain.User{ID: id, Name: "Alice"}, nil
			},
		},
		&mockCache{},
		slog.New(slog.NewTextHandler(os.Stdout, nil)),
	)

	user, err := svc.GetUser(context.Background(), "123")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if user.Name != "Alice" {
		t.Errorf("expected Alice, got %s", user.Name)
	}
}
