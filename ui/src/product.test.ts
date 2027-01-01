import assert from 'node:assert/strict'
import { test } from 'node:test'
import type { Product } from './api.ts'
import { useLanguage } from './i18n.ts'
import { amountsOf, labelPortion } from './product.ts'

const nutella: Product = { name: 'Nutella (Ferrero)', unit: 'g', kcal: 539, protein: 6.3, carbs: 57.5, sugar: 56.3, fat: 30.9, caffeine: null, serving: 15, package: 400 }

test('what the label says per 100 becomes the basis the amount scales from', () => {
  assert.deepEqual(labelPortion(nutella), { amount: 100, kcal: 539, protein: 6.3, carbs: 57.5, sugar: 56.3, fat: 30.9, caffeine: null })
})

test('the amounts on offer are the serving, the package and 100, each once, the serving first', () => {
  useLanguage('de', ['de-DE'])
  assert.deepEqual(amountsOf(nutella), [
    { amount: 15, label: 'Portion 15 g' },
    { amount: 400, label: 'Packung 400 g' },
    { amount: 100, label: '100 g' },
  ])
  // A can that is one serving is offered once, and 100 is not offered twice.
  assert.deepEqual(amountsOf({ ...nutella, unit: 'ml', serving: 330, package: 330 }), [{ amount: 330, label: 'Packung 330 ml' }, { amount: 100, label: '100 ml' }])
  assert.deepEqual(amountsOf({ ...nutella, serving: null, package: 100 }), [{ amount: 100, label: 'Packung 100 g' }])
  assert.deepEqual(amountsOf({ ...nutella, serving: 12.5, package: null }), [{ amount: 12.5, label: 'Portion 12,5 g' }, { amount: 100, label: '100 g' }])
  assert.deepEqual(amountsOf({ ...nutella, serving: null, package: null }), [{ amount: 100, label: '100 g' }])
})
