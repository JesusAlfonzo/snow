-- 1. currencies
CREATE TABLE currencies (
    code VARCHAR(10) PRIMARY KEY,
    name VARCHAR(50) NOT NULL,
    symbol VARCHAR(10) NOT NULL,
    decimals SMALLINT NOT NULL DEFAULT 2 CHECK (decimals >= 0 AND decimals <= 8),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- Seed inicial de monedas
INSERT INTO currencies (code, name, symbol, decimals) VALUES
    ('USD', 'US Dollar', '$', 2),
    ('VES', 'Bolívar Digital', 'Bs.', 2),
    ('EUR', 'Euro', '€', 2),
    ('USDT', 'Tether USD', 'USDT', 4);

-- 2. users
CREATE TABLE users (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    email VARCHAR(255) NOT NULL UNIQUE,
    password_hash TEXT NOT NULL,
    name VARCHAR(100) NOT NULL DEFAULT '',
    default_currency VARCHAR(10) NOT NULL DEFAULT 'USD' REFERENCES currencies(code),
    telegram_chat_id BIGINT UNIQUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 3. exchange_rates (inmutable: nunca sobrescribir tasas históricas)
CREATE TABLE exchange_rates (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    from_currency VARCHAR(10) NOT NULL REFERENCES currencies(code),
    to_currency VARCHAR(10) NOT NULL REFERENCES currencies(code),
    rate NUMERIC(18, 6) NOT NULL CHECK (rate > 0),
    source VARCHAR(30) NOT NULL CHECK (source IN ('BCV', 'Binance P2P', 'Manual')),
    recorded_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CHECK (from_currency <> to_currency)
);

CREATE INDEX idx_exchange_rates_pair_source_recorded
    ON exchange_rates (from_currency, to_currency, source, recorded_at DESC);

-- 4. accounts
CREATE TABLE accounts (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name VARCHAR(100) NOT NULL,
    type VARCHAR(30) NOT NULL CHECK (type IN ('banco', 'efectivo', 'tarjeta_virtual', 'wallet')),
    currency_code VARCHAR(10) NOT NULL REFERENCES currencies(code),
    initial_balance NUMERIC(18, 4) NOT NULL DEFAULT 0,
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_accounts_user_id ON accounts (user_id);

-- 5. categories
CREATE TABLE categories (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name VARCHAR(100) NOT NULL,
    type VARCHAR(20) NOT NULL CHECK (type IN ('ingreso', 'gasto')),
    parent_id UUID REFERENCES categories(id) ON DELETE SET NULL,
    is_ant_expense BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_categories_user_type ON categories (user_id, type);

-- 6. transactions
CREATE TABLE transactions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    type VARCHAR(30) NOT NULL CHECK (type IN ('ingreso', 'gasto', 'transferencia', 'ajuste_cambiario')),
    account_id UUID NOT NULL REFERENCES accounts(id) ON DELETE RESTRICT,
    destination_account_id UUID REFERENCES accounts(id) ON DELETE RESTRICT,
    category_id UUID REFERENCES categories(id) ON DELETE SET NULL,
    amount NUMERIC(18, 4) NOT NULL CHECK (amount > 0),
    currency_code VARCHAR(10) NOT NULL REFERENCES currencies(code),
    destination_amount NUMERIC(18, 4) CHECK (destination_amount IS NULL OR destination_amount > 0),
    destination_currency_code VARCHAR(10) REFERENCES currencies(code),
    exchange_rate_applied NUMERIC(18, 6) NOT NULL CHECK (exchange_rate_applied > 0),
    refuge_amount NUMERIC(18, 4) NOT NULL,
    refuge_currency_code VARCHAR(10) NOT NULL REFERENCES currencies(code),
    status VARCHAR(20) NOT NULL DEFAULT 'confirmado' CHECK (status IN ('confirmado', 'pendiente')),
    origin VARCHAR(20) NOT NULL DEFAULT 'web' CHECK (origin IN ('web', 'telegram', 'csv', 'suscripcion')),
    transaction_date TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    notes TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_transactions_user_date ON transactions (user_id, transaction_date DESC);
CREATE INDEX idx_transactions_account_status ON transactions (account_id, status);
CREATE INDEX idx_transactions_dest_account_status ON transactions (destination_account_id, status);

-- 7. debts
CREATE TABLE debts (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    direction VARCHAR(20) NOT NULL CHECK (direction IN ('por_pagar', 'por_cobrar')),
    counterparty VARCHAR(150) NOT NULL,
    original_amount NUMERIC(18, 4) NOT NULL CHECK (original_amount > 0),
    currency_code VARCHAR(10) NOT NULL REFERENCES currencies(code),
    issued_at DATE NOT NULL DEFAULT CURRENT_DATE,
    due_at DATE,
    status VARCHAR(20) NOT NULL DEFAULT 'abierta' CHECK (status IN ('abierta', 'pagada')),
    notes TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_debts_user_status ON debts (user_id, status);

-- 8. debt_payments (soporte para pagos parciales en divisas cruzadas)
CREATE TABLE debt_payments (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    debt_id UUID NOT NULL REFERENCES debts(id) ON DELETE CASCADE,
    transaction_id UUID NOT NULL REFERENCES transactions(id) ON DELETE RESTRICT,
    amount_in_debt_currency NUMERIC(18, 4) NOT NULL CHECK (amount_in_debt_currency > 0),
    exchange_rate_applied NUMERIC(18, 6) NOT NULL CHECK (exchange_rate_applied > 0),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (debt_id, transaction_id)
);

CREATE INDEX idx_debt_payments_debt_id ON debt_payments (debt_id);
CREATE INDEX idx_debt_payments_transaction_id ON debt_payments (transaction_id);

-- 9. subscriptions
CREATE TABLE subscriptions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name VARCHAR(150) NOT NULL,
    expected_amount NUMERIC(18, 4) NOT NULL CHECK (expected_amount > 0),
    currency_code VARCHAR(10) NOT NULL REFERENCES currencies(code),
    account_id UUID NOT NULL REFERENCES accounts(id) ON DELETE RESTRICT,
    category_id UUID REFERENCES categories(id) ON DELETE SET NULL,
    frequency VARCHAR(20) NOT NULL CHECK (frequency IN ('diaria', 'semanal', 'quincenal', 'mensual', 'trimestral', 'anual')),
    billing_day SMALLINT NOT NULL CHECK (billing_day >= 1 AND billing_day <= 31),
    next_run_at DATE NOT NULL,
    status VARCHAR(20) NOT NULL DEFAULT 'activa' CHECK (status IN ('activa', 'pausada', 'cancelada')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_subscriptions_status_next_run ON subscriptions (status, next_run_at);
CREATE INDEX idx_subscriptions_user_id ON subscriptions (user_id);

-- 10. csv_templates
CREATE TABLE csv_templates (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name VARCHAR(100) NOT NULL,
    default_account_id UUID REFERENCES accounts(id) ON DELETE SET NULL,
    date_format VARCHAR(30) NOT NULL DEFAULT 'DD/MM/YYYY',
    delimiter VARCHAR(5) NOT NULL DEFAULT ',',
    column_mapping JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_csv_templates_user_id ON csv_templates (user_id);
