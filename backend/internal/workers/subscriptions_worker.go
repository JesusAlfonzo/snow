package workers

import (
	"context"
	"log/slog"
	"time"

	"github.com/hibiken/asynq"
)

const TaskProcessDueSubscriptions = "subscriptions:process_due"

type DueSubscriptionProcessor interface {
	ProcessDueSubscriptions(ctx context.Context, asOf time.Time) (int, error)
}

type SubscriptionsWorker struct {
	processor DueSubscriptionProcessor
	logger    *slog.Logger
	nowFn     func() time.Time
}

func NewSubscriptionsWorker(processor DueSubscriptionProcessor, logger *slog.Logger) *SubscriptionsWorker {
	return &SubscriptionsWorker{
		processor: processor,
		logger:    logger,
		nowFn:     func() time.Time { return time.Now().UTC() },
	}
}

func NewProcessDueSubscriptionsTask() *asynq.Task {
	return asynq.NewTask(TaskProcessDueSubscriptions, nil)
}

func (w *SubscriptionsWorker) HandleProcessDueSubscriptions(ctx context.Context, _ *asynq.Task) error {
	now := w.nowFn()
	count, err := w.processor.ProcessDueSubscriptions(ctx, now)
	if err != nil {
		if w.logger != nil {
			w.logger.Error("failed to process due subscriptions", "as_of", now.Format("2006-01-02"), "error", err)
		}
		return err
	}

	if w.logger != nil {
		w.logger.Info("processed due subscriptions", "as_of", now.Format("2006-01-02"), "created_pending_transactions", count)
	}
	return nil
}

func RegisterHandlers(mux *asynq.ServeMux, subWorker *SubscriptionsWorker) {
	mux.HandleFunc(TaskProcessDueSubscriptions, subWorker.HandleProcessDueSubscriptions)
}
