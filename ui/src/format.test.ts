import assert from 'node:assert/strict'
import { test } from 'node:test'
import { addDays, dayDate, dayName, dayShort, formatGrams, formatKcal, formatOne, parseNumber, scale, sumItems, today, toField, weekdayShort } from './format.ts'
import { useLanguage } from './i18n.ts'

const german = () => useLanguage('de', ['de-DE'])
const english = () => useLanguage('en', ['en-US'])

test('reads German numbers', () => {
  german()
  assert.equal(parseNumber('12,5'), 12.5)
  assert.equal(parseNumber(' 12.5 '), 12.5) // two digits after the point cannot be thousands
  assert.equal(parseNumber('1.250,5'), 1250.5)
  assert.equal(parseNumber('2.400'), 2400)
  assert.equal(parseNumber('1,234'), 1.234)
  assert.equal(parseNumber('1.250.000'), 1250000)
  assert.equal(parseNumber('0.125'), 0.125)
})

test('reads English numbers, also from the number pad of a phone that types a comma', () => {
  english()
  assert.equal(parseNumber('12.5'), 12.5)
  assert.equal(parseNumber('12,5'), 12.5)
  assert.equal(parseNumber('1,250.5'), 1250.5)
  assert.equal(parseNumber('2,400'), 2400)
  assert.equal(parseNumber('1.234'), 1.234)
  assert.equal(parseNumber('1,250,000'), 1250000)
  assert.equal(parseNumber('0,125'), 0.125)
  assert.equal(parseNumber('1.250,5'), 1250.5) // both signs: the last one is the decimal sign, whatever the language
})

test('reads Swiss numbers with their own signs', () => {
  useLanguage('de', ['de-CH'])
  assert.equal(parseNumber('1’234.5'), 1234.5)
  assert.equal(parseNumber("1'234"), 1234)
  assert.equal(parseNumber('1,234'), 1234) // the comma is not the Swiss decimal sign
  assert.equal(toField(1234.5), '1234.5')
})

test('keeps an empty field unknown and flags nonsense in every language', () => {
  for (const use of [german, english]) {
    use()
    assert.equal(parseNumber('  '), null)
    for (const nonsense of ['12g', '1,2,3', '1.2.3', '1.23.456', '1e3', '0x10', 'Infinity', '.', ',', ',5,', '1,5,', '--1', '1 2x', '1.5.000', '12.34,5.6']) {
      assert.ok(Number.isNaN(parseNumber(nonsense)), nonsense)
    }
    assert.equal(parseNumber('-5'), -5) // the forms refuse it with their own sentence
    assert.equal(parseNumber('.5'), 0.5)
    assert.equal(parseNumber('5.'), 5) // on the way to 5.5
    assert.equal(parseNumber('1 250'), 1250)
  }
})

test('a value written into a field is read back unchanged', () => {
  for (const use of [german, english, () => useLanguage('de', ['de-CH']), () => useLanguage('en', ['en-IN'])]) {
    use()
    for (const value of [0, 0.1, 0.5, 1, 9.9, 12.5, 62.5, 62.375, 10.85, 100, 999.9, 1000, 1234, 1234.5, 5.234, 20000, 123456.7]) assert.equal(parseNumber(toField(value)), value)
    assert.equal(toField(null), '')
  }
  // A field shows a stored number in full, which is three decimals at most: cutting it would change it on saving.
  german()
  assert.deepEqual([toField(62.54), toField(62.5449), toField(0.1 + 0.2)], ['62,54', '62,545', '0,3'])
  english()
  assert.equal(toField(62.54), '62.54')
})

test('shows numbers and days the way the language writes them', () => {
  german()
  assert.deepEqual([formatKcal(2400.4), formatGrams(9.25), formatGrams(120.6)], ['2.400', '9,3', '121'])
  assert.deepEqual([formatOne(87), formatOne(86.96), formatOne(1087.25)], ['87,0', '87,0', '1.087,3'])
  assert.deepEqual([dayName(today()), dayName(addDays(today(), -1)), dayName('2026-12-20')], ['Heute', 'Gestern', 'Sonntag'])
  assert.deepEqual([dayDate('2026-12-27'), dayShort('2026-12-27'), weekdayShort('2026-12-27')], ['27. Dezember', '27.12.', 'So'])
  english()
  assert.deepEqual([formatKcal(2400.4), formatGrams(9.25), formatGrams(120.6)], ['2,400', '9.3', '121'])
  assert.equal(formatOne(87), '87.0')
  assert.deepEqual([dayName(today()), dayName(addDays(today(), -1)), dayName('2026-12-20')], ['Today', 'Yesterday', 'Sunday'])
  assert.deepEqual([dayDate('2026-12-27'), dayShort('2026-12-27'), weekdayShort('2026-12-27')], ['December 27', '12/27', 'Sun'])
  useLanguage('en', ['en-GB'])
  assert.deepEqual([dayDate('2026-12-27'), dayShort('2026-12-27')], ['27 December', '27/12'])
})

test('moves across month and daylight saving boundaries', () => {
  assert.equal(addDays('2026-12-31', 1), '2027-01-01')
  assert.equal(addDays('2026-03-29', 1), '2026-03-30')
  assert.equal(addDays('2026-10-25', -1), '2026-10-24')
})

test('scales known values with the amount and leaves unknown ones unknown', () => {
  const base = { amount: 80, kcal: 298, protein: 10.8, carbs: 47, sugar: 0.9, fat: null, caffeine: null }
  assert.deepEqual(scale(base, 40), { kcal: 149, protein: 5.4, carbs: 23.5, sugar: 0.5, fat: null, caffeine: null })
})

test('adds up a meal and keeps a partly unknown nutrient unknown', () => {
  const meal = [
    { grams: 150, kcal: 240.4, protein: 45, carbs: 0, sugar: 0, fat: null, caffeine: 0 },
    { grams: 200, kcal: 260, protein: 5.1, carbs: 56, sugar: 0.2, fat: 0.6, caffeine: null },
  ]
  assert.deepEqual(sumItems(meal), { amount: 350, kcal: 500.4, protein: 50.1, carbs: 56, sugar: 0.2, fat: null, caffeine: null })
})
