"use client";

import React, { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import {
  CartesianGrid,
  Legend,
  Line,
  LineChart,
  ResponsiveContainer,
  Tooltip,
  XAxis,
  YAxis,
} from "recharts";
import { ArrowDownUp, BarChart3, Scale } from "lucide-react";
import { AppShell } from "@/components/AppShell";
import { Badge } from "@/components/ui/badge";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Select } from "@/components/ui/select";
import { Skeleton } from "@/components/ui/skeleton";
import { Tabs, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { api } from "@/lib/api";
import { formatMoney, formatRate } from "@/lib/format";

const MONTHS = [
  "Enero",
  "Febrero",
  "Marzo",
  "Abril",
  "Mayo",
  "Junio",
  "Julio",
  "Agosto",
  "Septiembre",
  "Octubre",
  "Noviembre",
  "Diciembre",
];

export default function ReportsPage() {
  const now = new Date();
  const [period, setPeriod] = useState<"monthly" | "yearly">("monthly");
  const [year, setYear] = useState(now.getUTCFullYear());
  const [month, setMonth] = useState(now.getUTCMonth() + 1);
  const [days, setDays] = useState(30);

  const { data: pnl, isLoading: loadingPnL } = useQuery({
    queryKey: ["pnl", period, year, month],
    queryFn: () => api.getPnL(period, year, period === "monthly" ? month : undefined),
  });

  const { data: fxGap, isLoading: loadingFX } = useQuery({
    queryKey: ["fx-gap", days],
    queryFn: () => api.getFXGap(days),
  });

  const fxChartData = (fxGap?.series ?? []).map((pt) => ({
    date: pt.date.slice(5),
    bcv: Number(pt.bcv),
    p2p: Number(pt.p2p),
  }));

  return (
    <AppShell>
      <div className="space-y-8">
        {/* P&L Section */}
        <div className="space-y-4">
          <div className="flex flex-wrap items-center justify-between gap-3">
            <div>
              <h1 className="text-2xl font-bold tracking-tight">Reporte Real (P&amp;L) y Brecha Cambiaria</h1>
              <p className="text-sm text-muted-foreground">
                Separación estricta entre flujo operativo, inversiones y diferencial cambiario/inflación.
              </p>
            </div>
            <div className="flex flex-wrap items-center gap-2">
              <Tabs
                value={period}
                onValueChange={(v) => setPeriod(v as "monthly" | "yearly")}
              >
                <TabsList>
                  <TabsTrigger value="monthly">Mensual</TabsTrigger>
                  <TabsTrigger value="yearly">Anual</TabsTrigger>
                </TabsList>
              </Tabs>
              <Select
                value={String(year)}
                onChange={(e) => setYear(Number(e.target.value))}
                className="w-24 font-mono tabular-nums"
              >
                {[year - 1, year, year + 1].map((y) => (
                  <option key={y} value={y}>
                    {y}
                  </option>
                ))}
              </Select>
              {period === "monthly" && (
                <Select
                  value={String(month)}
                  onChange={(e) => setMonth(Number(e.target.value))}
                  className="w-36"
                >
                  {MONTHS.map((label, idx) => (
                    <option key={label} value={idx + 1}>
                      {label}
                    </option>
                  ))}
                </Select>
              )}
            </div>
          </div>

          {loadingPnL ? (
            <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-5 gap-4">
              {[1, 2, 3, 4, 5].map((n) => (
                <Skeleton key={n} className="h-28 w-full rounded-xl" />
              ))}
            </div>
          ) : pnl ? (
            <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-5 gap-4">
              <Card>
                <CardHeader className="pb-2">
                  <CardDescription>Ingresos Operativos</CardDescription>
                </CardHeader>
                <CardContent>
                  <p className="text-xl font-bold font-mono tabular-nums text-emerald-500">
                    +{formatMoney(pnl.operating_income, pnl.currency_code)}
                  </p>
                </CardContent>
              </Card>

              <Card>
                <CardHeader className="pb-2">
                  <CardDescription>Gastos Operativos</CardDescription>
                </CardHeader>
                <CardContent>
                  <p className="text-xl font-bold font-mono tabular-nums text-rose-500">
                    -{formatMoney(pnl.operating_expenses, pnl.currency_code)}
                  </p>
                  <p className="mt-1 text-[10px] text-muted-foreground">Sin transferencias</p>
                </CardContent>
              </Card>

              <Card>
                <CardHeader className="pb-2">
                  <CardDescription>Resultado Inversiones</CardDescription>
                </CardHeader>
                <CardContent>
                  <p
                    className={`text-xl font-bold font-mono tabular-nums ${
                      pnl.investment_result.trim().startsWith("-")
                        ? "text-rose-500"
                        : "text-emerald-500"
                    }`}
                  >
                    {formatMoney(pnl.investment_result, pnl.currency_code)}
                  </p>
                  <p className="mt-1 text-[10px] text-muted-foreground">Dividendos + valoración</p>
                </CardContent>
              </Card>

              <Card>
                <CardHeader className="pb-2">
                  <CardDescription>Ajuste Cambiario / Inflación</CardDescription>
                </CardHeader>
                <CardContent>
                  <p
                    className={`text-xl font-bold font-mono tabular-nums ${
                      pnl.fx_inflation_adjustment.trim().startsWith("-")
                        ? "text-amber-500"
                        : "text-sky-500"
                    }`}
                  >
                    {formatMoney(pnl.fx_inflation_adjustment, pnl.currency_code)}
                  </p>
                </CardContent>
              </Card>

              <Card className="border-primary/40 bg-gradient-to-br from-primary/10 via-card to-card">
                <CardHeader className="flex flex-row items-center justify-between pb-2">
                  <CardDescription>Resultado Neto Real</CardDescription>
                  <BarChart3 className="h-4 w-4 text-primary" />
                </CardHeader>
                <CardContent>
                  <p
                    className={`text-2xl font-bold font-mono tabular-nums ${
                      pnl.net_result.trim().startsWith("-")
                        ? "text-rose-500"
                        : "text-emerald-500"
                    }`}
                  >
                    {formatMoney(pnl.net_result, pnl.currency_code)}
                  </p>
                </CardContent>
              </Card>
            </div>
          ) : null}
        </div>

        {/* FX Gap Section */}
        <div className="space-y-4">
          <div className="flex flex-wrap items-center justify-between gap-3">
            <div className="flex items-center gap-2">
              <Scale className="h-5 w-5 text-sky-500" />
              <div>
                <h2 className="text-lg font-bold tracking-tight">
                  Brecha Cambiaria — Oficial (BCV) vs. Mercado (Binance P2P)
                </h2>
                <p className="text-xs text-muted-foreground">
                  Impacto real de la brecha cambiaria sobre tus saldos en Bolívares (VES).
                </p>
              </div>
            </div>
            <Select
              value={String(days)}
              onChange={(e) => setDays(Number(e.target.value))}
              className="w-36"
            >
              <option value="7">Últimos 7 días</option>
              <option value="30">Últimos 30 días</option>
              <option value="90">Últimos 90 días</option>
            </Select>
          </div>

          {loadingFX ? (
            <Skeleton className="h-72 w-full rounded-xl" />
          ) : fxGap ? (
            <div className="grid grid-cols-1 lg:grid-cols-3 gap-6">
              <Card className="lg:col-span-2">
                <CardHeader>
                  <div className="flex flex-wrap items-center justify-between gap-2">
                    <div>
                      <CardTitle>Evolución BCV vs. Binance P2P</CardTitle>
                      <CardDescription>Últimos {fxGap.days} días (Bs. por USD/USDT)</CardDescription>
                    </div>
                    <div className="flex items-center gap-2">
                      <Badge variant="info" className="font-mono tabular-nums">
                        BCV: {fxGap.has_bcv ? formatRate(fxGap.bcv_rate) : "—"}
                      </Badge>
                      <Badge variant="warning" className="font-mono tabular-nums">
                        P2P: {fxGap.has_p2p ? formatRate(fxGap.p2p_rate) : "—"}
                      </Badge>
                      <Badge variant="destructive" className="font-mono tabular-nums">
                        Brecha: {fxGap.percentage_gap}%
                      </Badge>
                    </div>
                  </div>
                </CardHeader>
                <CardContent>
                  {fxChartData.length === 0 ? (
                    <div className="flex h-64 items-center justify-center text-sm text-muted-foreground">
                      Aún no hay suficientes registros históricos de BCV y Binance P2P.
                    </div>
                  ) : (
                    <div className="h-64 w-full">
                      <ResponsiveContainer width="100%" height="100%">
                        <LineChart data={fxChartData}>
                          <CartesianGrid strokeDasharray="3 3" stroke="hsl(var(--border))" />
                          <XAxis dataKey="date" stroke="hsl(var(--muted-foreground))" fontSize={12} />
                          <YAxis stroke="hsl(var(--muted-foreground))" fontSize={12} domain={["auto", "auto"]} />
                          <Tooltip
                            contentStyle={{
                              backgroundColor: "hsl(var(--popover))",
                              borderColor: "hsl(var(--border))",
                              color: "hsl(var(--popover-foreground))",
                              borderRadius: "0.75rem",
                              fontSize: "12px",
                            }}
                          />
                          <Legend wrapperStyle={{ fontSize: "12px" }} />
                          <Line
                            type="monotone"
                            dataKey="bcv"
                            name="BCV (Oficial)"
                            stroke="#0ea5e9"
                            strokeWidth={2}
                            dot={false}
                          />
                          <Line
                            type="monotone"
                            dataKey="p2p"
                            name="Binance P2P"
                            stroke="#f59e0b"
                            strokeWidth={2}
                            dot={false}
                          />
                        </LineChart>
                      </ResponsiveContainer>
                    </div>
                  )}
                </CardContent>
              </Card>

              <Card>
                <CardHeader>
                  <div className="flex items-center gap-2">
                    <ArrowDownUp className="h-4 w-4 text-amber-500" />
                    <CardTitle>Impacto en tus Saldos VES</CardTitle>
                  </div>
                  <CardDescription>
                    Comparación de poder adquisitivo real en USD
                  </CardDescription>
                </CardHeader>
                <CardContent className="space-y-4">
                  <div className="rounded-xl border border-border bg-background/60 p-3.5">
                    <p className="text-xs text-muted-foreground">Saldo total activo en VES</p>
                    <p className="mt-1 font-mono text-xl font-bold tabular-nums">
                      {formatMoney(fxGap.total_ves_balance, "VES")}
                    </p>
                  </div>

                  <div className="space-y-2 text-sm">
                    <div className="flex justify-between">
                      <span className="text-muted-foreground">Valorado a tasa BCV:</span>
                      <span className="font-mono font-semibold tabular-nums text-sky-500">
                        {formatMoney(fxGap.ves_valued_at_bcv, "USD")}
                      </span>
                    </div>
                    <div className="flex justify-between">
                      <span className="text-muted-foreground">Valorado a Binance P2P:</span>
                      <span className="font-mono font-semibold tabular-nums text-amber-500">
                        {formatMoney(fxGap.ves_valued_at_p2p, "USD")}
                      </span>
                    </div>
                    <div className="flex justify-between border-t border-border pt-2">
                      <span className="font-medium">Diferencia real:</span>
                      <span className="font-mono font-bold tabular-nums text-rose-500">
                        {formatMoney(fxGap.purchasing_power_diff, "USD")}
                      </span>
                    </div>
                  </div>

                  <div className="rounded-xl bg-secondary/50 p-3 text-xs text-muted-foreground">
                    Brecha absoluta:{" "}
                    <span className="font-mono font-semibold tabular-nums text-foreground">
                      {formatRate(fxGap.absolute_gap)} Bs.
                    </span>{" "}
                    ({fxGap.percentage_gap}%)
                  </div>
                </CardContent>
              </Card>
            </div>
          ) : null}
        </div>
      </div>
    </AppShell>
  );
}
