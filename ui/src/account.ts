import { t } from './i18n.ts'

/**
 * What a username and a password have to look like. The server decides (internal/app/users.go); these are its rules,
 * said before anything is sent, and a test on the server compares the two.
 */
export const namePattern = /^[a-z0-9][a-z0-9._@-]{0,63}$/
export const nameMax = 64
export const passwordLength = { min: 10, max: 200 }

/** A name as the server reads it: without the space around it, in small letters. */
export const readName = (typed: string) => typed.trim().toLowerCase()

/** What is wrong with a name, in words; empty when nothing is, and for an empty field, which says itself that it is required. */
export function nameProblem(typed: string): string {
  const name = readName(typed)
  if (typed === '' || namePattern.test(name)) return ''
  if (!/^[a-z0-9]/.test(name)) return t.rules.nameStart
  const strange = [...new Set(name.match(/[^a-z0-9._@-]/gu))].map((sign) => (sign.trim() === '' ? t.rules.space : sign))
  if (strange.length) return t.rules.nameCharacters(strange.join(' '))
  return t.rules.nameLong(nameMax)
}

/** What is wrong with a new password. The server counts characters, not bytes, and takes every one of them as it is. */
export function passwordProblem(typed: string): string {
  const length = [...typed].length
  if (typed === '' || (length >= passwordLength.min && length <= passwordLength.max)) return ''
  return length < passwordLength.min ? t.rules.passwordShort(passwordLength.min, passwordLength.min - length) : t.rules.passwordLong(passwordLength.max)
}
