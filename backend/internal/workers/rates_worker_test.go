package workers

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/shopspring/decimal"

	"snow/backend/db/sqlc"
	"snow/backend/internal/services"
)

type stubRateCreator struct {
	created []services.CreateExchangeRateInput
}

func (s *stubRateCreator) Create(_ context.Context, input services.CreateExchangeRateInput) (sqlc.ExchangeRate, error) {
	s.created = append(s.created, input)
	return sqlc.ExchangeRate{
		FromCurrency: input.FromCurrency,
		ToCurrency:   input.ToCurrency,
		Rate:         input.Rate,
		Source:       input.Source,
	}, nil
}

func TestParseBinanceP2PAndBCVResponses(t *testing.T) {
	binancePayload := []byte(`{
		"data": [
			{"adv": {"price": "54.00"}},
			{"adv": {"price": "55.00"}},
			{"adv": {"price": "56.00"}}
		]
	}`)
	gotBinance, err := ParseBinanceP2PResponse(binancePayload)
	if err != nil {
		t.Fatalf("unexpected error parsing Binance P2P payload: %v", err)
	}
	if !gotBinance.Equal(decimal.RequireFromString("55.000000")) {
		t.Fatalf("expected exact average 55.000000, got %s", gotBinance.StringFixed(6))
	}

	bcvPayload := []byte(`{"fuente":"oficial","nombre":"Oficial","promedio":54.123456}`)
	gotBCV, err := ParseBCVResponse(bcvPayload)
	if err != nil {
		t.Fatalf("unexpected error parsing BCV payload: %v", err)
	}
	if !gotBCV.Equal(decimal.RequireFromString("54.123456")) {
		t.Fatalf("expected exact BCV rate 54.123456, got %s", gotBCV.StringFixed(6))
	}

	// Invalid / malformed payloads must return error
	if _, err := ParseBinanceP2PResponse([]byte(`{"data": []}`)); err == nil {
		t.Fatal("expected error for empty Binance P2P data")
	}
	if _, err := ParseBinanceP2PResponse([]byte(`not-json`)); err == nil {
		t.Fatal("expected error for malformed Binance P2P json")
	}
	if _, err := ParseBCVResponse([]byte(`{"promedio": -10}`)); err == nil {
		t.Fatal("expected error for negative BCV rate")
	}
	if _, err := ParseBCVResponse([]byte(`<html>502 Bad Gateway</html>`)); err == nil {
		t.Fatal("expected error for HTML error page from BCV")
	}
}

func TestExchangeRatesWorker_ResilienceOnExternalFailure(t *testing.T) {
	// Failing Binance server (500) + valid BCV server (200)
	failingBinance := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte("internal error"))
	}))
	defer failingBinance.Close()

	validBCV := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"promedio": 54.75}`))
	}))
	defer validBCV.Close()

	creator := &stubRateCreator{}
	worker := NewExchangeRatesWorker(creator, nil, failingBinance.URL, validBCV.URL, nil)

	// Worker MUST NOT return error even though Binance failed, and MUST still persist valid BCV rate
	if err := worker.HandleFetchExchangeRates(context.Background(), NewFetchExchangeRatesTask()); err != nil {
		t.Fatalf("worker must stay resilient on external provider failure, got %v", err)
	}

	if len(creator.created) != 1 {
		t.Fatalf("expected 1 persisted rate (BCV only), got %d", len(creator.created))
	}
	if creator.created[0].Source != "BCV" || !creator.created[0].Rate.Equal(decimal.RequireFromString("54.750000")) {
		t.Fatalf("unexpected persisted rate: %+v", creator.created[0])
	}
}
