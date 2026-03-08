package cache

import (
	"context"
	"time"
)

// Cache is the interface that cache implementations must satisfy.
type Cache interface {
	Get(ctx context.Context, key string) ([]byte, error)
	Set(ctx context.Context, key string, value []byte, ttl time.Duration) error
	Delete(ctx context.Context, key string) error
}
