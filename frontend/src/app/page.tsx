"use client";

import React from "react";
import Link from "next/link";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Check, Clock, Flame, TrendingUp, Wallet, X } from "lucide-react";
import { toast } from "sonner";
import { AppShell } from "@/components/AppShell";
import { DashboardCharts } from "@/components/DashboardCharts";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Skeleton } from "@/components/ui/skeleton";
import { api } from "@/lib/api";
import { formatMoney, formatRate, formatShortDate } from "@/lib/format";

function DashboardSkeleton() {
  return (
    <div className="space-y-6">
      <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-4">
        {[1, 2, 3, 4].map((n) => (
          <Card key={n}>
            <CardHeader className="pb-2">
              <Skeleton className="h-4 w-28" />
            </CardHeader>
            <CardContent className="space-y-2">
              <Skeleton className="h-8 w-36" />
              <Skeleton className="h-3 w-24" />
            </CardContent>
          </Card>
        ))}
      </div>
      <div className="grid grid-cols-1 lg:grid-cols-2 gap-6">
        <Skeleton className="h-80 w-full rounded-xl" />
        <Skeleton className="h-80 w-full rounded-xl" />
      </div>
    </div>
  );
}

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
      toast.success("Transacción confirmada y aplicada al saldo");
    },
    onError: (err: Error) => toast.error(err.message),
  });

  const discardMutation = useMutation({
    mutationFn: (id: string) => api.deleteTransaction(id),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ["dashboard"] });
      void queryClient.invalidateQueries({ queryKey: ["transactions"] });
      toast.info("Transacción pendiente omitida");
    },
    onError: (err: Error) => toast.error(err.message),
  });

  return (
    <AppShell>
      <div className="space-y-6">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div>
            <h1 className="text-2xl font-bold tracking-tight">Dashboard</h1>
            <p className="text-sm text-muted-foreground">
              Patrimonio consolidado en moneda refugio, saldos activos y tasas en tiempo real.
            </p>
          </div>
          <Link href="/transactions">
            <Button variant="outline" size="sm">
              Ver historial completo
            </Button>
          </Link>
        </div>

        {isLoading && <DashboardSkeleton />}

        {error && (
          <Card className="border-rose-500/40 bg-rose-500/5">
            <CardContent className="p-4 text-sm text-rose-500">
              Error cargando dashboard: {error instanceof Error ? error.message : "Error desconocido"}
            </CardContent>
          </Card>
        )}

        {summary && (
          <>
            {/* Top KPI Cards */}
            <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-4">
              <Card className="border-primary/30 bg-gradient-to-br from-primary/10 via-card to-card">
                <CardHeader className="flex flex-row items-center justify-between pb-2">
                  <CardDescription>Patrimonio Neto ({summary.refuge_currency})</CardDescription>
                  <Wallet className="h-4 w-4 text-primary" />
                </CardHeader>
                <CardContent>
                  <p className="text-3xl font-bold font-mono tabular-nums text-emerald-500">
                    {formatMoney(summary.total_net_worth, summary.refuge_currency)}
                  </p>
                  <p className="mt-1 text-xs text-muted-foreground">
                    {summary.accounts.length} cuenta(s) activa(s)
                  </p>
                </CardContent>
              </Card>

              <Card>
                <CardHeader className="flex flex-row items-center justify-between pb-2">
                  <CardDescription>Por Confirmar</CardDescription>
                  <Clock className="h-4 w-4 text-amber-500" />
                </CardHeader>
                <CardContent>
                  <p className="text-3xl font-bold font-mono tabular-nums text-amber-500">
                    {summary.pending_transactions.length}
                  </p>
                  <p className="mt-1 text-xs text-muted-foreground">
                    Movimientos en estado pendiente
                  </p>
                </CardContent>
              </Card>

              <Card>
                <CardHeader className="flex flex-row items-center justify-between pb-2">
                  <CardDescription>Gastos Hormiga (6m)</CardDescription>
                  <Flame className="h-4 w-4 text-amber-500" />
                </CardHeader>
                <CardContent>
                  <p className="text-3xl font-bold font-mono tabular-nums text-amber-500">
                    {formatMoney(summary.total_ant_expenses, summary.refuge_currency)}
                  </p>
                  <p className="mt-1 text-xs text-muted-foreground">
                    Acumulado en categorías hormiga
                  </p>
                </CardContent>
              </Card>

              <Card>
                <CardHeader className="flex flex-row items-center justify-between pb-2">
                  <CardDescription>Tasas Activas</CardDescription>
                  <TrendingUp className="h-4 w-4 text-sky-500" />
                </CardHeader>
                <CardContent>
                  {summary.latest_rates.length === 0 ? (
                    <p className="text-xs text-muted-foreground">
                      Sin tasas registradas.{" "}
                      <Link href="/settings" className="text-primary underline">
                        Registrar
                      </Link>
                    </p>
                  ) : (
                    <div className="space-y-1.5">
                      {summary.latest_rates.map((r) => (
                        <div
                          key={`${r.source}-${r.from_currency}-${r.to_currency}`}
                          className="flex items-center justify-between gap-2 text-xs"
                        >
                          <Badge variant="info" className="px-2 py-0 text-[10px]">
                            {r.source}
                          </Badge>
                          <div className="text-right">
                            <span className="font-mono font-semibold tabular-nums text-sky-500">
                              {formatRate(r.rate)}
                            </span>
                            <span className="ml-1.5 text-[10px] text-muted-foreground">
                              {formatShortDate(r.recorded_at)}
                            </span>
                          </div>
                        </div>
                      ))}
                    </div>
                  )}
                </CardContent>
              </Card>
            </div>

            {/* Active Accounts Quick List */}
            <div>
              <div className="flex items-center justify-between mb-3">
                <h2 className="text-sm font-semibold text-muted-foreground uppercase tracking-wide">
                  Cuentas activas
                </h2>
                <Link href="/accounts" className="text-xs text-primary hover:underline">
                  Administrar cuentas
                </Link>
              </div>
              {summary.accounts.length === 0 ? (
                <Card className="border-dashed">
                  <CardContent className="p-6 text-center text-sm text-muted-foreground">
                    No tienes cuentas activas.{" "}
                    <Link href="/accounts" className="text-primary underline">
                      Crea tu primera cuenta
                    </Link>
                  </CardContent>
                </Card>
              ) : (
                <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-4">
                  {summary.accounts.map((acc) => {
                    const isNeg = acc.current_balance.trim().startsWith("-");
                    return (
                      <Card key={acc.id}>
                        <CardHeader className="flex flex-row items-center justify-between pb-2">
                          <CardTitle className="text-sm truncate">{acc.name}</CardTitle>
                          <Badge variant="secondary">{acc.currency_code}</Badge>
                        </CardHeader>
                        <CardContent>
                          <p
                            className={`text-xl font-bold font-mono tabular-nums ${
                              isNeg ? "text-rose-500" : "text-emerald-500"
                            }`}
                          >
                            {formatMoney(acc.current_balance, acc.currency_code)}
                          </p>
                          <p className="mt-1 text-xs font-mono tabular-nums text-muted-foreground">
                            {acc.has_rate
                              ? `≈ ${formatMoney(acc.refuge_balance, summary.refuge_currency)}`
                              : `Sin tasa a ${summary.refuge_currency}`}
                          </p>
                        </CardContent>
                      </Card>
                    );
                  })}
                </div>
              )}
            </div>

            {/* Pending Transactions */}
            {summary.pending_transactions.length > 0 && (
              <Card className="border-amber-500/40 bg-amber-500/5">
                <CardHeader>
                  <CardTitle className="text-amber-500 text-sm">
                    Transacciones pendientes por confirmar ({summary.pending_transactions.length})
                  </CardTitle>
                  <CardDescription>
                    No afectan tu saldo real hasta que las confirmes.
                  </CardDescription>
                </CardHeader>
                <CardContent className="space-y-2">
                  {summary.pending_transactions.map((tx) => (
                    <div
                      key={tx.id}
                      className="flex flex-wrap items-center justify-between gap-3 rounded-xl border border-border bg-card px-4 py-3"
                    >
                      <div>
                        <p className="text-sm font-medium">{tx.notes || "Movimiento pendiente"}</p>
                        <p className="text-xs text-muted-foreground">
                          {formatShortDate(tx.transaction_date)} · Origen: {tx.origin}
                        </p>
                      </div>
                      <div className="flex items-center gap-2">
                        <span className="font-mono text-sm font-semibold tabular-nums text-amber-500 mr-2">
                          {formatMoney(tx.amount, tx.currency_code)}
                        </span>
                        <Button
                          size="sm"
                          variant="success"
                          onClick={() => confirmMutation.mutate(tx.id)}
                          disabled={confirmMutation.isPending}
                        >
                          <Check className="h-3.5 w-3.5" />
                          Confirmar
                        </Button>
                        <Button
                          size="sm"
                          variant="outline"
                          onClick={() => discardMutation.mutate(tx.id)}
                          disabled={discardMutation.isPending}
                          className="text-rose-500 hover:text-rose-500"
                        >
                          <X className="h-3.5 w-3.5" />
                          Omitir
                        </Button>
                      </div>
                    </div>
                  ))}
                </CardContent>
              </Card>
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
