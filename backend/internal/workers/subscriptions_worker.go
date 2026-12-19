package workers

import (
	"context"
	"log/slog"
	"time"

	"github.com/hibiken/asynq"

	"snow/backend/db/sqlc"
	"snow/backend/internal/services"
)

const TaskProcessDueSubscriptions = "subscriptions:process_due"

type DueSubscriptionProcessor interface {
	ProcessDueSubscriptionsDetailed(ctx context.Context, asOf time.Time) ([]services.DueSubscriptionResult, error)
}

type PendingSubscriptionNotifier interface {
	NotifyPendingSubscription(ctx context.Context, chatID int64, subscriptionName string, tx sqlc.Transaction) error
}

type SubscriptionsWorker struct {
	processor DueSubscriptionProcessor
	notifier  PendingSubscriptionNotifier
	logger    *slog.Logger
	nowFn     func() time.Time
}

func NewSubscriptionsWorker(processor DueSubscriptionProcessor, notifier PendingSubscriptionNotifier, logger *slog.Logger) *SubscriptionsWorker {
	return &SubscriptionsWorker{
		processor: processor,
		notifier:  notifier,
		logger:    logger,
		nowFn:     func() time.Time { return time.Now().UTC() },
	}
}

func NewProcessDueSubscriptionsTask() *asynq.Task {
	return asynq.NewTask(TaskProcessDueSubscriptions, nil)
}

func (w *SubscriptionsWorker) HandleProcessDueSubscriptions(ctx context.Context, _ *asynq.Task) error {
	now := w.nowFn()
	results, err := w.processor.ProcessDueSubscriptionsDetailed(ctx, now)
	if err != nil {
		if w.logger != nil {
			w.logger.Error("failed to process due subscriptions", "as_of", now.Format("2006-01-02"), "error", err)
		}
		return err
	}

	notified := 0
	if w.notifier != nil {
		for _, item := range results {
			if !item.TelegramChatID.Valid {
				continue
			}
			if notifyErr := w.notifier.NotifyPendingSubscription(ctx, item.TelegramChatID.Int64, item.Subscription.Name, item.Transaction); notifyErr != nil {
				if w.logger != nil {
					w.logger.Error("failed to send telegram notification for pending subscription",
						"subscription_id", item.Subscription.ID,
						"transaction_id", item.Transaction.ID,
						"error", notifyErr,
					)
				}
				continue
			}
			notified++
		}
	}

	if w.logger != nil {
		w.logger.Info("processed due subscriptions",
			"as_of", now.Format("2006-01-02"),
			"created_pending_transactions", len(results),
			"telegram_notifications_sent", notified,
		)
	}
	return nil
}

func RegisterHandlers(mux *asynq.ServeMux, subWorker *SubscriptionsWorker, ratesWorker *ExchangeRatesWorker, phase7Worker *Phase7Worker) {
	if subWorker != nil {
		mux.HandleFunc(TaskProcessDueSubscriptions, subWorker.HandleProcessDueSubscriptions)
	}
	if ratesWorker != nil {
		mux.HandleFunc(TaskFetchExchangeRates, ratesWorker.HandleFetchExchangeRates)
	}
	if phase7Worker != nil {
		mux.HandleFunc(TaskCardPaymentReminders, phase7Worker.HandleCardPaymentReminders)
		mux.HandleFunc(TaskWeeklyAntExpenses, phase7Worker.HandleWeeklyAntExpenses)
	}
}
