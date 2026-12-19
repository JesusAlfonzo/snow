package services

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"snow/backend/db/sqlc"
)

type stubQuerier struct {
	sqlc.Querier
	createExchangeRateFn func(ctx context.Context, arg sqlc.CreateExchangeRateParams) (sqlc.ExchangeRate, error)
	getLatestByPairFn    func(ctx context.Context, arg sqlc.GetLatestExchangeRateByPairParams) (sqlc.ExchangeRate, error)
	getLatestBySourceFn  func(ctx context.Context, arg sqlc.GetLatestExchangeRateByPairAndSourceParams) (sqlc.ExchangeRate, error)
	createCategoryFn     func(ctx context.Context, arg sqlc.CreateCategoryParams) (sqlc.Category, error)
}

func (s *stubQuerier) CreateExchangeRate(ctx context.Context, arg sqlc.CreateExchangeRateParams) (sqlc.ExchangeRate, error) {
	return s.createExchangeRateFn(ctx, arg)
}

func (s *stubQuerier) GetLatestExchangeRateByPair(ctx context.Context, arg sqlc.GetLatestExchangeRateByPairParams) (sqlc.ExchangeRate, error) {
	return s.getLatestByPairFn(ctx, arg)
}

func (s *stubQuerier) GetLatestExchangeRateByPairAndSource(ctx context.Context, arg sqlc.GetLatestExchangeRateByPairAndSourceParams) (sqlc.ExchangeRate, error) {
	return s.getLatestBySourceFn(ctx, arg)
}

func (s *stubQuerier) CreateCategory(ctx context.Context, arg sqlc.CreateCategoryParams) (sqlc.Category, error) {
	return s.createCategoryFn(ctx, arg)
}

func TestExchangeRateService_ValidationAndPrecision(t *testing.T) {
	var captured sqlc.CreateExchangeRateParams
	stub := &stubQuerier{
		createExchangeRateFn: func(_ context.Context, arg sqlc.CreateExchangeRateParams) (sqlc.ExchangeRate, error) {
			captured = arg
			return sqlc.ExchangeRate{
				ID:           uuid.New(),
				FromCurrency: arg.FromCurrency,
				ToCurrency:   arg.ToCurrency,
				Rate:         arg.Rate,
				Source:       arg.Source,
				RecordedAt:   arg.RecordedAt,
			}, nil
		},
	}

	svc := NewExchangeRateService(stub)

	invalidCases := []struct {
		name  string
		input CreateExchangeRateInput
	}{
		{
			name: "zero rate",
			input: CreateExchangeRateInput{
				FromCurrency: "USD",
				ToCurrency:   "VES",
				Rate:         decimal.Zero,
				Source:       "BCV",
			},
		},
		{
			name: "negative rate",
			input: CreateExchangeRateInput{
				FromCurrency: "USD",
				ToCurrency:   "VES",
				Rate:         mustDecimal(t, "-36.500000"),
				Source:       "BCV",
			},
		},
		{
			name: "same currencies",
			input: CreateExchangeRateInput{
				FromCurrency: "USD",
				ToCurrency:   "usd",
				Rate:         mustDecimal(t, "1.000000"),
				Source:       "Manual",
			},
		},
		{
			name: "invalid source",
			input: CreateExchangeRateInput{
				FromCurrency: "USD",
				ToCurrency:   "VES",
				Rate:         mustDecimal(t, "52.123456"),
				Source:       "UnknownSource",
			},
		},
	}

	for _, tc := range invalidCases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := svc.Create(context.Background(), tc.input)
			if !errors.Is(err, ErrValidation) {
				t.Fatalf("expected ErrValidation, got %v", err)
			}
		})
	}

	exactRate := mustDecimal(t, "54.123456")
	created, err := svc.Create(context.Background(), CreateExchangeRateInput{
		FromCurrency: "usd",
		ToCurrency:   "ves",
		Rate:         exactRate,
		Source:       "BCV",
	})
	if err != nil {
		t.Fatalf("unexpected error creating exchange rate: %v", err)
	}
	if captured.FromCurrency != "USD" || captured.ToCurrency != "VES" {
		t.Fatalf("expected normalized currencies USD->VES, got %s->%s", captured.FromCurrency, captured.ToCurrency)
	}
	if !created.Rate.Equal(exactRate) {
		t.Fatalf("expected exact rate %s, got %s", exactRate.StringFixed(6), created.Rate.StringFixed(6))
	}
}

func TestCategoryService_Validation(t *testing.T) {
	stub := &stubQuerier{
		createCategoryFn: func(_ context.Context, arg sqlc.CreateCategoryParams) (sqlc.Category, error) {
			return sqlc.Category{
				ID:           uuid.New(),
				UserID:       arg.UserID,
				Name:         arg.Name,
				Type:         arg.Type,
				ParentID:     arg.ParentID,
				IsAntExpense: arg.IsAntExpense,
			}, nil
		},
	}

	svc := NewCategoryService(stub)
	userID := uuid.New()

	if _, err := svc.Create(context.Background(), CreateCategoryInput{
		UserID:       userID,
		Name:         "Salario",
		Type:         "ingreso",
		IsAntExpense: true,
	}); !errors.Is(err, ErrValidation) {
		t.Fatalf("expected ErrValidation for is_ant_expense on ingreso, got %v", err)
	}

	catID := uuid.New()
	if _, err := svc.Update(context.Background(), UpdateCategoryInput{
		ID:       catID,
		UserID:   userID,
		Name:     "Cafe",
		Type:     "gasto",
		ParentID: uuid.NullUUID{UUID: catID, Valid: true},
	}); !errors.Is(err, ErrValidation) {
		t.Fatalf("expected ErrValidation for self-parent category, got %v", err)
	}

	cat, err := svc.Create(context.Background(), CreateCategoryInput{
		UserID:       userID,
		Name:         "Café",
		Type:         "gasto",
		IsAntExpense: true,
	})
	if err != nil {
		t.Fatalf("unexpected error creating ant-expense category: %v", err)
	}
	if !cat.IsAntExpense {
		t.Fatal("expected IsAntExpense to be true")
	}
}
