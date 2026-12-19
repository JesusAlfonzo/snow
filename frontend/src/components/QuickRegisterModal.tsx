"use client";

import React, { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { toast } from "sonner";
import { api } from "@/lib/api";
import { Button } from "@/components/ui/button";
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
import { cn } from "@/lib/utils";

interface QuickRegisterModalProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
}

export function QuickRegisterModal({ open, onOpenChange }: QuickRegisterModalProps) {
  const queryClient = useQueryClient();
  const [type, setType] = useState<"gasto" | "ingreso" | "transferencia">("gasto");
  const [accountId, setAccountId] = useState("");
  const [destAccountId, setDestAccountId] = useState("");
  const [categoryId, setCategoryId] = useState("");
  const [amount, setAmount] = useState("");
  const [rate, setRate] = useState("");
  const [notes, setNotes] = useState("");

  const { data: accounts = [] } = useQuery({
    queryKey: ["accounts"],
    queryFn: api.listAccounts,
    enabled: open,
  });

  const { data: categories = [] } = useQuery({
    queryKey: ["categories"],
    queryFn: api.listCategories,
    enabled: open,
  });

  const filteredCategories = categories.filter((c) => c.type === type);

  const mutation = useMutation({
    mutationFn: api.createTransaction,
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ["dashboard"] });
      void queryClient.invalidateQueries({ queryKey: ["accounts"] });
      void queryClient.invalidateQueries({ queryKey: ["transactions"] });
      toast.success("Movimiento registrado correctamente");
      setAmount("");
      setRate("");
      setNotes("");
      onOpenChange(false);
    },
    onError: (err: Error) => {
      toast.error(err.message);
    },
  });

  const handleSubmit = (e: React.FormEvent) => {
    e.preventDefault();
    const normalizedAmount = amount.trim().replace(",", ".");
    if (!accountId || !normalizedAmount) {
      toast.error("Selecciona una cuenta e ingresa el monto.");
      return;
    }

    mutation.mutate({
      type,
      account_id: accountId,
      destination_account_id: type === "transferencia" ? destAccountId || null : null,
      category_id: type !== "transferencia" && categoryId ? categoryId : null,
      amount: normalizedAmount,
      exchange_rate_applied: rate.trim() ? rate.trim().replace(",", ".") : null,
      notes: notes.trim(),
    });
  };

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>Registro Rápido</DialogTitle>
          <DialogDescription>
            Registra un movimiento confirmado en segundos con precisión decimal exacta.
          </DialogDescription>
        </DialogHeader>

        <div className="grid grid-cols-3 gap-2 mb-4">
          {(["gasto", "ingreso", "transferencia"] as const).map((t) => (
            <button
              key={t}
              type="button"
              onClick={() => {
                setType(t);
                setCategoryId("");
              }}
              className={cn(
                "rounded-lg py-2 text-xs font-semibold capitalize transition-colors",
                type === t
                  ? t === "gasto"
                    ? "bg-rose-600 text-white"
                    : t === "ingreso"
                    ? "bg-emerald-600 text-white"
                    : "bg-sky-600 text-white"
                  : "bg-secondary text-muted-foreground hover:text-foreground"
              )}
            >
              {t}
            </button>
          ))}
        </div>

        <form onSubmit={handleSubmit} className="space-y-3.5">
          <div className="space-y-1.5">
            <Label htmlFor="qr-amount">Monto exacto</Label>
            <Input
              id="qr-amount"
              type="text"
              inputMode="decimal"
              placeholder="Ej. 12.50"
              value={amount}
              onChange={(e) => setAmount(e.target.value)}
              className="h-11 text-lg font-mono tabular-nums"
              required
            />
          </div>

          <div className="space-y-1.5">
            <Label htmlFor="qr-account">
              {type === "transferencia" ? "Cuenta origen" : "Cuenta"}
            </Label>
            <Select
              id="qr-account"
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

          {type === "transferencia" ? (
            <div className="space-y-1.5">
              <Label htmlFor="qr-dest">Cuenta destino</Label>
              <Select
                id="qr-dest"
                value={destAccountId}
                onChange={(e) => setDestAccountId(e.target.value)}
                required
              >
                <option value="">Seleccionar destino...</option>
                {accounts
                  .filter((a) => a.is_active && a.id !== accountId)
                  .map((acc) => (
                    <option key={acc.id} value={acc.id}>
                      {acc.name} ({acc.currency_code})
                    </option>
                  ))}
              </Select>
            </div>
          ) : (
            <div className="space-y-1.5">
              <Label htmlFor="qr-cat">Categoría</Label>
              <Select
                id="qr-cat"
                value={categoryId}
                onChange={(e) => setCategoryId(e.target.value)}
              >
                <option value="">Sin categoría</option>
                {filteredCategories.map((cat) => (
                  <option key={cat.id} value={cat.id}>
                    {cat.name} {cat.is_ant_expense ? "(Hormiga)" : ""}
                  </option>
                ))}
              </Select>
            </div>
          )}

          <div className="grid grid-cols-2 gap-3">
            <div className="space-y-1.5">
              <Label htmlFor="qr-rate">Tasa manual (opcional)</Label>
              <Input
                id="qr-rate"
                type="text"
                inputMode="decimal"
                placeholder="Auto"
                value={rate}
                onChange={(e) => setRate(e.target.value)}
                className="font-mono tabular-nums"
              />
            </div>
            <div className="space-y-1.5">
              <Label htmlFor="qr-notes">Nota</Label>
              <Input
                id="qr-notes"
                type="text"
                placeholder="Detalle breve"
                value={notes}
                onChange={(e) => setNotes(e.target.value)}
              />
            </div>
          </div>

          <Button type="submit" disabled={mutation.isPending} className="w-full" size="lg">
            {mutation.isPending ? "Guardando..." : "Guardar movimiento"}
          </Button>
        </form>
      </DialogContent>
    </Dialog>
  );
}
