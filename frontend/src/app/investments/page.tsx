"use client";

import React, { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { ArrowDownLeft, ArrowUpRight, Plus, RefreshCw, Trash2, TrendingUp } from "lucide-react";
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
import { formatMoney } from "@/lib/format";
import type { InvestmentView } from "@/lib/types";

type MovementModalState = {
  inv: InvestmentView;
  mode: "compra" | "venta" | "dividendo" | "actualizacion_valor";
} | null;

export default function InvestmentsPage() {
  const queryClient = useQueryClient();

  const { data: portfolio, isLoading } = useQuery({
    queryKey: ["investments"],
    queryFn: api.listInvestments,
  });
  const { data: accounts = [] } = useQuery({ queryKey: ["accounts"], queryFn: api.listAccounts });

  // Create Asset Dialog
  const [createOpen, setCreateOpen] = useState(false);
  const [name, setName] = useState("");
  const [assetType, setAssetType] = useState<"cripto" | "accion" | "etf" | "negocio" | "otro">("cripto");
  const [symbol, setSymbol] = useState("");
  const [quantity, setQuantity] = useState("0");
  const [costBasis, setCostBasis] = useState("0");
  const [currentValue, setCurrentValue] = useState("0");

  // Movement Dialog
  const [movModal, setMovModal] = useState<MovementModalState>(null);
  const [movType, setMovType] = useState<"compra" | "venta" | "dividendo" | "actualizacion_valor">("compra");
  const [movAccountId, setMovAccountId] = useState("");
  const [movAmount, setMovAmount] = useState("");
  const [movQty, setMovQty] = useState("0");
  const [movRate, setMovRate] = useState("");
  const [movNotes, setMovNotes] = useState("");

  const createMutation = useMutation({
    mutationFn: api.createInvestment,
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ["investments"] });
      toast.success("Activo agregado al portafolio");
      setName("");
      setSymbol("");
      setQuantity("0");
      setCostBasis("0");
      setCurrentValue("0");
      setCreateOpen(false);
    },
    onError: (err: Error) => toast.error(err.message),
  });

  const deleteMutation = useMutation({
    mutationFn: api.deleteInvestment,
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ["investments"] });
      toast.success("Activo eliminado");
    },
    onError: (err: Error) => toast.error(err.message),
  });

  const movementMutation = useMutation({
    mutationFn: ({
      invID,
      body,
    }: {
      invID: string;
      body: {
        account_id?: string | null;
        movement_type: "compra" | "venta" | "dividendo" | "actualizacion_valor";
        quantity_delta: string;
        amount: string;
        exchange_rate_applied?: string | null;
        notes?: string;
      };
    }) => api.recordInvestmentMovement(invID, body),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ["investments"] });
      void queryClient.invalidateQueries({ queryKey: ["accounts"] });
      void queryClient.invalidateQueries({ queryKey: ["dashboard"] });
      void queryClient.invalidateQueries({ queryKey: ["pnl"] });
      toast.success("Movimiento de inversión registrado");
      setMovModal(null);
      setMovAccountId("");
      setMovAmount("");
      setMovQty("0");
      setMovRate("");
      setMovNotes("");
    },
    onError: (err: Error) => toast.error(err.message),
  });

  const openMovementModal = (
    inv: InvestmentView,
    mode: "compra" | "venta" | "dividendo" | "actualizacion_valor"
  ) => {
    setMovModal({ inv, mode });
    setMovType(mode);
    setMovAmount(mode === "actualizacion_valor" ? inv.current_value : "");
    setMovQty("0");
    setMovAccountId("");
    setMovRate("");
    setMovNotes("");
  };

  const totalPnLNeg = portfolio?.total_pnl.trim().startsWith("-") ?? false;

  return (
    <AppShell>
      <div className="space-y-6">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div>
            <h1 className="text-2xl font-bold tracking-tight">Portafolio de Inversiones</h1>
            <p className="text-sm text-muted-foreground">
              Seguimiento de cripto, acciones, ETFs o negocios con costo base, valor actual y ROI en moneda refugio.
            </p>
          </div>
          <Button size="sm" onClick={() => setCreateOpen(true)}>
            <Plus className="h-4 w-4" />
            Nuevo activo
          </Button>
        </div>

        {/* Portfolio KPIs */}
        {isLoading ? (
          <div className="grid grid-cols-1 md:grid-cols-3 gap-4">
            <Skeleton className="h-28 w-full rounded-xl" />
            <Skeleton className="h-28 w-full rounded-xl" />
            <Skeleton className="h-28 w-full rounded-xl" />
          </div>
        ) : portfolio ? (
          <div className="grid grid-cols-1 md:grid-cols-3 gap-4">
            <Card>
              <CardHeader className="pb-2">
                <CardDescription>Capital Invertido (Costo Base)</CardDescription>
              </CardHeader>
              <CardContent>
                <p className="text-2xl font-bold font-mono tabular-nums">
                  {formatMoney(portfolio.total_cost_basis, portfolio.currency_code)}
                </p>
              </CardContent>
            </Card>

            <Card>
              <CardHeader className="pb-2">
                <CardDescription>Valor Actual del Portafolio</CardDescription>
              </CardHeader>
              <CardContent>
                <p className="text-2xl font-bold font-mono tabular-nums text-sky-500">
                  {formatMoney(portfolio.total_value, portfolio.currency_code)}
                </p>
              </CardContent>
            </Card>

            <Card>
              <CardHeader className="flex flex-row items-center justify-between pb-2">
                <CardDescription>Ganancia / Pérdida Total</CardDescription>
                <TrendingUp className={`h-4 w-4 ${totalPnLNeg ? "text-rose-500" : "text-emerald-500"}`} />
              </CardHeader>
              <CardContent>
                <p
                  className={`text-2xl font-bold font-mono tabular-nums ${
                    totalPnLNeg ? "text-rose-500" : "text-emerald-500"
                  }`}
                >
                  {!totalPnLNeg ? "+" : ""}
                  {formatMoney(portfolio.total_pnl, portfolio.currency_code)}
                </p>
                <p
                  className={`mt-1 text-xs font-mono tabular-nums ${
                    totalPnLNeg ? "text-rose-500" : "text-emerald-500"
                  }`}
                >
                  ROI: {!totalPnLNeg ? "+" : ""}
                  {portfolio.total_roi_pct}%
                </p>
              </CardContent>
            </Card>
          </div>
        ) : null}

        {/* Assets Table */}
        <Card>
          <CardHeader>
            <CardTitle>Activos ({portfolio?.items.length ?? 0})</CardTitle>
            <CardDescription>
              Puedes actualizar el valor de mercado aquí o desde Telegram con <code>/inv &lt;activo&gt; &lt;valor&gt;</code>.
            </CardDescription>
          </CardHeader>
          <CardContent>
            {isLoading ? (
              <div className="space-y-2">
                <Skeleton className="h-10 w-full" />
                <Skeleton className="h-10 w-full" />
              </div>
            ) : !portfolio || portfolio.items.length === 0 ? (
              <p className="py-10 text-center text-sm text-muted-foreground">
                No tienes activos registrados todavía.
              </p>
            ) : (
              <Table>
                <TableHeader>
                  <TableRow>
                    <TableHead>Activo</TableHead>
                    <TableHead>Tipo</TableHead>
                    <TableHead className="text-right">Cantidad</TableHead>
                    <TableHead className="text-right">Costo Base</TableHead>
                    <TableHead className="text-right">Valor Actual</TableHead>
                    <TableHead className="text-right">Rendimiento / ROI</TableHead>
                    <TableHead className="text-right">Acciones</TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {portfolio.items.map((inv) => {
                    const isLoss = inv.unrealized_pnl.trim().startsWith("-");
                    return (
                      <TableRow key={inv.id}>
                        <TableCell>
                          <p className="font-medium">{inv.name}</p>
                          {inv.symbol && (
                            <p className="text-xs font-mono text-muted-foreground">{inv.symbol}</p>
                          )}
                        </TableCell>
                        <TableCell>
                          <Badge variant="secondary" className="capitalize">
                            {inv.asset_type}
                          </Badge>
                        </TableCell>
                        <TableCell className="text-right font-mono text-xs tabular-nums text-muted-foreground">
                          {inv.quantity}
                        </TableCell>
                        <TableCell className="text-right font-mono tabular-nums">
                          {formatMoney(inv.cost_basis, inv.currency_code)}
                        </TableCell>
                        <TableCell className="text-right font-mono font-semibold tabular-nums">
                          {formatMoney(inv.current_value, inv.currency_code)}
                        </TableCell>
                        <TableCell
                          className={`text-right font-mono tabular-nums ${
                            isLoss ? "text-rose-500" : "text-emerald-500"
                          }`}
                        >
                          <p className="font-semibold">
                            {!isLoss ? "+" : ""}
                            {formatMoney(inv.unrealized_pnl, inv.currency_code)}
                          </p>
                          <p className="text-[11px]">
                            {!isLoss ? "+" : ""}
                            {inv.roi_pct}%
                          </p>
                        </TableCell>
                        <TableCell className="text-right whitespace-nowrap">
                          <div className="inline-flex items-center gap-1">
                            <Button
                              size="sm"
                              variant="outline"
                              onClick={() => openMovementModal(inv, "compra")}
                              title="Registrar aporte/compra"
                            >
                              <ArrowUpRight className="h-3.5 w-3.5 text-sky-500" />
                              Aporte
                            </Button>
                            <Button
                              size="sm"
                              variant="outline"
                              onClick={() => openMovementModal(inv, "dividendo")}
                              title="Registrar retiro o dividendo"
                            >
                              <ArrowDownLeft className="h-3.5 w-3.5 text-emerald-500" />
                              Retiro/Div
                            </Button>
                            <Button
                              size="icon"
                              variant="ghost"
                              onClick={() => openMovementModal(inv, "actualizacion_valor")}
                              title="Actualizar valor actual"
                            >
                              <RefreshCw className="h-4 w-4 text-amber-500" />
                            </Button>
                            <Button
                              size="icon"
                              variant="ghost"
                              onClick={() => deleteMutation.mutate(inv.id)}
                              className="text-muted-foreground hover:text-rose-500"
                              title="Eliminar activo"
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

        {/* Create Investment Dialog */}
        <Dialog open={createOpen} onOpenChange={setCreateOpen}>
          <DialogContent>
            <DialogHeader>
              <DialogTitle>Nuevo Activo de Inversión</DialogTitle>
              <DialogDescription>
                Registra criptomonedas, acciones, ETFs o capital de negocio.
              </DialogDescription>
            </DialogHeader>
            <form
              onSubmit={(e) => {
                e.preventDefault();
                createMutation.mutate({
                  name,
                  asset_type: assetType,
                  symbol,
                  currency_code: portfolio?.currency_code ?? "USD",
                  quantity: quantity.trim().replace(",", ".") || "0",
                  cost_basis: costBasis.trim().replace(",", ".") || "0",
                  current_value: currentValue.trim().replace(",", ".") || "0",
                });
              }}
              className="space-y-3.5"
            >
              <div className="grid grid-cols-2 gap-3">
                <div className="space-y-1.5">
                  <Label>Nombre</Label>
                  <Input
                    placeholder="Ej. Bitcoin, S&P 500"
                    value={name}
                    onChange={(e) => setName(e.target.value)}
                    required
                  />
                </div>
                <div className="space-y-1.5">
                  <Label>Símbolo (opcional)</Label>
                  <Input
                    placeholder="BTC, VOO"
                    value={symbol}
                    onChange={(e) => setSymbol(e.target.value)}
                  />
                </div>
              </div>
              <div className="grid grid-cols-2 gap-3">
                <div className="space-y-1.5">
                  <Label>Tipo de activo</Label>
                  <Select
                    value={assetType}
                    onChange={(e) =>
                      setAssetType(
                        e.target.value as "cripto" | "accion" | "etf" | "negocio" | "otro"
                      )
                    }
                  >
                    <option value="cripto">Cripto</option>
                    <option value="accion">Acción</option>
                    <option value="etf">ETF</option>
                    <option value="negocio">Negocio</option>
                    <option value="otro">Otro</option>
                  </Select>
                </div>
                <div className="space-y-1.5">
                  <Label>Cantidad (hasta 8 dec.)</Label>
                  <Input
                    type="text"
                    inputMode="decimal"
                    value={quantity}
                    onChange={(e) => setQuantity(e.target.value)}
                    className="font-mono tabular-nums"
                  />
                </div>
              </div>
              <div className="grid grid-cols-2 gap-3">
                <div className="space-y-1.5">
                  <Label>Costo base inicial</Label>
                  <Input
                    type="text"
                    inputMode="decimal"
                    value={costBasis}
                    onChange={(e) => setCostBasis(e.target.value)}
                    className="font-mono tabular-nums"
                  />
                </div>
                <div className="space-y-1.5">
                  <Label>Valor actual</Label>
                  <Input
                    type="text"
                    inputMode="decimal"
                    value={currentValue}
                    onChange={(e) => setCurrentValue(e.target.value)}
                    className="font-mono tabular-nums"
                  />
                </div>
              </div>
              <Button type="submit" disabled={createMutation.isPending} className="w-full">
                {createMutation.isPending ? "Guardando..." : "Crear activo"}
              </Button>
            </form>
          </DialogContent>
        </Dialog>

        {/* Record Movement Dialog */}
        <Dialog
          open={Boolean(movModal)}
          onOpenChange={(open) => {
            if (!open) setMovModal(null);
          }}
        >
          <DialogContent>
            {movModal && (
              <>
                <DialogHeader>
                  <DialogTitle>{movModal.inv.name}</DialogTitle>
                  <DialogDescription>
                    Registra compra/aporte, venta/retiro, dividendo o actualiza el valor de mercado.
                  </DialogDescription>
                </DialogHeader>
                <form
                  onSubmit={(e) => {
                    e.preventDefault();
                    movementMutation.mutate({
                      invID: movModal.inv.id,
                      body: {
                        account_id:
                          movType !== "actualizacion_valor" && movAccountId ? movAccountId : null,
                        movement_type: movType,
                        quantity_delta: movQty.trim().replace(",", ".") || "0",
                        amount: movAmount.trim().replace(",", "."),
                        exchange_rate_applied: movRate.trim()
                          ? movRate.trim().replace(",", ".")
                          : null,
                        notes: movNotes.trim(),
                      },
                    });
                  }}
                  className="space-y-3.5"
                >
                  <div className="space-y-1.5">
                    <Label>Tipo de movimiento</Label>
                    <Select
                      value={movType}
                      onChange={(e) =>
                        setMovType(
                          e.target.value as
                            | "compra"
                            | "venta"
                            | "dividendo"
                            | "actualizacion_valor"
                        )
                      }
                    >
                      <option value="compra">Compra / Aporte</option>
                      <option value="venta">Venta / Retiro</option>
                      <option value="dividendo">Dividendo / Rendimiento</option>
                      <option value="actualizacion_valor">Actualizar valor actual</option>
                    </Select>
                  </div>

                  {movType !== "actualizacion_valor" && (
                    <div className="space-y-1.5">
                      <Label>Cuenta bancaria/wallet vinculada (opcional)</Label>
                      <Select
                        value={movAccountId}
                        onChange={(e) => setMovAccountId(e.target.value)}
                      >
                        <option value="">Sin vincular a cuenta</option>
                        {accounts
                          .filter((a) => a.is_active)
                          .map((acc) => (
                            <option key={acc.id} value={acc.id}>
                              {acc.name} ({acc.currency_code})
                            </option>
                          ))}
                      </Select>
                    </div>
                  )}

                  <div className="grid grid-cols-2 gap-3">
                    <div className="space-y-1.5">
                      <Label>
                        {movType === "actualizacion_valor" ? "Nuevo valor total" : "Monto"}
                      </Label>
                      <Input
                        type="text"
                        inputMode="decimal"
                        placeholder="Ej. 250.00"
                        value={movAmount}
                        onChange={(e) => setMovAmount(e.target.value)}
                        className="font-mono tabular-nums"
                        required
                      />
                    </div>
                    {(movType === "compra" || movType === "venta") && (
                      <div className="space-y-1.5">
                        <Label>Cantidad (delta)</Label>
                        <Input
                          type="text"
                          inputMode="decimal"
                          value={movQty}
                          onChange={(e) => setMovQty(e.target.value)}
                          className="font-mono tabular-nums"
                        />
                      </div>
                    )}
                  </div>

                  <div className="grid grid-cols-2 gap-3">
                    <div className="space-y-1.5">
                      <Label>Tasa manual (opcional)</Label>
                      <Input
                        type="text"
                        inputMode="decimal"
                        placeholder="Auto"
                        value={movRate}
                        onChange={(e) => setMovRate(e.target.value)}
                        className="font-mono tabular-nums"
                      />
                    </div>
                    <div className="space-y-1.5">
                      <Label>Nota</Label>
                      <Input
                        placeholder="Detalle"
                        value={movNotes}
                        onChange={(e) => setMovNotes(e.target.value)}
                      />
                    </div>
                  </div>

                  <div className="flex justify-end gap-2 pt-2">
                    <Button type="button" variant="outline" onClick={() => setMovModal(null)}>
                      Cancelar
                    </Button>
                    <Button type="submit" disabled={movementMutation.isPending}>
                      {movementMutation.isPending ? "Guardando..." : "Guardar movimiento"}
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
