const CURRENCY_SYMBOLS: Record<string, string> = {
  USD: "$",
  VES: "Bs.",
  EUR: "€",
  USDT: "USDT ",
};

/**
 * Formats an exact decimal string from the backend for UI display without using float math.
 * Preserves exact digits and adds thousands separators cleanly.
 */
export function formatDecimalString(raw: string | null | undefined, decimals = 2): string {
  if (!raw) return `0.${"0".repeat(decimals)}`;
  const trimmed = raw.trim();
  const isNegative = trimmed.startsWith("-");
  const unsigned = isNegative ? trimmed.slice(1) : trimmed;

  const [intPartRaw = "0", fracPartRaw = ""] = unsigned.split(".");
  const intDigits = intPartRaw.replace(/\D/g, "") || "0";
  const formattedInt = intDigits.replace(/\B(?=(\d{3})+(?!\d))/g, ",");

  const paddedFrac = fracPartRaw.replace(/\D/g, "").padEnd(decimals, "0").slice(0, decimals);
  const sign = isNegative ? "-" : "";

  return decimals > 0 ? `${sign}${formattedInt}.${paddedFrac}` : `${sign}${formattedInt}`;
}

export function formatMoney(raw: string | null | undefined, currencyCode: string, decimals = 2): string {
  const sym = CURRENCY_SYMBOLS[currencyCode] ?? `${currencyCode} `;
  const formatted = formatDecimalString(raw, decimals);
  if (formatted.startsWith("-")) {
    return `-${sym}${formatted.slice(1)}`;
  }
  return `${sym}${formatted}`;
}

export function formatRate(raw: string | null | undefined): string {
  return formatDecimalString(raw, 4);
}

export function formatShortDate(raw: string | null | undefined): string {
  if (!raw) return "—";
  const datePart = raw.slice(0, 10);
  const parts = datePart.split("-");
  if (parts.length !== 3) return raw;
  return `${parts[2]}/${parts[1]}/${parts[0]}`;
}
