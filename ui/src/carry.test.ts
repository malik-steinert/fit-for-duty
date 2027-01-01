import assert from 'node:assert/strict'
import { test } from 'node:test'
import { carried, pack, remember, unpack } from './carry.ts'

test('what one page hands over the next one reads', () => {
  const now = 1_800_000_000_000
  assert.deepEqual(unpack(pack({ day: '2026-12-24', range: 30, scroll: 412 }, now), now + 900), { day: '2026-12-24', range: 30, scroll: 412 })
})

test('only a page that follows at once takes it, and only what pack wrote', () => {
  const now = 1_800_000_000_000
  const packed = pack({ day: '2026-12-24' }, now)
  assert.deepEqual(unpack(packed, now + 59_000), { day: '2026-12-24' })
  assert.deepEqual(unpack(packed, now + 60_000), {}) // opened again later: starts at today
  assert.deepEqual(unpack(packed, now - 1), {}) // a clock that went back
  for (const other of [null, '', 'not JSON', '{}', '[]', 'null', '{"at":"now","values":{}}', `{"at":${now},"values":[1]}`, `{"at":${now},"values":null}`, `{"at":${now}}`])
    assert.deepEqual(unpack(other, now), {}, String(other))
})

test('a value is only used if it is what the reader expects', () => {
  // Nothing was handed to this test, so nothing is carried, whatever is asked for.
  assert.equal(carried('day', (value): value is string => typeof value === 'string'), undefined)
  remember('day', '2026-12-24') // noting something for the next page does not change what this one was given
  assert.equal(carried('day', (value): value is string => typeof value === 'string'), undefined)
  remember('day', undefined)
})
