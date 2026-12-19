package services

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	"snow/backend/db/sqlc"
)

func (l *inMemoryLedger) ExistsDuplicateCSVTransaction(_ context.Context, arg sqlc.ExistsDuplicateCSVTransactionParams) (bool, error) {
	targetDay := dateOnlyUTC(arg.TransactionDate.Time)
	for _, tx := range l.transactions {
		if tx.UserID == arg.UserID &&
			tx.AccountID == arg.AccountID &&
			tx.Amount.Equal(arg.Amount) &&
			tx.Type == arg.Type &&
			dateOnlyUTC(tx.TransactionDate.Time).Equal(targetDay) &&
			tx.Notes == arg.Notes {
			return true, nil
		}
	}
	return false, nil
}

func TestCSVService_ImportRows_DecimalDatesDuplicatesAndRollback(t *testing.T) {
	ledger := newInMemoryLedger()
	userID := uuid.New()
	usdAcc := uuid.New()

	ledger.users[userID] = sqlc.User{ID: userID, Email: "csv@test.com", DefaultCurrency: "USD"}
	ledger.accounts[usdAcc] = sqlc.Account{ID: usdAcc, UserID: userID, Name: "Banco USD", Type: "banco", CurrencyCode: "USD", InitialBalance: mustDecimal(t, "100.0000")}

	svc := NewCSVService(ledger, ledger)
	ctx := context.Background()

	rows := []CSVImportRow{
		{Date: "18/12/2026", Amount: "-12,50", Description: "Café"},
		{Date: "18/12/2026", Amount: "250.00", Description: "Depósito cliente"},
	}

	res1, err := svc.ImportRows(ctx, ImportCSVInput{
		UserID:     userID,
		AccountID:  usdAcc,
		DateFormat: "DD/MM/YYYY",
		Rows:       rows,
	})
	if err != nil {
		t.Fatalf("unexpected error importing CSV rows: %v", err)
	}
	if res1.Imported != 2 || res1.SkippedDuplicates != 0 {
		t.Fatalf("expected imported=2 skipped=0, got %+v", res1)
	}
	if got := ledger.currentBalance(usdAcc); !got.Equal(mustDecimal(t, "337.5000")) {
		t.Fatalf("expected balance 337.5000, got %s", got.StringFixed(4))
	}

	// Re-importing the exact same rows must skip duplicates cleanly
	res2, err := svc.ImportRows(ctx, ImportCSVInput{
		UserID:     userID,
		AccountID:  usdAcc,
		DateFormat: "DD/MM/YYYY",
		Rows:       rows,
	})
	if err != nil {
		t.Fatalf("unexpected error on duplicate CSV import: %v", err)
	}
	if res2.Imported != 0 || res2.SkippedDuplicates != 2 {
		t.Fatalf("expected imported=0 skipped=2, got %+v", res2)
	}

	// Invalid row inside batch MUST rollback the entire batch
	_, err = svc.ImportRows(ctx, ImportCSVInput{
		UserID:     userID,
		AccountID:  usdAcc,
		DateFormat: "DD/MM/YYYY",
		Rows: []CSVImportRow{
			{Date: "19/12/2026", Amount: "50.00", Description: "Valid before error"},
			{Date: "not-a-date", Amount: "-10.00", Description: "Broken row"},
		},
	})
	if !errors.Is(err, ErrValidation) {
		t.Fatalf("expected ErrValidation on invalid CSV date, got %v", err)
	}
	if len(ledger.transactions) != 2 {
		t.Fatalf("expected ACID rollback keeping 2 transactions, got %d", len(ledger.transactions))
	}
}
