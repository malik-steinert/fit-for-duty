import assert from 'node:assert/strict'
import { test } from 'node:test'
import type { AccessKey } from './api.ts'
import { useLanguage } from './i18n.ts'
import { exampleOf, keyLine } from './keys.ts'

const key = (change: Partial<AccessKey> = {}): AccessKey => ({ id: 1, name: 'Home Assistant', write: false, created: '2026-12-29T17:40:00.000Z', used: '', ...change })

test('a key says since when there is one and when it was last used', () => {
  useLanguage('de', ['de-DE'])
  assert.equal(keyLine(key()), 'angelegt am 29.12.2026 · noch nie benutzt')
  assert.equal(keyLine(key({ used: '2027-01-03' })), 'angelegt am 29.12.2026 · zuletzt benutzt am 3.1.2027')
  useLanguage('en', ['en-GB'])
  assert.equal(keyLine(key({ used: '2027-01-03' })), 'created on 29/12/2026 · last used on 03/01/2027')
})

test('the example is a request that can be pasted as it is', () => {
  assert.equal(exampleOf('https://fit.example', 'ffd_ABC', '2026-12-29'), 'curl -H "Authorization: Bearer ffd_ABC" https://fit.example/api/days/2026-12-29')
})
