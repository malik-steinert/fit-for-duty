import assert from 'node:assert/strict'
import { test } from 'node:test'
import { squareOf } from './photo.ts'

test('a profile picture is the middle square of a photo', () => {
  assert.deepEqual(squareOf(4000, 3000), { x: 500, y: 0, side: 3000 }) // landscape: the sides go
  assert.deepEqual(squareOf(3000, 4000), { x: 0, y: 500, side: 3000 }) // portrait: top and bottom go
  assert.deepEqual(squareOf(256, 256), { x: 0, y: 0, side: 256 })
  assert.deepEqual(squareOf(101, 100), { x: 0, y: 0, side: 100 }) // whole pixels
})
