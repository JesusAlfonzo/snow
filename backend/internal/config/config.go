package config

import (
	"fmt"
	"os"
	"strconv"
)

type Config struct {
	AppEnv            string
	APIPort           string
	DatabaseURL       string
	RedisAddr         string
	RedisPassword     string
	RedisDB           int
	JWTSecret         string
	JWTTTLHours       int
	SubscriptionsCron string
	ExchangeRatesCron string
	TelegramBotToken  string
	BCVRateURL        string
	BinanceP2PURL     string
	FrontendOrigin    string
}

func Load() (Config, error) {
	redisDB, err := getEnvInt("REDIS_DB", 0)
	if err != nil {
		return Config{}, fmt.Errorf("invalid REDIS_DB: %w", err)
	}

	jwtTTLHours, err := getEnvInt("JWT_TTL_HOURS", 24)
	if err != nil {
		return Config{}, fmt.Errorf("invalid JWT_TTL_HOURS: %w", err)
	}
	if jwtTTLHours <= 0 {
		return Config{}, fmt.Errorf("JWT_TTL_HOURS must be positive")
	}

	cfg := Config{
		AppEnv:            getEnv("APP_ENV", "development"),
		APIPort:           getEnv("API_PORT", "8080"),
		DatabaseURL:       getEnv("DATABASE_URL", "postgres://snow:snow_dev_password@localhost:5432/snow_db?sslmode=disable"),
		RedisAddr:         getEnv("REDIS_ADDR", "localhost:6379"),
		RedisPassword:     getEnv("REDIS_PASSWORD", ""),
		RedisDB:           redisDB,
		JWTSecret:         getEnv("JWT_SECRET", "dev_insecure_jwt_secret_change_in_production"),
		JWTTTLHours:       jwtTTLHours,
		SubscriptionsCron: getEnv("SUBSCRIPTIONS_CRON", "0 8 * * *"),
		ExchangeRatesCron: getEnv("EXCHANGE_RATES_CRON", "0 */2 * * *"),
		TelegramBotToken:  getEnv("TELEGRAM_BOT_TOKEN", ""),
		BCVRateURL:        getEnv("BCV_RATE_URL", "https://ve.dolarapi.com/v1/dolares/oficial"),
		BinanceP2PURL:     getEnv("BINANCE_P2P_URL", "https://p2p.binance.com/bapi/c2c/v2/friendly/c2c/adv/search"),
		FrontendOrigin:    getEnv("FRONTEND_ORIGIN", "http://localhost:3000"),
	}

	if cfg.DatabaseURL == "" {
		return Config{}, fmt.Errorf("DATABASE_URL is required")
	}
	if cfg.RedisAddr == "" {
		return Config{}, fmt.Errorf("REDIS_ADDR is required")
	}
	if cfg.JWTSecret == "" {
		return Config{}, fmt.Errorf("JWT_SECRET is required")
	}
	if cfg.AppEnv == "production" && cfg.JWTSecret == "dev_insecure_jwt_secret_change_in_production" {
		return Config{}, fmt.Errorf("JWT_SECRET must be explicitly set in production")
	}

	return cfg, nil
}

func getEnv(key, fallback string) string {
	if value, ok := os.LookupEnv(key); ok {
		return value
	}
	return fallback
}

func getEnvInt(key string, fallback int) (int, error) {
	value, ok := os.LookupEnv(key)
	if !ok || value == "" {
		return fallback, nil
	}
	return strconv.Atoi(value)
}
