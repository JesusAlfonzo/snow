"use client";

import React, { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Flame, Plus, Trash2 } from "lucide-react";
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
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { api } from "@/lib/api";
import { formatMoney } from "@/lib/format";

export default function AccountsPage() {
  const queryClient = useQueryClient();

  const { data: accounts = [], isLoading: loadingAccounts } = useQuery({
    queryKey: ["accounts"],
    queryFn: api.listAccounts,
  });
  const { data: categories = [], isLoading: loadingCategories } = useQuery({
    queryKey: ["categories"],
    queryFn: api.listCategories,
  });

  const [accDialogOpen, setAccDialogOpen] = useState(false);
  const [accName, setAccName] = useState("");
  const [accType, setAccType] = useState("banco");
  const [accCurrency, setAccCurrency] = useState("USD");
  const [accInitial, setAccInitial] = useState("0");

  const [catDialogOpen, setCatDialogOpen] = useState(false);
  const [catName, setCatName] = useState("");
  const [catType, setCatType] = useState<"gasto" | "ingreso">("gasto");
  const [catAnt, setCatAnt] = useState(false);

  const createAccount = useMutation({
    mutationFn: api.createAccount,
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ["accounts"] });
      void queryClient.invalidateQueries({ queryKey: ["dashboard"] });
      toast.success("Cuenta creada correctamente");
      setAccName("");
      setAccInitial("0");
      setAccDialogOpen(false);
    },
    onError: (err: Error) => toast.error(err.message),
  });

  const deleteAccount = useMutation({
    mutationFn: api.deleteAccount,
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ["accounts"] });
      void queryClient.invalidateQueries({ queryKey: ["dashboard"] });
      toast.success("Cuenta eliminada");
    },
    onError: (err: Error) => toast.error(err.message),
  });

  const createCategory = useMutation({
    mutationFn: api.createCategory,
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ["categories"] });
      toast.success("Categoría creada correctamente");
      setCatName("");
      setCatAnt(false);
      setCatDialogOpen(false);
    },
    onError: (err: Error) => toast.error(err.message),
  });

  const deleteCategory = useMutation({
    mutationFn: api.deleteCategory,
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ["categories"] });
      toast.success("Categoría eliminada");
    },
    onError: (err: Error) => toast.error(err.message),
  });

  return (
    <AppShell>
      <div className="space-y-6">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div>
            <h1 className="text-2xl font-bold tracking-tight">Cuentas y Categorías</h1>
            <p className="text-sm text-muted-foreground">
              Administra tus cuentas multimoneda y clasifica tus movimientos.
            </p>
          </div>
          <div className="flex gap-2">
            <Button variant="outline" size="sm" onClick={() => setCatDialogOpen(true)}>
              <Plus className="h-4 w-4" />
              Nueva categoría
            </Button>
            <Button size="sm" onClick={() => setAccDialogOpen(true)}>
              <Plus className="h-4 w-4" />
              Nueva cuenta
            </Button>
          </div>
        </div>

        <Tabs defaultValue="accounts">
          <TabsList>
            <TabsTrigger value="accounts">Cuentas ({accounts.length})</TabsTrigger>
            <TabsTrigger value="categories">Categorías ({categories.length})</TabsTrigger>
          </TabsList>

          <TabsContent value="accounts">
            <Card>
              <CardHeader>
                <CardTitle>Tus Cuentas</CardTitle>
                <CardDescription>
                  Saldo actual calculado en PostgreSQL (saldo inicial + transacciones confirmadas).
                </CardDescription>
              </CardHeader>
              <CardContent>
                {loadingAccounts ? (
                  <div className="space-y-2">
                    <Skeleton className="h-10 w-full" />
                    <Skeleton className="h-10 w-full" />
                  </div>
                ) : accounts.length === 0 ? (
                  <p className="py-8 text-center text-sm text-muted-foreground">
                    Aún no has creado cuentas.
                  </p>
                ) : (
                  <Table>
                    <TableHeader>
                      <TableRow>
                        <TableHead>Nombre</TableHead>
                        <TableHead>Tipo</TableHead>
                        <TableHead>Moneda</TableHead>
                        <TableHead className="text-right">Saldo Inicial</TableHead>
                        <TableHead className="text-right">Saldo Actual</TableHead>
                        <TableHead className="w-12" />
                      </TableRow>
                    </TableHeader>
                    <TableBody>
                      {accounts.map((acc) => {
                        const isNeg = acc.current_balance.trim().startsWith("-");
                        return (
                          <TableRow key={acc.id}>
                            <TableCell className="font-medium">{acc.name}</TableCell>
                            <TableCell className="capitalize text-muted-foreground">
                              {acc.type.replace("_", " ")}
                            </TableCell>
                            <TableCell>
                              <Badge variant="secondary">{acc.currency_code}</Badge>
                            </TableCell>
                            <TableCell className="text-right font-mono tabular-nums text-muted-foreground">
                              {formatMoney(acc.initial_balance, acc.currency_code)}
                            </TableCell>
                            <TableCell
                              className={`text-right font-mono font-semibold tabular-nums ${
                                isNeg ? "text-rose-500" : "text-emerald-500"
                              }`}
                            >
                              {formatMoney(acc.current_balance, acc.currency_code)}
                            </TableCell>
                            <TableCell className="text-right">
                              <Button
                                variant="ghost"
                                size="icon"
                                onClick={() => deleteAccount.mutate(acc.id)}
                                className="text-muted-foreground hover:text-rose-500"
                                title="Eliminar cuenta"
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
          </TabsContent>

          <TabsContent value="categories">
            <Card>
              <CardHeader>
                <CardTitle>Categorías</CardTitle>
                <CardDescription>
                  Marca las categorías de gastos pequeños frecuentes como gastos hormiga.
                </CardDescription>
              </CardHeader>
              <CardContent>
                {loadingCategories ? (
                  <div className="space-y-2">
                    <Skeleton className="h-10 w-full" />
                    <Skeleton className="h-10 w-full" />
                  </div>
                ) : categories.length === 0 ? (
                  <p className="py-8 text-center text-sm text-muted-foreground">
                    Aún no has creado categorías.
                  </p>
                ) : (
                  <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 gap-3">
                    {categories.map((cat) => (
                      <div
                        key={cat.id}
                        className="flex items-center justify-between rounded-xl border border-border bg-background/60 px-3.5 py-3"
                      >
                        <div className="space-y-1">
                          <p className="text-sm font-medium">{cat.name}</p>
                          <div className="flex items-center gap-1.5">
                            <Badge variant={cat.type === "ingreso" ? "success" : "destructive"}>
                              {cat.type}
                            </Badge>
                            {cat.is_ant_expense && (
                              <Badge variant="warning">
                                <Flame className="h-3 w-3" />
                                Hormiga
                              </Badge>
                            )}
                          </div>
                        </div>
                        <Button
                          variant="ghost"
                          size="icon"
                          onClick={() => deleteCategory.mutate(cat.id)}
                          className="text-muted-foreground hover:text-rose-500"
                          title="Eliminar categoría"
                        >
                          <Trash2 className="h-4 w-4" />
                        </Button>
                      </div>
                    ))}
                  </div>
                )}
              </CardContent>
            </Card>
          </TabsContent>
        </Tabs>

        {/* Create Account Dialog */}
        <Dialog open={accDialogOpen} onOpenChange={setAccDialogOpen}>
          <DialogContent>
            <DialogHeader>
              <DialogTitle>Nueva Cuenta</DialogTitle>
              <DialogDescription>
                Agrega una cuenta bancaria, efectivo, tarjeta virtual o wallet.
              </DialogDescription>
            </DialogHeader>
            <form
              onSubmit={(e) => {
                e.preventDefault();
                createAccount.mutate({
                  name: accName,
                  type: accType,
                  currency_code: accCurrency,
                  initial_balance: accInitial.trim().replace(",", ".") || "0",
                });
              }}
              className="space-y-3.5"
            >
              <div className="space-y-1.5">
                <Label htmlFor="acc-name">Nombre</Label>
                <Input
                  id="acc-name"
                  placeholder="Ej. Zelle, Banesco, Efectivo"
                  value={accName}
                  onChange={(e) => setAccName(e.target.value)}
                  required
                />
              </div>
              <div className="grid grid-cols-2 gap-3">
                <div className="space-y-1.5">
                  <Label htmlFor="acc-type">Tipo</Label>
                  <Select id="acc-type" value={accType} onChange={(e) => setAccType(e.target.value)}>
                    <option value="banco">Banco</option>
                    <option value="efectivo">Efectivo</option>
                    <option value="tarjeta_virtual">Tarjeta virtual</option>
                    <option value="wallet">Wallet</option>
                  </Select>
                </div>
                <div className="space-y-1.5">
                  <Label htmlFor="acc-curr">Moneda</Label>
                  <Select
                    id="acc-curr"
                    value={accCurrency}
                    onChange={(e) => setAccCurrency(e.target.value)}
                  >
                    <option value="USD">USD</option>
                    <option value="VES">VES</option>
                    <option value="EUR">EUR</option>
                    <option value="USDT">USDT</option>
                  </Select>
                </div>
              </div>
              <div className="space-y-1.5">
                <Label htmlFor="acc-init">Saldo inicial</Label>
                <Input
                  id="acc-init"
                  type="text"
                  inputMode="decimal"
                  value={accInitial}
                  onChange={(e) => setAccInitial(e.target.value)}
                  className="font-mono tabular-nums"
                />
              </div>
              <Button type="submit" disabled={createAccount.isPending} className="w-full">
                {createAccount.isPending ? "Creando..." : "Crear cuenta"}
              </Button>
            </form>
          </DialogContent>
        </Dialog>

        {/* Create Category Dialog */}
        <Dialog open={catDialogOpen} onOpenChange={setCatDialogOpen}>
          <DialogContent>
            <DialogHeader>
              <DialogTitle>Nueva Categoría</DialogTitle>
              <DialogDescription>
                Clasifica tus ingresos y gastos para los reportes del Dashboard.
              </DialogDescription>
            </DialogHeader>
            <form
              onSubmit={(e) => {
                e.preventDefault();
                createCategory.mutate({
                  name: catName,
                  type: catType,
                  is_ant_expense: catType === "gasto" ? catAnt : false,
                });
              }}
              className="space-y-3.5"
            >
              <div className="space-y-1.5">
                <Label htmlFor="cat-name">Nombre</Label>
                <Input
                  id="cat-name"
                  placeholder="Ej. Café, Supermercado, Salario"
                  value={catName}
                  onChange={(e) => setCatName(e.target.value)}
                  required
                />
              </div>
              <div className="space-y-1.5">
                <Label htmlFor="cat-type">Tipo</Label>
                <Select
                  id="cat-type"
                  value={catType}
                  onChange={(e) => setCatType(e.target.value as "gasto" | "ingreso")}
                >
                  <option value="gasto">Gasto</option>
                  <option value="ingreso">Ingreso</option>
                </Select>
              </div>
              {catType === "gasto" && (
                <div className="flex items-center justify-between rounded-xl border border-border px-3 py-2.5">
                  <div>
                    <p className="text-sm font-medium">Gasto hormiga</p>
                    <p className="text-xs text-muted-foreground">
                      Destacar en el gráfico de gastos hormiga
                    </p>
                  </div>
                  <Switch checked={catAnt} onCheckedChange={setCatAnt} />
                </div>
              )}
              <Button type="submit" disabled={createCategory.isPending} className="w-full">
                {createCategory.isPending ? "Creando..." : "Crear categoría"}
              </Button>
            </form>
          </DialogContent>
        </Dialog>
      </div>
    </AppShell>
  );
}
