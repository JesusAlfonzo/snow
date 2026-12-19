"use client";

import React, { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Plus, Trash2 } from "lucide-react";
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
import { formatMoney, formatShortDate } from "@/lib/format";
import type { Debt } from "@/lib/types";

function visualProgressPercent(paid: string, original: string): number {
  const o = Number(original);
  const p = Number(paid);
  if (!Number.isFinite(o) || o <= 0 || !Number.isFinite(p) || p <= 0) return 0;
  return Math.min(100, Math.round((p / o) * 100));
}

export default function DebtsPage() {
  const queryClient = useQueryClient();
  const { data: debts = [], isLoading } = useQuery({ queryKey: ["debts"], queryFn: api.listDebts });
  const { data: accounts = [] } = useQuery({ queryKey: ["accounts"], queryFn: api.listAccounts });

  const [createOpen, setCreateOpen] = useState(false);
  const [direction, setDirection] = useState<"por_pagar" | "por_cobrar">("por_pagar");
  const [counterparty, setCounterparty] = useState("");
  const [amount, setAmount] = useState("");
  const [currency, setCurrency] = useState("USD");
  const [dueAt, setDueAt] = useState("");
  const [notes, setNotes] = useState("");

  const [payingDebt, setPayingDebt] = useState<Debt | null>(null);
  const [payAccountId, setPayAccountId] = useState("");
  const [payAmount, setPayAmount] = useState("");
  const [payRate, setPayRate] = useState("");

  const createDebt = useMutation({
    mutationFn: api.createDebt,
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ["debts"] });
      toast.success("Deuda registrada correctamente");
      setCounterparty("");
      setAmount("");
      setDueAt("");
      setNotes("");
      setCreateOpen(false);
    },
    onError: (err: Error) => toast.error(err.message),
  });

  const deleteDebt = useMutation({
    mutationFn: api.deleteDebt,
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ["debts"] });
      toast.success("Deuda eliminada");
    },
    onError: (err: Error) => toast.error(err.message),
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
      void queryClient.invalidateQueries({ queryKey: ["transactions"] });
      toast.success("Abono registrado correctamente");
      setPayingDebt(null);
      setPayAccountId("");
      setPayAmount("");
      setPayRate("");
    },
    onError: (err: Error) => toast.error(err.message),
  });

  const selectedPayAccount = accounts.find((a) => a.id === payAccountId);
  const isCrossCurrency =
    Boolean(payingDebt) &&
    Boolean(selectedPayAccount) &&
    selectedPayAccount?.currency_code !== payingDebt?.currency_code;

  return (
    <AppShell>
      <div className="space-y-6">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div>
            <h1 className="text-2xl font-bold tracking-tight">Deudas Multimoneda</h1>
            <p className="text-sm text-muted-foreground">
              Controla cuentas por pagar y cobrar con abonos parciales en misma o distinta divisa.
            </p>
          </div>
          <Button size="sm" onClick={() => setCreateOpen(true)}>
            <Plus className="h-4 w-4" />
            Nueva deuda
          </Button>
        </div>

        {isLoading ? (
          <div className="grid grid-cols-1 md:grid-cols-2 gap-4">
            <Skeleton className="h-36 w-full rounded-xl" />
            <Skeleton className="h-36 w-full rounded-xl" />
          </div>
        ) : debts.length === 0 ? (
          <Card className="border-dashed">
            <CardContent className="py-12 text-center text-sm text-muted-foreground">
              No tienes deudas registradas.
            </CardContent>
          </Card>
        ) : (
          <div className="grid grid-cols-1 md:grid-cols-2 gap-4">
            {debts.map((debt) => {
              const progress = visualProgressPercent(debt.paid_amount, debt.original_amount);
              return (
                <Card key={debt.id}>
                  <CardHeader className="pb-3">
                    <div className="flex items-start justify-between gap-2">
                      <div>
                        <CardTitle className="text-base">{debt.counterparty}</CardTitle>
                        <CardDescription className="mt-1">
                          Vence: {formatShortDate(debt.due_at)}
                          {debt.notes ? ` · ${debt.notes}` : ""}
                        </CardDescription>
                      </div>
                      <div className="flex items-center gap-1.5">
                        <Badge variant={debt.direction === "por_pagar" ? "destructive" : "success"}>
                          {debt.direction === "por_pagar" ? "Por pagar" : "Por cobrar"}
                        </Badge>
                        <Badge variant={debt.status === "pagada" ? "secondary" : "warning"}>
                          {debt.status}
                        </Badge>
                      </div>
                    </div>
                  </CardHeader>

                  <CardContent className="space-y-3">
                    <div className="flex items-baseline justify-between">
                      <div>
                        <p className="text-[11px] text-muted-foreground">Restante</p>
                        <p
                          className={`text-xl font-bold font-mono tabular-nums ${
                            debt.status === "pagada"
                              ? "text-muted-foreground"
                              : debt.direction === "por_pagar"
                              ? "text-rose-500"
                              : "text-emerald-500"
                          }`}
                        >
                          {formatMoney(debt.remaining_amount, debt.currency_code)}
                        </p>
                      </div>
                      <div className="text-right">
                        <p className="text-[11px] text-muted-foreground">Abonado / Total</p>
                        <p className="text-xs font-mono tabular-nums">
                          {formatMoney(debt.paid_amount, debt.currency_code)} /{" "}
                          {formatMoney(debt.original_amount, debt.currency_code)}
                        </p>
                      </div>
                    </div>

                    {/* Visual progress bar */}
                    <div className="space-y-1">
                      <div className="h-2 w-full overflow-hidden rounded-full bg-secondary">
                        <div
                          className={`h-full rounded-full transition-all ${
                            debt.status === "pagada" ? "bg-emerald-500" : "bg-primary"
                          }`}
                          style={{ width: `${progress}%` }}
                        />
                      </div>
                      <p className="text-right text-[10px] font-mono tabular-nums text-muted-foreground">
                        {progress}% completado
                      </p>
                    </div>

                    <div className="flex items-center justify-end gap-2 pt-1">
                      {debt.status === "abierta" && (
                        <Button
                          size="sm"
                          variant="success"
                          onClick={() => setPayingDebt(debt)}
                        >
                          Registrar abono
                        </Button>
                      )}
                      <Button
                        size="icon"
                        variant="ghost"
                        onClick={() => deleteDebt.mutate(debt.id)}
                        className="text-muted-foreground hover:text-rose-500"
                        title="Eliminar deuda"
                      >
                        <Trash2 className="h-4 w-4" />
                      </Button>
                    </div>
                  </CardContent>
                </Card>
              );
            })}
          </div>
        )}

        {/* Create Debt Dialog */}
        <Dialog open={createOpen} onOpenChange={setCreateOpen}>
          <DialogContent>
            <DialogHeader>
              <DialogTitle>Nueva Deuda</DialogTitle>
              <DialogDescription>
                Registra una deuda por pagar o por cobrar en cualquier moneda.
              </DialogDescription>
            </DialogHeader>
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
              className="space-y-3.5"
            >
              <div className="space-y-1.5">
                <Label>Dirección</Label>
                <Select
                  value={direction}
                  onChange={(e) => setDirection(e.target.value as "por_pagar" | "por_cobrar")}
                >
                  <option value="por_pagar">Por pagar (yo debo)</option>
                  <option value="por_cobrar">Por cobrar (me deben)</option>
                </Select>
              </div>
              <div className="space-y-1.5">
                <Label>Contraparte</Label>
                <Input
                  placeholder="Ej. Juan Pérez"
                  value={counterparty}
                  onChange={(e) => setCounterparty(e.target.value)}
                  required
                />
              </div>
              <div className="grid grid-cols-2 gap-3">
                <div className="space-y-1.5">
                  <Label>Monto original</Label>
                  <Input
                    type="text"
                    inputMode="decimal"
                    placeholder="100.00"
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
                <Label>Fecha límite (opcional)</Label>
                <Input type="date" value={dueAt} onChange={(e) => setDueAt(e.target.value)} />
              </div>
              <div className="space-y-1.5">
                <Label>Notas</Label>
                <Input
                  placeholder="Concepto o detalle"
                  value={notes}
                  onChange={(e) => setNotes(e.target.value)}
                />
              </div>
              <Button type="submit" disabled={createDebt.isPending} className="w-full">
                {createDebt.isPending ? "Guardando..." : "Registrar deuda"}
              </Button>
            </form>
          </DialogContent>
        </Dialog>

        {/* Cross-Currency Debt Payment Dialog */}
        <Dialog
          open={Boolean(payingDebt)}
          onOpenChange={(open) => {
            if (!open) setPayingDebt(null);
          }}
        >
          <DialogContent>
            {payingDebt && (
              <>
                <DialogHeader>
                  <DialogTitle>Abonar — {payingDebt.counterparty}</DialogTitle>
                  <DialogDescription>
                    Saldo pendiente:{" "}
                    <span className="font-mono font-semibold tabular-nums text-foreground">
                      {formatMoney(payingDebt.remaining_amount, payingDebt.currency_code)}
                    </span>
                  </DialogDescription>
                </DialogHeader>

                <form
                  onSubmit={(e) => {
                    e.preventDefault();
                    registerPayment.mutate({
                      debtID: payingDebt.id,
                      body: {
                        account_id: payAccountId,
                        payment_amount: payAmount.trim().replace(",", "."),
                        exchange_rate_applied: payRate.trim()
                          ? payRate.trim().replace(",", ".")
                          : null,
                      },
                    });
                  }}
                  className="space-y-3.5"
                >
                  <div className="space-y-1.5">
                    <Label>Cuenta / moneda de pago</Label>
                    <Select
                      value={payAccountId}
                      onChange={(e) => setPayAccountId(e.target.value)}
                      required
                    >
                      <option value="">Seleccionar cuenta (misma o distinta moneda)...</option>
                      {accounts
                        .filter((a) => a.is_active)
                        .map((acc) => (
                          <option key={acc.id} value={acc.id}>
                            {acc.name} ({acc.currency_code})
                          </option>
                        ))}
                    </Select>
                  </div>

                  <div className="space-y-1.5">
                    <Label>
                      Monto a pagar{" "}
                      {selectedPayAccount ? `(${selectedPayAccount.currency_code})` : ""}
                    </Label>
                    <Input
                      type="text"
                      inputMode="decimal"
                      placeholder="Ej. 50.00"
                      value={payAmount}
                      onChange={(e) => setPayAmount(e.target.value)}
                      className="font-mono tabular-nums"
                      required
                    />
                  </div>

                  <div className="space-y-1.5">
                    <Label>Tasa manual opcional (exchange_rate_applied)</Label>
                    <Input
                      type="text"
                      inputMode="decimal"
                      placeholder={
                        isCrossCurrency && selectedPayAccount
                          ? `Opcional: tasa ${selectedPayAccount.currency_code}/${payingDebt.currency_code} (vacío = automática)`
                          : "Opcional: dejar vacío para usar la tasa del día"
                      }
                      value={payRate}
                      onChange={(e) => setPayRate(e.target.value)}
                      className="font-mono tabular-nums"
                    />
                    {isCrossCurrency && selectedPayAccount && (
                      <p className="text-[11px] text-sky-500">
                        Pago en moneda cruzada ({selectedPayAccount.currency_code} →{" "}
                        {payingDebt.currency_code}): si lo dejas vacío se usará automáticamente la
                        última tasa registrada o su par inverso.
                      </p>
                    )}
                  </div>

                  <div className="flex justify-end gap-2 pt-2">
                    <Button type="button" variant="outline" onClick={() => setPayingDebt(null)}>
                      Cancelar
                    </Button>
                    <Button type="submit" variant="success" disabled={registerPayment.isPending}>
                      {registerPayment.isPending ? "Procesando..." : "Confirmar abono"}
                    </Button>
                  </div>
                </form>
              </>
            )}
          </DialogContent>
        </Dialog>
      </div>
    </AppShell>
  );
}
