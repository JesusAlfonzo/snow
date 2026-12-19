# PLAN_FASE6.md — Rediseño UI/UX con shadcn base UI y Experiencia Móvil (Snow)

## 1. Objetivo de la Fase

Transformar el frontend actual (básico) en una interfaz moderna, limpia, consistente y lista para uso diario tanto en escritorio como en móvil (PWA), utilizando **shadcn base UI** (`@base-ui/react` + Tailwind CSS), sin alterar la lógica financiera del backend en Go ni romper las integraciones existentes (SSE, Telegram, Importador CSV, Deudas cruzadas)[cite: 2].

---

## 2. Stack Visual y Reglas de Diseño

- **Librería de componentes:** `shadcn base UI` (copiados en `frontend/src/components/ui/`, sin Radix UI)[cite: 2].
- **Iconografía:** `lucide-react`[cite: 2].
- **Notificaciones (Toasts):** `sonner` (integrado con `shadcn base UI`)[cite: 2].
- **Estética:** Tema oscuro por defecto con opción de tema claro (`next-themes`), estilo fintech minimalista (alto contraste para montos, bordes sutiles, espaciado generoso)[cite: 2].

### Reglas de datos financieros en UI

- **Mantener la regla innegociable:** **NO** realizar cálculos financieros críticos con `number`/`float` en el cliente. Mostrar siempre los strings/totales exactos que devuelve el backend[cite: 2].
- **Fuente tabular:** Usar `tabular-nums` en Tailwind en todos los montos, saldos y tasas de cambio para que las columnas de números se alineen perfectamente[cite: 2].
- **Colores semánticos consistentes:**
  - Ingresos / Saldos positivos: tonos esmeralda (`text-emerald-500`)[cite: 2].
  - Gastos / Deudas por pagar: tonos rosa/rojo (`text-rose-500`)[cite: 2].
  - Pendientes / Gastos hormiga: tonos ámbar (`text-amber-500`)[cite: 2].
  - Tasas / Transferencias: tonos neutros o azul/índigo (`text-sky-500`)[cite: 2].

---

## 3. Reglas Estrictas e Innegociables (Guardrails)

1. **Cero cambios destructivos al backend:** Esta fase es exclusivamente de `frontend/` (salvo que falte un dato menor de solo lectura para mostrar en una tarjeta). No modificar migraciones ni lógica de `sqlc`[cite: 2].
2. **Mantener compatibilidad con Docker y `pnpm`:** Toda nueva dependencia (`lucide-react`, `sonner`, `next-themes`, `@base-ui/react`, `clsx`, `tailwind-merge`, `class-variance-authority`) debe instalarse con `pnpm add` y respetar `frontend/.dockerignore`[cite: 2].
3. **Preservar flujos existentes:**
   - Conexión SSE en vivo (`src/hooks/`)[cite: 2].
   - Generación de código `/vincular` de Telegram[cite: 2].
   - Campo opcional de tasa manual (`exchange_rate_applied`) en abonos de deudas multimoneda[cite: 2].
   - Importador CSV en dos pasos con vista previa y mapeo de columnas[cite: 2].
4. **Cero errores de TypeScript o Hydration:** Usar `suppressHydrationWarning` en `<html>` para `next-themes` y verificar que `pnpm build` pase sin advertencias críticas ni errores de tipos[cite: 2].

---

## 4. Plan de Ejecución por Tareas

### Tarea 6.1: Instalación y Base de shadcn base UI

- [x] Inicializar `shadcn base UI` en `frontend/` (o configurar manualmente `components.json`, `src/lib/utils.ts` con `cn()`, `tailwindcss-animate` y variables CSS en `globals.css`)[cite: 2].
- [x] Instalar los componentes base en `src/components/ui/`:
  - `button`, `card`, `input`, `label`, `select`, `dialog`, `sheet` (vital para móvil), `table`, `badge`, `tabs`, `dropdown-menu`, `separator`, `skeleton`, `switch`, `tooltip`[cite: 2].
- [x] Configurar `ThemeProvider` (`next-themes`) con modo oscuro por defecto y `<Toaster />` (`sonner`) en el layout raíz (`src/app/layout.tsx`)[cite: 2].

### Tarea 6.2: Shell de Navegación Responsivo (App Layout)

- [x] **Escritorio:** Sidebar fija lateral izquierda con logo **Snow**, navegación clara (`Dashboard`, `Cuentas`, `Transacciones`, `Deudas`, `Suscripciones`, `Importar CSV`, `Ajustes / Telegram`), selector de tema (Oscuro/Claro) y botón de cerrar sesión[cite: 2].
- [x] **Móvil (PWA):**
  - Barra de navegación inferior fija (*Bottom Tab Bar*) con acceso a los 4 módulos principales + botón central destacado de Registro Rápido (`+`)[cite: 2].
  - Menú secundario en un `Sheet` deslizante para el resto de secciones[cite: 2].

### Tarea 6.3: Rediseño del Dashboard Principal

- [x] Tarjetas KPI superiores con `Card` y `tabular-nums`:
  - **Patrimonio Neto Total** (en moneda refugio USD)[cite: 2].
  - **Tasas Activas** (`BCV`, `Binance P2P`, `Manual`) con `Badge` de fuente y última actualización[cite: 2].
  - **Por Confirmar** (contador de transacciones `pendiente`)[cite: 2].
- [x] Gráficos en `Recharts` envueltos en `Card` con tooltips estilizados para modo oscuro:
  - Evolución de ingresos vs. gastos[cite: 2].
  - Desglose de gastos por categoría destacando visualmente los **gastos hormiga**[cite: 2].
- [x] Lista rápida de cuentas activas con su saldo en moneda original y equivalente en moneda refugio[cite: 2].
- [x] Estados de carga elegantes usando `Skeleton` en lugar de textos `"Cargando..."`[cite: 2].

### Tarea 6.4: Rediseño de Vistas CRUD y Modales

- [x] **Login / Registro:** Tarjeta centrada limpia con `Card`, validación clara y feedback con `sonner`[cite: 2].
- [x] **Cuentas y Categorías:** Tablas/tarjetas ordenadas y formularios de creación/edición dentro de `Dialog` (escritorio) o `Sheet` (móvil)[cite: 2].
- [x] **Transacciones:** Tabla con filtros estilizados (cuenta, tipo, categoría, estado), `Badge` de estado (`confirmado` / `pendiente`) y `Badge` de origen (`web`, `telegram`, `csv`, `suscripcion`)[cite: 2].
- [x] **Deudas Multimoneda:** Tarjetas con barra visual de progreso (pagado vs. total), y modal de abono limpio destacando el selector de cuenta/moneda de pago y el campo opcional de tasa manual (`exchange_rate_applied`)[cite: 2].
- [x] **Suscripciones:** Tabla/tarjetas con próxima fecha de cobro y botones de acción rápida (`Confirmar` / `Omitir`) con confirmación visual vía `sonner`[cite: 2].

### Tarea 6.5: Rediseño de Importador CSV y Ajustes/Telegram

- [x] **Importador CSV:** Flujo en dos pasos usando `Tabs` o indicador de pasos visual, tabla de vista previa con `Table` de shadcn, selects estilizados para separador/fecha (`DD/MM/YYYY`)/columnas y guardado de plantillas[cite: 2].
- [x] **Ajustes / Telegram:** Tarjeta clara con estado de vinculación, botón para generar el código de 6 dígitos con opción de **Copiar al portapapeles** en un clic e instrucciones exactas para enviar `/vincular <codigo>` al bot[cite: 2].

---

## 5. Definición de "Hecho" (DoD) para el Agente

Antes de dar por terminada la Fase 6:

1. Todas las pantallas existentes usan componentes de `shadcn base UI` y `lucide-react` de forma consistente[cite: 2].
2. `pnpm build` y la verificación de tipos (`tsc --noEmit`) en `frontend/` pasan con cero errores[cite: 2].
3. El contenedor `frontend` reconstruye limpiamente con `docker compose build frontend && docker compose up -d frontend`[cite: 2].
4. Los montos y tasas usan `tabular-nums` y los toasts (`sonner`) reemplazan cualquier `alert()` o mensaje plano[cite: 2].