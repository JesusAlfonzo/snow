# ❄️ Snow — Finanzas Personales Multimoneda (v1.0 Open Source)

**Snow** es un sistema web (PWA) y bot de Telegram **100% auto-alojable (self-hosted)** para la administración centralizada de dinero en múltiples monedas (`USD`, `VES`, `EUR`, `USDT`), diseñado especialmente para economías con alta volatilidad cambiaria.

---

## Filosofía y Garantías Técnicas

- **Soberanía total de datos:** Sin SaaS pagos, sin Clerk/Auth0, sin LLMs externos obligatorios. Tus datos viven en tu propio servidor PostgreSQL + Redis.
- **Precisión financiera estricta (cero `float`):** Prohibido el uso de `float32`/`float64`/`REAL`/`DOUBLE PRECISION` para dinero o tasas. Todo se calcula en `NUMERIC(18, 4)` / `NUMERIC(18, 6)` / `NUMERIC(18, 8)` en PostgreSQL y `shopspring/decimal` en Go.
- **Atomicidad ACID:** Todas las transferencias, abonos de deudas cruzadas, pagos de tarjetas, compras en cuotas, movimientos de inversión e importaciones CSV se ejecutan dentro de transacciones `pgx.Tx`.
- **Inmutabilidad histórica:** Las tasas de cambio nunca se sobrescriben; cada transacción conserva la "foto del momento" (monto original, tasa aplicada y equivalente en moneda refugio).

## Stack Tecnológico

- **Backend:** Go 1.23+, `chi/v5`, `sqlc` (SQL puro, cero ORMs), `pgx/v5`, `shopspring/decimal`, `Asynq` (workers y cron jobs sobre Redis), SSE nativo (Server-Sent Events) y API nativa de Telegram Bot.
- **Base de datos y caché:** PostgreSQL 16 + Redis 7.
- **Frontend:** Next.js 15 (App Router, TypeScript estricto), Tailwind CSS, `shadcn base UI` (`@base-ui/react`, sin Radix UI), `lucide-react`, TanStack Query, `Recharts`, `sonner` y `next-themes` (modo oscuro por defecto + modo claro).
- **Infraestructura:** Docker y Docker Compose con migraciones automáticas idempotentes al arrancar.

---

## Funcionalidades v1.0

1. **Multiusuario local:** Registro, login con `bcrypt` + JWT local y aislamiento estricto por `user_id`.
2. **Cuentas y Categorías:** Bancos, efectivo, tarjetas virtuales y wallets multimoneda con cálculo exacto de saldo actual y etiquetado de **gastos hormiga**.
3. **Motor de Transacciones ACID:** Ingresos, gastos, transferencias (misma y distinta moneda) y ajustes cambiarios, con resolución automática bidireccional de tasas (incluyendo par inverso `VES/USD ↔ USD/VES`).
4. **Deudas Multimoneda:** Cuentas por pagar y por cobrar con abonos parciales en moneda cruzada (ej. deuda en `USD` pagada en `VES`), bloqueo de sobrepago y cierre automático a `pagada`.
5. **Suscripciones (`Asynq`):** Generación diaria idempotente de cobros en estado `pendiente` con confirmación manual desde la web o vía botones interactivos en Telegram (`[✅ Confirmar]`, `[✏️ Editar monto]`, `[❌ Omitir]`).
6. **Bot de Telegram 100% Local:** Vinculación segura por código temporal de 6 dígitos en Redis (`/vincular`), registro rápido de movimientos, saldos, tasas y valoración de inversiones.
7. **Automatización Resiliente de Tasas:** Consulta periódica en `Asynq` a **Binance P2P (`USDT/VES`)** y **BCV (`USD/VES`)** sin romper el worker ni sobrescribir tasas válidas si un proveedor externo falla.
8. **Importador CSV / Excel en 2 pasos:** Vista previa de 5 filas, selector de separador (`,` / `;`), formato de fecha (`DD/MM/YYYY`), mapeo de columnas, guardado de plantillas (`csv_templates`) e importación ACID evitando duplicados.
9. **Tarjetas y Cuotas:** Control de límite de crédito, saldo utilizado vs. disponible, fechas de corte/pago, pagos multimoneda, compras en cuotas (`card_installments`) y recordatorios automáticos por Telegram (a 3 y 1 día del vencimiento).
10. **Presupuestos y Gastos Hormiga:** Presupuestos mensuales por categoría con alertas automáticas (Telegram + SSE al alcanzar el umbral o el 100%), detector de gastos hormiga con proyección anual y resumen semanal por Telegram.
11. **Inversiones, Reporte P&L y Brecha Cambiaria:** Portafolio de activos con costo base y ROI, Reporte Consolidado de Ganancias y Pérdidas (separando flujo operativo, inversiones y diferencial cambiario/inflación) y comparativa histórica **BCV vs. Binance P2P** con impacto real en saldos `VES`.
12. **Tiempo Real (SSE) y PWA:** Actualización en vivo en el navegador sin recargar y botón de **Registro Rápido** optimizado para móvil.

---

## Inicio Rápido en 3 Pasos

Requisitos: **Docker** y **Docker Compose**.

### 1. Clona el repositorio y crea tu `.env`

```bash
git clone <url-del-repositorio> snow
cd snow
cp .env.example .env
```

### 2. Configura tus variables en `.env`

Edita `.env` y define al menos una contraseña segura para PostgreSQL y un `JWT_SECRET` aleatorio:

```bash
# Ejemplo para generar un JWT_SECRET seguro en Linux/macOS:
openssl rand -hex 32
```

Variables principales en `.env`:
- `POSTGRES_PASSWORD`: contraseña de PostgreSQL.
- `JWT_SECRET`: clave secreta para firmar los tokens JWT.
- `NEXT_PUBLIC_API_URL`: URL pública de la API (por defecto `http://localhost:8080/api/v1`; en un servidor remoto usa `http://<tu-ip-o-dominio>:8080/api/v1`).
- `FRONTEND_ORIGIN`: origen permitido por CORS (por defecto `http://localhost:3000`).
- `TELEGRAM_BOT_TOKEN` *(opcional)*: token de tu bot de Telegram.

### 3. Levanta todo el stack con un solo comando

```bash
docker compose up -d --build
```

Al iniciar, `snow_api` espera automáticamente a que PostgreSQL esté listo, ejecuta de forma idempotente todas las migraciones pendientes (`000001` a `000004`) y levanta el servidor.

Verifica el estado de los contenedores:

```bash
docker compose ps
```

Abre la aplicación en **`http://localhost:3000`** (API healthcheck en **`http://localhost:8080/health`**).

---

## Configuración del Bot de Telegram

El bot funciona 100% de forma local y **no** guarda tu `telegram_chat_id` en `.env`.

1. Abre Telegram y busca a **`@BotFather`**.
2. Envía `/newbot`, elige un nombre y un username para tu bot, y copia el **HTTP API Token**.
3. Pega el token en tu archivo `.env`:
   ```env
   TELEGRAM_BOT_TOKEN=123456789:ABCDefGhIJKlmNoPQRsTUVwxyZ
   ```
4. Reinicia el worker y la API:
   ```bash
   docker compose up -d api worker
   ```
5. En la aplicación web, ve a **Ajustes / Telegram** (`/settings`) y pulsa **Generar código de 6 dígitos**.
6. Envía el comando `/vincular <codigo>` a tu bot en Telegram (el código expira en 10 minutos y es de un solo uso).

### Comandos del Bot

| Comando | Descripción | Ejemplo |
| :--- | :--- | :--- |
| `/vincular <codigo>` | Vincula tu chat de Telegram con tu cuenta web | `/vincular 482910` |
| `/desvincular` | Desvincula tu chat de la cuenta actual | `/desvincular` |
| `/g <monto> <cuenta> <categoria> [nota]` | Registra un gasto confirmado (soporta `,` o `.`) | `/g 12,50 Zelle Comida Almuerzo` |
| `/i <monto> <cuenta> <categoria> [nota]` | Registra un ingreso confirmado | `/i 150.00 Zelle Freelance Diseño` |
| `/saldos` | Muestra el saldo por cuenta y patrimonio estimado | `/saldos` |
| `/tasa <valor> [fuente]` | Registra una tasa manual (`BCV`, `Binance P2P`, `Manual`) | `/tasa 54,80 BCV` |
| `/tasas` | Muestra la última tasa registrada por fuente | `/tasas` |
| `/inv <activo> <nuevo_valor>` | Actualiza el valor de mercado de una inversión | `/inv BTC 1250,50` |
| `/ayuda` | Muestra la lista de comandos y ejemplos | `/ayuda` |

---

## Respaldos y Restauración de PostgreSQL

Snow incluye el script [`scripts/backup_db.sh`](scripts/backup_db.sh) que genera respaldos comprimidos (`.sql.gz`) con timestamp en `./backups/` y rota automáticamente archivos antiguos (14 días por defecto, configurable con `BACKUP_RETENTION_DAYS`).

### Ejecutar un respaldo manual

```bash
chmod +x scripts/backup_db.sh
./scripts/backup_db.sh
```

### Programar respaldo diario con `cron` en Ubuntu Linux

Abre tu crontab con `crontab -e` y agrega (ejecución diaria a las 03:00 AM):

```cron
0 3 * * * cd /ruta/a/snow && ./scripts/backup_db.sh >> ./backups/backup.log 2>&1
```

### Restaurar un respaldo

> **Advertencia:** Haz esto solo sobre una base de datos limpia o cuando quieras restaurar un punto anterior conocido.

```bash
gunzip -c ./backups/snow_db_YYYYMMDD_HHMMSS.sql.gz | docker exec -i snow_postgres psql -U snow -d snow_db
```

---

## Licencia

Este proyecto se distribuye bajo la licencia **MIT**. Consulta el archivo [LICENSE](LICENSE) para más detalles.
