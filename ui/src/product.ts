import type { Product } from './api.ts'
import { formatPlain, type Portion } from './format.ts'
import { t } from './i18n.ts'

/** What the label says, as a portion of 100. Changing the amount of the entry scales from here. */
export const labelPortion = (product: Product): Portion => ({
  amount: 100, kcal: product.kcal, protein: product.protein, carbs: product.carbs, sugar: product.sugar, fat: product.fat, caffeine: product.caffeine,
})

/** The amounts worth one tap: a serving, the whole package, and 100. The first one is what the entry starts with. */
export function amountsOf(product: Product) {
  const size = (amount: number) => `${formatPlain(amount)} ${product.unit}`
  const whole = product.package === null ? [] : [{ amount: product.package, label: t.barcode.package(size(product.package)) }]
  const serving = product.serving === null || product.serving === product.package ? [] : [{ amount: product.serving, label: t.barcode.serving(size(product.serving)) }]
  const hundred = product.serving === 100 || product.package === 100 ? [] : [{ amount: 100, label: size(100) }]
  return [...serving, ...whole, ...hundred]
}
