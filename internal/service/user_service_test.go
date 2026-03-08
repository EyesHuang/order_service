package service_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"testing"
	"time"

	"orderservice/internal/domain"
	"orderservice/internal/service"
)

// --- mocks ---

type mockUserRepo struct {
	findByIDFunc func(ctx context.Context, id string) (*domain.User, error)
	saveFunc     func(ctx context.Context, user *domain.User) error
}

func (m *mockUserRepo) FindByID(ctx context.Context, id string) (*domain.User, error) {
	return m.findByIDFunc(ctx, id)
}

func (m *mockUserRepo) Save(ctx context.Context, user *domain.User) error {
	if m.saveFunc != nil {
		return m.saveFunc(ctx, user)
	}
	return nil
}

type mockCache struct {
	getFunc    func(key string) ([]byte, error)
	setFunc    func(key string, val []byte, ttl time.Duration) error
	deleteFunc func(key string) error
}

func (m *mockCache) Get(_ context.Context, key string) ([]byte, error) {
	if m.getFunc != nil {
		return m.getFunc(key)
	}
	return nil, fmt.Errorf("cache miss")
}

func (m *mockCache) Set(_ context.Context, key string, val []byte, ttl time.Duration) error {
	if m.setFunc != nil {
		return m.setFunc(key, val, ttl)
	}
	return nil
}

func (m *mockCache) Delete(_ context.Context, key string) error {
	if m.deleteFunc != nil {
		return m.deleteFunc(key)
	}
	return nil
}

func discardLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

// --- tests ---

func TestUserService_GetUser_HappyPath(t *testing.T) {
	svc := service.NewUserService(
		&mockUserRepo{
			findByIDFunc: func(_ context.Context, id string) (*domain.User, error) {
				return &domain.User{ID: id, Name: "Alice"}, nil
			},
		},
		&mockCache{},
		discardLogger(),
	)

	user, err := svc.GetUser(context.Background(), "123")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if user.Name != "Alice" {
		t.Errorf("expected Alice, got %s", user.Name)
	}
}

func TestUserService_GetUser_CacheHit_SkipsRepo(t *testing.T) {
	// Cache returns a valid user; repo must not be called.
	svc := service.NewUserService(
		&mockUserRepo{
			findByIDFunc: func(_ context.Context, _ string) (*domain.User, error) {
				panic("repo should not be called on cache hit")
			},
		},
		&mockCache{
			getFunc: func(key string) ([]byte, error) {
				return []byte(`{"ID":"1","Name":"Bob","Email":""}`), nil
			},
		},
		discardLogger(),
	)

	user, err := svc.GetUser(context.Background(), "1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if user.Name != "Bob" {
		t.Errorf("expected Bob, got %s", user.Name)
	}
}

func TestUserService_GetUser_NotFound(t *testing.T) {
	svc := service.NewUserService(
		&mockUserRepo{
			findByIDFunc: func(_ context.Context, id string) (*domain.User, error) {
				return nil, fmt.Errorf("user %s: %w", id, domain.ErrNotFound)
			},
		},
		&mockCache{},
		discardLogger(),
	)

	_, err := svc.GetUser(context.Background(), "missing")
	if !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("expected ErrNotFound, got %v", err)
	}
}

func TestUserService_CreateUser_RepoError(t *testing.T) {
	repoErr := errors.New("db error")
	svc := service.NewUserService(
		&mockUserRepo{
			findByIDFunc: func(_ context.Context, _ string) (*domain.User, error) { return nil, nil },
			saveFunc: func(_ context.Context, _ *domain.User) error {
				return repoErr
			},
		},
		&mockCache{},
		discardLogger(),
	)

	err := svc.CreateUser(context.Background(), &domain.User{ID: "1", Name: "Alice"})
	if !errors.Is(err, repoErr) {
		t.Errorf("expected repo error, got %v", err)
	}
}
