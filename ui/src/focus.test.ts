import assert from 'node:assert/strict'
import { test } from 'node:test'
import { rememberFocus } from './focus.ts'

/** What this needs of a page: something that has the keyboard, and a body that has it when nothing else does. */
function page() {
  const focused: string[] = []
  const element = (name: string, onPage = true) => ({ isConnected: onPage, focus: () => focused.push(name) })
  const body = element('body')
  return { focused, element, doc: { body, activeElement: body as ReturnType<typeof element> | null } }
}

test('the keyboard goes back to where it was before a sheet opened', () => {
  const { doc, element, focused } = page()
  doc.activeElement = element('the button that opened the sheet')
  const giveBack = rememberFocus(doc)
  doc.activeElement = element('a field in the sheet')
  giveBack()
  assert.deepEqual(focused, ['the button that opened the sheet'])
})

test('what is no longer on the page cannot take the keyboard, and the page itself never had it', () => {
  const { doc, element, focused } = page()
  doc.activeElement = element('a row that was deleted in the sheet', false)
  rememberFocus(doc)()
  doc.activeElement = doc.body
  rememberFocus(doc)()
  doc.activeElement = null
  rememberFocus(doc)()
  assert.deepEqual(focused, [])
})
