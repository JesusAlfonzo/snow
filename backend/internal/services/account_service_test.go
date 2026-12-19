package services

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

func mustDecimal(t *testing.T, value string) decimal.Decimal {
	t.Helper()
	d, err := decimal.NewFromString(value)
	if err != nil {
		t.Fatalf("invalid decimal %q: %v", value, err)
	}
	return d
}

func TestCalculateAccountBalance_PrecisionAndRules(t *testing.T) {
	accountID := uuid.New()
	otherAccountID := uuid.New()

	initial := mustDecimal(t, "100.1000")

	txs := []BalanceTransaction{
		// Confirmed income: +0.2000 => 100.3000 (classic float trap: 0.1 + 0.2)
		{
			Type:      "ingreso",
			Status:    "confirmado",
			AccountID: accountID,
			Amount:    mustDecimal(t, "0.2000"),
		},
		// Confirmed expense: -25.1250 => 75.1750
		{
			Type:      "gasto",
			Status:    "confirmado",
			AccountID: accountID,
			Amount:    mustDecimal(t, "25.1250"),
		},
		// Confirmed outgoing transfer: -10.0500 => 65.1250
		{
			Type:                 "transferencia",
			Status:               "confirmado",
			AccountID:            accountID,
			DestinationAccountID: uuid.NullUUID{UUID: otherAccountID, Valid: true},
			Amount:               mustDecimal(t, "10.0500"),
		},
		// Confirmed incoming same-currency transfer (destination_amount NULL -> uses amount): +15.0000 => 80.1250
		{
			Type:                 "transferencia",
			Status:               "confirmado",
			AccountID:            otherAccountID,
			DestinationAccountID: uuid.NullUUID{UUID: accountID, Valid: true},
			Amount:               mustDecimal(t, "15.0000"),
		},
		// Confirmed incoming cross-currency transfer (uses destination_amount): +42.3750 => 122.5000
		{
			Type:                 "transferencia",
			Status:               "confirmado",
			AccountID:            otherAccountID,
			DestinationAccountID: uuid.NullUUID{UUID: accountID, Valid: true},
			Amount:               mustDecimal(t, "1500.0000"),
			DestinationAmount:    decimal.NullDecimal{Decimal: mustDecimal(t, "42.3750"), Valid: true},
		},
		// Confirmed exchange adjustment: +0.5000 => 123.0000
		{
			Type:      "ajuste_cambiario",
			Status:    "confirmado",
			AccountID: accountID,
			Amount:    mustDecimal(t, "0.5000"),
		},
		// Pending expense MUST be ignored
		{
			Type:      "gasto",
			Status:    "pendiente",
			AccountID: accountID,
			Amount:    mustDecimal(t, "999.9999"),
		},
		// Pending income MUST be ignored
		{
			Type:      "ingreso",
			Status:    "pendiente",
			AccountID: accountID,
			Amount:    mustDecimal(t, "500.0000"),
		},
		// Unrelated account transaction MUST be ignored
		{
			Type:      "ingreso",
			Status:    "confirmado",
			AccountID: otherAccountID,
			Amount:    mustDecimal(t, "777.0000"),
		},
	}

	got := CalculateAccountBalance(initial, accountID, txs)
	want := mustDecimal(t, "123.0000")

	if !got.Equal(want) {
		t.Fatalf("expected balance %s, got %s", want.StringFixed(4), got.StringFixed(4))
	}
}

func TestAccountService_CreateValidation(t *testing.T) {
	svc := NewAccountService(nil)
	userID := uuid.New()

	tests := []struct {
		name  string
		input CreateAccountInput
	}{
		{
			name: "empty name",
			input: CreateAccountInput{
				UserID:         userID,
				Name:           "   ",
				Type:           "banco",
				CurrencyCode:   "USD",
				InitialBalance: decimal.Zero,
			},
		},
		{
			name: "invalid account type",
			input: CreateAccountInput{
				UserID:         userID,
				Name:           "Mi Cuenta",
				Type:           "crypto_exchange",
				CurrencyCode:   "USD",
				InitialBalance: decimal.Zero,
			},
		},
		{
			name: "empty currency code",
			input: CreateAccountInput{
				UserID:         userID,
				Name:           "Mi Cuenta",
				Type:           "wallet",
				CurrencyCode:   "",
				InitialBalance: decimal.Zero,
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := svc.Create(context.Background(), tc.input)
			if !errors.Is(err, ErrValidation) {
				t.Fatalf("expected ErrValidation, got %v", err)
			}
		})
	}
}
