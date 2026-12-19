"use client";

import React, { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Flame, Plus, Trash2 } from "lucide-react";
import { toast } from "sonner";
import { AppShell } from "@/components/AppShell";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Select } from "@/components/ui/select";
import { Skeleton } from "@/components/ui/skeleton";
import { api } from "@/lib/api";
import { formatMoney } from "@/lib/format";

export default function BudgetsPage() {
  const queryClient = useQueryClient();

  const [month, setMonth] = useState(() => new Date().toISOString().slice(0, 7));
  const [threshold, setThreshold] = useState("5");

  const [createOpen, setCreateOpen] = useState(false);
  const [categoryId, setCategoryId] = useState("");
  const [monthlyLimit, setMonthlyLimit] = useState("");
  const [alertPct, setAlertPct] = useState("80");

  const { data: categories = [] } = useQuery({
    queryKey: ["categories"],
    queryFn: api.listCategories,
  });

  const { data: summary, isLoading: loadingBudgets } = useQuery({
    queryKey: ["budgets", month],
    queryFn: () => api.getBudgetSummary(month),
  });

  const { data: antReport, isLoading: loadingAnt } = useQuery({
    queryKey: ["ant-expenses", month, threshold],
    queryFn: () => api.getAntExpenses(month, threshold || "5"),
  });

  const createBudget = useMutation({
    mutationFn: api.createBudget,
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ["budgets"] });
      toast.success("Presupuesto mensual creado");
      setCategoryId("");
      setMonthlyLimit("");
      setAlertPct("80");
      setCreateOpen(false);
    },
    onError: (err: Error) => toast.error(err.message),
  });

  const deleteBudget = useMutation({
    mutationFn: api.deleteBudget,
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ["budgets"] });
      toast.success("Presupuesto eliminado");
    },
    onError: (err: Error) => toast.error(err.message),
  });

  const expenseCategories = categories.filter((c) => c.type === "gasto");

  return (
    <AppShell>
      <div className="space-y-6">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div>
            <h1 className="text-2xl font-bold tracking-tight">Presupuestos y Gastos Hormiga</h1>
            <p className="text-sm text-muted-foreground">
              Seguimiento mensual por categoría en moneda refugio y detector automático de fugas pequeñas.
            </p>
          </div>
          <div className="flex items-center gap-2">
            <Input
              type="month"
              value={month}
              onChange={(e) => setMonth(e.target.value)}
              className="w-40 font-mono tabular-nums"
            />
            <Button size="sm" onClick={() => setCreateOpen(true)}>
              <Plus className="h-4 w-4" />
              Nuevo presupuesto
            </Button>
          </div>
        </div>

        {/* Highlighted Ant Expenses Intelligence Panel */}
        <Card className="border-amber-500/40 bg-gradient-to-br from-amber-500/10 via-card to-card">
          <CardHeader>
            <div className="flex flex-wrap items-center justify-between gap-3">
              <div className="flex items-center gap-2">
                <Flame className="h-5 w-5 text-amber-500" />
                <div>
                  <CardTitle>Gastos Hormiga del Mes ({month})</CardTitle>
                  <CardDescription>
                    Compras confirmadas por debajo del umbral o marcadas en categorías hormiga.
                  </CardDescription>
                </div>
              </div>
              <div className="flex items-center gap-2">
                <Label htmlFor="ant-threshold" className="whitespace-nowrap">
                  Umbral máx:
                </Label>
                <Select
                  id="ant-threshold"
                  value={threshold}
                  onChange={(e) => setThreshold(e.target.value)}
                  className="w-28 font-mono tabular-nums"
                >
                  <option value="3">$3</option>
                  <option value="5">$5</option>
                  <option value="10">$10</option>
                  <option value="15">$15</option>
                  <option value="20">$20</option>
                </Select>
              </div>
            </div>
          </CardHeader>
          <CardContent>
            {loadingAnt ? (
              <div className="grid grid-cols-1 md:grid-cols-3 gap-4">
                <Skeleton className="h-20 w-full" />
                <Skeleton className="h-20 w-full" />
                <Skeleton className="h-20 w-full" />
              </div>
            ) : antReport ? (
              <div className="grid grid-cols-1 md:grid-cols-3 gap-4">
                <div className="rounded-xl border border-border bg-card/80 p-4">
                  <p className="text-xs text-muted-foreground">Total del mes ({antReport.count} compras)</p>
                  <p className="mt-1 text-2xl font-bold font-mono tabular-nums text-amber-500">
                    {formatMoney(antReport.total_ant_expenses, antReport.currency_code)}
                  </p>
                </div>
                <div className="rounded-xl border border-border bg-card/80 p-4">
                  <p className="text-xs text-muted-foreground">Proyección anualizada (× 12)</p>
                  <p className="mt-1 text-2xl font-bold font-mono tabular-nums text-rose-500">
                    {formatMoney(antReport.annualized_projection, antReport.currency_code)}
                  </p>
                </div>
                <div className="rounded-xl border border-border bg-card/80 p-4">
                  <p className="text-xs text-muted-foreground mb-1.5">Top 3 categorías hormiga</p>
                  {antReport.top_categories.length === 0 ? (
                    <p className="text-xs text-muted-foreground">Sin gastos hormiga en {month}.</p>
                  ) : (
                    <div className="space-y-1">
                      {antReport.top_categories.map((cat) => (
                        <div key={cat.category_id} className="flex justify-between text-xs">
                          <span className="truncate">
                            {cat.category_name} ({cat.count})
                          </span>
                          <span className="font-mono font-semibold tabular-nums text-amber-500">
                            {formatMoney(cat.total_refuge, antReport.currency_code)}
                          </span>
                        </div>
                      ))}
                    </div>
                  )}
                </div>
              </div>
            ) : null}
          </CardContent>
        </Card>

        {/* Monthly Budget Cards */}
        {loadingBudgets ? (
          <div className="grid grid-cols-1 md:grid-cols-2 lg:grid-cols-3 gap-4">
            <Skeleton className="h-36 w-full rounded-xl" />
            <Skeleton className="h-36 w-full rounded-xl" />
            <Skeleton className="h-36 w-full rounded-xl" />
          </div>
        ) : !summary || summary.items.length === 0 ? (
          <Card className="border-dashed">
            <CardContent className="py-12 text-center text-sm text-muted-foreground">
              No tienes presupuestos configurados. Crea uno para recibir alertas al alcanzar tu umbral.
            </CardContent>
          </Card>
        ) : (
          <div className="grid grid-cols-1 md:grid-cols-2 lg:grid-cols-3 gap-4">
            {summary.items.map((b) => {
              const pct = Math.min(100, Math.max(0, Number(b.consumed_pct) || 0));
              const barColor =
                b.status === "excedido"
                  ? "bg-rose-500"
                  : b.status === "alerta"
                  ? "bg-amber-500"
                  : "bg-emerald-500";
              const badgeVariant =
                b.status === "excedido"
                  ? "destructive"
                  : b.status === "alerta"
                  ? "warning"
                  : "success";

              return (
                <Card key={b.id}>
                  <CardHeader className="pb-2">
                    <div className="flex items-start justify-between gap-2">
                      <div>
                        <CardTitle className="text-base">{b.category_name}</CardTitle>
                        <CardDescription>Alerta al {b.alert_threshold_pct}%</CardDescription>
                      </div>
                      <div className="flex items-center gap-1">
                        <Badge variant={badgeVariant}>{b.status}</Badge>
                        <Button
                          size="icon"
                          variant="ghost"
                          onClick={() => deleteBudget.mutate(b.id)}
                          className="h-7 w-7 text-muted-foreground hover:text-rose-500"
                          title="Eliminar presupuesto"
                        >
                          <Trash2 className="h-3.5 w-3.5" />
                        </Button>
                      </div>
                    </div>
                  </CardHeader>

                  <CardContent className="space-y-3">
                    <div className="flex items-baseline justify-between">
                      <span className="font-mono text-xl font-bold tabular-nums">
                        {formatMoney(b.spent_amount, b.currency_code)}
                      </span>
                      <span className="font-mono text-xs tabular-nums text-muted-foreground">
                        de {formatMoney(b.monthly_limit, b.currency_code)}
                      </span>
                    </div>

                    <div className="space-y-1">
                      <div className="h-2.5 w-full overflow-hidden rounded-full bg-secondary">
                        <div
                          className={`h-full rounded-full transition-all ${barColor}`}
                          style={{ width: `${pct}%` }}
                        />
                      </div>
                      <div className="flex justify-between text-[11px] font-mono tabular-nums text-muted-foreground">
                        <span>{b.consumed_pct}% consumido</span>
                        <span>
                          Resta: {formatMoney(b.remaining_amount, b.currency_code)}
                        </span>
                      </div>
                    </div>
                  </CardContent>
                </Card>
              );
            })}
          </div>
        )}

        {/* Create Budget Dialog */}
        <Dialog open={createOpen} onOpenChange={setCreateOpen}>
          <DialogContent>
            <DialogHeader>
              <DialogTitle>Nuevo Presupuesto Mensual</DialogTitle>
              <DialogDescription>
                Define un tope mensual en tu moneda refugio y recibe alertas automáticas.
              </DialogDescription>
            </DialogHeader>
            <form
              onSubmit={(e) => {
                e.preventDefault();
                createBudget.mutate({
                  category_id: categoryId,
                  monthly_limit: monthlyLimit.trim().replace(",", "."),
                  alert_threshold_pct: Number(alertPct),
                });
              }}
              className="space-y-3.5"
            >
              <div className="space-y-1.5">
                <Label>Categoría de gasto</Label>
                <Select value={categoryId} onChange={(e) => setCategoryId(e.target.value)} required>
                  <option value="">Seleccionar categoría...</option>
                  {expenseCategories.map((c) => (
                    <option key={c.id} value={c.id}>
                      {c.name}
                    </option>
                  ))}
                </Select>
              </div>
              <div className="grid grid-cols-2 gap-3">
                <div className="space-y-1.5">
                  <Label>Límite mensual</Label>
                  <Input
                    type="text"
                    inputMode="decimal"
                    placeholder="200.00"
                    value={monthlyLimit}
                    onChange={(e) => setMonthlyLimit(e.target.value)}
                    className="font-mono tabular-nums"
                    required
                  />
                </div>
                <div className="space-y-1.5">
                  <Label>Umbral de alerta (%)</Label>
                  <Input
                    type="number"
                    min={1}
                    max={100}
                    value={alertPct}
                    onChange={(e) => setAlertPct(e.target.value)}
                    className="font-mono tabular-nums"
                    required
                  />
                </div>
              </div>
              <Button type="submit" disabled={createBudget.isPending} className="w-full">
                {createBudget.isPending ? "Guardando..." : "Crear presupuesto"}
              </Button>
            </form>
          </DialogContent>
        </Dialog>
      </div>
    </AppShell>
  );
}
