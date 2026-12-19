package telegram

import (
	"errors"
	"fmt"
	"strings"

	"github.com/shopspring/decimal"
)

type MovementCommand struct {
	Type         string // "gasto" or "ingreso"
	Amount       decimal.Decimal
	AccountName  string
	CategoryName string
	Notes        string
}

type RateCommand struct {
	Rate   decimal.Decimal
	Source string
}

// ParseDecimalAmount parses a strictly positive monetary amount or rate from user input,
// supporting both '.' and ',' as decimal separators (e.g. "12,50" or "12.50") using shopspring/decimal.
func ParseDecimalAmount(raw string) (decimal.Decimal, error) {
	cleaned := strings.TrimSpace(raw)
	if cleaned == "" {
		return decimal.Zero, errors.New("amount cannot be empty")
	}

	// Normalize comma decimal separator (if both '.' and ',' appear, treat last separator as decimal)
	if strings.Contains(cleaned, ",") && !strings.Contains(cleaned, ".") {
		cleaned = strings.ReplaceAll(cleaned, ",", ".")
	} else if strings.Contains(cleaned, ",") && strings.Contains(cleaned, ".") {
		lastComma := strings.LastIndex(cleaned, ",")
		lastDot := strings.LastIndex(cleaned, ".")
		if lastComma > lastDot {
			cleaned = strings.ReplaceAll(cleaned, ".", "")
			cleaned = strings.ReplaceAll(cleaned, ",", ".")
		} else {
			cleaned = strings.ReplaceAll(cleaned, ",", "")
		}
	}

	val, err := decimal.NewFromString(cleaned)
	if err != nil {
		return decimal.Zero, fmt.Errorf("invalid decimal amount %q: %w", raw, err)
	}
	if !val.IsPositive() {
		return decimal.Zero, errors.New("amount must be greater than zero")
	}
	return val, nil
}

// ParseMovementCommand parses "/g <monto> <cuenta> <categoria> [nota]" or "/i <monto> <cuenta> <categoria> [nota]".
func ParseMovementCommand(text string) (MovementCommand, error) {
	fields := strings.Fields(strings.TrimSpace(text))
	if len(fields) < 4 {
		return MovementCommand{}, errors.New("formato inválido. Usa: /g <monto> <cuenta> <categoria> [nota]")
	}

	cmd := strings.ToLower(stripBotMention(fields[0]))
	var txType string
	switch cmd {
	case "/g":
		txType = "gasto"
	case "/i":
		txType = "ingreso"
	default:
		return MovementCommand{}, fmt.Errorf("comando no soportado: %s", cmd)
	}

	amount, err := ParseDecimalAmount(fields[1])
	if err != nil {
		return MovementCommand{}, fmt.Errorf("monto inválido: %w", err)
	}

	notes := ""
	if len(fields) > 4 {
		notes = strings.Join(fields[4:], " ")
	}

	return MovementCommand{
		Type:         txType,
		Amount:       amount,
		AccountName:  fields[2],
		CategoryName: fields[3],
		Notes:        notes,
	}, nil
}

// ParseRateCommand parses "/tasa <valor> [fuente]".
func ParseRateCommand(text string) (RateCommand, error) {
	fields := strings.Fields(strings.TrimSpace(text))
	if len(fields) < 2 {
		return RateCommand{}, errors.New("formato inválido. Usa: /tasa <valor> [BCV|Binance P2P|Manual]")
	}

	rate, err := ParseDecimalAmount(fields[1])
	if err != nil {
		return RateCommand{}, fmt.Errorf("tasa inválida: %w", err)
	}

	source := "Manual"
	if len(fields) >= 3 {
		rawSource := strings.ToLower(strings.Join(fields[2:], " "))
		switch rawSource {
		case "bcv":
			source = "BCV"
		case "binance", "binance p2p", "p2p":
			source = "Binance P2P"
		case "manual":
			source = "Manual"
		default:
			return RateCommand{}, errors.New("fuente inválida. Usa: BCV, Binance P2P o Manual")
		}
	}

	return RateCommand{
		Rate:   rate,
		Source: source,
	}, nil
}

func stripBotMention(cmd string) string {
	if idx := strings.Index(cmd, "@"); idx != -1 {
		return cmd[:idx]
	}
	return cmd
}
