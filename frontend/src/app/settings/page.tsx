"use client";

import React, { useState } from "react";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { Copy, Send } from "lucide-react";
import { AppShell } from "@/components/AppShell";
import { api } from "@/lib/api";
import type { TelegramLinkCodeResponse } from "@/lib/types";

export default function SettingsPage() {
  const queryClient = useQueryClient();
  const [linkData, setLinkData] = useState<TelegramLinkCodeResponse | null>(null);
  const [copied, setCopied] = useState(false);

  const [rateValue, setRateValue] = useState("");
  const [rateSource, setRateSource] = useState("Manual");
  const [rateMsg, setRateMsg] = useState<string | null>(null);

  const linkMutation = useMutation({
    mutationFn: api.createTelegramLinkCode,
    onSuccess: (data) => {
      setLinkData(data);
      setCopied(false);
    },
  });

  const rateMutation = useMutation({
    mutationFn: api.createExchangeRate,
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ["dashboard"] });
      void queryClient.invalidateQueries({ queryKey: ["exchange-rates"] });
      setRateValue("");
      setRateMsg("Tasa registrada en el historial inmutable.");
    },
  });

  const copyCommand = async () => {
    if (!linkData) return;
    await navigator.clipboard.writeText(linkData.command);
    setCopied(true);
  };

  return (
    <AppShell>
      <div className="space-y-6 max-w-2xl">
        <div>
          <h1 className="text-2xl font-bold text-white">Ajustes y Telegram</h1>
          <p className="text-sm text-slate-400">
            Vincula tu bot local de Telegram de forma segura mediante código temporal de un solo uso.
          </p>
        </div>

        <div className="rounded-2xl border border-slate-800 bg-slate-900/70 p-6 space-y-4">
          <div className="flex items-center gap-2 text-white font-semibold">
            <Send className="h-5 w-5 text-sky-400" />
            <h2>Vinculación Web ↔ Telegram</h2>
          </div>

          <p className="text-sm text-slate-400">
            El código generado expira automáticamente en 10 minutos y solo puede usarse una vez.
          </p>

          <button
            type="button"
            onClick={() => linkMutation.mutate()}
            disabled={linkMutation.isPending}
            className="rounded-xl bg-sky-600 px-4 py-2.5 text-sm font-semibold text-white hover:bg-sky-500 disabled:opacity-50"
          >
            {linkMutation.isPending ? "Generando código..." : "Generar código de 6 dígitos"}
          </button>

          {linkData && (
            <div className="rounded-xl border border-sky-800/60 bg-sky-950/30 p-4 space-y-3">
              <p className="text-xs text-slate-300">
                Abre tu bot de Telegram y envía exactamente este comando:
              </p>
              <div className="flex items-center justify-between gap-3 rounded-lg bg-slate-950 border border-slate-800 px-4 py-3">
                <code className="text-lg font-mono font-bold text-sky-300">{linkData.command}</code>
                <button
                  type="button"
                  onClick={() => void copyCommand()}
                  className="inline-flex items-center gap-1 rounded-lg bg-slate-800 px-3 py-1.5 text-xs text-slate-200 hover:bg-slate-700"
                >
                  <Copy className="h-3.5 w-3.5" />
                  {copied ? "Copiado" : "Copiar"}
                </button>
              </div>
              <p className="text-xs text-slate-400">
                Válido por {Math.floor(linkData.expires_in_seconds / 60)} minutos. Comandos disponibles tras vincular:{" "}
                <code className="text-slate-200">/g</code>, <code className="text-slate-200">/i</code>,{" "}
                <code className="text-slate-200">/saldos</code>, <code className="text-slate-200">/tasa</code>,{" "}
                <code className="text-slate-200">/tasas</code>.
              </p>
            </div>
          )}
        </div>

        {/* Manual Exchange Rate quick form */}
        <form
          onSubmit={(e) => {
            e.preventDefault();
            setRateMsg(null);
            rateMutation.mutate({
              from_currency: "USD",
              to_currency: "VES",
              rate: rateValue.trim().replace(",", "."),
              source: rateSource,
            });
          }}
          className="rounded-2xl border border-slate-800 bg-slate-900/70 p-6 space-y-3"
        >
          <h2 className="text-base font-semibold text-white">Registrar tasa manual (USD → VES)</h2>
          <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
            <input
              type="text"
              inputMode="decimal"
              placeholder="Ej. 54.80"
              value={rateValue}
              onChange={(e) => setRateValue(e.target.value)}
              className="rounded-xl bg-slate-950 border border-slate-700 px-3 py-2 text-sm font-mono text-white"
              required
            />
            <select
              value={rateSource}
              onChange={(e) => setRateSource(e.target.value)}
              className="rounded-xl bg-slate-950 border border-slate-700 px-3 py-2 text-sm text-white"
            >
              <option value="Manual">Manual</option>
              <option value="BCV">BCV</option>
              <option value="Binance P2P">Binance P2P</option>
            </select>
          </div>
          {rateMsg && <p className="text-xs text-emerald-400">{rateMsg}</p>}
          <button
            type="submit"
            disabled={rateMutation.isPending}
            className="rounded-xl bg-emerald-600 px-4 py-2 text-sm font-semibold text-white hover:bg-emerald-500"
          >
            Guardar tasa
          </button>
        </form>
      </div>
    </AppShell>
  );
}
