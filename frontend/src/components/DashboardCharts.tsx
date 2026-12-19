"use client";

import React from "react";
import {
  Bar,
  BarChart,
  CartesianGrid,
  Cell,
  Legend,
  Pie,
  PieChart,
  ResponsiveContainer,
  Tooltip,
  XAxis,
  YAxis,
} from "recharts";
import type { CategoryExpenseItem, MonthlyEvolutionItem } from "@/lib/types";
import { formatMoney } from "@/lib/format";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";

interface DashboardChartsProps {
  refugeCurrency: string;
  monthlyEvolution: MonthlyEvolutionItem[];
  expenseByCategory: CategoryExpenseItem[];
}

const REGULAR_COLORS = ["#0ea5e9", "#6366f1", "#10b981", "#8b5cf6", "#3b82f6", "#14b8a6"];
const ANT_COLOR = "#f59e0b";

export function DashboardCharts({
  refugeCurrency,
  monthlyEvolution,
  expenseByCategory,
}: DashboardChartsProps) {
  const barData = monthlyEvolution.map((m) => ({
    month: m.month,
    ingresos: Number(m.income),
    gastos: Number(m.expense),
  }));

  const pieData = expenseByCategory.map((c) => ({
    name: c.is_ant_expense ? `${c.category_name} (Hormiga)` : c.category_name,
    value: Number(c.total_refuge),
    isAnt: c.is_ant_expense,
  }));

  return (
    <div className="grid grid-cols-1 lg:grid-cols-2 gap-6">
      <Card>
        <CardHeader>
          <CardTitle>Evolución Ingresos vs. Gastos</CardTitle>
          <CardDescription>Últimos 6 meses consolidados en {refugeCurrency}</CardDescription>
        </CardHeader>
        <CardContent>
          <div className="h-64 w-full">
            <ResponsiveContainer width="100%" height="100%">
              <BarChart data={barData}>
                <CartesianGrid strokeDasharray="3 3" stroke="hsl(var(--border))" />
                <XAxis dataKey="month" stroke="hsl(var(--muted-foreground))" fontSize={12} />
                <YAxis stroke="hsl(var(--muted-foreground))" fontSize={12} />
                <Tooltip
                  contentStyle={{
                    backgroundColor: "hsl(var(--popover))",
                    borderColor: "hsl(var(--border))",
                    color: "hsl(var(--popover-foreground))",
                    borderRadius: "0.75rem",
                    fontSize: "12px",
                  }}
                  formatter={(value: number | string) => formatMoney(String(value), refugeCurrency)}
                />
                <Legend wrapperStyle={{ fontSize: "12px" }} />
                <Bar dataKey="ingresos" name="Ingresos" fill="#10b981" radius={[6, 6, 0, 0]} />
                <Bar dataKey="gastos" name="Gastos" fill="#f43f5e" radius={[6, 6, 0, 0]} />
              </BarChart>
            </ResponsiveContainer>
          </div>
        </CardContent>
      </Card>

      <Card>
        <CardHeader>
          <CardTitle>Gastos por Categoría</CardTitle>
          <CardDescription>
            Gastos hormiga destacados en ámbar · Consolidado en {refugeCurrency}
          </CardDescription>
        </CardHeader>
        <CardContent>
          {pieData.length === 0 ? (
            <div className="flex h-64 items-center justify-center text-sm text-muted-foreground">
              Aún no hay gastos confirmados en los últimos 6 meses.
            </div>
          ) : (
            <div className="h-64 w-full">
              <ResponsiveContainer width="100%" height="100%">
                <PieChart>
                  <Pie
                    data={pieData}
                    dataKey="value"
                    nameKey="name"
                    cx="50%"
                    cy="50%"
                    outerRadius={85}
                    innerRadius={48}
                    paddingAngle={2}
                  >
                    {pieData.map((entry, idx) => (
                      <Cell
                        key={entry.name}
                        fill={entry.isAnt ? ANT_COLOR : REGULAR_COLORS[idx % REGULAR_COLORS.length]}
                      />
                    ))}
                  </Pie>
                  <Tooltip
                    contentStyle={{
                      backgroundColor: "hsl(var(--popover))",
                      borderColor: "hsl(var(--border))",
                      color: "hsl(var(--popover-foreground))",
                      borderRadius: "0.75rem",
                      fontSize: "12px",
                    }}
                    formatter={(value: number | string) => formatMoney(String(value), refugeCurrency)}
                  />
                  <Legend wrapperStyle={{ fontSize: "12px" }} />
                </PieChart>
              </ResponsiveContainer>
            </div>
          )}
        </CardContent>
      </Card>
    </div>
  );
}
