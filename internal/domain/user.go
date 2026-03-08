package domain

import (
	"context"
	"errors"
)

// ErrNotFound is returned by repositories when a requested resource does not exist.
var ErrNotFound = errors.New("not found")

type User struct {
	ID    string
	Name  string
	Email string
}

type UserRepository interface {
	FindByID(ctx context.Context, id string) (*User, error)
	Save(ctx context.Context, user *User) error
}
