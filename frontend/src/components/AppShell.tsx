"use client";

import React, { useEffect, useState } from "react";
import Link from "next/link";
import { usePathname, useRouter } from "next/navigation";
import { useTheme } from "next-themes";
import {
  ArrowLeftRight,
  BarChart3,
  CreditCard,
  FileSpreadsheet,
  HandCoins,
  LayoutDashboard,
  LogOut,
  Menu,
  Moon,
  PieChart,
  Plus,
  Radio,
  Repeat,
  Settings,
  Snowflake,
  Sun,
  TrendingUp,
  WalletCards,
} from "lucide-react";
import { useAuth } from "@/hooks/useAuth";
import { useSSE } from "@/hooks/useSSE";
import { cn } from "@/lib/utils";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Separator } from "@/components/ui/separator";
import { Sheet, SheetContent, SheetDescription, SheetHeader, SheetTitle } from "@/components/ui/sheet";
import { Skeleton } from "@/components/ui/skeleton";
import { QuickRegisterModal } from "./QuickRegisterModal";

const ALL_NAV_ITEMS = [
  { href: "/", label: "Dashboard", shortLabel: "Inicio", icon: LayoutDashboard },
  { href: "/accounts", label: "Cuentas", shortLabel: "Cuentas", icon: CreditCard },
  { href: "/transactions", label: "Transacciones", shortLabel: "Movs", icon: ArrowLeftRight },
  { href: "/debts", label: "Deudas", shortLabel: "Deudas", icon: HandCoins },
  { href: "/cards", label: "Tarjetas", shortLabel: "Tarjetas", icon: WalletCards },
  { href: "/budgets", label: "Presupuestos", shortLabel: "Presup.", icon: PieChart },
  { href: "/investments", label: "Inversiones", shortLabel: "Invertir", icon: TrendingUp },
  { href: "/reports", label: "Reportes (P&L)", shortLabel: "Reportes", icon: BarChart3 },
  { href: "/subscriptions", label: "Suscripciones", shortLabel: "Suscrip.", icon: Repeat },
  { href: "/import", label: "Importar CSV", shortLabel: "CSV", icon: FileSpreadsheet },
  { href: "/settings", label: "Ajustes / Telegram", shortLabel: "Ajustes", icon: Settings },
];

export function AppShell({ children }: { children: React.ReactNode }) {
  const { user, token, loading, logout } = useAuth();
  const { connected } = useSSE(token);
  const { theme, setTheme } = useTheme();
  const pathname = usePathname();
  const router = useRouter();

  const [mounted, setMounted] = useState(false);
  const [quickOpen, setQuickOpen] = useState(false);
  const [mobileMenuOpen, setMobileMenuOpen] = useState(false);

  useEffect(() => {
    setMounted(true);
  }, []);

  useEffect(() => {
    if (!loading && !user) {
      router.replace("/login");
    }
  }, [loading, user, router]);

  if (loading || !user) {
    return (
      <div className="flex min-h-screen items-center justify-center bg-background p-6">
        <div className="w-full max-w-md space-y-4">
          <Skeleton className="h-8 w-40" />
          <Skeleton className="h-32 w-full" />
          <Skeleton className="h-32 w-full" />
        </div>
      </div>
    );
  }

  const isDark = mounted ? theme !== "light" : true;
  const toggleTheme = () => setTheme(isDark ? "light" : "dark");

  const mobileLeft = ALL_NAV_ITEMS.slice(0, 2);
  const mobileRight = ALL_NAV_ITEMS.slice(2, 4);
  const secondaryMobileItems = ALL_NAV_ITEMS.slice(4);

  return (
    <div className="min-h-screen bg-background text-foreground flex flex-col md:flex-row">
      {/* Desktop Fixed Sidebar */}
      <aside className="hidden md:flex md:w-64 md:flex-col md:fixed md:inset-y-0 border-r border-border bg-card/70 backdrop-blur p-4 z-30">
        <div className="mb-5 flex items-center justify-between px-2">
          <Link href="/" className="flex items-center gap-2.5">
            <div className="flex h-8 w-8 items-center justify-center rounded-lg bg-primary/15 text-primary">
              <Snowflake className="h-4 w-4" />
            </div>
            <div>
              <span className="text-base font-bold tracking-tight">Snow</span>
              <p className="text-[11px] text-muted-foreground leading-none">Finanzas Multimoneda</p>
            </div>
          </Link>
          <Badge variant={connected ? "success" : "secondary"} className="px-2 py-0.5 text-[10px]">
            <Radio className="h-2.5 w-2.5" />
            {connected ? "Vivo" : "Off"}
          </Badge>
        </div>

        <Button
          onClick={() => setQuickOpen(true)}
          className="mb-4 w-full justify-center shadow-sm"
          size="sm"
        >
          <Plus className="h-4 w-4" />
          Registro rápido
        </Button>

        <nav className="flex-1 space-y-1 overflow-y-auto">
          {ALL_NAV_ITEMS.map((item) => {
            const Icon = item.icon;
            const active = pathname === item.href;
            return (
              <Link
                key={item.href}
                href={item.href}
                className={cn(
                  "flex items-center gap-3 rounded-xl px-3 py-2 text-sm font-medium transition-colors",
                  active
                    ? "bg-primary/15 text-primary"
                    : "text-muted-foreground hover:bg-accent hover:text-foreground"
                )}
              >
                <Icon className="h-4 w-4 shrink-0" />
                <span className="truncate">{item.label}</span>
              </Link>
            );
          })}
        </nav>

        <Separator className="my-4" />

        <div className="space-y-2">
          <div className="flex items-center justify-between px-2">
            <div className="min-w-0">
              <p className="text-sm font-medium truncate">{user.name || user.email}</p>
              <p className="text-[11px] text-muted-foreground">Refugio: {user.default_currency}</p>
            </div>
            <Button
              type="button"
              variant="ghost"
              size="icon"
              onClick={toggleTheme}
              aria-label="Cambiar tema"
              title={isDark ? "Cambiar a modo claro" : "Cambiar a modo oscuro"}
            >
              {isDark ? <Sun className="h-4 w-4" /> : <Moon className="h-4 w-4" />}
            </Button>
          </div>
          <Button
            type="button"
            variant="ghost"
            size="sm"
            onClick={logout}
            className="w-full justify-start text-muted-foreground hover:text-rose-500"
          >
            <LogOut className="h-4 w-4" />
            Cerrar sesión
          </Button>
        </div>
      </aside>

      {/* Mobile Top Header */}
      <header className="sticky top-0 z-30 flex md:hidden items-center justify-between border-b border-border bg-card/90 backdrop-blur px-4 py-3">
        <Link href="/" className="flex items-center gap-2">
          <div className="flex h-7 w-7 items-center justify-center rounded-lg bg-primary/15 text-primary">
            <Snowflake className="h-4 w-4" />
          </div>
          <span className="text-base font-bold tracking-tight">Snow</span>
        </Link>

        <div className="flex items-center gap-2">
          <Badge variant={connected ? "success" : "secondary"} className="px-2 py-0.5 text-[10px]">
            <Radio className="h-2.5 w-2.5" />
            {connected ? "Vivo" : "Off"}
          </Badge>
          <Button
            type="button"
            variant="ghost"
            size="icon"
            onClick={() => setMobileMenuOpen(true)}
            aria-label="Abrir menú"
          >
            <Menu className="h-5 w-5" />
          </Button>
        </div>
      </header>

      {/* Main Content */}
      <main className="flex-1 md:pl-64 pb-24 md:pb-8">
        <div className="mx-auto w-full max-w-7xl px-4 py-5 md:px-8 md:py-7">{children}</div>
      </main>

      {/* Mobile Bottom Tab Bar with Centered Quick Register (+) */}
      <nav className="fixed bottom-0 inset-x-0 z-30 flex md:hidden items-center justify-around border-t border-border bg-card/95 backdrop-blur px-2 py-1.5">
        {mobileLeft.map((item) => {
          const Icon = item.icon;
          const active = pathname === item.href;
          return (
            <Link
              key={item.href}
              href={item.href}
              className={cn(
                "flex flex-col items-center gap-0.5 rounded-lg px-3 py-1 text-[11px] font-medium transition-colors",
                active ? "text-primary" : "text-muted-foreground"
              )}
            >
              <Icon className="h-5 w-5" />
              <span>{item.shortLabel}</span>
            </Link>
          );
        })}

        <button
          type="button"
          onClick={() => setQuickOpen(true)}
          aria-label="Registro rápido"
          className="-mt-5 flex h-12 w-12 items-center justify-center rounded-full bg-primary text-primary-foreground shadow-lg shadow-primary/30 ring-4 ring-background transition-transform active:scale-95"
        >
          <Plus className="h-6 w-6" />
        </button>

        {mobileRight.map((item) => {
          const Icon = item.icon;
          const active = pathname === item.href;
          return (
            <Link
              key={item.href}
              href={item.href}
              className={cn(
                "flex flex-col items-center gap-0.5 rounded-lg px-3 py-1 text-[11px] font-medium transition-colors",
                active ? "text-primary" : "text-muted-foreground"
              )}
            >
              <Icon className="h-5 w-5" />
              <span>{item.shortLabel}</span>
            </Link>
          );
        })}
      </nav>

      {/* Mobile Secondary Menu Sheet */}
      <Sheet open={mobileMenuOpen} onOpenChange={setMobileMenuOpen}>
        <SheetContent side="right">
          <SheetHeader>
            <SheetTitle>Menú de Snow</SheetTitle>
            <SheetDescription>
              {user.name || user.email} · Refugio {user.default_currency}
            </SheetDescription>
          </SheetHeader>

          <div className="space-y-1">
            {secondaryMobileItems.map((item) => {
              const Icon = item.icon;
              const active = pathname === item.href;
              return (
                <Link
                  key={item.href}
                  href={item.href}
                  onClick={() => setMobileMenuOpen(false)}
                  className={cn(
                    "flex items-center gap-3 rounded-xl px-3 py-2.5 text-sm font-medium transition-colors",
                    active
                      ? "bg-primary/15 text-primary"
                      : "text-muted-foreground hover:bg-accent hover:text-foreground"
                  )}
                >
                  <Icon className="h-4 w-4" />
                  {item.label}
                </Link>
              );
            })}
          </div>

          <Separator className="my-4" />

          <div className="space-y-2">
            <Button
              type="button"
              variant="outline"
              className="w-full justify-start"
              onClick={toggleTheme}
            >
              {isDark ? <Sun className="h-4 w-4" /> : <Moon className="h-4 w-4" />}
              {isDark ? "Cambiar a tema claro" : "Cambiar a tema oscuro"}
            </Button>
            <Button
              type="button"
              variant="ghost"
              className="w-full justify-start text-rose-500 hover:text-rose-500"
              onClick={() => {
                setMobileMenuOpen(false);
                logout();
              }}
            >
              <LogOut className="h-4 w-4" />
              Cerrar sesión
            </Button>
          </div>
        </SheetContent>
      </Sheet>

      <QuickRegisterModal open={quickOpen} onOpenChange={setQuickOpen} />
    </div>
  );
}
