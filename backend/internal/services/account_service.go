package services

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/shopspring/decimal"

	"snow/backend/db/sqlc"
)

var validAccountTypes = map[string]struct{}{
	"banco":           {},
	"efectivo":        {},
	"tarjeta_virtual": {},
	"wallet":          {},
}

type AccountService struct {
	queries sqlc.Querier
}

type CreateAccountInput struct {
	UserID         uuid.UUID
	Name           string
	Type           string
	CurrencyCode   string
	InitialBalance decimal.Decimal
}

type UpdateAccountInput struct {
	ID             uuid.UUID
	UserID         uuid.UUID
	Name           string
	Type           string
	InitialBalance decimal.Decimal
	IsActive       bool
}

type BalanceTransaction struct {
	Type                 string
	Status               string
	AccountID            uuid.UUID
	DestinationAccountID uuid.NullUUID
	Amount               decimal.Decimal
	DestinationAmount    decimal.NullDecimal
}

func NewAccountService(queries sqlc.Querier) *AccountService {
	return &AccountService{queries: queries}
}

// CalculateAccountBalance computes the exact account balance using shopspring/decimal
// from an initial balance plus all confirmed transactions affecting the account.
// This mirrors the SQL calculation in GetAccountWithBalance and ListAccountsWithBalanceByUser.
func CalculateAccountBalance(initialBalance decimal.Decimal, accountID uuid.UUID, txs []BalanceTransaction) decimal.Decimal {
	balance := initialBalance
	for _, tx := range txs {
		if tx.Status != "confirmado" {
			continue
		}

		switch tx.Type {
		case "ingreso":
			if tx.AccountID == accountID {
				balance = balance.Add(tx.Amount)
			}
		case "gasto":
			if tx.AccountID == accountID {
				balance = balance.Sub(tx.Amount)
			}
		case "transferencia":
			if tx.AccountID == accountID {
				balance = balance.Sub(tx.Amount)
			}
			if tx.DestinationAccountID.Valid && tx.DestinationAccountID.UUID == accountID {
				if tx.DestinationAmount.Valid {
					balance = balance.Add(tx.DestinationAmount.Decimal)
				} else {
					balance = balance.Add(tx.Amount)
				}
			}
		case "ajuste_cambiario":
			if tx.AccountID == accountID {
				balance = balance.Add(tx.Amount)
			}
		}
	}
	return balance
}

func (s *AccountService) Create(ctx context.Context, input CreateAccountInput) (sqlc.GetAccountWithBalanceRow, error) {
	name := strings.TrimSpace(input.Name)
	accType := strings.ToLower(strings.TrimSpace(input.Type))
	currency := strings.ToUpper(strings.TrimSpace(input.CurrencyCode))

	if name == "" {
		return sqlc.GetAccountWithBalanceRow{}, validationError("account name is required")
	}
	if _, ok := validAccountTypes[accType]; !ok {
		return sqlc.GetAccountWithBalanceRow{}, validationError("invalid account type: must be banco, efectivo, tarjeta_virtual, or wallet")
	}
	if currency == "" {
		return sqlc.GetAccountWithBalanceRow{}, validationError("currency_code is required")
	}

	created, err := s.queries.CreateAccount(ctx, sqlc.CreateAccountParams{
		UserID:         input.UserID,
		Name:           name,
		Type:           accType,
		CurrencyCode:   currency,
		InitialBalance: input.InitialBalance,
	})
	if err != nil {
		if isPGErrorCode(err, pgCodeForeignKeyViolation) {
			return sqlc.GetAccountWithBalanceRow{}, validationError("unsupported currency_code: %s", currency)
		}
		return sqlc.GetAccountWithBalanceRow{}, fmt.Errorf("create account: %w", err)
	}

	return sqlc.GetAccountWithBalanceRow{
		ID:             created.ID,
		UserID:         created.UserID,
		Name:           created.Name,
		Type:           created.Type,
		CurrencyCode:   created.CurrencyCode,
		InitialBalance: created.InitialBalance,
		IsActive:       created.IsActive,
		CreatedAt:      created.CreatedAt,
		UpdatedAt:      created.UpdatedAt,
		CurrentBalance: created.InitialBalance,
	}, nil
}

func (s *AccountService) GetByID(ctx context.Context, userID, accountID uuid.UUID) (sqlc.GetAccountWithBalanceRow, error) {
	acc, err := s.queries.GetAccountWithBalance(ctx, sqlc.GetAccountWithBalanceParams{
		ID:     accountID,
		UserID: userID,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return sqlc.GetAccountWithBalanceRow{}, ErrNotFound
		}
		return sqlc.GetAccountWithBalanceRow{}, fmt.Errorf("get account with balance: %w", err)
	}
	return acc, nil
}

func (s *AccountService) List(ctx context.Context, userID uuid.UUID) ([]sqlc.ListAccountsWithBalanceByUserRow, error) {
	accounts, err := s.queries.ListAccountsWithBalanceByUser(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("list accounts with balance: %w", err)
	}
	return accounts, nil
}

func (s *AccountService) Update(ctx context.Context, input UpdateAccountInput) (sqlc.GetAccountWithBalanceRow, error) {
	name := strings.TrimSpace(input.Name)
	accType := strings.ToLower(strings.TrimSpace(input.Type))

	if name == "" {
		return sqlc.GetAccountWithBalanceRow{}, validationError("account name is required")
	}
	if _, ok := validAccountTypes[accType]; !ok {
		return sqlc.GetAccountWithBalanceRow{}, validationError("invalid account type: must be banco, efectivo, tarjeta_virtual, or wallet")
	}

	_, err := s.queries.UpdateAccount(ctx, sqlc.UpdateAccountParams{
		ID:             input.ID,
		UserID:         input.UserID,
		Name:           name,
		Type:           accType,
		InitialBalance: input.InitialBalance,
		IsActive:       input.IsActive,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return sqlc.GetAccountWithBalanceRow{}, ErrNotFound
		}
		return sqlc.GetAccountWithBalanceRow{}, fmt.Errorf("update account: %w", err)
	}

	return s.GetByID(ctx, input.UserID, input.ID)
}

func (s *AccountService) Delete(ctx context.Context, userID, accountID uuid.UUID) error {
	rows, err := s.queries.DeleteAccount(ctx, sqlc.DeleteAccountParams{
		ID:     accountID,
		UserID: userID,
	})
	if err != nil {
		if isPGErrorCode(err, pgCodeForeignKeyViolation) {
			return fmt.Errorf("%w: cannot delete account with associated transactions or subscriptions", ErrConflict)
		}
		return fmt.Errorf("delete account: %w", err)
	}
	if rows == 0 {
		return ErrNotFound
	}
	return nil
}
