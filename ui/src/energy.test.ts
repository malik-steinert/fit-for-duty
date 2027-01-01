import assert from 'node:assert/strict'
import { test } from 'node:test'
import { needSure, readBalance, sureWord } from './energy.ts'
import { useLanguage } from './i18n.ts'

test('a balance reads as a deficit or a surplus', () => {
  assert.deepEqual(readBalance(-1712.6, { complete: true }), { kind: 'deficit', kcal: 1713, how: 'about' })
  assert.deepEqual(readBalance(240.2, { complete: true }), { kind: 'surplus', kcal: 240, how: 'about' })
  assert.deepEqual(readBalance(0.3, { complete: true }), { kind: 'even', kcal: 0, how: 'about' })
  // A workout that burned more than is known makes the deficit larger and the surplus smaller.
  assert.deepEqual(readBalance(-500, { complete: false }), { kind: 'deficit', kcal: 500, how: 'atLeast' })
  assert.deepEqual(readBalance(500, { complete: false }), { kind: 'surplus', kcal: 500, how: 'atMost' })
})

test('what a day cost is an estimate, or a lower bound', () => {
  assert.equal(needSure({ complete: true }), 'about')
  assert.equal(needSure({ complete: false }), 'atLeast')
  useLanguage('de', ['de-DE'])
  assert.deepEqual((['exact', 'about', 'atLeast', 'atMost'] as const).map(sureWord), ['', 'ca.', 'mind.', 'max.'])
})
