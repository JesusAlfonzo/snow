import type {
  Account,
  AntExpensesReport,
  AuthResponse,
  BudgetSummaryResponse,
  CardInstallment,
  CardSummary,
  Category,
  CSVImportResult,
  CSVImportRowInput,
  CSVTemplate,
  DashboardSummary,
  Debt,
  ExchangeRate,
  FXGapReport,
  InvestmentView,
  PnLReport,
  PortfolioSummary,
  Subscription,
  TelegramLinkCodeResponse,
  Transaction,
  UserProfile,
} from "./types";

export const API_BASE_URL =
  process.env.NEXT_PUBLIC_API_URL?.replace(/\/$/, "") ?? "http://localhost:8080/api/v1";

const TOKEN_STORAGE_KEY = "snow_auth_token";

export function getStoredToken(): string | null {
  if (typeof window === "undefined") return null;
  return window.localStorage.getItem(TOKEN_STORAGE_KEY);
}

export function setStoredToken(token: string | null): void {
  if (typeof window === "undefined") return;
  if (token) {
    window.localStorage.setItem(TOKEN_STORAGE_KEY, token);
  } else {
    window.localStorage.removeItem(TOKEN_STORAGE_KEY);
  }
}

export class APIError extends Error {
  status: number;
  constructor(status: number, message: string) {
    super(message);
    this.status = status;
  }
}

async function request<T>(path: string, init: RequestInit = {}): Promise<T> {
  const token = getStoredToken();
  const headers = new Headers(init.headers);
  if (!headers.has("Content-Type") && init.body) {
    headers.set("Content-Type", "application/json");
  }
  if (token) {
    headers.set("Authorization", `Bearer ${token}`);
  }

  const resp = await fetch(`${API_BASE_URL}${path}`, {
    ...init,
    headers,
  });

  if (resp.status === 204) {
    return undefined as T;
  }

  const data = (await resp.json().catch(() => ({}))) as { error?: string };
  if (!resp.ok) {
    throw new APIError(resp.status, data.error ?? `HTTP ${resp.status}`);
  }

  return data as T;
}

export const api = {
  // Auth
  register: (body: { email: string; password: string; name: string; default_currency?: string }) =>
    request<AuthResponse>("/auth/register", { method: "POST", body: JSON.stringify(body) }),
  login: (body: { email: string; password: string }) =>
    request<AuthResponse>("/auth/login", { method: "POST", body: JSON.stringify(body) }),
  me: () => request<UserProfile>("/auth/me"),

  // Dashboard
  getDashboardSummary: () => request<DashboardSummary>("/dashboard/summary"),

  // Accounts
  listAccounts: () => request<Account[]>("/accounts"),
  createAccount: (body: { name: string; type: string; currency_code: string; initial_balance: string }) =>
    request<Account>("/accounts", { method: "POST", body: JSON.stringify(body) }),
  deleteAccount: (id: string) => request<void>(`/accounts/${id}`, { method: "DELETE" }),

  // Categories
  listCategories: () => request<Category[]>("/categories"),
  createCategory: (body: { name: string; type: "ingreso" | "gasto"; is_ant_expense: boolean }) =>
    request<Category>("/categories", { method: "POST", body: JSON.stringify(body) }),
  deleteCategory: (id: string) => request<void>(`/categories/${id}`, { method: "DELETE" }),

  // Exchange Rates
  listExchangeRates: () => request<ExchangeRate[]>("/exchange-rates?limit=30"),
  createExchangeRate: (body: { from_currency: string; to_currency: string; rate: string; source: string }) =>
    request<ExchangeRate>("/exchange-rates", { method: "POST", body: JSON.stringify(body) }),

  // Transactions
  listTransactions: (query = "") => request<Transaction[]>(`/transactions${query}`),
  createTransaction: (body: {
    type: "ingreso" | "gasto" | "transferencia" | "ajuste_cambiario";
    account_id: string;
    destination_account_id?: string | null;
    category_id?: string | null;
    amount: string;
    destination_amount?: string | null;
    exchange_rate_applied?: string | null;
    status?: "confirmado" | "pendiente";
    notes?: string;
  }) => request<Transaction>("/transactions", { method: "POST", body: JSON.stringify(body) }),
  updateTransactionStatus: (id: string, status: "confirmado" | "pendiente") =>
    request<Transaction>(`/transactions/${id}/status`, {
      method: "PATCH",
      body: JSON.stringify({ status }),
    }),
  deleteTransaction: (id: string) => request<void>(`/transactions/${id}`, { method: "DELETE" }),

  // Debts
  listDebts: () => request<Debt[]>("/debts"),
  createDebt: (body: {
    direction: "por_pagar" | "por_cobrar";
    counterparty: string;
    original_amount: string;
    currency_code: string;
    due_at?: string;
    notes?: string;
  }) => request<Debt>("/debts", { method: "POST", body: JSON.stringify(body) }),
  deleteDebt: (id: string) => request<void>(`/debts/${id}`, { method: "DELETE" }),
  registerDebtPayment: (
    debtID: string,
    body: {
      account_id: string;
      payment_amount: string;
      exchange_rate_applied?: string | null;
      notes?: string;
    }
  ) => request<unknown>(`/debts/${debtID}/payments`, { method: "POST", body: JSON.stringify(body) }),

  // Subscriptions
  listSubscriptions: () => request<Subscription[]>("/subscriptions"),
  createSubscription: (body: {
    name: string;
    expected_amount: string;
    currency_code: string;
    account_id: string;
    category_id?: string | null;
    frequency: string;
    billing_day: number;
    next_run_at: string;
  }) => request<Subscription>("/subscriptions", { method: "POST", body: JSON.stringify(body) }),
  deleteSubscription: (id: string) => request<void>(`/subscriptions/${id}`, { method: "DELETE" }),

  // CSV Templates & Import
  listCSVTemplates: () => request<CSVTemplate[]>("/csv-templates"),
  createCSVTemplate: (body: {
    name: string;
    default_account_id?: string | null;
    date_format: string;
    delimiter: string;
    column_mapping: Record<string, string>;
  }) => request<CSVTemplate>("/csv-templates", { method: "POST", body: JSON.stringify(body) }),
  deleteCSVTemplate: (id: string) => request<void>(`/csv-templates/${id}`, { method: "DELETE" }),
  importCSV: (body: { account_id: string; date_format: string; rows: CSVImportRowInput[] }) =>
    request<CSVImportResult>("/transactions/import-csv", { method: "POST", body: JSON.stringify(body) }),

  // Telegram
  createTelegramLinkCode: () => request<TelegramLinkCodeResponse>("/telegram/link-code", { method: "POST" }),

  // Cards & Installments
  listCards: () => request<CardSummary[]>("/cards"),
  createCard: (body: {
    account_id: string;
    name: string;
    brand: string;
    last4: string;
    card_type: "credito" | "debito" | "prepago_virtual";
    currency_code: string;
    credit_limit: string;
    cutoff_day: number;
    payment_due_day: number;
  }) => request<CardSummary>("/cards", { method: "POST", body: JSON.stringify(body) }),
  deleteCard: (id: string) => request<void>(`/cards/${id}`, { method: "DELETE" }),
  payCard: (
    cardID: string,
    body: {
      from_account_id: string;
      amount: string;
      exchange_rate_applied?: string | null;
      notes?: string;
    }
  ) => request<Transaction>(`/cards/${cardID}/pay`, { method: "POST", body: JSON.stringify(body) }),
  listInstallments: () => request<CardInstallment[]>("/cards/installments"),
  createInstallment: (body: {
    card_id: string;
    description: string;
    total_amount: string;
    installments_total: number;
    next_due_date: string;
    create_expense_tx: boolean;
  }) => request<CardInstallment>("/cards/installments", { method: "POST", body: JSON.stringify(body) }),
  deleteInstallment: (id: string) => request<void>(`/cards/installments/${id}`, { method: "DELETE" }),

  // Budgets & Ant-Expenses Analytics
  getBudgetSummary: (month: string) =>
    request<BudgetSummaryResponse>(`/budgets/summary?month=${encodeURIComponent(month)}`),
  createBudget: (body: {
    category_id: string;
    monthly_limit: string;
    alert_threshold_pct: number;
  }) => request<unknown>("/budgets", { method: "POST", body: JSON.stringify(body) }),
  deleteBudget: (id: string) => request<void>(`/budgets/${id}`, { method: "DELETE" }),
  getAntExpenses: (month: string, threshold: string) =>
    request<AntExpensesReport>(
      `/analytics/ant-expenses?month=${encodeURIComponent(month)}&threshold=${encodeURIComponent(threshold)}`
    ),

  // Investments
  listInvestments: () => request<PortfolioSummary>("/investments"),
  createInvestment: (body: {
    name: string;
    asset_type: "cripto" | "accion" | "etf" | "negocio" | "otro";
    symbol: string;
    currency_code: string;
    quantity: string;
    cost_basis: string;
    current_value: string;
  }) => request<InvestmentView>("/investments", { method: "POST", body: JSON.stringify(body) }),
  deleteInvestment: (id: string) => request<void>(`/investments/${id}`, { method: "DELETE" }),
  recordInvestmentMovement: (
    investmentID: string,
    body: {
      account_id?: string | null;
      movement_type: "compra" | "venta" | "dividendo" | "actualizacion_valor";
      quantity_delta: string;
      amount: string;
      currency_code?: string;
      exchange_rate_applied?: string | null;
      notes?: string;
    }
  ) =>
    request<unknown>(`/investments/${investmentID}/movements`, {
      method: "POST",
      body: JSON.stringify(body),
    }),

  // Analytics P&L & FX Gap
  getPnL: (period: "monthly" | "yearly", year: number, month?: number) => {
    const params = new URLSearchParams({ period, year: String(year) });
    if (period === "monthly" && month) params.set("month", String(month));
    return request<PnLReport>(`/analytics/pnl?${params.toString()}`);
  },
  getFXGap: (days = 30) => request<FXGapReport>(`/analytics/fx-gap?days=${days}`),
};
