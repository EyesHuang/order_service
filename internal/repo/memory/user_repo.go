package memory

import (
	"context"
	"fmt"
	"sync"

	"orderservice/internal/domain"
)

type UserRepo struct {
	mu    sync.RWMutex
	store map[string]*domain.User
}

func NewUserRepo() *UserRepo {
	return &UserRepo{store: make(map[string]*domain.User)}
}

func (r *UserRepo) FindByID(ctx context.Context, id string) (*domain.User, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	u, ok := r.store[id]
	if !ok {
		return nil, fmt.Errorf("user %s: %w", id, domain.ErrNotFound)
	}
	return u, nil
}

func (r *UserRepo) Save(ctx context.Context, user *domain.User) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.store[user.ID] = user
	return nil
}
