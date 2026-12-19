"use client";

import React, { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Trash2 } from "lucide-react";
import { AppShell } from "@/components/AppShell";
import { api } from "@/lib/api";
import { formatMoney, formatShortDate } from "@/lib/format";
import type { Debt } from "@/lib/types";

export default function DebtsPage() {
  const queryClient = useQueryClient();
  const { data: debts = [] } = useQuery({ queryKey: ["debts"], queryFn: api.listDebts });
  const { data: accounts = [] } = useQuery({ queryKey: ["accounts"], queryFn: api.listAccounts });

  const [direction, setDirection] = useState<"por_pagar" | "por_cobrar">("por_pagar");
  const [counterparty, setCounterparty] = useState("");
  const [amount, setAmount] = useState("");
  const [currency, setCurrency] = useState("USD");
  const [dueAt, setDueAt] = useState("");
  const [notes, setNotes] = useState("");
  const [formError, setFormError] = useState<string | null>(null);

  // Payment modal state
  const [payingDebt, setPayingDebt] = useState<Debt | null>(null);
  const [payAccountId, setPayAccountId] = useState("");
  const [payAmount, setPayAmount] = useState("");
  const [payRate, setPayRate] = useState("");
  const [payError, setPayError] = useState<string | null>(null);

  const createDebt = useMutation({
    mutationFn: api.createDebt,
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ["debts"] });
      setCounterparty("");
      setAmount("");
      setDueAt("");
      setNotes("");
      setFormError(null);
    },
    onError: (err: Error) => setFormError(err.message),
  });

  const deleteDebt = useMutation({
    mutationFn: api.deleteDebt,
    onSuccess: () => void queryClient.invalidateQueries({ queryKey: ["debts"] }),
  });

  const registerPayment = useMutation({
    mutationFn: ({
      debtID,
      body,
    }: {
      debtID: string;
      body: { account_id: string; payment_amount: string; exchange_rate_applied?: string | null };
    }) => api.registerDebtPayment(debtID, body),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ["debts"] });
      void queryClient.invalidateQueries({ queryKey: ["accounts"] });
      void queryClient.invalidateQueries({ queryKey: ["dashboard"] });
      setPayingDebt(null);
      setPayAmount("");
      setPayRate("");
      setPayError(null);
    },
    onError: (err: Error) => setPayError(err.message),
  });

  return (
    <AppShell>
      <div className="space-y-6">
        <div>
          <h1 className="text-2xl font-bold text-white">Deudas Multimoneda</h1>
          <p className="text-sm text-slate-400">
            Gestiona cuentas por pagar/cobrar y registra abonos en la misma o distinta moneda (ej. USD pagado en VES).
          </p>
        </div>

        <div className="grid grid-cols-1 lg:grid-cols-3 gap-6">
          <form
            onSubmit={(e) => {
              e.preventDefault();
              createDebt.mutate({
                direction,
                counterparty,
                original_amount: amount.trim().replace(",", "."),
                currency_code: currency,
                due_at: dueAt || undefined,
                notes: notes || undefined,
              });
            }}
            className="rounded-2xl border border-slate-800 bg-slate-900/70 p-5 space-y-3"
          >
            <h2 className="text-base font-semibold text-white">Nueva deuda</h2>
            <select
              value={direction}
              onChange={(e) => setDirection(e.target.value as "por_pagar" | "por_cobrar")}
              className="w-full rounded-xl bg-slate-950 border border-slate-700 px-3 py-2 text-sm text-white"
            >
              <option value="por_pagar">Por pagar (yo debo)</option>
              <option value="por_cobrar">Por cobrar (me deben)</option>
            </select>
            <input
              type="text"
              placeholder="Contraparte (ej. Juan Pérez)"
              value={counterparty}
              onChange={(e) => setCounterparty(e.target.value)}
              className="w-full rounded-xl bg-slate-950 border border-slate-700 px-3 py-2 text-sm text-white"
              required
            />
            <div className="grid grid-cols-2 gap-2">
              <input
                type="text"
                inputMode="decimal"
                placeholder="Monto"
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
            <div>
              <label className="block text-xs text-slate-400 mb-1">Fecha límite (opcional)</label>
              <input
                type="date"
                value={dueAt}
                onChange={(e) => setDueAt(e.target.value)}
                className="w-full rounded-xl bg-slate-950 border border-slate-700 px-3 py-2 text-sm text-white"
              />
            </div>
            <input
              type="text"
              placeholder="Notas"
              value={notes}
              onChange={(e) => setNotes(e.target.value)}
              className="w-full rounded-xl bg-slate-950 border border-slate-700 px-3 py-2 text-sm text-white"
            />
            {formError && <p className="text-xs text-rose-400">{formError}</p>}
            <button
              type="submit"
              disabled={createDebt.isPending}
              className="w-full rounded-xl bg-sky-600 py-2 text-sm font-semibold text-white hover:bg-sky-500"
            >
              Registrar deuda
            </button>
          </form>

          <div className="lg:col-span-2 space-y-3">
            {debts.map((debt) => (
              <div
                key={debt.id}
                className="rounded-2xl border border-slate-800 bg-slate-900/70 p-4 flex flex-wrap items-center justify-between gap-4"
              >
                <div>
                  <div className="flex items-center gap-2">
                    <span className="text-sm font-semibold text-white">{debt.counterparty}</span>
                    <span
                      className={`rounded-full px-2 py-0.5 text-[10px] font-medium ${
                        debt.direction === "por_pagar"
                          ? "bg-rose-950 text-rose-300"
                          : "bg-emerald-950 text-emerald-300"
                      }`}
                    >
                      {debt.direction === "por_pagar" ? "Por pagar" : "Por cobrar"}
                    </span>
                    <span
                      className={`rounded-full px-2 py-0.5 text-[10px] font-medium ${
                        debt.status === "pagada"
                          ? "bg-slate-800 text-slate-400"
                          : "bg-amber-950 text-amber-300"
                      }`}
                    >
                      {debt.status}
                    </span>
                  </div>
                  <p className="text-xs text-slate-400 mt-1">
                    Original: {formatMoney(debt.original_amount, debt.currency_code)} · Abonado:{" "}
                    {formatMoney(debt.paid_amount, debt.currency_code)} · Vence: {formatShortDate(debt.due_at)}
                  </p>
                </div>

                <div className="flex items-center gap-3">
                  <div className="text-right">
                    <p className="text-xs text-slate-400">Restante</p>
                    <p className="font-mono text-base font-bold text-white">
                      {formatMoney(debt.remaining_amount, debt.currency_code)}
                    </p>
                  </div>
                  {debt.status === "abierta" && (
                    <button
                      type="button"
                      onClick={() => {
                        setPayingDebt(debt);
                        setPayError(null);
                      }}
                      className="rounded-xl bg-emerald-600 px-3 py-1.5 text-xs font-semibold text-white hover:bg-emerald-500"
                    >
                      Abonar
                    </button>
                  )}
                  <button
                    type="button"
                    onClick={() => deleteDebt.mutate(debt.id)}
                    className="text-slate-500 hover:text-rose-400"
                    title="Eliminar deuda"
                  >
                    <Trash2 className="h-4 w-4" />
                  </button>
                </div>
              </div>
            ))}
            {debts.length === 0 && (
              <div className="rounded-2xl border border-dashed border-slate-800 p-8 text-center text-sm text-slate-500">
                No tienes deudas registradas.
              </div>
            )}
          </div>
        </div>

        {/* Cross-currency payment modal */}
        {payingDebt && (
          <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/70 p-4">
            <form
              onSubmit={(e) => {
                e.preventDefault();
                registerPayment.mutate({
                  debtID: payingDebt.id,
                  body: {
                    account_id: payAccountId,
                    payment_amount: payAmount.trim().replace(",", "."),
                    exchange_rate_applied: payRate.trim() ? payRate.trim().replace(",", ".") : null,
                  },
                });
              }}
              className="w-full max-w-md rounded-2xl border border-slate-800 bg-slate-900 p-5 space-y-3"
            >
              <h3 className="text-base font-semibold text-white">
                Registrar abono — {payingDebt.counterparty}
              </h3>
              <p className="text-xs text-slate-400">
                Saldo pendiente: {formatMoney(payingDebt.remaining_amount, payingDebt.currency_code)}
              </p>

              <select
                value={payAccountId}
                onChange={(e) => setPayAccountId(e.target.value)}
                className="w-full rounded-xl bg-slate-950 border border-slate-700 px-3 py-2 text-sm text-white"
                required
              >
                <option value="">Cuenta de pago (misma o distinta moneda)...</option>
                {accounts
                  .filter((a) => a.is_active)
                  .map((acc) => (
                    <option key={acc.id} value={acc.id}>
                      {acc.name} ({acc.currency_code})
                    </option>
                  ))}
              </select>

              <input
                type="text"
                inputMode="decimal"
                placeholder="Monto en la moneda de la cuenta elegida"
                value={payAmount}
                onChange={(e) => setPayAmount(e.target.value)}
                className="w-full rounded-xl bg-slate-950 border border-slate-700 px-3 py-2 text-sm font-mono text-white"
                required
              />

              {(() => {
                const selectedAcc = accounts.find((a) => a.id === payAccountId);
                const isCross = selectedAcc && selectedAcc.currency_code !== payingDebt.currency_code;
                return (
                  <div className="space-y-1">
                    <label className="block text-xs text-slate-400">
                      Tasa manual opcional (exchange_rate_applied)
                    </label>
                    <input
                      type="text"
                      inputMode="decimal"
                      placeholder={
                        isCross
                          ? `Opcional: tasa ${selectedAcc.currency_code}/${payingDebt.currency_code} (vacío = tasa del día o par inverso)`
                          : "Opcional: dejar vacío para tasa automática"
                      }
                      value={payRate}
                      onChange={(e) => setPayRate(e.target.value)}
                      className="w-full rounded-xl bg-slate-950 border border-slate-700 px-3 py-2 text-sm font-mono text-white"
                    />
                    {isCross && (
                      <p className="text-[11px] text-sky-400">
                        Pago en moneda cruzada ({selectedAcc.currency_code} → {payingDebt.currency_code}): si dejas este campo vacío se usará automáticamente la última tasa registrada o su par inverso.
                      </p>
                    )}
                  </div>
                );
              })()}

              {payError && <p className="text-xs text-rose-400">{payError}</p>}

              <div className="flex gap-2 justify-end pt-2">
                <button
                  type="button"
                  onClick={() => setPayingDebt(null)}
                  className="rounded-xl bg-slate-800 px-4 py-2 text-xs text-slate-300"
                >
                  Cancelar
                </button>
                <button
                  type="submit"
                  disabled={registerPayment.isPending}
                  className="rounded-xl bg-emerald-600 px-4 py-2 text-xs font-semibold text-white hover:bg-emerald-500"
                >
                  Confirmar abono
                </button>
              </div>
            </form>
          </div>
        )}
      </div>
    </AppShell>
  );
}
