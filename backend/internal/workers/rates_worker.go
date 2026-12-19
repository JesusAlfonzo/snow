package workers

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/hibiken/asynq"
	"github.com/shopspring/decimal"

	"snow/backend/db/sqlc"
	"snow/backend/internal/services"
)

const TaskFetchExchangeRates = "exchange_rates:fetch"

type ExchangeRateCreator interface {
	Create(ctx context.Context, input services.CreateExchangeRateInput) (sqlc.ExchangeRate, error)
}

type RateCacher interface {
	CacheLatestRate(ctx context.Context, fromCurrency, toCurrency, source string, rate decimal.Decimal) error
}

type ExchangeRatesWorker struct {
	rateCreator   ExchangeRateCreator
	rateCacher    RateCacher
	httpClient    *http.Client
	binanceP2PURL string
	bcvURL        string
	logger        *slog.Logger
}

func NewExchangeRatesWorker(
	rateCreator ExchangeRateCreator,
	rateCacher RateCacher,
	binanceP2PURL string,
	bcvURL string,
	logger *slog.Logger,
) *ExchangeRatesWorker {
	return &ExchangeRatesWorker{
		rateCreator: rateCreator,
		rateCacher:  rateCacher,
		httpClient: &http.Client{
			Timeout: 10 * time.Second,
		},
		binanceP2PURL: binanceP2PURL,
		bcvURL:        bcvURL,
		logger:        logger,
	}
}

func NewFetchExchangeRatesTask() *asynq.Task {
	return asynq.NewTask(TaskFetchExchangeRates, nil)
}

// HandleFetchExchangeRates fetches Binance P2P (USDT/VES) and BCV (USD/VES) rates.
// By design (resilience guardrail), failures from either external source are logged
// without failing the worker or overwriting previously persisted valid rates.
func (w *ExchangeRatesWorker) HandleFetchExchangeRates(ctx context.Context, _ *asynq.Task) error {
	if w.binanceP2PURL != "" {
		if rate, err := w.fetchBinanceP2P(ctx); err != nil {
			if w.logger != nil {
				w.logger.Warn("failed to fetch Binance P2P rate; keeping last valid rate", "error", err)
			}
		} else {
			w.persistRate(ctx, "USDT", "VES", "Binance P2P", rate)
		}
	}

	if w.bcvURL != "" {
		if rate, err := w.fetchBCV(ctx); err != nil {
			if w.logger != nil {
				w.logger.Warn("failed to fetch BCV rate; keeping last valid rate", "error", err)
			}
		} else {
			w.persistRate(ctx, "USD", "VES", "BCV", rate)
		}
	}

	return nil
}

func (w *ExchangeRatesWorker) persistRate(ctx context.Context, from, to, source string, rate decimal.Decimal) {
	created, err := w.rateCreator.Create(ctx, services.CreateExchangeRateInput{
		FromCurrency: from,
		ToCurrency:   to,
		Rate:         rate,
		Source:       source,
	})
	if err != nil {
		if w.logger != nil {
			w.logger.Error("failed to persist fetched exchange rate", "source", source, "pair", from+"/"+to, "error", err)
		}
		return
	}

	if w.rateCacher != nil {
		if cacheErr := w.rateCacher.CacheLatestRate(ctx, created.FromCurrency, created.ToCurrency, created.Source, created.Rate); cacheErr != nil && w.logger != nil {
			w.logger.Warn("failed to cache fetched exchange rate in redis", "source", source, "error", cacheErr)
		}
	}

	if w.logger != nil {
		w.logger.Info("persisted automated exchange rate", "source", source, "pair", from+"/"+to, "rate", created.Rate.StringFixed(6))
	}
}

func (w *ExchangeRatesWorker) fetchBinanceP2P(ctx context.Context) (decimal.Decimal, error) {
	payload := map[string]any{
		"asset":         "USDT",
		"fiat":          "VES",
		"merchantCheck": false,
		"page":          1,
		"rows":          10,
		"tradeType":     "BUY",
	}
	bodyBytes, err := json.Marshal(payload)
	if err != nil {
		return decimal.Zero, fmt.Errorf("marshal binance p2p payload: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, w.binanceP2PURL, bytes.NewReader(bodyBytes))
	if err != nil {
		return decimal.Zero, fmt.Errorf("build binance p2p request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "snow-finance-bot/1.0")

	resp, err := w.httpClient.Do(req)
	if err != nil {
		return decimal.Zero, fmt.Errorf("binance p2p http error: %w", err)
	}
	respBytes, readErr := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	closeErr := resp.Body.Close()
	if readErr != nil {
		return decimal.Zero, fmt.Errorf("read binance p2p response: %w", readErr)
	}
	if closeErr != nil {
		return decimal.Zero, fmt.Errorf("close binance p2p response body: %w", closeErr)
	}
	if resp.StatusCode != http.StatusOK {
		return decimal.Zero, fmt.Errorf("binance p2p unexpected status %d", resp.StatusCode)
	}

	return ParseBinanceP2PResponse(respBytes)
}

func (w *ExchangeRatesWorker) fetchBCV(ctx context.Context) (decimal.Decimal, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, w.bcvURL, nil)
	if err != nil {
		return decimal.Zero, fmt.Errorf("build bcv request: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "snow-finance-bot/1.0")

	resp, err := w.httpClient.Do(req)
	if err != nil {
		return decimal.Zero, fmt.Errorf("bcv http error: %w", err)
	}
	respBytes, readErr := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	closeErr := resp.Body.Close()
	if readErr != nil {
		return decimal.Zero, fmt.Errorf("read bcv response: %w", readErr)
	}
	if closeErr != nil {
		return decimal.Zero, fmt.Errorf("close bcv response body: %w", closeErr)
	}
	if resp.StatusCode != http.StatusOK {
		return decimal.Zero, fmt.Errorf("bcv unexpected status %d", resp.StatusCode)
	}

	return ParseBCVResponse(respBytes)
}

type binanceP2PResponse struct {
	Data []struct {
		Adv struct {
			Price string `json:"price"`
		} `json:"adv"`
	} `json:"data"`
}

// ParseBinanceP2PResponse extracts active ad prices as shopspring/decimal (zero floats)
// and returns the exact arithmetic mean rounded to 6 decimal places.
func ParseBinanceP2PResponse(body []byte) (decimal.Decimal, error) {
	var parsed binanceP2PResponse
	if err := json.Unmarshal(body, &parsed); err != nil {
		return decimal.Zero, fmt.Errorf("decode binance p2p json: %w", err)
	}
	if len(parsed.Data) == 0 {
		return decimal.Zero, errors.New("binance p2p response contains no advertisements")
	}

	sum := decimal.Zero
	validCount := int64(0)
	for _, item := range parsed.Data {
		pStr := strings.TrimSpace(item.Adv.Price)
		if pStr == "" {
			continue
		}
		price, err := decimal.NewFromString(pStr)
		if err != nil || !price.IsPositive() {
			continue
		}
		sum = sum.Add(price)
		validCount++
	}

	if validCount == 0 {
		return decimal.Zero, errors.New("binance p2p response contains no valid positive prices")
	}

	return sum.DivRound(decimal.NewFromInt(validCount), 6), nil
}

// ParseBCVResponse decodes a JSON rate payload using json.Number (never float64)
// and extracts a strictly positive decimal rate from "promedio", "price", or "rate".
func ParseBCVResponse(body []byte) (decimal.Decimal, error) {
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.UseNumber()

	var payload map[string]any
	if err := dec.Decode(&payload); err != nil {
		return decimal.Zero, fmt.Errorf("decode bcv json: %w", err)
	}

	for _, key := range []string{"promedio", "price", "rate"} {
		raw, ok := payload[key]
		if !ok || raw == nil {
			continue
		}
		var strVal string
		switch v := raw.(type) {
		case json.Number:
			strVal = v.String()
		case string:
			strVal = strings.TrimSpace(strings.ReplaceAll(v, ",", "."))
		default:
			continue
		}
		rate, err := decimal.NewFromString(strVal)
		if err == nil && rate.IsPositive() {
			return rate.Round(6), nil
		}
	}

	return decimal.Zero, errors.New("bcv response does not contain a valid positive rate")
}
