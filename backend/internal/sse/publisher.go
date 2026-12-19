package sse

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
)

const GlobalRatesChannel = "snow:events:rates"

type Event struct {
	Type      string    `json:"type"`
	Payload   any       `json:"payload,omitempty"`
	Timestamp time.Time `json:"timestamp"`
}

type Publisher interface {
	PublishUserEvent(ctx context.Context, userID uuid.UUID, eventType string, payload any) error
	PublishRateEvent(ctx context.Context, payload any) error
}

type RedisPublisher struct {
	client *redis.Client
}

func NewRedisPublisher(client *redis.Client) *RedisPublisher {
	return &RedisPublisher{client: client}
}

func UserChannel(userID uuid.UUID) string {
	return "snow:events:" + userID.String()
}

func (p *RedisPublisher) PublishUserEvent(ctx context.Context, userID uuid.UUID, eventType string, payload any) error {
	if p == nil || p.client == nil {
		return nil
	}
	return p.publish(ctx, UserChannel(userID), eventType, payload)
}

func (p *RedisPublisher) PublishRateEvent(ctx context.Context, payload any) error {
	if p == nil || p.client == nil {
		return nil
	}
	return p.publish(ctx, GlobalRatesChannel, "rate_updated", payload)
}

func (p *RedisPublisher) publish(ctx context.Context, channel, eventType string, payload any) error {
	evt := Event{
		Type:      eventType,
		Payload:   payload,
		Timestamp: time.Now().UTC(),
	}
	raw, err := json.Marshal(evt)
	if err != nil {
		return fmt.Errorf("marshal sse event: %w", err)
	}
	if err := p.client.Publish(ctx, channel, raw).Err(); err != nil {
		return fmt.Errorf("publish sse event to %s: %w", channel, err)
	}
	return nil
}
