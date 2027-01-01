/**
 * Rules instead of examples: each test states something that must hold for every input, and fast-check looks for an
 * input that breaks it, a few thousand tries per rule. The seed is fixed, so a failure can be repeated; fast-check
 * prints the smallest input it found.
 */
import assert from 'node:assert/strict'
import { test } from 'node:test'
import * as fc from 'fast-check'
import type { BodyLimits, SetKind, WorkoutSet } from './api.ts'
import { readReading } from './body.ts'
import { pack, unpack } from './carry.ts'
import { addDays, parseNumber, scale, sumItems, toField } from './format.ts'
import { useLanguage } from './i18n.ts'
import { durationField, groupSets, inOrder, measures, parseDuration, toRow, toSet, type Row } from './training.ts'
import { priceField, readPrice } from './usage.ts'

const runs = { numRuns: 5000, seed: 20261231 }
// Numbers are written differently by language and by region: 1.234,5 in Germany, 1'234.5 in Switzerland.
const speakers = [['de', 'de-DE'], ['en', 'en-US'], ['de', 'de-CH'], ['en', 'en-IN']] as const
const speaker = fc.constantFrom(...speakers)
const speak = ([language, region]: (typeof speakers)[number]) => useLanguage(language, [region])
/** Numbers from low to high with the given number of decimals. Every quantity is kept with a number of its own. */
const stored = (low: number, high: number, decimals: number) =>
  fc.integer({ min: Math.ceil(low * 10 ** decimals), max: Math.floor(high * 10 ** decimals) }).map((n) => n / 10 ** decimals)
const orUnknown = <T>(some: fc.Arbitrary<T>) => fc.option(some, { nil: null })

test('a number of up to three decimals comes back from a form field as it was', () =>
  fc.assert(fc.property(speaker, stored(0, 1_000_000, 3), (who, value) => {
    speak(who)
    assert.equal(parseNumber(toField(value)), value)
  }), runs))

test('whatever is typed is read as nothing, as not a number or as a number, and never throws', () =>
  fc.assert(fc.property(speaker, fc.oneof(fc.string(), fc.stringMatching(/^[-\d., ']{0,14}$/)), (who, typed) => {
    speak(who)
    const value = parseNumber(typed)
    assert.ok(value === null || Number.isNaN(value) || Number.isFinite(value))
  }), runs))

test('a duration comes back from its field as it was', () =>
  fc.assert(fc.property(fc.integer({ min: 1, max: 48 * 3600 }), (seconds) => assert.equal(parseDuration(durationField(seconds)), seconds)), runs))

test('going days ahead and the same days back ends where it began', () =>
  fc.assert(fc.property(fc.date({ min: new Date('2000-01-01'), max: new Date('2100-01-01'), noInvalidDate: true }), fc.integer({ min: -5000, max: 5000 }), (date, days) => {
    const day = date.toISOString().slice(0, 10)
    assert.equal(addDays(addDays(day, days), -days), day)
  }), runs))

const nutrient = orUnknown(stored(0, 2000, 1))
const nutrients = ['kcal', 'protein', 'carbs', 'sugar', 'fat', 'caffeine'] as const

test('another amount keeps unknown values unknown and sugar within the carbohydrates', () =>
  fc.assert(fc.property(fc.record({ amount: orUnknown(stored(0, 5000, 1)), kcal: nutrient, protein: nutrient, carbs: nutrient, sugar: nutrient, fat: nutrient, caffeine: nutrient }),
    fc.integer({ min: 1, max: 20000 }), (portion, amount) => {
      if (portion.sugar !== null && portion.carbs !== null && portion.sugar > portion.carbs) portion.sugar = portion.carbs
      const scaled = scale(portion, amount)
      for (const key of nutrients) assert.equal(scaled[key] === null, portion[key] === null, key)
      if (scaled.sugar !== null && scaled.carbs !== null) assert.ok(scaled.sugar <= scaled.carbs)
    }), runs))

test('the sum of a meal does not depend on the order of its parts', () => {
  const part = fc.record({ grams: stored(0, 2000, 1), kcal: stored(0, 2000, 1), protein: nutrient, carbs: nutrient, sugar: nutrient, fat: nutrient, caffeine: nutrient })
  fc.assert(fc.property(fc.array(part, { minLength: 1, maxLength: 12 }), (parts) => assert.deepEqual(sumItems(parts), sumItems([...parts].reverse()))), runs)
})

test('what a page hands to the next one arrives, for a minute', () =>
  fc.assert(fc.property(fc.dictionary(fc.string(), fc.jsonValue()), fc.nat(), fc.integer({ min: 0, max: 59_999 }), (values, at, later) =>
    assert.deepEqual(JSON.stringify(unpack(pack(values, at), at + later)), JSON.stringify(JSON.parse(JSON.stringify(values))))), runs))

// A set as the server keeps it: each number as fine as measures says, a weight to ten grams, a distance in whole metres.
const measure = (key: keyof typeof measures) => orUnknown(stored(measures[key].low, measures[key].high, measures[key].decimals))
const set: fc.Arbitrary<WorkoutSet> = fc.record({
  exercise: fc.constantFrom('Bench press', 'Row', 'row', 'Cross trainer'),
  kind: fc.constantFrom<SetKind>('strength', 'functional', 'cardio', 'other'),
  weight: measure('weight'), assist: measure('assist'), reps: measure('reps'), duration: measure('duration'), distance: measure('distance'),
  speed: measure('speed'), level: measure('level'), ascent: measure('ascent'), heart_rate: measure('heart_rate'), kcal: measure('kcal'),
  note: fc.constantFrom('', 'easy'),
}, { noNullPrototype: true })

test('sets grouped by exercise and put back in order are the workout', () =>
  fc.assert(fc.property(fc.array(set, { maxLength: 12 }), (sets) =>
    assert.deepEqual(inOrder(groupSets(sets).map((block) => block.sets.map((value, i) => ({ place: block.places[i], value })))), sets)), runs))

test('opening a set in the form and saving it untouched changes nothing', () =>
  fc.assert(fc.property(speaker, set, (who, saved) => {
    speak(who)
    assert.deepEqual(toSet(saved.exercise, saved.kind, toRow(saved)), saved)
  }), runs))

// Whatever somebody types into the fields of a set: if the form takes it, it shows it again exactly as it saved it.
const typed = fc.oneof(fc.constant(''), fc.stringMatching(/^\d{1,4}([.,]\d{1,6})?$/))
const row: fc.Arbitrary<Row> = fc.record({ weight: typed, assist: typed, reps: typed, duration: typed, distance: typed, speed: typed, level: typed, ascent: typed, heart_rate: typed, kcal: typed, note: fc.constant('') })

test('what the form saves of a typed set is what it shows of it again', () =>
  fc.assert(fc.property(speaker, row, (who, fields) => {
    speak(who)
    const saved = toSet('Run', 'cardio', fields)
    if (typeof saved === 'string') return // refused with a message
    assert.deepEqual(toSet('Run', 'cardio', toRow(saved)), saved)
    // And nothing is saved finer than its quantity is kept.
    for (const key of ['weight', 'assist', 'distance', 'speed', 'level', 'ascent', 'heart_rate', 'kcal'] as const) {
      const value = saved[key]
      assert.ok(value === null || Math.abs(value * 10 ** measures[key].decimals - Math.round(value * 10 ** measures[key].decimals)) < 1e-6, `${key} ${value}`)
    }
  }), runs))

const pressure: BodyLimits = { kind: 'blood_pressure', low: 40, high: 300, lower: { low: 20, high: 200 }, decimals: 0 }

test('whatever is read as a blood pressure is in range and the right way round', () =>
  fc.assert(fc.property(fc.string(), fc.string(), fc.integer({ min: 0, max: 400 }), fc.integer({ min: 0, max: 400 }), (upper, lower, x, y) => {
    for (const [first, second] of [[upper, lower], [String(x), String(y)]]) {
      const reading = readReading(pressure, first, second)
      if (reading) assert.ok(reading.lower! < reading.value && reading.value <= 300 && reading.lower! >= 20)
    }
  }), runs))

// Whole like a pulse, to a tenth like a waist, to a hundredth like a weight: however fine a kind is kept.
const reading = fc.integer({ min: 0, max: 2 }).chain((decimals) => fc.tuple(fc.constant(decimals), stored(40, 300, decimals), stored(20, 200, decimals)))

test('opening a measurement in the form and saving it untouched changes nothing', () =>
  fc.assert(fc.property(speaker, reading, (who, [decimals, upper, lower]) => {
    speak(who)
    fc.pre(lower < upper)
    assert.deepEqual(readReading({ ...pressure, decimals }, toField(upper), toField(lower)), { value: upper, lower })
  }), runs))

test('a typed measurement is read as fine as its kind is kept, and read again it is the same', () =>
  fc.assert(fc.property(speaker, fc.integer({ min: 0, max: 2 }), fc.stringMatching(/^\d{2,3}([.,]\d{1,5})?$/), (who, decimals, typed) => {
    speak(who)
    const single: BodyLimits = { kind: 'weight', low: 20, high: 500, lower: null, decimals }
    const read = readReading(single, typed, '')
    if (!read) return
    assert.ok(Math.abs(read.value * 10 ** decimals - Math.round(read.value * 10 ** decimals)) < 1e-6)
    assert.deepEqual(readReading(single, toField(read.value), ''), read)
  }), runs))

test('a price comes back from its field as it was, down to a millionth of a dollar', () =>
  fc.assert(fc.property(speaker, fc.integer({ min: 0, max: 99_999 }), fc.integer({ min: 0, max: 999_999 }), (who, dollars, millionths) => {
    speak(who)
    const price = Number(`${dollars}.${String(millionths).padStart(6, '0')}`)
    assert.equal(readPrice(priceField(price)), price)
  }), runs))
