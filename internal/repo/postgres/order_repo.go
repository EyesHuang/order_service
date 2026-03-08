package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"orderservice/internal/domain"
)

type OrderRepo struct {
	db *sql.DB
}

func NewOrderRepo(db *sql.DB) *OrderRepo {
	return &OrderRepo{db: db}
}

func (r *OrderRepo) FindByID(ctx context.Context, id string) (*domain.Order, error) {
	var order domain.Order
	err := r.db.QueryRowContext(ctx,
		"SELECT id, user_id, amount, status FROM orders WHERE id = $1", id,
	).Scan(&order.ID, &order.UserID, &order.Amount, &order.Status)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("order %s: %w", id, domain.ErrNotFound)
	}
	if err != nil {
		return nil, fmt.Errorf("order repo find by id: %w", err)
	}
	return &order, nil
}

func (r *OrderRepo) FindByUserID(ctx context.Context, userID string) ([]*domain.Order, error) {
	rows, err := r.db.QueryContext(ctx,
		"SELECT id, user_id, amount, status FROM orders WHERE user_id = $1", userID,
	)
	if err != nil {
		return nil, fmt.Errorf("order repo find by user id: %w", err)
	}
	defer rows.Close()

	var orders []*domain.Order
	for rows.Next() {
		var o domain.Order
		if err := rows.Scan(&o.ID, &o.UserID, &o.Amount, &o.Status); err != nil {
			return nil, fmt.Errorf("order repo scan: %w", err)
		}
		orders = append(orders, &o)
	}
	return orders, rows.Err()
}

func (r *OrderRepo) Save(ctx context.Context, order *domain.Order) error {
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO orders (id, user_id, amount, status) VALUES ($1, $2, $3, $4)
		 ON CONFLICT (id) DO UPDATE SET user_id=$2, amount=$3, status=$4`,
		order.ID, order.UserID, order.Amount, order.Status,
	)
	return err
}
