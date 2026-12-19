"use client";

import React, { useState } from "react";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { Check, Copy, Send, TrendingUp } from "lucide-react";
import { toast } from "sonner";
import { AppShell } from "@/components/AppShell";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Select } from "@/components/ui/select";
import { api } from "@/lib/api";
import type { TelegramLinkCodeResponse } from "@/lib/types";

export default function SettingsPage() {
  const queryClient = useQueryClient();
  const [linkData, setLinkData] = useState<TelegramLinkCodeResponse | null>(null);
  const [copied, setCopied] = useState(false);

  const [rateValue, setRateValue] = useState("");
  const [rateSource, setRateSource] = useState("Manual");

  const linkMutation = useMutation({
    mutationFn: api.createTelegramLinkCode,
    onSuccess: (data) => {
      setLinkData(data);
      setCopied(false);
      toast.success("Código temporal generado (válido por 10 minutos)");
    },
    onError: (err: Error) => toast.error(err.message),
  });

  const rateMutation = useMutation({
    mutationFn: api.createExchangeRate,
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ["dashboard"] });
      void queryClient.invalidateQueries({ queryKey: ["exchange-rates"] });
      setRateValue("");
      toast.success("Tasa registrada en el historial inmutable");
    },
    onError: (err: Error) => toast.error(err.message),
  });

  const copyCommand = async () => {
    if (!linkData) return;
    try {
      await navigator.clipboard.writeText(linkData.command);
      setCopied(true);
      toast.success("Comando copiado al portapapeles");
    } catch {
      toast.error("No se pudo copiar al portapapeles");
    }
  };

  return (
    <AppShell>
      <div className="space-y-6 max-w-2xl">
        <div>
          <h1 className="text-2xl font-bold tracking-tight">Ajustes y Telegram</h1>
          <p className="text-sm text-muted-foreground">
            Vincula tu bot de Telegram sin servicios externos y gestiona tasas de cambio manuales.
          </p>
        </div>

        {/* Telegram Linking Card */}
        <Card>
          <CardHeader>
            <div className="flex items-center justify-between">
              <div className="flex items-center gap-2">
                <Send className="h-5 w-5 text-sky-500" />
                <CardTitle>Vinculación Web ↔ Telegram</CardTitle>
              </div>
              <Badge variant={linkData ? "info" : "secondary"}>
                {linkData ? "Código activo" : "100% local"}
              </Badge>
            </div>
            <CardDescription>
              Genera un código de 6 dígitos de un solo uso (expira en 10 minutos en Redis) y envíalo al bot.
            </CardDescription>
          </CardHeader>

          <CardContent className="space-y-4">
            <Button
              type="button"
              onClick={() => linkMutation.mutate()}
              disabled={linkMutation.isPending}
            >
              {linkMutation.isPending ? "Generando código..." : "Generar código de 6 dígitos"}
            </Button>

            {linkData && (
              <div className="rounded-xl border border-sky-500/30 bg-sky-500/5 p-4 space-y-3">
                <p className="text-xs text-muted-foreground">
                  Abre tu bot en Telegram y envía exactamente este comando:
                </p>
                <div className="flex items-center justify-between gap-3 rounded-lg border border-border bg-background px-4 py-3">
                  <code className="text-lg font-mono font-bold tabular-nums text-sky-500">
                    {linkData.command}
                  </code>
                  <Button
                    type="button"
                    variant="outline"
                    size="sm"
                    onClick={() => void copyCommand()}
                  >
                    {copied ? <Check className="h-3.5 w-3.5 text-emerald-500" /> : <Copy className="h-3.5 w-3.5" />}
                    {copied ? "Copiado" : "Copiar"}
                  </Button>
                </div>
                <p className="text-xs text-muted-foreground">
                  Expira en {Math.floor(linkData.expires_in_seconds / 60)} minutos. Comandos disponibles:{" "}
                  <code className="text-foreground">/g</code>,{" "}
                  <code className="text-foreground">/i</code>,{" "}
                  <code className="text-foreground">/saldos</code>,{" "}
                  <code className="text-foreground">/tasa</code>,{" "}
                  <code className="text-foreground">/tasas</code>.
                </p>
              </div>
            )}
          </CardContent>
        </Card>

        {/* Manual Exchange Rate Card */}
        <Card>
          <CardHeader>
            <div className="flex items-center gap-2">
              <TrendingUp className="h-5 w-5 text-emerald-500" />
              <CardTitle>Registrar tasa manual (USD → VES)</CardTitle>
            </div>
            <CardDescription>
              El historial es inmutable: cada registro agrega una nueva tasa sin sobrescribir las anteriores. El par inverso VES → USD se calcula automáticamente.
            </CardDescription>
          </CardHeader>
          <CardContent>
            <form
              onSubmit={(e) => {
                e.preventDefault();
                rateMutation.mutate({
                  from_currency: "USD",
                  to_currency: "VES",
                  rate: rateValue.trim().replace(",", "."),
                  source: rateSource,
                });
              }}
              className="space-y-4"
            >
              <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
                <div className="space-y-1.5">
                  <Label htmlFor="rate-val">Tasa (1 USD = X VES)</Label>
                  <Input
                    id="rate-val"
                    type="text"
                    inputMode="decimal"
                    placeholder="Ej. 54.80"
                    value={rateValue}
                    onChange={(e) => setRateValue(e.target.value)}
                    className="font-mono tabular-nums"
                    required
                  />
                </div>
                <div className="space-y-1.5">
                  <Label htmlFor="rate-src">Fuente</Label>
                  <Select
                    id="rate-src"
                    value={rateSource}
                    onChange={(e) => setRateSource(e.target.value)}
                  >
                    <option value="Manual">Manual</option>
                    <option value="BCV">BCV</option>
                    <option value="Binance P2P">Binance P2P</option>
                  </Select>
                </div>
              </div>
              <Button type="submit" variant="success" disabled={rateMutation.isPending}>
                {rateMutation.isPending ? "Guardando..." : "Guardar tasa"}
              </Button>
            </form>
          </CardContent>
        </Card>
      </div>
    </AppShell>
  );
}
