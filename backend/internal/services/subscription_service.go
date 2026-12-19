package services

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/shopspring/decimal"

	"snow/backend/db/sqlc"
)

var (
	validSubscriptionFrequencies = map[string]struct{}{
		"diaria":     {},
		"semanal":    {},
		"quincenal":  {},
		"mensual":    {},
		"trimestral": {},
		"anual":      {},
	}
	validSubscriptionStatuses = map[string]struct{}{
		"activa":    {},
		"pausada":   {},
		"cancelada": {},
	}
)

type SubscriptionService struct {
	queries  sqlc.Querier
	txRunner TxRunner
}

type CreateSubscriptionInput struct {
	UserID         uuid.UUID
	Name           string
	ExpectedAmount decimal.Decimal
	CurrencyCode   string
	AccountID      uuid.UUID
	CategoryID     uuid.NullUUID
	Frequency      string
	BillingDay     int16
	NextRunAt      time.Time
	Status         string
}

type UpdateSubscriptionInput struct {
	ID             uuid.UUID
	UserID         uuid.UUID
	Name           string
	ExpectedAmount decimal.Decimal
	CurrencyCode   string
	AccountID      uuid.UUID
	CategoryID     uuid.NullUUID
	Frequency      string
	BillingDay     int16
	NextRunAt      time.Time
	Status         string
}

func NewSubscriptionService(queries sqlc.Querier, txRunner TxRunner) *SubscriptionService {
	return &SubscriptionService{
		queries:  queries,
		txRunner: txRunner,
	}
}

func (s *SubscriptionService) Create(ctx context.Context, input CreateSubscriptionInput) (sqlc.Subscription, error) {
	name := strings.TrimSpace(input.Name)
	frequency := strings.ToLower(strings.TrimSpace(input.Frequency))
	status := strings.ToLower(strings.TrimSpace(input.Status))
	currency := strings.ToUpper(strings.TrimSpace(input.CurrencyCode))

	if name == "" {
		return sqlc.Subscription{}, validationError("subscription name is required")
	}
	if !input.ExpectedAmount.IsPositive() {
		return sqlc.Subscription{}, validationError("expected_amount must be strictly greater than zero")
	}
	if input.AccountID == uuid.Nil {
		return sqlc.Subscription{}, validationError("account_id is required")
	}
	if _, ok := validSubscriptionFrequencies[frequency]; !ok {
		return sqlc.Subscription{}, validationError("invalid frequency: must be diaria, semanal, quincenal, mensual, trimestral, or anual")
	}
	if input.BillingDay < 1 || input.BillingDay > 31 {
		return sqlc.Subscription{}, validationError("billing_day must be between 1 and 31")
	}
	if input.NextRunAt.IsZero() {
		return sqlc.Subscription{}, validationError("next_run_at is required")
	}
	if status == "" {
		status = "activa"
	}
	if _, ok := validSubscriptionStatuses[status]; !ok {
		return sqlc.Subscription{}, validationError("invalid status: must be activa, pausada, or cancelada")
	}

	account, err := s.queries.GetAccountByID(ctx, sqlc.GetAccountByIDParams{
		ID:     input.AccountID,
		UserID: input.UserID,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return sqlc.Subscription{}, validationError("account not found or does not belong to user")
		}
		return sqlc.Subscription{}, fmt.Errorf("get account: %w", err)
	}

	if currency == "" {
		currency = account.CurrencyCode
	}

	if input.CategoryID.Valid {
		if _, err := s.queries.GetCategoryByID(ctx, sqlc.GetCategoryByIDParams{
			ID:     input.CategoryID.UUID,
			UserID: input.UserID,
		}); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return sqlc.Subscription{}, validationError("category not found or does not belong to user")
			}
			return sqlc.Subscription{}, fmt.Errorf("get category: %w", err)
		}
	}

	created, err := s.queries.CreateSubscription(ctx, sqlc.CreateSubscriptionParams{
		UserID:         input.UserID,
		Name:           name,
		ExpectedAmount: input.ExpectedAmount.Round(4),
		CurrencyCode:   currency,
		AccountID:      account.ID,
		CategoryID:     input.CategoryID,
		Frequency:      frequency,
		BillingDay:     input.BillingDay,
		NextRunAt:      pgtype.Date{Time: dateOnlyUTC(input.NextRunAt), Valid: true},
		Status:         status,
	})
	if err != nil {
		if isPGErrorCode(err, pgCodeForeignKeyViolation) {
			return sqlc.Subscription{}, validationError("unsupported currency_code: %s", currency)
		}
		return sqlc.Subscription{}, fmt.Errorf("create subscription: %w", err)
	}

	return created, nil
}

func (s *SubscriptionService) GetByID(ctx context.Context, userID, subID uuid.UUID) (sqlc.Subscription, error) {
	sub, err := s.queries.GetSubscriptionByID(ctx, sqlc.GetSubscriptionByIDParams{
		ID:     subID,
		UserID: userID,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return sqlc.Subscription{}, ErrNotFound
		}
		return sqlc.Subscription{}, fmt.Errorf("get subscription: %w", err)
	}
	return sub, nil
}

func (s *SubscriptionService) List(ctx context.Context, userID uuid.UUID, status string) ([]sqlc.Subscription, error) {
	params := sqlc.ListSubscriptionsByUserParams{
		UserID: userID,
	}
	if st := strings.ToLower(strings.TrimSpace(status)); st != "" {
		if _, ok := validSubscriptionStatuses[st]; !ok {
			return nil, validationError("invalid status filter: must be activa, pausada, or cancelada")
		}
		params.Status = pgtype.Text{String: st, Valid: true}
	}

	subs, err := s.queries.ListSubscriptionsByUser(ctx, params)
	if err != nil {
		return nil, fmt.Errorf("list subscriptions: %w", err)
	}
	return subs, nil
}

func (s *SubscriptionService) Update(ctx context.Context, input UpdateSubscriptionInput) (sqlc.Subscription, error) {
	name := strings.TrimSpace(input.Name)
	frequency := strings.ToLower(strings.TrimSpace(input.Frequency))
	status := strings.ToLower(strings.TrimSpace(input.Status))
	currency := strings.ToUpper(strings.TrimSpace(input.CurrencyCode))

	if name == "" {
		return sqlc.Subscription{}, validationError("subscription name is required")
	}
	if !input.ExpectedAmount.IsPositive() {
		return sqlc.Subscription{}, validationError("expected_amount must be strictly greater than zero")
	}
	if input.AccountID == uuid.Nil {
		return sqlc.Subscription{}, validationError("account_id is required")
	}
	if _, ok := validSubscriptionFrequencies[frequency]; !ok {
		return sqlc.Subscription{}, validationError("invalid frequency: must be diaria, semanal, quincenal, mensual, trimestral, or anual")
	}
	if input.BillingDay < 1 || input.BillingDay > 31 {
		return sqlc.Subscription{}, validationError("billing_day must be between 1 and 31")
	}
	if input.NextRunAt.IsZero() {
		return sqlc.Subscription{}, validationError("next_run_at is required")
	}
	if _, ok := validSubscriptionStatuses[status]; !ok {
		return sqlc.Subscription{}, validationError("invalid status: must be activa, pausada, or cancelada")
	}

	account, err := s.queries.GetAccountByID(ctx, sqlc.GetAccountByIDParams{
		ID:     input.AccountID,
		UserID: input.UserID,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return sqlc.Subscription{}, validationError("account not found or does not belong to user")
		}
		return sqlc.Subscription{}, fmt.Errorf("get account: %w", err)
	}
	if currency == "" {
		currency = account.CurrencyCode
	}

	if input.CategoryID.Valid {
		if _, err := s.queries.GetCategoryByID(ctx, sqlc.GetCategoryByIDParams{
			ID:     input.CategoryID.UUID,
			UserID: input.UserID,
		}); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return sqlc.Subscription{}, validationError("category not found or does not belong to user")
			}
			return sqlc.Subscription{}, fmt.Errorf("get category: %w", err)
		}
	}

	updated, err := s.queries.UpdateSubscription(ctx, sqlc.UpdateSubscriptionParams{
		ID:             input.ID,
		UserID:         input.UserID,
		Name:           name,
		ExpectedAmount: input.ExpectedAmount.Round(4),
		CurrencyCode:   currency,
		AccountID:      account.ID,
		CategoryID:     input.CategoryID,
		Frequency:      frequency,
		BillingDay:     input.BillingDay,
		NextRunAt:      pgtype.Date{Time: dateOnlyUTC(input.NextRunAt), Valid: true},
		Status:         status,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return sqlc.Subscription{}, ErrNotFound
		}
		return sqlc.Subscription{}, fmt.Errorf("update subscription: %w", err)
	}

	return updated, nil
}

func (s *SubscriptionService) Delete(ctx context.Context, userID, subID uuid.UUID) error {
	rows, err := s.queries.DeleteSubscription(ctx, sqlc.DeleteSubscriptionParams{
		ID:     subID,
		UserID: userID,
	})
	if err != nil {
		return fmt.Errorf("delete subscription: %w", err)
	}
	if rows == 0 {
		return ErrNotFound
	}
	return nil
}

type DueSubscriptionResult struct {
	Subscription   sqlc.Subscription
	Transaction    sqlc.Transaction
	TelegramChatID pgtype.Int8
}

// ProcessDueSubscriptions finds all active subscriptions due on or before asOf,
// atomically advances next_run_at (optimistically locked for idempotency), and creates
// a 'pendiente' transaction with origin 'suscripcion' without affecting real account balances.
func (s *SubscriptionService) ProcessDueSubscriptions(ctx context.Context, asOf time.Time) (int, error) {
	results, err := s.ProcessDueSubscriptionsDetailed(ctx, asOf)
	return len(results), err
}

func (s *SubscriptionService) ProcessDueSubscriptionsDetailed(ctx context.Context, asOf time.Time) ([]DueSubscriptionResult, error) {
	cutoff := dateOnlyUTC(asOf)
	dueSubs, err := s.queries.ListDueSubscriptions(ctx, pgtype.Date{Time: cutoff, Valid: true})
	if err != nil {
		return nil, fmt.Errorf("list due subscriptions: %w", err)
	}

	results := make([]DueSubscriptionResult, 0, len(dueSubs))
	for _, sub := range dueSubs {
		nextRun := ComputeNextRunDate(sub.NextRunAt.Time, sub.Frequency, sub.BillingDay)
		var (
			createdTx      sqlc.Transaction
			telegramChatID pgtype.Int8
			createdPending bool
		)

		txErr := s.txRunner.WithTx(ctx, func(q sqlc.Querier) error {
			// Optimistic lock on next_run_at guarantees idempotency if the job runs twice concurrently or on the same day.
			_, err := q.AdvanceSubscriptionNextRun(ctx, sqlc.AdvanceSubscriptionNextRunParams{
				ID:          sub.ID,
				NextRunAt:   sub.NextRunAt,
				NextRunAt_2: pgtype.Date{Time: nextRun, Valid: true},
			})
			if err != nil {
				if errors.Is(err, pgx.ErrNoRows) {
					return nil
				}
				return fmt.Errorf("advance subscription next_run_at: %w", err)
			}

			user, err := q.GetUserByID(ctx, sub.UserID)
			if err != nil {
				return fmt.Errorf("get subscription user: %w", err)
			}
			telegramChatID = user.TelegramChatID

			rateApplied, refugeAmount, err := resolveRefugeEquivalent(
				ctx,
				q,
				sub.ExpectedAmount,
				sub.CurrencyCode,
				user.DefaultCurrency,
				decimal.NullDecimal{},
			)
			if err != nil {
				return fmt.Errorf("resolve refuge rate for subscription %s: %w", sub.ID, err)
			}

			createdTx, err = q.CreateTransaction(ctx, sqlc.CreateTransactionParams{
				UserID:              sub.UserID,
				Type:                "gasto",
				AccountID:           sub.AccountID,
				CategoryID:          sub.CategoryID,
				Amount:              sub.ExpectedAmount.Round(4),
				CurrencyCode:        sub.CurrencyCode,
				ExchangeRateApplied: rateApplied.Round(6),
				RefugeAmount:        refugeAmount.Round(4),
				RefugeCurrencyCode:  user.DefaultCurrency,
				Status:              "pendiente",
				Origin:              "suscripcion",
				TransactionDate:     pgtype.Timestamptz{Time: dateOnlyUTC(sub.NextRunAt.Time), Valid: true},
				Notes:               fmt.Sprintf("Suscripción: %s", sub.Name),
			})
			if err != nil {
				return fmt.Errorf("create pending subscription transaction: %w", err)
			}

			createdPending = true
			return nil
		})
		if txErr != nil {
			return results, txErr
		}
		if createdPending {
			results = append(results, DueSubscriptionResult{
				Subscription:   sub,
				Transaction:    createdTx,
				TelegramChatID: telegramChatID,
			})
		}
	}

	return results, nil
}

// ComputeNextRunDate calculates the next billing date for a subscription,
// clamping billingDay to the last valid day of the target month (e.g., 31 -> Feb 28/29).
func ComputeNextRunDate(current time.Time, frequency string, billingDay int16) time.Time {
	base := dateOnlyUTC(current)
	switch frequency {
	case "diaria":
		return base.AddDate(0, 0, 1)
	case "semanal":
		return base.AddDate(0, 0, 7)
	case "quincenal":
		return base.AddDate(0, 0, 15)
	case "mensual":
		return addMonthsClamped(base, 1, int(billingDay))
	case "trimestral":
		return addMonthsClamped(base, 3, int(billingDay))
	case "anual":
		return addMonthsClamped(base, 12, int(billingDay))
	default:
		return addMonthsClamped(base, 1, int(billingDay))
	}
}

func addMonthsClamped(base time.Time, months int, targetDay int) time.Time {
	firstOfTargetMonth := time.Date(base.Year(), base.Month()+time.Month(months), 1, 0, 0, 0, 0, time.UTC)
	lastDay := time.Date(firstOfTargetMonth.Year(), firstOfTargetMonth.Month()+1, 0, 0, 0, 0, 0, time.UTC).Day()
	day := targetDay
	if day < 1 {
		day = 1
	}
	if day > lastDay {
		day = lastDay
	}
	return time.Date(firstOfTargetMonth.Year(), firstOfTargetMonth.Month(), day, 0, 0, 0, 0, time.UTC)
}
