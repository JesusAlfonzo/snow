package services

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/shopspring/decimal"

	"snow/backend/db/sqlc"
)

type DashboardService struct {
	queries sqlc.Querier
}

type DashboardAccountItem struct {
	ID             uuid.UUID       `json:"id"`
	Name           string          `json:"name"`
	Type           string          `json:"type"`
	CurrencyCode   string          `json:"currency_code"`
	CurrentBalance decimal.Decimal `json:"current_balance"`
	RefugeBalance  decimal.Decimal `json:"refuge_balance"`
	HasRate        bool            `json:"has_rate"`
}

type DashboardRateItem struct {
	FromCurrency string          `json:"from_currency"`
	ToCurrency   string          `json:"to_currency"`
	Source       string          `json:"source"`
	Rate         decimal.Decimal `json:"rate"`
	RecordedAt   time.Time       `json:"recorded_at"`
}

type MonthlyEvolutionItem struct {
	Month   string          `json:"month"`
	Income  decimal.Decimal `json:"income"`
	Expense decimal.Decimal `json:"expense"`
}

type CategoryExpenseItem struct {
	CategoryID   string          `json:"category_id"`
	CategoryName string          `json:"category_name"`
	IsAntExpense bool            `json:"is_ant_expense"`
	TotalRefuge  decimal.Decimal `json:"total_refuge"`
}

type DashboardSummary struct {
	RefugeCurrency      string                 `json:"refuge_currency"`
	TotalNetWorth       decimal.Decimal        `json:"total_net_worth"`
	TotalAntExpenses    decimal.Decimal        `json:"total_ant_expenses"`
	Accounts            []DashboardAccountItem `json:"accounts"`
	LatestRates         []DashboardRateItem    `json:"latest_rates"`
	PendingTransactions []sqlc.Transaction     `json:"pending_transactions"`
	MonthlyEvolution    []MonthlyEvolutionItem `json:"monthly_evolution"`
	ExpenseByCategory   []CategoryExpenseItem  `json:"expense_by_category"`
}

func NewDashboardService(queries sqlc.Querier) *DashboardService {
	return &DashboardService{queries: queries}
}

func (s *DashboardService) GetSummary(ctx context.Context, userID uuid.UUID) (DashboardSummary, error) {
	user, err := s.queries.GetUserByID(ctx, userID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return DashboardSummary{}, ErrNotFound
		}
		return DashboardSummary{}, fmt.Errorf("get user: %w", err)
	}
	refugeCurrency := user.DefaultCurrency

	accounts, err := s.queries.ListAccountsWithBalanceByUser(ctx, userID)
	if err != nil {
		return DashboardSummary{}, fmt.Errorf("list accounts: %w", err)
	}

	totalNetWorth := decimal.Zero
	activeAccounts := make([]DashboardAccountItem, 0, len(accounts))
	for _, acc := range accounts {
		if !acc.IsActive {
			continue
		}
		refugeBal := decimal.Zero
		hasRate := false
		if acc.CurrencyCode == refugeCurrency {
			refugeBal = acc.CurrentBalance.Round(4)
			hasRate = true
		} else if _, converted, convErr := resolveRefugeEquivalent(ctx, s.queries, acc.CurrentBalance, acc.CurrencyCode, refugeCurrency, decimal.NullDecimal{}); convErr == nil {
			refugeBal = converted
			hasRate = true
		}
		if hasRate {
			totalNetWorth = totalNetWorth.Add(refugeBal)
		}
		activeAccounts = append(activeAccounts, DashboardAccountItem{
			ID:             acc.ID,
			Name:           acc.Name,
			Type:           acc.Type,
			CurrencyCode:   acc.CurrencyCode,
			CurrentBalance: acc.CurrentBalance,
			RefugeBalance:  refugeBal,
			HasRate:        hasRate,
		})
	}

	// Latest rates per source
	ratePairs := []struct {
		from   string
		to     string
		source string
	}{
		{"USD", "VES", "BCV"},
		{"USDT", "VES", "Binance P2P"},
		{"USD", "VES", "Manual"},
	}
	latestRates := make([]DashboardRateItem, 0, len(ratePairs))
	for _, rp := range ratePairs {
		r, rErr := s.queries.GetLatestExchangeRateByPairAndSource(ctx, sqlc.GetLatestExchangeRateByPairAndSourceParams{
			FromCurrency: rp.from,
			ToCurrency:   rp.to,
			Source:       rp.source,
		})
		if rErr != nil {
			continue
		}
		latestRates = append(latestRates, DashboardRateItem{
			FromCurrency: r.FromCurrency,
			ToCurrency:   r.ToCurrency,
			Source:       r.Source,
			Rate:         r.Rate,
			RecordedAt:   r.RecordedAt.Time,
		})
	}

	// Pending transactions
	pendingTxs, err := s.queries.ListTransactions(ctx, sqlc.ListTransactionsParams{
		UserID: userID,
		Status: pgtype.Text{String: "pendiente", Valid: true},
		Limit:  50,
		Offset: 0,
	})
	if err != nil {
		return DashboardSummary{}, fmt.Errorf("list pending transactions: %w", err)
	}

	// Confirmed transactions in last 6 months for charts
	now := time.Now().UTC()
	sixMonthsAgo := time.Date(now.Year(), now.Month()-5, 1, 0, 0, 0, 0, time.UTC)
	confirmedTxs, err := s.queries.ListTransactions(ctx, sqlc.ListTransactionsParams{
		UserID:   userID,
		Status:   pgtype.Text{String: "confirmado", Valid: true},
		DateFrom: pgtype.Timestamptz{Time: sixMonthsAgo, Valid: true},
		Limit:    2000,
		Offset:   0,
	})
	if err != nil {
		return DashboardSummary{}, fmt.Errorf("list confirmed transactions: %w", err)
	}

	categories, err := s.queries.ListCategoriesByUser(ctx, sqlc.ListCategoriesByUserParams{UserID: userID})
	if err != nil {
		return DashboardSummary{}, fmt.Errorf("list categories: %w", err)
	}
	catMap := make(map[uuid.UUID]sqlc.Category, len(categories))
	for _, c := range categories {
		catMap[c.ID] = c
	}

	monthMap := make(map[string]*MonthlyEvolutionItem, 6)
	monthOrder := make([]string, 0, 6)
	for i := 5; i >= 0; i-- {
		mTime := time.Date(now.Year(), now.Month()-time.Month(i), 1, 0, 0, 0, 0, time.UTC)
		key := mTime.Format("2006-01")
		monthOrder = append(monthOrder, key)
		monthMap[key] = &MonthlyEvolutionItem{
			Month:   key,
			Income:  decimal.Zero,
			Expense: decimal.Zero,
		}
	}

	catTotals := make(map[string]*CategoryExpenseItem)
	totalAntExpenses := decimal.Zero

	for _, tx := range confirmedTxs {
		monthKey := tx.TransactionDate.Time.UTC().Format("2006-01")
		if bucket, ok := monthMap[monthKey]; ok {
			switch tx.Type {
			case "ingreso":
				bucket.Income = bucket.Income.Add(tx.RefugeAmount)
			case "gasto":
				bucket.Expense = bucket.Expense.Add(tx.RefugeAmount)
			}
		}

		if tx.Type == "gasto" {
			catID := "uncategorized"
			catName := "Sin categoría"
			isAnt := false
			if tx.CategoryID.Valid {
				if c, ok := catMap[tx.CategoryID.UUID]; ok {
					catID = c.ID.String()
					catName = c.Name
					isAnt = c.IsAntExpense
				}
			}
			item, ok := catTotals[catID]
			if !ok {
				item = &CategoryExpenseItem{
					CategoryID:   catID,
					CategoryName: catName,
					IsAntExpense: isAnt,
					TotalRefuge:  decimal.Zero,
				}
				catTotals[catID] = item
			}
			item.TotalRefuge = item.TotalRefuge.Add(tx.RefugeAmount)
			if isAnt {
				totalAntExpenses = totalAntExpenses.Add(tx.RefugeAmount)
			}
		}
	}

	evolution := make([]MonthlyEvolutionItem, 0, len(monthOrder))
	for _, k := range monthOrder {
		evolution = append(evolution, *monthMap[k])
	}

	expenseByCategory := make([]CategoryExpenseItem, 0, len(catTotals))
	for _, item := range catTotals {
		expenseByCategory = append(expenseByCategory, *item)
	}
	sort.Slice(expenseByCategory, func(i, j int) bool {
		return expenseByCategory[i].TotalRefuge.GreaterThan(expenseByCategory[j].TotalRefuge)
	})

	return DashboardSummary{
		RefugeCurrency:      refugeCurrency,
		TotalNetWorth:       totalNetWorth.Round(4),
		TotalAntExpenses:    totalAntExpenses.Round(4),
		Accounts:            activeAccounts,
		LatestRates:         latestRates,
		PendingTransactions: pendingTxs,
		MonthlyEvolution:    evolution,
		ExpenseByCategory:   expenseByCategory,
	}, nil
}
