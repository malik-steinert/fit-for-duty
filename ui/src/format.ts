import { locale, t } from './i18n.ts'

export interface Portion {
  amount: number | null
  kcal: number | null
  protein: number | null
  carbs: number | null
  sugar: number | null
  fat: number | null
  caffeine: number | null
}

const formats = new Map<string, Intl.NumberFormat>()
function numbers(digits: number, grouping = true) {
  const key = `${locale()} ${digits} ${grouping}`
  if (!formats.has(key)) formats.set(key, new Intl.NumberFormat(locale(), { maximumFractionDigits: digits, useGrouping: grouping }))
  return formats.get(key)!
}

export const formatKcal = (value: number) => numbers(0).format(value)
/** A whole number of things. */
export const formatCount = formatKcal
export const formatGrams = (value: number) => numbers(value < 10 ? 1 : 0).format(value)
export const formatMg = (value: number) => numbers(0).format(value)
/** Always one decimal, the way a scale shows a weight. */
export function formatOne(value: number) {
  const key = `${locale()} one`
  if (!formats.has(key)) formats.set(key, new Intl.NumberFormat(locale(), { minimumFractionDigits: 1, maximumFractionDigits: 1 }))
  return formats.get(key)!.format(value)
}
/** At least and at most so many decimals, for a list: a weight is 80,0 kg and 79,65 kg, a pulse 58. */
export function formatBetween(value: number, least: number, most: number) {
  const key = `${locale()} ${least} to ${most}`
  if (!formats.has(key)) formats.set(key, new Intl.NumberFormat(locale(), { minimumFractionDigits: least, maximumFractionDigits: most }))
  return formats.get(key)!.format(value)
}
/** For form fields: no thousands, so that what is written can be read back whatever the language. */
export const formatPlain = (value: number, digits = 2) => numbers(digits, false).format(value)

const decimalSign = () => numbers(1).formatToParts(0.5).find((part) => part.type === 'decimal')!.value

/**
 * Returns null for an empty field and NaN for text that is not a number.
 *
 * Point and comma are read by their position, because the number pad of a phone types the sign of the device, not of
 * the chosen language: "12,5" is twelve and a half everywhere. Only a single sign followed by exactly three digits can
 * be thousands or a fraction ("1,234"); there the language decides.
 */
export function parseNumber(text: string): number | null {
  const compact = text.replace(/[\s'’]/g, '')
  if (compact === '') return null
  const [, sign, body] = /^(-?)([\d.,]*)$/.exec(compact) ?? []
  if (body === undefined || !/\d/.test(body)) return NaN
  const points = body.split('.').length - 1
  const commas = body.split(',').length - 1
  let decimal = ''
  if (points && commas) {
    decimal = body.lastIndexOf('.') > body.lastIndexOf(',') ? '.' : ','
  } else if (points + commas === 1) {
    const only = points ? '.' : ','
    const [before, after] = body.split(only)
    const thousands = /^[1-9]\d{0,2}$/.test(before) && after.length === 3
    if (!thousands || only === decimalSign()) decimal = only
  }
  const [whole, fraction = '', ...more] = decimal ? body.split(decimal) : [body]
  const group = decimal === '.' ? ',' : decimal === ',' ? '.' : points ? '.' : ','
  const grouped = whole.includes(group)
  if (more.length || (grouped && !/^\d{1,3}(\D\d{3})+$/.test(whole)) || /\D/.test(fraction)) return NaN
  return Number(`${sign}${whole.replaceAll(group, '') || '0'}.${fraction || '0'}`)
}

/**
 * A stored number as a form field shows it: in full. A field that showed less would cut the number, and opening an
 * entry and saving it untouched would change it. Three decimals are the most there can be: the server keeps every
 * quantity as fine as it is usually given, at most two decimals, and a distance in whole metres, which the form shows
 * as kilometres.
 */
export const toField = (value: number | null) =>
  value === null ? '' : String(Math.round(value * 1000) / 1000).replace('.', decimalSign())

const round = (value: number) => Math.round(value * 10) / 10

export function scale(base: Portion, amount: number) {
  const factor = amount / (base.amount || amount)
  const part = (value: number | null) => (value === null ? null : round(value * factor))
  return { kcal: part(base.kcal), protein: part(base.protein), carbs: part(base.carbs), sugar: part(base.sugar), fat: part(base.fat),
    caffeine: part(base.caffeine) }
}

type Part = Omit<Portion, 'amount' | 'kcal'> & { grams: number; kcal: number }

/** One unknown part makes the whole sum unknown, a guess would look like a fact. */
export function sumItems(items: Part[]): Portion {
  const sum = (pick: (item: Part) => number | null) =>
    items.some((item) => pick(item) === null) ? null : round(items.reduce((total, item) => total + pick(item)!, 0))
  return { amount: sum((i) => i.grams), kcal: sum((i) => i.kcal), protein: sum((i) => i.protein), carbs: sum((i) => i.carbs),
    sugar: sum((i) => i.sugar), fat: sum((i) => i.fat), caffeine: sum((i) => i.caffeine) }
}

const pad = (n: number) => String(n).padStart(2, '0')
const toDay = (d: Date) => `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`

/** Noon avoids daylight saving surprises. */
const atNoon = (day: string) => new Date(`${day}T12:00:00`)

export const today = () => toDay(new Date())
export const now = () => `${pad(new Date().getHours())}:${pad(new Date().getMinutes())}`

export function addDays(day: string, count: number) {
  const date = atNoon(day)
  date.setDate(date.getDate() + count)
  return toDay(date)
}

export function dayName(day: string) {
  if (day === today()) return t.common.today
  if (day === addDays(today(), -1)) return t.common.yesterday
  return atNoon(day).toLocaleDateString(locale(), { weekday: 'long' })
}

export const dayDate = (day: string) => atNoon(day).toLocaleDateString(locale(), { day: 'numeric', month: 'long' })
/** With the year, for a day that may be long ago. */
export const dayFull = (day: string) => atNoon(day).toLocaleDateString(locale(), { day: 'numeric', month: 'long', year: 'numeric' })
/** In figures with the year, where a line holds more than one day. */
export const dayFigures = (day: string) => atNoon(day).toLocaleDateString(locale(), { day: 'numeric', month: 'numeric', year: 'numeric' })
export const dayShort = (day: string) => atNoon(day).toLocaleDateString(locale(), { day: 'numeric', month: 'numeric' })
export const weekdayShort = (day: string) => atNoon(day).toLocaleDateString(locale(), { weekday: 'short' })
