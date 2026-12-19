"use client";

import React, { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Calendar, CreditCard, Layers, Plus, Trash2 } from "lucide-react";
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
import { Switch } from "@/components/ui/switch";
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
import type { CardSummary } from "@/lib/types";

export default function CardsPage() {
  const queryClient = useQueryClient();

  const { data: cards = [], isLoading: loadingCards } = useQuery({
    queryKey: ["cards"],
    queryFn: api.listCards,
  });
  const { data: installments = [], isLoading: loadingInst } = useQuery({
    queryKey: ["installments"],
    queryFn: api.listInstallments,
  });
  const { data: accounts = [] } = useQuery({ queryKey: ["accounts"], queryFn: api.listAccounts });

  // Create card modal
  const [createOpen, setCreateOpen] = useState(false);
  const [accountId, setAccountId] = useState("");
  const [name, setName] = useState("");
  const [brand, setBrand] = useState("Visa");
  const [last4, setLast4] = useState("");
  const [cardType, setCardType] = useState<"credito" | "debito" | "prepago_virtual">("credito");
  const [creditLimit, setCreditLimit] = useState("1000");
  const [cutoffDay, setCutoffDay] = useState("15");
  const [paymentDueDay, setPaymentDueDay] = useState("28");

  // Pay card modal
  const [payingCard, setPayingCard] = useState<CardSummary | null>(null);
  const [payFromAccountId, setPayFromAccountId] = useState("");
  const [payAmount, setPayAmount] = useState("");
  const [payRate, setPayRate] = useState("");

  // Installment modal
  const [instOpen, setInstOpen] = useState(false);
  const [instCardId, setInstCardId] = useState("");
  const [instDesc, setInstDesc] = useState("");
  const [instTotal, setInstTotal] = useState("");
  const [instCount, setInstCount] = useState("3");
  const [instDueDate, setInstDueDate] = useState(() => new Date().toISOString().slice(0, 10));
  const [instCreateTx, setInstCreateTx] = useState(true);

  const createCard = useMutation({
    mutationFn: api.createCard,
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ["cards"] });
      toast.success("Tarjeta creada correctamente");
      setName("");
      setLast4("");
      setCreateOpen(false);
    },
    onError: (err: Error) => toast.error(err.message),
  });

  const deleteCard = useMutation({
    mutationFn: api.deleteCard,
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ["cards"] });
      toast.success("Tarjeta eliminada");
    },
    onError: (err: Error) => toast.error(err.message),
  });

  const payCard = useMutation({
    mutationFn: ({
      cardID,
      body,
    }: {
      cardID: string;
      body: { from_account_id: string; amount: string; exchange_rate_applied?: string | null };
    }) => api.payCard(cardID, body),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ["cards"] });
      void queryClient.invalidateQueries({ queryKey: ["accounts"] });
      void queryClient.invalidateQueries({ queryKey: ["dashboard"] });
      void queryClient.invalidateQueries({ queryKey: ["transactions"] });
      toast.success("Pago de tarjeta registrado correctamente");
      setPayingCard(null);
      setPayFromAccountId("");
      setPayAmount("");
      setPayRate("");
    },
    onError: (err: Error) => toast.error(err.message),
  });

  const createInstallment = useMutation({
    mutationFn: api.createInstallment,
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ["installments"] });
      void queryClient.invalidateQueries({ queryKey: ["cards"] });
      void queryClient.invalidateQueries({ queryKey: ["accounts"] });
      void queryClient.invalidateQueries({ queryKey: ["dashboard"] });
      toast.success("Compra en cuotas registrada");
      setInstDesc("");
      setInstTotal("");
      setInstOpen(false);
    },
    onError: (err: Error) => toast.error(err.message),
  });

  const deleteInstallment = useMutation({
    mutationFn: api.deleteInstallment,
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ["installments"] });
      toast.success("Registro de cuotas eliminado");
    },
    onError: (err: Error) => toast.error(err.message),
  });

  const selectedFromAcc = accounts.find((a) => a.id === payFromAccountId);
  const isCrossPay =
    Boolean(payingCard) &&
    Boolean(selectedFromAcc) &&
    selectedFromAcc?.currency_code !== payingCard?.currency_code;

  const cardMap = new Map(cards.map((c) => [c.id, c]));

  return (
    <AppShell>
      <div className="space-y-6">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div>
            <h1 className="text-2xl font-bold tracking-tight">Tarjetas y Cuotas</h1>
            <p className="text-sm text-muted-foreground">
              Control de límite de crédito, fechas de corte/pago, abonos multimoneda y compras en cuotas.
            </p>
          </div>
          <div className="flex gap-2">
            <Button variant="outline" size="sm" onClick={() => setInstOpen(true)} disabled={cards.length === 0}>
              <Layers className="h-4 w-4" />
              Nueva cuota
            </Button>
            <Button size="sm" onClick={() => setCreateOpen(true)}>
              <Plus className="h-4 w-4" />
              Nueva tarjeta
            </Button>
          </div>
        </div>

        {/* Visual Fintech Cards Grid */}
        {loadingCards ? (
          <div className="grid grid-cols-1 md:grid-cols-2 lg:grid-cols-3 gap-4">
            <Skeleton className="h-52 w-full rounded-2xl" />
            <Skeleton className="h-52 w-full rounded-2xl" />
          </div>
        ) : cards.length === 0 ? (
          <Card className="border-dashed">
            <CardContent className="py-12 text-center text-sm text-muted-foreground">
              Aún no tienes tarjetas registradas. Vincula una cuenta existente para crear tu primera tarjeta.
            </CardContent>
          </Card>
        ) : (
          <div className="grid grid-cols-1 md:grid-cols-2 lg:grid-cols-3 gap-5">
            {cards.map((card) => {
              const pctNum = Math.min(100, Math.max(0, Number(card.usage_pct) || 0));
              const barColor =
                pctNum >= 90 ? "bg-rose-500" : pctNum >= 70 ? "bg-amber-500" : "bg-sky-500";
              return (
                <Card
                  key={card.id}
                  className="overflow-hidden border-border bg-gradient-to-br from-slate-900 via-card to-card"
                >
                  <CardHeader className="pb-3">
                    <div className="flex items-start justify-between">
                      <div>
                        <p className="text-[11px] uppercase tracking-wider text-muted-foreground">
                          {card.brand} · {card.card_type.replace("_", " ")}
                        </p>
                        <CardTitle className="mt-1 text-base">{card.name}</CardTitle>
                      </div>
                      <Badge variant="info">{card.currency_code}</Badge>
                    </div>
                    <p className="pt-2 font-mono text-lg tracking-[0.2em] text-muted-foreground tabular-nums">
                      •••• •••• •••• {card.last4}
                    </p>
                  </CardHeader>

                  <CardContent className="space-y-4">
                    {card.card_type === "credito" ? (
                      <>
                        <div className="grid grid-cols-2 gap-3 text-xs">
                          <div>
                            <p className="text-muted-foreground">Utilizado</p>
                            <p className="font-mono text-base font-bold tabular-nums text-rose-500">
                              {formatMoney(card.used_amount, card.currency_code)}
                            </p>
                          </div>
                          <div className="text-right">
                            <p className="text-muted-foreground">Disponible</p>
                            <p className="font-mono text-base font-bold tabular-nums text-emerald-500">
                              {formatMoney(card.available_credit, card.currency_code)}
                            </p>
                          </div>
                        </div>

                        <div className="space-y-1">
                          <div className="h-2 w-full overflow-hidden rounded-full bg-secondary">
                            <div
                              className={`h-full rounded-full transition-all ${barColor}`}
                              style={{ width: `${pctNum}%` }}
                            />
                          </div>
                          <div className="flex justify-between text-[10px] font-mono tabular-nums text-muted-foreground">
                            <span>Uso: {card.usage_pct}%</span>
                            <span>Límite: {formatMoney(card.credit_limit, card.currency_code)}</span>
                          </div>
                        </div>

                        <div className="flex items-center justify-between rounded-lg bg-secondary/50 px-3 py-2 text-[11px]">
                          <span className="inline-flex items-center gap-1 text-muted-foreground">
                            <Calendar className="h-3.5 w-3.5" />
                            Corte: {formatShortDate(card.next_cutoff_date)}
                          </span>
                          <span className="font-medium text-amber-500">
                            Pago: {formatShortDate(card.next_payment_due_date)}
                          </span>
                        </div>
                      </>
                    ) : (
                      <div>
                        <p className="text-xs text-muted-foreground">Saldo disponible</p>
                        <p className="font-mono text-2xl font-bold tabular-nums text-emerald-500">
                          {formatMoney(card.available_credit, card.currency_code)}
                        </p>
                      </div>
                    )}

                    <div className="flex items-center justify-between pt-1">
                      <Button size="sm" variant="success" onClick={() => setPayingCard(card)}>
                        <CreditCard className="h-3.5 w-3.5" />
                        Pagar / Recargar
                      </Button>
                      <Button
                        size="icon"
                        variant="ghost"
                        onClick={() => deleteCard.mutate(card.id)}
                        className="text-muted-foreground hover:text-rose-500"
                        title="Eliminar tarjeta"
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

        {/* Active Installments */}
        <Card>
          <CardHeader>
            <CardTitle>Compras en Cuotas ({installments.length})</CardTitle>
            <CardDescription>Seguimiento de financiamientos activos por tarjeta.</CardDescription>
          </CardHeader>
          <CardContent>
            {loadingInst ? (
              <div className="space-y-2">
                <Skeleton className="h-10 w-full" />
                <Skeleton className="h-10 w-full" />
              </div>
            ) : installments.length === 0 ? (
              <p className="py-8 text-center text-sm text-muted-foreground">
                No tienes compras en cuotas registradas.
              </p>
            ) : (
              <Table>
                <TableHeader>
                  <TableRow>
                    <TableHead>Descripción</TableHead>
                    <TableHead>Tarjeta</TableHead>
                    <TableHead>Cuotas</TableHead>
                    <TableHead>Próximo vencimiento</TableHead>
                    <TableHead className="text-right">Cuota mensual</TableHead>
                    <TableHead className="text-right">Total</TableHead>
                    <TableHead className="w-12" />
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {installments.map((inst) => {
                    const c = cardMap.get(inst.card_id);
                    const curr = c?.currency_code ?? "USD";
                    return (
                      <TableRow key={inst.id}>
                        <TableCell className="font-medium">{inst.description}</TableCell>
                        <TableCell className="text-xs text-muted-foreground">
                          {c ? `${c.name} •••• ${c.last4}` : "—"}
                        </TableCell>
                        <TableCell>
                          <Badge variant={inst.status === "pagada" ? "success" : "info"}>
                            {inst.installments_paid}/{inst.installments_total}
                          </Badge>
                        </TableCell>
                        <TableCell className="font-mono text-xs tabular-nums">
                          {formatShortDate(inst.next_due_date)}
                        </TableCell>
                        <TableCell className="text-right font-mono tabular-nums">
                          {formatMoney(inst.installment_amount, curr)}
                        </TableCell>
                        <TableCell className="text-right font-mono font-semibold tabular-nums">
                          {formatMoney(inst.total_amount, curr)}
                        </TableCell>
                        <TableCell className="text-right">
                          <Button
                            size="icon"
                            variant="ghost"
                            onClick={() => deleteInstallment.mutate(inst.id)}
                            className="text-muted-foreground hover:text-rose-500"
                          >
                            <Trash2 className="h-4 w-4" />
                          </Button>
                        </TableCell>
                      </TableRow>
                    );
                  })}
                </TableBody>
              </Table>
            )}
          </CardContent>
        </Card>

        {/* Create Card Dialog */}
        <Dialog open={createOpen} onOpenChange={setCreateOpen}>
          <DialogContent>
            <DialogHeader>
              <DialogTitle>Nueva Tarjeta</DialogTitle>
              <DialogDescription>
                Solo guardamos los últimos 4 dígitos (nunca el número completo ni el CVV).
              </DialogDescription>
            </DialogHeader>
            <form
              onSubmit={(e) => {
                e.preventDefault();
                const acc = accounts.find((a) => a.id === accountId);
                createCard.mutate({
                  account_id: accountId,
                  name,
                  brand,
                  last4,
                  card_type: cardType,
                  currency_code: acc?.currency_code ?? "USD",
                  credit_limit: cardType === "credito" ? creditLimit.trim().replace(",", ".") || "0" : "0",
                  cutoff_day: Number(cutoffDay),
                  payment_due_day: Number(paymentDueDay),
                });
              }}
              className="space-y-3.5"
            >
              <div className="space-y-1.5">
                <Label>Cuenta contable asociada</Label>
                <Select value={accountId} onChange={(e) => setAccountId(e.target.value)} required>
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
                  <Label>Nombre</Label>
                  <Input
                    placeholder="Ej. Visa Platinum"
                    value={name}
                    onChange={(e) => setName(e.target.value)}
                    required
                  />
                </div>
                <div className="space-y-1.5">
                  <Label>Marca</Label>
                  <Input
                    placeholder="Visa, Mastercard, Zinli"
                    value={brand}
                    onChange={(e) => setBrand(e.target.value)}
                    required
                  />
                </div>
              </div>
              <div className="grid grid-cols-2 gap-3">
                <div className="space-y-1.5">
                  <Label>Últimos 4 dígitos</Label>
                  <Input
                    maxLength={4}
                    pattern="[0-9]{4}"
                    placeholder="4242"
                    value={last4}
                    onChange={(e) => setLast4(e.target.value.replace(/\D/g, "").slice(0, 4))}
                    className="font-mono tabular-nums"
                    required
                  />
                </div>
                <div className="space-y-1.5">
                  <Label>Tipo</Label>
                  <Select
                    value={cardType}
                    onChange={(e) =>
                      setCardType(e.target.value as "credito" | "debito" | "prepago_virtual")
                    }
                  >
                    <option value="credito">Crédito</option>
                    <option value="debito">Débito</option>
                    <option value="prepago_virtual">Prepago virtual</option>
                  </Select>
                </div>
              </div>
              {cardType === "credito" && (
                <>
                  <div className="space-y-1.5">
                    <Label>Límite de crédito</Label>
                    <Input
                      type="text"
                      inputMode="decimal"
                      value={creditLimit}
                      onChange={(e) => setCreditLimit(e.target.value)}
                      className="font-mono tabular-nums"
                      required
                    />
                  </div>
                  <div className="grid grid-cols-2 gap-3">
                    <div className="space-y-1.5">
                      <Label>Día de corte (1–31)</Label>
                      <Input
                        type="number"
                        min={1}
                        max={31}
                        value={cutoffDay}
                        onChange={(e) => setCutoffDay(e.target.value)}
                        className="font-mono tabular-nums"
                      />
                    </div>
                    <div className="space-y-1.5">
                      <Label>Día límite de pago (1–31)</Label>
                      <Input
                        type="number"
                        min={1}
                        max={31}
                        value={paymentDueDay}
                        onChange={(e) => setPaymentDueDay(e.target.value)}
                        className="font-mono tabular-nums"
                      />
                    </div>
                  </div>
                </>
              )}
              <Button type="submit" disabled={createCard.isPending} className="w-full">
                {createCard.isPending ? "Guardando..." : "Crear tarjeta"}
              </Button>
            </form>
          </DialogContent>
        </Dialog>

        {/* Pay Card Dialog (Multicurrency) */}
        <Dialog
          open={Boolean(payingCard)}
          onOpenChange={(open) => {
            if (!open) setPayingCard(null);
          }}
        >
          <DialogContent>
            {payingCard && (
              <>
                <DialogHeader>
                  <DialogTitle>
                    Pagar {payingCard.name} •••• {payingCard.last4}
                  </DialogTitle>
                  <DialogDescription>
                    Saldo utilizado:{" "}
                    <span className="font-mono font-semibold tabular-nums text-foreground">
                      {formatMoney(payingCard.used_amount, payingCard.currency_code)}
                    </span>
                  </DialogDescription>
                </DialogHeader>
                <form
                  onSubmit={(e) => {
                    e.preventDefault();
                    payCard.mutate({
                      cardID: payingCard.id,
                      body: {
                        from_account_id: payFromAccountId,
                        amount: payAmount.trim().replace(",", "."),
                        exchange_rate_applied: payRate.trim()
                          ? payRate.trim().replace(",", ".")
                          : null,
                      },
                    });
                  }}
                  className="space-y-3.5"
                >
                  <div className="space-y-1.5">
                    <Label>Cuenta origen (misma o distinta moneda)</Label>
                    <Select
                      value={payFromAccountId}
                      onChange={(e) => setPayFromAccountId(e.target.value)}
                      required
                    >
                      <option value="">Seleccionar cuenta...</option>
                      {accounts
                        .filter((a) => a.is_active && a.id !== payingCard.account_id)
                        .map((acc) => (
                          <option key={acc.id} value={acc.id}>
                            {acc.name} ({acc.currency_code})
                          </option>
                        ))}
                    </Select>
                  </div>
                  <div className="space-y-1.5">
                    <Label>
                      Monto {selectedFromAcc ? `(${selectedFromAcc.currency_code})` : ""}
                    </Label>
                    <Input
                      type="text"
                      inputMode="decimal"
                      placeholder="Ej. 150.00"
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
                      placeholder="Dejar vacío para usar la tasa del día o par inverso"
                      value={payRate}
                      onChange={(e) => setPayRate(e.target.value)}
                      className="font-mono tabular-nums"
                    />
                    {isCrossPay && selectedFromAcc && (
                      <p className="text-[11px] text-sky-500">
                        Pago multimoneda ({selectedFromAcc.currency_code} → {payingCard.currency_code}).
                      </p>
                    )}
                  </div>
                  <div className="flex justify-end gap-2 pt-2">
                    <Button type="button" variant="outline" onClick={() => setPayingCard(null)}>
                      Cancelar
                    </Button>
                    <Button type="submit" variant="success" disabled={payCard.isPending}>
                      {payCard.isPending ? "Procesando..." : "Confirmar pago"}
                    </Button>
                  </div>
                </form>
              </>
            )}
          </DialogContent>
        </Dialog>

        {/* Create Installment Dialog */}
        <Dialog open={instOpen} onOpenChange={setInstOpen}>
          <DialogContent>
            <DialogHeader>
              <DialogTitle>Registrar Compra en Cuotas</DialogTitle>
              <DialogDescription>
                Calcula el monto exacto por cuota en el backend con precisión decimal.
              </DialogDescription>
            </DialogHeader>
            <form
              onSubmit={(e) => {
                e.preventDefault();
                createInstallment.mutate({
                  card_id: instCardId,
                  description: instDesc,
                  total_amount: instTotal.trim().replace(",", "."),
                  installments_total: Number(instCount),
                  next_due_date: instDueDate,
                  create_expense_tx: instCreateTx,
                });
              }}
              className="space-y-3.5"
            >
              <div className="space-y-1.5">
                <Label>Tarjeta</Label>
                <Select value={instCardId} onChange={(e) => setInstCardId(e.target.value)} required>
                  <option value="">Seleccionar tarjeta...</option>
                  {cards.map((c) => (
                    <option key={c.id} value={c.id}>
                      {c.name} •••• {c.last4} ({c.currency_code})
                    </option>
                  ))}
                </Select>
              </div>
              <div className="space-y-1.5">
                <Label>Descripción</Label>
                <Input
                  placeholder="Ej. Laptop, Teléfono, Vuelo"
                  value={instDesc}
                  onChange={(e) => setInstDesc(e.target.value)}
                  required
                />
              </div>
              <div className="grid grid-cols-2 gap-3">
                <div className="space-y-1.5">
                  <Label>Monto total</Label>
                  <Input
                    type="text"
                    inputMode="decimal"
                    placeholder="300.00"
                    value={instTotal}
                    onChange={(e) => setInstTotal(e.target.value)}
                    className="font-mono tabular-nums"
                    required
                  />
                </div>
                <div className="space-y-1.5">
                  <Label>Nº de cuotas (mín. 2)</Label>
                  <Input
                    type="number"
                    min={2}
                    max={60}
                    value={instCount}
                    onChange={(e) => setInstCount(e.target.value)}
                    className="font-mono tabular-nums"
                    required
                  />
                </div>
              </div>
              <div className="space-y-1.5">
                <Label>Próximo vencimiento</Label>
                <Input
                  type="date"
                  value={instDueDate}
                  onChange={(e) => setInstDueDate(e.target.value)}
                  required
                />
              </div>
              <div className="flex items-center justify-between rounded-xl border border-border px-3 py-2.5">
                <div>
                  <p className="text-sm font-medium">Registrar cargo en la tarjeta</p>
                  <p className="text-xs text-muted-foreground">
                    Crea la transacción de gasto en la cuenta asociada
                  </p>
                </div>
                <Switch checked={instCreateTx} onCheckedChange={setInstCreateTx} />
              </div>
              <Button type="submit" disabled={createInstallment.isPending} className="w-full">
                {createInstallment.isPending ? "Guardando..." : "Guardar cuotas"}
              </Button>
            </form>
          </DialogContent>
        </Dialog>
      </div>
    </AppShell>
  );
}
