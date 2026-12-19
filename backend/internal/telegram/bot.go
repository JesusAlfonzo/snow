package telegram

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/shopspring/decimal"

	"snow/backend/db/sqlc"
	"snow/backend/internal/services"
	"snow/backend/internal/sse"
)

const (
	callbackPrefixConfirm = "sub:confirm:"
	callbackPrefixEdit    = "sub:edit:"
	callbackPrefixSkip    = "sub:skip:"
)

type BotHandler struct {
	sender      BotSender
	store       StateStore
	queries     sqlc.Querier
	txService   *services.TransactionService
	rateService *services.ExchangeRateService
	accService    *services.AccountService
	catService    *services.CategoryService
	budgetService *services.BudgetService
	invService    *services.InvestmentService
	publisher     sse.Publisher
	logger        *slog.Logger
}

func (b *BotHandler) SetAlertHooks(budgetService *services.BudgetService, publisher sse.Publisher) {
	b.budgetService = budgetService
	b.publisher = publisher
}

func (b *BotHandler) SetInvestmentService(invService *services.InvestmentService) {
	b.invService = invService
}

func NewBotHandler(
	sender BotSender,
	store StateStore,
	queries sqlc.Querier,
	txService *services.TransactionService,
	rateService *services.ExchangeRateService,
	accService *services.AccountService,
	catService *services.CategoryService,
	logger *slog.Logger,
) *BotHandler {
	return &BotHandler{
		sender:      sender,
		store:       store,
		queries:     queries,
		txService:   txService,
		rateService: rateService,
		accService:  accService,
		catService:  catService,
		logger:      logger,
	}
}

func (b *BotHandler) HandleUpdate(ctx context.Context, upd Update) error {
	if upd.CallbackQuery != nil {
		return b.handleCallbackQuery(ctx, upd.CallbackQuery)
	}
	if upd.Message != nil && strings.TrimSpace(upd.Message.Text) != "" {
		return b.handleMessage(ctx, upd.Message)
	}
	return nil
}

func (b *BotHandler) NotifyPendingSubscription(ctx context.Context, chatID int64, subscriptionName string, tx sqlc.Transaction) error {
	text := fmt.Sprintf(
		"🔔 Suscripción pendiente de confirmación\n\n• Servicio: %s\n• Monto: %s %s\n• Equivalente refugio: %s %s\n\nSelecciona una acción:",
		subscriptionName,
		tx.Amount.StringFixed(2),
		tx.CurrencyCode,
		tx.RefugeAmount.StringFixed(2),
		tx.RefugeCurrencyCode,
	)

	markup := &InlineKeyboardMarkup{
		InlineKeyboard: [][]InlineKeyboardButton{
			{
				{Text: "✅ Confirmar", CallbackData: callbackPrefixConfirm + tx.ID.String()},
				{Text: "✏️ Editar monto", CallbackData: callbackPrefixEdit + tx.ID.String()},
			},
			{
				{Text: "❌ Omitir", CallbackData: callbackPrefixSkip + tx.ID.String()},
			},
		},
	}

	return b.sender.SendMessage(ctx, chatID, text, markup)
}

func (b *BotHandler) handleMessage(ctx context.Context, msg *Message) error {
	chatID := msg.Chat.ID
	text := strings.TrimSpace(msg.Text)
	fields := strings.Fields(text)
	if len(fields) == 0 {
		return nil
	}

	cmd := strings.ToLower(stripBotMention(fields[0]))

	switch cmd {
	case "/start", "/ayuda", "/help":
		return b.sender.SendMessage(ctx, chatID, helpMessage(), nil)
	case "/vincular":
		return b.handleLink(ctx, chatID, fields)
	case "/desvincular":
		return b.handleUnlink(ctx, chatID)
	}

	// All remaining actions require a linked user
	user, err := b.queries.GetUserByTelegramChatID(ctx, pgtype.Int8{Int64: chatID, Valid: true})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return b.sender.SendMessage(ctx, chatID, "⚠️ Tu chat no está vinculado. Genera un código en la web y envía: /vincular <codigo>", nil)
		}
		return fmt.Errorf("lookup telegram user: %w", err)
	}

	// Check if user is replying with a new amount for a pending subscription edit
	if !strings.HasPrefix(cmd, "/") {
		txID, editErr := b.store.ConsumePendingEdit(ctx, chatID)
		if editErr == nil {
			return b.handlePendingEditAmount(ctx, chatID, user, txID, text)
		}
		if !errors.Is(editErr, ErrNoPendingEdit) {
			return editErr
		}
		return b.sender.SendMessage(ctx, chatID, "No reconocí ese mensaje. Envía /ayuda para ver los comandos disponibles.", nil)
	}

	switch cmd {
	case "/g", "/i":
		return b.handleMovement(ctx, chatID, user, text)
	case "/saldos":
		return b.handleBalances(ctx, chatID, user)
	case "/tasa":
		return b.handleSetRate(ctx, chatID, text)
	case "/tasas":
		return b.handleGetRates(ctx, chatID)
	case "/inv":
		return b.handleUpdateInvestment(ctx, chatID, user, fields)
	default:
		return b.sender.SendMessage(ctx, chatID, "Comando desconocido. Envía /ayuda para ver la lista de comandos.", nil)
	}
}

func (b *BotHandler) handleLink(ctx context.Context, chatID int64, fields []string) error {
	if len(fields) != 2 {
		return b.sender.SendMessage(ctx, chatID, "Uso correcto: /vincular <codigo de 6 dígitos>", nil)
	}

	// Check if chat is already linked
	if existing, err := b.queries.GetUserByTelegramChatID(ctx, pgtype.Int8{Int64: chatID, Valid: true}); err == nil {
		return b.sender.SendMessage(ctx, chatID, fmt.Sprintf("ℹ️ Este chat ya está vinculado a %s. Usa /desvincular si deseas cambiar de cuenta.", existing.Email), nil)
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("check existing telegram link: %w", err)
	}

	userID, err := b.store.ConsumeLinkCode(ctx, fields[1])
	if err != nil {
		if errors.Is(err, ErrInvalidLinkCode) {
			return b.sender.SendMessage(ctx, chatID, "❌ Código inválido o expirado. Genera uno nuevo desde la aplicación web.", nil)
		}
		return err
	}

	linked, err := b.queries.LinkUserTelegramChatID(ctx, sqlc.LinkUserTelegramChatIDParams{
		ID:             userID,
		TelegramChatID: pgtype.Int8{Int64: chatID, Valid: true},
	})
	if err != nil {
		return fmt.Errorf("link telegram chat id: %w", err)
	}

	return b.sender.SendMessage(ctx, chatID, fmt.Sprintf("✅ Cuenta vinculada exitosamente (%s). Envía /ayuda para ver los comandos.", linked.Email), nil)
}

func (b *BotHandler) handleUnlink(ctx context.Context, chatID int64) error {
	user, err := b.queries.GetUserByTelegramChatID(ctx, pgtype.Int8{Int64: chatID, Valid: true})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return b.sender.SendMessage(ctx, chatID, "ℹ️ Este chat no está vinculado a ninguna cuenta.", nil)
		}
		return fmt.Errorf("lookup telegram user for unlink: %w", err)
	}

	if _, err := b.queries.UnlinkUserTelegramChatID(ctx, user.ID); err != nil {
		return fmt.Errorf("unlink telegram chat id: %w", err)
	}

	return b.sender.SendMessage(ctx, chatID, "✅ Cuenta desvinculada correctamente.", nil)
}

func (b *BotHandler) handleMovement(ctx context.Context, chatID int64, user sqlc.User, text string) error {
	parsed, err := ParseMovementCommand(text)
	if err != nil {
		return b.sender.SendMessage(ctx, chatID, "❌ "+err.Error(), nil)
	}

	accounts, err := b.accService.List(ctx, user.ID)
	if err != nil {
		return err
	}

	var matchedAccount *sqlc.ListAccountsWithBalanceByUserRow
	for i := range accounts {
		if accounts[i].IsActive && strings.EqualFold(accounts[i].Name, parsed.AccountName) {
			matchedAccount = &accounts[i]
			break
		}
	}
	if matchedAccount == nil {
		return b.sender.SendMessage(ctx, chatID, fmt.Sprintf("❌ No encontré una cuenta activa llamada %q. Usa /saldos para ver tus cuentas.", parsed.AccountName), nil)
	}

	categories, err := b.catService.List(ctx, user.ID, parsed.Type)
	if err != nil {
		return err
	}

	var matchedCategory *sqlc.Category
	for i := range categories {
		if strings.EqualFold(categories[i].Name, parsed.CategoryName) {
			matchedCategory = &categories[i]
			break
		}
	}
	if matchedCategory == nil {
		return b.sender.SendMessage(ctx, chatID, fmt.Sprintf("❌ No encontré una categoría de %s llamada %q.", parsed.Type, parsed.CategoryName), nil)
	}

	created, err := b.txService.Create(ctx, services.CreateTransactionInput{
		UserID:     user.ID,
		Type:       parsed.Type,
		AccountID:  matchedAccount.ID,
		CategoryID: uuid.NullUUID{UUID: matchedCategory.ID, Valid: true},
		Amount:     parsed.Amount,
		Status:     "confirmado",
		Origin:     "telegram",
		Notes:      parsed.Notes,
	})
	if err != nil {
		return b.sender.SendMessage(ctx, chatID, "❌ No se pudo registrar el movimiento: "+err.Error(), nil)
	}

	label := "Gasto registrado"
	if parsed.Type == "ingreso" {
		label = "Ingreso registrado"
	}

	reply := fmt.Sprintf(
		"✅ %s\n• Cuenta: %s\n• Categoría: %s\n• Monto: %s %s\n• Equivalente refugio: %s %s",
		label,
		matchedAccount.Name,
		matchedCategory.Name,
		created.Amount.StringFixed(2),
		created.CurrencyCode,
		created.RefugeAmount.StringFixed(2),
		created.RefugeCurrencyCode,
	)

	if b.publisher != nil {
		if pubErr := b.publisher.PublishUserEvent(ctx, user.ID, "transaction_created", created); pubErr != nil && b.logger != nil {
			b.logger.Warn("failed to publish telegram transaction sse event", "error", pubErr)
		}
	}

	if parsed.Type == "gasto" && b.budgetService != nil && created.CategoryID.Valid {
		alert, alertErr := b.budgetService.CheckBudgetAlert(ctx, user.ID, created.CategoryID.UUID, created.TransactionDate.Time)
		if alertErr == nil && alert != nil {
			if b.publisher != nil {
				if pubErr := b.publisher.PublishUserEvent(ctx, user.ID, "budget_alert", alert); pubErr != nil && b.logger != nil {
					b.logger.Warn("failed to publish budget_alert sse event", "error", pubErr)
				}
			}
			prefix := "⚠️ Alerta de presupuesto"
			if alert.Status == "excedido" {
				prefix = "🚨 Presupuesto excedido"
			}
			reply += fmt.Sprintf(
				"\n\n%s (%s): %s / %s %s (%s%%)",
				prefix,
				alert.CategoryName,
				alert.SpentAmount.StringFixed(2),
				alert.MonthlyLimit.StringFixed(2),
				alert.CurrencyCode,
				alert.ConsumedPct.StringFixed(1),
			)
		}
	}

	return b.sender.SendMessage(ctx, chatID, reply, nil)
}

func (b *BotHandler) handleBalances(ctx context.Context, chatID int64, user sqlc.User) error {
	accounts, err := b.accService.List(ctx, user.ID)
	if err != nil {
		return err
	}

	var lines []string
	lines = append(lines, "💰 Saldos actuales:")
	totalRefuge := decimal.Zero
	activeCount := 0

	for _, acc := range accounts {
		if !acc.IsActive {
			continue
		}
		activeCount++
		refugeVal, convErr := b.convertToRefuge(ctx, acc.CurrentBalance, acc.CurrencyCode, user.DefaultCurrency)
		if convErr == nil {
			totalRefuge = totalRefuge.Add(refugeVal)
			lines = append(lines, fmt.Sprintf("• %s: %s %s (~%s %s)", acc.Name, acc.CurrentBalance.StringFixed(2), acc.CurrencyCode, refugeVal.StringFixed(2), user.DefaultCurrency))
		} else {
			lines = append(lines, fmt.Sprintf("• %s: %s %s (sin tasa a %s)", acc.Name, acc.CurrentBalance.StringFixed(2), acc.CurrencyCode, user.DefaultCurrency))
		}
	}

	if activeCount == 0 {
		return b.sender.SendMessage(ctx, chatID, "No tienes cuentas activas registradas.", nil)
	}

	lines = append(lines, fmt.Sprintf("\n🏦 Patrimonio estimado: %s %s", totalRefuge.StringFixed(2), user.DefaultCurrency))
	return b.sender.SendMessage(ctx, chatID, strings.Join(lines, "\n"), nil)
}

func (b *BotHandler) handleSetRate(ctx context.Context, chatID int64, text string) error {
	parsed, err := ParseRateCommand(text)
	if err != nil {
		return b.sender.SendMessage(ctx, chatID, "❌ "+err.Error(), nil)
	}

	created, err := b.rateService.Create(ctx, services.CreateExchangeRateInput{
		FromCurrency: "USD",
		ToCurrency:   "VES",
		Rate:         parsed.Rate,
		Source:       parsed.Source,
	})
	if err != nil {
		return b.sender.SendMessage(ctx, chatID, "❌ No se pudo registrar la tasa: "+err.Error(), nil)
	}

	if cacheErr := b.store.CacheLatestRate(ctx, created.FromCurrency, created.ToCurrency, created.Source, created.Rate); cacheErr != nil && b.logger != nil {
		b.logger.Warn("failed to cache latest exchange rate in redis", "error", cacheErr)
	}

	return b.sender.SendMessage(ctx, chatID, fmt.Sprintf("✅ Tasa registrada: 1 %s = %s %s (%s)", created.FromCurrency, created.Rate.StringFixed(4), created.ToCurrency, created.Source), nil)
}

func (b *BotHandler) handleUpdateInvestment(ctx context.Context, chatID int64, user sqlc.User, fields []string) error {
	if b.invService == nil {
		return b.sender.SendMessage(ctx, chatID, "Módulo de inversiones no configurado.", nil)
	}
	if len(fields) < 3 {
		return b.sender.SendMessage(ctx, chatID, "Uso correcto: /inv <activo> <nuevo_valor>\nEj: /inv BTC 1250,50", nil)
	}

	newVal, err := ParseDecimalAmount(fields[len(fields)-1])
	if err != nil {
		return b.sender.SendMessage(ctx, chatID, "❌ Valor inválido: "+err.Error(), nil)
	}
	assetQuery := strings.Join(fields[1:len(fields)-1], " ")

	updated, err := b.invService.UpdateValueByNameOrSymbol(ctx, user.ID, assetQuery, newVal)
	if err != nil {
		return b.sender.SendMessage(ctx, chatID, fmt.Sprintf("❌ No encontré un activo llamado %q.", assetQuery), nil)
	}

	return b.sender.SendMessage(ctx, chatID, fmt.Sprintf(
		"✅ Valor actualizado: %s\n• Valor actual: %s %s\n• Costo base: %s %s\n• Rendimiento: %s %s (%s%%)",
		updated.Name,
		updated.CurrentValue.StringFixed(2), updated.CurrencyCode,
		updated.CostBasis.StringFixed(2), updated.CurrencyCode,
		updated.UnrealizedPnL.StringFixed(2), updated.CurrencyCode,
		updated.ROIPct.StringFixed(2),
	), nil)
}

func (b *BotHandler) handleGetRates(ctx context.Context, chatID int64) error {
	sources := []struct {
		from   string
		to     string
		source string
	}{
		{"USD", "VES", "BCV"},
		{"USDT", "VES", "Binance P2P"},
		{"USD", "VES", "Manual"},
	}

	lines := []string{"📈 Últimas tasas registradas:"}
	foundAny := false
	for _, s := range sources {
		r, err := b.rateService.GetLatest(ctx, s.from, s.to, s.source)
		if err != nil {
			lines = append(lines, fmt.Sprintf("• %s (%s/%s): sin registro", s.source, s.from, s.to))
			continue
		}
		foundAny = true
		lines = append(lines, fmt.Sprintf("• %s (%s/%s): %s", s.source, r.FromCurrency, r.ToCurrency, r.Rate.StringFixed(4)))
	}

	if !foundAny {
		lines = append(lines, "\nUsa /tasa <valor> [fuente] para registrar una tasa.")
	}
	return b.sender.SendMessage(ctx, chatID, strings.Join(lines, "\n"), nil)
}

func (b *BotHandler) handleCallbackQuery(ctx context.Context, cb *CallbackQuery) error {
	if cb.Message == nil {
		return b.sender.AnswerCallbackQuery(ctx, cb.ID, "Mensaje no disponible")
	}

	chatID := cb.Message.Chat.ID
	msgID := cb.Message.MessageID

	user, err := b.queries.GetUserByTelegramChatID(ctx, pgtype.Int8{Int64: chatID, Valid: true})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return b.sender.AnswerCallbackQuery(ctx, cb.ID, "Chat no vinculado")
		}
		return err
	}

	switch {
	case strings.HasPrefix(cb.Data, callbackPrefixConfirm):
		txID, parseErr := uuid.Parse(strings.TrimPrefix(cb.Data, callbackPrefixConfirm))
		if parseErr != nil {
			return b.sender.AnswerCallbackQuery(ctx, cb.ID, "ID de transacción inválido")
		}

		updated, err := b.txService.UpdateStatus(ctx, user.ID, txID, "confirmado")
		if err != nil {
			if ackErr := b.sender.AnswerCallbackQuery(ctx, cb.ID, "Error al confirmar"); ackErr != nil && b.logger != nil {
				b.logger.Warn("failed to answer callback query", "error", ackErr)
			}
			return err
		}

		if err := b.sender.AnswerCallbackQuery(ctx, cb.ID, "Confirmado"); err != nil {
			return err
		}
		edited := fmt.Sprintf("✅ Suscripción confirmada\n• Monto: %s %s\n• Equivalente refugio: %s %s", updated.Amount.StringFixed(2), updated.CurrencyCode, updated.RefugeAmount.StringFixed(2), updated.RefugeCurrencyCode)
		return b.sender.EditMessageText(ctx, chatID, msgID, edited)

	case strings.HasPrefix(cb.Data, callbackPrefixEdit):
		txID, parseErr := uuid.Parse(strings.TrimPrefix(cb.Data, callbackPrefixEdit))
		if parseErr != nil {
			return b.sender.AnswerCallbackQuery(ctx, cb.ID, "ID de transacción inválido")
		}

		if err := b.store.SavePendingEdit(ctx, chatID, txID); err != nil {
			return err
		}
		if err := b.sender.AnswerCallbackQuery(ctx, cb.ID, "Envía el nuevo monto"); err != nil {
			return err
		}
		return b.sender.SendMessage(ctx, chatID, "✏️ Responde con el nuevo monto (ej. 14.99 o 14,99) para actualizar y confirmar esta suscripción.", nil)

	case strings.HasPrefix(cb.Data, callbackPrefixSkip):
		txID, parseErr := uuid.Parse(strings.TrimPrefix(cb.Data, callbackPrefixSkip))
		if parseErr != nil {
			return b.sender.AnswerCallbackQuery(ctx, cb.ID, "ID de transacción inválido")
		}

		if err := b.txService.Delete(ctx, user.ID, txID); err != nil {
			if ackErr := b.sender.AnswerCallbackQuery(ctx, cb.ID, "Error al omitir"); ackErr != nil && b.logger != nil {
				b.logger.Warn("failed to answer callback query", "error", ackErr)
			}
			return err
		}
		if err := b.sender.AnswerCallbackQuery(ctx, cb.ID, "Cobro omitido"); err != nil {
			return err
		}
		return b.sender.EditMessageText(ctx, chatID, msgID, "❌ Cobro de suscripción omitido y descartado.")

	default:
		return b.sender.AnswerCallbackQuery(ctx, cb.ID, "Acción no reconocida")
	}
}

func (b *BotHandler) handlePendingEditAmount(ctx context.Context, chatID int64, user sqlc.User, txID uuid.UUID, rawText string) error {
	newAmount, err := ParseDecimalAmount(rawText)
	if err != nil {
		return b.sender.SendMessage(ctx, chatID, "❌ Monto inválido. Pulsa nuevamente ✏️ Editar monto para intentarlo.", nil)
	}

	updated, err := b.txService.ConfirmWithNewAmount(ctx, user.ID, txID, newAmount)
	if err != nil {
		return b.sender.SendMessage(ctx, chatID, "❌ No se pudo actualizar la suscripción: "+err.Error(), nil)
	}

	return b.sender.SendMessage(ctx, chatID, fmt.Sprintf("✅ Suscripción actualizada y confirmada\n• Nuevo monto: %s %s\n• Equivalente refugio: %s %s", updated.Amount.StringFixed(2), updated.CurrencyCode, updated.RefugeAmount.StringFixed(2), updated.RefugeCurrencyCode), nil)
}

func (b *BotHandler) convertToRefuge(ctx context.Context, amount decimal.Decimal, srcCurrency, refugeCurrency string) (decimal.Decimal, error) {
	if srcCurrency == refugeCurrency {
		return amount.Round(4), nil
	}
	if direct, err := b.rateService.GetLatest(ctx, srcCurrency, refugeCurrency, ""); err == nil {
		return amount.Mul(direct.Rate).Round(4), nil
	}
	if inverse, err := b.rateService.GetLatest(ctx, refugeCurrency, srcCurrency, ""); err == nil {
		return amount.DivRound(inverse.Rate, 4), nil
	}
	return decimal.Zero, services.ErrNotFound
}

func helpMessage() string {
	return strings.Join([]string{
		"❄️ Comandos disponibles:",
		"",
		"• /vincular <codigo> — Vincular tu cuenta web",
		"• /desvincular — Desvincular este chat",
		"• /g <monto> <cuenta> <categoria> [nota] — Registrar gasto",
		"  Ej: /g 12,50 Zelle Comida Almuerzo",
		"• /i <monto> <cuenta> <categoria> [nota] — Registrar ingreso",
		"  Ej: /i 150.00 Zelle Freelance Diseño",
		"• /saldos — Ver saldos por cuenta y patrimonio estimado",
		"• /tasa <valor> [fuente] — Registrar tasa manual (BCV, Binance P2P, Manual)",
		"  Ej: /tasa 54,80 BCV",
		"• /tasas — Ver últimas tasas registradas por fuente",
		"• /inv <activo> <nuevo_valor> — Actualizar valor de inversión (Ej: /inv BTC 1250,50)",
		"• /ayuda — Mostrar esta ayuda",
	}, "\n")
}
