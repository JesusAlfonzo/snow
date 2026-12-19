package telegram

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/shopspring/decimal"

	"snow/backend/db/sqlc"
	"snow/backend/internal/services"
)

type mockBotSender struct {
	sentMessages []struct {
		chatID int64
		text   string
		markup *InlineKeyboardMarkup
	}
	editedMessages []struct {
		chatID    int64
		messageID int64
		text      string
	}
	answeredCallbacks []string
}

func (m *mockBotSender) SendMessage(_ context.Context, chatID int64, text string, markup *InlineKeyboardMarkup) error {
	m.sentMessages = append(m.sentMessages, struct {
		chatID int64
		text   string
		markup *InlineKeyboardMarkup
	}{chatID: chatID, text: text, markup: markup})
	return nil
}

func (m *mockBotSender) EditMessageText(_ context.Context, chatID int64, messageID int64, text string) error {
	m.editedMessages = append(m.editedMessages, struct {
		chatID    int64
		messageID int64
		text      string
	}{chatID: chatID, messageID: messageID, text: text})
	return nil
}

func (m *mockBotSender) AnswerCallbackQuery(_ context.Context, callbackQueryID string, _ string) error {
	m.answeredCallbacks = append(m.answeredCallbacks, callbackQueryID)
	return nil
}

type memoryStateStore struct {
	codes        map[string]struct{ userID uuid.UUID; expiresAt time.Time }
	pendingEdits map[int64]uuid.UUID
	cachedRates  map[string]decimal.Decimal
}

func newMemoryStateStore() *memoryStateStore {
	return &memoryStateStore{
		codes:        make(map[string]struct{ userID uuid.UUID; expiresAt time.Time }),
		pendingEdits: make(map[int64]uuid.UUID),
		cachedRates:  make(map[string]decimal.Decimal),
	}
}

func (s *memoryStateStore) GenerateAndSaveLinkCode(_ context.Context, userID uuid.UUID) (string, error) {
	code := "482910"
	s.codes[code] = struct {
		userID    uuid.UUID
		expiresAt time.Time
	}{userID: userID, expiresAt: time.Now().Add(LinkCodeTTL)}
	return code, nil
}

func (s *memoryStateStore) ConsumeLinkCode(_ context.Context, code string) (uuid.UUID, error) {
	entry, ok := s.codes[strings.TrimSpace(code)]
	if !ok {
		return uuid.Nil, ErrInvalidLinkCode
	}
	delete(s.codes, strings.TrimSpace(code))
	if time.Now().After(entry.expiresAt) {
		return uuid.Nil, ErrInvalidLinkCode
	}
	return entry.userID, nil
}

func (s *memoryStateStore) SavePendingEdit(_ context.Context, chatID int64, txID uuid.UUID) error {
	s.pendingEdits[chatID] = txID
	return nil
}

func (s *memoryStateStore) ConsumePendingEdit(_ context.Context, chatID int64) (uuid.UUID, error) {
	txID, ok := s.pendingEdits[chatID]
	if !ok {
		return uuid.Nil, ErrNoPendingEdit
	}
	delete(s.pendingEdits, chatID)
	return txID, nil
}

func (s *memoryStateStore) CacheLatestRate(_ context.Context, from, to, source string, rate decimal.Decimal) error {
	s.cachedRates[from+":"+to+":"+source] = rate
	return nil
}

type mockTelegramDB struct {
	sqlc.Querier
	users        map[uuid.UUID]sqlc.User
	transactions map[uuid.UUID]sqlc.Transaction
}

func newMockTelegramDB() *mockTelegramDB {
	return &mockTelegramDB{
		users:        make(map[uuid.UUID]sqlc.User),
		transactions: make(map[uuid.UUID]sqlc.Transaction),
	}
}

func (db *mockTelegramDB) WithTx(_ context.Context, fn func(q sqlc.Querier) error) error {
	return fn(db)
}

func (db *mockTelegramDB) GetUserByTelegramChatID(_ context.Context, chatID pgtype.Int8) (sqlc.User, error) {
	for _, u := range db.users {
		if u.TelegramChatID.Valid && chatID.Valid && u.TelegramChatID.Int64 == chatID.Int64 {
			return u, nil
		}
	}
	return sqlc.User{}, pgx.ErrNoRows
}

func (db *mockTelegramDB) LinkUserTelegramChatID(_ context.Context, arg sqlc.LinkUserTelegramChatIDParams) (sqlc.User, error) {
	u, ok := db.users[arg.ID]
	if !ok {
		return sqlc.User{}, pgx.ErrNoRows
	}
	u.TelegramChatID = arg.TelegramChatID
	db.users[u.ID] = u
	return u, nil
}

func (db *mockTelegramDB) UnlinkUserTelegramChatID(_ context.Context, id uuid.UUID) (sqlc.User, error) {
	u, ok := db.users[id]
	if !ok {
		return sqlc.User{}, pgx.ErrNoRows
	}
	u.TelegramChatID = pgtype.Int8{}
	db.users[u.ID] = u
	return u, nil
}

func (db *mockTelegramDB) GetTransactionByID(_ context.Context, arg sqlc.GetTransactionByIDParams) (sqlc.Transaction, error) {
	tx, ok := db.transactions[arg.ID]
	if !ok || tx.UserID != arg.UserID {
		return sqlc.Transaction{}, pgx.ErrNoRows
	}
	return tx, nil
}

func (db *mockTelegramDB) UpdateTransactionStatus(_ context.Context, arg sqlc.UpdateTransactionStatusParams) (sqlc.Transaction, error) {
	tx, ok := db.transactions[arg.ID]
	if !ok || tx.UserID != arg.UserID {
		return sqlc.Transaction{}, pgx.ErrNoRows
	}
	tx.Status = arg.Status
	db.transactions[tx.ID] = tx
	return tx, nil
}

func (db *mockTelegramDB) UpdateTransactionAmountAndConfirm(_ context.Context, arg sqlc.UpdateTransactionAmountAndConfirmParams) (sqlc.Transaction, error) {
	tx, ok := db.transactions[arg.ID]
	if !ok || tx.UserID != arg.UserID || tx.Status != "pendiente" {
		return sqlc.Transaction{}, pgx.ErrNoRows
	}
	tx.Amount = arg.Amount
	tx.ExchangeRateApplied = arg.ExchangeRateApplied
	tx.RefugeAmount = arg.RefugeAmount
	tx.Status = "confirmado"
	db.transactions[tx.ID] = tx
	return tx, nil
}

func TestParseCommandsAndDecimals(t *testing.T) {
	// Comma and dot decimal parsing
	cases := []struct {
		raw  string
		want string
	}{
		{"12,50", "12.50"},
		{"12.50", "12.50"},
		{"1.234,56", "1234.56"},
		{"1,234.56", "1234.56"},
		{"54,123456", "54.123456"},
	}
	for _, tc := range cases {
		got, err := ParseDecimalAmount(tc.raw)
		if err != nil {
			t.Fatalf("ParseDecimalAmount(%q) unexpected error: %v", tc.raw, err)
		}
		want, _ := decimal.NewFromString(tc.want)
		if !got.Equal(want) {
			t.Fatalf("ParseDecimalAmount(%q) = %s, want %s", tc.raw, got.String(), want.String())
		}
	}

	if _, err := ParseDecimalAmount("-5.00"); err == nil {
		t.Fatal("expected negative amount to fail")
	}
	if _, err := ParseDecimalAmount("0"); err == nil {
		t.Fatal("expected zero amount to fail")
	}

	mov, err := ParseMovementCommand("/g 15,75 Zelle Comida Almuerzo ejecutivo")
	if err != nil {
		t.Fatalf("unexpected error parsing /g command: %v", err)
	}
	if mov.Type != "gasto" || !mov.Amount.Equal(decimal.RequireFromString("15.75")) || mov.AccountName != "Zelle" || mov.CategoryName != "Comida" || mov.Notes != "Almuerzo ejecutivo" {
		t.Fatalf("unexpected parsed movement: %+v", mov)
	}

	rateCmd, err := ParseRateCommand("/tasa 54,85 BCV")
	if err != nil {
		t.Fatalf("unexpected error parsing /tasa command: %v", err)
	}
	if !rateCmd.Rate.Equal(decimal.RequireFromString("54.85")) || rateCmd.Source != "BCV" {
		t.Fatalf("unexpected parsed rate command: %+v", rateCmd)
	}
}

func TestBotHandler_LinkCodeValidationAndExpiry(t *testing.T) {
	db := newMockTelegramDB()
	store := newMemoryStateStore()
	sender := &mockBotSender{}

	userID := uuid.New()
	db.users[userID] = sqlc.User{ID: userID, Email: "alice@example.com", DefaultCurrency: "USD"}

	// Seed an expired code
	store.codes["999999"] = struct {
		userID    uuid.UUID
		expiresAt time.Time
	}{userID: userID, expiresAt: time.Now().Add(-1 * time.Minute)}

	bot := NewBotHandler(sender, store, db, nil, nil, nil, nil, nil)
	ctx := context.Background()
	const chatID int64 = 123456789

	// 1. Expired code must be rejected
	if err := bot.HandleUpdate(ctx, Update{Message: &Message{Chat: Chat{ID: chatID}, Text: "/vincular 999999"}}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if db.users[userID].TelegramChatID.Valid {
		t.Fatal("expired link code must not link user")
	}

	// 2. Valid code links user and is single-use
	code, err := store.GenerateAndSaveLinkCode(ctx, userID)
	if err != nil {
		t.Fatalf("unexpected error generating code: %v", err)
	}
	if err := bot.HandleUpdate(ctx, Update{Message: &Message{Chat: Chat{ID: chatID}, Text: "/vincular " + code}}); err != nil {
		t.Fatalf("unexpected error linking valid code: %v", err)
	}
	if !db.users[userID].TelegramChatID.Valid || db.users[userID].TelegramChatID.Int64 != chatID {
		t.Fatalf("expected user linked to chat %d, got %+v", chatID, db.users[userID].TelegramChatID)
	}

	// 3. Code was deleted from Redis (single-use)
	if _, err := store.ConsumeLinkCode(ctx, code); err == nil {
		t.Fatal("expected link code to be consumed after linking")
	}

	// 4. Unlink works
	if err := bot.HandleUpdate(ctx, Update{Message: &Message{Chat: Chat{ID: chatID}, Text: "/desvincular"}}); err != nil {
		t.Fatalf("unexpected error unlinking: %v", err)
	}
	if db.users[userID].TelegramChatID.Valid {
		t.Fatal("expected user to be unlinked")
	}
}

func TestBotHandler_SubscriptionConfirmAndEditCallbacks(t *testing.T) {
	db := newMockTelegramDB()
	store := newMemoryStateStore()
	sender := &mockBotSender{}

	userID := uuid.New()
	const chatID int64 = 987654321
	db.users[userID] = sqlc.User{
		ID:              userID,
		Email:           "bob@example.com",
		DefaultCurrency: "USD",
		TelegramChatID:  pgtype.Int8{Int64: chatID, Valid: true},
	}

	txConfirmID := uuid.New()
	db.transactions[txConfirmID] = sqlc.Transaction{
		ID:                  txConfirmID,
		UserID:              userID,
		Type:                "gasto",
		Amount:              decimal.RequireFromString("15.9900"),
		CurrencyCode:        "USD",
		ExchangeRateApplied: decimal.RequireFromString("1.000000"),
		RefugeAmount:        decimal.RequireFromString("15.9900"),
		RefugeCurrencyCode:  "USD",
		Status:              "pendiente",
		Origin:              "suscripcion",
	}

	txEditID := uuid.New()
	db.transactions[txEditID] = sqlc.Transaction{
		ID:                  txEditID,
		UserID:              userID,
		Type:                "gasto",
		Amount:              decimal.RequireFromString("10.0000"),
		CurrencyCode:        "USD",
		ExchangeRateApplied: decimal.RequireFromString("1.000000"),
		RefugeAmount:        decimal.RequireFromString("10.0000"),
		RefugeCurrencyCode:  "USD",
		Status:              "pendiente",
		Origin:              "suscripcion",
	}

	txService := services.NewTransactionService(db, db)
	bot := NewBotHandler(sender, store, db, txService, nil, nil, nil, nil)
	ctx := context.Background()

	// 1. Confirm pending subscription via inline button callback
	err := bot.HandleUpdate(ctx, Update{
		CallbackQuery: &CallbackQuery{
			ID:      "cb-1",
			Message: &Message{MessageID: 42, Chat: Chat{ID: chatID}},
			Data:    callbackPrefixConfirm + txConfirmID.String(),
		},
	})
	if err != nil {
		t.Fatalf("unexpected error on confirm callback: %v", err)
	}
	if db.transactions[txConfirmID].Status != "confirmado" {
		t.Fatalf("expected tx status confirmado, got %s", db.transactions[txConfirmID].Status)
	}
	if len(sender.editedMessages) != 1 || !strings.Contains(sender.editedMessages[0].text, "confirmada") {
		t.Fatalf("expected original message to be edited with confirmation, got %+v", sender.editedMessages)
	}

	// 2. Edit amount via inline button callback + reply with comma decimal "18,50"
	err = bot.HandleUpdate(ctx, Update{
		CallbackQuery: &CallbackQuery{
			ID:      "cb-2",
			Message: &Message{MessageID: 43, Chat: Chat{ID: chatID}},
			Data:    callbackPrefixEdit + txEditID.String(),
		},
	})
	if err != nil {
		t.Fatalf("unexpected error on edit callback: %v", err)
	}
	if err := bot.HandleUpdate(ctx, Update{Message: &Message{Chat: Chat{ID: chatID}, Text: "18,50"}}); err != nil {
		t.Fatalf("unexpected error submitting edited amount: %v", err)
	}
	editedTx := db.transactions[txEditID]
	if editedTx.Status != "confirmado" || !editedTx.Amount.Equal(decimal.RequireFromString("18.5000")) {
		t.Fatalf("expected confirmed tx with amount 18.5000, got status=%s amount=%s", editedTx.Status, editedTx.Amount.StringFixed(4))
	}
}
