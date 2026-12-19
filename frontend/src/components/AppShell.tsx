"use client";

import React, { useEffect, useState } from "react";
import Link from "next/link";
import { usePathname, useRouter } from "next/navigation";
import {
  CreditCard,
  FileSpreadsheet,
  HandCoins,
  LayoutDashboard,
  LogOut,
  Plus,
  Radio,
  Repeat,
  Settings,
} from "lucide-react";
import { useAuth } from "@/hooks/useAuth";
import { useSSE } from "@/hooks/useSSE";
import { QuickRegisterModal } from "./QuickRegisterModal";

const NAV_ITEMS = [
  { href: "/", label: "Dashboard", icon: LayoutDashboard },
  { href: "/accounts", label: "Cuentas", icon: CreditCard },
  { href: "/debts", label: "Deudas", icon: HandCoins },
  { href: "/subscriptions", label: "Suscripciones", icon: Repeat },
  { href: "/import", label: "Importar CSV", icon: FileSpreadsheet },
  { href: "/settings", label: "Telegram", icon: Settings },
];

export function AppShell({ children }: { children: React.ReactNode }) {
  const { user, token, loading, logout } = useAuth();
  const { connected } = useSSE(token);
  const pathname = usePathname();
  const router = useRouter();
  const [quickOpen, setQuickOpen] = useState(false);

  useEffect(() => {
    if (!loading && !user) {
      router.replace("/login");
    }
  }, [loading, user, router]);

  if (loading || !user) {
    return (
      <div className="flex min-h-screen items-center justify-center bg-slate-950 text-slate-400">
        Cargando Snow...
      </div>
    );
  }

  return (
    <div className="min-h-screen bg-slate-950 text-slate-100 flex flex-col md:flex-row">
      {/* Desktop Sidebar */}
      <aside className="hidden md:flex md:w-64 md:flex-col border-r border-slate-800 bg-slate-900/60 p-4">
        <div className="mb-6 flex items-center justify-between px-2">
          <div>
            <span className="text-lg font-bold tracking-tight text-white">❄️ Snow</span>
            <p className="text-xs text-slate-400">Finanzas Multimoneda</p>
          </div>
          <span
            title={connected ? "SSE conectado en vivo" : "SSE reconectando"}
            className={`inline-flex items-center gap-1 rounded-full px-2 py-0.5 text-[10px] font-medium ${
              connected
                ? "bg-emerald-950 text-emerald-400 border border-emerald-800"
                : "bg-slate-800 text-slate-400"
            }`}
          >
            <Radio className="h-3 w-3" />
            {connected ? "Vivo" : "Off"}
          </span>
        </div>

        <nav className="flex-1 space-y-1">
          {NAV_ITEMS.map((item) => {
            const Icon = item.icon;
            const active = pathname === item.href;
            return (
              <Link
                key={item.href}
                href={item.href}
                className={`flex items-center gap-3 rounded-xl px-3 py-2.5 text-sm font-medium transition ${
                  active
                    ? "bg-sky-600/20 text-sky-400 border border-sky-500/30"
                    : "text-slate-300 hover:bg-slate-800/80 hover:text-white"
                }`}
              >
                <Icon className="h-4 w-4" />
                {item.label}
              </Link>
            );
          })}
        </nav>

        <div className="mt-6 border-t border-slate-800 pt-4">
          <div className="mb-3 px-2">
            <p className="text-sm font-medium text-white truncate">{user.name || user.email}</p>
            <p className="text-xs text-slate-400">Refugio: {user.default_currency}</p>
          </div>
          <button
            type="button"
            onClick={logout}
            className="flex w-full items-center gap-2 rounded-xl px-3 py-2 text-sm text-slate-400 hover:bg-slate-800 hover:text-rose-400"
          >
            <LogOut className="h-4 w-4" />
            Cerrar sesión
          </button>
        </div>
      </aside>

      {/* Main content */}
      <main className="flex-1 pb-24 md:pb-8 px-4 py-5 md:px-8 md:py-7 max-w-7xl w-full mx-auto">
        {children}
      </main>

      {/* Floating Quick Register Button (Mobile PWA & Desktop) */}
      <button
        type="button"
        onClick={() => setQuickOpen(true)}
        className="fixed bottom-20 right-4 md:bottom-6 md:right-6 z-40 flex items-center gap-2 rounded-full bg-sky-600 px-4 py-3 text-sm font-semibold text-white shadow-lg shadow-sky-900/50 hover:bg-sky-500 transition"
        aria-label="Registro rápido"
      >
        <Plus className="h-5 w-5" />
        <span className="hidden sm:inline">Registro rápido</span>
      </button>

      {/* Mobile Bottom Nav */}
      <nav className="fixed bottom-0 inset-x-0 z-30 flex md:hidden items-center justify-around border-t border-slate-800 bg-slate-900/95 backdrop-blur py-2">
        {NAV_ITEMS.slice(0, 5).map((item) => {
          const Icon = item.icon;
          const active = pathname === item.href;
          return (
            <Link
              key={item.href}
              href={item.href}
              className={`flex flex-col items-center gap-0.5 px-2 py-1 text-[11px] ${
                active ? "text-sky-400" : "text-slate-400"
              }`}
            >
              <Icon className="h-5 w-5" />
              <span>{item.label.split(" ")[0]}</span>
            </Link>
          );
        })}
      </nav>

      <QuickRegisterModal open={quickOpen} onClose={() => setQuickOpen(false)} />
    </div>
  );
}
