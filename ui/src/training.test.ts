import assert from 'node:assert/strict'
import { test } from 'node:test'
import type { Workout, WorkoutSet } from './api.ts'
import { catalogs, useLanguage } from './i18n.ts'
import { asTemplate, before, certainty, describeSet, endOf, durationField, durationText, groupSets, exerciseLines, inOrder, parseDuration, running, sharedNotes, summary, titleAfterAdding, toRow, toSet } from './training.ts'

const blank: WorkoutSet = {
  exercise: 'Bankdrücken', kind: 'strength', weight: null, assist: null, reps: null, duration: null, distance: null, speed: null,
  level: null, ascent: null, heart_rate: null, kcal: null, note: '',
}
const bench = (weight: number, reps: number): WorkoutSet => ({ ...blank, weight, reps })
const german = () => useLanguage('de', ['de-DE'])
const english = () => useLanguage('en', ['en-US'])
const cross: WorkoutSet = { ...blank, exercise: 'Crosstrainer', kind: 'cardio', duration: 1200, distance: 3100, level: 8, kcal: 180 }

test('reads a duration as minutes or as a clock', () => {
  german()
  assert.equal(parseDuration('20'), 1200)
  assert.equal(parseDuration('7,5'), 450)
  english()
  assert.equal(parseDuration('7.5'), 450)
  assert.equal(parseDuration('7,5'), 450)
  assert.equal(parseDuration('20:30'), 1230)
  assert.equal(parseDuration('0:45'), 45)
  assert.equal(parseDuration('1:05:00'), 3900)
  assert.equal(parseDuration('  '), null)
  for (const nonsense of ['abc', '1:75', '1:2:3:4', '-5', '1:-5', '5:', ':30', '1,5:30']) assert.ok(Number.isNaN(parseDuration(nonsense)), nonsense)
})

test('writes a duration back the way it can be read again', () => {
  for (const seconds of [45, 60, 1200, 1230, 3599, 3600, 3900, 86399]) assert.equal(parseDuration(durationField(seconds)), seconds)
  assert.equal(durationField(1200), '20')
  assert.equal(durationField(1230), '20:30')
  assert.equal(durationField(45), '0:45')
  assert.equal(durationField(3900), '1:05:00')
  assert.equal(durationField(null), '')
})

test('names a duration in words', () => {
  assert.equal(durationText(45), '45 s')
  assert.equal(durationText(1200), '20 min')
  assert.equal(durationText(1230), '20:30 min')
  assert.equal(durationText(3900), '1:05 h')
  assert.equal(durationText(3930), '1:05:30 h')
})

const pullUp = (reps: number): WorkoutSet => ({ ...blank, exercise: 'Klimmzüge', assist: 30, reps })
const dip = (reps: number): WorkoutSet => ({ ...blank, exercise: 'Dips', assist: 30, reps })

test('all sets of one exercise share a block, however they alternate with others', () => {
  const blocks = groupSets([bench(60, 10), { ...bench(60, 8), exercise: 'bankdrücken' }, cross, bench(40, 12)])
  assert.deepEqual(blocks.map((b) => [b.exercise, b.kind, b.sets.length, b.places]), [['Bankdrücken', 'strength', 3, [0, 1, 3]], ['Crosstrainer', 'cardio', 1, [2]]])
  const superset = groupSets([pullUp(15), dip(15), pullUp(14), dip(13), pullUp(12), dip(11)])
  assert.deepEqual(superset.map((b) => [b.exercise, b.sets.map((set) => set.reps), b.places]), [['Klimmzüge', [15, 14, 12], [0, 2, 4]], ['Dips', [15, 13, 11], [1, 3, 5]]])
  // The same name as another kind of exercise is another exercise.
  assert.equal(groupSets([bench(60, 10), { ...bench(60, 10), kind: 'functional' }]).length, 2)
})

test('the sets go back in the order they were done', () => {
  const row = (place: number | null, value: string) => ({ place, value })
  // Untouched: a superset keeps alternating.
  assert.deepEqual(inOrder([[row(0, 'a1'), row(2, 'a2'), row(4, 'a3')], [row(1, 'b1'), row(3, 'b2'), row(5, 'b3')]]), ['a1', 'b1', 'a2', 'b2', 'a3', 'b3'])
  // A set added to an exercise follows the one above it, a removed one leaves no gap.
  assert.deepEqual(inOrder([[row(0, 'a1'), row(2, 'a2'), row(null, 'a3')], [row(3, 'b2')]]), ['a1', 'a2', 'a3', 'b2'])
  // A new exercise comes after everything that was there, in the order of the form.
  assert.deepEqual(inOrder([[row(null, 'new1'), row(null, 'new2')], [row(0, 'a1')], [row(null, 'other')]]), ['a1', 'new1', 'new2', 'other'])
  assert.deepEqual(inOrder([]), [])
})

test('a workout of several exercises is listed exercise by exercise', () => {
  german()
  const session = { ...visit('18:10'), sets: [cross, pullUp(15), dip(15), pullUp(15), dip(12), bench(12.5, 15), bench(12.5, 15), bench(12.5, 15), { ...blank, exercise: 'Stretching', kind: 'functional' as const }] }
  assert.deepEqual(exerciseLines(session), [
    { exercise: 'Crosstrainer', sets: '20 min · 3,1 km · Stufe 8' },
    { exercise: 'Klimmzüge', sets: '2 × 30 kg Hilfe × 15' },
    { exercise: 'Dips', sets: '30 kg Hilfe × 15, 30 kg Hilfe × 12' },
    { exercise: 'Bankdrücken', sets: '3 × 12,5 kg × 15' },
    { exercise: 'Stretching', sets: '' },
  ])
  assert.deepEqual(exerciseLines(visit('18:10')), []) // one exercise is described by the line of the workout itself
  english()
  const many = { ...visit('18:10'), sets: [cross, ...[10, 9, 8, 7, 6, 5].map((reps) => bench(60, reps))] }
  assert.equal(exerciseLines(many)[1].sets, '60 kg × 10, 60 kg × 9, 60 kg × 8, 60 kg × 7, +2')
})

test('a note that every set of an exercise repeats is kept once', () => {
  const each = (note: string) => ({ ...bench(12.5, 15), note })
  assert.deepEqual(sharedNotes([each('je Hantel'), each('je Hantel'), each('je Hantel')]).map((set) => set.note), ['je Hantel', '', ''])
  assert.deepEqual(sharedNotes([each('je Hantel'), each('letzter Satz schwer')]).map((set) => set.note), ['je Hantel', 'letzter Satz schwer'])
  assert.deepEqual(sharedNotes([each('je Hantel'), each('')]).map((set) => set.note), ['je Hantel', ''])
  assert.deepEqual(sharedNotes([each('je Hantel')]).map((set) => set.note), ['je Hantel'])
})

const visit = (time: string, day = '2026-12-29'): Workout => ({ id: Number(time.replace(':', '')), day, time, ended: null, name: 'Crosstrainer', note: '', kcal: null, source: 'manual', sets: [cross] })

test('a workout begun within the last three hours of today is still running', () => {
  const today = '2026-12-29'
  assert.equal(running([visit('18:10')], today, today, '18:25')?.time, '18:10')
  assert.equal(running([visit('06:00'), visit('18:10')], today, today, '18:25')?.time, '18:10') // the latest one
  assert.equal(running([visit('18:10')], today, today, '21:10')?.time, '18:10')
  assert.equal(running([visit('18:10')], today, today, '21:11'), null) // the evening walk is a workout of its own
  assert.equal(running([visit('18:10'), visit('19:00')], today, today, '18:48')?.time, '18:10') // one planned for later is not running
  assert.equal(running([visit('18:10', '2026-12-28')], '2026-12-28', today, '18:25'), null) // filling in another day
  assert.equal(running([], today, today, '18:25'), null)
})

test('a workout named after its only exercise needs another title once more is added', () => {
  english()
  assert.equal(titleAfterAdding(visit('18:10')), 'Workout')
  assert.equal(titleAfterAdding({ ...visit('18:10'), name: 'crosstrainer ' }), 'Workout')
  assert.equal(titleAfterAdding({ ...visit('18:10'), name: 'Upper body' }), '') // a title somebody chose stays
  german()
  assert.equal(titleAfterAdding({ ...visit('18:10'), sets: [cross, bench(60, 10)], name: 'Bankdrücken' }), 'Training')
})

test('a form row becomes a set and comes back unchanged', () => {
  english()
  assert.equal(toRow(cross).distance, '3.1')
  assert.deepEqual(toSet('Crosstrainer', 'cardio', toRow(cross)), cross)
  assert.deepEqual(toSet('Bench press', 'strength', { ...toRow(blank), weight: '62.5', reps: '8' }), { ...bench(62.5, 8), exercise: 'Bench press' })
  assert.equal(toRow(pullUp(15)).assist, '30')
  assert.deepEqual(toSet('Klimmzüge', 'strength', toRow(pullUp(15))), pullUp(15))
  assert.match(toSet('Klimmzüge', 'strength', { ...toRow(blank), assist: '501' }) as string, /assist/)
  for (const use of [english, german]) {
    use()
    const far = { ...cross, distance: 123450, weight: 987.5, speed: 12.34, ascent: 1234, kcal: 1250 } // nothing in a row may read as thousands
    assert.deepEqual(toSet('Crosstrainer', 'cardio', toRow(far)), far)
  }
  german()
  const row = toRow(cross)
  assert.equal(row.duration, '20')
  assert.equal(row.distance, '3,1')
  assert.equal(row.weight, '')
  assert.deepEqual(toSet('Crosstrainer', 'cardio', row), cross)
  assert.deepEqual(toSet(' Bankdrücken ', 'strength', { ...toRow(blank), weight: '62,5', reps: '8' }), bench(62.5, 8))
})

test('a form row with an impossible value yields a message instead', () => {
  english()
  assert.match(toSet('Bench press', 'strength', { ...toRow(blank), reps: '7.5' }) as string, /repetitions/)
  assert.match(toSet('  ', 'strength', toRow(blank)) as string, /exercise/)
  german()
  const row = toRow(blank)
  assert.match(toSet('Bankdrücken', 'strength', { ...row, reps: '7,5' }) as string, /Wiederholungen/)
  assert.match(toSet('Bankdrücken', 'strength', { ...row, weight: 'viel' }) as string, /Gewicht/)
  assert.match(toSet('Bankdrücken', 'strength', { ...row, duration: '1:75' }) as string, /Dauer/)
  assert.match(toSet('Laufband', 'cardio', { ...row, heart_rate: '400' }) as string, /Puls/)
  assert.match(toSet('  ', 'strength', row) as string, /Übung/)
})

test('energy is exact, about or at least', () => {
  assert.equal(certainty({ estimated: 0, complete: true }), 'exact')
  assert.equal(certainty({ estimated: 228, complete: true }), 'about')
  assert.equal(certainty({ estimated: 50, complete: false }), 'atLeast') // a lower bound stays one, estimated or not
  assert.equal(certainty({ estimated: 0, missing: 0 }), 'exact')
  assert.equal(certainty({ estimated: 228, missing: 0 }), 'about')
  assert.equal(certainty({ estimated: 228, missing: 1 }), 'atLeast')
  german()
  assert.deepEqual(['exact', 'about', 'atLeast'].map((how) => catalogs.de.day.burned('346', how as 'exact')), ['Training: 346 kcal verbrannt', 'Training: ca. 346 kcal verbrannt', 'Training: mind. 346 kcal verbrannt'])
})

test('repeating a workout takes what was planned, not what was measured', () => {
  const measured = { ...cross, heart_rate: 142, kcal: 180, note: 'Intervalle' }
  const again = asTemplate({ ...visit('18:10'), name: 'Oberkörper', note: 'müde', kcal: 420, ended: '19:16', sets: [measured, pullUp(15), { ...bench(12.5, 15), note: 'je Hantel' }] })
  assert.equal(again.name, 'Oberkörper')
  // What a machine showed came with a remark about that run; a remark on a planned set stays.
  assert.deepEqual(again.sets, [{ ...cross, heart_rate: null, kcal: null, note: '' }, pullUp(15), { ...bench(12.5, 15), note: 'je Hantel' }])
  assert.deepEqual(Object.keys(again), ['name', 'sets']) // day, time, end, energy and note belong to the day it was done
})

test('next to a set stands what that set was last time', () => {
  german()
  const last = [pullUp(15), pullUp(12)]
  assert.equal(before(last, 0), '30 kg Hilfe × 15')
  assert.equal(before(last, 1), '30 kg Hilfe × 12')
  assert.equal(before(last, 2), '') // a third set today has nothing to compare with
  assert.equal(before([], 0), '')
})

test('a workout ends after it began', () => {
  assert.equal(endOf('18:10', '19:16'), '19:16')
  assert.equal(endOf('18:10', ''), null)
  assert.equal(endOf('18:10', '18:10'), undefined)
  assert.equal(endOf('18:10', '07:10'), undefined)
})

test('describes a set and a workout by what is known', () => {
  english()
  assert.equal(describeSet(bench(62.5, 8)), '62.5 kg × 8')
  assert.equal(describeSet({ ...blank, reps: 12 }), '12 reps')
  assert.equal(describeSet(pullUp(15)), '30 kg assist × 15')
  assert.equal(describeSet({ ...blank, assist: 30 }), '30 kg assist')
  assert.equal(describeSet({ ...bench(10, 8), assist: 20 }), '10 kg × 8 · 20 kg assist')
  assert.equal(describeSet({ ...blank, kind: 'cardio', duration: 5400, distance: 6200, ascent: 310, heart_rate: 118, speed: 4.1, level: 3 }), '1:30 h · 6.2 km · 4.1 km/h · level 3 · 310 m up · pulse 118')
  const session = { id: 1, day: '2026-12-27', time: '07:30', name: 'Upper body', note: '', kcal: null, source: 'manual' as const, sets: [bench(60, 10), bench(60, 8), cross] }
  assert.equal(summary(session), '2 exercises, 3 sets')
  assert.equal(summary({ ...session, sets: [bench(60, 10), bench(60, 8)] }), 'Bankdrücken, 2 sets')
  german()
  assert.equal(describeSet(bench(62.5, 8)), '62,5 kg × 8')
  assert.equal(describeSet({ ...blank, reps: 12 }), '12 Wdh.')
  assert.equal(describeSet({ ...blank, weight: 20 }), '20 kg')
  assert.equal(describeSet(cross), '20 min · 3,1 km · Stufe 8')
  assert.equal(describeSet({ ...blank, kind: 'cardio', duration: 5400, distance: 6200, ascent: 310, heart_rate: 118, speed: 4.1 }), '1:30 h · 6,2 km · 4,1 km/h · 310 Hm · Puls 118')
  assert.equal(describeSet(blank), '')
  const workout = { id: 1, day: '2026-12-27', time: '07:30', ended: null, name: 'Oberkörper', note: '', kcal: null, source: 'manual' as const, sets: [bench(60, 10), bench(60, 8), cross] }
  assert.equal(summary(workout), '2 Übungen, 3 Sätze')
  assert.equal(summary({ ...workout, sets: [bench(60, 10), bench(60, 8)] }), 'Bankdrücken, 2 Sätze')
  assert.equal(summary({ ...workout, sets: [cross] }), '20 min · 3,1 km · Stufe 8')
  assert.equal(summary({ ...workout, name: 'Abends', sets: [{ ...cross, exercise: 'Abends' }] }), '20 min · 3,1 km · Stufe 8')
})
