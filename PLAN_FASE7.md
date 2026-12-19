# PLAN_FASE7.md — Tarjetas, Presupuestos y Alertas de Gastos Hormiga (Snow)

## 1. Objetivo de la Fase

Expandir el núcleo financiero de **Snow** más allá del MVP para incorporar:

- **Tarjetas físicas y virtuales como entidades propias** (límite de crédito, saldo utilizado vs. disponible, fecha de corte, fecha límite de pago y soporte de compras en cuotas).
- **Presupuestos mensuales por categoría** con barras de progreso y seguimiento en moneda refugio.
- **Inteligencia y alertas de gastos hormiga** (detección automática por umbral y resúmenes vía Telegram con `Asynq`).

---

## 2. Reglas Estrictas e Innegociables (Guardrails)

1. **Precisión financiera absoluta:**
   - Prohibido usar `float` (`float32`, `float64`, `REAL`, `DOUBLE PRECISION`) en PostgreSQL o Go.
   - Usar `NUMERIC(18, 4)` para montos/límites y `shopspring/decimal` en Go.
   - En el frontend, delegar los totales y porcentajes de ejecución presupuestaria a la API y renderizar con `tabular-nums`.
2. **Base de datos y `sqlc`:**
   - Toda nueva tabla o columna debe agregarse mediante nuevas migraciones (`000002_cards_budgets.up.sql` / `.down.sql`) en `backend/db/migrations/`.
   - **Cero ORMs:** escribir SQL puro en `backend/db/queries/` y compilar con `sqlc generate`.
3. **Atomicidad (ACID) y multiusuario:**
   - Todo registro de pago de tarjeta o compra en cuotas debe ejecutarse dentro de `pgx.Tx`.
   - Todas las nuevas tablas deben incluir `user_id` con validación estricta de propiedad.
4. **UI consistente:**
   - Mantener `shadcn base UI` (`@base-ui/react`), `lucide-react`, `sonner` y el tema oscuro/claro existente.

---

## 3. Extensiones al Modelo de Datos (Migración `000002`)

- **`cards` (vinculada a `accounts` y `users`):**
  - `id`, `user_id`, `account_id` (cuenta contable asociada), `name`, `brand` (`Visa`, `Mastercard`, `Zinli`, etc.), `last4` (últimos 4 dígitos; **nunca** guardar número completo ni CVV), `card_type` (`credito`, `debito`, `prepago_virtual`), `currency_code`, `credit_limit` (`NUMERIC(18,4)`), `cutoff_day` (`1–31`), `payment_due_day` (`1–31`), `is_active`, `created_at`.
- **`card_installments` (compras en cuotas):**
  - `id`, `user_id`, `card_id`, `transaction_id`, `description`, `total_amount`, `installments_total`, `installments_paid`, `installment_amount`, `next_due_date`, `status` (`activa`, `pagada`).
- **`budgets` (presupuestos mensuales por categoría):**
  - `id`, `user_id`, `category_id`, `currency_code` (por defecto la moneda refugio `USD`), `monthly_limit` (`NUMERIC(18,4)`), `alert_threshold_pct` (entero, ej. `80`), `is_active`, `created_at`.

---

## 4. Plan de Ejecución por Tareas

### Tarea 7.1: Migración, `sqlc` y Backend de Tarjetas

- [x] Crear migración `000002_cards_budgets.up.sql` y `.down.sql` con las tablas `cards`, `card_installments` y `budgets` (incluyendo índices y claves foráneas).
- [x] Escribir queries SQL en `backend/db/queries/` y ejecutar `sqlc generate`.
- [x] Implementar CRUD de `cards` calculando dinámicamente: saldo utilizado, crédito disponible (`credit_limit - saldo_utilizado`), próxima fecha de corte y próxima fecha límite de pago.
- [x] Implementar flujo transaccional para registrar un pago de tarjeta (transferencia desde cuenta bancaria/efectivo hacia la cuenta de la tarjeta, soportando pago multimoneda con `exchange_rate_applied`).
- [x] Implementar registro básico de compras en cuotas (`card_installments`).

### Tarea 7.2: Backend de Presupuestos e Inteligencia de Gastos Hormiga

- [x] Implementar CRUD de `budgets`.
- [x] Crear endpoint de resumen presupuestario mensual (`GET /budgets/summary?month=YYYY-MM`) que devuelva para cada categoría: límite mensual, monto gastado real (en moneda refugio usando la foto histórica de `transactions`), porcentaje consumido y estado (`ok`, `alerta`, `excedido`).
- [x] Crear endpoint de análisis de gastos hormiga (`GET /analytics/ant-expenses?month=YYYY-MM&threshold=5`) que devuelva:
  - Total gastado en compras pequeñas (debajo del umbral o marcadas en categoría hormiga).
  - Cantidad de compras.
  - Top 3 categorías hormiga.
  - Proyección anualizada simple calculada con `shopspring/decimal`.

### Tarea 7.3: Worker `Asynq` y Alertas por Telegram

- [x] **Recordatorio de pago de tarjeta:** Tarea diaria en `Asynq` que detecta tarjetas de crédito a 3 días y 1 día de su `payment_due_day` con saldo utilizado `> 0`, y envía notificación push a Telegram.
- [x] **Alerta de presupuesto:** Al registrar un gasto (por web o Telegram), verificar si el gasto mensual de esa categoría alcanzó el `alert_threshold_pct` (ej. `80%`) o el `100%`, y disparar alerta por Telegram + evento SSE.
- [x] **Resumen semanal de gastos hormiga:** Tarea programada semanal en `Asynq` (ej. domingos en la noche) que envíe al usuario el total de gastos hormiga de la semana por Telegram.

### Tarea 7.4: Frontend con `shadcn base UI`

- [x] Agregar **Tarjetas** y **Presupuestos** a la Sidebar de escritorio y al menú móvil (`Sheet`).
- [x] **Vista Tarjetas:**
  - Tarjetas visuales estilo fintech mostrando `last4`, marca, barra de uso de crédito, fecha de corte, fecha límite de pago y botón de **Pagar tarjeta** (modal con soporte multimoneda).
  - Sección de compras en cuotas activas.
- [x] **Vista Presupuestos:**
  - Tarjetas por categoría con barra de progreso semántica (verde `< 80%`, ámbar `80–99%`, rojo `>= 100%`) y montos en `tabular-nums`.
  - Panel destacado de **Gastos Hormiga del mes** con proyección anual y filtro de umbral.
- [x] Reemplazar estados de carga con `Skeleton` y notificaciones con `sonner`.

### Tarea 7.5: Tests Obligatorios

- [x] Tests de cálculo de saldo utilizado/disponible en tarjetas de crédito y pago multimoneda ACID.
- [x] Tests de resumen presupuestario mensual (verificando que solo sume transacciones `confirmado` del mes solicitado y respete `shopspring/decimal`).
- [x] Tests del detector de gastos hormiga por umbral y de la lógica de fechas de recordatorio de tarjetas.

---

## 5. Definición de "Hecho" (DoD) para el Agente

Antes de dar por terminada la Fase 7:

1. La migración `000002` sube y baja limpiamente.
2. `sqlc generate`, `go build ./...` y `go test ./...` pasan al 100%.
3. `tsc --noEmit` y `pnpm build` en `frontend/` pasan sin errores.
4. `docker compose build && docker compose up -d` levanta todos los servicios correctamente[cite: 3].
