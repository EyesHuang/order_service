package service

import (
	"context"
	"encoding/json"
	"log/slog"
	"time"

	"orderservice/internal/cache"
	"orderservice/internal/domain"
)

type UserService struct {
	repo   domain.UserRepository
	cache  cache.Cache
	logger *slog.Logger
}

func NewUserService(
	repo domain.UserRepository,
	cache cache.Cache,
	logger *slog.Logger,
) *UserService {
	return &UserService{
		repo:   repo,
		cache:  cache,
		logger: logger,
	}
}

func (s *UserService) GetUser(ctx context.Context, id string) (*domain.User, error) {
	if data, err := s.cache.Get(ctx, "user:"+id); err == nil {
		var user domain.User
		if json.Unmarshal(data, &user) == nil {
			return &user, nil
		}
	}

	user, err := s.repo.FindByID(ctx, id)
	if err != nil {
		s.logger.ErrorContext(ctx, "failed to find user", "id", id, "error", err)
		return nil, err
	}

	// Write-through cache (fire and forget)
	if data, err := json.Marshal(user); err == nil {
		_ = s.cache.Set(ctx, "user:"+id, data, 5*time.Minute)
	}

	return user, nil
}

func (s *UserService) CreateUser(ctx context.Context, user *domain.User) error {
	if err := s.repo.Save(ctx, user); err != nil {
		s.logger.ErrorContext(ctx, "failed to save user", "id", user.ID, "error", err)
		return err
	}

	// Invalidate cache on write
	_ = s.cache.Delete(ctx, "user:"+user.ID)
	return nil
}
