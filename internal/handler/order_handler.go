package handler

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"

	"orderservice/internal/domain"
)

type OrderService interface {
	GetOrder(ctx context.Context, id string) (*domain.Order, error)
	GetOrdersByUser(ctx context.Context, userID string) ([]*domain.Order, error)
	CreateOrder(ctx context.Context, order *domain.Order) error
}

type OrderHandler struct {
	svc    OrderService
	logger *slog.Logger
}

func NewOrderHandler(svc OrderService, logger *slog.Logger) *OrderHandler {
	return &OrderHandler{svc: svc, logger: logger}
}

type createOrderRequest struct {
	ID     string  `json:"id"`
	UserID string  `json:"user_id"`
	Amount float64 `json:"amount"`
	Status string  `json:"status"`
}

func (h *OrderHandler) Create(w http.ResponseWriter, r *http.Request) {
	var req createOrderRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}

	order := &domain.Order{
		ID:     req.ID,
		UserID: req.UserID,
		Amount: req.Amount,
		Status: req.Status,
	}
	if err := h.svc.CreateOrder(r.Context(), order); err != nil {
		h.logger.ErrorContext(r.Context(), "create order failed", "error", err)
		writeError(w, err)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	if err := json.NewEncoder(w).Encode(order); err != nil {
		h.logger.ErrorContext(r.Context(), "failed to encode response", "error", err)
	}
}

func (h *OrderHandler) GetByID(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	order, err := h.svc.GetOrder(r.Context(), id)
	if err != nil {
		h.logger.ErrorContext(r.Context(), "get order failed", "id", id, "error", err)
		writeError(w, err)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(order); err != nil {
		h.logger.ErrorContext(r.Context(), "failed to encode response", "error", err)
	}
}

func (h *OrderHandler) GetByUserID(w http.ResponseWriter, r *http.Request) {
	userID := r.PathValue("id")
	orders, err := h.svc.GetOrdersByUser(r.Context(), userID)
	if err != nil {
		h.logger.ErrorContext(r.Context(), "get orders by user failed", "userID", userID, "error", err)
		writeError(w, err)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(orders); err != nil {
		h.logger.ErrorContext(r.Context(), "failed to encode response", "error", err)
	}
}
