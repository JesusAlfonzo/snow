"use client";

import React, { useMemo, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Check, Trash2 } from "lucide-react";
import { toast } from "sonner";
import { AppShell } from "@/components/AppShell";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Label } from "@/components/ui/label";
import { Select } from "@/components/ui/select";
import { Skeleton } from "@/components/ui/skeleton";
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/components/ui/table";
import { api } from "@/lib/api";
import { formatMoney, formatRate, formatShortDate } from "@/lib/format";

export default function TransactionsPage() {
  const queryClient = useQueryClient();

  const [accountId, setAccountId] = useState("");
  const [type, setType] = useState("");
  const [categoryId, setCategoryId] = useState("");
  const [status, setStatus] = useState("");

  const queryString = useMemo(() => {
    const params = new URLSearchParams();
    if (accountId) params.set("account_id", accountId);
    if (type) params.set("type", type);
    if (categoryId) params.set("category_id", categoryId);
    if (status) params.set("status", status);
    params.set("limit", "100");
    return `?${params.toString()}`;
  }, [accountId, type, categoryId, status]);

  const { data: accounts = [] } = useQuery({ queryKey: ["accounts"], queryFn: api.listAccounts });
  const { data: categories = [] } = useQuery({ queryKey: ["categories"], queryFn: api.listCategories });
  const { data: transactions = [], isLoading } = useQuery({
    queryKey: ["transactions", queryString],
    queryFn: () => api.listTransactions(queryString),
  });

  const accountMap = useMemo(() => new Map(accounts.map((a) => [a.id, a])), [accounts]);
  const categoryMap = useMemo(() => new Map(categories.map((c) => [c.id, c])), [categories]);

  const confirmMutation = useMutation({
    mutationFn: (id: string) => api.updateTransactionStatus(id, "confirmado"),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ["transactions"] });
      void queryClient.invalidateQueries({ queryKey: ["dashboard"] });
      void queryClient.invalidateQueries({ queryKey: ["accounts"] });
      toast.success("Transacción confirmada");
    },
    onError: (err: Error) => toast.error(err.message),
  });

  const deleteMutation = useMutation({
    mutationFn: api.deleteTransaction,
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ["transactions"] });
      void queryClient.invalidateQueries({ queryKey: ["dashboard"] });
      void queryClient.invalidateQueries({ queryKey: ["accounts"] });
      toast.success("Transacción eliminada");
    },
    onError: (err: Error) => toast.error(err.message),
  });

  return (
    <AppShell>
      <div className="space-y-6">
        <div>
          <h1 className="text-2xl font-bold tracking-tight">Transacciones</h1>
          <p className="text-sm text-muted-foreground">
            Historial inmutable con foto de tasa aplicada y equivalente en moneda refugio.
          </p>
        </div>

        {/* Filters */}
        <Card>
          <CardContent className="p-4">
            <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-3">
              <div className="space-y-1">
                <Label>Cuenta</Label>
                <Select value={accountId} onChange={(e) => setAccountId(e.target.value)}>
                  <option value="">Todas las cuentas</option>
                  {accounts.map((acc) => (
                    <option key={acc.id} value={acc.id}>
                      {acc.name} ({acc.currency_code})
                    </option>
                  ))}
                </Select>
              </div>
              <div className="space-y-1">
                <Label>Tipo</Label>
                <Select value={type} onChange={(e) => setType(e.target.value)}>
                  <option value="">Todos los tipos</option>
                  <option value="ingreso">Ingreso</option>
                  <option value="gasto">Gasto</option>
                  <option value="transferencia">Transferencia</option>
                  <option value="ajuste_cambiario">Ajuste cambiario</option>
                </Select>
              </div>
              <div className="space-y-1">
                <Label>Categoría</Label>
                <Select value={categoryId} onChange={(e) => setCategoryId(e.target.value)}>
                  <option value="">Todas las categorías</option>
                  {categories.map((cat) => (
                    <option key={cat.id} value={cat.id}>
                      {cat.name}
                    </option>
                  ))}
                </Select>
              </div>
              <div className="space-y-1">
                <Label>Estado</Label>
                <Select value={status} onChange={(e) => setStatus(e.target.value)}>
                  <option value="">Todos los estados</option>
                  <option value="confirmado">Confirmado</option>
                  <option value="pendiente">Pendiente</option>
                </Select>
              </div>
            </div>
          </CardContent>
        </Card>

        {/* Transactions Table */}
        <Card>
          <CardHeader>
            <CardTitle>Movimientos ({transactions.length})</CardTitle>
            <CardDescription>
              Usa el botón (+) para registrar un nuevo movimiento rápidamente.
            </CardDescription>
          </CardHeader>
          <CardContent>
            {isLoading ? (
              <div className="space-y-2">
                <Skeleton className="h-10 w-full" />
                <Skeleton className="h-10 w-full" />
                <Skeleton className="h-10 w-full" />
              </div>
            ) : transactions.length === 0 ? (
              <p className="py-10 text-center text-sm text-muted-foreground">
                No se encontraron transacciones con los filtros seleccionados.
              </p>
            ) : (
              <Table>
                <TableHeader>
                  <TableRow>
                    <TableHead>Fecha</TableHead>
                    <TableHead>Descripción</TableHead>
                    <TableHead>Cuenta</TableHead>
                    <TableHead>Estado / Origen</TableHead>
                    <TableHead className="text-right">Monto</TableHead>
                    <TableHead className="text-right">Refugio / Tasa</TableHead>
                    <TableHead className="w-20" />
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {transactions.map((tx) => {
                    const acc = accountMap.get(tx.account_id);
                    const cat = tx.category_id ? categoryMap.get(tx.category_id) : undefined;
                    const amountClass =
                      tx.type === "ingreso"
                        ? "text-emerald-500"
                        : tx.type === "gasto"
                        ? "text-rose-500"
                        : "text-sky-500";

                    return (
                      <TableRow key={tx.id}>
                        <TableCell className="whitespace-nowrap text-xs text-muted-foreground tabular-nums">
                          {formatShortDate(tx.transaction_date)}
                        </TableCell>
                        <TableCell>
                          <p className="font-medium text-sm">{tx.notes || tx.type}</p>
                          <p className="text-xs text-muted-foreground">
                            {cat ? cat.name : tx.type}
                          </p>
                        </TableCell>
                        <TableCell className="text-xs">
                          {acc ? `${acc.name} (${acc.currency_code})` : tx.currency_code}
                        </TableCell>
                        <TableCell>
                          <div className="flex flex-wrap items-center gap-1">
                            <Badge variant={tx.status === "confirmado" ? "success" : "warning"}>
                              {tx.status}
                            </Badge>
                            <Badge variant="outline">{tx.origin}</Badge>
                          </div>
                        </TableCell>
                        <TableCell
                          className={`text-right font-mono font-semibold tabular-nums whitespace-nowrap ${amountClass}`}
                        >
                          {tx.type === "gasto" ? "-" : tx.type === "ingreso" ? "+" : ""}
                          {formatMoney(tx.amount, tx.currency_code)}
                        </TableCell>
                        <TableCell className="text-right whitespace-nowrap">
                          <p className="font-mono text-xs tabular-nums">
                            {formatMoney(tx.refuge_amount, tx.refuge_currency_code)}
                          </p>
                          <p className="font-mono text-[10px] text-muted-foreground tabular-nums">
                            Tasa: {formatRate(tx.exchange_rate_applied)}
                          </p>
                        </TableCell>
                        <TableCell className="text-right whitespace-nowrap">
                          <div className="inline-flex items-center gap-1">
                            {tx.status === "pendiente" && (
                              <Button
                                size="icon"
                                variant="ghost"
                                onClick={() => confirmMutation.mutate(tx.id)}
                                className="text-emerald-500 hover:text-emerald-500"
                                title="Confirmar"
                              >
                                <Check className="h-4 w-4" />
                              </Button>
                            )}
                            <Button
                              size="icon"
                              variant="ghost"
                              onClick={() => deleteMutation.mutate(tx.id)}
                              className="text-muted-foreground hover:text-rose-500"
                              title="Eliminar"
                            >
                              <Trash2 className="h-4 w-4" />
                            </Button>
                          </div>
                        </TableCell>
                      </TableRow>
                    );
                  })}
                </TableBody>
              </Table>
            )}
          </CardContent>
        </Card>
      </div>
    </AppShell>
  );
}
