"use client";

import React, { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Check, Plus, Trash2, X } from "lucide-react";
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
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/components/ui/table";
import { api } from "@/lib/api";
import { formatMoney, formatShortDate } from "@/lib/format";

export default function SubscriptionsPage() {
  const queryClient = useQueryClient();

  const { data: subscriptions = [], isLoading } = useQuery({
    queryKey: ["subscriptions"],
    queryFn: api.listSubscriptions,
  });
  const { data: accounts = [] } = useQuery({ queryKey: ["accounts"], queryFn: api.listAccounts });
  const { data: pendingTxs = [] } = useQuery({
    queryKey: ["transactions", "pendiente"],
    queryFn: () => api.listTransactions("?status=pendiente"),
  });

  const [createOpen, setCreateOpen] = useState(false);
  const [name, setName] = useState("");
  const [amount, setAmount] = useState("");
  const [currency, setCurrency] = useState("USD");
  const [accountId, setAccountId] = useState("");
  const [frequency, setFrequency] = useState("mensual");
  const [billingDay, setBillingDay] = useState("1");
  const [nextRunAt, setNextRunAt] = useState(() => new Date().toISOString().slice(0, 10));

  const createSub = useMutation({
    mutationFn: api.createSubscription,
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ["subscriptions"] });
      toast.success("Suscripción guardada correctamente");
      setName("");
      setAmount("");
      setCreateOpen(false);
    },
    onError: (err: Error) => toast.error(err.message),
  });

  const deleteSub = useMutation({
    mutationFn: api.deleteSubscription,
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ["subscriptions"] });
      toast.success("Suscripción eliminada");
    },
    onError: (err: Error) => toast.error(err.message),
  });

  const confirmTx = useMutation({
    mutationFn: (id: string) => api.updateTransactionStatus(id, "confirmado"),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ["transactions"] });
      void queryClient.invalidateQueries({ queryKey: ["dashboard"] });
      void queryClient.invalidateQueries({ queryKey: ["accounts"] });
      toast.success("Cobro confirmado y descontado de la cuenta");
    },
    onError: (err: Error) => toast.error(err.message),
  });

  const discardTx = useMutation({
    mutationFn: api.deleteTransaction,
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ["transactions"] });
      void queryClient.invalidateQueries({ queryKey: ["dashboard"] });
      toast.info("Cobro pendiente omitido");
    },
    onError: (err: Error) => toast.error(err.message),
  });

  return (
    <AppShell>
      <div className="space-y-6">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div>
            <h1 className="text-2xl font-bold tracking-tight">Suscripciones</h1>
            <p className="text-sm text-muted-foreground">
              Cobros recurrentes con confirmación manual en web o Telegram.
            </p>
          </div>
          <Button size="sm" onClick={() => setCreateOpen(true)}>
            <Plus className="h-4 w-4" />
            Nueva suscripción
          </Button>
        </div>

        {pendingTxs.length > 0 && (
          <Card className="border-amber-500/40 bg-amber-500/5">
            <CardHeader>
              <CardTitle className="text-sm text-amber-500">
                Cobros pendientes por confirmar ({pendingTxs.length})
              </CardTitle>
              <CardDescription>
                Confirma para aplicar al saldo real u omite si el cargo fue rechazado.
              </CardDescription>
            </CardHeader>
            <CardContent className="space-y-2">
              {pendingTxs.map((tx) => (
                <div
                  key={tx.id}
                  className="flex flex-wrap items-center justify-between gap-3 rounded-xl border border-border bg-card px-4 py-3"
                >
                  <div>
                    <p className="text-sm font-medium">{tx.notes || "Suscripción"}</p>
                    <p className="text-xs text-muted-foreground">
                      {formatShortDate(tx.transaction_date)} ·{" "}
                      <span className="font-mono tabular-nums text-amber-500">
                        {formatMoney(tx.amount, tx.currency_code)}
                      </span>
                    </p>
                  </div>
                  <div className="flex gap-2">
                    <Button
                      size="sm"
                      variant="success"
                      onClick={() => confirmTx.mutate(tx.id)}
                      disabled={confirmTx.isPending}
                    >
                      <Check className="h-3.5 w-3.5" />
                      Confirmar
                    </Button>
                    <Button
                      size="sm"
                      variant="outline"
                      onClick={() => discardTx.mutate(tx.id)}
                      disabled={discardTx.isPending}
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

        <Card>
          <CardHeader>
            <CardTitle>Suscripciones configuradas ({subscriptions.length})</CardTitle>
            <CardDescription>
              El worker diario genera movimientos pendientes cuando llega la fecha de cobro.
            </CardDescription>
          </CardHeader>
          <CardContent>
            {isLoading ? (
              <div className="space-y-2">
                <Skeleton className="h-10 w-full" />
                <Skeleton className="h-10 w-full" />
              </div>
            ) : subscriptions.length === 0 ? (
              <p className="py-10 text-center text-sm text-muted-foreground">
                No tienes suscripciones registradas.
              </p>
            ) : (
              <Table>
                <TableHeader>
                  <TableRow>
                    <TableHead>Servicio</TableHead>
                    <TableHead>Frecuencia</TableHead>
                    <TableHead>Próximo cobro</TableHead>
                    <TableHead>Estado</TableHead>
                    <TableHead className="text-right">Monto esperado</TableHead>
                    <TableHead className="w-12" />
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {subscriptions.map((sub) => (
                    <TableRow key={sub.id}>
                      <TableCell className="font-medium">{sub.name}</TableCell>
                      <TableCell className="capitalize text-xs text-muted-foreground">
                        {sub.frequency} · Día {sub.billing_day}
                      </TableCell>
                      <TableCell className="font-mono text-xs tabular-nums">
                        {formatShortDate(sub.next_run_at)}
                      </TableCell>
                      <TableCell>
                        <Badge
                          variant={
                            sub.status === "activa"
                              ? "success"
                              : sub.status === "pausada"
                              ? "warning"
                              : "secondary"
                          }
                        >
                          {sub.status}
                        </Badge>
                      </TableCell>
                      <TableCell className="text-right font-mono font-semibold tabular-nums">
                        {formatMoney(sub.expected_amount, sub.currency_code)}
                      </TableCell>
                      <TableCell className="text-right">
                        <Button
                          size="icon"
                          variant="ghost"
                          onClick={() => deleteSub.mutate(sub.id)}
                          className="text-muted-foreground hover:text-rose-500"
                          title="Eliminar suscripción"
                        >
                          <Trash2 className="h-4 w-4" />
                        </Button>
                      </TableCell>
                    </TableRow>
                  ))}
                </TableBody>
              </Table>
            )}
          </CardContent>
        </Card>

        {/* Create Subscription Dialog */}
        <Dialog open={createOpen} onOpenChange={setCreateOpen}>
          <DialogContent>
            <DialogHeader>
              <DialogTitle>Nueva Suscripción</DialogTitle>
              <DialogDescription>
                Configura el recordatorio recurrente con confirmación manual.
              </DialogDescription>
            </DialogHeader>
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
              className="space-y-3.5"
            >
              <div className="space-y-1.5">
                <Label>Nombre del servicio</Label>
                <Input
                  placeholder="Ej. Netflix, Spotify, Hosting"
                  value={name}
                  onChange={(e) => setName(e.target.value)}
                  required
                />
              </div>
              <div className="grid grid-cols-2 gap-3">
                <div className="space-y-1.5">
                  <Label>Monto esperado</Label>
                  <Input
                    type="text"
                    inputMode="decimal"
                    placeholder="15.99"
                    value={amount}
                    onChange={(e) => setAmount(e.target.value)}
                    className="font-mono tabular-nums"
                    required
                  />
                </div>
                <div className="space-y-1.5">
                  <Label>Moneda</Label>
                  <Select value={currency} onChange={(e) => setCurrency(e.target.value)}>
                    <option value="USD">USD</option>
                    <option value="VES">VES</option>
                    <option value="EUR">EUR</option>
                    <option value="USDT">USDT</option>
                  </Select>
                </div>
              </div>
              <div className="space-y-1.5">
                <Label>Cuenta de cargo</Label>
                <Select
                  value={accountId}
                  onChange={(e) => setAccountId(e.target.value)}
                  required
                >
                  <option value="">Seleccionar cuenta...</option>
                  {accounts
                    .filter((a) => a.is_active)
                    .map((acc) => (
                      <option key={acc.id} value={acc.id}>
                        {acc.name} ({acc.currency_code})
                      </option>
                    ))}
                </Select>
              </div>
              <div className="grid grid-cols-2 gap-3">
                <div className="space-y-1.5">
                  <Label>Frecuencia</Label>
                  <Select value={frequency} onChange={(e) => setFrequency(e.target.value)}>
                    <option value="mensual">Mensual</option>
                    <option value="semanal">Semanal</option>
                    <option value="quincenal">Quincenal</option>
                    <option value="trimestral">Trimestral</option>
                    <option value="anual">Anual</option>
                  </Select>
                </div>
                <div className="space-y-1.5">
                  <Label>Día de cobro</Label>
                  <Input
                    type="number"
                    min={1}
                    max={31}
                    value={billingDay}
                    onChange={(e) => setBillingDay(e.target.value)}
                    className="font-mono tabular-nums"
                    required
                  />
                </div>
              </div>
              <div className="space-y-1.5">
                <Label>Próxima ejecución</Label>
                <Input
                  type="date"
                  value={nextRunAt}
                  onChange={(e) => setNextRunAt(e.target.value)}
                  required
                />
              </div>
              <Button type="submit" disabled={createSub.isPending} className="w-full">
                {createSub.isPending ? "Guardando..." : "Guardar suscripción"}
              </Button>
            </form>
          </DialogContent>
        </Dialog>
      </div>
    </AppShell>
  );
}
