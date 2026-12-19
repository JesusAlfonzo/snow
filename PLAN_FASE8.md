# PLAN_FASE8.md — Inversiones, Reporte Real (P&L) y Brecha Cambiaria (Snow)

## 1. Objetivo de la Fase

Completar el núcleo financiero avanzado de **Snow** incorporando:

- **Módulo de Inversiones (Portafolio):** Registro de activos (cripto, acciones, fondos, negocios o bienes de capital), aportes, retiros, actualización de valor actual y cálculo de rendimiento real/no realizado en moneda refugio.
- **Reporte Consolidado de Ganancias y Pérdidas (P&L):** Separación estricta entre ingreso operativo, gastos reales, ganancia/pérdida por inversión y pérdida por inflación / diferencial cambiario.
- **Comparativa de Brecha Cambiaria (Oficial vs. Mercado):** Visualización del mismo saldo o patrimonio valorado a tasa oficial (`BCV`) frente a tasa de mercado (`Binance P2P`), midiendo la brecha real en el tiempo.

---

## 2. Reglas Estrictas e Innegociables (Guardrails)

1. **Precisión financiera absoluta:**
   - Prohibido usar `float` (`float32`, `float64`, `REAL`, `DOUBLE PRECISION`) en PostgreSQL o Go.
   - Usar `NUMERIC(18, 4)` para montos, `NUMERIC(18, 8)` para cantidades de activos fraccionarios (ej. cripto) y `NUMERIC(18, 6)` para tasas de cambio.
   - En Go usar `shopspring/decimal`; en el frontend delegar todos los cálculos de rendimiento, ROI y brecha cambiaria a la API y renderizar con `tabular-nums`.
2. **Base de datos y `sqlc`:**
   - Agregar las nuevas tablas mediante migraciones (`000003_investments_pnl.up.sql` / `.down.sql`) en `backend/db/migrations/`.
   - **Cero ORMs:** SQL puro en `backend/db/queries/` y generación con `sqlc generate`.
3. **Atomicidad (ACID) y multiusuario:**
   - Todo aporte o retiro de una inversión vinculado a una cuenta debe ejecutarse dentro de `pgx.Tx`.
   - Todas las tablas nuevas deben incluir `user_id` con validación estricta de propiedad.
4. **UI consistente:**
   - Mantener `shadcn base UI` (`@base-ui/react`), `lucide-react`, `sonner`, `Skeleton`, `Recharts` y el tema oscuro/claro existente.

---

## 3. Extensiones al Modelo de Datos (Migración `000003`)

- **`investments` (activos del portafolio):**
  - `id`, `user_id`, `name` (ej. `BTC`, `ETF S&P 500`, `Fondo Negocio`), `asset_type` (`cripto`, `accion`, `etf`, `negocio`, `otro`), `symbol` (opcional), `currency_code`, `quantity` (`NUMERIC(18, 8)`), `cost_basis` (`NUMERIC(18, 4)` en moneda refugio), `current_value` (`NUMERIC(18, 4)` en moneda refugio), `is_active`, `created_at`, `updated_at`.
- **`investment_movements` (aportes, retiros y valoraciones):**
  - `id`, `user_id`, `investment_id`, `transaction_id` (opcional si viene de una cuenta), `movement_type` (`compra`, `venta`, `dividendo`, `actualizacion_valor`), `quantity_delta` (`NUMERIC(18, 8)`), `amount` (`NUMERIC(18, 4)`), `currency_code`, `exchange_rate_applied` (`NUMERIC(18, 6)`), `ref_amount` (`NUMERIC(18, 4)`), `movement_date`, `notes`, `created_at`.

---

## 4. Plan de Ejecución por Tareas

### Tarea 8.1: Migración, `sqlc` y Backend de Inversiones

- [ ] Crear migración `000003_investments_pnl.up.sql` y `.down.sql` con `investments` y `investment_movements` (índices y claves foráneas).
- [ ] Escribir queries SQL en `backend/db/queries/` y ejecutar `sqlc generate`.
- [ ] Implementar CRUD de `investments` calculando dinámicamente con `shopspring/decimal`:
  - **Ganancia/Pérdida no realizada:** `current_value - cost_basis`.
  - **ROI (%):** `((current_value - cost_basis) / cost_basis) * 100` (protegido contra división por cero).
- [ ] Implementar flujo transaccional ACID para registrar compra/aporte, venta/retiro, dividendo y actualización de valor de mercado (actualizando `quantity`, `cost_basis` y `current_value`).
- [ ] Opcional: comando rápido en Telegram (`/inv <activo> <nuevo_valor>`) para actualizar el valor de un activo en segundos.

### Tarea 8.2: Backend de Reporte Real (P&L) y Brecha Cambiaria

- [ ] Crear endpoint `GET /analytics/pnl?period=monthly|yearly&year=YYYY&month=MM` que devuelva (todo en moneda refugio usando `shopspring/decimal`):
  - `operating_income`: Suma de ingresos confirmados.
  - `operating_expenses`: Suma de gastos confirmados (excluyendo transferencias).
  - `investment_result`: Dividendos + ganancias/pérdidas realizadas y variación de valoración del portafolio.
  - `fx_inflation_adjustment`: Suma neta de movimientos `ajuste_cambiario` y variación cambiaria sobre saldos en moneda local.
  - `net_result`: Resultado real consolidado.
- [ ] Crear endpoint `GET /analytics/fx-gap?days=30` que devuelva:
  - Tasa actual `BCV` vs. `Binance P2P`, brecha absoluta y brecha porcentual (`((P2P - BCV) / BCV) * 100`).
  - Serie histórica diaria comparando ambas fuentes.
  - Valoración estimada de los saldos en `VES` usando ambas tasas para visualizar la diferencia real de poder adquisitivo.

### Tarea 8.3: Frontend con `shadcn base UI` y `Recharts`

- [ ] Agregar **Inversiones** y **Reportes** a la Sidebar de escritorio y al menú móvil (`Sheet`).
- [ ] **Vista Inversiones:**
  - KPIs superiores: Capital Invertido, Valor Actual del Portafolio y Ganancia/Pérdida Total (`ROI %`).
  - Tabla/tarjetas de activos con tipo (`Badge`), `cost_basis`, `current_value`, rendimiento en color semántico (`emerald`/`rose`) y `tabular-nums`.
  - Modales para **Registrar Aporte/Compra**, **Registrar Retiro/Dividendo** y **Actualizar Valor Actual**.
- [ ] **Vista Reportes (P&L y Brecha Cambiaria):**
  - Selector de periodo (`Mensual` / `Anual`) y tarjetas desglosadas del P&L (`Operativo` vs. `Inversiones` vs. `Inflación/Cambio`).
  - Gráfico en `Recharts` comparando **Tasa Oficial (BCV)** vs. **Binance P2P** en los últimos 30 días + tarjeta de impacto real sobre saldos en `VES`.
- [ ] Estados de carga con `Skeleton` y notificaciones con `sonner`.

### Tarea 8.4: Tests Obligatorios

- [ ] Tests de cálculo de `cost_basis`, ganancia/pérdida no realizada y `ROI (%)` con `shopspring/decimal` (incluyendo división por cero).
- [ ] Tests ACID de aportes/retiros de inversión vinculados a cuentas bancarias.
- [ ] Tests del reporte P&L verificando que las transferencias no se cuenten como gasto ni ingreso.
- [ ] Tests del cálculo de brecha cambiaria (`BCV` vs. `Binance P2P`).

---

## 5. Definición de "Hecho" (DoD) para el Agente

Antes de dar por terminada la Fase 8:

1. La migración `000003` sube y baja limpiamente.
2. `sqlc generate`, `go build ./...` y `go test ./...` pasan al 100%.
3. `tsc --noEmit` y `pnpm build` en `frontend/` pasan sin errores.
4. `docker compose build && docker compose up -d` levanta todos los servicios correctamente.
