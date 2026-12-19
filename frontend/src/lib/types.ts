export interface UserProfile {
  id: string;
  email: string;
  name: string;
  default_currency: string;
}

export interface AuthResponse {
  token: string;
  user: UserProfile;
}

export interface Account {
  id: string;
  user_id: string;
  name: string;
  type: "banco" | "efectivo" | "tarjeta_virtual" | "wallet";
  currency_code: string;
  initial_balance: string;
  current_balance: string;
  is_active: boolean;
}

export interface Category {
  id: string;
  user_id: string;
  name: string;
  type: "ingreso" | "gasto";
  parent_id: string | null;
  is_ant_expense: boolean;
}

export interface ExchangeRate {
  id: string;
  from_currency: string;
  to_currency: string;
  rate: string;
  source: "BCV" | "Binance P2P" | "Manual";
  recorded_at: string;
}

export interface Transaction {
  id: string;
  user_id: string;
  type: "ingreso" | "gasto" | "transferencia" | "ajuste_cambiario";
  account_id: string;
  destination_account_id: string | null;
  category_id: string | null;
  amount: string;
  currency_code: string;
  destination_amount: string | null;
  destination_currency_code: string | null;
  exchange_rate_applied: string;
  refuge_amount: string;
  refuge_currency_code: string;
  status: "confirmado" | "pendiente";
  origin: "web" | "telegram" | "csv" | "suscripcion";
  transaction_date: string;
  notes: string;
}

export interface Debt {
  id: string;
  user_id: string;
  direction: "por_pagar" | "por_cobrar";
  counterparty: string;
  original_amount: string;
  currency_code: string;
  issued_at: string;
  due_at: string | null;
  status: "abierta" | "pagada";
  notes: string;
  paid_amount: string;
  remaining_amount: string;
}

export interface Subscription {
  id: string;
  user_id: string;
  name: string;
  expected_amount: string;
  currency_code: string;
  account_id: string;
  category_id: string | null;
  frequency: "diaria" | "semanal" | "quincenal" | "mensual" | "trimestral" | "anual";
  billing_day: number;
  next_run_at: string;
  status: "activa" | "pausada" | "cancelada";
}

export interface DashboardAccountItem {
  id: string;
  name: string;
  type: string;
  currency_code: string;
  current_balance: string;
  refuge_balance: string;
  has_rate: boolean;
}

export interface DashboardRateItem {
  from_currency: string;
  to_currency: string;
  source: string;
  rate: string;
  recorded_at: string;
}

export interface MonthlyEvolutionItem {
  month: string;
  income: string;
  expense: string;
}

export interface CategoryExpenseItem {
  category_id: string;
  category_name: string;
  is_ant_expense: boolean;
  total_refuge: string;
}

export interface DashboardSummary {
  refuge_currency: string;
  total_net_worth: string;
  total_ant_expenses: string;
  accounts: DashboardAccountItem[];
  latest_rates: DashboardRateItem[];
  pending_transactions: Transaction[];
  monthly_evolution: MonthlyEvolutionItem[];
  expense_by_category: CategoryExpenseItem[];
}

export interface CSVTemplate {
  id: string;
  user_id: string;
  name: string;
  default_account_id: string | null;
  date_format: string;
  delimiter: string;
  column_mapping: string;
}

export interface CSVImportRowInput {
  date: string;
  amount: string;
  description: string;
  category_id?: string | null;
}

export interface CSVImportResult {
  imported: number;
  skipped_duplicates: number;
}

export interface TelegramLinkCodeResponse {
  code: string;
  expires_in_seconds: number;
  command: string;
}

export interface CardSummary {
  id: string;
  user_id: string;
  account_id: string;
  name: string;
  brand: string;
  last4: string;
  card_type: "credito" | "debito" | "prepago_virtual";
  currency_code: string;
  credit_limit: string;
  used_amount: string;
  available_credit: string;
  usage_pct: string;
  cutoff_day: number;
  payment_due_day: number;
  next_cutoff_date: string;
  next_payment_due_date: string;
  days_until_due: number;
  is_active: boolean;
}

export interface CardInstallment {
  id: string;
  user_id: string;
  card_id: string;
  transaction_id: string | null;
  description: string;
  total_amount: string;
  installments_total: number;
  installments_paid: number;
  installment_amount: string;
  next_due_date: string;
  status: "activa" | "pagada";
}

export interface BudgetSummaryItem {
  id: string;
  category_id: string;
  category_name: string;
  currency_code: string;
  monthly_limit: string;
  spent_amount: string;
  remaining_amount: string;
  consumed_pct: string;
  alert_threshold_pct: number;
  status: "ok" | "alerta" | "excedido";
  is_active: boolean;
}

export interface BudgetSummaryResponse {
  month: string;
  currency_code: string;
  total_limit: string;
  total_spent: string;
  items: BudgetSummaryItem[];
}

export interface AntCategoryBreakdown {
  category_id: string;
  category_name: string;
  count: number;
  total_refuge: string;
}

export interface AntExpensesReport {
  month: string;
  currency_code: string;
  threshold: string;
  total_ant_expenses: string;
  count: number;
  annualized_projection: string;
  top_categories: AntCategoryBreakdown[];
}

export interface InvestmentView {
  id: string;
  user_id: string;
  name: string;
  asset_type: "cripto" | "accion" | "etf" | "negocio" | "otro";
  symbol: string;
  currency_code: string;
  quantity: string;
  cost_basis: string;
  current_value: string;
  unrealized_pnl: string;
  roi_pct: string;
  is_active: boolean;
}

export interface PortfolioSummary {
  currency_code: string;
  total_cost_basis: string;
  total_value: string;
  total_pnl: string;
  total_roi_pct: string;
  items: InvestmentView[];
}

export interface PnLReport {
  period: "monthly" | "yearly";
  year: number;
  month?: number;
  currency_code: string;
  operating_income: string;
  operating_expenses: string;
  operating_result: string;
  investment_result: string;
  fx_inflation_adjustment: string;
  net_result: string;
}

export interface FXGapPoint {
  date: string;
  bcv: string;
  p2p: string;
  gap_pct: string;
}

export interface FXGapReport {
  days: number;
  bcv_rate: string;
  p2p_rate: string;
  has_bcv: boolean;
  has_p2p: boolean;
  absolute_gap: string;
  percentage_gap: string;
  total_ves_balance: string;
  ves_valued_at_bcv: string;
  ves_valued_at_p2p: string;
  purchasing_power_diff: string;
  series: FXGapPoint[];
}
