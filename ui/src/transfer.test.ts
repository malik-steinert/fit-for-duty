import assert from 'node:assert/strict'
import { test } from 'node:test'
import type { Imported } from './api.ts'
import { useLanguage } from './i18n.ts'
import { importLines, importSummary, somethingNew } from './transfer.ts'

const file = (change: Partial<Imported> = {}): Imported => ({
  from: 'morgan', exported: '2026-12-29T10:00:00.000Z', saved: false, settings: [],
  entries: { new: 0, known: 0 }, workouts: { new: 0, known: 0 }, measurements: { new: 0, known: 0 }, goals: { new: 0, known: 0 }, ...change,
})

test('a file is shown kind by kind, with what is new and what is here already', () => {
  useLanguage('de', ['de-DE'])
  const lines = importLines(file({ entries: { new: 1312, known: 4 }, workouts: { new: 2, known: 0 }, goals: { new: 0, known: 3 }, settings: ['height', 'picture'] }))
  assert.deepEqual(lines, [
    { kind: 'Essen und Trinken', tally: '1.312 neu, 4 schon vorhanden' },
    { kind: 'Trainings', tally: '2 neu' },
    { kind: 'Ziele', tally: '3 schon vorhanden' },
    { kind: 'Einstellungen', tally: 'Körpergröße, Profilbild' },
  ]) // no line for measurements: the file has none
})

test('whether a file brings anything decides whether it can be read in', () => {
  assert.equal(somethingNew(file()), false)
  assert.equal(somethingNew(file({ entries: { new: 0, known: 12 } })), false)
  assert.equal(somethingNew(file({ measurements: { new: 1, known: 0 } })), true)
  assert.equal(somethingNew(file({ settings: ['born'] })), true)
})

test('after reading in, one sentence says what came', () => {
  useLanguage('de', ['de-DE'])
  assert.equal(importSummary(file({ entries: { new: 14, known: 2 }, workouts: { new: 1, known: 0 }, settings: ['height', 'born'] })),
    'Eingelesen: 15 Einträge, 2 Einstellungen.')
  assert.equal(importSummary(file({ goals: { new: 1, known: 0 } })), 'Eingelesen: 1 Eintrag.')
  assert.equal(importSummary(file({ settings: ['picture'] })), 'Eingelesen: 1 Einstellung.')
  assert.equal(importSummary(file({ entries: { new: 0, known: 2 } })), 'Alles aus dieser Datei war schon hier.')
})
