import assert from 'node:assert/strict'
import { readdirSync, readFileSync } from 'node:fs'
import { test } from 'node:test'
import { catalogs, detect, language, locale, t, useLanguage } from './i18n.ts'

const here = new URL('.', import.meta.url)
const read = (name: string) => readFileSync(new URL(name, here), 'utf8')
const sources = readdirSync(here).filter((name) => /\.(vue|ts)$/.test(name) && !name.endsWith('.test.ts'))

test('takes the first language of the browser that the interface speaks, else English', () => {
  assert.equal(detect(['de-AT', 'de', 'en']), 'de')
  assert.equal(detect(['DE']), 'de')
  assert.equal(detect(['en-GB']), 'en')
  assert.equal(detect(['fr-FR', 'fr', 'en-US', 'de']), 'en')
  assert.equal(detect(['fr-FR', 'de', 'en']), 'de')
  assert.equal(detect(['fr', 'it']), 'en')
  assert.equal(detect([]), 'en')
})

test('texts and regional formats follow the chosen language', () => {
  useLanguage('de', ['en-GB', 'de-AT', 'de'])
  assert.deepEqual([language.value, locale(), t.common.save], ['de', 'de-AT', 'Speichern'])
  useLanguage('en', ['de-DE', 'en-GB'])
  assert.deepEqual([language.value, locale(), t.common.save], ['en', 'en-GB', 'Save'])
  useLanguage('en', ['de-DE']) // a browser that does not ask for the language at all
  assert.equal(locale(), 'en')
})

/** The paths of all texts, each with what it is: a text, or a function with its number of parameters. */
function shape(catalog: object, path = ''): string[] {
  return Object.entries(catalog).flatMap(([key, value]) => {
    if (typeof value === 'string') return [`${path}${key}: text`]
    if (typeof value === 'function') return [`${path}${key}: function of ${value.length}`]
    return shape(value, `${path}${key}.`)
  })
}

test('every language has every text', () => {
  const wanted = shape(catalogs.en).sort()
  assert.ok(wanted.length > 200, `only ${wanted.length} texts`)
  for (const [code, catalog] of Object.entries(catalogs)) {
    assert.deepEqual(shape(catalog).sort(), wanted, code)
    const empty = JSON.stringify(catalog, (_, value) => (value === '' ? 'EMPTY' : value)).match(/"[^"]+":"EMPTY"/g)
    assert.equal(empty, null, `${code} has empty texts`)
    assert.ok(read(`locales/${code}.ts`), code) // the server test counts these files
  }
  assert.deepEqual(readdirSync(new URL('locales/', here)).sort(), Object.keys(catalogs).sort().map((code) => `${code}.ts`))
})

/** Splits a template into what is written between the tags and what is written in them. */
function parts(template: string) {
  const text: string[] = []
  const tags: string[] = []
  let at = 0
  while (at < template.length) {
    const open = template.indexOf('<', at)
    text.push(template.slice(at, open < 0 ? undefined : open))
    if (open < 0) break
    let end = open + 1
    for (let quote = ''; end < template.length && (quote || template[end] !== '>'); end++) {
      if (quote) quote = template[end] === quote ? '' : quote
      else if (template[end] === '"' || template[end] === "'") quote = template[end]
    }
    tags.push(template.slice(open, end + 1))
    at = end + 1
  }
  return { text: text.join(' '), tags }
}

/** Written the same in every language. */
const neutral = ['Fit for Duty', 'kcal', 'kg', 'ml', 'm:ss']
const words = (text: string) => neutral.reduce((rest, word) => rest.replaceAll(word, ' '), text).match(/\p{L}{2,}/gu) ?? []

test('components carry no text of their own', () => {
  for (const name of sources.filter((name) => name.endsWith('.vue'))) {
    const source = read(name)
    const template = source.slice(source.indexOf('<template>'), source.lastIndexOf('</template>')).replace(/<!--[\s\S]*?-->/g, '')
    const { text, tags } = parts(template)
    assert.deepEqual(words(text.replace(/\{\{[\s\S]*?\}\}/g, ' ')), [], `${name}: text between tags`)
    for (const tag of tags) {
      for (const [, attribute, value] of tag.matchAll(/\s(aria-label|placeholder|title|alt|done|label)="([^"]*)"/g)) {
        assert.deepEqual(words(value), [], `${name}: ${attribute}="${value}"`)
      }
    }
  }
})

test('the splitter finds text next to awkward attributes', () => {
  const { text, tags } = parts('<p :hidden="a >= b" @click="() => go(\'x>y\')">Hallo <b title="Welt">{{ name }}</b></p>')
  assert.deepEqual(words(text.replace(/\{\{[\s\S]*?\}\}/g, ' ')), ['Hallo'])
  assert.equal(tags.length, 4)
  assert.match(tags[1], /title="Welt"/)
})

test('German is written in its catalog only', () => {
  for (const name of sources) assert.doesNotMatch(read(name), /[äöüÄÖÜß]/, name)
  assert.match(read('locales/de.ts'), /[äöüß]/)
  assert.doesNotMatch(read('locales/en.ts'), /[äöüÄÖÜß]/)
})
