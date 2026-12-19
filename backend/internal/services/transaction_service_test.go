package services

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/shopspring/decimal"

	"snow/backend/db/sqlc"
)

// inMemoryLedger simulates an ACID PostgreSQL store for unit-testing TransactionService,
// including full rollback semantics on error and live confirmed-balance computation.
type inMemoryLedger struct {
	sqlc.Querier

	users        map[uuid.UUID]sqlc.User
	accounts     map[uuid.UUID]sqlc.Account
	categories   map[uuid.UUID]sqlc.Category
	rates        []sqlc.ExchangeRate
	transactions map[uuid.UUID]sqlc.Transaction

	commits   int
	rollbacks int
}

func newInMemoryLedger() *inMemoryLedger {
	return &inMemoryLedger{
		users:        make(map[uuid.UUID]sqlc.User),
		accounts:     make(map[uuid.UUID]sqlc.Account),
		categories:   make(map[uuid.UUID]sqlc.Category),
		transactions: make(map[uuid.UUID]sqlc.Transaction),
	}
}

func (l *inMemoryLedger) WithTx(ctx context.Context, fn func(q sqlc.Querier) error) error {
	// Snapshot transactions before running tx
	snapshot := make(map[uuid.UUID]sqlc.Transaction, len(l.transactions))
	for k, v := range l.transactions {
		snapshot[k] = v
	}

	if err := fn(l); err != nil {
		// Rollback to pre-transaction snapshot
		l.transactions = snapshot
		l.rollbacks++
		return err
	}

	l.commits++
	return nil
}

func (l *inMemoryLedger) GetUserByID(_ context.Context, id uuid.UUID) (sqlc.User, error) {
	u, ok := l.users[id]
	if !ok {
		return sqlc.User{}, pgx.ErrNoRows
	}
	return u, nil
}

func (l *inMemoryLedger) GetAccountByID(_ context.Context, arg sqlc.GetAccountByIDParams) (sqlc.Account, error) {
	acc, ok := l.accounts[arg.ID]
	if !ok || acc.UserID != arg.UserID {
		return sqlc.Account{}, pgx.ErrNoRows
	}
	return acc, nil
}

func (l *inMemoryLedger) GetCategoryByID(_ context.Context, arg sqlc.GetCategoryByIDParams) (sqlc.Category, error) {
	cat, ok := l.categories[arg.ID]
	if !ok || cat.UserID != arg.UserID {
		return sqlc.Category{}, pgx.ErrNoRows
	}
	return cat, nil
}

func (l *inMemoryLedger) GetLatestExchangeRateByPair(_ context.Context, arg sqlc.GetLatestExchangeRateByPairParams) (sqlc.ExchangeRate, error) {
	for i := len(l.rates) - 1; i >= 0; i-- {
		r := l.rates[i]
		if r.FromCurrency == arg.FromCurrency && r.ToCurrency == arg.ToCurrency {
			return r, nil
		}
	}
	return sqlc.ExchangeRate{}, pgx.ErrNoRows
}

func (l *inMemoryLedger) CreateTransaction(_ context.Context, arg sqlc.CreateTransactionParams) (sqlc.Transaction, error) {
	tx := sqlc.Transaction{
		ID:                      uuid.New(),
		UserID:                  arg.UserID,
		Type:                    arg.Type,
		AccountID:               arg.AccountID,
		DestinationAccountID:    arg.DestinationAccountID,
		CategoryID:              arg.CategoryID,
		Amount:                  arg.Amount,
		CurrencyCode:            arg.CurrencyCode,
		DestinationAmount:       arg.DestinationAmount,
		DestinationCurrencyCode: arg.DestinationCurrencyCode,
		ExchangeRateApplied:     arg.ExchangeRateApplied,
		RefugeAmount:            arg.RefugeAmount,
		RefugeCurrencyCode:      arg.RefugeCurrencyCode,
		Status:                  arg.Status,
		Origin:                  arg.Origin,
		TransactionDate:         arg.TransactionDate,
		Notes:                   arg.Notes,
	}
	l.transactions[tx.ID] = tx
	return tx, nil
}

func (l *inMemoryLedger) UpdateTransactionStatus(_ context.Context, arg sqlc.UpdateTransactionStatusParams) (sqlc.Transaction, error) {
	tx, ok := l.transactions[arg.ID]
	if !ok || tx.UserID != arg.UserID {
		return sqlc.Transaction{}, pgx.ErrNoRows
	}
	tx.Status = arg.Status
	l.transactions[arg.ID] = tx
	return tx, nil
}

func (l *inMemoryLedger) currentBalance(accountID uuid.UUID) decimal.Decimal {
	acc := l.accounts[accountID]
	balTxs := make([]BalanceTransaction, 0, len(l.transactions))
	for _, t := range l.transactions {
		if t.UserID != acc.UserID {
			continue
		}
		balTxs = append(balTxs, BalanceTransaction{
			Type:                 t.Type,
			Status:               t.Status,
			AccountID:            t.AccountID,
			DestinationAccountID: t.DestinationAccountID,
			Amount:               t.Amount,
			DestinationAmount:    t.DestinationAmount,
		})
	}
	return CalculateAccountBalance(acc.InitialBalance, accountID, balTxs)
}

func TestTransactionService_IncomeExpenseAndRefugePrecision(t *testing.T) {
	ledger := newInMemoryLedger()
	userID := uuid.New()
	usdAccountID := uuid.New()
	vesAccountID := uuid.New()
	incomeCatID := uuid.New()
	expenseCatID := uuid.New()

	ledger.users[userID] = sqlc.User{ID: userID, Email: "a@b.com", DefaultCurrency: "USD"}
	ledger.accounts[usdAccountID] = sqlc.Account{
		ID:             usdAccountID,
		UserID:         userID,
		Name:           "Zelle USD",
		Type:           "banco",
		CurrencyCode:   "USD",
		InitialBalance: mustDecimal(t, "100.0000"),
	}
	ledger.accounts[vesAccountID] = sqlc.Account{
		ID:             vesAccountID,
		UserID:         userID,
		Name:           "Banesco VES",
		Type:           "banco",
		CurrencyCode:   "VES",
		InitialBalance: mustDecimal(t, "1000.0000"),
	}
	ledger.categories[incomeCatID] = sqlc.Category{ID: incomeCatID, UserID: userID, Name: "Freelance", Type: "ingreso"}
	ledger.categories[expenseCatID] = sqlc.Category{ID: expenseCatID, UserID: userID, Name: "Comida", Type: "gasto"}
	ledger.rates = append(ledger.rates, sqlc.ExchangeRate{
		ID:           uuid.New(),
		FromCurrency: "USD",
		ToCurrency:   "VES",
		Rate:         mustDecimal(t, "54.500000"),
		Source:       "BCV",
	})

	svc := NewTransactionService(ledger, ledger)
	ctx := context.Background()

	// 1. Income in USD (same as refuge currency)
	inc, err := svc.Create(ctx, CreateTransactionInput{
		UserID:     userID,
		Type:       "ingreso",
		AccountID:  usdAccountID,
		CategoryID: uuid.NullUUID{UUID: incomeCatID, Valid: true},
		Amount:     mustDecimal(t, "250.1250"),
		Notes:      "Pago cliente",
	})
	if err != nil {
		t.Fatalf("unexpected error creating income: %v", err)
	}
	if inc.Status != "confirmado" {
		t.Fatalf("expected default status confirmado, got %s", inc.Status)
	}
	if !inc.ExchangeRateApplied.Equal(mustDecimal(t, "1.000000")) {
		t.Fatalf("expected rate 1, got %s", inc.ExchangeRateApplied.String())
	}
	if !inc.RefugeAmount.Equal(mustDecimal(t, "250.1250")) {
		t.Fatalf("expected refuge_amount 250.1250, got %s", inc.RefugeAmount.String())
	}
	if got := ledger.currentBalance(usdAccountID); !got.Equal(mustDecimal(t, "350.1250")) {
		t.Fatalf("expected USD balance 350.1250, got %s", got.StringFixed(4))
	}

	// 2. Expense in VES -> automatically resolves inverse USD->VES rate (54.50) and computes exact USD refuge_amount
	// 272.5000 VES / 54.500000 = 5.0000 USD
	exp, err := svc.Create(ctx, CreateTransactionInput{
		UserID:     userID,
		Type:       "gasto",
		AccountID:  vesAccountID,
		CategoryID: uuid.NullUUID{UUID: expenseCatID, Valid: true},
		Amount:     mustDecimal(t, "272.5000"),
	})
	if err != nil {
		t.Fatalf("unexpected error creating VES expense: %v", err)
	}
	if !exp.ExchangeRateApplied.Equal(mustDecimal(t, "0.018349")) {
		t.Fatalf("expected inverse applied rate 0.018349 (1/54.50), got %s", exp.ExchangeRateApplied.StringFixed(6))
	}
	if !exp.RefugeAmount.Equal(mustDecimal(t, "5.0000")) || exp.RefugeCurrencyCode != "USD" {
		t.Fatalf("expected refuge_amount 5.0000 USD, got %s %s", exp.RefugeAmount.StringFixed(4), exp.RefugeCurrencyCode)
	}
	if got := ledger.currentBalance(vesAccountID); !got.Equal(mustDecimal(t, "727.5000")) {
		t.Fatalf("expected VES balance 727.5000, got %s", got.StringFixed(4))
	}

	// 3. Exchange adjustment (loss: negative amount)
	adj, err := svc.Create(ctx, CreateTransactionInput{
		UserID:    userID,
		Type:      "ajuste_cambiario",
		AccountID: usdAccountID,
		Amount:    mustDecimal(t, "-0.1250"),
		Notes:     "Diferencial cambiario",
	})
	if err != nil {
		t.Fatalf("unexpected error creating ajuste_cambiario: %v", err)
	}
	if !adj.RefugeAmount.Equal(mustDecimal(t, "-0.1250")) {
		t.Fatalf("expected refuge_amount -0.1250, got %s", adj.RefugeAmount.StringFixed(4))
	}
	if got := ledger.currentBalance(usdAccountID); !got.Equal(mustDecimal(t, "350.0000")) {
		t.Fatalf("expected USD balance 350.0000 after adjustment, got %s", got.StringFixed(4))
	}
}

func TestTransactionService_TransfersSameAndCrossCurrency(t *testing.T) {
	ledger := newInMemoryLedger()
	userID := uuid.New()
	usdA := uuid.New()
	usdB := uuid.New()
	vesAcc := uuid.New()

	ledger.users[userID] = sqlc.User{ID: userID, Email: "t@b.com", DefaultCurrency: "USD"}
	ledger.accounts[usdA] = sqlc.Account{ID: usdA, UserID: userID, Name: "USD A", Type: "banco", CurrencyCode: "USD", InitialBalance: mustDecimal(t, "500.0000")}
	ledger.accounts[usdB] = sqlc.Account{ID: usdB, UserID: userID, Name: "USD B", Type: "efectivo", CurrencyCode: "USD", InitialBalance: mustDecimal(t, "50.0000")}
	ledger.accounts[vesAcc] = sqlc.Account{ID: vesAcc, UserID: userID, Name: "VES Bank", Type: "banco", CurrencyCode: "VES", InitialBalance: mustDecimal(t, "0.0000")}
	ledger.rates = append(ledger.rates, sqlc.ExchangeRate{
		ID:           uuid.New(),
		FromCurrency: "USD",
		ToCurrency:   "VES",
		Rate:         mustDecimal(t, "54.500000"),
		Source:       "Binance P2P",
	})

	svc := NewTransactionService(ledger, ledger)
	ctx := context.Background()

	// Same-currency transfer: USD A -> USD B (75.2500)
	sameTx, err := svc.Create(ctx, CreateTransactionInput{
		UserID:               userID,
		Type:                 "transferencia",
		AccountID:            usdA,
		DestinationAccountID: uuid.NullUUID{UUID: usdB, Valid: true},
		Amount:               mustDecimal(t, "75.2500"),
	})
	if err != nil {
		t.Fatalf("unexpected error in same-currency transfer: %v", err)
	}
	if !sameTx.DestinationAmount.Valid || !sameTx.DestinationAmount.Decimal.Equal(mustDecimal(t, "75.2500")) {
		t.Fatalf("expected destination_amount 75.2500, got %+v", sameTx.DestinationAmount)
	}
	if got := ledger.currentBalance(usdA); !got.Equal(mustDecimal(t, "424.7500")) {
		t.Fatalf("expected USD A balance 424.7500, got %s", got.StringFixed(4))
	}
	if got := ledger.currentBalance(usdB); !got.Equal(mustDecimal(t, "125.2500")) {
		t.Fatalf("expected USD B balance 125.2500, got %s", got.StringFixed(4))
	}

	// Cross-currency transfer: USD A -> VES Bank (100.0000 USD * 54.500000 = 5450.0000 VES)
	crossTx, err := svc.Create(ctx, CreateTransactionInput{
		UserID:               userID,
		Type:                 "transferencia",
		AccountID:            usdA,
		DestinationAccountID: uuid.NullUUID{UUID: vesAcc, Valid: true},
		Amount:               mustDecimal(t, "100.0000"),
	})
	if err != nil {
		t.Fatalf("unexpected error in cross-currency transfer: %v", err)
	}
	if !crossTx.ExchangeRateApplied.Equal(mustDecimal(t, "54.500000")) {
		t.Fatalf("expected rate 54.500000, got %s", crossTx.ExchangeRateApplied.String())
	}
	if !crossTx.DestinationAmount.Valid || !crossTx.DestinationAmount.Decimal.Equal(mustDecimal(t, "5450.0000")) {
		t.Fatalf("expected destination_amount 5450.0000 VES, got %+v", crossTx.DestinationAmount)
	}
	if !crossTx.RefugeAmount.Equal(mustDecimal(t, "100.0000")) {
		t.Fatalf("expected refuge_amount 100.0000 USD, got %s", crossTx.RefugeAmount.StringFixed(4))
	}
	if got := ledger.currentBalance(usdA); !got.Equal(mustDecimal(t, "324.7500")) {
		t.Fatalf("expected USD A balance 324.7500, got %s", got.StringFixed(4))
	}
	if got := ledger.currentBalance(vesAcc); !got.Equal(mustDecimal(t, "5450.0000")) {
		t.Fatalf("expected VES Bank balance 5450.0000, got %s", got.StringFixed(4))
	}
}

func TestTransactionService_PendingDoesNotAffectBalance(t *testing.T) {
	ledger := newInMemoryLedger()
	userID := uuid.New()
	usdAcc := uuid.New()

	ledger.users[userID] = sqlc.User{ID: userID, Email: "p@b.com", DefaultCurrency: "USD"}
	ledger.accounts[usdAcc] = sqlc.Account{ID: usdAcc, UserID: userID, Name: "USD", Type: "banco", CurrencyCode: "USD", InitialBalance: mustDecimal(t, "200.0000")}

	svc := NewTransactionService(ledger, ledger)
	ctx := context.Background()

	pendingTx, err := svc.Create(ctx, CreateTransactionInput{
		UserID:    userID,
		Type:      "gasto",
		AccountID: usdAcc,
		Amount:    mustDecimal(t, "49.9900"),
		Status:    "pendiente",
		Origin:    "suscripcion",
	})
	if err != nil {
		t.Fatalf("unexpected error creating pending tx: %v", err)
	}

	// Balance MUST remain 200.0000 while pending
	if got := ledger.currentBalance(usdAcc); !got.Equal(mustDecimal(t, "200.0000")) {
		t.Fatalf("pending transaction must not alter balance: expected 200.0000, got %s", got.StringFixed(4))
	}

	// Confirming the transaction MUST apply it to balance
	if _, err := svc.UpdateStatus(ctx, userID, pendingTx.ID, "confirmado"); err != nil {
		t.Fatalf("unexpected error confirming tx: %v", err)
	}
	if got := ledger.currentBalance(usdAcc); !got.Equal(mustDecimal(t, "150.0100")) {
		t.Fatalf("confirmed transaction must alter balance: expected 150.0100, got %s", got.StringFixed(4))
	}
}

func TestTransactionService_ACIDRollbackOnFailure(t *testing.T) {
	ledger := newInMemoryLedger()
	userID := uuid.New()
	otherUserID := uuid.New()
	userAcc := uuid.New()
	otherUserAcc := uuid.New()

	ledger.users[userID] = sqlc.User{ID: userID, Email: "u1@b.com", DefaultCurrency: "USD"}
	ledger.users[otherUserID] = sqlc.User{ID: otherUserID, Email: "u2@b.com", DefaultCurrency: "USD"}
	ledger.accounts[userAcc] = sqlc.Account{ID: userAcc, UserID: userID, Name: "U1 USD", Type: "banco", CurrencyCode: "USD", InitialBalance: mustDecimal(t, "300.0000")}
	ledger.accounts[otherUserAcc] = sqlc.Account{ID: otherUserAcc, UserID: otherUserID, Name: "U2 USD", Type: "banco", CurrencyCode: "USD", InitialBalance: mustDecimal(t, "100.0000")}

	svc := NewTransactionService(ledger, ledger)
	ctx := context.Background()

	// Case 1: Destination account does not exist -> must rollback
	_, err := svc.Create(ctx, CreateTransactionInput{
		UserID:               userID,
		Type:                 "transferencia",
		AccountID:            userAcc,
		DestinationAccountID: uuid.NullUUID{UUID: uuid.New(), Valid: true},
		Amount:               mustDecimal(t, "50.0000"),
	})
	if !errors.Is(err, ErrValidation) {
		t.Fatalf("expected ErrValidation for missing destination account, got %v", err)
	}

	// Case 2: Destination account belongs to another user -> must rollback
	_, err = svc.Create(ctx, CreateTransactionInput{
		UserID:               userID,
		Type:                 "transferencia",
		AccountID:            userAcc,
		DestinationAccountID: uuid.NullUUID{UUID: otherUserAcc, Valid: true},
		Amount:               mustDecimal(t, "50.0000"),
	})
	if !errors.Is(err, ErrValidation) {
		t.Fatalf("expected ErrValidation for foreign destination account, got %v", err)
	}

	if ledger.commits != 0 {
		t.Fatalf("expected 0 commits after failed transactions, got %d", ledger.commits)
	}
	if ledger.rollbacks != 2 {
		t.Fatalf("expected 2 rollbacks after failed transactions, got %d", ledger.rollbacks)
	}
	if len(ledger.transactions) != 0 {
		t.Fatalf("expected 0 persisted transactions after rollback, got %d", len(ledger.transactions))
	}
	if got := ledger.currentBalance(userAcc); !got.Equal(mustDecimal(t, "300.0000")) {
		t.Fatalf("expected source balance unchanged (300.0000), got %s", got.StringFixed(4))
	}
}
