package workers

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/hibiken/asynq"
	"github.com/shopspring/decimal"

	"snow/backend/db/sqlc"
	"snow/backend/internal/services"
	"snow/backend/internal/telegram"
)

const (
	TaskCardPaymentReminders = "cards:payment_reminders"
	TaskWeeklyAntExpenses    = "analytics:weekly_ant_expenses"
)

type Phase7Worker struct {
	queries       sqlc.Querier
	budgetService *services.BudgetService
	botSender     telegram.BotSender
	logger        *slog.Logger
	nowFn         func() time.Time
}

func NewPhase7Worker(
	queries sqlc.Querier,
	budgetService *services.BudgetService,
	botSender telegram.BotSender,
	logger *slog.Logger,
) *Phase7Worker {
	return &Phase7Worker{
		queries:       queries,
		budgetService: budgetService,
		botSender:     botSender,
		logger:        logger,
		nowFn:         func() time.Time { return time.Now().UTC() },
	}
}

func NewCardPaymentRemindersTask() *asynq.Task {
	return asynq.NewTask(TaskCardPaymentReminders, nil)
}

func NewWeeklyAntExpensesTask() *asynq.Task {
	return asynq.NewTask(TaskWeeklyAntExpenses, nil)
}

func (w *Phase7Worker) HandleCardPaymentReminders(ctx context.Context, _ *asynq.Task) error {
	if w.botSender == nil {
		return nil
	}

	cards, err := w.queries.ListActiveCreditCardsForReminders(ctx)
	if err != nil {
		return fmt.Errorf("list active credit cards for reminders: %w", err)
	}

	now := w.nowFn()
	sent := 0
	for _, c := range cards {
		if !c.TelegramChatID.Valid {
			continue
		}
		used, _, _ := services.ComputeCardUsage("credito", c.CreditLimit, c.AccountBalance)
		days, shouldNotify := services.ShouldSendCardPaymentReminder(now, c.PaymentDueDay, used)
		if !shouldNotify {
			continue
		}

		dueDate := services.ComputeNextDayOfMonth(now, c.PaymentDueDay).Format("02/01/2006")
		msg := fmt.Sprintf(
			"💳 Recordatorio de pago de tarjeta\n\n• Tarjeta: %s (%s •••• %s)\n• Saldo utilizado: %s %s\n• Fecha límite: %s (en %d día(s))",
			c.Name,
			c.Brand,
			c.Last4,
			used.StringFixed(2),
			c.CurrencyCode,
			dueDate,
			days,
		)
		if err := w.botSender.SendMessage(ctx, c.TelegramChatID.Int64, msg, nil); err != nil {
			if w.logger != nil {
				w.logger.Error("failed to send card payment reminder", "card_id", c.ID, "error", err)
			}
			continue
		}
		sent++
	}

	if w.logger != nil {
		w.logger.Info("processed card payment reminders", "reminders_sent", sent)
	}
	return nil
}

func (w *Phase7Worker) HandleWeeklyAntExpenses(ctx context.Context, _ *asynq.Task) error {
	if w.botSender == nil || w.budgetService == nil {
		return nil
	}

	users, err := w.queries.ListUsersWithTelegram(ctx)
	if err != nil {
		return fmt.Errorf("list users with telegram: %w", err)
	}

	now := w.nowFn()
	weekStart := now.AddDate(0, 0, -7)
	threshold := decimal.NewFromInt(5)
	sent := 0

	for _, u := range users {
		if !u.TelegramChatID.Valid {
			continue
		}
		report, err := w.budgetService.GetAntExpensesInRange(
			ctx,
			u.ID,
			u.DefaultCurrency,
			"semana",
			weekStart,
			now,
			threshold,
		)
		if err != nil {
			if w.logger != nil {
				w.logger.Error("failed to compute weekly ant expenses", "user_id", u.ID, "error", err)
			}
			continue
		}
		if report.Count == 0 {
			continue
		}

		lines := []string{
			"🐜 Resumen semanal de gastos hormiga",
			"",
			fmt.Sprintf("• Total últimos 7 días: %s %s (%d compras)", report.TotalAntExpenses.StringFixed(2), report.CurrencyCode, report.Count),
		}
		if len(report.TopCategories) > 0 {
			lines = append(lines, "• Top categorías:")
			for _, cat := range report.TopCategories {
				lines = append(lines, fmt.Sprintf("  - %s: %s %s (%d)", cat.CategoryName, cat.TotalRefuge.StringFixed(2), report.CurrencyCode, cat.Count))
			}
		}

		if err := w.botSender.SendMessage(ctx, u.TelegramChatID.Int64, strings.Join(lines, "\n"), nil); err != nil {
			if w.logger != nil {
				w.logger.Error("failed to send weekly ant expenses telegram summary", "user_id", u.ID, "error", err)
			}
			continue
		}
		sent++
	}

	if w.logger != nil {
		w.logger.Info("processed weekly ant expenses summaries", "summaries_sent", sent)
	}
	return nil
}
