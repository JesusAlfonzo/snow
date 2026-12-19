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

var (
	twelve              = decimal.NewFromInt(12)
	defaultAntThreshold = decimal.NewFromInt(5)
)

type BudgetService struct {
	queries sqlc.Querier
}

type CreateBudgetInput struct {
	UserID            uuid.UUID
	CategoryID        uuid.UUID
	CurrencyCode      string
	MonthlyLimit      decimal.Decimal
	AlertThresholdPct int16
}

type UpdateBudgetInput struct {
	ID                uuid.UUID
	UserID            uuid.UUID
	MonthlyLimit      decimal.Decimal
	AlertThresholdPct int16
	IsActive          bool
}

type BudgetSummaryItem struct {
	ID                uuid.UUID       `json:"id"`
	CategoryID        uuid.UUID       `json:"category_id"`
	CategoryName      string          `json:"category_name"`
	CurrencyCode      string          `json:"currency_code"`
	MonthlyLimit      decimal.Decimal `json:"monthly_limit"`
	SpentAmount       decimal.Decimal `json:"spent_amount"`
	RemainingAmount   decimal.Decimal `json:"remaining_amount"`
	ConsumedPct       decimal.Decimal `json:"consumed_pct"`
	AlertThresholdPct int16           `json:"alert_threshold_pct"`
	Status            string          `json:"status"` // "ok", "alerta", "excedido"
	IsActive          bool            `json:"is_active"`
}

type BudgetSummaryResponse struct {
	Month         string              `json:"month"`
	CurrencyCode  string              `json:"currency_code"`
	TotalLimit    decimal.Decimal     `json:"total_limit"`
	TotalSpent    decimal.Decimal     `json:"total_spent"`
	Items         []BudgetSummaryItem `json:"items"`
}

type BudgetAlert struct {
	UserID            uuid.UUID       `json:"user_id"`
	TelegramChatID    pgtype.Int8     `json:"-"`
	CategoryID        uuid.UUID       `json:"category_id"`
	CategoryName      string          `json:"category_name"`
	CurrencyCode      string          `json:"currency_code"`
	MonthlyLimit      decimal.Decimal `json:"monthly_limit"`
	SpentAmount       decimal.Decimal `json:"spent_amount"`
	ConsumedPct       decimal.Decimal `json:"consumed_pct"`
	AlertThresholdPct int16           `json:"alert_threshold_pct"`
	Status            string          `json:"status"` // "alerta" or "excedido"
}

type AntCategoryBreakdown struct {
	CategoryID   string          `json:"category_id"`
	CategoryName string          `json:"category_name"`
	Count        int             `json:"count"`
	TotalRefuge  decimal.Decimal `json:"total_refuge"`
}

type AntExpensesReport struct {
	Month                string                 `json:"month"`
	CurrencyCode         string                 `json:"currency_code"`
	Threshold            decimal.Decimal        `json:"threshold"`
	TotalAntExpenses     decimal.Decimal        `json:"total_ant_expenses"`
	Count                int                    `json:"count"`
	AnnualizedProjection decimal.Decimal        `json:"annualized_projection"`
	TopCategories        []AntCategoryBreakdown `json:"top_categories"`
}

func NewBudgetService(queries sqlc.Querier) *BudgetService {
	return &BudgetService{queries: queries}
}

func (s *BudgetService) Create(ctx context.Context, input CreateBudgetInput) (sqlc.Budget, error) {
	if input.CategoryID == uuid.Nil {
		return sqlc.Budget{}, validationError("category_id is required")
	}
	if !input.MonthlyLimit.IsPositive() {
		return sqlc.Budget{}, validationError("monthly_limit must be strictly greater than zero")
	}
	threshold := input.AlertThresholdPct
	if threshold == 0 {
		threshold = 80
	}
	if threshold < 1 || threshold > 100 {
		return sqlc.Budget{}, validationError("alert_threshold_pct must be between 1 and 100")
	}

	cat, err := s.queries.GetCategoryByID(ctx, sqlc.GetCategoryByIDParams{
		ID:     input.CategoryID,
		UserID: input.UserID,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return sqlc.Budget{}, validationError("category not found or does not belong to user")
		}
		return sqlc.Budget{}, fmt.Errorf("get category for budget: %w", err)
	}
	if cat.Type != "gasto" {
		return sqlc.Budget{}, validationError("budgets can only be created for gasto categories")
	}

	currency := strings.ToUpper(strings.TrimSpace(input.CurrencyCode))
	if currency == "" {
		user, uErr := s.queries.GetUserByID(ctx, input.UserID)
		if uErr == nil && user.DefaultCurrency != "" {
			currency = user.DefaultCurrency
		} else {
			currency = "USD"
		}
	}

	created, err := s.queries.CreateBudget(ctx, sqlc.CreateBudgetParams{
		UserID:            input.UserID,
		CategoryID:        cat.ID,
		CurrencyCode:      currency,
		MonthlyLimit:      input.MonthlyLimit.Round(4),
		AlertThresholdPct: threshold,
	})
	if err != nil {
		if isPGErrorCode(err, pgCodeUniqueViolation) {
			return sqlc.Budget{}, fmt.Errorf("%w: budget already exists for this category", ErrConflict)
		}
		return sqlc.Budget{}, fmt.Errorf("create budget: %w", err)
	}

	return created, nil
}

func (s *BudgetService) List(ctx context.Context, userID uuid.UUID) ([]sqlc.Budget, error) {
	items, err := s.queries.ListBudgetsByUser(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("list budgets: %w", err)
	}
	return items, nil
}

func (s *BudgetService) Update(ctx context.Context, input UpdateBudgetInput) (sqlc.Budget, error) {
	if !input.MonthlyLimit.IsPositive() {
		return sqlc.Budget{}, validationError("monthly_limit must be strictly greater than zero")
	}
	if input.AlertThresholdPct < 1 || input.AlertThresholdPct > 100 {
		return sqlc.Budget{}, validationError("alert_threshold_pct must be between 1 and 100")
	}

	updated, err := s.queries.UpdateBudget(ctx, sqlc.UpdateBudgetParams{
		ID:                input.ID,
		UserID:            input.UserID,
		MonthlyLimit:      input.MonthlyLimit.Round(4),
		AlertThresholdPct: input.AlertThresholdPct,
		IsActive:          input.IsActive,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return sqlc.Budget{}, ErrNotFound
		}
		return sqlc.Budget{}, fmt.Errorf("update budget: %w", err)
	}
	return updated, nil
}

func (s *BudgetService) Delete(ctx context.Context, userID, budgetID uuid.UUID) error {
	rows, err := s.queries.DeleteBudget(ctx, sqlc.DeleteBudgetParams{
		ID:     budgetID,
		UserID: userID,
	})
	if err != nil {
		return fmt.Errorf("delete budget: %w", err)
	}
	if rows == 0 {
		return ErrNotFound
	}
	return nil
}

// GetMonthlySummary computes monthly budget execution per category using confirmed transactions
// in the requested month (YYYY-MM) and exact shopspring/decimal arithmetic.
func (s *BudgetService) GetMonthlySummary(ctx context.Context, userID uuid.UUID, monthStr string) (BudgetSummaryResponse, error) {
	monthStart, monthEnd, normalizedMonth, err := parseMonthRange(monthStr)
	if err != nil {
		return BudgetSummaryResponse{}, err
	}

	user, err := s.queries.GetUserByID(ctx, userID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return BudgetSummaryResponse{}, ErrNotFound
		}
		return BudgetSummaryResponse{}, fmt.Errorf("get user: %w", err)
	}

	budgets, err := s.queries.ListBudgetsByUser(ctx, userID)
	if err != nil {
		return BudgetSummaryResponse{}, fmt.Errorf("list budgets: %w", err)
	}

	categories, err := s.queries.ListCategoriesByUser(ctx, sqlc.ListCategoriesByUserParams{UserID: userID})
	if err != nil {
		return BudgetSummaryResponse{}, fmt.Errorf("list categories: %w", err)
	}
	catNames := make(map[uuid.UUID]string, len(categories))
	for _, c := range categories {
		catNames[c.ID] = c.Name
	}

	spentRows, err := s.queries.SumConfirmedExpensesByCategoryInRange(ctx, sqlc.SumConfirmedExpensesByCategoryInRangeParams{
		UserID:   userID,
		DateFrom: pgtype.Timestamptz{Time: monthStart, Valid: true},
		DateTo:   pgtype.Timestamptz{Time: monthEnd, Valid: true},
	})
	if err != nil {
		return BudgetSummaryResponse{}, fmt.Errorf("sum confirmed expenses by category: %w", err)
	}

	spentMap := make(map[uuid.UUID]decimal.Decimal, len(spentRows))
	for _, r := range spentRows {
		if r.CategoryID.Valid {
			spentMap[r.CategoryID.UUID] = r.TotalSpent
		}
	}

	items := make([]BudgetSummaryItem, 0, len(budgets))
	totalLimit := decimal.Zero
	totalSpent := decimal.Zero

	for _, b := range budgets {
		if !b.IsActive {
			continue
		}
		spent := spentMap[b.CategoryID].Round(4)
		remaining := b.MonthlyLimit.Sub(spent).Round(4)
		pct, status := ComputeBudgetStatus(spent, b.MonthlyLimit, b.AlertThresholdPct)

		totalLimit = totalLimit.Add(b.MonthlyLimit)
		totalSpent = totalSpent.Add(spent)

		items = append(items, BudgetSummaryItem{
			ID:                b.ID,
			CategoryID:        b.CategoryID,
			CategoryName:      catNames[b.CategoryID],
			CurrencyCode:      b.CurrencyCode,
			MonthlyLimit:      b.MonthlyLimit,
			SpentAmount:       spent,
			RemainingAmount:   remaining,
			ConsumedPct:       pct,
			AlertThresholdPct: b.AlertThresholdPct,
			Status:            status,
			IsActive:          b.IsActive,
		})
	}

	sort.Slice(items, func(i, j int) bool {
		return items[i].ConsumedPct.GreaterThan(items[j].ConsumedPct)
	})

	return BudgetSummaryResponse{
		Month:        normalizedMonth,
		CurrencyCode: user.DefaultCurrency,
		TotalLimit:   totalLimit.Round(4),
		TotalSpent:   totalSpent.Round(4),
		Items:        items,
	}, nil
}

// ComputeBudgetStatus computes consumed percentage and status ("ok", "alerta", "excedido")
// using strictly shopspring/decimal.
func ComputeBudgetStatus(spent, limit decimal.Decimal, alertThresholdPct int16) (decimal.Decimal, string) {
	if !limit.IsPositive() {
		return decimal.Zero, "ok"
	}
	pct := spent.Mul(hundred).DivRound(limit, 2)
	if spent.GreaterThanOrEqual(limit) {
		return pct, "excedido"
	}
	if pct.GreaterThanOrEqual(decimal.NewFromInt(int64(alertThresholdPct))) {
		return pct, "alerta"
	}
	return pct, "ok"
}

// CheckBudgetAlert checks whether the user's monthly spending in categoryID has reached
// alert_threshold_pct ("alerta") or 100% ("excedido").
func (s *BudgetService) CheckBudgetAlert(ctx context.Context, userID, categoryID uuid.UUID, asOf time.Time) (*BudgetAlert, error) {
	budget, err := s.queries.GetBudgetByUserAndCategory(ctx, sqlc.GetBudgetByUserAndCategoryParams{
		UserID:     userID,
		CategoryID: categoryID,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("get budget for alert check: %w", err)
	}

	monthStr := asOf.UTC().Format("2006-01")
	monthStart, monthEnd, _, err := parseMonthRange(monthStr)
	if err != nil {
		return nil, err
	}

	spentRows, err := s.queries.SumConfirmedExpensesByCategoryInRange(ctx, sqlc.SumConfirmedExpensesByCategoryInRangeParams{
		UserID:   userID,
		DateFrom: pgtype.Timestamptz{Time: monthStart, Valid: true},
		DateTo:   pgtype.Timestamptz{Time: monthEnd, Valid: true},
	})
	if err != nil {
		return nil, fmt.Errorf("sum expenses for budget alert: %w", err)
	}

	spent := decimal.Zero
	for _, r := range spentRows {
		if r.CategoryID.Valid && r.CategoryID.UUID == categoryID {
			spent = r.TotalSpent
			break
		}
	}

	pct, status := ComputeBudgetStatus(spent, budget.MonthlyLimit, budget.AlertThresholdPct)
	if status == "ok" {
		return nil, nil
	}

	user, err := s.queries.GetUserByID(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("get user for budget alert: %w", err)
	}
	cat, err := s.queries.GetCategoryByID(ctx, sqlc.GetCategoryByIDParams{
		ID:     categoryID,
		UserID: userID,
	})
	catName := "Categoría"
	if err == nil {
		catName = cat.Name
	}

	return &BudgetAlert{
		UserID:            userID,
		TelegramChatID:    user.TelegramChatID,
		CategoryID:        categoryID,
		CategoryName:      catName,
		CurrencyCode:      budget.CurrencyCode,
		MonthlyLimit:      budget.MonthlyLimit,
		SpentAmount:       spent.Round(4),
		ConsumedPct:       pct,
		AlertThresholdPct: budget.AlertThresholdPct,
		Status:            status,
	}, nil
}

// GetAntExpenses analyzes confirmed expenses for a month (YYYY-MM) that are either
// tagged as is_ant_expense OR have refuge_amount <= threshold, returning totals,
// Top 3 categories, and annualized projection using shopspring/decimal.
func (s *BudgetService) GetAntExpenses(ctx context.Context, userID uuid.UUID, monthStr string, threshold decimal.Decimal) (AntExpensesReport, error) {
	monthStart, monthEnd, normalizedMonth, err := parseMonthRange(monthStr)
	if err != nil {
		return AntExpensesReport{}, err
	}
	if !threshold.IsPositive() {
		threshold = defaultAntThreshold
	}

	user, err := s.queries.GetUserByID(ctx, userID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return AntExpensesReport{}, ErrNotFound
		}
		return AntExpensesReport{}, fmt.Errorf("get user: %w", err)
	}

	report, err := s.GetAntExpensesInRange(ctx, userID, user.DefaultCurrency, normalizedMonth, monthStart, monthEnd, threshold)
	if err != nil {
		return AntExpensesReport{}, err
	}
	return report, nil
}

func (s *BudgetService) GetAntExpensesInRange(
	ctx context.Context,
	userID uuid.UUID,
	refugeCurrency string,
	label string,
	dateFrom time.Time,
	dateTo time.Time,
	threshold decimal.Decimal,
) (AntExpensesReport, error) {
	if !threshold.IsPositive() {
		threshold = defaultAntThreshold
	}

	rows, err := s.queries.ListConfirmedExpensesWithCategoryInRange(ctx, sqlc.ListConfirmedExpensesWithCategoryInRangeParams{
		UserID:   userID,
		DateFrom: pgtype.Timestamptz{Time: dateFrom, Valid: true},
		DateTo:   pgtype.Timestamptz{Time: dateTo, Valid: true},
	})
	if err != nil {
		return AntExpensesReport{}, fmt.Errorf("list confirmed expenses for ant analytics: %w", err)
	}

	total := decimal.Zero
	count := 0
	catMap := make(map[string]*AntCategoryBreakdown)

	for _, row := range rows {
		if !row.IsAntExpense && row.RefugeAmount.GreaterThan(threshold) {
			continue
		}
		total = total.Add(row.RefugeAmount)
		count++

		catID := "uncategorized"
		if row.CategoryID.Valid {
			catID = row.CategoryID.UUID.String()
		}
		entry, ok := catMap[catID]
		if !ok {
			entry = &AntCategoryBreakdown{
				CategoryID:   catID,
				CategoryName: row.CategoryName,
				TotalRefuge:  decimal.Zero,
			}
			catMap[catID] = entry
		}
		entry.Count++
		entry.TotalRefuge = entry.TotalRefuge.Add(row.RefugeAmount)
	}

	categories := make([]AntCategoryBreakdown, 0, len(catMap))
	for _, entry := range catMap {
		entry.TotalRefuge = entry.TotalRefuge.Round(4)
		categories = append(categories, *entry)
	}
	sort.Slice(categories, func(i, j int) bool {
		return categories[i].TotalRefuge.GreaterThan(categories[j].TotalRefuge)
	})
	if len(categories) > 3 {
		categories = categories[:3]
	}

	totalRounded := total.Round(4)
	annualized := totalRounded.Mul(twelve).Round(4)

	return AntExpensesReport{
		Month:                label,
		CurrencyCode:         refugeCurrency,
		Threshold:            threshold.Round(4),
		TotalAntExpenses:     totalRounded,
		Count:                count,
		AnnualizedProjection: annualized,
		TopCategories:        categories,
	}, nil
}

func parseMonthRange(monthStr string) (time.Time, time.Time, string, error) {
	trimmed := strings.TrimSpace(monthStr)
	if trimmed == "" {
		now := time.Now().UTC()
		trimmed = now.Format("2006-01")
	}
	parsed, err := time.Parse("2006-01", trimmed)
	if err != nil {
		return time.Time{}, time.Time{}, "", validationError("invalid month parameter %q (expected YYYY-MM)", monthStr)
	}
	start := time.Date(parsed.Year(), parsed.Month(), 1, 0, 0, 0, 0, time.UTC)
	end := start.AddDate(0, 1, 0)
	return start, end, start.Format("2006-01"), nil
}
