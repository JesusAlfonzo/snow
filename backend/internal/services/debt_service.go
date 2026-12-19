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
	validDebtDirections = map[string]struct{}{
		"por_pagar":  {},
		"por_cobrar": {},
	}
	validDebtStatuses = map[string]struct{}{
		"abierta": {},
		"pagada":  {},
	}
)

type DebtService struct {
	queries  sqlc.Querier
	txRunner TxRunner
}

type CreateDebtInput struct {
	UserID         uuid.UUID
	Direction      string
	Counterparty   string
	OriginalAmount decimal.Decimal
	CurrencyCode   string
	IssuedAt       *time.Time
	DueAt          *time.Time
	Notes          string
}

type UpdateDebtInput struct {
	ID             uuid.UUID
	UserID         uuid.UUID
	Direction      string
	Counterparty   string
	OriginalAmount decimal.Decimal
	IssuedAt       time.Time
	DueAt          *time.Time
	Status         string
	Notes          string
}

type ListDebtsInput struct {
	UserID    uuid.UUID
	Direction string
	Status    string
}

type RegisterDebtPaymentInput struct {
	UserID               uuid.UUID
	DebtID               uuid.UUID
	AccountID            uuid.UUID
	CategoryID           uuid.NullUUID
	PaymentAmount        decimal.Decimal
	AmountInDebtCurrency decimal.NullDecimal
	ExchangeRateApplied  decimal.NullDecimal
	PaymentDate          *time.Time
	Notes                string
}

type DebtPaymentResult struct {
	Debt            sqlc.Debt        `json:"debt"`
	Payment         sqlc.DebtPayment `json:"payment"`
	Transaction     sqlc.Transaction `json:"transaction"`
	PaidAmount      decimal.Decimal  `json:"paid_amount"`
	RemainingAmount decimal.Decimal  `json:"remaining_amount"`
}

func NewDebtService(queries sqlc.Querier, txRunner TxRunner) *DebtService {
	return &DebtService{
		queries:  queries,
		txRunner: txRunner,
	}
}

func (s *DebtService) Create(ctx context.Context, input CreateDebtInput) (sqlc.GetDebtWithSummaryRow, error) {
	direction := strings.ToLower(strings.TrimSpace(input.Direction))
	counterparty := strings.TrimSpace(input.Counterparty)
	currency := strings.ToUpper(strings.TrimSpace(input.CurrencyCode))

	if _, ok := validDebtDirections[direction]; !ok {
		return sqlc.GetDebtWithSummaryRow{}, validationError("invalid direction: must be por_pagar or por_cobrar")
	}
	if counterparty == "" {
		return sqlc.GetDebtWithSummaryRow{}, validationError("counterparty is required")
	}
	if !input.OriginalAmount.IsPositive() {
		return sqlc.GetDebtWithSummaryRow{}, validationError("original_amount must be strictly greater than zero")
	}
	if currency == "" {
		return sqlc.GetDebtWithSummaryRow{}, validationError("currency_code is required")
	}

	issuedAt := dateOnlyUTC(time.Now().UTC())
	if input.IssuedAt != nil && !input.IssuedAt.IsZero() {
		issuedAt = dateOnlyUTC(*input.IssuedAt)
	}

	var dueAt pgtype.Date
	if input.DueAt != nil && !input.DueAt.IsZero() {
		d := dateOnlyUTC(*input.DueAt)
		if d.Before(issuedAt) {
			return sqlc.GetDebtWithSummaryRow{}, validationError("due_at cannot be earlier than issued_at")
		}
		dueAt = pgtype.Date{Time: d, Valid: true}
	}

	created, err := s.queries.CreateDebt(ctx, sqlc.CreateDebtParams{
		UserID:         input.UserID,
		Direction:      direction,
		Counterparty:   counterparty,
		OriginalAmount: input.OriginalAmount.Round(4),
		CurrencyCode:   currency,
		IssuedAt:       pgtype.Date{Time: issuedAt, Valid: true},
		DueAt:          dueAt,
		Notes:          strings.TrimSpace(input.Notes),
	})
	if err != nil {
		if isPGErrorCode(err, pgCodeForeignKeyViolation) {
			return sqlc.GetDebtWithSummaryRow{}, validationError("unsupported currency_code: %s", currency)
		}
		return sqlc.GetDebtWithSummaryRow{}, fmt.Errorf("create debt: %w", err)
	}

	return sqlc.GetDebtWithSummaryRow{
		ID:              created.ID,
		UserID:          created.UserID,
		Direction:       created.Direction,
		Counterparty:    created.Counterparty,
		OriginalAmount:  created.OriginalAmount,
		CurrencyCode:    created.CurrencyCode,
		IssuedAt:        created.IssuedAt,
		DueAt:           created.DueAt,
		Status:          created.Status,
		Notes:           created.Notes,
		CreatedAt:       created.CreatedAt,
		UpdatedAt:       created.UpdatedAt,
		PaidAmount:      decimal.Zero,
		RemainingAmount: created.OriginalAmount,
	}, nil
}

func (s *DebtService) GetByID(ctx context.Context, userID, debtID uuid.UUID) (sqlc.GetDebtWithSummaryRow, error) {
	row, err := s.queries.GetDebtWithSummary(ctx, sqlc.GetDebtWithSummaryParams{
		ID:     debtID,
		UserID: userID,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return sqlc.GetDebtWithSummaryRow{}, ErrNotFound
		}
		return sqlc.GetDebtWithSummaryRow{}, fmt.Errorf("get debt: %w", err)
	}
	return row, nil
}

func (s *DebtService) List(ctx context.Context, input ListDebtsInput) ([]sqlc.ListDebtsWithSummaryByUserRow, error) {
	params := sqlc.ListDebtsWithSummaryByUserParams{
		UserID: input.UserID,
	}

	if d := strings.ToLower(strings.TrimSpace(input.Direction)); d != "" {
		if _, ok := validDebtDirections[d]; !ok {
			return nil, validationError("invalid direction filter: must be por_pagar or por_cobrar")
		}
		params.Direction = pgtype.Text{String: d, Valid: true}
	}
	if st := strings.ToLower(strings.TrimSpace(input.Status)); st != "" {
		if _, ok := validDebtStatuses[st]; !ok {
			return nil, validationError("invalid status filter: must be abierta or pagada")
		}
		params.Status = pgtype.Text{String: st, Valid: true}
	}

	rows, err := s.queries.ListDebtsWithSummaryByUser(ctx, params)
	if err != nil {
		return nil, fmt.Errorf("list debts: %w", err)
	}
	return rows, nil
}

func (s *DebtService) Update(ctx context.Context, input UpdateDebtInput) (sqlc.GetDebtWithSummaryRow, error) {
	direction := strings.ToLower(strings.TrimSpace(input.Direction))
	counterparty := strings.TrimSpace(input.Counterparty)
	status := strings.ToLower(strings.TrimSpace(input.Status))

	if _, ok := validDebtDirections[direction]; !ok {
		return sqlc.GetDebtWithSummaryRow{}, validationError("invalid direction: must be por_pagar or por_cobrar")
	}
	if counterparty == "" {
		return sqlc.GetDebtWithSummaryRow{}, validationError("counterparty is required")
	}
	if !input.OriginalAmount.IsPositive() {
		return sqlc.GetDebtWithSummaryRow{}, validationError("original_amount must be strictly greater than zero")
	}
	if status == "" {
		status = "abierta"
	}
	if _, ok := validDebtStatuses[status]; !ok {
		return sqlc.GetDebtWithSummaryRow{}, validationError("invalid status: must be abierta or pagada")
	}

	issuedAt := dateOnlyUTC(input.IssuedAt)
	var dueAt pgtype.Date
	if input.DueAt != nil && !input.DueAt.IsZero() {
		d := dateOnlyUTC(*input.DueAt)
		if d.Before(issuedAt) {
			return sqlc.GetDebtWithSummaryRow{}, validationError("due_at cannot be earlier than issued_at")
		}
		dueAt = pgtype.Date{Time: d, Valid: true}
	}

	var result sqlc.GetDebtWithSummaryRow
	err := s.txRunner.WithTx(ctx, func(q sqlc.Querier) error {
		existing, err := q.GetDebtByID(ctx, sqlc.GetDebtByIDParams{
			ID:     input.ID,
			UserID: input.UserID,
		})
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
			return fmt.Errorf("get debt: %w", err)
		}

		totalPaid, err := q.SumDebtPayments(ctx, existing.ID)
		if err != nil {
			return fmt.Errorf("sum debt payments: %w", err)
		}
		if input.OriginalAmount.Round(4).LessThan(totalPaid) {
			return validationError("original_amount (%s) cannot be less than already paid amount (%s)", input.OriginalAmount.StringFixed(4), totalPaid.StringFixed(4))
		}

		updated, err := q.UpdateDebt(ctx, sqlc.UpdateDebtParams{
			ID:             input.ID,
			UserID:         input.UserID,
			Direction:      direction,
			Counterparty:   counterparty,
			OriginalAmount: input.OriginalAmount.Round(4),
			IssuedAt:       pgtype.Date{Time: issuedAt, Valid: true},
			DueAt:          dueAt,
			Status:         status,
			Notes:          strings.TrimSpace(input.Notes),
		})
		if err != nil {
			return fmt.Errorf("update debt: %w", err)
		}

		result = sqlc.GetDebtWithSummaryRow{
			ID:              updated.ID,
			UserID:          updated.UserID,
			Direction:       updated.Direction,
			Counterparty:    updated.Counterparty,
			OriginalAmount:  updated.OriginalAmount,
			CurrencyCode:    updated.CurrencyCode,
			IssuedAt:        updated.IssuedAt,
			DueAt:           updated.DueAt,
			Status:          updated.Status,
			Notes:           updated.Notes,
			CreatedAt:       updated.CreatedAt,
			UpdatedAt:       updated.UpdatedAt,
			PaidAmount:      totalPaid,
			RemainingAmount: updated.OriginalAmount.Sub(totalPaid),
		}
		return nil
	})
	if err != nil {
		return sqlc.GetDebtWithSummaryRow{}, err
	}

	return result, nil
}

func (s *DebtService) Delete(ctx context.Context, userID, debtID uuid.UUID) error {
	rows, err := s.queries.DeleteDebt(ctx, sqlc.DeleteDebtParams{
		ID:     debtID,
		UserID: userID,
	})
	if err != nil {
		return fmt.Errorf("delete debt: %w", err)
	}
	if rows == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *DebtService) ListPayments(ctx context.Context, userID, debtID uuid.UUID) ([]sqlc.DebtPayment, error) {
	if _, err := s.queries.GetDebtByID(ctx, sqlc.GetDebtByIDParams{
		ID:     debtID,
		UserID: userID,
	}); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("get debt: %w", err)
	}

	payments, err := s.queries.ListDebtPaymentsByDebt(ctx, sqlc.ListDebtPaymentsByDebtParams{
		DebtID: debtID,
		UserID: userID,
	})
	if err != nil {
		return nil, fmt.Errorf("list debt payments: %w", err)
	}
	return payments, nil
}

// RegisterPayment atomically creates the underlying transaction, records the debt_payment
// (supporting cross-currency payments), prevents overpayment, and marks the debt as 'pagada'
// when cumulative payments cover original_amount.
func (s *DebtService) RegisterPayment(ctx context.Context, input RegisterDebtPaymentInput) (DebtPaymentResult, error) {
	if input.DebtID == uuid.Nil {
		return DebtPaymentResult{}, validationError("debt_id is required")
	}
	if input.AccountID == uuid.Nil {
		return DebtPaymentResult{}, validationError("account_id is required")
	}
	if !input.PaymentAmount.IsPositive() {
		return DebtPaymentResult{}, validationError("payment_amount must be strictly greater than zero")
	}
	if input.AmountInDebtCurrency.Valid && !input.AmountInDebtCurrency.Decimal.IsPositive() {
		return DebtPaymentResult{}, validationError("amount_in_debt_currency must be strictly greater than zero")
	}
	if input.ExchangeRateApplied.Valid && !input.ExchangeRateApplied.Decimal.IsPositive() {
		return DebtPaymentResult{}, validationError("exchange_rate_applied must be strictly greater than zero")
	}

	paymentDate := time.Now().UTC()
	if input.PaymentDate != nil && !input.PaymentDate.IsZero() {
		paymentDate = input.PaymentDate.UTC()
	}

	var result DebtPaymentResult
	err := s.txRunner.WithTx(ctx, func(q sqlc.Querier) error {
		user, err := q.GetUserByID(ctx, input.UserID)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
			return fmt.Errorf("get user: %w", err)
		}

		debt, err := q.GetDebtByID(ctx, sqlc.GetDebtByIDParams{
			ID:     input.DebtID,
			UserID: input.UserID,
		})
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
			return fmt.Errorf("get debt: %w", err)
		}

		if debt.Status != "abierta" {
			return validationError("debt is already closed with status: %s", debt.Status)
		}

		account, err := q.GetAccountByID(ctx, sqlc.GetAccountByIDParams{
			ID:     input.AccountID,
			UserID: input.UserID,
		})
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return validationError("account not found or does not belong to user")
			}
			return fmt.Errorf("get account: %w", err)
		}

		txType := "gasto"
		if debt.Direction == "por_cobrar" {
			txType = "ingreso"
		}

		if input.CategoryID.Valid {
			cat, err := q.GetCategoryByID(ctx, sqlc.GetCategoryByIDParams{
				ID:     input.CategoryID.UUID,
				UserID: input.UserID,
			})
			if err != nil {
				if errors.Is(err, pgx.ErrNoRows) {
					return validationError("category not found or does not belong to user")
				}
				return fmt.Errorf("get category: %w", err)
			}
			if cat.Type != txType {
				return validationError("category type (%s) does not match debt payment transaction type (%s)", cat.Type, txType)
			}
		}

		// Compute amount applied in debt's currency (supports cross-currency payments)
		var (
			amountInDebtCurrency decimal.Decimal
			debtRateApplied      decimal.Decimal
		)

		if account.CurrencyCode == debt.CurrencyCode {
			debtRateApplied = decimalOne
			amountInDebtCurrency = input.PaymentAmount.Round(4)
		} else if input.AmountInDebtCurrency.Valid {
			amountInDebtCurrency = input.AmountInDebtCurrency.Decimal.Round(4)
			if input.ExchangeRateApplied.Valid {
				debtRateApplied = input.ExchangeRateApplied.Decimal.Round(6)
			} else {
				debtRateApplied = input.PaymentAmount.DivRound(amountInDebtCurrency, 6)
				if !debtRateApplied.IsPositive() {
					return validationError("computed exchange rate must be positive")
				}
			}
		} else {
			debtRateApplied, amountInDebtCurrency, err = resolveRefugeEquivalent(
				ctx,
				q,
				input.PaymentAmount,
				account.CurrencyCode,
				debt.CurrencyCode,
				input.ExchangeRateApplied,
			)
			if err != nil {
				return err
			}
		}

		totalPaidBefore, err := q.SumDebtPayments(ctx, debt.ID)
		if err != nil {
			return fmt.Errorf("sum debt payments: %w", err)
		}
		remainingBefore := debt.OriginalAmount.Sub(totalPaidBefore)
		if amountInDebtCurrency.GreaterThan(remainingBefore) {
			return validationError(
				"payment amount (%s %s) exceeds remaining debt balance (%s %s)",
				amountInDebtCurrency.StringFixed(4),
				debt.CurrencyCode,
				remainingBefore.StringFixed(4),
				debt.CurrencyCode,
			)
		}

		// Compute refuge equivalent for the transaction row
		var (
			txRateApplied decimal.Decimal
			refugeAmount  decimal.Decimal
		)
		refugeCurrency := user.DefaultCurrency
		if account.CurrencyCode == refugeCurrency {
			txRateApplied = decimalOne
			refugeAmount = input.PaymentAmount.Round(4)
		} else if debt.CurrencyCode == refugeCurrency {
			txRateApplied = debtRateApplied
			refugeAmount = amountInDebtCurrency
		} else {
			txRateApplied, refugeAmount, err = resolveRefugeEquivalent(
				ctx,
				q,
				input.PaymentAmount,
				account.CurrencyCode,
				refugeCurrency,
				decimal.NullDecimal{},
			)
			if err != nil {
				return err
			}
		}

		notes := strings.TrimSpace(input.Notes)
		if notes == "" {
			notes = fmt.Sprintf("Abono deuda: %s", debt.Counterparty)
		}

		createdTx, err := q.CreateTransaction(ctx, sqlc.CreateTransactionParams{
			UserID:              input.UserID,
			Type:                txType,
			AccountID:           account.ID,
			CategoryID:          input.CategoryID,
			Amount:              input.PaymentAmount.Round(4),
			CurrencyCode:        account.CurrencyCode,
			ExchangeRateApplied: txRateApplied.Round(6),
			RefugeAmount:        refugeAmount.Round(4),
			RefugeCurrencyCode:  refugeCurrency,
			Status:              "confirmado",
			Origin:              "web",
			TransactionDate:     pgtype.Timestamptz{Time: paymentDate, Valid: true},
			Notes:               notes,
		})
		if err != nil {
			return fmt.Errorf("create debt payment transaction: %w", err)
		}

		createdPayment, err := q.CreateDebtPayment(ctx, sqlc.CreateDebtPaymentParams{
			DebtID:               debt.ID,
			TransactionID:        createdTx.ID,
			AmountInDebtCurrency: amountInDebtCurrency.Round(4),
			ExchangeRateApplied:  debtRateApplied.Round(6),
		})
		if err != nil {
			return fmt.Errorf("create debt payment: %w", err)
		}

		newTotalPaid := totalPaidBefore.Add(amountInDebtCurrency).Round(4)
		newRemaining := debt.OriginalAmount.Sub(newTotalPaid).Round(4)

		updatedDebt := debt
		if newTotalPaid.GreaterThanOrEqual(debt.OriginalAmount) {
			updatedDebt, err = q.UpdateDebtStatus(ctx, sqlc.UpdateDebtStatusParams{
				ID:     debt.ID,
				UserID: input.UserID,
				Status: "pagada",
			})
			if err != nil {
				return fmt.Errorf("mark debt as paid: %w", err)
			}
			newRemaining = decimal.Zero
		}

		result = DebtPaymentResult{
			Debt:            updatedDebt,
			Payment:         createdPayment,
			Transaction:     createdTx,
			PaidAmount:      newTotalPaid,
			RemainingAmount: newRemaining,
		}
		return nil
	})
	if err != nil {
		return DebtPaymentResult{}, err
	}

	return result, nil
}

func dateOnlyUTC(t time.Time) time.Time {
	u := t.UTC()
	return time.Date(u.Year(), u.Month(), u.Day(), 0, 0, 0, 0, time.UTC)
}
