package infra

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/Ripefog/EpiDebate/internal/domain"
)

// RedisStore persists debate sessions and temporal context.
type RedisStore struct {
	client *redis.Client
}

func NewRedisStore(addr, password string, db int) *RedisStore {
	return &RedisStore{
		client: redis.NewClient(&redis.Options{
			Addr:     addr,
			Password: password,
			DB:       db,
		}),
	}
}

// Ping checks Redis connectivity.
func (s *RedisStore) Ping(ctx context.Context) error {
	return s.client.Ping(ctx).Err()
}

// SaveSession stores a debate session.
func (s *RedisStore) SaveSession(ctx context.Context, session *domain.DebateSession) error {
	data, err := json.Marshal(session)
	if err != nil {
		return fmt.Errorf("marshal session: %w", err)
	}
	key := fmt.Sprintf("epidebate:session:%s", session.ID)
	return s.client.Set(ctx, key, data, 24*time.Hour).Err()
}

// GetSession retrieves a debate session.
func (s *RedisStore) GetSession(ctx context.Context, sessionID string) (*domain.DebateSession, error) {
	key := fmt.Sprintf("epidebate:session:%s", sessionID)
	data, err := s.client.Get(ctx, key).Bytes()
	if err != nil {
		return nil, fmt.Errorf("get session %s: %w", sessionID, err)
	}

	var session domain.DebateSession
	if err := json.Unmarshal(data, &session); err != nil {
		return nil, fmt.Errorf("unmarshal session: %w", err)
	}
	return &session, nil
}

// SaveBeliefState stores an agent's belief state at a given round.
func (s *RedisStore) SaveBeliefState(ctx context.Context, sessionID, agentID string, round int, beliefs []float64) error {
	data, err := json.Marshal(beliefs)
	if err != nil {
		return fmt.Errorf("marshal beliefs: %w", err)
	}
	key := fmt.Sprintf("epidebate:beliefs:%s:%s:%d", sessionID, agentID, round)
	return s.client.Set(ctx, key, data, 24*time.Hour).Err()
}

// GetBeliefState retrieves an agent's belief state at a given round.
func (s *RedisStore) GetBeliefState(ctx context.Context, sessionID, agentID string, round int) ([]float64, error) {
	key := fmt.Sprintf("epidebate:beliefs:%s:%s:%d", sessionID, agentID, round)
	data, err := s.client.Get(ctx, key).Bytes()
	if err != nil {
		return nil, err
	}

	var beliefs []float64
	if err := json.Unmarshal(data, &beliefs); err != nil {
		return nil, err
	}
	return beliefs, nil
}

// Close closes the Redis connection.
func (s *RedisStore) Close() error {
	return s.client.Close()
}
