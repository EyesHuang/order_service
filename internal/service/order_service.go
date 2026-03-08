package service

import (
	"context"
	"fmt"
	"log/slog"

	"orderservice/internal/domain"
)

type OrderService struct {
	orderRepo domain.OrderRepository
	userRepo  domain.UserRepository
	logger    *slog.Logger
}

func NewOrderService(
	orderRepo domain.OrderRepository,
	userRepo domain.UserRepository,
	logger *slog.Logger,
) *OrderService {
	return &OrderService{
		orderRepo: orderRepo,
		userRepo:  userRepo,
		logger:    logger,
	}
}

func (s *OrderService) GetOrder(ctx context.Context, id string) (*domain.Order, error) {
	order, err := s.orderRepo.FindByID(ctx, id)
	if err != nil {
		s.logger.ErrorContext(ctx, "failed to find order", "id", id, "error", err)
		return nil, err
	}
	return order, nil
}

func (s *OrderService) GetOrdersByUser(ctx context.Context, userID string) ([]*domain.Order, error) {
	orders, err := s.orderRepo.FindByUserID(ctx, userID)
	if err != nil {
		s.logger.ErrorContext(ctx, "failed to find orders by user", "userID", userID, "error", err)
		return nil, err
	}
	return orders, nil
}

func (s *OrderService) CreateOrder(ctx context.Context, order *domain.Order) error {
	// Verify user exists before creating an order
	if _, err := s.userRepo.FindByID(ctx, order.UserID); err != nil {
		return fmt.Errorf("user %s not found: %w", order.UserID, err)
	}

	if err := s.orderRepo.Save(ctx, order); err != nil {
		s.logger.ErrorContext(ctx, "failed to save order", "id", order.ID, "error", err)
		return err
	}
	return nil
}
