import assert from 'node:assert/strict'
import { test } from 'node:test'
import { useLanguage } from './i18n.ts'
import { axis, reached } from './progress.ts'

const set = (weight: number | null, reps: number | null, assist: number | null = null) =>
  ({ exercise: 'x', kind: 'strength' as const, weight, assist, reps, duration: null, distance: null, speed: null, level: null, ascent: null, heart_rate: null, kcal: null, note: '' })

test('what a day reached is its best set, or the sum of what adds up', () => {
  useLanguage('de', ['de-DE'])
  assert.equal(reached('weight', { value: 20, top: set(20, 15) }), '20 kg × 15')
  assert.equal(reached('assist', { value: 42, top: set(null, 12, 42) }), '42 kg Hilfe × 12')
  assert.equal(reached('reps', { value: 25, top: set(null, 25) }), '25 Wdh.')
  assert.equal(reached('duration', { value: 150, top: null }), '2:30 min')
  assert.equal(reached('distance', { value: 6500, top: null }), '6,5 km')
  assert.equal(reached('weight', { value: null, top: null }), '')
})

test('the chart counts in the unit people read', () => {
  assert.deepEqual(axis('weight'), { per: 1, least: 5 })
  assert.deepEqual(axis('distance'), { per: 1000, least: 1 }) // metres are shown as kilometres
  assert.deepEqual(axis('duration'), { per: 60, least: 5 }) // seconds as minutes
})
