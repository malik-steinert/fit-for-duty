import assert from 'node:assert/strict'
import { test } from 'node:test'
import { useLanguage } from './i18n.ts'
import { costOf, formatCost, readPrice } from './usage.ts'

const row = (requests: number, failed: number, costed: number, cost: number) => ({ requests, failed, tokens_in: 0, tokens_out: 0, cost, costed })

test('a cost is only as complete as the requests it covers', () => {
  assert.deepEqual(costOf(row(8, 1, 7, 0.78)), { how: 'exact', usd: 0.78 }) // the failed one was answered by nobody
  assert.deepEqual(costOf(row(8, 1, 6, 0.5)), { how: 'atLeast', usd: 0.5, missing: 1 })
  assert.deepEqual(costOf(row(3, 0, 0, 0)), { how: 'none', usd: 0 })
  assert.deepEqual(costOf(row(0, 0, 0, 0)), { how: 'none', usd: 0 })
})

test('small amounts keep the digits that tell them apart', () => {
  useLanguage('de', ['de-DE'])
  assert.equal(formatCost(0.7844), '0,7844\u00a0$')
  assert.equal(formatCost(0.008), '0,008\u00a0$')
  assert.equal(formatCost(12.3456), '12,35\u00a0$')
  assert.equal(formatCost(0), '0,00\u00a0$')
  useLanguage('en', ['en-GB'])
  assert.equal(formatCost(0.7844), 'US$0.7844')
})

test('a price field is empty, a number from zero, or wrong', () => {
  useLanguage('de', ['de-DE'])
  assert.equal(readPrice(' '), null)
  assert.equal(readPrice('4'), 4)
  assert.equal(readPrice('0,25'), 0.25)
  assert.equal(readPrice('0.25'), 0.25)
  assert.ok(Number.isNaN(readPrice('-1')))
  assert.ok(Number.isNaN(readPrice('vier')))
})
