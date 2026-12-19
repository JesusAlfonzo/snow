package services

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/shopspring/decimal"

	"snow/backend/db/sqlc"
)

type phase7Ledger struct {
	*inMemoryLedger
	cards        map[uuid.UUID]sqlc.Card
	installments map[uuid.UUID]sqlc.CardInstallment
	budgets      map[uuid.UUID]sqlc.Budget
}

func newPhase7Ledger() *phase7Ledger {
	return &phase7Ledger{
		inMemoryLedger: newInMemoryLedger(),
		cards:          make(map[uuid.UUID]sqlc.Card),
		installments:   make(map[uuid.UUID]sqlc.CardInstallment),
		budgets:        make(map[uuid.UUID]sqlc.Budget),
	}
}

func (l *phase7Ledger) WithTx(ctx context.Context, fn func(q sqlc.Querier) error) error {
	return l.inMemoryLedger.WithTx(ctx, func(_ sqlc.Querier) error {
		return fn(l)
	})
}

func (l *phase7Ledger) GetCardByID(_ context.Context, arg sqlc.GetCardByIDParams) (sqlc.Card, error) {
	c, ok := l.cards[arg.ID]
	if !ok || c.UserID != arg.UserID {
		return sqlc.Card{}, pgx.ErrNoRows
	}
	return c, nil
}

func (l *phase7Ledger) CreateCardInstallment(_ context.Context, arg sqlc.CreateCardInstallmentParams) (sqlc.CardInstallment, error) {
	item := sqlc.CardInstallment{
		ID:                uuid.New(),
		UserID:            arg.UserID,
		CardID:            arg.CardID,
		TransactionID:     arg.TransactionID,
		Description:       arg.Description,
		TotalAmount:       arg.TotalAmount,
		InstallmentsTotal: arg.InstallmentsTotal,
		InstallmentsPaid:  arg.InstallmentsPaid,
		InstallmentAmount: arg.InstallmentAmount,
		NextDueDate:       arg.NextDueDate,
		Status:            arg.Status,
	}
	l.installments[item.ID] = item
	return item, nil
}

func (l *phase7Ledger) ListBudgetsByUser(_ context.Context, userID uuid.UUID) ([]sqlc.Budget, error) {
	var out []sqlc.Budget
	for _, b := range l.budgets {
		if b.UserID == userID {
			out = append(out, b)
		}
	}
	return out, nil
}

func (l *phase7Ledger) ListCategoriesByUser(_ context.Context, arg sqlc.ListCategoriesByUserParams) ([]sqlc.Category, error) {
	var out []sqlc.Category
	for _, c := range l.categories {
		if c.UserID == arg.UserID {
			out = append(out, c)
		}
	}
	return out, nil
}

func (l *phase7Ledger) SumConfirmedExpensesByCategoryInRange(_ context.Context, arg sqlc.SumConfirmedExpensesByCategoryInRangeParams) ([]sqlc.SumConfirmedExpensesByCategoryInRangeRow, error) {
	totals := make(map[uuid.UUID]decimal.Decimal)
	for _, tx := range l.transactions {
		if tx.UserID != arg.UserID || tx.Type != "gasto" || tx.Status != "confirmado" || !tx.CategoryID.Valid {
			continue
		}
		if tx.TransactionDate.Time.Before(arg.DateFrom.Time) || !tx.TransactionDate.Time.Before(arg.DateTo.Time) {
			continue
		}
		totals[tx.CategoryID.UUID] = totals[tx.CategoryID.UUID].Add(tx.RefugeAmount)
	}
	out := make([]sqlc.SumConfirmedExpensesByCategoryInRangeRow, 0, len(totals))
	for catID, sum := range totals {
		out = append(out, sqlc.SumConfirmedExpensesByCategoryInRangeRow{
			CategoryID: uuid.NullUUID{UUID: catID, Valid: true},
			TotalSpent: sum.Round(4),
		})
	}
	return out, nil
}

func (l *phase7Ledger) ListConfirmedExpensesWithCategoryInRange(_ context.Context, arg sqlc.ListConfirmedExpensesWithCategoryInRangeParams) ([]sqlc.ListConfirmedExpensesWithCategoryInRangeRow, error) {
	var out []sqlc.ListConfirmedExpensesWithCategoryInRangeRow
	for _, tx := range l.transactions {
		if tx.UserID != arg.UserID || tx.Type != "gasto" || tx.Status != "confirmado" {
			continue
		}
		if tx.TransactionDate.Time.Before(arg.DateFrom.Time) || !tx.TransactionDate.Time.Before(arg.DateTo.Time) {
			continue
		}
		catName := "Sin categoría"
		isAnt := false
		if tx.CategoryID.Valid {
			if c, ok := l.categories[tx.CategoryID.UUID]; ok {
				catName = c.Name
				isAnt = c.IsAntExpense
			}
		}
		out = append(out, sqlc.ListConfirmedExpensesWithCategoryInRangeRow{
			ID:                 tx.ID,
			Amount:             tx.Amount,
			CurrencyCode:       tx.CurrencyCode,
			RefugeAmount:       tx.RefugeAmount,
			RefugeCurrencyCode: tx.RefugeCurrencyCode,
			TransactionDate:    tx.TransactionDate,
			Notes:              tx.Notes,
			CategoryID:         tx.CategoryID,
			CategoryName:       catName,
			IsAntExpense:       isAnt,
		})
	}
	return out, nil
}

func TestCardService_UsageCalculation_CrossCurrencyPay_AndReminders(t *testing.T) {
	// 1. Credit card usage math
	used, avail, pct := ComputeCardUsage("credito", mustDecimal(t, "1000.0000"), mustDecimal(t, "-275.5000"))
	if !used.Equal(mustDecimal(t, "275.5000")) {
		t.Fatalf("expected used 275.5000, got %s", used.StringFixed(4))
	}
	if !avail.Equal(mustDecimal(t, "724.5000")) {
		t.Fatalf("expected available 724.5000, got %s", avail.StringFixed(4))
	}
	if !pct.Equal(mustDecimal(t, "27.55")) {
		t.Fatalf("expected usage pct 27.55, got %s", pct.StringFixed(2))
	}

	// 2. Payment reminder date logic (3 days & 1 day before due date with used > 0)
	dueDay := int16(20)
	if days, ok := ShouldSendCardPaymentReminder(time.Date(2026, 12, 17, 0, 0, 0, 0, time.UTC), dueDay, mustDecimal(t, "100")); !ok || days != 3 {
		t.Fatalf("expected reminder at 3 days before due date, got ok=%v days=%d", ok, days)
	}
	if days, ok := ShouldSendCardPaymentReminder(time.Date(2026, 12, 19, 0, 0, 0, 0, time.UTC), dueDay, mustDecimal(t, "100")); !ok || days != 1 {
		t.Fatalf("expected reminder at 1 day before due date, got ok=%v days=%d", ok, days)
	}
	if _, ok := ShouldSendCardPaymentReminder(time.Date(2026, 12, 18, 0, 0, 0, 0, time.UTC), dueDay, mustDecimal(t, "100")); ok {
		t.Fatal("should not send reminder at 2 days before due date")
	}
	if _, ok := ShouldSendCardPaymentReminder(time.Date(2026, 12, 19, 0, 0, 0, 0, time.UTC), dueDay, decimal.Zero); ok {
		t.Fatal("should not send reminder when used amount is zero")
	}

	// 3. Cross-currency ACID card payment (VES bank -> USD credit card using USD/VES = 54.50)
	ledger := newPhase7Ledger()
	userID := uuid.New()
	vesBankID := uuid.New()
	usdCardAccID := uuid.New()
	cardID := uuid.New()

	ledger.users[userID] = sqlc.User{ID: userID, Email: "card@test.com", DefaultCurrency: "USD"}
	ledger.accounts[vesBankID] = sqlc.Account{ID: vesBankID, UserID: userID, Name: "Banesco VES", Type: "banco", CurrencyCode: "VES", InitialBalance: mustDecimal(t, "20000.0000")}
	ledger.accounts[usdCardAccID] = sqlc.Account{ID: usdCardAccID, UserID: userID, Name: "Visa USD", Type: "tarjeta_virtual", CurrencyCode: "USD", InitialBalance: mustDecimal(t, "-275.5000")}
	ledger.cards[cardID] = sqlc.Card{
		ID:            cardID,
		UserID:        userID,
		AccountID:     usdCardAccID,
		Name:          "Visa Platinum",
		Brand:         "Visa",
		Last4:         "4242",
		CardType:      "credito",
		CurrencyCode:  "USD",
		CreditLimit:   mustDecimal(t, "1000.0000"),
		CutoffDay:     15,
		PaymentDueDay: 28,
		IsActive:      true,
	}
	ledger.rates = append(ledger.rates, sqlc.ExchangeRate{
		ID:           uuid.New(),
		FromCurrency: "USD",
		ToCurrency:   "VES",
		Rate:         mustDecimal(t, "54.500000"),
		Source:       "BCV",
	})

	cardSvc := NewCardService(ledger, ledger)
	payTx, err := cardSvc.PayCard(context.Background(), PayCardInput{
		UserID:        userID,
		CardID:        cardID,
		FromAccountID: vesBankID,
		Amount:        mustDecimal(t, "5450.0000"), // 5450 / 54.50 = 100.0000 USD
	})
	if err != nil {
		t.Fatalf("unexpected error paying card cross-currency: %v", err)
	}
	if !payTx.DestinationAmount.Valid || !payTx.DestinationAmount.Decimal.Equal(mustDecimal(t, "100.0000")) {
		t.Fatalf("expected destination_amount 100.0000 USD, got %+v", payTx.DestinationAmount)
	}
	// Card account balance moves from -275.50 to -175.50 -> used_amount = 175.5000 USD
	afterBal := ledger.currentBalance(usdCardAccID)
	usedAfter, availAfter, _ := ComputeCardUsage("credito", mustDecimal(t, "1000.0000"), afterBal)
	if !usedAfter.Equal(mustDecimal(t, "175.5000")) || !availAfter.Equal(mustDecimal(t, "824.5000")) {
		t.Fatalf("expected used=175.5000 avail=824.5000 after payment, got used=%s avail=%s", usedAfter.StringFixed(4), availAfter.StringFixed(4))
	}

	// 4. Installment exact math
	inst, err := cardSvc.CreateInstallment(context.Background(), CreateInstallmentInput{
		UserID:            userID,
		CardID:            cardID,
		Description:       "Monitor 4K",
		TotalAmount:       mustDecimal(t, "300.0000"),
		InstallmentsTotal: 3,
		NextDueDate:       time.Date(2027, 1, 28, 0, 0, 0, 0, time.UTC),
		CreateExpenseTx:   false,
	})
	if err != nil {
		t.Fatalf("unexpected error creating installment: %v", err)
	}
	if !inst.InstallmentAmount.Equal(mustDecimal(t, "100.0000")) {
		t.Fatalf("expected installment_amount 100.0000, got %s", inst.InstallmentAmount.StringFixed(4))
	}
}

func TestBudgetService_MonthlySummary_AndAntExpensesAnalytics(t *testing.T) {
	ledger := newPhase7Ledger()
	userID := uuid.New()
	catFood := uuid.New()
	catCoffee := uuid.New()
	catTransport := uuid.New()

	ledger.users[userID] = sqlc.User{ID: userID, Email: "budget@test.com", DefaultCurrency: "USD"}
	ledger.categories[catFood] = sqlc.Category{ID: catFood, UserID: userID, Name: "Comida", Type: "gasto", IsAntExpense: false}
	ledger.categories[catCoffee] = sqlc.Category{ID: catCoffee, UserID: userID, Name: "Café", Type: "gasto", IsAntExpense: true}
	ledger.categories[catTransport] = sqlc.Category{ID: catTransport, UserID: userID, Name: "Transporte", Type: "gasto", IsAntExpense: false}

	ledger.budgets[uuid.New()] = sqlc.Budget{
		ID:                uuid.New(),
		UserID:            userID,
		CategoryID:        catFood,
		CurrencyCode:      "USD",
		MonthlyLimit:      mustDecimal(t, "100.0000"),
		AlertThresholdPct: 80,
		IsActive:          true,
	}
	ledger.budgets[uuid.New()] = sqlc.Budget{
		ID:                uuid.New(),
		UserID:            userID,
		CategoryID:        catCoffee,
		CurrencyCode:      "USD",
		MonthlyLimit:      mustDecimal(t, "10.0000"),
		AlertThresholdPct: 80,
		IsActive:          true,
	}

	dec10 := pgtype.Timestamptz{Time: time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC), Valid: true}
	nov25 := pgtype.Timestamptz{Time: time.Date(2026, 11, 25, 12, 0, 0, 0, time.UTC), Valid: true}

	// Confirmed Dec food expense: 85.00 -> 85% ("alerta")
	id1 := uuid.New()
	ledger.transactions[id1] = sqlc.Transaction{ID: id1, UserID: userID, Type: "gasto", Status: "confirmado", CategoryID: uuid.NullUUID{UUID: catFood, Valid: true}, RefugeAmount: mustDecimal(t, "85.0000"), RefugeCurrencyCode: "USD", TransactionDate: dec10}

	// Pending Dec food expense: 50.00 -> MUST BE IGNORED
	id2 := uuid.New()
	ledger.transactions[id2] = sqlc.Transaction{ID: id2, UserID: userID, Type: "gasto", Status: "pendiente", CategoryID: uuid.NullUUID{UUID: catFood, Valid: true}, RefugeAmount: mustDecimal(t, "50.0000"), RefugeCurrencyCode: "USD", TransactionDate: dec10}

	// Confirmed Nov food expense: 40.00 -> MUST BE IGNORED (previous month)
	id3 := uuid.New()
	ledger.transactions[id3] = sqlc.Transaction{ID: id3, UserID: userID, Type: "gasto", Status: "confirmado", CategoryID: uuid.NullUUID{UUID: catFood, Valid: true}, RefugeAmount: mustDecimal(t, "40.0000"), RefugeCurrencyCode: "USD", TransactionDate: nov25}

	// Confirmed Dec coffee expense (ant category, 12.00 > threshold 5, still ant because category is_ant_expense=true -> 120% "excedido")
	id4 := uuid.New()
	ledger.transactions[id4] = sqlc.Transaction{ID: id4, UserID: userID, Type: "gasto", Status: "confirmado", CategoryID: uuid.NullUUID{UUID: catCoffee, Valid: true}, RefugeAmount: mustDecimal(t, "12.0000"), RefugeCurrencyCode: "USD", TransactionDate: dec10}

	// Confirmed Dec small transport expense (3.50 <= threshold 5 -> ant expense by threshold)
	id5 := uuid.New()
	ledger.transactions[id5] = sqlc.Transaction{ID: id5, UserID: userID, Type: "gasto", Status: "confirmado", CategoryID: uuid.NullUUID{UUID: catTransport, Valid: true}, RefugeAmount: mustDecimal(t, "3.5000"), RefugeCurrencyCode: "USD", TransactionDate: dec10}

	svc := NewBudgetService(ledger)
	ctx := context.Background()

	// 1. Verify monthly budget summary
	summary, err := svc.GetMonthlySummary(ctx, userID, "2026-12")
	if err != nil {
		t.Fatalf("unexpected error getting budget summary: %v", err)
	}
	if len(summary.Items) != 2 {
		t.Fatalf("expected 2 budget items, got %d", len(summary.Items))
	}

	// Sorted descending by consumed_pct: Coffee (120% excedido) then Food (85% alerta)
	if summary.Items[0].CategoryName != "Café" || summary.Items[0].Status != "excedido" || !summary.Items[0].ConsumedPct.Equal(mustDecimal(t, "120.00")) {
		t.Fatalf("unexpected coffee budget summary: %+v", summary.Items[0])
	}
	if summary.Items[1].CategoryName != "Comida" || summary.Items[1].Status != "alerta" || !summary.Items[1].ConsumedPct.Equal(mustDecimal(t, "85.00")) {
		t.Fatalf("unexpected food budget summary: %+v", summary.Items[1])
	}

	// 2. Verify ant expenses detector (threshold = 5.00 USD)
	ant, err := svc.GetAntExpenses(ctx, userID, "2026-12", mustDecimal(t, "5.00"))
	if err != nil {
		t.Fatalf("unexpected error getting ant expenses: %v", err)
	}
	// Coffee (12.00) + Transport (3.50) = 15.5000; Food (85.00) excluded
	if ant.Count != 2 || !ant.TotalAntExpenses.Equal(mustDecimal(t, "15.5000")) {
		t.Fatalf("expected ant count=2 total=15.5000, got count=%d total=%s", ant.Count, ant.TotalAntExpenses.StringFixed(4))
	}
	// Annualized projection: 15.5000 * 12 = 186.0000
	if !ant.AnnualizedProjection.Equal(mustDecimal(t, "186.0000")) {
		t.Fatalf("expected annualized projection 186.0000, got %s", ant.AnnualizedProjection.StringFixed(4))
	}
	if len(ant.TopCategories) != 2 || ant.TopCategories[0].CategoryName != "Café" {
		t.Fatalf("unexpected top ant categories: %+v", ant.TopCategories)
	}
}
