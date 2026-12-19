"use client";

import React, { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Trash2 } from "lucide-react";
import { AppShell } from "@/components/AppShell";
import { api } from "@/lib/api";
import { formatMoney } from "@/lib/format";

export default function AccountsPage() {
  const queryClient = useQueryClient();

  const { data: accounts = [] } = useQuery({ queryKey: ["accounts"], queryFn: api.listAccounts });
  const { data: categories = [] } = useQuery({ queryKey: ["categories"], queryFn: api.listCategories });

  const [accName, setAccName] = useState("");
  const [accType, setAccType] = useState("banco");
  const [accCurrency, setAccCurrency] = useState("USD");
  const [accInitial, setAccInitial] = useState("0");
  const [accError, setAccError] = useState<string | null>(null);

  const [catName, setCatName] = useState("");
  const [catType, setCatType] = useState<"gasto" | "ingreso">("gasto");
  const [catAnt, setCatAnt] = useState(false);
  const [catError, setCatError] = useState<string | null>(null);

  const createAccount = useMutation({
    mutationFn: api.createAccount,
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ["accounts"] });
      void queryClient.invalidateQueries({ queryKey: ["dashboard"] });
      setAccName("");
      setAccInitial("0");
      setAccError(null);
    },
    onError: (err: Error) => setAccError(err.message),
  });

  const deleteAccount = useMutation({
    mutationFn: api.deleteAccount,
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ["accounts"] });
      void queryClient.invalidateQueries({ queryKey: ["dashboard"] });
    },
    onError: (err: Error) => setAccError(err.message),
  });

  const createCategory = useMutation({
    mutationFn: api.createCategory,
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ["categories"] });
      setCatName("");
      setCatAnt(false);
      setCatError(null);
    },
    onError: (err: Error) => setCatError(err.message),
  });

  const deleteCategory = useMutation({
    mutationFn: api.deleteCategory,
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ["categories"] });
    },
  });

  return (
    <AppShell>
      <div className="space-y-8">
        <div>
          <h1 className="text-2xl font-bold text-white">Cuentas y Categorías</h1>
          <p className="text-sm text-slate-400">
            Administra tus cuentas multimoneda y categorías (incluyendo gastos hormiga).
          </p>
        </div>

        {/* Accounts Section */}
        <div className="grid grid-cols-1 lg:grid-cols-3 gap-6">
          <form
            onSubmit={(e) => {
              e.preventDefault();
              createAccount.mutate({
                name: accName,
                type: accType,
                currency_code: accCurrency,
                initial_balance: accInitial.trim().replace(",", ".") || "0",
              });
            }}
            className="rounded-2xl border border-slate-800 bg-slate-900/70 p-5 space-y-3"
          >
            <h2 className="text-base font-semibold text-white">Nueva cuenta</h2>
            <input
              type="text"
              placeholder="Ej. Zelle, Banesco, Efectivo"
              value={accName}
              onChange={(e) => setAccName(e.target.value)}
              className="w-full rounded-xl bg-slate-950 border border-slate-700 px-3 py-2 text-sm text-white"
              required
            />
            <div className="grid grid-cols-2 gap-2">
              <select
                value={accType}
                onChange={(e) => setAccType(e.target.value)}
                className="rounded-xl bg-slate-950 border border-slate-700 px-3 py-2 text-sm text-white"
              >
                <option value="banco">Banco</option>
                <option value="efectivo">Efectivo</option>
                <option value="tarjeta_virtual">Tarjeta virtual</option>
                <option value="wallet">Wallet</option>
              </select>
              <select
                value={accCurrency}
                onChange={(e) => setAccCurrency(e.target.value)}
                className="rounded-xl bg-slate-950 border border-slate-700 px-3 py-2 text-sm text-white"
              >
                <option value="USD">USD</option>
                <option value="VES">VES</option>
                <option value="EUR">EUR</option>
                <option value="USDT">USDT</option>
              </select>
            </div>
            <div>
              <label className="block text-xs text-slate-400 mb-1">Saldo inicial</label>
              <input
                type="text"
                inputMode="decimal"
                value={accInitial}
                onChange={(e) => setAccInitial(e.target.value)}
                className="w-full rounded-xl bg-slate-950 border border-slate-700 px-3 py-2 text-sm font-mono text-white"
              />
            </div>
            {accError && <p className="text-xs text-rose-400">{accError}</p>}
            <button
              type="submit"
              disabled={createAccount.isPending}
              className="w-full rounded-xl bg-sky-600 py-2 text-sm font-semibold text-white hover:bg-sky-500"
            >
              Crear cuenta
            </button>
          </form>

          <div className="lg:col-span-2 rounded-2xl border border-slate-800 bg-slate-900/70 p-5">
            <h2 className="text-base font-semibold text-white mb-3">Tus cuentas ({accounts.length})</h2>
            <div className="space-y-2">
              {accounts.map((acc) => (
                <div
                  key={acc.id}
                  className="flex items-center justify-between rounded-xl border border-slate-800 bg-slate-950/70 px-4 py-3"
                >
                  <div>
                    <p className="text-sm font-semibold text-white">{acc.name}</p>
                    <p className="text-xs text-slate-400">
                      {acc.type} · {acc.currency_code} · Inicial: {formatMoney(acc.initial_balance, acc.currency_code)}
                    </p>
                  </div>
                  <div className="flex items-center gap-4">
                    <span className="font-mono text-base font-bold text-emerald-400">
                      {formatMoney(acc.current_balance, acc.currency_code)}
                    </span>
                    <button
                      type="button"
                      onClick={() => deleteAccount.mutate(acc.id)}
                      className="text-slate-500 hover:text-rose-400"
                      title="Eliminar cuenta"
                    >
                      <Trash2 className="h-4 w-4" />
                    </button>
                  </div>
                </div>
              ))}
              {accounts.length === 0 && (
                <p className="text-sm text-slate-500">Aún no has creado cuentas.</p>
              )}
            </div>
          </div>
        </div>

        {/* Categories Section */}
        <div className="grid grid-cols-1 lg:grid-cols-3 gap-6">
          <form
            onSubmit={(e) => {
              e.preventDefault();
              createCategory.mutate({
                name: catName,
                type: catType,
                is_ant_expense: catType === "gasto" ? catAnt : false,
              });
            }}
            className="rounded-2xl border border-slate-800 bg-slate-900/70 p-5 space-y-3"
          >
            <h2 className="text-base font-semibold text-white">Nueva categoría</h2>
            <input
              type="text"
              placeholder="Ej. Café, Supermercado, Salario"
              value={catName}
              onChange={(e) => setCatName(e.target.value)}
              className="w-full rounded-xl bg-slate-950 border border-slate-700 px-3 py-2 text-sm text-white"
              required
            />
            <select
              value={catType}
              onChange={(e) => setCatType(e.target.value as "gasto" | "ingreso")}
              className="w-full rounded-xl bg-slate-950 border border-slate-700 px-3 py-2 text-sm text-white"
            >
              <option value="gasto">Gasto</option>
              <option value="ingreso">Ingreso</option>
            </select>
            {catType === "gasto" && (
              <label className="flex items-center gap-2 text-sm text-slate-300">
                <input
                  type="checkbox"
                  checked={catAnt}
                  onChange={(e) => setCatAnt(e.target.checked)}
                  className="rounded border-slate-700 bg-slate-950"
                />
                Marcar como gasto hormiga
              </label>
            )}
            {catError && <p className="text-xs text-rose-400">{catError}</p>}
            <button
              type="submit"
              disabled={createCategory.isPending}
              className="w-full rounded-xl bg-sky-600 py-2 text-sm font-semibold text-white hover:bg-sky-500"
            >
              Crear categoría
            </button>
          </form>

          <div className="lg:col-span-2 rounded-2xl border border-slate-800 bg-slate-900/70 p-5">
            <h2 className="text-base font-semibold text-white mb-3">Categorías ({categories.length})</h2>
            <div className="grid grid-cols-1 sm:grid-cols-2 gap-2">
              {categories.map((cat) => (
                <div
                  key={cat.id}
                  className="flex items-center justify-between rounded-xl border border-slate-800 bg-slate-950/70 px-3 py-2.5"
                >
                  <div>
                    <p className="text-sm font-medium text-white">{cat.name}</p>
                    <p className="text-xs text-slate-400">
                      {cat.type} {cat.is_ant_expense ? "· 🔥 Gasto hormiga" : ""}
                    </p>
                  </div>
                  <button
                    type="button"
                    onClick={() => deleteCategory.mutate(cat.id)}
                    className="text-slate-500 hover:text-rose-400"
                    title="Eliminar categoría"
                  >
                    <Trash2 className="h-4 w-4" />
                  </button>
                </div>
              ))}
              {categories.length === 0 && (
                <p className="text-sm text-slate-500">Aún no has creado categorías.</p>
              )}
            </div>
          </div>
        </div>
      </div>
    </AppShell>
  );
}
