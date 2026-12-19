package services

import (
	"context"
	"encoding/json"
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

type CSVService struct {
	queries  sqlc.Querier
	txRunner TxRunner
}

type CreateCSVTemplateInput struct {
	UserID           uuid.UUID
	Name             string
	DefaultAccountID uuid.NullUUID
	DateFormat       string
	Delimiter        string
	ColumnMapping    json.RawMessage
}

type CSVImportRow struct {
	Date        string        `json:"date"`
	Amount      string        `json:"amount"`
	Description string        `json:"description"`
	CategoryID  uuid.NullUUID `json:"category_id"`
}

type ImportCSVInput struct {
	UserID     uuid.UUID
	AccountID  uuid.UUID
	DateFormat string
	Rows       []CSVImportRow
}

type ImportCSVResult struct {
	Imported          int `json:"imported"`
	SkippedDuplicates int `json:"skipped_duplicates"`
}

func NewCSVService(queries sqlc.Querier, txRunner TxRunner) *CSVService {
	return &CSVService{
		queries:  queries,
		txRunner: txRunner,
	}
}

func (s *CSVService) CreateTemplate(ctx context.Context, input CreateCSVTemplateInput) (sqlc.CsvTemplate, error) {
	name := strings.TrimSpace(input.Name)
	if name == "" {
		return sqlc.CsvTemplate{}, validationError("template name is required")
	}

	dateFormat := strings.TrimSpace(input.DateFormat)
	if dateFormat == "" {
		dateFormat = "DD/MM/YYYY"
	}

	delimiter := input.Delimiter
	if delimiter == "" {
		delimiter = ","
	}
	if len(delimiter) > 5 {
		return sqlc.CsvTemplate{}, validationError("delimiter is too long")
	}

	mappingBytes := []byte(input.ColumnMapping)
	if len(mappingBytes) == 0 {
		mappingBytes = []byte("{}")
	}
	if !json.Valid(mappingBytes) {
		return sqlc.CsvTemplate{}, validationError("column_mapping must be valid JSON")
	}

	if input.DefaultAccountID.Valid {
		if _, err := s.queries.GetAccountByID(ctx, sqlc.GetAccountByIDParams{
			ID:     input.DefaultAccountID.UUID,
			UserID: input.UserID,
		}); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return sqlc.CsvTemplate{}, validationError("default_account_id not found or does not belong to user")
			}
			return sqlc.CsvTemplate{}, fmt.Errorf("verify default account: %w", err)
		}
	}

	tpl, err := s.queries.CreateCSVTemplate(ctx, sqlc.CreateCSVTemplateParams{
		UserID:           input.UserID,
		Name:             name,
		DefaultAccountID: input.DefaultAccountID,
		DateFormat:       dateFormat,
		Delimiter:        delimiter,
		ColumnMapping:    mappingBytes,
	})
	if err != nil {
		return sqlc.CsvTemplate{}, fmt.Errorf("create csv template: %w", err)
	}
	return tpl, nil
}

func (s *CSVService) ListTemplates(ctx context.Context, userID uuid.UUID) ([]sqlc.CsvTemplate, error) {
	items, err := s.queries.ListCSVTemplatesByUser(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("list csv templates: %w", err)
	}
	return items, nil
}

func (s *CSVService) DeleteTemplate(ctx context.Context, userID, templateID uuid.UUID) error {
	rows, err := s.queries.DeleteCSVTemplate(ctx, sqlc.DeleteCSVTemplateParams{
		ID:     templateID,
		UserID: userID,
	})
	if err != nil {
		return fmt.Errorf("delete csv template: %w", err)
	}
	if rows == 0 {
		return ErrNotFound
	}
	return nil
}

// ImportRows atomically imports mapped CSV/Excel rows into transactions inside a single pgx.Tx,
// using shopspring/decimal (zero floats) and skipping evident duplicates.
func (s *CSVService) ImportRows(ctx context.Context, input ImportCSVInput) (ImportCSVResult, error) {
	if input.AccountID == uuid.Nil {
		return ImportCSVResult{}, validationError("account_id is required")
	}
	if len(input.Rows) == 0 {
		return ImportCSVResult{}, validationError("at least one row is required for import")
	}

	dateLayout := mapDateFormatToGoLayout(input.DateFormat)

	var result ImportCSVResult
	err := s.txRunner.WithTx(ctx, func(q sqlc.Querier) error {
		user, err := q.GetUserByID(ctx, input.UserID)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
			return fmt.Errorf("get user: %w", err)
		}

		account, err := q.GetAccountByID(ctx, sqlc.GetAccountByIDParams{
			ID:     input.AccountID,
			UserID: input.UserID,
		})
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return validationError("account not found or does not belong to user")
			}
			return fmt.Errorf("get account: %w", err)
		}

		for idx, row := range input.Rows {
			parsedDate, err := parseCSVDate(row.Date, dateLayout)
			if err != nil {
				return validationError("row %d: invalid date %q for format %s", idx+1, row.Date, input.DateFormat)
			}

			signedAmount, err := parseSignedCSVDecimal(row.Amount)
			if err != nil || signedAmount.IsZero() {
				return validationError("row %d: invalid non-zero amount %q", idx+1, row.Amount)
			}

			txType := "ingreso"
			absAmount := signedAmount
			if signedAmount.IsNegative() {
				txType = "gasto"
				absAmount = signedAmount.Abs()
			}
			absAmount = absAmount.Round(4)
			notes := strings.TrimSpace(row.Description)

			exists, err := q.ExistsDuplicateCSVTransaction(ctx, sqlc.ExistsDuplicateCSVTransactionParams{
				UserID:          input.UserID,
				AccountID:       account.ID,
				Amount:          absAmount,
				Type:            txType,
				TransactionDate: pgtype.Timestamptz{Time: parsedDate, Valid: true},
				Notes:           notes,
			})
			if err != nil {
				return fmt.Errorf("check duplicate csv row %d: %w", idx+1, err)
			}
			if exists {
				result.SkippedDuplicates++
				continue
			}

			rateApplied, refugeAmount, err := resolveRefugeEquivalent(
				ctx,
				q,
				absAmount,
				account.CurrencyCode,
				user.DefaultCurrency,
				decimal.NullDecimal{},
			)
			if err != nil {
				return fmt.Errorf("row %d: %w", idx+1, err)
			}

			if _, err := q.CreateTransaction(ctx, sqlc.CreateTransactionParams{
				UserID:              input.UserID,
				Type:                txType,
				AccountID:           account.ID,
				CategoryID:          row.CategoryID,
				Amount:              absAmount,
				CurrencyCode:        account.CurrencyCode,
				ExchangeRateApplied: rateApplied.Round(6),
				RefugeAmount:        refugeAmount.Round(4),
				RefugeCurrencyCode:  user.DefaultCurrency,
				Status:              "confirmado",
				Origin:              "csv",
				TransactionDate:     pgtype.Timestamptz{Time: parsedDate, Valid: true},
				Notes:               notes,
			}); err != nil {
				return fmt.Errorf("insert csv row %d: %w", idx+1, err)
			}
			result.Imported++
		}
		return nil
	})
	if err != nil {
		return ImportCSVResult{}, err
	}

	return result, nil
}

func mapDateFormatToGoLayout(format string) string {
	switch strings.ToUpper(strings.TrimSpace(format)) {
	case "YYYY-MM-DD":
		return "2006-01-02"
	case "MM/DD/YYYY":
		return "01/02/2006"
	case "DD-MM-YYYY":
		return "02-01-2006"
	case "YYYY/MM/DD":
		return "2006/01/02"
	default:
		return "02/01/2006" // DD/MM/YYYY
	}
}

func parseCSVDate(raw, layout string) (time.Time, error) {
	cleaned := strings.TrimSpace(raw)
	if t, err := time.Parse(layout, cleaned); err == nil {
		return t.UTC(), nil
	}
	if t, err := time.Parse(time.RFC3339, cleaned); err == nil {
		return t.UTC(), nil
	}
	return time.Time{}, fmt.Errorf("cannot parse date %q", raw)
}

func parseSignedCSVDecimal(raw string) (decimal.Decimal, error) {
	cleaned := strings.TrimSpace(raw)
	cleaned = strings.ReplaceAll(cleaned, "$", "")
	cleaned = strings.ReplaceAll(cleaned, "€", "")
	cleaned = strings.ReplaceAll(cleaned, "Bs.", "")
	cleaned = strings.ReplaceAll(cleaned, " ", "")

	if cleaned == "" {
		return decimal.Zero, errors.New("empty amount")
	}

	if strings.Contains(cleaned, ",") && !strings.Contains(cleaned, ".") {
		cleaned = strings.ReplaceAll(cleaned, ",", ".")
	} else if strings.Contains(cleaned, ",") && strings.Contains(cleaned, ".") {
		if strings.LastIndex(cleaned, ",") > strings.LastIndex(cleaned, ".") {
			cleaned = strings.ReplaceAll(cleaned, ".", "")
			cleaned = strings.ReplaceAll(cleaned, ",", ".")
		} else {
			cleaned = strings.ReplaceAll(cleaned, ",", "")
		}
	}

	return decimal.NewFromString(cleaned)
}
