import assert from 'node:assert/strict'
import { test } from 'node:test'
import { follower, page, type Source } from './live.ts'

/** A stream the test speaks through. */
function fake() {
  const listeners: Record<string, (event: { data: string }) => void> = {}
  const source = {
    readyState: 1,
    addEventListener: (type: string, listener: (event: { data: string }) => void) => void (listeners[type] = listener),
    close: () => void (source.readyState = 2),
  }
  return { source, say: (type: string, data = '1') => listeners[type]({ data }) }
}

function following() {
  const streams: ReturnType<typeof fake>[] = []
  const heard: string[] = []
  const follow = follower(
    (): Source => (streams.push(fake()), streams.at(-1)!.source),
    { build: (served) => heard.push('build ' + served), changed: () => heard.push('changed') },
  )
  return { streams, heard, follow }
}

test('a page names itself the way the server accepts', () => {
  assert.match(page, /^[a-z0-9]{16}$/)
})

test('a page hears what changed elsewhere and which script the server serves', () => {
  const { streams, heard, follow } = following()
  follow.start()
  streams[0].say('build', 'index-a.js')
  assert.deepEqual(heard, ['build index-a.js']) // connecting for the first time is no news about the diary
  streams[0].say('changed')
  assert.deepEqual(heard.splice(0), ['build index-a.js', 'changed'])
})

test('after a break the page asks again, because it may have missed something', () => {
  const { streams, heard, follow } = following()
  follow.start()
  streams[0].say('build', 'index-a.js')
  streams[0].say('build', 'index-b.js') // the browser connected again, the server has been updated meanwhile
  assert.deepEqual(heard, ['build index-a.js', 'build index-b.js', 'changed'])
})

test('following twice opens one stream, and a stopped or refused one is begun anew', () => {
  const { streams, follow } = following()
  follow.start()
  follow.start()
  assert.equal(streams.length, 1)
  follow.stop()
  assert.equal(streams[0].source.readyState, 2)
  follow.start()
  assert.equal(streams.length, 2)
  streams[1].source.readyState = 2 // the server refused: signed out, or too many pages
  follow.start()
  assert.equal(streams.length, 3)
  follow.stop()
  follow.stop() // twice is fine
})
