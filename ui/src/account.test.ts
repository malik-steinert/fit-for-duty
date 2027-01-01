import assert from 'node:assert/strict'
import { test } from 'node:test'
import { nameMax, namePattern, nameProblem, passwordLength, passwordProblem, readName } from './account.ts'
import { catalogs, t } from './i18n.ts'

test('a name is read as the server reads it: without the space around it, in small letters', () => {
  assert.deepEqual([readName('  Morgan '), readName('J.Doe@Example.org'), readName('   ')], ['morgan', 'j.doe@example.org', ''])
})

test('a name the server takes has no problem', () => {
  for (const name of ['morgan', ' Morgan ', 'a', '7of9', 'j.doe@example.org', 'a_b-c', 'a'.repeat(nameMax)]) assert.equal(nameProblem(name), '', name)
  assert.equal(nameProblem(''), '', 'an empty field says itself that it is required')
})

test('a name the server refuses is refused here, with the reason', () => {
  assert.equal(nameProblem('a'.repeat(nameMax + 1)), t.rules.nameLong(nameMax))
  for (const name of ['.morgan', '-m', '@home', '_', '   ']) assert.equal(nameProblem(name), t.rules.nameStart, name)
  assert.equal(nameProblem('mor gan'), t.rules.nameCharacters(t.rules.space))
  assert.equal(nameProblem('jörg!müller'), t.rules.nameCharacters('ö ! ü'), 'each strange character once, in the order they come')
  assert.equal(nameProblem('a/b/c'), t.rules.nameCharacters('/'))
  assert.equal(nameProblem('émile'), t.rules.nameStart, 'the first problem a person meets is said')
})

test('the pattern holds exactly the longest name', () => {
  assert.equal(namePattern.test('a'.repeat(nameMax)), true)
  assert.equal(namePattern.test('a'.repeat(nameMax + 1)), false)
})

test('a password is measured in characters, as the server counts them', () => {
  const { min, max } = passwordLength
  assert.equal(passwordProblem(''), '')
  assert.equal(passwordProblem('a'.repeat(min)), '')
  assert.equal(passwordProblem('a'.repeat(max)), '')
  assert.equal(passwordProblem('a'.repeat(min - 1)), t.rules.passwordShort(min, 1))
  assert.equal(passwordProblem('abc'), t.rules.passwordShort(min, min - 3))
  assert.equal(passwordProblem('a'.repeat(max + 1)), t.rules.passwordLong(max))
  assert.equal(passwordProblem('🖖'.repeat(min)), '', 'a sign outside the basic plane is one character, not two')
  assert.equal(passwordProblem('🖖'.repeat(min - 1)), t.rules.passwordShort(min, 1))
  assert.equal(passwordProblem(' '.repeat(min)), '', 'the server does not trim a password')
})

test('every language says every reason, with the numbers in it', () => {
  for (const [language, texts] of Object.entries(catalogs)) {
    const said = [texts.rules.nameLong(64), texts.rules.passwordShort(10, 3), texts.rules.passwordShort(10, 1), texts.rules.passwordLong(200), texts.rules.nameCharacters('ö')]
    for (const [text, part] of [[said[0], '64'], [said[1], '10'], [said[1], '3'], [said[2], '10'], [said[3], '200'], [said[4], 'ö']]) assert.ok(text.includes(part), `${language}: ${text}`)
    assert.notEqual(said[1], said[2], language)
    assert.ok(texts.rules.nameStart && texts.rules.space, language)
  }
})
