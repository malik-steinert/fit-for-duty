import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { test } from 'node:test'

// The server calls the day a request looks back from "today" on every route, see lookBack in internal/app/overview.go. A request
// that names it differently is answered with an error, which no other test here would notice.
test('every request that looks back names its day today', () => {
  const source = readFileSync(new URL('api.ts', import.meta.url), 'utf8')
  const asking = source.split('\n').filter((line) => /'GET', `\/api\/[a-z/]+\?/.test(line))
  const routes = asking.map((line) => line.match(/`\/api\/([a-z/]+)\?/)![1]).sort()
  assert.deepEqual(routes, ['admin/usage', 'exercises', 'exercises', 'history', 'measurements', 'progress', 'suggestions', 'training', 'workouts'])
  for (const line of asking) assert.match(line, /today=\$\{today\}|URLSearchParams\(\{ (exercise, )?today,/, line.trim())
})
