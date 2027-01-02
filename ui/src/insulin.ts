import { formatOne } from './format.ts'
import { t } from './i18n.ts'

/**
 * Grams of carbohydrate in one unit, the two ways people who work out insulin for a meal count them. The server
 * keeps which one a person chose (internal/app/insulin.go) and knows the same names.
 */
export const carbUnits = { ke: 10, be: 12 } as const
export type CarbUnit = keyof typeof carbUnits

/**
 * One fat-protein unit is 100 kcal from fat and protein, after Ewa Pańkowska; a gram of fat has 9 kcal, one of
 * protein 4. What follows from the number for a dose is between a person and those who treat them, and not said here.
 */
const fatProteinUnit = 100
const fatKcal = 9
const proteinKcal = 4

/** The three values of a food that count here; null is what nobody wrote down. */
export interface Counted {
  carbs: number | null
  fat: number | null
  protein: number | null
}
/** A number of units. open: something was not known, so it is at least that much. */
export interface Reading {
  value: number
  open: boolean
}

/** The units of a meal. A part nothing is known about is null: unknown is not zero, least of all here. */
export function unitsOf(foods: Counted[], unit: CarbUnit): { carb: Reading | null; fatProtein: Reading | null } {
  const carbs = foods.filter((food) => food.carbs !== null)
  const energy = foods.filter((food) => food.fat !== null || food.protein !== null)
  return {
    carb: carbs.length
      ? { value: carbs.reduce((sum, food) => sum + food.carbs!, 0) / carbUnits[unit], open: carbs.length < foods.length }
      : null,
    fatProtein: energy.length
      ? {
          value: energy.reduce((sum, food) => sum + (food.fat ?? 0) * fatKcal + (food.protein ?? 0) * proteinKcal, 0) / fatProteinUnit,
          open: foods.some((food) => food.fat === null || food.protein === null),
        }
      : null,
  }
}

/** One unit with its number. The spaces inside do not break: on a narrow phone the line divides between the two units. */
const shown = (reading: Reading | null, name: string) =>
  (reading ? `${reading.open ? `${t.common.atLeast} ` : ''}${formatOne(reading.value)} ${name}` : `${name} ${t.common.unknown}`).replaceAll(' ', '\u00a0')
/** What a reading shows after rounding is nothing, and it is sure. */
const nothing = (reading: Reading | null) => reading !== null && !reading.open && reading.value < 0.05

/** Both units in a line, as "4,5 KE · 2,1 FPE". Empty where there is nothing to say: no choice, no values, a black coffee. */
export function unitsLine(foods: Counted[], unit: CarbUnit | ''): string {
  if (!unit) return ''
  const { carb, fatProtein } = unitsOf(foods, unit)
  if ((!carb && !fatProtein) || (nothing(carb) && nothing(fatProtein))) return ''
  return `${shown(carb, t.insulin.carb[unit])} · ${shown(fatProtein, t.insulin.fatProtein)}`
}

/** Half an hour: what is logged that soon after the entry before belongs to the same meal. */
const mealGap = 30
const minutes = (time: string) => Number(time.slice(0, 2)) * 60 + Number(time.slice(3, 5))

/** The entries of a day, in the order of the clock, as the meals they were: each one within half an hour of the one before. */
export function meals<Logged extends { time: string }>(entries: Logged[]): Logged[][] {
  const day: Logged[][] = []
  for (const entry of entries) {
    const meal = day.at(-1)
    if (meal && minutes(entry.time) - minutes(meal.at(-1)!.time) <= mealGap) meal.push(entry)
    else day.push([entry])
  }
  return day
}
