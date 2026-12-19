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

interface DashboardChartsProps {
  refugeCurrency: string;
  monthlyEvolution: MonthlyEvolutionItem[];
  expenseByCategory: CategoryExpenseItem[];
}

const REGULAR_COLORS = ["#38bdf8", "#818cf8", "#34d399", "#a78bfa", "#60a5fa", "#2dd4bf"];
const ANT_COLOR = "#f43f5e";

export function DashboardCharts({
  refugeCurrency,
  monthlyEvolution,
  expenseByCategory,
}: DashboardChartsProps) {
  // Recharts requires numeric plot coordinates strictly for visual rendering;
  // all financial sums and conversions were computed in Go with shopspring/decimal.
  const barData = monthlyEvolution.map((m) => ({
    month: m.month,
    ingresos: Number(m.income),
    gastos: Number(m.expense),
    incomeRaw: m.income,
    expenseRaw: m.expense,
  }));

  const pieData = expenseByCategory.map((c) => ({
    name: c.is_ant_expense ? `${c.category_name} (Hormiga)` : c.category_name,
    value: Number(c.total_refuge),
    raw: c.total_refuge,
    isAnt: c.is_ant_expense,
  }));

  return (
    <div className="grid grid-cols-1 lg:grid-cols-2 gap-6">
      <div className="rounded-2xl border border-slate-800 bg-slate-900/70 p-5">
        <h3 className="text-sm font-semibold text-white mb-1">Ingresos vs. Gastos (últimos 6 meses)</h3>
        <p className="text-xs text-slate-400 mb-4">Valores consolidados en {refugeCurrency}</p>
        <div className="h-64 w-full">
          <ResponsiveContainer width="100%" height="100%">
            <BarChart data={barData}>
              <CartesianGrid strokeDasharray="3 3" stroke="#1e293b" />
              <XAxis dataKey="month" stroke="#94a3b8" fontSize={12} />
              <YAxis stroke="#94a3b8" fontSize={12} />
              <Tooltip
                contentStyle={{
                  backgroundColor: "#0f172a",
                  borderColor: "#334155",
                  borderRadius: "0.75rem",
                }}
                formatter={(value: number | string) => formatMoney(String(value), refugeCurrency)}
              />
              <Legend />
              <Bar dataKey="ingresos" name="Ingresos" fill="#10b981" radius={[6, 6, 0, 0]} />
              <Bar dataKey="gastos" name="Gastos" fill="#f43f5e" radius={[6, 6, 0, 0]} />
            </BarChart>
          </ResponsiveContainer>
        </div>
      </div>

      <div className="rounded-2xl border border-slate-800 bg-slate-900/70 p-5">
        <h3 className="text-sm font-semibold text-white mb-1">Gastos por categoría (Hormiga en rojo)</h3>
        <p className="text-xs text-slate-400 mb-4">Desglose confirmado en {refugeCurrency}</p>
        {pieData.length === 0 ? (
          <div className="flex h-64 items-center justify-center text-sm text-slate-500">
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
                  innerRadius={45}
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
                    backgroundColor: "#0f172a",
                    borderColor: "#334155",
                    borderRadius: "0.75rem",
                  }}
                  formatter={(value: number | string) => formatMoney(String(value), refugeCurrency)}
                />
                <Legend />
              </PieChart>
            </ResponsiveContainer>
          </div>
        )}
      </div>
    </div>
  );
}
