-- 1. cards (nunca almacenar número completo ni CVV; solo últimos 4 dígitos)
CREATE TABLE cards (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    account_id UUID NOT NULL REFERENCES accounts(id) ON DELETE RESTRICT,
    name VARCHAR(100) NOT NULL,
    brand VARCHAR(40) NOT NULL,
    last4 VARCHAR(4) NOT NULL CHECK (char_length(last4) = 4 AND last4 ~ '^[0-9]{4}$'),
    card_type VARCHAR(30) NOT NULL CHECK (card_type IN ('credito', 'debito', 'prepago_virtual')),
    currency_code VARCHAR(10) NOT NULL REFERENCES currencies(code),
    credit_limit NUMERIC(18, 4) NOT NULL DEFAULT 0 CHECK (credit_limit >= 0),
    cutoff_day SMALLINT NOT NULL DEFAULT 1 CHECK (cutoff_day >= 1 AND cutoff_day <= 31),
    payment_due_day SMALLINT NOT NULL DEFAULT 15 CHECK (payment_due_day >= 1 AND payment_due_day <= 31),
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_cards_user_id ON cards (user_id);
CREATE INDEX idx_cards_account_id ON cards (account_id);

-- 2. card_installments (compras en cuotas)
CREATE TABLE card_installments (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    card_id UUID NOT NULL REFERENCES cards(id) ON DELETE CASCADE,
    transaction_id UUID REFERENCES transactions(id) ON DELETE SET NULL,
    description VARCHAR(200) NOT NULL,
    total_amount NUMERIC(18, 4) NOT NULL CHECK (total_amount > 0),
    installments_total SMALLINT NOT NULL CHECK (installments_total >= 2),
    installments_paid SMALLINT NOT NULL DEFAULT 0 CHECK (installments_paid >= 0 AND installments_paid <= installments_total),
    installment_amount NUMERIC(18, 4) NOT NULL CHECK (installment_amount > 0),
    next_due_date DATE NOT NULL,
    status VARCHAR(20) NOT NULL DEFAULT 'activa' CHECK (status IN ('activa', 'pagada')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_card_installments_user_id ON card_installments (user_id);
CREATE INDEX idx_card_installments_card_id ON card_installments (card_id);

-- 3. budgets (presupuestos mensuales por categoría)
CREATE TABLE budgets (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    category_id UUID NOT NULL REFERENCES categories(id) ON DELETE CASCADE,
    currency_code VARCHAR(10) NOT NULL DEFAULT 'USD' REFERENCES currencies(code),
    monthly_limit NUMERIC(18, 4) NOT NULL CHECK (monthly_limit > 0),
    alert_threshold_pct SMALLINT NOT NULL DEFAULT 80 CHECK (alert_threshold_pct >= 1 AND alert_threshold_pct <= 100),
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (user_id, category_id)
);

CREATE INDEX idx_budgets_user_id ON budgets (user_id);
