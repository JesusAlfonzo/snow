package workers

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"snow/backend/db/sqlc"
	"snow/backend/internal/services"
)

type stubDueProcessor struct {
	calls    int
	lastAsOf time.Time
	results  []services.DueSubscriptionResult
}

func (s *stubDueProcessor) ProcessDueSubscriptionsDetailed(_ context.Context, asOf time.Time) ([]services.DueSubscriptionResult, error) {
	s.calls++
	s.lastAsOf = asOf
	return s.results, nil
}

type stubNotifier struct {
	notifiedChats []int64
}

func (n *stubNotifier) NotifyPendingSubscription(_ context.Context, chatID int64, _ string, _ sqlc.Transaction) error {
	n.notifiedChats = append(n.notifiedChats, chatID)
	return nil
}

func TestSubscriptionsWorker_HandleProcessDueSubscriptions(t *testing.T) {
	proc := &stubDueProcessor{
		results: []services.DueSubscriptionResult{
			{
				Subscription:   sqlc.Subscription{ID: uuid.New(), Name: "Netflix"},
				Transaction:    sqlc.Transaction{ID: uuid.New()},
				TelegramChatID: pgtype.Int8{Int64: 111222, Valid: true},
			},
			{
				Subscription:   sqlc.Subscription{ID: uuid.New(), Name: "Spotify"},
				Transaction:    sqlc.Transaction{ID: uuid.New()},
				TelegramChatID: pgtype.Int8{Valid: false}, // unlinked user
			},
		},
	}
	notifier := &stubNotifier{}
	fixedNow := time.Date(2026, 12, 18, 8, 0, 0, 0, time.UTC)

	w := NewSubscriptionsWorker(proc, notifier, nil)
	w.nowFn = func() time.Time { return fixedNow }

	task := NewProcessDueSubscriptionsTask()
	if err := w.HandleProcessDueSubscriptions(context.Background(), task); err != nil {
		t.Fatalf("unexpected error handling task: %v", err)
	}

	if proc.calls != 1 {
		t.Fatalf("expected 1 processor call, got %d", proc.calls)
	}
	if !proc.lastAsOf.Equal(fixedNow) {
		t.Fatalf("expected asOf %v, got %v", fixedNow, proc.lastAsOf)
	}
	if len(notifier.notifiedChats) != 1 || notifier.notifiedChats[0] != 111222 {
		t.Fatalf("expected 1 notification for chat 111222, got %+v", notifier.notifiedChats)
	}
}
