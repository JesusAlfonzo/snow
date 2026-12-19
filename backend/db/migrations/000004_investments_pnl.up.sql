-- 1. investments (portafolio de activos con cantidades fraccionarias NUMERIC(18,8))
CREATE TABLE investments (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name VARCHAR(120) NOT NULL,
    asset_type VARCHAR(30) NOT NULL CHECK (asset_type IN ('cripto', 'accion', 'etf', 'negocio', 'otro')),
    symbol VARCHAR(20) NOT NULL DEFAULT '',
    currency_code VARCHAR(10) NOT NULL DEFAULT 'USD' REFERENCES currencies(code),
    quantity NUMERIC(18, 8) NOT NULL DEFAULT 0 CHECK (quantity >= 0),
    cost_basis NUMERIC(18, 4) NOT NULL DEFAULT 0 CHECK (cost_basis >= 0),
    current_value NUMERIC(18, 4) NOT NULL DEFAULT 0 CHECK (current_value >= 0),
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_investments_user_id ON investments (user_id);

-- 2. investment_movements (aportes, retiros, dividendos y valoraciones)
CREATE TABLE investment_movements (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    investment_id UUID NOT NULL REFERENCES investments(id) ON DELETE CASCADE,
    transaction_id UUID REFERENCES transactions(id) ON DELETE SET NULL,
    movement_type VARCHAR(30) NOT NULL CHECK (movement_type IN ('compra', 'venta', 'dividendo', 'actualizacion_valor')),
    quantity_delta NUMERIC(18, 8) NOT NULL DEFAULT 0,
    amount NUMERIC(18, 4) NOT NULL CHECK (amount >= 0),
    currency_code VARCHAR(10) NOT NULL REFERENCES currencies(code),
    exchange_rate_applied NUMERIC(18, 6) NOT NULL DEFAULT 1 CHECK (exchange_rate_applied > 0),
    ref_amount NUMERIC(18, 4) NOT NULL,
    movement_date TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    notes TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_investment_movements_user_date ON investment_movements (user_id, movement_date DESC);
CREATE INDEX idx_investment_movements_investment_id ON investment_movements (investment_id);
