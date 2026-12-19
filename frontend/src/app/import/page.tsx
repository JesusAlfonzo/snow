"use client";

import React, { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import * as XLSX from "xlsx";
import { CheckCircle2, FileUp, Save, Trash2 } from "lucide-react";
import { toast } from "sonner";
import { AppShell } from "@/components/AppShell";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Select } from "@/components/ui/select";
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
import type { CSVImportRowInput, CSVTemplate } from "@/lib/types";

function parseDelimitedText(text: string, delimiter: string): string[][] {
  return text
    .split(/\r?\n/)
    .map((line) => line.trim())
    .filter((line) => line.length > 0)
    .map((line) => line.split(delimiter).map((cell) => cell.trim().replace(/^"|"$/g, "")));
}

export default function ImportPage() {
  const queryClient = useQueryClient();
  const { data: accounts = [] } = useQuery({ queryKey: ["accounts"], queryFn: api.listAccounts });
  const { data: templates = [] } = useQuery({
    queryKey: ["csv-templates"],
    queryFn: api.listCSVTemplates,
  });

  const [step, setStep] = useState<string>("step1");
  const [rawText, setRawText] = useState<string | null>(null);
  const [isExcel, setIsExcel] = useState(false);
  const [headers, setHeaders] = useState<string[]>([]);
  const [rows, setRows] = useState<string[][]>([]);
  const [fileName, setFileName] = useState("");

  const [delimiter, setDelimiter] = useState(",");
  const [dateFormat, setDateFormat] = useState("DD/MM/YYYY");
  const [accountId, setAccountId] = useState("");
  const [dateCol, setDateCol] = useState("");
  const [amountCol, setAmountCol] = useState("");
  const [descCol, setDescCol] = useState("");
  const [templateName, setTemplateName] = useState("");

  const importMutation = useMutation({
    mutationFn: api.importCSV,
    onSuccess: (res) => {
      void queryClient.invalidateQueries({ queryKey: ["dashboard"] });
      void queryClient.invalidateQueries({ queryKey: ["accounts"] });
      void queryClient.invalidateQueries({ queryKey: ["transactions"] });
      toast.success(
        `Importación completada: ${res.imported} importadas, ${res.skipped_duplicates} duplicados omitidos.`
      );
    },
    onError: (err: Error) => toast.error(err.message),
  });

  const saveTemplateMutation = useMutation({
    mutationFn: api.createCSVTemplate,
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ["csv-templates"] });
      setTemplateName("");
      toast.success("Plantilla CSV guardada correctamente");
    },
    onError: (err: Error) => toast.error(err.message),
  });

  const deleteTemplateMutation = useMutation({
    mutationFn: api.deleteCSVTemplate,
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ["csv-templates"] });
      toast.success("Plantilla eliminada");
    },
    onError: (err: Error) => toast.error(err.message),
  });

  const applyParsedMatrix = (matrix: string[][]) => {
    if (matrix.length < 2) {
      toast.error("El archivo debe contener al menos encabezados y una fila de datos.");
      return;
    }
    const hdrs = matrix[0];
    setHeaders(hdrs);
    setRows(matrix.slice(1));
    setDateCol(hdrs[0] ?? "");
    setAmountCol(hdrs[1] ?? "");
    setDescCol(hdrs[2] ?? hdrs[0] ?? "");
  };

  const handleFileChange = async (e: React.ChangeEvent<HTMLInputElement>) => {
    const file = e.target.files?.[0];
    if (!file) return;
    setFileName(file.name);

    if (file.name.toLowerCase().endsWith(".xlsx") || file.name.toLowerCase().endsWith(".xls")) {
      const buffer = await file.arrayBuffer();
      const wb = XLSX.read(buffer, { type: "array" });
      const firstSheet = wb.Sheets[wb.SheetNames[0]];
      const matrix = XLSX.utils.sheet_to_json<string[]>(firstSheet, {
        header: 1,
        raw: false,
      });
      setIsExcel(true);
      setRawText(null);
      applyParsedMatrix(matrix.map((r) => r.map((c) => String(c ?? "").trim())));
    } else {
      const text = await file.text();
      setIsExcel(false);
      setRawText(text);
      applyParsedMatrix(parseDelimitedText(text, delimiter));
    }
    toast.info(`Archivo "${file.name}" cargado para vista previa`);
  };

  const handleDelimiterChange = (newDelim: string) => {
    setDelimiter(newDelim);
    if (!isExcel && rawText) {
      applyParsedMatrix(parseDelimitedText(rawText, newDelim));
    }
  };

  const applyTemplate = (tpl: CSVTemplate) => {
    setDateFormat(tpl.date_format);
    if (tpl.default_account_id) setAccountId(tpl.default_account_id);
    if (!isExcel && rawText && tpl.delimiter !== delimiter) {
      setDelimiter(tpl.delimiter);
      applyParsedMatrix(parseDelimitedText(rawText, tpl.delimiter));
    } else {
      setDelimiter(tpl.delimiter);
    }
    try {
      const mapping = JSON.parse(atob(tpl.column_mapping)) as Record<string, string>;
      if (mapping.date) setDateCol(mapping.date);
      if (mapping.amount) setAmountCol(mapping.amount);
      if (mapping.description) setDescCol(mapping.description);
    } catch {
      try {
        const mapping = JSON.parse(tpl.column_mapping) as Record<string, string>;
        if (mapping.date) setDateCol(mapping.date);
        if (mapping.amount) setAmountCol(mapping.amount);
        if (mapping.description) setDescCol(mapping.description);
      } catch {
        // Ignore non-JSON mapping
      }
    }
    toast.success(`Plantilla "${tpl.name}" aplicada`);
  };

  const handleImport = () => {
    if (!accountId) {
      toast.error("Selecciona una cuenta destino para importar.");
      return;
    }
    const dateIdx = headers.indexOf(dateCol);
    const amountIdx = headers.indexOf(amountCol);
    const descIdx = headers.indexOf(descCol);
    if (dateIdx < 0 || amountIdx < 0) {
      toast.error("Mapea al menos las columnas de Fecha y Monto.");
      return;
    }

    const mappedRows: CSVImportRowInput[] = rows
      .filter((r) => (r[dateIdx] ?? "").trim() !== "" && (r[amountIdx] ?? "").trim() !== "")
      .map((r) => ({
        date: r[dateIdx] ?? "",
        amount: r[amountIdx] ?? "",
        description: descIdx >= 0 ? r[descIdx] ?? "" : "",
      }));

    importMutation.mutate({
      account_id: accountId,
      date_format: dateFormat,
      rows: mappedRows,
    });
  };

  const previewRows = rows.slice(0, 5);

  return (
    <AppShell>
      <div className="space-y-6">
        <div>
          <h1 className="text-2xl font-bold tracking-tight">Importador CSV / Excel</h1>
          <p className="text-sm text-muted-foreground">
            Sube tu estado de cuenta, verifica las primeras 5 filas, mapea columnas e importa de forma atómica (ACID).
          </p>
        </div>

        {templates.length > 0 && (
          <Card>
            <CardHeader className="pb-3">
              <CardTitle className="text-sm">Plantillas guardadas (csv_templates)</CardTitle>
              <CardDescription>Haz clic en una plantilla para cargar su mapeo.</CardDescription>
            </CardHeader>
            <CardContent className="flex flex-wrap gap-2">
              {templates.map((tpl) => (
                <div
                  key={tpl.id}
                  className="inline-flex items-center gap-2 rounded-lg border border-border bg-background px-3 py-1.5 text-xs"
                >
                  <button
                    type="button"
                    onClick={() => applyTemplate(tpl)}
                    className="font-medium text-primary hover:underline"
                  >
                    {tpl.name}
                  </button>
                  <Badge variant="secondary">{tpl.date_format}</Badge>
                  <button
                    type="button"
                    onClick={() => deleteTemplateMutation.mutate(tpl.id)}
                    className="text-muted-foreground hover:text-rose-500"
                    title="Eliminar plantilla"
                  >
                    <Trash2 className="h-3.5 w-3.5" />
                  </button>
                </div>
              ))}
            </CardContent>
          </Card>
        )}

        <Tabs value={step} onValueChange={(v) => setStep(String(v))}>
          <TabsList className="grid w-full max-w-md grid-cols-2">
            <TabsTrigger value="step1">1. Subir y Vista Previa</TabsTrigger>
            <TabsTrigger value="step2" disabled={headers.length === 0}>
              2. Mapeo e Importación
            </TabsTrigger>
          </TabsList>

          <TabsContent value="step1">
            <Card>
              <CardHeader>
                <div className="flex flex-wrap items-center justify-between gap-4">
                  <div>
                    <CardTitle>Subir archivo CSV o Excel</CardTitle>
                    <CardDescription>
                      Soporta .csv, .xlsx y .xls. Montos negativos = gasto, positivos = ingreso.
                    </CardDescription>
                  </div>
                  <label className="inline-flex h-9 cursor-pointer items-center gap-2 rounded-lg bg-primary px-4 text-sm font-medium text-primary-foreground shadow-sm hover:bg-primary/90">
                    <FileUp className="h-4 w-4" />
                    {fileName || "Seleccionar archivo"}
                    <input
                      type="file"
                      accept=".csv,.xlsx,.xls,text/csv"
                      onChange={(e) => void handleFileChange(e)}
                      className="hidden"
                    />
                  </label>
                </div>
              </CardHeader>

              <CardContent className="space-y-4">
                {previewRows.length === 0 ? (
                  <div className="rounded-xl border border-dashed border-border py-12 text-center text-sm text-muted-foreground">
                    Selecciona un archivo para previsualizar las primeras 5 filas.
                  </div>
                ) : (
                  <>
                    <div className="rounded-xl border border-border overflow-hidden">
                      <Table>
                        <TableHeader>
                          <TableRow>
                            {headers.map((h, i) => (
                              <TableHead key={`${h}-${i}`}>{h || `Col ${i + 1}`}</TableHead>
                            ))}
                          </TableRow>
                        </TableHeader>
                        <TableBody>
                          {previewRows.map((row, rIdx) => (
                            <TableRow key={rIdx}>
                              {headers.map((_, cIdx) => (
                                <TableCell key={cIdx} className="font-mono text-xs tabular-nums">
                                  {row[cIdx] ?? ""}
                                </TableCell>
                              ))}
                            </TableRow>
                          ))}
                        </TableBody>
                      </Table>
                    </div>
                    <div className="flex items-center justify-between">
                      <p className="text-xs text-muted-foreground">
                        Vista previa de {previewRows.length} de {rows.length} filas detectadas.
                      </p>
                      <Button onClick={() => setStep("step2")}>
                        Continuar al paso 2
                      </Button>
                    </div>
                  </>
                )}
              </CardContent>
            </Card>
          </TabsContent>

          <TabsContent value="step2">
            <Card>
              <CardHeader>
                <CardTitle>Configuración y Mapeo de Columnas</CardTitle>
                <CardDescription>
                  Asigna la cuenta, el formato de fecha y las columnas correspondientes.
                </CardDescription>
              </CardHeader>
              <CardContent className="space-y-5">
                <div className="grid grid-cols-1 sm:grid-cols-3 gap-4">
                  <div className="space-y-1.5">
                    <Label>Cuenta destino</Label>
                    <Select value={accountId} onChange={(e) => setAccountId(e.target.value)}>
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

                  <div className="space-y-1.5">
                    <Label>Formato de fecha</Label>
                    <Select value={dateFormat} onChange={(e) => setDateFormat(e.target.value)}>
                      <option value="DD/MM/YYYY">DD/MM/YYYY (por defecto)</option>
                      <option value="YYYY-MM-DD">YYYY-MM-DD</option>
                      <option value="MM/DD/YYYY">MM/DD/YYYY</option>
                      <option value="DD-MM-YYYY">DD-MM-YYYY</option>
                    </Select>
                  </div>

                  {!isExcel && (
                    <div className="space-y-1.5">
                      <Label>Separador CSV</Label>
                      <Select
                        value={delimiter}
                        onChange={(e) => handleDelimiterChange(e.target.value)}
                      >
                        <option value=",">Coma (,)</option>
                        <option value=";">Punto y coma (;)</option>
                      </Select>
                    </div>
                  )}
                </div>

                <div className="grid grid-cols-1 sm:grid-cols-3 gap-4">
                  <div className="space-y-1.5">
                    <Label>Columna Fecha</Label>
                    <Select value={dateCol} onChange={(e) => setDateCol(e.target.value)}>
                      {headers.map((h) => (
                        <option key={h} value={h}>
                          {h}
                        </option>
                      ))}
                    </Select>
                  </div>
                  <div className="space-y-1.5">
                    <Label>Columna Monto</Label>
                    <Select value={amountCol} onChange={(e) => setAmountCol(e.target.value)}>
                      {headers.map((h) => (
                        <option key={h} value={h}>
                          {h}
                        </option>
                      ))}
                    </Select>
                  </div>
                  <div className="space-y-1.5">
                    <Label>Columna Descripción</Label>
                    <Select value={descCol} onChange={(e) => setDescCol(e.target.value)}>
                      {headers.map((h) => (
                        <option key={h} value={h}>
                          {h}
                        </option>
                      ))}
                    </Select>
                  </div>
                </div>

                <div className="flex flex-wrap items-center gap-3 border-t border-border pt-4">
                  <Input
                    placeholder="Nombre para guardar como plantilla (ej. Banesco CSV)"
                    value={templateName}
                    onChange={(e) => setTemplateName(e.target.value)}
                    className="flex-1 min-w-[220px]"
                  />
                  <Button
                    type="button"
                    variant="outline"
                    disabled={!templateName.trim() || saveTemplateMutation.isPending}
                    onClick={() =>
                      saveTemplateMutation.mutate({
                        name: templateName.trim(),
                        default_account_id: accountId || null,
                        date_format: dateFormat,
                        delimiter,
                        column_mapping: {
                          date: dateCol,
                          amount: amountCol,
                          description: descCol,
                        },
                      })
                    }
                  >
                    <Save className="h-4 w-4" />
                    Guardar plantilla
                  </Button>
                  <Button
                    type="button"
                    variant="success"
                    disabled={importMutation.isPending}
                    onClick={handleImport}
                  >
                    <CheckCircle2 className="h-4 w-4" />
                    {importMutation.isPending ? "Importando..." : `Importar ${rows.length} filas`}
                  </Button>
                </div>
              </CardContent>
            </Card>
          </TabsContent>
        </Tabs>
      </div>
    </AppShell>
  );
}
