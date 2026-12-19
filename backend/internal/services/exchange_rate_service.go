package services

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/shopspring/decimal"

	"snow/backend/db/sqlc"
)

var validExchangeRateSources = map[string]struct{}{
	"BCV":         {},
	"Binance P2P": {},
	"Manual":      {},
}

type ExchangeRateService struct {
	queries sqlc.Querier
}

type CreateExchangeRateInput struct {
	FromCurrency string
	ToCurrency   string
	Rate         decimal.Decimal
	Source       string
	RecordedAt   *time.Time
}

type ListExchangeRatesInput struct {
	FromCurrency string
	ToCurrency   string
	Source       string
	Limit        int32
	Offset       int32
}

func NewExchangeRateService(queries sqlc.Querier) *ExchangeRateService {
	return &ExchangeRateService{queries: queries}
}

func (s *ExchangeRateService) Create(ctx context.Context, input CreateExchangeRateInput) (sqlc.ExchangeRate, error) {
	from := strings.ToUpper(strings.TrimSpace(input.FromCurrency))
	to := strings.ToUpper(strings.TrimSpace(input.ToCurrency))
	source := strings.TrimSpace(input.Source)

	if from == "" || to == "" {
		return sqlc.ExchangeRate{}, validationError("from_currency and to_currency are required")
	}
	if from == to {
		return sqlc.ExchangeRate{}, validationError("from_currency and to_currency must be different")
	}
	if !input.Rate.IsPositive() {
		return sqlc.ExchangeRate{}, validationError("rate must be strictly greater than zero")
	}
	if source == "" {
		source = "Manual"
	}
	if _, ok := validExchangeRateSources[source]; !ok {
		return sqlc.ExchangeRate{}, validationError("invalid source: must be BCV, Binance P2P, or Manual")
	}

	recordedAt := time.Now().UTC()
	if input.RecordedAt != nil && !input.RecordedAt.IsZero() {
		recordedAt = input.RecordedAt.UTC()
	}

	rate, err := s.queries.CreateExchangeRate(ctx, sqlc.CreateExchangeRateParams{
		FromCurrency: from,
		ToCurrency:   to,
		Rate:         input.Rate,
		Source:       source,
		RecordedAt:   pgtype.Timestamptz{Time: recordedAt, Valid: true},
	})
	if err != nil {
		if isPGErrorCode(err, pgCodeForeignKeyViolation) {
			return sqlc.ExchangeRate{}, validationError("unsupported currency code")
		}
		return sqlc.ExchangeRate{}, fmt.Errorf("create exchange rate: %w", err)
	}

	return rate, nil
}

func (s *ExchangeRateService) GetLatest(ctx context.Context, fromCurrency, toCurrency, source string) (sqlc.ExchangeRate, error) {
	from := strings.ToUpper(strings.TrimSpace(fromCurrency))
	to := strings.ToUpper(strings.TrimSpace(toCurrency))
	src := strings.TrimSpace(source)

	if from == "" || to == "" {
		return sqlc.ExchangeRate{}, validationError("from and to currency parameters are required")
	}
	if from == to {
		return sqlc.ExchangeRate{}, validationError("from and to currencies must be different")
	}

	if src != "" {
		if _, ok := validExchangeRateSources[src]; !ok {
			return sqlc.ExchangeRate{}, validationError("invalid source: must be BCV, Binance P2P, or Manual")
		}
	}

	// 1. Try direct pair FROM -> TO
	rate, err := lookupLatestRate(ctx, s.queries, from, to, src)
	if err == nil {
		return rate, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return sqlc.ExchangeRate{}, fmt.Errorf("get latest exchange rate: %w", err)
	}

	// 2. Automatic bidirectional fallback to inverse pair TO -> FROM (1 / rate using shopspring/decimal)
	inverse, err := lookupLatestRate(ctx, s.queries, to, from, src)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return sqlc.ExchangeRate{}, ErrNotFound
		}
		return sqlc.ExchangeRate{}, fmt.Errorf("get latest inverse exchange rate: %w", err)
	}
	if !inverse.Rate.IsPositive() {
		return sqlc.ExchangeRate{}, ErrNotFound
	}

	computedRate := decimal.NewFromInt(1).DivRound(inverse.Rate, 6)
	if !computedRate.IsPositive() {
		return sqlc.ExchangeRate{}, validationError("inverse exchange rate underflow for %s/%s", from, to)
	}

	return sqlc.ExchangeRate{
		ID:           inverse.ID,
		FromCurrency: from,
		ToCurrency:   to,
		Rate:         computedRate,
		Source:       inverse.Source,
		RecordedAt:   inverse.RecordedAt,
		CreatedAt:    inverse.CreatedAt,
	}, nil
}

func lookupLatestRate(ctx context.Context, q sqlc.Querier, from, to, source string) (sqlc.ExchangeRate, error) {
	if source != "" {
		return q.GetLatestExchangeRateByPairAndSource(ctx, sqlc.GetLatestExchangeRateByPairAndSourceParams{
			FromCurrency: from,
			ToCurrency:   to,
			Source:       source,
		})
	}
	return q.GetLatestExchangeRateByPair(ctx, sqlc.GetLatestExchangeRateByPairParams{
		FromCurrency: from,
		ToCurrency:   to,
	})
}

func (s *ExchangeRateService) List(ctx context.Context, input ListExchangeRatesInput) ([]sqlc.ExchangeRate, error) {
	limit := input.Limit
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	offset := input.Offset
	if offset < 0 {
		offset = 0
	}

	params := sqlc.ListExchangeRatesParams{
		Limit:  limit,
		Offset: offset,
	}

	if from := strings.ToUpper(strings.TrimSpace(input.FromCurrency)); from != "" {
		params.FromCurrency = pgtype.Text{String: from, Valid: true}
	}
	if to := strings.ToUpper(strings.TrimSpace(input.ToCurrency)); to != "" {
		params.ToCurrency = pgtype.Text{String: to, Valid: true}
	}
	if src := strings.TrimSpace(input.Source); src != "" {
		if _, ok := validExchangeRateSources[src]; !ok {
			return nil, validationError("invalid source: must be BCV, Binance P2P, or Manual")
		}
		params.Source = pgtype.Text{String: src, Valid: true}
	}

	rates, err := s.queries.ListExchangeRates(ctx, params)
	if err != nil {
		return nil, fmt.Errorf("list exchange rates: %w", err)
	}

	return rates, nil
}
