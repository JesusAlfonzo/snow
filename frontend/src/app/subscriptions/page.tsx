"use client";

import React, { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Check, Trash2, X } from "lucide-react";
import { AppShell } from "@/components/AppShell";
import { api } from "@/lib/api";
import { formatMoney, formatShortDate } from "@/lib/format";

export default function SubscriptionsPage() {
  const queryClient = useQueryClient();

  const { data: subscriptions = [] } = useQuery({
    queryKey: ["subscriptions"],
    queryFn: api.listSubscriptions,
  });
  const { data: accounts = [] } = useQuery({ queryKey: ["accounts"], queryFn: api.listAccounts });
  const { data: pendingTxs = [] } = useQuery({
    queryKey: ["transactions", "pendiente"],
    queryFn: () => api.listTransactions("?status=pendiente"),
  });

  const [name, setName] = useState("");
  const [amount, setAmount] = useState("");
  const [currency, setCurrency] = useState("USD");
  const [accountId, setAccountId] = useState("");
  const [frequency, setFrequency] = useState("mensual");
  const [billingDay, setBillingDay] = useState("1");
  const [nextRunAt, setNextRunAt] = useState(() => new Date().toISOString().slice(0, 10));
  const [error, setError] = useState<string | null>(null);

  const createSub = useMutation({
    mutationFn: api.createSubscription,
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ["subscriptions"] });
      setName("");
      setAmount("");
      setError(null);
    },
    onError: (err: Error) => setError(err.message),
  });

  const deleteSub = useMutation({
    mutationFn: api.deleteSubscription,
    onSuccess: () => void queryClient.invalidateQueries({ queryKey: ["subscriptions"] }),
  });

  const confirmTx = useMutation({
    mutationFn: (id: string) => api.updateTransactionStatus(id, "confirmado"),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ["transactions"] });
      void queryClient.invalidateQueries({ queryKey: ["dashboard"] });
      void queryClient.invalidateQueries({ queryKey: ["accounts"] });
    },
  });

  const discardTx = useMutation({
    mutationFn: api.deleteTransaction,
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ["transactions"] });
      void queryClient.invalidateQueries({ queryKey: ["dashboard"] });
    },
  });

  return (
    <AppShell>
      <div className="space-y-6">
        <div>
          <h1 className="text-2xl font-bold text-white">Suscripciones</h1>
          <p className="text-sm text-slate-400">
            Pagos recurrentes con confirmación manual vía web o Telegram.
          </p>
        </div>

        {pendingTxs.length > 0 && (
          <div className="rounded-2xl border border-amber-800/60 bg-amber-950/20 p-5">
            <h2 className="text-sm font-semibold text-amber-300 mb-3">
              Cobros pendientes por confirmar ({pendingTxs.length})
            </h2>
            <div className="space-y-2">
              {pendingTxs.map((tx) => (
                <div
                  key={tx.id}
                  className="flex flex-wrap items-center justify-between gap-3 rounded-xl bg-slate-900 border border-slate-800 px-4 py-3"
                >
                  <div>
                    <p className="text-sm font-medium text-white">{tx.notes || "Suscripción"}</p>
                    <p className="text-xs text-slate-400">
                      {formatShortDate(tx.transaction_date)} · {formatMoney(tx.amount, tx.currency_code)}
                    </p>
                  </div>
                  <div className="flex gap-2">
                    <button
                      type="button"
                      onClick={() => confirmTx.mutate(tx.id)}
                      className="inline-flex items-center gap-1 rounded-lg bg-emerald-600 px-3 py-1.5 text-xs font-semibold text-white hover:bg-emerald-500"
                    >
                      <Check className="h-3.5 w-3.5" />
                      Confirmar
                    </button>
                    <button
                      type="button"
                      onClick={() => discardTx.mutate(tx.id)}
                      className="inline-flex items-center gap-1 rounded-lg bg-slate-800 px-3 py-1.5 text-xs font-semibold text-rose-300 hover:bg-rose-950"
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

        <div className="grid grid-cols-1 lg:grid-cols-3 gap-6">
          <form
            onSubmit={(e) => {
              e.preventDefault();
              createSub.mutate({
                name,
                expected_amount: amount.trim().replace(",", "."),
                currency_code: currency,
                account_id: accountId,
                frequency,
                billing_day: Number(billingDay),
                next_run_at: nextRunAt,
              });
            }}
            className="rounded-2xl border border-slate-800 bg-slate-900/70 p-5 space-y-3"
          >
            <h2 className="text-base font-semibold text-white">Nueva suscripción</h2>
            <input
              type="text"
              placeholder="Ej. Netflix, Spotify, Hosting"
              value={name}
              onChange={(e) => setName(e.target.value)}
              className="w-full rounded-xl bg-slate-950 border border-slate-700 px-3 py-2 text-sm text-white"
              required
            />
            <div className="grid grid-cols-2 gap-2">
              <input
                type="text"
                inputMode="decimal"
                placeholder="Monto esperado"
                value={amount}
                onChange={(e) => setAmount(e.target.value)}
                className="rounded-xl bg-slate-950 border border-slate-700 px-3 py-2 text-sm font-mono text-white"
                required
              />
              <select
                value={currency}
                onChange={(e) => setCurrency(e.target.value)}
                className="rounded-xl bg-slate-950 border border-slate-700 px-3 py-2 text-sm text-white"
              >
                <option value="USD">USD</option>
                <option value="VES">VES</option>
                <option value="EUR">EUR</option>
                <option value="USDT">USDT</option>
              </select>
            </div>
            <select
              value={accountId}
              onChange={(e) => setAccountId(e.target.value)}
              className="w-full rounded-xl bg-slate-950 border border-slate-700 px-3 py-2 text-sm text-white"
              required
            >
              <option value="">Cuenta de cargo...</option>
              {accounts
                .filter((a) => a.is_active)
                .map((acc) => (
                  <option key={acc.id} value={acc.id}>
                    {acc.name} ({acc.currency_code})
                  </option>
                ))}
            </select>
            <div className="grid grid-cols-2 gap-2">
              <select
                value={frequency}
                onChange={(e) => setFrequency(e.target.value)}
                className="rounded-xl bg-slate-950 border border-slate-700 px-3 py-2 text-sm text-white"
              >
                <option value="mensual">Mensual</option>
                <option value="semanal">Semanal</option>
                <option value="quincenal">Quincenal</option>
                <option value="trimestral">Trimestral</option>
                <option value="anual">Anual</option>
              </select>
              <input
                type="number"
                min={1}
                max={31}
                value={billingDay}
                onChange={(e) => setBillingDay(e.target.value)}
                placeholder="Día cobro"
                className="rounded-xl bg-slate-950 border border-slate-700 px-3 py-2 text-sm text-white"
                required
              />
            </div>
            <div>
              <label className="block text-xs text-slate-400 mb-1">Próxima ejecución</label>
              <input
                type="date"
                value={nextRunAt}
                onChange={(e) => setNextRunAt(e.target.value)}
                className="w-full rounded-xl bg-slate-950 border border-slate-700 px-3 py-2 text-sm text-white"
                required
              />
            </div>
            {error && <p className="text-xs text-rose-400">{error}</p>}
            <button
              type="submit"
              disabled={createSub.isPending}
              className="w-full rounded-xl bg-sky-600 py-2 text-sm font-semibold text-white hover:bg-sky-500"
            >
              Guardar suscripción
            </button>
          </form>

          <div className="lg:col-span-2 space-y-3">
            {subscriptions.map((sub) => (
              <div
                key={sub.id}
                className="flex items-center justify-between rounded-2xl border border-slate-800 bg-slate-900/70 px-4 py-3.5"
              >
                <div>
                  <p className="text-sm font-semibold text-white">{sub.name}</p>
                  <p className="text-xs text-slate-400">
                    {sub.frequency} · Día {sub.billing_day} · Próximo cobro: {formatShortDate(sub.next_run_at)} ·{" "}
                    <span className="uppercase">{sub.status}</span>
                  </p>
                </div>
                <div className="flex items-center gap-4">
                  <span className="font-mono text-sm font-bold text-white">
                    {formatMoney(sub.expected_amount, sub.currency_code)}
                  </span>
                  <button
                    type="button"
                    onClick={() => deleteSub.mutate(sub.id)}
                    className="text-slate-500 hover:text-rose-400"
                    title="Eliminar suscripción"
                  >
                    <Trash2 className="h-4 w-4" />
                  </button>
                </div>
              </div>
            ))}
            {subscriptions.length === 0 && (
              <div className="rounded-2xl border border-dashed border-slate-800 p-8 text-center text-sm text-slate-500">
                No tienes suscripciones registradas.
              </div>
            )}
          </div>
        </div>
      </div>
    </AppShell>
  );
}
