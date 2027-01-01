import assert from 'node:assert/strict'
import { test } from 'node:test'
import { behind, idle, scriptOf } from './fresh.ts'

test('a page knows its script by the name the build gave it', () => {
  assert.equal(scriptOf('https://diary.example/assets/index-BcwNXr-o.js'), 'index-BcwNXr-o.js')
  // Where the page is not a build, there is nothing to compare: the dev server, a test.
  for (const other of ['http://localhost:5173/src/fresh.ts', 'file:///home/someone/ui/src/fresh.ts', '']) assert.equal(scriptOf(other), '', other)
})

test('a page is behind when the server serves another script than the one it runs', () => {
  assert.equal(behind('index-old.js', 'index-new.js', null), true)
  assert.equal(behind('index-new.js', 'index-new.js', null), false)
  // A server that does not say, and a page that does not know its script, are left alone.
  assert.equal(behind('index-old.js', null, null), false)
  assert.equal(behind('index-old.js', '', null), false)
  assert.equal(behind('', 'index-new.js', null), false)
  // Loading again is tried once per script: a cache in between that keeps the old page must not make it spin.
  assert.equal(behind('index-old.js', 'index-new.js', 'index-new.js'), false)
  assert.equal(behind('index-old.js', 'index-newer.js', 'index-new.js'), true)
})

test('a page is only replaced when nobody is in the middle of something', () => {
  const nothing = { sheet: false, menu: false, typing: false, notice: false }
  const now = 1_800_000_000_000
  assert.equal(idle(now, now - 5000, nothing), true)
  assert.equal(idle(now, now - 4999, nothing), false) // just touched: a tap may be on its way
  for (const busy of ['sheet', 'menu', 'typing', 'notice'] as const) assert.equal(idle(now, now - 60_000, { ...nothing, [busy]: true }), false, busy)
})
