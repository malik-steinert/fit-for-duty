import assert from 'node:assert/strict'
import { test } from 'node:test'
import { useLanguage } from './i18n.ts'
import { carbUnits, meals, unitsLine, unitsOf } from './insulin.ts'

const food = (carbs: number | null, fat: number | null, protein: number | null) => ({ carbs, fat, protein })
const near = (got: number | undefined, want: number) => assert.ok(got !== undefined && Math.abs(got - want) < 1e-9, `${got} is not ${want}`)

test('a carbohydrate unit is 10 g as KE and 12 g as BE', () => {
  assert.deepEqual(carbUnits, { ke: 10, be: 12 })
  near(unitsOf([food(45, 0, 0)], 'ke').carb?.value, 4.5)
  near(unitsOf([food(45, 0, 0)], 'be').carb?.value, 3.75)
})

test('a fat-protein unit is 100 kcal from fat and protein', () => {
  // The example of diabetesDE: a steak with salad, 33 g of fat and 75 g of protein, 597 kcal from them.
  const steak = unitsOf([food(2, 33, 75)], 'ke')
  near(steak.fatProtein?.value, 5.97)
  assert.equal(steak.fatProtein?.open, false)
  near(unitsOf([food(0, 10, 0)], 'ke').fatProtein?.value, 0.9)
  near(unitsOf([food(0, 0, 25)], 'ke').fatProtein?.value, 1)
  // Carbohydrates are no part of it, whatever unit they are counted in.
  near(unitsOf([food(80, 33, 75)], 'be').fatProtein?.value, 5.97)
})

test('a meal adds up what its foods have', () => {
  const meal = unitsOf([food(30, 5, 10), food(12.5, 20, 2), food(0, 0, 0)], 'ke')
  near(meal.carb?.value, 4.25)
  near(meal.fatProtein?.value, (25 * 9 + 12 * 4) / 100)
  assert.deepEqual([meal.carb?.open, meal.fatProtein?.open], [false, false])
})

test('what is not known is not nothing', () => {
  // Nothing known at all: no number, not a zero somebody might dose by.
  assert.deepEqual(unitsOf([food(null, null, null)], 'ke'), { carb: null, fatProtein: null })
  assert.deepEqual(unitsOf([], 'ke'), { carb: null, fatProtein: null })
  // Part of it known: at least that much.
  const open = unitsOf([food(30, 10, 10), food(null, null, 5)], 'ke')
  assert.deepEqual(open.carb, { value: 3, open: true })
  assert.equal(open.fatProtein?.open, true)
  near(open.fatProtein?.value, (10 * 9 + 15 * 4) / 100)
  // Fat without protein is half the answer.
  assert.equal(unitsOf([food(30, 10, null)], 'ke').fatProtein?.open, true)
  assert.equal(unitsOf([food(30, null, null)], 'ke').fatProtein, null)
  assert.deepEqual(unitsOf([food(30, null, null)], 'ke').carb, { value: 3, open: false })
})

/** The line with plain spaces, to read the expectations by. */
const line = (foods: Parameters<typeof unitsLine>[0], unit: Parameters<typeof unitsLine>[1]) => unitsLine(foods, unit).replaceAll('\u00a0', ' ')

test('the line says both units, how sure they are, and nothing where there is nothing to count', () => {
  useLanguage('de', ['de-DE'])
  // A unit and its number stay together; the line may divide between the two units.
  assert.equal(unitsLine([food(30, 10, 10), food(null, null, 5)], 'ke'), 'mind.\u00a03,0\u00a0KE · mind.\u00a01,5\u00a0FPE')
  assert.equal(line([food(45, 33, 75)], 'ke'), '4,5 KE · 6,0 FPE')
  assert.equal(line([food(45, 33, 75)], 'be'), '3,8 BE · 6,0 FPE')
  assert.equal(line([food(30, 10, 10), food(null, null, 5)], 'ke'), 'mind. 3,0 KE · mind. 1,5 FPE')
  assert.equal(line([food(null, 10, 10)], 'ke'), 'KE unbekannt · 1,3 FPE')
  assert.equal(line([food(30, null, null)], 'ke'), '3,0 KE · FPE unbekannt')
  assert.equal(line([food(null, null, null)], 'ke'), '')
  assert.equal(line([], 'ke'), '')
  assert.equal(line([food(0, 0, 0)], 'ke'), '') // black coffee
  assert.equal(line([food(0.4, 0.2, 0.3)], 'ke'), '') // rounds to nothing
  assert.equal(line([food(0, 0, null)], 'ke'), '0,0 KE · mind. 0,0 FPE') // an open end is said
  assert.equal(line([food(45, 33, 75)], ''), '') // not asked for
  useLanguage('en', ['en-GB'])
  assert.equal(line([food(45, 33, 75)], 'ke'), '4.5 CU · 6.0 FPU')
  assert.equal(line([food(30, 10, 10), food(null, null, 5)], 'be'), 'at least 2.5 BU · at least 1.5 FPU')
  assert.equal(line([food(null, 10, 10)], 'ke'), 'CU unknown · 1.3 FPU')
})

test('what is logged within half an hour of the entry before is one meal', () => {
  const at = (time: string, id: number) => ({ id, time })
  const times = (day: { time: string }[][]) => day.map((meal) => meal.map((entry) => entry.time).join(' '))
  assert.deepEqual(times(meals([])), [])
  assert.deepEqual(times(meals([at('08:00', 1)])), ['08:00'])
  assert.deepEqual(
    times(meals([at('07:55', 1), at('08:00', 2), at('08:30', 3), at('09:01', 4), at('12:30', 5), at('12:30', 6), at('23:59', 7)])),
    ['07:55 08:00 08:30', '09:01', '12:30 12:30', '23:59'],
  )
  // The entries keep their order and are the same objects: the list shows them as they are.
  const first = at('08:00', 1)
  assert.equal(meals([first, at('08:10', 2)])[0][0], first)
})
