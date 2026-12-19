"use client";

import React from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Check, Flame, TrendingUp, Wallet, X } from "lucide-react";
import { AppShell } from "@/components/AppShell";
import { DashboardCharts } from "@/components/DashboardCharts";
import { api } from "@/lib/api";
import { formatMoney, formatRate, formatShortDate } from "@/lib/format";

export default function DashboardPage() {
  const queryClient = useQueryClient();

  const { data: summary, isLoading, error } = useQuery({
    queryKey: ["dashboard"],
    queryFn: api.getDashboardSummary,
  });

  const confirmMutation = useMutation({
    mutationFn: (id: string) => api.updateTransactionStatus(id, "confirmado"),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ["dashboard"] });
      void queryClient.invalidateQueries({ queryKey: ["accounts"] });
      void queryClient.invalidateQueries({ queryKey: ["transactions"] });
    },
  });

  const discardMutation = useMutation({
    mutationFn: (id: string) => api.deleteTransaction(id),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ["dashboard"] });
      void queryClient.invalidateQueries({ queryKey: ["transactions"] });
    },
  });

  return (
    <AppShell>
      <div className="space-y-6">
        <div>
          <h1 className="text-2xl font-bold text-white">Dashboard</h1>
          <p className="text-sm text-slate-400">
            Resumen patrimonial en moneda refugio, saldos activos y tasas vigentes.
          </p>
        </div>

        {isLoading && <p className="text-sm text-slate-400">Cargando resumen financiero...</p>}
        {error && (
          <p className="rounded-xl border border-rose-800 bg-rose-950/60 p-4 text-sm text-rose-300">
            Error cargando dashboard: {error instanceof Error ? error.message : "Error desconocido"}
          </p>
        )}

        {summary && (
          <>
            {/* Top KPI Cards */}
            <div className="grid grid-cols-1 md:grid-cols-3 gap-4">
              <div className="rounded-2xl border border-slate-800 bg-gradient-to-br from-sky-950/70 to-slate-900 p-5">
                <div className="flex items-center justify-between text-slate-400 text-xs mb-2">
                  <span>Patrimonio Neto Total ({summary.refuge_currency})</span>
                  <Wallet className="h-4 w-4 text-sky-400" />
                </div>
                <p className="text-3xl font-bold font-mono text-white">
                  {formatMoney(summary.total_net_worth, summary.refuge_currency)}
                </p>
              </div>

              <div className="rounded-2xl border border-slate-800 bg-slate-900/70 p-5">
                <div className="flex items-center justify-between text-slate-400 text-xs mb-2">
                  <span>Gastos Hormiga (6 meses)</span>
                  <Flame className="h-4 w-4 text-rose-400" />
                </div>
                <p className="text-3xl font-bold font-mono text-rose-400">
                  {formatMoney(summary.total_ant_expenses, summary.refuge_currency)}
                </p>
              </div>

              <div className="rounded-2xl border border-slate-800 bg-slate-900/70 p-5">
                <div className="flex items-center justify-between text-slate-400 text-xs mb-2">
                  <span>Últimas Tasas</span>
                  <TrendingUp className="h-4 w-4 text-emerald-400" />
                </div>
                {summary.latest_rates.length === 0 ? (
                  <p className="text-xs text-slate-500">Sin tasas registradas aún.</p>
                ) : (
                  <div className="space-y-1.5">
                    {summary.latest_rates.map((r) => (
                      <div key={`${r.source}-${r.from_currency}-${r.to_currency}`} className="flex justify-between text-xs">
                        <span className="text-slate-300">
                          {r.source} ({r.from_currency}/{r.to_currency})
                        </span>
                        <span className="font-mono font-semibold text-emerald-400">
                          {formatRate(r.rate)}
                        </span>
                      </div>
                    ))}
                  </div>
                )}
              </div>
            </div>

            {/* Active Accounts */}
            <div>
              <h2 className="text-sm font-semibold text-slate-300 mb-3">Cuentas activas</h2>
              {summary.accounts.length === 0 ? (
                <div className="rounded-2xl border border-dashed border-slate-800 p-6 text-center text-sm text-slate-500">
                  No tienes cuentas activas. Crea una en la sección Cuentas.
                </div>
              ) : (
                <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-4">
                  {summary.accounts.map((acc) => (
                    <div
                      key={acc.id}
                      className="rounded-2xl border border-slate-800 bg-slate-900/70 p-4"
                    >
                      <div className="flex items-center justify-between mb-1">
                        <span className="text-sm font-semibold text-white truncate">{acc.name}</span>
                        <span className="rounded-md bg-slate-800 px-2 py-0.5 text-[10px] uppercase text-slate-300">
                          {acc.currency_code}
                        </span>
                      </div>
                      <p className="text-xl font-bold font-mono text-white mt-2">
                        {formatMoney(acc.current_balance, acc.currency_code)}
                      </p>
                      <p className="text-xs text-slate-400 mt-1">
                        {acc.has_rate
                          ? `≈ ${formatMoney(acc.refuge_balance, summary.refuge_currency)}`
                          : `Sin tasa a ${summary.refuge_currency}`}
                      </p>
                    </div>
                  ))}
                </div>
              )}
            </div>

            {/* Pending Transactions */}
            {summary.pending_transactions.length > 0 && (
              <div className="rounded-2xl border border-amber-800/60 bg-amber-950/20 p-5">
                <h2 className="text-sm font-semibold text-amber-300 mb-3">
                  Transacciones pendientes por confirmar ({summary.pending_transactions.length})
                </h2>
                <div className="space-y-2">
                  {summary.pending_transactions.map((tx) => (
                    <div
                      key={tx.id}
                      className="flex flex-wrap items-center justify-between gap-3 rounded-xl bg-slate-900/80 border border-slate-800 px-4 py-3"
                    >
                      <div>
                        <p className="text-sm font-medium text-white">
                          {tx.notes || "Movimiento pendiente"}
                        </p>
                        <p className="text-xs text-slate-400">
                          {formatShortDate(tx.transaction_date)} · Origen: {tx.origin}
                        </p>
                      </div>
                      <div className="flex items-center gap-3">
                        <span className="font-mono text-sm font-semibold text-amber-300">
                          {formatMoney(tx.amount, tx.currency_code)}
                        </span>
                        <button
                          type="button"
                          onClick={() => confirmMutation.mutate(tx.id)}
                          disabled={confirmMutation.isPending}
                          className="inline-flex items-center gap-1 rounded-lg bg-emerald-600 px-2.5 py-1.5 text-xs font-medium text-white hover:bg-emerald-500"
                        >
                          <Check className="h-3.5 w-3.5" />
                          Confirmar
                        </button>
                        <button
                          type="button"
                          onClick={() => discardMutation.mutate(tx.id)}
                          disabled={discardMutation.isPending}
                          className="inline-flex items-center gap-1 rounded-lg bg-slate-800 px-2.5 py-1.5 text-xs font-medium text-rose-300 hover:bg-rose-950"
                        >
                          <X className="h-3.5 w-3.5" />
                          Omitir
                        </button>
                      </div>
                    </div>
                  ))}
                </div>
              </div>
            )}

            {/* Recharts */}
            <DashboardCharts
              refugeCurrency={summary.refuge_currency}
              monthlyEvolution={summary.monthly_evolution}
              expenseByCategory={summary.expense_by_category}
            />
          </>
        )}
      </div>
    </AppShell>
  );
}
