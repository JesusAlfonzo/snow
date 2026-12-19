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

type phase8Ledger struct {
	*inMemoryLedger
	investments map[uuid.UUID]sqlc.Investment
	invMovs     []sqlc.InvestmentMovement
}

func newPhase8Ledger() *phase8Ledger {
	return &phase8Ledger{
		inMemoryLedger: newInMemoryLedger(),
		investments:    make(map[uuid.UUID]sqlc.Investment),
	}
}

func (l *phase8Ledger) WithTx(ctx context.Context, fn func(q sqlc.Querier) error) error {
	return l.inMemoryLedger.WithTx(ctx, func(_ sqlc.Querier) error {
		return fn(l)
	})
}

func (l *phase8Ledger) CreateInvestment(_ context.Context, arg sqlc.CreateInvestmentParams) (sqlc.Investment, error) {
	inv := sqlc.Investment{
		ID:           uuid.New(),
		UserID:       arg.UserID,
		Name:         arg.Name,
		AssetType:    arg.AssetType,
		Symbol:       arg.Symbol,
		CurrencyCode: arg.CurrencyCode,
		Quantity:     arg.Quantity,
		CostBasis:    arg.CostBasis,
		CurrentValue: arg.CurrentValue,
		IsActive:     true,
	}
	l.investments[inv.ID] = inv
	return inv, nil
}

func (l *phase8Ledger) GetInvestmentByID(_ context.Context, arg sqlc.GetInvestmentByIDParams) (sqlc.Investment, error) {
	inv, ok := l.investments[arg.ID]
	if !ok || inv.UserID != arg.UserID {
		return sqlc.Investment{}, pgx.ErrNoRows
	}
	return inv, nil
}

func (l *phase8Ledger) UpdateInvestmentTotals(_ context.Context, arg sqlc.UpdateInvestmentTotalsParams) (sqlc.Investment, error) {
	inv, ok := l.investments[arg.ID]
	if !ok || inv.UserID != arg.UserID {
		return sqlc.Investment{}, pgx.ErrNoRows
	}
	inv.Quantity = arg.Quantity
	inv.CostBasis = arg.CostBasis
	inv.CurrentValue = arg.CurrentValue
	l.investments[inv.ID] = inv
	return inv, nil
}

func (l *phase8Ledger) CreateInvestmentMovement(_ context.Context, arg sqlc.CreateInvestmentMovementParams) (sqlc.InvestmentMovement, error) {
	m := sqlc.InvestmentMovement{
		ID:                  uuid.New(),
		UserID:              arg.UserID,
		InvestmentID:        arg.InvestmentID,
		TransactionID:       arg.TransactionID,
		MovementType:        arg.MovementType,
		QuantityDelta:       arg.QuantityDelta,
		Amount:              arg.Amount,
		CurrencyCode:        arg.CurrencyCode,
		ExchangeRateApplied: arg.ExchangeRateApplied,
		RefAmount:           arg.RefAmount,
		MovementDate:        arg.MovementDate,
		Notes:               arg.Notes,
	}
	l.invMovs = append(l.invMovs, m)
	return m, nil
}

func (l *phase8Ledger) ListInvestmentMovementsInRange(_ context.Context, arg sqlc.ListInvestmentMovementsInRangeParams) ([]sqlc.InvestmentMovement, error) {
	var out []sqlc.InvestmentMovement
	for _, m := range l.invMovs {
		if m.UserID != arg.UserID {
			continue
		}
		if m.MovementDate.Time.Before(arg.DateFrom.Time) || !m.MovementDate.Time.Before(arg.DateTo.Time) {
			continue
		}
		out = append(out, m)
	}
	return out, nil
}

func (l *phase8Ledger) ListConfirmedTransactionsInRange(_ context.Context, arg sqlc.ListConfirmedTransactionsInRangeParams) ([]sqlc.Transaction, error) {
	var out []sqlc.Transaction
	for _, tx := range l.transactions {
		if tx.UserID != arg.UserID || tx.Status != "confirmado" {
			continue
		}
		if tx.TransactionDate.Time.Before(arg.DateFrom.Time) || !tx.TransactionDate.Time.Before(arg.DateTo.Time) {
			continue
		}
		out = append(out, tx)
	}
	return out, nil
}

func (l *phase8Ledger) ListExchangeRatesSince(_ context.Context, recordedAt pgtype.Timestamptz) ([]sqlc.ExchangeRate, error) {
	var out []sqlc.ExchangeRate
	for _, r := range l.rates {
		if !r.RecordedAt.Time.Before(recordedAt.Time) {
			out = append(out, r)
		}
	}
	return out, nil
}

func (l *phase8Ledger) ListAccountsWithBalanceByUser(_ context.Context, userID uuid.UUID) ([]sqlc.ListAccountsWithBalanceByUserRow, error) {
	var out []sqlc.ListAccountsWithBalanceByUserRow
	for _, a := range l.accounts {
		if a.UserID != userID {
			continue
		}
		out = append(out, sqlc.ListAccountsWithBalanceByUserRow{
			ID:             a.ID,
			UserID:         a.UserID,
			Name:           a.Name,
			Type:           a.Type,
			CurrencyCode:   a.CurrencyCode,
			InitialBalance: a.InitialBalance,
			IsActive:       a.IsActive,
			CurrentBalance: l.currentBalance(a.ID),
		})
	}
	return out, nil
}

func TestInvestmentService_Metrics_AndACIDLinkedMovements(t *testing.T) {
	// 1. Metrics + division-by-zero protection
	pnlZero, roiZero := ComputeInvestmentMetrics(decimal.Zero, mustDecimal(t, "100.0000"))
	if !pnlZero.Equal(mustDecimal(t, "100.0000")) || !roiZero.Equal(decimal.Zero) {
		t.Fatalf("expected pnl=100 roi=0 on zero cost_basis, got pnl=%s roi=%s", pnlZero.String(), roiZero.String())
	}

	pnlGain, roiGain := ComputeInvestmentMetrics(mustDecimal(t, "500.0000"), mustDecimal(t, "650.0000"))
	if !pnlGain.Equal(mustDecimal(t, "150.0000")) || !roiGain.Equal(mustDecimal(t, "30.00")) {
		t.Fatalf("expected pnl=150 roi=30.00, got pnl=%s roi=%s", pnlGain.String(), roiGain.String())
	}

	// 2. ACID compra -> actualizacion_valor -> venta linked to bank account
	ledger := newPhase8Ledger()
	userID := uuid.New()
	bankID := uuid.New()
	ledger.users[userID] = sqlc.User{ID: userID, Email: "inv@test.com", DefaultCurrency: "USD"}
	ledger.accounts[bankID] = sqlc.Account{ID: bankID, UserID: userID, Name: "Zelle USD", Type: "banco", CurrencyCode: "USD", InitialBalance: mustDecimal(t, "1000.0000"), IsActive: true}

	svc := NewInvestmentService(ledger, ledger)
	ctx := context.Background()

	inv, err := svc.Create(ctx, CreateInvestmentInput{
		UserID:       userID,
		Name:         "Bitcoin",
		AssetType:    "cripto",
		Symbol:       "BTC",
		CurrencyCode: "USD",
	})
	if err != nil {
		t.Fatalf("unexpected error creating investment: %v", err)
	}

	// Compra 0.01 BTC for 500 USD from Zelle
	buyRes, err := svc.RecordMovement(ctx, RecordInvestmentMovementInput{
		UserID:        userID,
		InvestmentID:  inv.ID,
		AccountID:     uuid.NullUUID{UUID: bankID, Valid: true},
		MovementType:  "compra",
		QuantityDelta: mustDecimal(t, "0.01000000"),
		Amount:        mustDecimal(t, "500.0000"),
	})
	if err != nil {
		t.Fatalf("unexpected error on compra: %v", err)
	}
	if !buyRes.Investment.CostBasis.Equal(mustDecimal(t, "500.0000")) || !buyRes.Investment.Quantity.Equal(mustDecimal(t, "0.01000000")) {
		t.Fatalf("unexpected investment state after compra: %+v", buyRes.Investment)
	}
	if got := ledger.currentBalance(bankID); !got.Equal(mustDecimal(t, "500.0000")) {
		t.Fatalf("expected bank balance 500.0000 after compra, got %s", got.StringFixed(4))
	}

	// Valuation update to 650 USD (+150 unrealized gain, 30% ROI)
	valRes, err := svc.RecordMovement(ctx, RecordInvestmentMovementInput{
		UserID:       userID,
		InvestmentID: inv.ID,
		MovementType: "actualizacion_valor",
		Amount:       mustDecimal(t, "650.0000"),
	})
	if err != nil {
		t.Fatalf("unexpected error on actualizacion_valor: %v", err)
	}
	if !valRes.Investment.UnrealizedPnL.Equal(mustDecimal(t, "150.0000")) || !valRes.Investment.ROIPct.Equal(mustDecimal(t, "30.00")) {
		t.Fatalf("expected pnl=150 roi=30, got %+v", valRes.Investment)
	}

	// Sell half (0.005 BTC) for 325 USD back into Zelle -> bank balance 825 USD, remaining cost_basis 250 USD
	sellRes, err := svc.RecordMovement(ctx, RecordInvestmentMovementInput{
		UserID:        userID,
		InvestmentID:  inv.ID,
		AccountID:     uuid.NullUUID{UUID: bankID, Valid: true},
		MovementType:  "venta",
		QuantityDelta: mustDecimal(t, "0.00500000"),
		Amount:        mustDecimal(t, "325.0000"),
	})
	if err != nil {
		t.Fatalf("unexpected error on venta: %v", err)
	}
	if !sellRes.Investment.CostBasis.Equal(mustDecimal(t, "250.0000")) {
		t.Fatalf("expected remaining cost_basis 250.0000, got %s", sellRes.Investment.CostBasis.StringFixed(4))
	}
	if got := ledger.currentBalance(bankID); !got.Equal(mustDecimal(t, "825.0000")) {
		t.Fatalf("expected bank balance 825.0000 after venta, got %s", got.StringFixed(4))
	}
}

func TestAnalyticsService_PnL_ExcludesTransfers_AndFXGap(t *testing.T) {
	ledger := newPhase8Ledger()
	userID := uuid.New()
	vesAccID := uuid.New()
	ledger.users[userID] = sqlc.User{ID: userID, Email: "pnl@test.com", DefaultCurrency: "USD"}
	ledger.accounts[vesAccID] = sqlc.Account{ID: vesAccID, UserID: userID, Name: "Banesco VES", Type: "banco", CurrencyCode: "VES", InitialBalance: mustDecimal(t, "3000.0000"), IsActive: true}

	dec15 := pgtype.Timestamptz{Time: time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC), Valid: true}

	// Operating income: +1000
	id1 := uuid.New()
	ledger.transactions[id1] = sqlc.Transaction{ID: id1, UserID: userID, Type: "ingreso", Status: "confirmado", RefugeAmount: mustDecimal(t, "1000.0000"), TransactionDate: dec15}
	// Operating expense: -400
	id2 := uuid.New()
	ledger.transactions[id2] = sqlc.Transaction{ID: id2, UserID: userID, Type: "gasto", Status: "confirmado", RefugeAmount: mustDecimal(t, "400.0000"), TransactionDate: dec15}
	// Transfer: 500 -> MUST NOT affect operating income or expenses
	id3 := uuid.New()
	ledger.transactions[id3] = sqlc.Transaction{ID: id3, UserID: userID, Type: "transferencia", Status: "confirmado", RefugeAmount: mustDecimal(t, "500.0000"), TransactionDate: dec15}
	// FX/Inflation adjustment: -30
	id4 := uuid.New()
	ledger.transactions[id4] = sqlc.Transaction{ID: id4, UserID: userID, Type: "ajuste_cambiario", Status: "confirmado", RefugeAmount: mustDecimal(t, "-30.0000"), TransactionDate: dec15}

	// Investment dividend: +50
	ledger.invMovs = append(ledger.invMovs, sqlc.InvestmentMovement{
		ID:           uuid.New(),
		UserID:       userID,
		MovementType: "dividendo",
		RefAmount:    mustDecimal(t, "50.0000"),
		MovementDate: dec15,
	})

	analytics := NewAnalyticsService(ledger)
	ctx := context.Background()

	pnl, err := analytics.GetPnL(ctx, userID, "monthly", 2026, 12)
	if err != nil {
		t.Fatalf("unexpected error getting P&L: %v", err)
	}
	if !pnl.OperatingIncome.Equal(mustDecimal(t, "1000.0000")) || !pnl.OperatingExpenses.Equal(mustDecimal(t, "400.0000")) {
		t.Fatalf("transfers leaked into operating P&L: income=%s expense=%s", pnl.OperatingIncome, pnl.OperatingExpenses)
	}
	// Net = (1000 - 400) + 50 - 30 = 620.0000
	if !pnl.NetResult.Equal(mustDecimal(t, "620.0000")) {
		t.Fatalf("expected net_result 620.0000, got %s", pnl.NetResult.StringFixed(4))
	}

	// FX Gap: BCV = 50.00, Binance P2P = 60.00 -> absGap = 10.000000, pctGap = 20.00%
	// VES balance = 3000 -> at BCV = 60.0000 USD, at P2P = 50.0000 USD, diff = 10.0000 USD
	now := time.Now().UTC()
	ledger.rates = append(ledger.rates,
		sqlc.ExchangeRate{FromCurrency: "USD", ToCurrency: "VES", Rate: mustDecimal(t, "50.000000"), Source: "BCV", RecordedAt: pgtype.Timestamptz{Time: now, Valid: true}},
		sqlc.ExchangeRate{FromCurrency: "USDT", ToCurrency: "VES", Rate: mustDecimal(t, "60.000000"), Source: "Binance P2P", RecordedAt: pgtype.Timestamptz{Time: now, Valid: true}},
	)

	fx, err := analytics.GetFXGap(ctx, userID, 30)
	if err != nil {
		t.Fatalf("unexpected error getting FX gap: %v", err)
	}
	if !fx.AbsoluteGap.Equal(mustDecimal(t, "10.000000")) || !fx.PercentageGap.Equal(mustDecimal(t, "20.00")) {
		t.Fatalf("expected absGap=10 pctGap=20.00, got abs=%s pct=%s", fx.AbsoluteGap, fx.PercentageGap)
	}
	if !fx.VESValuedAtBCV.Equal(mustDecimal(t, "60.0000")) || !fx.VESValuedAtP2P.Equal(mustDecimal(t, "50.0000")) || !fx.PurchasingPowerDiff.Equal(mustDecimal(t, "10.0000")) {
		t.Fatalf("unexpected VES valuation: bcv=%s p2p=%s diff=%s", fx.VESValuedAtBCV, fx.VESValuedAtP2P, fx.PurchasingPowerDiff)
	}
}
