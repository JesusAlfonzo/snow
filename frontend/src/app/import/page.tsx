"use client";

import React, { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import * as XLSX from "xlsx";
import { CheckCircle2, FileUp, Save, Trash2 } from "lucide-react";
import { AppShell } from "@/components/AppShell";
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

  // Step 1 state
  const [rawText, setRawText] = useState<string | null>(null);
  const [isExcel, setIsExcel] = useState(false);
  const [headers, setHeaders] = useState<string[]>([]);
  const [rows, setRows] = useState<string[][]>([]);
  const [fileName, setFileName] = useState("");

  // Step 2 state
  const [delimiter, setDelimiter] = useState(",");
  const [dateFormat, setDateFormat] = useState("DD/MM/YYYY");
  const [accountId, setAccountId] = useState("");
  const [dateCol, setDateCol] = useState("");
  const [amountCol, setAmountCol] = useState("");
  const [descCol, setDescCol] = useState("");
  const [templateName, setTemplateName] = useState("");

  const [statusMsg, setStatusMsg] = useState<string | null>(null);
  const [errorMsg, setErrorMsg] = useState<string | null>(null);

  const importMutation = useMutation({
    mutationFn: api.importCSV,
    onSuccess: (res) => {
      void queryClient.invalidateQueries({ queryKey: ["dashboard"] });
      void queryClient.invalidateQueries({ queryKey: ["accounts"] });
      void queryClient.invalidateQueries({ queryKey: ["transactions"] });
      setStatusMsg(
        `Importación completada: ${res.imported} transacciones importadas, ${res.skipped_duplicates} duplicados omitidos.`
      );
      setErrorMsg(null);
    },
    onError: (err: Error) => {
      setErrorMsg(err.message);
      setStatusMsg(null);
    },
  });

  const saveTemplateMutation = useMutation({
    mutationFn: api.createCSVTemplate,
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ["csv-templates"] });
      setTemplateName("");
      setStatusMsg("Plantilla CSV guardada correctamente.");
      setErrorMsg(null);
    },
    onError: (err: Error) => setErrorMsg(err.message),
  });

  const deleteTemplateMutation = useMutation({
    mutationFn: api.deleteCSVTemplate,
    onSuccess: () => void queryClient.invalidateQueries({ queryKey: ["csv-templates"] }),
  });

  const applyParsedMatrix = (matrix: string[][]) => {
    if (matrix.length < 2) {
      setErrorMsg("El archivo debe contener al menos una fila de encabezados y una fila de datos.");
      return;
    }
    const hdrs = matrix[0];
    setHeaders(hdrs);
    setRows(matrix.slice(1));
    setDateCol(hdrs[0] ?? "");
    setAmountCol(hdrs[1] ?? "");
    setDescCol(hdrs[2] ?? hdrs[0] ?? "");
    setErrorMsg(null);
    setStatusMsg(null);
  };

  const handleFileChange = async (e: React.ChangeEvent<HTMLInputElement>) => {
    const file = e.target.files?.[0];
    if (!file) return;
    setFileName(file.name);
    setErrorMsg(null);
    setStatusMsg(null);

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
  };

  const handleImport = () => {
    setErrorMsg(null);
    setStatusMsg(null);
    if (!accountId) {
      setErrorMsg("Selecciona una cuenta destino para importar.");
      return;
    }
    const dateIdx = headers.indexOf(dateCol);
    const amountIdx = headers.indexOf(amountCol);
    const descIdx = headers.indexOf(descCol);
    if (dateIdx < 0 || amountIdx < 0) {
      setErrorMsg("Mapea al menos las columnas de Fecha y Monto.");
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
          <h1 className="text-2xl font-bold text-white">Importador CSV / Excel</h1>
          <p className="text-sm text-slate-400">
            Paso 1: sube tu estado de cuenta y revisa las primeras 5 filas. Paso 2: mapea columnas e importa dentro de una transacción ACID.
          </p>
        </div>

        {/* Saved Templates */}
        {templates.length > 0 && (
          <div className="rounded-2xl border border-slate-800 bg-slate-900/70 p-4">
            <h2 className="text-xs font-semibold uppercase tracking-wide text-slate-400 mb-2">
              Plantillas guardadas (csv_templates)
            </h2>
            <div className="flex flex-wrap gap-2">
              {templates.map((tpl) => (
                <div
                  key={tpl.id}
                  className="inline-flex items-center gap-2 rounded-xl border border-slate-700 bg-slate-950 px-3 py-1.5 text-xs"
                >
                  <button
                    type="button"
                    onClick={() => applyTemplate(tpl)}
                    className="font-medium text-sky-400 hover:underline"
                  >
                    {tpl.name} ({tpl.date_format})
                  </button>
                  <button
                    type="button"
                    onClick={() => deleteTemplateMutation.mutate(tpl.id)}
                    className="text-slate-500 hover:text-rose-400"
                    title="Eliminar plantilla"
                  >
                    <Trash2 className="h-3.5 w-3.5" />
                  </button>
                </div>
              ))}
            </div>
          </div>
        )}

        {/* Step 1: File Upload */}
        <div className="rounded-2xl border border-slate-800 bg-slate-900/70 p-5 space-y-4">
          <div className="flex flex-wrap items-center justify-between gap-4">
            <div>
              <h2 className="text-base font-semibold text-white">Paso 1 — Subir archivo CSV o Excel</h2>
              <p className="text-xs text-slate-400">
                Soporta .csv, .xlsx y .xls. Montos negativos se registran como gasto y positivos como ingreso.
              </p>
            </div>
            <label className="inline-flex cursor-pointer items-center gap-2 rounded-xl bg-sky-600 px-4 py-2 text-sm font-semibold text-white hover:bg-sky-500">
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

          {previewRows.length > 0 && (
            <div className="overflow-x-auto rounded-xl border border-slate-800">
              <table className="min-w-full text-left text-xs">
                <thead className="bg-slate-950 text-slate-400">
                  <tr>
                    {headers.map((h, i) => (
                      <th key={`${h}-${i}`} className="px-3 py-2 font-semibold">
                        {h || `Col ${i + 1}`}
                      </th>
                    ))}
                  </tr>
                </thead>
                <tbody className="divide-y divide-slate-800">
                  {previewRows.map((row, rIdx) => (
                    <tr key={rIdx} className="bg-slate-900/40">
                      {headers.map((_, cIdx) => (
                        <td key={cIdx} className="px-3 py-2 text-slate-200 font-mono">
                          {row[cIdx] ?? ""}
                        </td>
                      ))}
                    </tr>
                  ))}
                </tbody>
              </table>
              <p className="bg-slate-950 px-3 py-1.5 text-[11px] text-slate-500">
                Mostrando vista previa de {previewRows.length} de {rows.length} filas detectadas.
              </p>
            </div>
          )}
        </div>

        {/* Step 2: Column Mapping & Import */}
        {headers.length > 0 && (
          <div className="rounded-2xl border border-slate-800 bg-slate-900/70 p-5 space-y-4">
            <h2 className="text-base font-semibold text-white">Paso 2 — Configuración y mapeo de columnas</h2>

            <div className="grid grid-cols-1 sm:grid-cols-3 gap-3">
              <div>
                <label className="block text-xs text-slate-400 mb-1">Cuenta destino</label>
                <select
                  value={accountId}
                  onChange={(e) => setAccountId(e.target.value)}
                  className="w-full rounded-xl bg-slate-950 border border-slate-700 px-3 py-2 text-sm text-white"
                >
                  <option value="">Seleccionar cuenta...</option>
                  {accounts
                    .filter((a) => a.is_active)
                    .map((acc) => (
                      <option key={acc.id} value={acc.id}>
                        {acc.name} ({acc.currency_code})
                      </option>
                    ))}
                </select>
              </div>

              <div>
                <label className="block text-xs text-slate-400 mb-1">Formato de fecha</label>
                <select
                  value={dateFormat}
                  onChange={(e) => setDateFormat(e.target.value)}
                  className="w-full rounded-xl bg-slate-950 border border-slate-700 px-3 py-2 text-sm text-white"
                >
                  <option value="DD/MM/YYYY">DD/MM/YYYY (por defecto)</option>
                  <option value="YYYY-MM-DD">YYYY-MM-DD</option>
                  <option value="MM/DD/YYYY">MM/DD/YYYY</option>
                  <option value="DD-MM-YYYY">DD-MM-YYYY</option>
                </select>
              </div>

              {!isExcel && (
                <div>
                  <label className="block text-xs text-slate-400 mb-1">Separador CSV</label>
                  <select
                    value={delimiter}
                    onChange={(e) => handleDelimiterChange(e.target.value)}
                    className="w-full rounded-xl bg-slate-950 border border-slate-700 px-3 py-2 text-sm text-white"
                  >
                    <option value=",">Coma (,)</option>
                    <option value=";">Punto y coma (;)</option>
                  </select>
                </div>
              )}
            </div>

            <div className="grid grid-cols-1 sm:grid-cols-3 gap-3">
              <div>
                <label className="block text-xs text-slate-400 mb-1">Columna Fecha</label>
                <select
                  value={dateCol}
                  onChange={(e) => setDateCol(e.target.value)}
                  className="w-full rounded-xl bg-slate-950 border border-slate-700 px-3 py-2 text-sm text-white"
                >
                  {headers.map((h) => (
                    <option key={h} value={h}>
                      {h}
                    </option>
                  ))}
                </select>
              </div>
              <div>
                <label className="block text-xs text-slate-400 mb-1">Columna Monto</label>
                <select
                  value={amountCol}
                  onChange={(e) => setAmountCol(e.target.value)}
                  className="w-full rounded-xl bg-slate-950 border border-slate-700 px-3 py-2 text-sm text-white"
                >
                  {headers.map((h) => (
                    <option key={h} value={h}>
                      {h}
                    </option>
                  ))}
                </select>
              </div>
              <div>
                <label className="block text-xs text-slate-400 mb-1">Columna Descripción</label>
                <select
                  value={descCol}
                  onChange={(e) => setDescCol(e.target.value)}
                  className="w-full rounded-xl bg-slate-950 border border-slate-700 px-3 py-2 text-sm text-white"
                >
                  {headers.map((h) => (
                    <option key={h} value={h}>
                      {h}
                    </option>
                  ))}
                </select>
              </div>
            </div>

            {/* Save as Template */}
            <div className="flex flex-wrap items-center gap-2 border-t border-slate-800 pt-4">
              <input
                type="text"
                placeholder="Nombre para guardar como plantilla (ej. Banesco CSV)"
                value={templateName}
                onChange={(e) => setTemplateName(e.target.value)}
                className="flex-1 min-w-[220px] rounded-xl bg-slate-950 border border-slate-700 px-3 py-2 text-sm text-white"
              />
              <button
                type="button"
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
                className="inline-flex items-center gap-1.5 rounded-xl bg-slate-800 px-4 py-2 text-sm font-medium text-white hover:bg-slate-700 disabled:opacity-50"
              >
                <Save className="h-4 w-4" />
                Guardar plantilla
              </button>

              <button
                type="button"
                disabled={importMutation.isPending}
                onClick={handleImport}
                className="inline-flex items-center gap-1.5 rounded-xl bg-emerald-600 px-5 py-2 text-sm font-semibold text-white hover:bg-emerald-500 disabled:opacity-50"
              >
                <CheckCircle2 className="h-4 w-4" />
                {importMutation.isPending ? "Importando..." : `Importar ${rows.length} filas`}
              </button>
            </div>
          </div>
        )}

        {statusMsg && (
          <p className="rounded-xl border border-emerald-800 bg-emerald-950/50 p-4 text-sm text-emerald-300">
            {statusMsg}
          </p>
        )}
        {errorMsg && (
          <p className="rounded-xl border border-rose-800 bg-rose-950/50 p-4 text-sm text-rose-300">
            {errorMsg}
          </p>
        )}
      </div>
    </AppShell>
  );
}
