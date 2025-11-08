package redis

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

// RedisCache - Redis client wrapper cho caching và distributed locking
// Cung cấp các chức năng: key-value storage, job state caching, session management
type RedisCache struct {
	client *redis.Client // Redis client instance với connection pooling
}

// NewRedisCache - Constructor để tạo Redis cache connection
// Input: redisURL - Redis connection string (redis://localhost:6379)
// Return: Configured RedisCache instance với tested connection
func NewRedisCache(redisURL string) (*RedisCache, error) {
	// Parse Redis URL để extract connection parameters
	opt, err := redis.ParseURL(redisURL)
	if err != nil {
		return nil, fmt.Errorf("failed to parse Redis URL: %w", err)
	}

	// Tạo Redis client với parsed options
	client := redis.NewClient(opt)

	// Test connection với timeout để verify Redis availability
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := client.Ping(ctx).Err(); err != nil {
		return nil, fmt.Errorf("failed to connect to Redis: %w", err)
	}

	return &RedisCache{client: client}, nil
}

// Set - Lưu key-value vào Redis với optional expiration
// Serialize object thành JSON trước khi store
// Input: key - Redis key, value - any serializable object, expiration - TTL duration
func (r *RedisCache) Set(ctx context.Context, key string, value interface{}, expiration time.Duration) error {
	// Serialize value thành JSON format
	jsonValue, err := json.Marshal(value)
	if err != nil {
		return fmt.Errorf("failed to marshal value: %w", err)
	}

	// Store vào Redis với expiration time
	return r.client.Set(ctx, key, jsonValue, expiration).Err()
}

// Get - Lấy value từ Redis và deserialize vào destination object
// Input: key - Redis key, dest - pointer to destination object
func (r *RedisCache) Get(ctx context.Context, key string, dest interface{}) error {
	// Lấy raw value từ Redis
	result, err := r.client.Get(ctx, key).Result()
	if err != nil {
		if err == redis.Nil {
			return fmt.Errorf("key not found") // Key không tồn tại
		}
		return fmt.Errorf("failed to get value: %w", err)
	}

	return json.Unmarshal([]byte(result), dest)
}

func (r *RedisCache) Delete(ctx context.Context, key string) error {
	return r.client.Del(ctx, key).Err()
}

func (r *RedisCache) Exists(ctx context.Context, key string) (bool, error) {
	result, err := r.client.Exists(ctx, key).Result()
	if err != nil {
		return false, err
	}
	return result > 0, nil
}

func (r *RedisCache) SetNX(ctx context.Context, key string, value interface{}, expiration time.Duration) (bool, error) {
	jsonValue, err := json.Marshal(value)
	if err != nil {
		return false, fmt.Errorf("failed to marshal value: %w", err)
	}

	return r.client.SetNX(ctx, key, jsonValue, expiration).Result()
}

func (r *RedisCache) Increment(ctx context.Context, key string) (int64, error) {
	return r.client.Incr(ctx, key).Result()
}

func (r *RedisCache) Expire(ctx context.Context, key string, expiration time.Duration) error {
	return r.client.Expire(ctx, key, expiration).Err()
}

func (r *RedisCache) Close() error {
	return r.client.Close()
}

// Job-specific cache methods
func (r *RedisCache) SetJobLock(ctx context.Context, jobID string, lockTimeout time.Duration) (bool, error) {
	lockKey := fmt.Sprintf("job_lock:%s", jobID)
	return r.SetNX(ctx, lockKey, "locked", lockTimeout)
}

func (r *RedisCache) ReleaseJobLock(ctx context.Context, jobID string) error {
	lockKey := fmt.Sprintf("job_lock:%s", jobID)
	return r.Delete(ctx, lockKey)
}

func (r *RedisCache) IsJobLocked(ctx context.Context, jobID string) (bool, error) {
	lockKey := fmt.Sprintf("job_lock:%s", jobID)
	return r.Exists(ctx, lockKey)
}

// Cache keys for user sessions
func (r *RedisCache) SetUserSession(ctx context.Context, userID string, sessionData interface{}, expiration time.Duration) error {
	sessionKey := fmt.Sprintf("user_session:%s", userID)
	return r.Set(ctx, sessionKey, sessionData, expiration)
}

func (r *RedisCache) GetUserSession(ctx context.Context, userID string, dest interface{}) error {
	sessionKey := fmt.Sprintf("user_session:%s", userID)
	return r.Get(ctx, sessionKey, dest)
}

func (r *RedisCache) DeleteUserSession(ctx context.Context, userID string) error {
	sessionKey := fmt.Sprintf("user_session:%s", userID)
	return r.Delete(ctx, sessionKey)
}
