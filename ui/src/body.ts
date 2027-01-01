import type { BodyKind, BodyLimits, Limits } from './api.ts'
import { formatBetween, formatCount, formatOne, parseNumber } from './format.ts'
import { t } from './i18n.ts'

/** What the server accepts as a height, in centimetres. What it accepts as a measurement, it says in the session. */
export const heightRange = { low: 50, high: 272 }
const heightDecimals = 1

export const bmi = (kg: number, cm: number | null) => (cm ? kg / (cm / 100) ** 2 : null)
/** The waist as a share of the height, a plain number like the BMI. */
export const waistToHeight = (waist: number, cm: number | null) => (cm ? waist / cm : null)

/**
 * How each kind is shown. one: at least one decimal, the way a scale or a thermometer shows it; else as it was entered.
 * Either way a value is shown as fine as it is kept, which the server decides per kind (decimals in the session).
 * least: what its chart shows at least from top to bottom, so that the usual ups and downs do not look like a fall.
 * says: what is worth a sentence over a period, how it changed or what it was on average.
 */
export const shapes: Record<BodyKind, { one: boolean; least: number; says: 'change' | 'mean' }> = {
  weight: { one: true, least: 2, says: 'change' },
  waist: { one: false, least: 4, says: 'change' },
  blood_pressure: { one: false, least: 20, says: 'mean' },
  resting_pulse: { one: false, least: 10, says: 'mean' },
  temperature: { one: true, least: 1, says: 'change' },
  body_fat: { one: true, least: 2, says: 'change' },
}
export const formatValue = (kind: BodyKind, value: number) => formatBetween(value, shapes[kind].one ? 1 : 0, 3)
/** A value with its unit; a blood pressure as upper/lower. */
export const formatReading = ({ kind, value, lower }: { kind: BodyKind; value: number; lower?: number | null }) =>
  `${formatValue(kind, value)}${lower == null ? '' : `/${formatValue(kind, lower)}`} ${t.body.kinds[kind].unit}`
/** A mean of readings, rounded to what a single reading of the kind shows. */
export function meanReading(kind: BodyKind, value: number, lower?: number | null) {
  const round = (mean: number) => (shapes[kind].one ? formatOne(mean) : formatCount(Math.round(mean)))
  return `${round(value)}${lower == null ? '' : `/${round(lower)}`} ${t.body.kinds[kind].unit}`
}

/** What was typed, as fine as the server keeps it, or null if that is no number within the limits. */
const within = (text: string, { low, high }: Limits, decimals: number) => {
  const typed = parseNumber(text)
  if (typed === null) return null
  const value = Math.round(typed * 10 ** decimals) / 10 ** decimals
  return value >= low && value <= high ? value : null
}
/** Null for anything that is not a plausible height. */
export const readHeight = (text: string) => within(text, heightRange, heightDecimals)
/**
 * What was typed for a kind, or null for anything the server would refuse. A kind of two values needs both, the
 * lower one below the upper one.
 */
export function readReading(kind: BodyLimits, upper: string, lower: string): { value: number; lower?: number } | null {
  const value = within(upper, kind, kind.decimals)
  if (value === null || !kind.lower) return value === null ? null : { value }
  const second = within(lower, kind.lower, kind.decimals)
  return second === null || second >= value ? null : { value, lower: second }
}

/**
 * Where the measured days sit in a chart that is as wide as there are days: the lowest value near the floor, the highest
 * near the top. Days without a value get no point, nothing is filled in between.
 */
export function curve(days: { value: number | null; lower?: number | null }[], height: number, least = 0) {
  const measured = days.flatMap((day, index) => (day.value === null ? [] : [{ index, value: day.value, lower: day.lower ?? null }]))
  if (!measured.length) return { points: [], under: [], low: null, high: null, lines: [] }
  // A second value of the days, the lower one of a blood pressure, shares the scale.
  const low = Math.min(...measured.map((m) => m.lower ?? m.value))
  const high = Math.max(...measured.map((m) => m.value))
  // The chart shows at least this much from top to bottom, so that the usual ups and downs of a week do not look like a fall.
  const span = Math.max(high - low, least)
  const middle = (high + low) / 2
  const edge = height * 0.12
  const y = (value: number) => (span === 0 ? height / 2 : height / 2 - ((value - middle) / span) * (height - 2 * edge))
  // The values at the top, the middle and the bottom line, so that the chart can say what its heights mean.
  const lines = (span === 0 ? [middle] : [middle + span / 2, middle, middle - span / 2]).map((value) => ({ value, y: y(value) }))
  const under = measured.flatMap((m) => (m.lower === null ? [] : [{ x: m.index + 0.5, y: y(m.lower) }]))
  return { points: measured.map((m) => ({ x: m.index + 0.5, y: y(m.value) })), under, low, high, lines }
}

/** Round values below the top of a bar chart, two or three of them, for its horizontal lines. */
export function gridLines(top: number): number[] {
  const step = [250, 500, 1000, 2000, 5000, 10000].find((size) => top / size < 4)
  if (!step) return []
  const lines = []
  for (let value = step; value < top; value += step) lines.push(value)
  return lines
}
