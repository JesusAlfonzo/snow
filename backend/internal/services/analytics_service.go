package services

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/shopspring/decimal"

	"snow/backend/db/sqlc"
)

type AnalyticsService struct {
	queries sqlc.Querier
}

type PnLReport struct {
	Period                string          `json:"period"` // "monthly" or "yearly"
	Year                  int             `json:"year"`
	Month                 int             `json:"month,omitempty"`
	CurrencyCode          string          `json:"currency_code"`
	OperatingIncome       decimal.Decimal `json:"operating_income"`
	OperatingExpenses     decimal.Decimal `json:"operating_expenses"`
	OperatingResult       decimal.Decimal `json:"operating_result"`
	InvestmentResult      decimal.Decimal `json:"investment_result"`
	FXInflationAdjustment decimal.Decimal `json:"fx_inflation_adjustment"`
	NetResult             decimal.Decimal `json:"net_result"`
}

type FXGapPoint struct {
	Date   string          `json:"date"`
	BCV    decimal.Decimal `json:"bcv"`
	P2P    decimal.Decimal `json:"p2p"`
	GapPct decimal.Decimal `json:"gap_pct"`
}

type FXGapReport struct {
	Days                int             `json:"days"`
	BCVRate             decimal.Decimal `json:"bcv_rate"`
	P2PRate             decimal.Decimal `json:"p2p_rate"`
	HasBCV              bool            `json:"has_bcv"`
	HasP2P              bool            `json:"has_p2p"`
	AbsoluteGap         decimal.Decimal `json:"absolute_gap"`
	PercentageGap       decimal.Decimal `json:"percentage_gap"`
	TotalVESBalance     decimal.Decimal `json:"total_ves_balance"`
	VESValuedAtBCV      decimal.Decimal `json:"ves_valued_at_bcv"`
	VESValuedAtP2P      decimal.Decimal `json:"ves_valued_at_p2p"`
	PurchasingPowerDiff decimal.Decimal `json:"purchasing_power_diff"`
	Series              []FXGapPoint    `json:"series"`
}

func NewAnalyticsService(queries sqlc.Querier) *AnalyticsService {
	return &AnalyticsService{queries: queries}
}

// ComputeFXGap calculates absolute (P2P - BCV) and percentage (((P2P - BCV) / BCV) * 100) gap
// using strictly shopspring/decimal.
func ComputeFXGap(bcvRate, p2pRate decimal.Decimal) (decimal.Decimal, decimal.Decimal) {
	if !bcvRate.IsPositive() || !p2pRate.IsPositive() {
		return decimal.Zero, decimal.Zero
	}
	absGap := p2pRate.Sub(bcvRate).Round(6)
	pctGap := absGap.Mul(hundred).DivRound(bcvRate, 2)
	return absGap, pctGap
}

// GetPnL builds a consolidated Profit & Loss report strictly separating operating income/expenses
// (excluding transfers), investment results, and FX/inflation adjustments using shopspring/decimal.
func (s *AnalyticsService) GetPnL(ctx context.Context, userID uuid.UUID, period string, year, month int) (PnLReport, error) {
	now := time.Now().UTC()
	p := strings.ToLower(strings.TrimSpace(period))
	if p == "" {
		p = "monthly"
	}
	if p != "monthly" && p != "yearly" {
		return PnLReport{}, validationError("invalid period: must be monthly or yearly")
	}

	if year <= 0 {
		year = now.Year()
	}
	var dateFrom, dateTo time.Time
	if p == "yearly" {
		month = 0
		dateFrom = time.Date(year, 1, 1, 0, 0, 0, 0, time.UTC)
		dateTo = dateFrom.AddDate(1, 0, 0)
	} else {
		if month <= 0 {
			month = int(now.Month())
		}
		if month < 1 || month > 12 {
			return PnLReport{}, validationError("month must be between 1 and 12")
		}
		dateFrom = time.Date(year, time.Month(month), 1, 0, 0, 0, 0, time.UTC)
		dateTo = dateFrom.AddDate(0, 1, 0)
	}

	user, err := s.queries.GetUserByID(ctx, userID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return PnLReport{}, ErrNotFound
		}
		return PnLReport{}, fmt.Errorf("get user for pnl: %w", err)
	}

	txs, err := s.queries.ListConfirmedTransactionsInRange(ctx, sqlc.ListConfirmedTransactionsInRangeParams{
		UserID:   userID,
		DateFrom: pgtype.Timestamptz{Time: dateFrom, Valid: true},
		DateTo:   pgtype.Timestamptz{Time: dateTo, Valid: true},
	})
	if err != nil {
		return PnLReport{}, fmt.Errorf("list confirmed transactions for pnl: %w", err)
	}

	invMovs, err := s.queries.ListInvestmentMovementsInRange(ctx, sqlc.ListInvestmentMovementsInRangeParams{
		UserID:   userID,
		DateFrom: pgtype.Timestamptz{Time: dateFrom, Valid: true},
		DateTo:   pgtype.Timestamptz{Time: dateTo, Valid: true},
	})
	if err != nil {
		return PnLReport{}, fmt.Errorf("list investment movements for pnl: %w", err)
	}

	// Track transaction IDs linked to investment movements so we never double-count them as operating income/expenses
	invLinkedTxIDs := make(map[uuid.UUID]struct{}, len(invMovs))
	invResult := decimal.Zero
	for _, m := range invMovs {
		if m.TransactionID.Valid {
			invLinkedTxIDs[m.TransactionID.UUID] = struct{}{}
		}
		switch m.MovementType {
		case "dividendo", "venta", "actualizacion_valor":
			invResult = invResult.Add(m.RefAmount)
		}
	}

	opIncome := decimal.Zero
	opExpenses := decimal.Zero
	fxAdjustment := decimal.Zero

	for _, tx := range txs {
		if _, isInvLinked := invLinkedTxIDs[tx.ID]; isInvLinked {
			continue
		}
		switch tx.Type {
		case "ingreso":
			opIncome = opIncome.Add(tx.RefugeAmount)
		case "gasto":
			opExpenses = opExpenses.Add(tx.RefugeAmount)
		case "ajuste_cambiario":
			fxAdjustment = fxAdjustment.Add(tx.RefugeAmount)
		case "transferencia":
			// Transfers NEVER affect operating income or expenses
		}
	}

	opResult := opIncome.Sub(opExpenses).Round(4)
	netResult := opResult.Add(invResult).Add(fxAdjustment).Round(4)

	return PnLReport{
		Period:                p,
		Year:                  year,
		Month:                 month,
		CurrencyCode:          user.DefaultCurrency,
		OperatingIncome:       opIncome.Round(4),
		OperatingExpenses:     opExpenses.Round(4),
		OperatingResult:       opResult,
		InvestmentResult:      invResult.Round(4),
		FXInflationAdjustment: fxAdjustment.Round(4),
		NetResult:             netResult,
	}, nil
}

// GetFXGap compares BCV vs Binance P2P rates, builds a daily historical series over the last N days,
// and values the user's active VES balances at both rates using shopspring/decimal.
func (s *AnalyticsService) GetFXGap(ctx context.Context, userID uuid.UUID, days int) (FXGapReport, error) {
	if days <= 0 || days > 365 {
		days = 30
	}

	since := time.Now().UTC().AddDate(0, 0, -days)
	rates, err := s.queries.ListExchangeRatesSince(ctx, pgtype.Timestamptz{Time: since, Valid: true})
	if err != nil {
		return FXGapReport{}, fmt.Errorf("list exchange rates for fx gap: %w", err)
	}

	// Build daily map with latest rate per day for each source
	type dailyPair struct {
		bcv decimal.Decimal
		p2p decimal.Decimal
	}
	dayMap := make(map[string]*dailyPair)
	var latestBCV, latestP2P decimal.Decimal

	for _, r := range rates {
		dayKey := r.RecordedAt.Time.UTC().Format("2006-01-02")
		entry, ok := dayMap[dayKey]
		if !ok {
			entry = &dailyPair{}
			dayMap[dayKey] = entry
		}
		if r.Source == "BCV" {
			entry.bcv = r.Rate
			latestBCV = r.Rate
		} else if r.Source == "Binance P2P" {
			entry.p2p = r.Rate
			latestP2P = r.Rate
		}
	}

	// Fallback to latest ever recorded if none in the N-day window
	if !latestBCV.IsPositive() {
		if r, err := s.queries.GetLatestExchangeRateByPairAndSource(ctx, sqlc.GetLatestExchangeRateByPairAndSourceParams{
			FromCurrency: "USD",
			ToCurrency:   "VES",
			Source:       "BCV",
		}); err == nil {
			latestBCV = r.Rate
		}
	}
	if !latestP2P.IsPositive() {
		if r, err := s.queries.GetLatestExchangeRateByPairAndSource(ctx, sqlc.GetLatestExchangeRateByPairAndSourceParams{
			FromCurrency: "USDT",
			ToCurrency:   "VES",
			Source:       "Binance P2P",
		}); err == nil {
			latestP2P = r.Rate
		} else if r2, err2 := s.queries.GetLatestExchangeRateByPairAndSource(ctx, sqlc.GetLatestExchangeRateByPairAndSourceParams{
			FromCurrency: "USD",
			ToCurrency:   "VES",
			Source:       "Binance P2P",
		}); err2 == nil {
			latestP2P = r2.Rate
		}
	}

	daysList := make([]string, 0, len(dayMap))
	for k := range dayMap {
		daysList = append(daysList, k)
	}
	sort.Strings(daysList)

	series := make([]FXGapPoint, 0, len(daysList))
	lastSeenBCV := decimal.Zero
	lastSeenP2P := decimal.Zero
	for _, day := range daysList {
		dp := dayMap[day]
		if dp.bcv.IsPositive() {
			lastSeenBCV = dp.bcv
		}
		if dp.p2p.IsPositive() {
			lastSeenP2P = dp.p2p
		}
		_, pctGap := ComputeFXGap(lastSeenBCV, lastSeenP2P)
		series = append(series, FXGapPoint{
			Date:   day,
			BCV:    lastSeenBCV.Round(6),
			P2P:    lastSeenP2P.Round(6),
			GapPct: pctGap,
		})
	}

	absGap, pctGap := ComputeFXGap(latestBCV, latestP2P)

	// Sum active VES accounts for purchasing-power comparison
	accounts, err := s.queries.ListAccountsWithBalanceByUser(ctx, userID)
	if err != nil {
		return FXGapReport{}, fmt.Errorf("list accounts for fx gap: %w", err)
	}
	totalVES := decimal.Zero
	for _, acc := range accounts {
		if acc.IsActive && acc.CurrencyCode == "VES" {
			totalVES = totalVES.Add(acc.CurrentBalance)
		}
	}

	valuedAtBCV := decimal.Zero
	if latestBCV.IsPositive() {
		valuedAtBCV = totalVES.DivRound(latestBCV, 4)
	}
	valuedAtP2P := decimal.Zero
	if latestP2P.IsPositive() {
		valuedAtP2P = totalVES.DivRound(latestP2P, 4)
	}
	diff := valuedAtBCV.Sub(valuedAtP2P).Round(4)

	return FXGapReport{
		Days:                days,
		BCVRate:             latestBCV.Round(6),
		P2PRate:             latestP2P.Round(6),
		HasBCV:              latestBCV.IsPositive(),
		HasP2P:              latestP2P.IsPositive(),
		AbsoluteGap:         absGap,
		PercentageGap:       pctGap,
		TotalVESBalance:     totalVES.Round(4),
		VESValuedAtBCV:      valuedAtBCV,
		VESValuedAtP2P:      valuedAtP2P,
		PurchasingPowerDiff: diff,
		Series:              series,
	}, nil
}
