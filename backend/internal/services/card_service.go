package services

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/shopspring/decimal"

	"snow/backend/db/sqlc"
)

var (
	validCardTypes = map[string]struct{}{
		"credito":         {},
		"debito":          {},
		"prepago_virtual": {},
	}
	last4Regex = regexp.MustCompile(`^[0-9]{4}$`)
	hundred    = decimal.NewFromInt(100)
)

type CardService struct {
	queries  sqlc.Querier
	txRunner TxRunner
}

type CardSummary struct {
	ID                 uuid.UUID       `json:"id"`
	UserID             uuid.UUID       `json:"user_id"`
	AccountID          uuid.UUID       `json:"account_id"`
	Name               string          `json:"name"`
	Brand              string          `json:"brand"`
	Last4              string          `json:"last4"`
	CardType           string          `json:"card_type"`
	CurrencyCode       string          `json:"currency_code"`
	CreditLimit        decimal.Decimal `json:"credit_limit"`
	UsedAmount         decimal.Decimal `json:"used_amount"`
	AvailableCredit    decimal.Decimal `json:"available_credit"`
	UsagePct           decimal.Decimal `json:"usage_pct"`
	CutoffDay          int16           `json:"cutoff_day"`
	PaymentDueDay      int16           `json:"payment_due_day"`
	NextCutoffDate     string          `json:"next_cutoff_date"`
	NextPaymentDueDate string          `json:"next_payment_due_date"`
	DaysUntilDue       int             `json:"days_until_due"`
	IsActive           bool            `json:"is_active"`
}

type CreateCardInput struct {
	UserID        uuid.UUID
	AccountID     uuid.UUID
	Name          string
	Brand         string
	Last4         string
	CardType      string
	CurrencyCode  string
	CreditLimit   decimal.Decimal
	CutoffDay     int16
	PaymentDueDay int16
}

type UpdateCardInput struct {
	ID            uuid.UUID
	UserID        uuid.UUID
	Name          string
	Brand         string
	Last4         string
	CardType      string
	CreditLimit   decimal.Decimal
	CutoffDay     int16
	PaymentDueDay int16
	IsActive      bool
}

type PayCardInput struct {
	UserID              uuid.UUID
	CardID              uuid.UUID
	FromAccountID       uuid.UUID
	Amount              decimal.Decimal
	ExchangeRateApplied decimal.NullDecimal
	DestinationAmount   decimal.NullDecimal
	PaymentDate         *time.Time
	Notes               string
}

type CreateInstallmentInput struct {
	UserID            uuid.UUID
	CardID            uuid.UUID
	Description       string
	TotalAmount       decimal.Decimal
	InstallmentsTotal int16
	NextDueDate       time.Time
	CreateExpenseTx   bool
	CategoryID        uuid.NullUUID
}

func NewCardService(queries sqlc.Querier, txRunner TxRunner) *CardService {
	return &CardService{
		queries:  queries,
		txRunner: txRunner,
	}
}

// ComputeCardUsage computes exact used_amount, available_credit, and usage_pct using shopspring/decimal.
// For credit cards, spending reduces the linked account balance below 0 (used = max(0, -accountBalance)).
func ComputeCardUsage(cardType string, creditLimit, accountBalance decimal.Decimal) (decimal.Decimal, decimal.Decimal, decimal.Decimal) {
	if cardType != "credito" {
		avail := accountBalance
		if avail.IsNegative() {
			avail = decimal.Zero
		}
		return decimal.Zero, avail.Round(4), decimal.Zero
	}

	used := accountBalance.Neg()
	if used.IsNegative() {
		used = decimal.Zero
	}
	used = used.Round(4)

	available := creditLimit.Sub(used)
	if available.IsNegative() {
		available = decimal.Zero
	}
	available = available.Round(4)

	usagePct := decimal.Zero
	if creditLimit.IsPositive() {
		usagePct = used.Mul(hundred).DivRound(creditLimit, 2)
	}

	return used, available, usagePct
}

// ComputeNextDayOfMonth returns the next occurrence of targetDay (clamped to valid month-end) on or after asOf.
func ComputeNextDayOfMonth(asOf time.Time, targetDay int16) time.Time {
	base := dateOnlyUTC(asOf)
	thisMonth := clampedDate(base.Year(), base.Month(), int(targetDay))
	if !thisMonth.Before(base) {
		return thisMonth
	}
	nextMonth := time.Date(base.Year(), base.Month()+1, 1, 0, 0, 0, 0, time.UTC)
	return clampedDate(nextMonth.Year(), nextMonth.Month(), int(targetDay))
}

func DaysUntilPaymentDue(asOf time.Time, paymentDueDay int16) int {
	base := dateOnlyUTC(asOf)
	due := ComputeNextDayOfMonth(base, paymentDueDay)
	return int(due.Sub(base).Hours() / 24)
}

func ShouldSendCardPaymentReminder(asOf time.Time, paymentDueDay int16, usedAmount decimal.Decimal) (int, bool) {
	if !usedAmount.IsPositive() {
		return 0, false
	}
	days := DaysUntilPaymentDue(asOf, paymentDueDay)
	return days, days == 3 || days == 1
}

func clampedDate(year int, month time.Month, targetDay int) time.Time {
	lastDay := time.Date(year, month+1, 0, 0, 0, 0, 0, time.UTC).Day()
	day := targetDay
	if day < 1 {
		day = 1
	}
	if day > lastDay {
		day = lastDay
	}
	return time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
}

func (s *CardService) Create(ctx context.Context, input CreateCardInput) (CardSummary, error) {
	name := strings.TrimSpace(input.Name)
	brand := strings.TrimSpace(input.Brand)
	last4 := strings.TrimSpace(input.Last4)
	cardType := strings.ToLower(strings.TrimSpace(input.CardType))
	currency := strings.ToUpper(strings.TrimSpace(input.CurrencyCode))

	if name == "" {
		return CardSummary{}, validationError("card name is required")
	}
	if brand == "" {
		return CardSummary{}, validationError("card brand is required")
	}
	if !last4Regex.MatchString(last4) {
		return CardSummary{}, validationError("last4 must be exactly 4 numeric digits")
	}
	if _, ok := validCardTypes[cardType]; !ok {
		return CardSummary{}, validationError("invalid card_type: must be credito, debito, or prepago_virtual")
	}
	if input.AccountID == uuid.Nil {
		return CardSummary{}, validationError("account_id is required")
	}
	if input.CreditLimit.IsNegative() {
		return CardSummary{}, validationError("credit_limit cannot be negative")
	}
	if input.CutoffDay < 1 || input.CutoffDay > 31 {
		return CardSummary{}, validationError("cutoff_day must be between 1 and 31")
	}
	if input.PaymentDueDay < 1 || input.PaymentDueDay > 31 {
		return CardSummary{}, validationError("payment_due_day must be between 1 and 31")
	}

	acc, err := s.queries.GetAccountWithBalance(ctx, sqlc.GetAccountWithBalanceParams{
		ID:     input.AccountID,
		UserID: input.UserID,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return CardSummary{}, validationError("account not found or does not belong to user")
		}
		return CardSummary{}, fmt.Errorf("get card account: %w", err)
	}
	if currency == "" {
		currency = acc.CurrencyCode
	}

	created, err := s.queries.CreateCard(ctx, sqlc.CreateCardParams{
		UserID:        input.UserID,
		AccountID:     acc.ID,
		Name:          name,
		Brand:         brand,
		Last4:         last4,
		CardType:      cardType,
		CurrencyCode:  currency,
		CreditLimit:   input.CreditLimit.Round(4),
		CutoffDay:     input.CutoffDay,
		PaymentDueDay: input.PaymentDueDay,
	})
	if err != nil {
		return CardSummary{}, fmt.Errorf("create card: %w", err)
	}

	return buildCardSummary(created, acc.CurrentBalance, time.Now().UTC()), nil
}

func (s *CardService) List(ctx context.Context, userID uuid.UUID) ([]CardSummary, error) {
	cards, err := s.queries.ListCardsByUser(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("list cards: %w", err)
	}
	accounts, err := s.queries.ListAccountsWithBalanceByUser(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("list accounts for cards: %w", err)
	}

	balMap := make(map[uuid.UUID]decimal.Decimal, len(accounts))
	for _, a := range accounts {
		balMap[a.ID] = a.CurrentBalance
	}

	now := time.Now().UTC()
	out := make([]CardSummary, 0, len(cards))
	for _, c := range cards {
		out = append(out, buildCardSummary(c, balMap[c.AccountID], now))
	}
	return out, nil
}

func (s *CardService) Update(ctx context.Context, input UpdateCardInput) (CardSummary, error) {
	name := strings.TrimSpace(input.Name)
	brand := strings.TrimSpace(input.Brand)
	last4 := strings.TrimSpace(input.Last4)
	cardType := strings.ToLower(strings.TrimSpace(input.CardType))

	if name == "" || brand == "" || !last4Regex.MatchString(last4) {
		return CardSummary{}, validationError("name, brand, and 4-digit last4 are required")
	}
	if _, ok := validCardTypes[cardType]; !ok {
		return CardSummary{}, validationError("invalid card_type")
	}
	if input.CreditLimit.IsNegative() {
		return CardSummary{}, validationError("credit_limit cannot be negative")
	}
	if input.CutoffDay < 1 || input.CutoffDay > 31 || input.PaymentDueDay < 1 || input.PaymentDueDay > 31 {
		return CardSummary{}, validationError("cutoff_day and payment_due_day must be between 1 and 31")
	}

	updated, err := s.queries.UpdateCard(ctx, sqlc.UpdateCardParams{
		ID:            input.ID,
		UserID:        input.UserID,
		Name:          name,
		Brand:         brand,
		Last4:         last4,
		CardType:      cardType,
		CreditLimit:   input.CreditLimit.Round(4),
		CutoffDay:     input.CutoffDay,
		PaymentDueDay: input.PaymentDueDay,
		IsActive:      input.IsActive,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return CardSummary{}, ErrNotFound
		}
		return CardSummary{}, fmt.Errorf("update card: %w", err)
	}

	acc, err := s.queries.GetAccountWithBalance(ctx, sqlc.GetAccountWithBalanceParams{
		ID:     updated.AccountID,
		UserID: input.UserID,
	})
	if err != nil {
		return CardSummary{}, fmt.Errorf("get card account balance: %w", err)
	}
	return buildCardSummary(updated, acc.CurrentBalance, time.Now().UTC()), nil
}

func (s *CardService) Delete(ctx context.Context, userID, cardID uuid.UUID) error {
	rows, err := s.queries.DeleteCard(ctx, sqlc.DeleteCardParams{
		ID:     cardID,
		UserID: userID,
	})
	if err != nil {
		return fmt.Errorf("delete card: %w", err)
	}
	if rows == 0 {
		return ErrNotFound
	}
	return nil
}

// PayCard executes an ACID transfer from fromAccountID into the card's linked account,
// supporting both same-currency and cross-currency payments with exchange_rate_applied.
func (s *CardService) PayCard(ctx context.Context, input PayCardInput) (sqlc.Transaction, error) {
	if input.CardID == uuid.Nil || input.FromAccountID == uuid.Nil {
		return sqlc.Transaction{}, validationError("card_id and from_account_id are required")
	}
	if !input.Amount.IsPositive() {
		return sqlc.Transaction{}, validationError("amount must be strictly greater than zero")
	}
	if input.ExchangeRateApplied.Valid && !input.ExchangeRateApplied.Decimal.IsPositive() {
		return sqlc.Transaction{}, validationError("exchange_rate_applied must be strictly greater than zero")
	}

	payDate := time.Now().UTC()
	if input.PaymentDate != nil && !input.PaymentDate.IsZero() {
		payDate = input.PaymentDate.UTC()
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

		card, err := q.GetCardByID(ctx, sqlc.GetCardByIDParams{
			ID:     input.CardID,
			UserID: input.UserID,
		})
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
			return fmt.Errorf("get card: %w", err)
		}

		if card.AccountID == input.FromAccountID {
			return validationError("cannot pay card from its own linked account")
		}

		fromAcc, err := q.GetAccountByID(ctx, sqlc.GetAccountByIDParams{
			ID:     input.FromAccountID,
			UserID: input.UserID,
		})
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return validationError("source account not found or does not belong to user")
			}
			return fmt.Errorf("get source account: %w", err)
		}

		cardAcc, err := q.GetAccountByID(ctx, sqlc.GetAccountByIDParams{
			ID:     card.AccountID,
			UserID: input.UserID,
		})
		if err != nil {
			return fmt.Errorf("get card account: %w", err)
		}

		var (
			destAmount   decimal.Decimal
			rateApplied  decimal.Decimal
			refugeAmount decimal.Decimal
		)
		refugeCurrency := user.DefaultCurrency

		if fromAcc.CurrencyCode == cardAcc.CurrencyCode {
			destAmount = input.Amount.Round(4)
			rateApplied, refugeAmount, err = resolveRefugeEquivalent(
				ctx, q, input.Amount, fromAcc.CurrencyCode, refugeCurrency, input.ExchangeRateApplied,
			)
			if err != nil {
				return err
			}
		} else {
			rateApplied, destAmount, err = resolveCrossCurrencyTransfer(
				ctx,
				q,
				input.Amount,
				fromAcc.CurrencyCode,
				cardAcc.CurrencyCode,
				input.ExchangeRateApplied,
				input.DestinationAmount,
			)
			if err != nil {
				return err
			}

			if fromAcc.CurrencyCode == refugeCurrency {
				refugeAmount = input.Amount.Round(4)
			} else if cardAcc.CurrencyCode == refugeCurrency {
				refugeAmount = destAmount.Round(4)
			} else {
				_, refugeAmount, err = resolveRefugeEquivalent(ctx, q, input.Amount, fromAcc.CurrencyCode, refugeCurrency, decimal.NullDecimal{})
				if err != nil {
					return err
				}
			}
		}

		notes := strings.TrimSpace(input.Notes)
		if notes == "" {
			notes = fmt.Sprintf("Pago tarjeta %s •••• %s", card.Name, card.Last4)
		}

		created, err = q.CreateTransaction(ctx, sqlc.CreateTransactionParams{
			UserID:                  input.UserID,
			Type:                    "transferencia",
			AccountID:               fromAcc.ID,
			DestinationAccountID:    uuid.NullUUID{UUID: cardAcc.ID, Valid: true},
			Amount:                  input.Amount.Round(4),
			CurrencyCode:            fromAcc.CurrencyCode,
			DestinationAmount:       decimal.NullDecimal{Decimal: destAmount.Round(4), Valid: true},
			DestinationCurrencyCode: pgtype.Text{String: cardAcc.CurrencyCode, Valid: true},
			ExchangeRateApplied:     rateApplied.Round(6),
			RefugeAmount:            refugeAmount.Round(4),
			RefugeCurrencyCode:      refugeCurrency,
			Status:                  "confirmado",
			Origin:                  "web",
			TransactionDate:         pgtype.Timestamptz{Time: payDate, Valid: true},
			Notes:                   notes,
		})
		if err != nil {
			return fmt.Errorf("create card payment transfer: %w", err)
		}
		return nil
	})
	if err != nil {
		return sqlc.Transaction{}, err
	}

	return created, nil
}

func (s *CardService) CreateInstallment(ctx context.Context, input CreateInstallmentInput) (sqlc.CardInstallment, error) {
	desc := strings.TrimSpace(input.Description)
	if desc == "" {
		return sqlc.CardInstallment{}, validationError("description is required")
	}
	if input.CardID == uuid.Nil {
		return sqlc.CardInstallment{}, validationError("card_id is required")
	}
	if !input.TotalAmount.IsPositive() {
		return sqlc.CardInstallment{}, validationError("total_amount must be strictly greater than zero")
	}
	if input.InstallmentsTotal < 2 {
		return sqlc.CardInstallment{}, validationError("installments_total must be at least 2")
	}
	if input.NextDueDate.IsZero() {
		return sqlc.CardInstallment{}, validationError("next_due_date is required")
	}

	installmentAmount := input.TotalAmount.DivRound(decimal.NewFromInt(int64(input.InstallmentsTotal)), 4)

	var created sqlc.CardInstallment
	err := s.txRunner.WithTx(ctx, func(q sqlc.Querier) error {
		card, err := q.GetCardByID(ctx, sqlc.GetCardByIDParams{
			ID:     input.CardID,
			UserID: input.UserID,
		})
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
			return fmt.Errorf("get card: %w", err)
		}

		var txID uuid.NullUUID
		if input.CreateExpenseTx {
			user, err := q.GetUserByID(ctx, input.UserID)
			if err != nil {
				return fmt.Errorf("get user: %w", err)
			}
			rateApplied, refugeAmount, err := resolveRefugeEquivalent(
				ctx, q, input.TotalAmount, card.CurrencyCode, user.DefaultCurrency, decimal.NullDecimal{},
			)
			if err != nil {
				return err
			}
			tx, err := q.CreateTransaction(ctx, sqlc.CreateTransactionParams{
				UserID:              input.UserID,
				Type:                "gasto",
				AccountID:           card.AccountID,
				CategoryID:          input.CategoryID,
				Amount:              input.TotalAmount.Round(4),
				CurrencyCode:        card.CurrencyCode,
				ExchangeRateApplied: rateApplied.Round(6),
				RefugeAmount:        refugeAmount.Round(4),
				RefugeCurrencyCode:  user.DefaultCurrency,
				Status:              "confirmado",
				Origin:              "web",
				TransactionDate:     pgtype.Timestamptz{Time: time.Now().UTC(), Valid: true},
				Notes:               fmt.Sprintf("Compra en %d cuotas: %s", input.InstallmentsTotal, desc),
			})
			if err != nil {
				return fmt.Errorf("create installment expense transaction: %w", err)
			}
			txID = uuid.NullUUID{UUID: tx.ID, Valid: true}
		}

		created, err = q.CreateCardInstallment(ctx, sqlc.CreateCardInstallmentParams{
			UserID:            input.UserID,
			CardID:            card.ID,
			TransactionID:     txID,
			Description:       desc,
			TotalAmount:       input.TotalAmount.Round(4),
			InstallmentsTotal: input.InstallmentsTotal,
			InstallmentsPaid:  0,
			InstallmentAmount: installmentAmount,
			NextDueDate:       pgtype.Date{Time: dateOnlyUTC(input.NextDueDate), Valid: true},
			Status:            "activa",
		})
		if err != nil {
			return fmt.Errorf("create card installment: %w", err)
		}
		return nil
	})
	if err != nil {
		return sqlc.CardInstallment{}, err
	}

	return created, nil
}

func (s *CardService) ListInstallments(ctx context.Context, userID uuid.UUID) ([]sqlc.CardInstallment, error) {
	items, err := s.queries.ListCardInstallmentsByUser(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("list card installments: %w", err)
	}
	return items, nil
}

func (s *CardService) DeleteInstallment(ctx context.Context, userID, id uuid.UUID) error {
	rows, err := s.queries.DeleteCardInstallment(ctx, sqlc.DeleteCardInstallmentParams{
		ID:     id,
		UserID: userID,
	})
	if err != nil {
		return fmt.Errorf("delete card installment: %w", err)
	}
	if rows == 0 {
		return ErrNotFound
	}
	return nil
}

func buildCardSummary(c sqlc.Card, accountBalance decimal.Decimal, now time.Time) CardSummary {
	used, avail, pct := ComputeCardUsage(c.CardType, c.CreditLimit, accountBalance)
	nextCutoff := ComputeNextDayOfMonth(now, c.CutoffDay)
	nextDue := ComputeNextDayOfMonth(now, c.PaymentDueDay)
	daysUntilDue := DaysUntilPaymentDue(now, c.PaymentDueDay)

	return CardSummary{
		ID:                 c.ID,
		UserID:             c.UserID,
		AccountID:          c.AccountID,
		Name:               c.Name,
		Brand:              c.Brand,
		Last4:              c.Last4,
		CardType:           c.CardType,
		CurrencyCode:       c.CurrencyCode,
		CreditLimit:        c.CreditLimit,
		UsedAmount:         used,
		AvailableCredit:    avail,
		UsagePct:           pct,
		CutoffDay:          c.CutoffDay,
		PaymentDueDay:      c.PaymentDueDay,
		NextCutoffDate:     nextCutoff.Format("2006-01-02"),
		NextPaymentDueDate: nextDue.Format("2006-01-02"),
		DaysUntilDue:       daysUntilDue,
		IsActive:           c.IsActive,
	}
}
