package telegram

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"math/big"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"github.com/shopspring/decimal"
)

const (
	LinkCodeTTL    = 10 * time.Minute
	PendingEditTTL = 10 * time.Minute
	RateCacheTTL   = 6 * time.Hour
)

var (
	ErrInvalidLinkCode = errors.New("invalid or expired link code")
	ErrNoPendingEdit   = errors.New("no pending edit")
)

type StateStore interface {
	GenerateAndSaveLinkCode(ctx context.Context, userID uuid.UUID) (string, error)
	ConsumeLinkCode(ctx context.Context, code string) (uuid.UUID, error)
	SavePendingEdit(ctx context.Context, chatID int64, txID uuid.UUID) error
	ConsumePendingEdit(ctx context.Context, chatID int64) (uuid.UUID, error)
	CacheLatestRate(ctx context.Context, fromCurrency, toCurrency, source string, rate decimal.Decimal) error
}

type RedisStateStore struct {
	client *redis.Client
}

func NewRedisStateStore(client *redis.Client) *RedisStateStore {
	return &RedisStateStore{client: client}
}

func (s *RedisStateStore) GenerateAndSaveLinkCode(ctx context.Context, userID uuid.UUID) (string, error) {
	code, err := generateSixDigitCode()
	if err != nil {
		return "", fmt.Errorf("generate link code: %w", err)
	}

	key := linkCodeKey(code)
	if err := s.client.Set(ctx, key, userID.String(), LinkCodeTTL).Err(); err != nil {
		return "", fmt.Errorf("save link code in redis: %w", err)
	}
	return code, nil
}

func (s *RedisStateStore) ConsumeLinkCode(ctx context.Context, code string) (uuid.UUID, error) {
	trimmed := strings.TrimSpace(code)
	if len(trimmed) != 6 {
		return uuid.Nil, ErrInvalidLinkCode
	}

	raw, err := s.client.GetDel(ctx, linkCodeKey(trimmed)).Result()
	if err != nil {
		if errors.Is(err, redis.Nil) {
			return uuid.Nil, ErrInvalidLinkCode
		}
		return uuid.Nil, fmt.Errorf("consume link code from redis: %w", err)
	}

	userID, err := uuid.Parse(raw)
	if err != nil {
		return uuid.Nil, ErrInvalidLinkCode
	}
	return userID, nil
}

func (s *RedisStateStore) SavePendingEdit(ctx context.Context, chatID int64, txID uuid.UUID) error {
	if err := s.client.Set(ctx, pendingEditKey(chatID), txID.String(), PendingEditTTL).Err(); err != nil {
		return fmt.Errorf("save pending edit in redis: %w", err)
	}
	return nil
}

func (s *RedisStateStore) ConsumePendingEdit(ctx context.Context, chatID int64) (uuid.UUID, error) {
	raw, err := s.client.GetDel(ctx, pendingEditKey(chatID)).Result()
	if err != nil {
		if errors.Is(err, redis.Nil) {
			return uuid.Nil, ErrNoPendingEdit
		}
		return uuid.Nil, fmt.Errorf("consume pending edit from redis: %w", err)
	}
	txID, err := uuid.Parse(raw)
	if err != nil {
		return uuid.Nil, ErrNoPendingEdit
	}
	return txID, nil
}

func (s *RedisStateStore) CacheLatestRate(ctx context.Context, fromCurrency, toCurrency, source string, rate decimal.Decimal) error {
	key := fmt.Sprintf("rates:latest:%s:%s:%s", strings.ToUpper(fromCurrency), strings.ToUpper(toCurrency), source)
	if err := s.client.Set(ctx, key, rate.StringFixed(6), RateCacheTTL).Err(); err != nil {
		return fmt.Errorf("cache latest rate in redis: %w", err)
	}
	return nil
}

func linkCodeKey(code string) string {
	return "telegram:link:" + code
}

func pendingEditKey(chatID int64) string {
	return fmt.Sprintf("telegram:edit:%d", chatID)
}

func generateSixDigitCode() (string, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(1000000))
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%06d", n.Int64()), nil
}
