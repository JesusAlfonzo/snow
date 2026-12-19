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
	validAssetTypes = map[string]struct{}{
		"cripto":  {},
		"accion":  {},
		"etf":     {},
		"negocio": {},
		"otro":    {},
	}
	validInvestmentMovementTypes = map[string]struct{}{
		"compra":              {},
		"venta":               {},
		"dividendo":           {},
		"actualizacion_valor": {},
	}
)

type InvestmentService struct {
	queries  sqlc.Querier
	txRunner TxRunner
}

type InvestmentView struct {
	ID            uuid.UUID       `json:"id"`
	UserID        uuid.UUID       `json:"user_id"`
	Name          string          `json:"name"`
	AssetType     string          `json:"asset_type"`
	Symbol        string          `json:"symbol"`
	CurrencyCode  string          `json:"currency_code"`
	Quantity      decimal.Decimal `json:"quantity"`
	CostBasis     decimal.Decimal `json:"cost_basis"`
	CurrentValue  decimal.Decimal `json:"current_value"`
	UnrealizedPnL decimal.Decimal `json:"unrealized_pnl"`
	ROIPct        decimal.Decimal `json:"roi_pct"`
	IsActive      bool            `json:"is_active"`
}

type PortfolioSummary struct {
	CurrencyCode   string           `json:"currency_code"`
	TotalCostBasis decimal.Decimal  `json:"total_cost_basis"`
	TotalValue     decimal.Decimal  `json:"total_value"`
	TotalPnL       decimal.Decimal  `json:"total_pnl"`
	TotalROIPct    decimal.Decimal  `json:"total_roi_pct"`
	Items          []InvestmentView `json:"items"`
}

type CreateInvestmentInput struct {
	UserID       uuid.UUID
	Name         string
	AssetType    string
	Symbol       string
	CurrencyCode string
	Quantity     decimal.Decimal
	CostBasis    decimal.Decimal
	CurrentValue decimal.Decimal
}

type RecordInvestmentMovementInput struct {
	UserID              uuid.UUID
	InvestmentID        uuid.UUID
	AccountID           uuid.NullUUID
	MovementType        string
	QuantityDelta       decimal.Decimal
	Amount              decimal.Decimal
	CurrencyCode        string
	ExchangeRateApplied decimal.NullDecimal
	MovementDate        *time.Time
	Notes               string
}

type InvestmentMovementResult struct {
	Investment InvestmentView          `json:"investment"`
	Movement   sqlc.InvestmentMovement `json:"movement"`
}

func NewInvestmentService(queries sqlc.Querier, txRunner TxRunner) *InvestmentService {
	return &InvestmentService{
		queries:  queries,
		txRunner: txRunner,
	}
}

// ComputeInvestmentMetrics computes unrealized P&L (current_value - cost_basis) and ROI (%)
// using strictly shopspring/decimal, safely protected against division by zero.
func ComputeInvestmentMetrics(costBasis, currentValue decimal.Decimal) (decimal.Decimal, decimal.Decimal) {
	pnl := currentValue.Sub(costBasis).Round(4)
	if !costBasis.IsPositive() {
		return pnl, decimal.Zero
	}
	roi := pnl.Mul(hundred).DivRound(costBasis, 2)
	return pnl, roi
}

func (s *InvestmentService) Create(ctx context.Context, input CreateInvestmentInput) (InvestmentView, error) {
	name := strings.TrimSpace(input.Name)
	assetType := strings.ToLower(strings.TrimSpace(input.AssetType))
	symbol := strings.ToUpper(strings.TrimSpace(input.Symbol))
	currency := strings.ToUpper(strings.TrimSpace(input.CurrencyCode))

	if name == "" {
		return InvestmentView{}, validationError("investment name is required")
	}
	if _, ok := validAssetTypes[assetType]; !ok {
		return InvestmentView{}, validationError("invalid asset_type: must be cripto, accion, etf, negocio, or otro")
	}
	if input.Quantity.IsNegative() || input.CostBasis.IsNegative() || input.CurrentValue.IsNegative() {
		return InvestmentView{}, validationError("quantity, cost_basis, and current_value cannot be negative")
	}

	if currency == "" {
		user, err := s.queries.GetUserByID(ctx, input.UserID)
		if err == nil && user.DefaultCurrency != "" {
			currency = user.DefaultCurrency
		} else {
			currency = "USD"
		}
	}

	currentVal := input.CurrentValue
	if currentVal.IsZero() && input.CostBasis.IsPositive() {
		currentVal = input.CostBasis
	}

	created, err := s.queries.CreateInvestment(ctx, sqlc.CreateInvestmentParams{
		UserID:       input.UserID,
		Name:         name,
		AssetType:    assetType,
		Symbol:       symbol,
		CurrencyCode: currency,
		Quantity:     input.Quantity.Round(8),
		CostBasis:    input.CostBasis.Round(4),
		CurrentValue: currentVal.Round(4),
	})
	if err != nil {
		return InvestmentView{}, fmt.Errorf("create investment: %w", err)
	}

	return toInvestmentView(created), nil
}

func (s *InvestmentService) ListPortfolio(ctx context.Context, userID uuid.UUID) (PortfolioSummary, error) {
	user, err := s.queries.GetUserByID(ctx, userID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return PortfolioSummary{}, ErrNotFound
		}
		return PortfolioSummary{}, fmt.Errorf("get user: %w", err)
	}

	rows, err := s.queries.ListInvestmentsByUser(ctx, userID)
	if err != nil {
		return PortfolioSummary{}, fmt.Errorf("list investments: %w", err)
	}

	totalCost := decimal.Zero
	totalVal := decimal.Zero
	items := make([]InvestmentView, 0, len(rows))
	for _, r := range rows {
		view := toInvestmentView(r)
		if r.IsActive {
			totalCost = totalCost.Add(r.CostBasis)
			totalVal = totalVal.Add(r.CurrentValue)
		}
		items = append(items, view)
	}

	totalPnL, totalROI := ComputeInvestmentMetrics(totalCost, totalVal)

	return PortfolioSummary{
		CurrencyCode:   user.DefaultCurrency,
		TotalCostBasis: totalCost.Round(4),
		TotalValue:     totalVal.Round(4),
		TotalPnL:       totalPnL,
		TotalROIPct:    totalROI,
		Items:          items,
	}, nil
}

func (s *InvestmentService) Delete(ctx context.Context, userID, investmentID uuid.UUID) error {
	rows, err := s.queries.DeleteInvestment(ctx, sqlc.DeleteInvestmentParams{
		ID:     investmentID,
		UserID: userID,
	})
	if err != nil {
		return fmt.Errorf("delete investment: %w", err)
	}
	if rows == 0 {
		return ErrNotFound
	}
	return nil
}

// RecordMovement atomically executes compra, venta, dividendo, or actualizacion_valor inside pgx.Tx,
// optionally creating the linked bank/wallet transaction when account_id is provided.
func (s *InvestmentService) RecordMovement(ctx context.Context, input RecordInvestmentMovementInput) (InvestmentMovementResult, error) {
	movType := strings.ToLower(strings.TrimSpace(input.MovementType))
	if _, ok := validInvestmentMovementTypes[movType]; !ok {
		return InvestmentMovementResult{}, validationError("invalid movement_type: must be compra, venta, dividendo, or actualizacion_valor")
	}
	if input.InvestmentID == uuid.Nil {
		return InvestmentMovementResult{}, validationError("investment_id is required")
	}
	if input.QuantityDelta.IsNegative() {
		return InvestmentMovementResult{}, validationError("quantity_delta cannot be negative")
	}
	if movType != "actualizacion_valor" && !input.Amount.IsPositive() {
		return InvestmentMovementResult{}, validationError("amount must be strictly greater than zero")
	}
	if movType == "actualizacion_valor" && input.Amount.IsNegative() {
		return InvestmentMovementResult{}, validationError("new valuation amount cannot be negative")
	}

	movDate := time.Now().UTC()
	if input.MovementDate != nil && !input.MovementDate.IsZero() {
		movDate = input.MovementDate.UTC()
	}

	var result InvestmentMovementResult
	err := s.txRunner.WithTx(ctx, func(q sqlc.Querier) error {
		user, err := q.GetUserByID(ctx, input.UserID)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
			return fmt.Errorf("get user: %w", err)
		}

		inv, err := q.GetInvestmentByID(ctx, sqlc.GetInvestmentByIDParams{
			ID:     input.InvestmentID,
			UserID: input.UserID,
		})
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
			return fmt.Errorf("get investment: %w", err)
		}

		refugeCurrency := user.DefaultCurrency
		currency := strings.ToUpper(strings.TrimSpace(input.CurrencyCode))
		if currency == "" {
			currency = inv.CurrencyCode
		}

		var linkedAccount *sqlc.Account
		if input.AccountID.Valid {
			acc, accErr := q.GetAccountByID(ctx, sqlc.GetAccountByIDParams{
				ID:     input.AccountID.UUID,
				UserID: input.UserID,
			})
			if accErr != nil {
				if errors.Is(accErr, pgx.ErrNoRows) {
					return validationError("account not found or does not belong to user")
				}
				return fmt.Errorf("get linked account: %w", accErr)
			}
			linkedAccount = &acc
			currency = acc.CurrencyCode
		}

		rateApplied, refAmount, err := resolveRefugeEquivalent(
			ctx, q, input.Amount, currency, refugeCurrency, input.ExchangeRateApplied,
		)
		if err != nil {
			return err
		}

		var txID uuid.NullUUID
		if linkedAccount != nil && movType != "actualizacion_valor" {
			txType := "gasto"
			if movType == "venta" || movType == "dividendo" {
				txType = "ingreso"
			}
			notes := strings.TrimSpace(input.Notes)
			if notes == "" {
				notes = fmt.Sprintf("Inversión (%s): %s", movType, inv.Name)
			}
			createdTx, txErr := q.CreateTransaction(ctx, sqlc.CreateTransactionParams{
				UserID:              input.UserID,
				Type:                txType,
				AccountID:           linkedAccount.ID,
				Amount:              input.Amount.Round(4),
				CurrencyCode:        linkedAccount.CurrencyCode,
				ExchangeRateApplied: rateApplied.Round(6),
				RefugeAmount:        refAmount.Round(4),
				RefugeCurrencyCode:  refugeCurrency,
				Status:              "confirmado",
				Origin:              "web",
				TransactionDate:     pgtype.Timestamptz{Time: movDate, Valid: true},
				Notes:               notes,
			})
			if txErr != nil {
				return fmt.Errorf("create investment linked transaction: %w", txErr)
			}
			txID = uuid.NullUUID{UUID: createdTx.ID, Valid: true}
		}

		newQty := inv.Quantity
		newCostBasis := inv.CostBasis
		newCurrentVal := inv.CurrentValue
		recordedRefAmount := refAmount

		switch movType {
		case "compra":
			newQty = inv.Quantity.Add(input.QuantityDelta).Round(8)
			newCostBasis = inv.CostBasis.Add(refAmount).Round(4)
			newCurrentVal = inv.CurrentValue.Add(refAmount).Round(4)

		case "venta":
			if input.QuantityDelta.IsPositive() && input.QuantityDelta.GreaterThan(inv.Quantity) {
				return validationError("sell quantity (%s) exceeds available quantity (%s)", input.QuantityDelta.String(), inv.Quantity.String())
			}
			costReduced := decimal.Zero
			if inv.Quantity.IsPositive() && input.QuantityDelta.IsPositive() {
				costReduced = inv.CostBasis.Mul(input.QuantityDelta).DivRound(inv.Quantity, 4)
				newQty = inv.Quantity.Sub(input.QuantityDelta).Round(8)
			} else if inv.CostBasis.GreaterThan(refAmount) {
				costReduced = refAmount
			} else {
				costReduced = inv.CostBasis
			}
			newCostBasis = inv.CostBasis.Sub(costReduced).Round(4)
			if newCostBasis.IsNegative() {
				newCostBasis = decimal.Zero
			}
			newCurrentVal = inv.CurrentValue.Sub(refAmount).Round(4)
			if newCurrentVal.IsNegative() {
				newCurrentVal = decimal.Zero
			}
			// Store realized gain/loss in ref_amount for P&L reporting
			recordedRefAmount = refAmount.Sub(costReduced).Round(4)

		case "dividendo":
			// Dividend does not change cost_basis or quantity; ref_amount is positive P&L income.

		case "actualizacion_valor":
			// Store valuation delta (newValue - oldValue) in ref_amount for P&L reporting
			recordedRefAmount = refAmount.Sub(inv.CurrentValue).Round(4)
			newCurrentVal = refAmount.Round(4)
		}

		updatedInv, err := q.UpdateInvestmentTotals(ctx, sqlc.UpdateInvestmentTotalsParams{
			ID:           inv.ID,
			UserID:       input.UserID,
			Quantity:     newQty,
			CostBasis:    newCostBasis,
			CurrentValue: newCurrentVal,
		})
		if err != nil {
			return fmt.Errorf("update investment totals: %w", err)
		}

		createdMov, err := q.CreateInvestmentMovement(ctx, sqlc.CreateInvestmentMovementParams{
			UserID:              input.UserID,
			InvestmentID:        inv.ID,
			TransactionID:       txID,
			MovementType:        movType,
			QuantityDelta:       input.QuantityDelta.Round(8),
			Amount:              input.Amount.Round(4),
			CurrencyCode:        currency,
			ExchangeRateApplied: rateApplied.Round(6),
			RefAmount:           recordedRefAmount,
			MovementDate:        pgtype.Timestamptz{Time: movDate, Valid: true},
			Notes:               strings.TrimSpace(input.Notes),
		})
		if err != nil {
			return fmt.Errorf("create investment movement: %w", err)
		}

		result = InvestmentMovementResult{
			Investment: toInvestmentView(updatedInv),
			Movement:   createdMov,
		}
		return nil
	})
	if err != nil {
		return InvestmentMovementResult{}, err
	}

	return result, nil
}

// UpdateValueByNameOrSymbol is a helper for Telegram's `/inv <activo> <nuevo_valor>` command.
func (s *InvestmentService) UpdateValueByNameOrSymbol(ctx context.Context, userID uuid.UUID, query string, newValue decimal.Decimal) (InvestmentView, error) {
	items, err := s.queries.ListInvestmentsByUser(ctx, userID)
	if err != nil {
		return InvestmentView{}, fmt.Errorf("list investments: %w", err)
	}
	target := strings.TrimSpace(query)
	for _, inv := range items {
		if !inv.IsActive {
			continue
		}
		if strings.EqualFold(inv.Name, target) || (inv.Symbol != "" && strings.EqualFold(inv.Symbol, target)) {
			res, err := s.RecordMovement(ctx, RecordInvestmentMovementInput{
				UserID:       userID,
				InvestmentID: inv.ID,
				MovementType: "actualizacion_valor",
				Amount:       newValue,
				CurrencyCode: inv.CurrencyCode,
				Notes:        "Actualización rápida desde Telegram",
			})
			if err != nil {
				return InvestmentView{}, err
			}
			return res.Investment, nil
		}
	}
	return InvestmentView{}, ErrNotFound
}

func toInvestmentView(inv sqlc.Investment) InvestmentView {
	pnl, roi := ComputeInvestmentMetrics(inv.CostBasis, inv.CurrentValue)
	return InvestmentView{
		ID:            inv.ID,
		UserID:        inv.UserID,
		Name:          inv.Name,
		AssetType:     inv.AssetType,
		Symbol:        inv.Symbol,
		CurrencyCode:  inv.CurrencyCode,
		Quantity:      inv.Quantity,
		CostBasis:     inv.CostBasis,
		CurrentValue:  inv.CurrentValue,
		UnrealizedPnL: pnl,
		ROIPct:        roi,
		IsActive:      inv.IsActive,
	}
}
