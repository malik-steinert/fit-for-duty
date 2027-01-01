import assert from 'node:assert/strict'
import { test } from 'node:test'
import { useLanguage } from './i18n.ts'
import { minuteLines, spanText, workoutLine } from './trained.ts'

test('a time span reads in minutes, and in hours from one hour on', () => {
  assert.equal(spanText(45 * 60), '45 min')
  assert.equal(spanText(66 * 60), '1 h 6 min')
  assert.equal(spanText(2 * 3600), '2 h')
  assert.equal(spanText(89), '1 min') // whole minutes
})

test('the chart of the minutes has two or three round lines', () => {
  assert.deepEqual(minuteLines(32), [15, 30])
  assert.deepEqual(minuteLines(71), [30, 60])
  assert.deepEqual(minuteLines(200), [60, 120, 180])
  assert.deepEqual(minuteLines(10), [5])
})

test('a workout in one line says when, how long, how much and what it burned', () => {
  useLanguage('de', ['de-DE'])
  const workout = { id: 1, name: 'Oberkörper', time: '18:10', ended: '19:25', seconds: 4500, exercises: 6, sets: 18, burned: { kcal: 284.6, estimated: 160, complete: true, needs: '' } }
  assert.equal(workoutLine(workout), '18:10–19:25 · 1 h 15 min · 6 Übungen, 18 Sätze · ca. 285 kcal')
  assert.equal(workoutLine({ ...workout, ended: null, seconds: null, exercises: 1, sets: 1, burned: { kcal: 130, estimated: 0, complete: false, needs: 'end' } }), '18:10 · 1 Übung, 1 Satz · mind. 130 kcal')
  assert.equal(workoutLine({ ...workout, burned: { kcal: null, estimated: 0, complete: false, needs: 'weight' } }), '18:10–19:25 · 1 h 15 min · 6 Übungen, 18 Sätze')
})
