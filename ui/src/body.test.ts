import assert from 'node:assert/strict'
import { test } from 'node:test'
import type { BodyLimits } from './api.ts'
import { bmi, curve, formatReading, gridLines, meanReading, readReading, waistToHeight } from './body.ts'
import { useLanguage } from './i18n.ts'

test('the BMI needs a height', () => {
  assert.equal(bmi(81, 180), 25)
  assert.equal(Math.round(bmi(61.5, 168)! * 10) / 10, 21.8)
  assert.equal(bmi(81, null), null)
})

test('the curve spans the measured values and skips the other days', () => {
  const days = [80, null, 82, 81, null].map((value) => ({ value }))
  const { points, low, high } = curve(days, 100)
  assert.deepEqual([low, high], [80, 82])
  assert.deepEqual(points.map((p) => p.x), [0.5, 2.5, 3.5])
  const [first, top, middle] = points.map((p) => p.y)
  assert.ok(first > middle && middle > top, 'heavier is higher up')
  assert.ok(top > 0 && first < 100, 'nothing touches the edges')
  assert.equal(middle, (first + top) / 2)
})

test('small differences stay small in the chart', () => {
  const { points } = curve([{ value: 82 }, { value: 82.5 }], 100, 2)
  assert.deepEqual(points.map((p) => p.y), [59.5, 40.5]) // 19 apart: a quarter of the 76 the chart uses for its 2 kg
  const tall = curve([{ value: 80 }, { value: 84 }], 100, 2).points.map((p) => p.y)
  assert.deepEqual(tall, [88, 12]) // more than that fills the chart as before
})

test('the chart names the values at its top, middle and bottom line', () => {
  assert.deepEqual(curve([{ value: 80 }, { value: 84 }], 100).lines, [{ value: 84, y: 12 }, { value: 82, y: 50 }, { value: 80, y: 88 }])
  // With a least span the lines lie around the middle of what was measured.
  assert.deepEqual(curve([{ value: 82 }, { value: 82.5 }], 100, 2).lines, [{ value: 83.25, y: 12 }, { value: 82.25, y: 50 }, { value: 81.25, y: 88 }])
})

test('a bar chart gets a few round lines', () => {
  assert.deepEqual(gridLines(2592), [1000, 2000])
  assert.deepEqual(gridLines(3100), [1000, 2000, 3000])
  assert.deepEqual(gridLines(4800), [2000, 4000])
  assert.deepEqual(gridLines(900), [250, 500, 750])
  assert.deepEqual(gridLines(12000), [5000, 10000])
  assert.deepEqual(gridLines(1), [])
})

test('a curve of one value lies in the middle', () => {
  assert.deepEqual(curve([{ value: null }, { value: 82 }], 100), { points: [{ x: 1.5, y: 50 }], under: [], low: 82, high: 82, lines: [{ value: 82, y: 50 }] })
  assert.deepEqual(curve([{ value: 82 }, { value: 82 }], 60).points.map((p) => p.y), [30, 30])
  assert.deepEqual(curve([{ value: null }], 100), { points: [], under: [], low: null, high: null, lines: [] })
})

const weight: BodyLimits = { kind: 'weight', low: 20, high: 500, lower: null, decimals: 2 }
const pressure: BodyLimits = { kind: 'blood_pressure', low: 50, high: 300, lower: { low: 20, high: 200 }, decimals: 0 }

test('what is typed for a kind is read within what the server takes', () => {
  useLanguage('de', ['de-DE'])
  assert.deepEqual(readReading(weight, '82,4', ''), { value: 82.4 })
  assert.deepEqual(readReading(weight, ' 82.45 ', ''), { value: 82.45 })
  // A kind is read as fine as it is kept, the way the server rounds it: a weight to ten grams, a pressure whole.
  assert.deepEqual([readReading(weight, '82,456', ''), readReading(weight, '19,999', ''), readReading(weight, '19,99', '')], [{ value: 82.46 }, { value: 20 }, null])
  assert.deepEqual(readReading(pressure, '124,4', '80,6'), { value: 124, lower: 81 })
  assert.deepEqual([readReading(weight, '20', ''), readReading(weight, '500', '')], [{ value: 20 }, { value: 500 }])
  assert.deepEqual(readReading(weight, '82', '70'), { value: 82 }) // a kind of one value has no second one
  for (const wrong of ['', '  ', '19,9', '500,1', '-80', 'viel', '82 kg']) assert.equal(readReading(weight, wrong, ''), null, wrong)
  useLanguage('en', ['en-US'])
  assert.deepEqual(readReading(weight, '82,4', ''), { value: 82.4 }) // the number pad of a German phone
  useLanguage('de', ['de-DE'])
  assert.deepEqual(readReading(pressure, '124', '81'), { value: 124, lower: 81 })
  assert.deepEqual(readReading(pressure, '50', '20'), { value: 50, lower: 20 })
  // A blood pressure is both values or none, each within its own limits, the lower one below the upper one.
  for (const [upper, lower] of [['124', ''], ['', '81'], ['81', '124'], ['120', '120'], ['124', '19'], ['301', '80'], ['49', '30'], ['250', '201']])
    assert.equal(readReading(pressure, upper, lower), null, `${upper}/${lower}`)
})

test('a reading is written the way its kind is', () => {
  useLanguage('de', ['de-DE'])
  assert.equal(formatReading({ kind: 'weight', value: 80 }), '80,0 kg')
  assert.equal(formatReading({ kind: 'blood_pressure', value: 124, lower: 81 }), '124/81 mmHg')
  assert.equal(formatReading({ kind: 'resting_pulse', value: 58 }), '58 /min')
  assert.equal(formatReading({ kind: 'temperature', value: 36.8 }), '36,8 °C')
  assert.equal(formatReading({ kind: 'waist', value: 92 }), '92 cm')
  assert.equal(formatReading({ kind: 'waist', value: 92.5 }), '92,5 cm')
  // As fine as it is kept: a scale that shows 50 grams and a basal thermometer are not cut to a tenth.
  assert.deepEqual([formatReading({ kind: 'weight', value: 79.65 }), formatReading({ kind: 'temperature', value: 36.65 })], ['79,65 kg', '36,65 °C'])
  assert.equal(formatReading({ kind: 'body_fat', value: 18 }), '18,0 %')
  useLanguage('en', ['en-GB'])
  assert.equal(formatReading({ kind: 'resting_pulse', value: 58 }), '58 bpm')
  assert.equal(formatReading({ kind: 'blood_pressure', value: 124.5, lower: 81 }), '124.5/81 mmHg')
})

test('a mean is a round number where single readings are whole numbers', () => {
  useLanguage('de', ['de-DE'])
  assert.equal(meanReading('blood_pressure', 124.33, 80.67), '124/81 mmHg')
  assert.equal(meanReading('resting_pulse', 58.5), '59 /min')
  assert.equal(meanReading('weight', 79.64), '79,6 kg')
})

test('waist to height needs a height', () => {
  assert.equal(waistToHeight(90, 180), 0.5)
  assert.equal(waistToHeight(90, null), null)
})

test('a second value is drawn on the same scale as the first', () => {
  const { points, under, low, high } = curve([{ value: 120, lower: 80 }, { value: null }, { value: 130, lower: 90 }], 100)
  assert.deepEqual([low, high], [80, 130])
  assert.deepEqual([points.map((p) => p.x), under.map((p) => p.x)], [[0.5, 2.5], [0.5, 2.5]])
  assert.deepEqual([points[1].y, under[0].y], [12, 88]) // the highest upper value at the top, the lowest lower one at the bottom
  assert.ok(under[1].y > points[0].y, '90 lies below 120')
})
