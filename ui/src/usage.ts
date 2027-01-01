import type { Usage } from './api.ts'
import { formatPlain, parseNumber } from './format.ts'
import { locale } from './i18n.ts'

/**
 * What the requests cost, and how far that number goes: a cost is known per request, so a sum covers only those that
 * have one. Requests without an answer cost nothing and are not missed.
 */
export function costOf(row: Usage): { how: 'none' | 'exact'; usd: number } | { how: 'atLeast'; usd: number; missing: number } {
  const missing = row.requests - row.failed - row.costed
  if (row.costed === 0) return { how: 'none', usd: 0 }
  return missing > 0 ? { how: 'atLeast', usd: row.cost, missing } : { how: 'exact', usd: row.cost }
}

/** US dollars, the currency the services charge in. Below one dollar four decimals, because a request costs fractions of a cent. */
export function formatCost(usd: number) {
  const digits = usd > 0 && usd < 1 ? 4 : 2
  return new Intl.NumberFormat(locale(), { style: 'currency', currency: 'USD', minimumFractionDigits: 2, maximumFractionDigits: digits }).format(usd)
}

/** null for an empty field, NaN for what is no price. */
/** A price as its field shows it: six decimals, because cheap models cost fractions of a cent per million tokens. */
export const priceField = (value: number | null) => (value === null ? '' : formatPlain(value, 6))

export function readPrice(text: string) {
  const value = parseNumber(text)
  return value === null || value >= 0 ? value : NaN
}
