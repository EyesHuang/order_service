package memory

import (
	"context"
	"fmt"
	"sync"

	"orderservice/internal/domain"
)

type OrderRepo struct {
	mu    sync.RWMutex
	store map[string]*domain.Order
}

func NewOrderRepo() *OrderRepo {
	return &OrderRepo{store: make(map[string]*domain.Order)}
}

func (r *OrderRepo) FindByID(ctx context.Context, id string) (*domain.Order, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	o, ok := r.store[id]
	if !ok {
		return nil, fmt.Errorf("order %s: %w", id, domain.ErrNotFound)
	}
	return o, nil
}

func (r *OrderRepo) FindByUserID(ctx context.Context, userID string) ([]*domain.Order, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	var result []*domain.Order
	for _, o := range r.store {
		if o.UserID == userID {
			result = append(result, o)
		}
	}
	return result, nil
}

func (r *OrderRepo) Save(ctx context.Context, order *domain.Order) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.store[order.ID] = order
	return nil
}
