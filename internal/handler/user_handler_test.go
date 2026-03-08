package handler_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"orderservice/internal/domain"
	"orderservice/internal/handler"
)

type mockUserService struct {
	getUserFunc    func(ctx context.Context, id string) (*domain.User, error)
	createUserFunc func(ctx context.Context, user *domain.User) error
}

func (m *mockUserService) GetUser(ctx context.Context, id string) (*domain.User, error) {
	return m.getUserFunc(ctx, id)
}

func (m *mockUserService) CreateUser(ctx context.Context, user *domain.User) error {
	return m.createUserFunc(ctx, user)
}

func newTestUserHandler(svc handler.UserService) *handler.UserHandler {
	return handler.NewUserHandler(svc, discardLogger())
}

func TestUserHandler_GetByID_NotFound(t *testing.T) {
	h := newTestUserHandler(&mockUserService{
		getUserFunc: func(_ context.Context, _ string) (*domain.User, error) {
			return nil, fmt.Errorf("user abc: %w", domain.ErrNotFound)
		},
	})

	r := httptest.NewRequest(http.MethodGet, "/users/abc", nil)
	w := httptest.NewRecorder()
	h.GetByID(w, r)

	if w.Code != http.StatusNotFound {
		t.Errorf("expected 404, got %d", w.Code)
	}
}

func TestUserHandler_GetByID_InternalError(t *testing.T) {
	h := newTestUserHandler(&mockUserService{
		getUserFunc: func(_ context.Context, _ string) (*domain.User, error) {
			return nil, fmt.Errorf("db timeout")
		},
	})

	r := httptest.NewRequest(http.MethodGet, "/users/abc", nil)
	w := httptest.NewRecorder()
	h.GetByID(w, r)

	if w.Code != http.StatusInternalServerError {
		t.Errorf("expected 500, got %d", w.Code)
	}
}

func TestUserHandler_GetByID_OK(t *testing.T) {
	h := newTestUserHandler(&mockUserService{
		getUserFunc: func(_ context.Context, id string) (*domain.User, error) {
			return &domain.User{ID: id, Name: "Alice"}, nil
		},
	})

	r := httptest.NewRequest(http.MethodGet, "/users/123", nil)
	w := httptest.NewRecorder()
	h.GetByID(w, r)

	if w.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", w.Code)
	}
}

func TestUserHandler_Create_BadJSON(t *testing.T) {
	h := newTestUserHandler(&mockUserService{
		createUserFunc: func(_ context.Context, _ *domain.User) error { return nil },
	})

	r := httptest.NewRequest(http.MethodPost, "/users", strings.NewReader("{bad json"))
	w := httptest.NewRecorder()
	h.Create(w, r)

	if w.Code != http.StatusBadRequest {
		t.Errorf("expected 400, got %d", w.Code)
	}
}

func TestUserHandler_Create_OK(t *testing.T) {
	h := newTestUserHandler(&mockUserService{
		createUserFunc: func(_ context.Context, _ *domain.User) error { return nil },
	})

	body := `{"id":"1","name":"Alice","email":"alice@example.com"}`
	r := httptest.NewRequest(http.MethodPost, "/users", strings.NewReader(body))
	w := httptest.NewRecorder()
	h.Create(w, r)

	if w.Code != http.StatusCreated {
		t.Errorf("expected 201, got %d", w.Code)
	}
}
