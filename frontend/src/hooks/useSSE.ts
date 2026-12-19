"use client";

import { useEffect, useState } from "react";
import { useQueryClient } from "@tanstack/react-query";
import { toast } from "sonner";
import { API_BASE_URL } from "@/lib/api";

export function useSSE(token: string | null): { connected: boolean } {
  const queryClient = useQueryClient();
  const [connected, setConnected] = useState(false);

  useEffect(() => {
    if (!token) {
      setConnected(false);
      return;
    }

    const url = `${API_BASE_URL}/events?token=${encodeURIComponent(token)}`;
    const es = new EventSource(url);

    es.addEventListener("connected", () => {
      setConnected(true);
    });

    es.addEventListener("update", (evt) => {
      try {
        const parsed = JSON.parse((evt as MessageEvent<string>).data) as {
          type?: string;
          payload?: { category_name?: string; consumed_pct?: string; status?: string };
        };
        if (parsed.type === "budget_alert" && parsed.payload?.category_name) {
          const msg =
            parsed.payload.status === "excedido"
              ? `Presupuesto excedido en ${parsed.payload.category_name} (${parsed.payload.consumed_pct ?? "100"}%)`
              : `Alerta de presupuesto en ${parsed.payload.category_name} (${parsed.payload.consumed_pct ?? "80"}%)`;
          toast.warning(msg);
        }
      } catch {
        // Non-JSON payload; still invalidate caches
      }

      void queryClient.invalidateQueries({ queryKey: ["dashboard"] });
      void queryClient.invalidateQueries({ queryKey: ["accounts"] });
      void queryClient.invalidateQueries({ queryKey: ["transactions"] });
      void queryClient.invalidateQueries({ queryKey: ["exchange-rates"] });
      void queryClient.invalidateQueries({ queryKey: ["debts"] });
      void queryClient.invalidateQueries({ queryKey: ["subscriptions"] });
      void queryClient.invalidateQueries({ queryKey: ["cards"] });
      void queryClient.invalidateQueries({ queryKey: ["installments"] });
      void queryClient.invalidateQueries({ queryKey: ["budgets"] });
      void queryClient.invalidateQueries({ queryKey: ["ant-expenses"] });
      void queryClient.invalidateQueries({ queryKey: ["investments"] });
      void queryClient.invalidateQueries({ queryKey: ["pnl"] });
      void queryClient.invalidateQueries({ queryKey: ["fx-gap"] });
    });

    es.onerror = () => {
      setConnected(false);
    };

    return () => {
      es.close();
      setConnected(false);
    };
  }, [token, queryClient]);

  return { connected };
}
