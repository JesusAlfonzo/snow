package services

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/shopspring/decimal"

	"snow/backend/db/sqlc"
)

// phase3Ledger extends inMemoryLedger with transactional debts, debt_payments, and subscriptions.
type phase3Ledger struct {
	*inMemoryLedger
	debts         map[uuid.UUID]sqlc.Debt
	debtPayments  map[uuid.UUID]sqlc.DebtPayment
	subscriptions map[uuid.UUID]sqlc.Subscription
}

func newPhase3Ledger() *phase3Ledger {
	return &phase3Ledger{
		inMemoryLedger: newInMemoryLedger(),
		debts:          make(map[uuid.UUID]sqlc.Debt),
		debtPayments:   make(map[uuid.UUID]sqlc.DebtPayment),
		subscriptions:  make(map[uuid.UUID]sqlc.Subscription),
	}
}

func (l *phase3Ledger) WithTx(ctx context.Context, fn func(q sqlc.Querier) error) error {
	txSnap := make(map[uuid.UUID]sqlc.Transaction, len(l.transactions))
	for k, v := range l.transactions {
		txSnap[k] = v
	}
	debtSnap := make(map[uuid.UUID]sqlc.Debt, len(l.debts))
	for k, v := range l.debts {
		debtSnap[k] = v
	}
	paySnap := make(map[uuid.UUID]sqlc.DebtPayment, len(l.debtPayments))
	for k, v := range l.debtPayments {
		paySnap[k] = v
	}
	subSnap := make(map[uuid.UUID]sqlc.Subscription, len(l.subscriptions))
	for k, v := range l.subscriptions {
		subSnap[k] = v
	}

	if err := fn(l); err != nil {
		l.transactions = txSnap
		l.debts = debtSnap
		l.debtPayments = paySnap
		l.subscriptions = subSnap
		l.rollbacks++
		return err
	}

	l.commits++
	return nil
}

func (l *phase3Ledger) CreateDebt(_ context.Context, arg sqlc.CreateDebtParams) (sqlc.Debt, error) {
	d := sqlc.Debt{
		ID:             uuid.New(),
		UserID:         arg.UserID,
		Direction:      arg.Direction,
		Counterparty:   arg.Counterparty,
		OriginalAmount: arg.OriginalAmount,
		CurrencyCode:   arg.CurrencyCode,
		IssuedAt:       arg.IssuedAt,
		DueAt:          arg.DueAt,
		Status:         "abierta",
		Notes:          arg.Notes,
	}
	l.debts[d.ID] = d
	return d, nil
}

func (l *phase3Ledger) GetDebtByID(_ context.Context, arg sqlc.GetDebtByIDParams) (sqlc.Debt, error) {
	d, ok := l.debts[arg.ID]
	if !ok || d.UserID != arg.UserID {
		return sqlc.Debt{}, pgx.ErrNoRows
	}
	return d, nil
}

func (l *phase3Ledger) UpdateDebtStatus(_ context.Context, arg sqlc.UpdateDebtStatusParams) (sqlc.Debt, error) {
	d, ok := l.debts[arg.ID]
	if !ok || d.UserID != arg.UserID {
		return sqlc.Debt{}, pgx.ErrNoRows
	}
	d.Status = arg.Status
	l.debts[d.ID] = d
	return d, nil
}

func (l *phase3Ledger) CreateDebtPayment(_ context.Context, arg sqlc.CreateDebtPaymentParams) (sqlc.DebtPayment, error) {
	dp := sqlc.DebtPayment{
		ID:                   uuid.New(),
		DebtID:               arg.DebtID,
		TransactionID:        arg.TransactionID,
		AmountInDebtCurrency: arg.AmountInDebtCurrency,
		ExchangeRateApplied:  arg.ExchangeRateApplied,
	}
	l.debtPayments[dp.ID] = dp
	return dp, nil
}

func (l *phase3Ledger) SumDebtPayments(_ context.Context, debtID uuid.UUID) (decimal.Decimal, error) {
	total := decimal.Zero
	for _, dp := range l.debtPayments {
		if dp.DebtID == debtID {
			total = total.Add(dp.AmountInDebtCurrency)
		}
	}
	return total, nil
}

func (l *phase3Ledger) CreateSubscription(_ context.Context, arg sqlc.CreateSubscriptionParams) (sqlc.Subscription, error) {
	sub := sqlc.Subscription{
		ID:             uuid.New(),
		UserID:         arg.UserID,
		Name:           arg.Name,
		ExpectedAmount: arg.ExpectedAmount,
		CurrencyCode:   arg.CurrencyCode,
		AccountID:      arg.AccountID,
		CategoryID:     arg.CategoryID,
		Frequency:      arg.Frequency,
		BillingDay:     arg.BillingDay,
		NextRunAt:      arg.NextRunAt,
		Status:         arg.Status,
	}
	l.subscriptions[sub.ID] = sub
	return sub, nil
}

func (l *phase3Ledger) ListDueSubscriptions(_ context.Context, nextRunAt pgtype.Date) ([]sqlc.Subscription, error) {
	var due []sqlc.Subscription
	cutoff := dateOnlyUTC(nextRunAt.Time)
	for _, sub := range l.subscriptions {
		if sub.Status == "activa" && !dateOnlyUTC(sub.NextRunAt.Time).After(cutoff) {
			due = append(due, sub)
		}
	}
	return due, nil
}

func (l *phase3Ledger) AdvanceSubscriptionNextRun(_ context.Context, arg sqlc.AdvanceSubscriptionNextRunParams) (sqlc.Subscription, error) {
	sub, ok := l.subscriptions[arg.ID]
	if !ok || sub.Status != "activa" || !dateOnlyUTC(sub.NextRunAt.Time).Equal(dateOnlyUTC(arg.NextRunAt.Time)) {
		return sqlc.Subscription{}, pgx.ErrNoRows
	}
	sub.NextRunAt = arg.NextRunAt_2
	l.subscriptions[sub.ID] = sub
	return sub, nil
}

func TestDebtService_PartialSameCurrency_FullCrossCurrency_AndOverpaymentBlock(t *testing.T) {
	ledger := newPhase3Ledger()
	userID := uuid.New()
	otherUserID := uuid.New()
	usdAcc := uuid.New()
	vesAcc := uuid.New()

	ledger.users[userID] = sqlc.User{ID: userID, Email: "debt@test.com", DefaultCurrency: "USD"}
	ledger.users[otherUserID] = sqlc.User{ID: otherUserID, Email: "other@test.com", DefaultCurrency: "USD"}
	ledger.accounts[usdAcc] = sqlc.Account{ID: usdAcc, UserID: userID, Name: "USD Bank", Type: "banco", CurrencyCode: "USD", InitialBalance: mustDecimal(t, "500.0000")}
	ledger.accounts[vesAcc] = sqlc.Account{ID: vesAcc, UserID: userID, Name: "VES Bank", Type: "banco", CurrencyCode: "VES", InitialBalance: mustDecimal(t, "10000.0000")}
	ledger.rates = append(ledger.rates, sqlc.ExchangeRate{
		ID:           uuid.New(),
		FromCurrency: "USD",
		ToCurrency:   "VES",
		Rate:         mustDecimal(t, "54.500000"),
		Source:       "BCV",
	})

	svc := NewDebtService(ledger, ledger)
	ctx := context.Background()

	// Create debt of 100.0000 USD (por_pagar)
	debt, err := svc.Create(ctx, CreateDebtInput{
		UserID:         userID,
		Direction:      "por_pagar",
		Counterparty:   "Juan Pérez",
		OriginalAmount: mustDecimal(t, "100.0000"),
		CurrencyCode:   "USD",
	})
	if err != nil {
		t.Fatalf("unexpected error creating debt: %v", err)
	}

	// 1. Partial payment in same currency (40.0000 USD)
	res1, err := svc.RegisterPayment(ctx, RegisterDebtPaymentInput{
		UserID:        userID,
		DebtID:        debt.ID,
		AccountID:     usdAcc,
		PaymentAmount: mustDecimal(t, "40.0000"),
	})
	if err != nil {
		t.Fatalf("unexpected error registering partial USD payment: %v", err)
	}
	if res1.Debt.Status != "abierta" {
		t.Fatalf("expected debt to remain abierta after partial payment, got %s", res1.Debt.Status)
	}
	if !res1.PaidAmount.Equal(mustDecimal(t, "40.0000")) || !res1.RemainingAmount.Equal(mustDecimal(t, "60.0000")) {
		t.Fatalf("expected paid=40.0000 remaining=60.0000, got paid=%s remaining=%s", res1.PaidAmount.StringFixed(4), res1.RemainingAmount.StringFixed(4))
	}
	if res1.Transaction.Type != "gasto" || res1.Transaction.CurrencyCode != "USD" {
		t.Fatalf("expected gasto transaction in USD, got %s %s", res1.Transaction.Type, res1.Transaction.CurrencyCode)
	}
	if got := ledger.currentBalance(usdAcc); !got.Equal(mustDecimal(t, "460.0000")) {
		t.Fatalf("expected USD balance 460.0000, got %s", got.StringFixed(4))
	}

	// 2. Overpayment attempt MUST be blocked and rolled back (trying to pay 60.0001 USD when remaining is 60.0000 USD)
	_, err = svc.RegisterPayment(ctx, RegisterDebtPaymentInput{
		UserID:        userID,
		DebtID:        debt.ID,
		AccountID:     usdAcc,
		PaymentAmount: mustDecimal(t, "60.0001"),
	})
	if !errors.Is(err, ErrValidation) {
		t.Fatalf("expected ErrValidation on overpayment, got %v", err)
	}
	if ledger.rollbacks != 1 {
		t.Fatalf("expected 1 rollback after overpayment block, got %d", ledger.rollbacks)
	}
	if len(ledger.transactions) != 1 || len(ledger.debtPayments) != 1 {
		t.Fatalf("overpayment rollback failed: tx=%d payments=%d", len(ledger.transactions), len(ledger.debtPayments))
	}

	// 3. Another user MUST NOT be able to pay/modify this debt
	_, err = svc.RegisterPayment(ctx, RegisterDebtPaymentInput{
		UserID:        otherUserID,
		DebtID:        debt.ID,
		AccountID:     usdAcc,
		PaymentAmount: mustDecimal(t, "10.0000"),
	})
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound when another user attempts to pay debt, got %v", err)
	}

	// 4. Full remaining payment in cross-currency (VES -> USD): 3270.0000 VES / 54.50 = 60.0000 USD
	res2, err := svc.RegisterPayment(ctx, RegisterDebtPaymentInput{
		UserID:        userID,
		DebtID:        debt.ID,
		AccountID:     vesAcc,
		PaymentAmount: mustDecimal(t, "3270.0000"),
	})
	if err != nil {
		t.Fatalf("unexpected error registering cross-currency VES payment: %v", err)
	}
	if res2.Debt.Status != "pagada" {
		t.Fatalf("expected debt status pagada after full cross-currency payment, got %s", res2.Debt.Status)
	}
	if !res2.Payment.AmountInDebtCurrency.Equal(mustDecimal(t, "60.0000")) {
		t.Fatalf("expected amount_in_debt_currency 60.0000 USD, got %s", res2.Payment.AmountInDebtCurrency.StringFixed(4))
	}
	if !res2.Payment.ExchangeRateApplied.Equal(mustDecimal(t, "0.018349")) {
		t.Fatalf("expected inverse exchange_rate_applied 0.018349 (1/54.50), got %s", res2.Payment.ExchangeRateApplied.StringFixed(6))
	}
	if !res2.PaidAmount.Equal(mustDecimal(t, "100.0000")) || !res2.RemainingAmount.Equal(decimal.Zero) {
		t.Fatalf("expected paid=100.0000 remaining=0, got paid=%s remaining=%s", res2.PaidAmount.StringFixed(4), res2.RemainingAmount.StringFixed(4))
	}
	if res2.Transaction.CurrencyCode != "VES" || !res2.Transaction.Amount.Equal(mustDecimal(t, "3270.0000")) {
		t.Fatalf("expected underlying tx 3270.0000 VES, got %s %s", res2.Transaction.Amount.StringFixed(4), res2.Transaction.CurrencyCode)
	}
	if !res2.Transaction.RefugeAmount.Equal(mustDecimal(t, "60.0000")) {
		t.Fatalf("expected refuge_amount 60.0000 USD, got %s", res2.Transaction.RefugeAmount.StringFixed(4))
	}
	if got := ledger.currentBalance(vesAcc); !got.Equal(mustDecimal(t, "6730.0000")) {
		t.Fatalf("expected VES balance 6730.0000, got %s", got.StringFixed(4))
	}
}

func TestSubscriptionService_IdempotentDailyProcessing(t *testing.T) {
	ledger := newPhase3Ledger()
	userID := uuid.New()
	usdAcc := uuid.New()

	ledger.users[userID] = sqlc.User{ID: userID, Email: "sub@test.com", DefaultCurrency: "USD"}
	ledger.accounts[usdAcc] = sqlc.Account{ID: usdAcc, UserID: userID, Name: "Card USD", Type: "tarjeta_virtual", CurrencyCode: "USD", InitialBalance: mustDecimal(t, "200.0000")}

	svc := NewSubscriptionService(ledger, ledger)
	ctx := context.Background()

	runDay := time.Date(2026, 12, 18, 0, 0, 0, 0, time.UTC)
	sub, err := svc.Create(ctx, CreateSubscriptionInput{
		UserID:         userID,
		Name:           "Netflix",
		ExpectedAmount: mustDecimal(t, "15.9900"),
		CurrencyCode:   "USD",
		AccountID:      usdAcc,
		Frequency:      "mensual",
		BillingDay:     18,
		NextRunAt:      runDay,
		Status:         "activa",
	})
	if err != nil {
		t.Fatalf("unexpected error creating subscription: %v", err)
	}

	// First run on 2026-12-18: creates exactly 1 'pendiente' transaction and advances next_run_at to 2027-01-18
	count1, err := svc.ProcessDueSubscriptions(ctx, runDay)
	if err != nil {
		t.Fatalf("unexpected error on first ProcessDueSubscriptions: %v", err)
	}
	if count1 != 1 {
		t.Fatalf("expected 1 processed subscription on first run, got %d", count1)
	}
	if len(ledger.transactions) != 1 {
		t.Fatalf("expected 1 pending transaction created, got %d", len(ledger.transactions))
	}

	for _, tx := range ledger.transactions {
		if tx.Status != "pendiente" {
			t.Fatalf("expected transaction status pendiente, got %s", tx.Status)
		}
		if tx.Origin != "suscripcion" {
			t.Fatalf("expected transaction origin suscripcion, got %s", tx.Origin)
		}
		if !tx.Amount.Equal(mustDecimal(t, "15.9900")) {
			t.Fatalf("expected amount 15.9900, got %s", tx.Amount.StringFixed(4))
		}
	}

	// Real account balance MUST remain untouched (200.0000) because the transaction is 'pendiente'
	if got := ledger.currentBalance(usdAcc); !got.Equal(mustDecimal(t, "200.0000")) {
		t.Fatalf("pending subscription transaction must not alter real balance: expected 200.0000, got %s", got.StringFixed(4))
	}

	updatedSub := ledger.subscriptions[sub.ID]
	expectedNext := time.Date(2027, 1, 18, 0, 0, 0, 0, time.UTC)
	if !dateOnlyUTC(updatedSub.NextRunAt.Time).Equal(expectedNext) {
		t.Fatalf("expected next_run_at %s, got %s", expectedNext.Format("2006-01-02"), updatedSub.NextRunAt.Time.Format("2006-01-02"))
	}

	// Second run on the SAME day: MUST be idempotent and create 0 duplicate transactions
	count2, err := svc.ProcessDueSubscriptions(ctx, runDay)
	if err != nil {
		t.Fatalf("unexpected error on second ProcessDueSubscriptions: %v", err)
	}
	if count2 != 0 {
		t.Fatalf("expected 0 processed subscriptions on duplicate same-day run, got %d", count2)
	}
	if len(ledger.transactions) != 1 {
		t.Fatalf("expected still 1 transaction after duplicate run, got %d", len(ledger.transactions))
	}
}

func TestComputeNextRunDate_MonthEndClamping(t *testing.T) {
	jan31 := time.Date(2026, 1, 31, 0, 0, 0, 0, time.UTC)
	got := ComputeNextRunDate(jan31, "mensual", 31)
	want := time.Date(2026, 2, 28, 0, 0, 0, 0, time.UTC)
	if !got.Equal(want) {
		t.Fatalf("expected %s, got %s", want.Format("2006-01-02"), got.Format("2006-01-02"))
	}
}
