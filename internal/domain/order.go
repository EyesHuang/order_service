package domain

import "context"

type Order struct {
	ID     string
	UserID string
	Amount float64
	Status string
}

type OrderRepository interface {
	FindByID(ctx context.Context, id string) (*Order, error)
	FindByUserID(ctx context.Context, userID string) ([]*Order, error)
	Save(ctx context.Context, order *Order) error
}
