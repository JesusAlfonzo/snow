Copia y guarda este documento como `PLAN.md` en la raíz de tu repositorio. Está redactado como un **contrato técnico** para que Antigravity respete las reglas financieras, la arquitectura en Go y el orden de construcción sin desviarse.

```markdown
# PLAN.md — Sistema de Finanzas Personales Multimoneda (MVP Open Source)

## 1. Visión y Objetivo del Proyecto
Sistema web y bot de Telegram auto-alojable (Open Source) para la administración centralizada de dinero en múltiples monedas (USD, VES, EUR, USDT), diseñado para economías con alta volatilidad cambiaria.

**Objetivos del MVP:**
- Control unificado de cuentas (bancos nacionales/internacionales, efectivo, tarjetas virtuales, wallets).
- Registro de ingresos, gastos (con detección de gastos hormiga), transferencias y ajustes cambiarios.
- Historial inmutable de tasas de cambio (BCV, Binance P2P y manual) para preservar el valor real en moneda refugio.
- Gestión de deudas multimoneda con pagos parciales en divisas cruzadas.
- Gestión de suscripciones recurrentes con confirmación manual vía Telegram.
- Importación flexible de estados de cuenta (CSV/Excel) con mapeo de columnas.

---

## 2. Stack Tecnológico
- **Backend:** Go (1.23+), `chi` (router HTTP), `sqlc` (acceso a datos tipado desde SQL puro), `golang-migrate` (migraciones), `Asynq` (colas y cron jobs sobre Redis), SSE nativo (Server-Sent Events), API de Telegram Bot.
- **Base de Datos y Caché:** PostgreSQL 16+ (persistencia ACID), Redis 7+ (colas de Asynq y caché de tasas).
- **Frontend:** Next.js (App Router, TypeScript), Tailwind CSS, `Recharts` (gráficos), TanStack Query, PWA ligera para registro rápido en móvil.
- **Infraestructura:** Docker y Docker Compose (despliegue local en un solo comando, sin dependencias SaaS externas).

---

## 3. Estructura del Repositorio (Monorepo)

```text
/
├── docker-compose.yml
├── .env.example
├── PLAN.md
├── backend/
│   ├── cmd/
│   │   ├── api/            # Servidor HTTP (Chi + SSE)
│   │   └── worker/         # Procesador Asynq (cron tasas, suscripciones) + Bot Telegram
│   ├── db/
│   │   ├── migrations/     # Archivos .up.sql y .down.sql (golang-migrate)
│   │   ├── queries/        # Consultas SQL puras para sqlc
│   │   └── sqlc/           # Código Go generado automáticamente (NO editar a mano)
│   ├── internal/
│   │   ├── config/         # Carga y validación de variables de entorno
│   │   ├── auth/           # Autenticación local (Argon2/Bcrypt + JWT/Sessions)
│   │   ├── handlers/       # Controladores HTTP (validación de entrada/salida)
│   │   ├── services/       # Lógica de negocio y transacciones ACID
│   │   ├── workers/        # Tareas de Asynq (scraper/API tasas, alertas suscripciones)
│   │   └── telegram/       # Comandos locales, vinculación y botones interactivos
│   └── sqlc.yaml
└── frontend/
    ├── src/
    │   ├── app/            # Rutas de Next.js (App Router)
    │   ├── components/     # UI reutilizable, formularios y gráficos Recharts
    │   ├── hooks/          # Hooks de TanStack Query y conexión SSE
    │   └── lib/            # Cliente API tipado y utilidades de formato numérico
    └── package.json

```

---

## 4. Reglas Estrictas e Innegociables (Guardrails)

### A. Precisión Financiera y Base de Datos (PostgreSQL)

1. **Prohibido usar `float` (`float32`, `float64`, `REAL`, `DOUBLE PRECISION`) para dinero o tasas:**
* En PostgreSQL usar estrictamente `NUMERIC(18, 4)` para montos y `NUMERIC(18, 6)` para tasas de cambio.
* En Go usar `shopspring/decimal` (o `pgtype.Numeric` mapeado a `decimal.Decimal` en `sqlc.yaml`).


2. **Atomicidad (ACID):** Toda operación que modifique saldos, registre pagos de deudas o realice transferencias entre cuentas **debe ejecutarse dentro de una transacción de PostgreSQL (`pgx.Tx`)**. Si un paso falla, se hace rollback completo.
3. **Inmutabilidad histórica:**
* Nunca sobrescribir tasas de cambio pasadas en `exchange_rates`.
* Toda fila en `transactions` debe guardar la "foto" del momento: monto original, moneda original, tasa aplicada y equivalente en moneda refugio.


4. **Multiusuario desde el día 1:** Todas las tablas de dominio (`accounts`, `categories`, `transactions`, `debts`, `subscriptions`, `csv_templates`) deben incluir `user_id` con clave foránea a `users` y validación estricta de propiedad en cada query.

### B. Go y `sqlc`

1. **Cero ORMs:** No instalar GORM ni similares. Todo acceso a datos se escribe en SQL puro en `backend/db/queries/` y se compila con `sqlc generate`.
2. **Nunca editar archivos generados** dentro de `backend/db/sqlc/`.
3. **Manejo explícito de errores:** No ignorar errores (`_ = ...`). Devolver errores HTTP estructurados en JSON con códigos de estado estándar.
4. **Tests obligatorios en lógica financiera:** Todo servicio que calcule saldos, abonos a deudas multimoneda o conversiones debe incluir tests unitarios/integración antes de dar una fase por terminada.

### C. Privacidad, Open Source y Bot de Telegram

1. **Auth 100% local:** Prohibido integrar Clerk, Auth0, Supabase Auth o servicios de terceros obligatorios.
2. **Bot sin dependencias pagas:** Los comandos de Telegram funcionan 100% locales con parámetros estructurados y botones interactivos (`InlineKeyboardMarkup`).
3. **Vinculación segura:** El `telegram_chat_id` no va hardcodeado en `.env`. Se vincula mediante un código temporal de un solo uso generado desde la web (`/vincular <codigo>`).

---

## 5. Modelo Conceptual de Datos (10 Tablas Base)

1. `users`: Credenciales locales, moneda refugio por defecto (`USD`), `telegram_chat_id`.
2. `currencies`: Catálogo (`USD`, `VES`, `EUR`, `USDT`), símbolo y decimales.
3. `exchange_rates`: Moneda origen/destino, tasa, fuente (`BCV`, `Binance P2P`, `Manual`), timestamp.
4. `accounts`: Nombre, tipo (`banco`, `efectivo`, `tarjeta_virtual`, `wallet`), moneda, saldo inicial, estado.
5. `categories`: Nombre, tipo (`ingreso`/`gasto`), categoría padre, indicador `es_gasto_hormiga`.
6. `transactions`: Tipo (`ingreso`, `gasto`, `transferencia`, `ajuste_cambiario`), cuenta origen/destino, categoría, monto original, moneda, tasa aplicada, equivalente en moneda refugio, estado (`confirmado`, `pendiente`), origen (`web`, `telegram`, `csv`, `suscripcion`), fecha, notas.
7. `debts`: Dirección (`por_pagar`, `por_cobrar`), contraparte, monto original, moneda, fechas, estado (`abierta`, `pagada`).
8. `debt_payments`: Relación `debt_id` + `transaction_id` + `monto_abonado_moneda_deuda` (soporte para pagos cruzados).
9. `subscriptions`: Nombre, monto esperado, moneda, cuenta, categoría, frecuencia, día de cobro, próxima ejecución, estado.
10. `csv_templates`: Nombre, cuenta por defecto, formato de fecha (ej. `DD/MM/YYYY`), separador, mapeo de columnas en JSONB.

---

## 6. Plan de Ejecución por Fases (MVP)

### Fase 0: Cimientos e Infraestructura

* [ ] Configurar `docker-compose.yml` (PostgreSQL 16, Redis 7, Backend Go, Frontend Next.js) y `.env.example`.
* [ ] Inicializar módulo Go, configurar `sqlc.yaml` (con soporte `shopspring/decimal`) y estructura de `golang-migrate`.
* [ ] Crear migración inicial (`000001_init_schema.up.sql` / `.down.sql`) con las 10 tablas base y seeds de monedas (`USD`, `VES`, `EUR`, `USDT`).
* [ ] Levantar servidor `chi` con endpoint `/health` verificando conexión a Postgres y Redis.

### Fase 1: Autenticación, Tasas de Cambio y Cuentas

* [ ] Implementar registro, login y middleware de autenticación local.
* [ ] CRUD de `exchange_rates` (registro manual y consulta de última tasa por fuente/par).
* [ ] CRUD de `accounts` y `categories` (incluyendo cálculo de saldo actual basado en saldo inicial + transacciones confirmadas).

### Fase 2: Motor de Transacciones (Core Financiero)

* [ ] Implementar creación de ingresos, gastos y transferencias (incluyendo transferencias entre cuentas de distinta moneda) dentro de transacciones ACID.
* [ ] Implementar cálculo automático de equivalente en moneda refugio al momento de registrar.
* [ ] Escribir suite de tests de integración para validar saldos, rollbacks y precisión decimal.

### Fase 3: Deudas Multimoneda y Suscripciones (`Asynq`)

* [ ] CRUD de `debts` y flujo de abonos (`debt_payments`) soportando pagos en moneda distinta a la deuda original.
* [ ] CRUD de `subscriptions`.
* [ ] Configurar worker de `Asynq`: tarea programada diaria que detecta suscripciones vencidas y crea filas en `transactions` con estado `pendiente`.

### Fase 4: Bot de Telegram y Automatización de Tasas

* [ ] Flujo de vinculación de cuenta web ↔ Telegram mediante código temporal en Redis.
* [ ] Comandos locales del bot: registrar gasto/ingreso rápido, consultar saldos y actualizar tasa manual.
* [ ] Notificaciones push desde `Asynq` a Telegram cuando se genera una suscripción `pendiente`, con botones `[✅ Confirmar]` y `[✏️ Editar monto]`.
* [ ] Tareas programadas en `Asynq` para consultar automáticamente tasas de Binance P2P y BCV (con manejo de errores silencioso si falla el origen).

### Fase 5: Frontend Next.js, SSE e Importador CSV

* [ ] Pantallas de Login, Dashboard principal (patrimonio total en moneda refugio, saldos por cuenta y gráficos en `Recharts` de gastos hormiga y evolución).
* [ ] Conexión SSE para reflejar en vivo nuevos movimientos registrados desde Telegram o actualizaciones de tasa.
* [ ] Formulario de "Registro Rápido" optimizado para móvil (PWA).
* [ ] Vistas de gestión de Deudas y Suscripciones.
* [ ] Importador genérico de CSV/Excel con vista previa de filas, selección de formato de fecha (`DD/MM/YYYY`), mapeo de columnas y guardado en `csv_templates`.

---

## 7. Definición de "Hecho" (DoD) para el Agente

Antes de marcar cualquier tarea como completada:

1. `sqlc generate` corre sin errores.
2. `go build ./...` y `go test ./...` pasan al 100%.
3. Las migraciones suben (`up`) y bajan (`down`) limpiamente sin errores de dependencias.
4. No se introducen tipos flotantes en ningún cálculo monetario.

```

<ElicitationsGroup message="Con el PLAN.md listo para tu repositorio, ¿con qué pieza técnica te gustaría avanzar ahora?">
  <Elicitation label="Diseñar los comandos y botones del Bot de Telegram" query="Diseña la especificación exacta de comandos locales, flujo de vinculación y botones interactivos del Bot de Telegram para agregarla como anexo al PLAN.md."/>
  <Elicitation label="Redactar el prompt inicial para Antigravity (Fase 0)" query="Redacta el prompt exacto que debo pasarle a Antigravity junto con este PLAN.md para que ejecute la Fase 0 (Docker, Postgres, migraciones y sqlc) sin errores."/>
  <Elicitation label="Definir la fórmula de pérdidas por inflación y cambio" query="Explícame la fórmula exacta para calcular las pérdidas por inflación y diferencial cambiario usando estas tablas en PostgreSQL."/>
</ElicitationsGroup>

```