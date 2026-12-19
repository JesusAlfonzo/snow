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
	validTransactionTypes = map[string]struct{}{
		"ingreso":          {},
		"gasto":            {},
		"transferencia":    {},
		"ajuste_cambiario": {},
	}
	validTransactionStatuses = map[string]struct{}{
		"confirmado": {},
		"pendiente":  {},
	}
	validTransactionOrigins = map[string]struct{}{
		"web":         {},
		"telegram":    {},
		"csv":         {},
		"suscripcion": {},
	}
)

var decimalOne = decimal.NewFromInt(1)

type TransactionService struct {
	queries  sqlc.Querier
	txRunner TxRunner
}

type CreateTransactionInput struct {
	UserID               uuid.UUID
	Type                 string
	AccountID            uuid.UUID
	DestinationAccountID uuid.NullUUID
	CategoryID           uuid.NullUUID
	Amount               decimal.Decimal
	DestinationAmount    decimal.NullDecimal
	ExchangeRateApplied  decimal.NullDecimal
	Status               string
	Origin               string
	TransactionDate      *time.Time
	Notes                string
}

type ListTransactionsInput struct {
	UserID     uuid.UUID
	AccountID  uuid.NullUUID
	Type       string
	CategoryID uuid.NullUUID
	Status     string
	DateFrom   *time.Time
	DateTo     *time.Time
	Limit      int32
	Offset     int32
}

func NewTransactionService(queries sqlc.Querier, txRunner TxRunner) *TransactionService {
	return &TransactionService{
		queries:  queries,
		txRunner: txRunner,
	}
}

func (s *TransactionService) Create(ctx context.Context, input CreateTransactionInput) (sqlc.Transaction, error) {
	txType := strings.ToLower(strings.TrimSpace(input.Type))
	if _, ok := validTransactionTypes[txType]; !ok {
		return sqlc.Transaction{}, validationError("invalid transaction type: must be ingreso, gasto, transferencia, or ajuste_cambiario")
	}

	if input.AccountID == uuid.Nil {
		return sqlc.Transaction{}, validationError("account_id is required")
	}

	if txType == "ajuste_cambiario" {
		if input.Amount.IsZero() {
			return sqlc.Transaction{}, validationError("amount must be non-zero for ajuste_cambiario")
		}
	} else {
		if !input.Amount.IsPositive() {
			return sqlc.Transaction{}, validationError("amount must be strictly greater than zero")
		}
	}

	if input.ExchangeRateApplied.Valid && !input.ExchangeRateApplied.Decimal.IsPositive() {
		return sqlc.Transaction{}, validationError("exchange_rate_applied must be strictly greater than zero")
	}
	if input.DestinationAmount.Valid && !input.DestinationAmount.Decimal.IsPositive() {
		return sqlc.Transaction{}, validationError("destination_amount must be strictly greater than zero")
	}

	status := strings.ToLower(strings.TrimSpace(input.Status))
	if status == "" {
		status = "confirmado"
	}
	if _, ok := validTransactionStatuses[status]; !ok {
		return sqlc.Transaction{}, validationError("invalid status: must be confirmado or pendiente")
	}

	origin := strings.ToLower(strings.TrimSpace(input.Origin))
	if origin == "" {
		origin = "web"
	}
	if _, ok := validTransactionOrigins[origin]; !ok {
		return sqlc.Transaction{}, validationError("invalid origin: must be web, telegram, csv, or suscripcion")
	}

	if txType == "transferencia" {
		if !input.DestinationAccountID.Valid || input.DestinationAccountID.UUID == uuid.Nil {
			return sqlc.Transaction{}, validationError("destination_account_id is required for transferencia")
		}
		if input.DestinationAccountID.UUID == input.AccountID {
			return sqlc.Transaction{}, validationError("destination_account_id must be different from account_id")
		}
	} else if input.DestinationAccountID.Valid {
		return sqlc.Transaction{}, validationError("destination_account_id is only allowed for transferencia")
	}

	txDate := time.Now().UTC()
	if input.TransactionDate != nil && !input.TransactionDate.IsZero() {
		txDate = input.TransactionDate.UTC()
	}

	var created sqlc.Transaction
	err := s.txRunner.WithTx(ctx, func(q sqlc.Querier) error {
		user, err := q.GetUserByID(ctx, input.UserID)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
			return fmt.Errorf("get user: %w", err)
		}

		srcAccount, err := q.GetAccountByID(ctx, sqlc.GetAccountByIDParams{
			ID:     input.AccountID,
			UserID: input.UserID,
		})
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return validationError("source account not found or does not belong to user")
			}
			return fmt.Errorf("get source account: %w", err)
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
			if (txType == "ingreso" || txType == "gasto") && cat.Type != txType {
				return validationError("category type (%s) does not match transaction type (%s)", cat.Type, txType)
			}
		}

		var (
			destAmount   decimal.NullDecimal
			destCurrency pgtype.Text
			rateApplied  decimal.Decimal
			refugeAmount decimal.Decimal
		)

		refugeCurrency := user.DefaultCurrency

		if txType == "transferencia" {
			destAccount, err := q.GetAccountByID(ctx, sqlc.GetAccountByIDParams{
				ID:     input.DestinationAccountID.UUID,
				UserID: input.UserID,
			})
			if err != nil {
				if errors.Is(err, pgx.ErrNoRows) {
					return validationError("destination account not found or does not belong to user")
				}
				return fmt.Errorf("get destination account: %w", err)
			}

			destCurrency = pgtype.Text{String: destAccount.CurrencyCode, Valid: true}

			if srcAccount.CurrencyCode == destAccount.CurrencyCode {
				destAmount = decimal.NullDecimal{Decimal: input.Amount.Round(4), Valid: true}
				rateApplied, refugeAmount, err = resolveRefugeEquivalent(ctx, q, input.Amount, srcAccount.CurrencyCode, refugeCurrency, input.ExchangeRateApplied)
				if err != nil {
					return err
				}
			} else {
				// Cross-currency transfer (e.g. USD -> VES)
				transferRate, computedDestAmount, err := resolveCrossCurrencyTransfer(
					ctx,
					q,
					input.Amount,
					srcAccount.CurrencyCode,
					destAccount.CurrencyCode,
					input.ExchangeRateApplied,
					input.DestinationAmount,
				)
				if err != nil {
					return err
				}
				rateApplied = transferRate
				destAmount = decimal.NullDecimal{Decimal: computedDestAmount, Valid: true}

				// Compute refuge equivalent from source currency (or destination if destination is refuge currency)
				if srcAccount.CurrencyCode == refugeCurrency {
					refugeAmount = input.Amount.Round(4)
				} else if destAccount.CurrencyCode == refugeCurrency {
					refugeAmount = computedDestAmount.Round(4)
				} else {
					_, refugeAmount, err = resolveRefugeEquivalent(ctx, q, input.Amount, srcAccount.CurrencyCode, refugeCurrency, decimal.NullDecimal{})
					if err != nil {
						return err
					}
				}
			}
		} else {
			rateApplied, refugeAmount, err = resolveRefugeEquivalent(ctx, q, input.Amount, srcAccount.CurrencyCode, refugeCurrency, input.ExchangeRateApplied)
			if err != nil {
				return err
			}
		}

		created, err = q.CreateTransaction(ctx, sqlc.CreateTransactionParams{
			UserID:                  input.UserID,
			Type:                    txType,
			AccountID:               srcAccount.ID,
			DestinationAccountID:    input.DestinationAccountID,
			CategoryID:              input.CategoryID,
			Amount:                  input.Amount.Round(4),
			CurrencyCode:            srcAccount.CurrencyCode,
			DestinationAmount:       destAmount,
			DestinationCurrencyCode: destCurrency,
			ExchangeRateApplied:     rateApplied.Round(6),
			RefugeAmount:            refugeAmount.Round(4),
			RefugeCurrencyCode:      refugeCurrency,
			Status:                  status,
			Origin:                  origin,
			TransactionDate:         pgtype.Timestamptz{Time: txDate, Valid: true},
			Notes:                   strings.TrimSpace(input.Notes),
		})
		if err != nil {
			return fmt.Errorf("create transaction: %w", err)
		}

		return nil
	})
	if err != nil {
		return sqlc.Transaction{}, err
	}

	return created, nil
}

func (s *TransactionService) GetByID(ctx context.Context, userID, txID uuid.UUID) (sqlc.Transaction, error) {
	tx, err := s.queries.GetTransactionByID(ctx, sqlc.GetTransactionByIDParams{
		ID:     txID,
		UserID: userID,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return sqlc.Transaction{}, ErrNotFound
		}
		return sqlc.Transaction{}, fmt.Errorf("get transaction: %w", err)
	}
	return tx, nil
}

func (s *TransactionService) List(ctx context.Context, input ListTransactionsInput) ([]sqlc.Transaction, error) {
	limit := input.Limit
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	offset := input.Offset
	if offset < 0 {
		offset = 0
	}

	params := sqlc.ListTransactionsParams{
		UserID:     input.UserID,
		Limit:      limit,
		Offset:     offset,
		AccountID:  input.AccountID,
		CategoryID: input.CategoryID,
	}

	if t := strings.ToLower(strings.TrimSpace(input.Type)); t != "" {
		if _, ok := validTransactionTypes[t]; !ok {
			return nil, validationError("invalid type filter")
		}
		params.Type = pgtype.Text{String: t, Valid: true}
	}

	if st := strings.ToLower(strings.TrimSpace(input.Status)); st != "" {
		if _, ok := validTransactionStatuses[st]; !ok {
			return nil, validationError("invalid status filter")
		}
		params.Status = pgtype.Text{String: st, Valid: true}
	}

	if input.DateFrom != nil && !input.DateFrom.IsZero() {
		params.DateFrom = pgtype.Timestamptz{Time: input.DateFrom.UTC(), Valid: true}
	}
	if input.DateTo != nil && !input.DateTo.IsZero() {
		params.DateTo = pgtype.Timestamptz{Time: input.DateTo.UTC(), Valid: true}
	}

	items, err := s.queries.ListTransactions(ctx, params)
	if err != nil {
		return nil, fmt.Errorf("list transactions: %w", err)
	}
	return items, nil
}

func (s *TransactionService) UpdateStatus(ctx context.Context, userID, txID uuid.UUID, status string) (sqlc.Transaction, error) {
	st := strings.ToLower(strings.TrimSpace(status))
	if _, ok := validTransactionStatuses[st]; !ok {
		return sqlc.Transaction{}, validationError("invalid status: must be confirmado or pendiente")
	}

	var updated sqlc.Transaction
	err := s.txRunner.WithTx(ctx, func(q sqlc.Querier) error {
		var err error
		updated, err = q.UpdateTransactionStatus(ctx, sqlc.UpdateTransactionStatusParams{
			ID:     txID,
			UserID: userID,
			Status: st,
		})
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
			return fmt.Errorf("update transaction status: %w", err)
		}
		return nil
	})
	if err != nil {
		return sqlc.Transaction{}, err
	}

	return updated, nil
}

func (s *TransactionService) ConfirmWithNewAmount(ctx context.Context, userID, txID uuid.UUID, newAmount decimal.Decimal) (sqlc.Transaction, error) {
	if !newAmount.IsPositive() {
		return sqlc.Transaction{}, validationError("amount must be strictly greater than zero")
	}

	var updated sqlc.Transaction
	err := s.txRunner.WithTx(ctx, func(q sqlc.Querier) error {
		existing, err := q.GetTransactionByID(ctx, sqlc.GetTransactionByIDParams{
			ID:     txID,
			UserID: userID,
		})
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
			return fmt.Errorf("get transaction: %w", err)
		}
		if existing.Status != "pendiente" {
			return validationError("transaction is already confirmed")
		}

		rateApplied, refugeAmount, err := resolveRefugeEquivalent(
			ctx,
			q,
			newAmount,
			existing.CurrencyCode,
			existing.RefugeCurrencyCode,
			decimal.NullDecimal{Decimal: existing.ExchangeRateApplied, Valid: existing.CurrencyCode != existing.RefugeCurrencyCode},
		)
		if err != nil {
			return err
		}

		updated, err = q.UpdateTransactionAmountAndConfirm(ctx, sqlc.UpdateTransactionAmountAndConfirmParams{
			ID:                  txID,
			UserID:              userID,
			Amount:              newAmount.Round(4),
			ExchangeRateApplied: rateApplied.Round(6),
			RefugeAmount:        refugeAmount.Round(4),
		})
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
			return fmt.Errorf("confirm transaction with new amount: %w", err)
		}
		return nil
	})
	if err != nil {
		return sqlc.Transaction{}, err
	}

	return updated, nil
}

func (s *TransactionService) Delete(ctx context.Context, userID, txID uuid.UUID) error {
	return s.txRunner.WithTx(ctx, func(q sqlc.Querier) error {
		rows, err := q.DeleteTransaction(ctx, sqlc.DeleteTransactionParams{
			ID:     txID,
			UserID: userID,
		})
		if err != nil {
			if isPGErrorCode(err, pgCodeForeignKeyViolation) {
				return fmt.Errorf("%w: cannot delete transaction linked to debt payments", ErrConflict)
			}
			return fmt.Errorf("delete transaction: %w", err)
		}
		if rows == 0 {
			return ErrNotFound
		}
		return nil
	})
}

// resolveRefugeEquivalent returns (rateApplied, refugeAmount, error) for converting
// amount from srcCurrency into refugeCurrency using exact decimal arithmetic.
func resolveRefugeEquivalent(
	ctx context.Context,
	q sqlc.Querier,
	amount decimal.Decimal,
	srcCurrency string,
	refugeCurrency string,
	manualRate decimal.NullDecimal,
) (decimal.Decimal, decimal.Decimal, error) {
	if srcCurrency == refugeCurrency {
		return decimalOne, amount.Round(4), nil
	}

	// If manual rate is provided, check whether an inverse market pair exists in DB
	// (e.g. USD->VES) to interpret conventional quote direction; otherwise treat as direct (src->refuge).
	if manualRate.Valid {
		rate := manualRate.Decimal
		_, directErr := q.GetLatestExchangeRateByPair(ctx, sqlc.GetLatestExchangeRateByPairParams{
			FromCurrency: srcCurrency,
			ToCurrency:   refugeCurrency,
		})
		if directErr == nil {
			return rate.Round(6), amount.Mul(rate).Round(4), nil
		}
		_, inverseErr := q.GetLatestExchangeRateByPair(ctx, sqlc.GetLatestExchangeRateByPairParams{
			FromCurrency: refugeCurrency,
			ToCurrency:   srcCurrency,
		})
		if inverseErr == nil {
			return rate.Round(6), amount.DivRound(rate, 4), nil
		}
		// Default convention when no DB pair exists: direct rate (1 srcCurrency = rate refugeCurrency)
		return rate.Round(6), amount.Mul(rate).Round(4), nil
	}

	// Automatic lookup: direct pair (srcCurrency -> refugeCurrency)
	directRate, err := q.GetLatestExchangeRateByPair(ctx, sqlc.GetLatestExchangeRateByPairParams{
		FromCurrency: srcCurrency,
		ToCurrency:   refugeCurrency,
	})
	if err == nil {
		return directRate.Rate.Round(6), amount.Mul(directRate.Rate).Round(4), nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return decimal.Zero, decimal.Zero, fmt.Errorf("lookup direct exchange rate: %w", err)
	}

	// Automatic lookup: inverse pair (refugeCurrency -> srcCurrency) -> compute 1 / rate using shopspring/decimal
	inverseRate, err := q.GetLatestExchangeRateByPair(ctx, sqlc.GetLatestExchangeRateByPairParams{
		FromCurrency: refugeCurrency,
		ToCurrency:   srcCurrency,
	})
	if err == nil {
		effectiveRate := decimalOne.DivRound(inverseRate.Rate, 6)
		if !effectiveRate.IsPositive() {
			return decimal.Zero, decimal.Zero, validationError("inverse exchange rate underflow for %s/%s", srcCurrency, refugeCurrency)
		}
		return effectiveRate, amount.DivRound(inverseRate.Rate, 4), nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return decimal.Zero, decimal.Zero, fmt.Errorf("lookup inverse exchange rate: %w", err)
	}

	return decimal.Zero, decimal.Zero, validationError(
		"no exchange rate found for %s/%s; register a rate or provide exchange_rate_applied",
		srcCurrency, refugeCurrency,
	)
}

// resolveCrossCurrencyTransfer returns (rateApplied, destinationAmount, error) for a
// transfer between two accounts in different currencies.
func resolveCrossCurrencyTransfer(
	ctx context.Context,
	q sqlc.Querier,
	amount decimal.Decimal,
	fromCurrency string,
	toCurrency string,
	manualRate decimal.NullDecimal,
	manualDestAmount decimal.NullDecimal,
) (decimal.Decimal, decimal.Decimal, error) {
	if manualDestAmount.Valid && manualRate.Valid {
		return manualRate.Decimal.Round(6), manualDestAmount.Decimal.Round(4), nil
	}
	if manualDestAmount.Valid {
		impliedRate := manualDestAmount.Decimal.DivRound(amount, 6)
		if !impliedRate.IsPositive() {
			return decimal.Zero, decimal.Zero, validationError("computed exchange rate must be positive")
		}
		return impliedRate, manualDestAmount.Decimal.Round(4), nil
	}
	if manualRate.Valid {
		return manualRate.Decimal.Round(6), amount.Mul(manualRate.Decimal).Round(4), nil
	}

	// Lookup direct pair (fromCurrency -> toCurrency)
	directRate, err := q.GetLatestExchangeRateByPair(ctx, sqlc.GetLatestExchangeRateByPairParams{
		FromCurrency: fromCurrency,
		ToCurrency:   toCurrency,
	})
	if err == nil {
		return directRate.Rate.Round(6), amount.Mul(directRate.Rate).Round(4), nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return decimal.Zero, decimal.Zero, fmt.Errorf("lookup transfer direct rate: %w", err)
	}

	// Lookup inverse pair (toCurrency -> fromCurrency) -> compute 1 / rate using shopspring/decimal
	inverseRate, err := q.GetLatestExchangeRateByPair(ctx, sqlc.GetLatestExchangeRateByPairParams{
		FromCurrency: toCurrency,
		ToCurrency:   fromCurrency,
	})
	if err == nil {
		effectiveRate := decimalOne.DivRound(inverseRate.Rate, 6)
		if !effectiveRate.IsPositive() {
			return decimal.Zero, decimal.Zero, validationError("inverse exchange rate underflow for transfer %s -> %s", fromCurrency, toCurrency)
		}
		return effectiveRate, amount.DivRound(inverseRate.Rate, 4), nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return decimal.Zero, decimal.Zero, fmt.Errorf("lookup transfer inverse rate: %w", err)
	}

	return decimal.Zero, decimal.Zero, validationError(
		"no exchange rate found for transfer %s -> %s; provide exchange_rate_applied or destination_amount",
		fromCurrency, toCurrency,
	)
}
