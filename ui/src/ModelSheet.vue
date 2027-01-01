<script setup lang="ts">
import { computed, nextTick, onMounted, reactive, ref, watch } from 'vue'
import { api, type ModelListed, type ModelProposal, type ModelSettings, type Usage, type UsageReport } from './api'
import { formatCount, today } from './format'
import { t } from './i18n'
import Said from './Said.vue'
import Sheet from './Sheet.vue'
import { costOf, formatCost, priceField, readPrice } from './usage'

/** changed: estimates by a model were switched on, off, or to another model. */
const emit = defineEmits<{ close: []; changed: [] }>()

const settings = ref<ModelSettings | null>(null)
const report = ref<UsageReport | null>(null)
const ranges = [7, 30, 90]
const range = ref(30)
const form = reactive({ url: '', model: '', key: '', dropKey: false, extra: '', priceIn: '', priceOut: '' })
const tested = ref<ModelListed | null>(null)
const removing = ref(false)
const error = ref('')
const done = ref('')
const busy = ref(false)
const result = ref<HTMLElement>()

async function load() {
  const loaded = await api.model()
  settings.value = loaded
  Object.assign(form, { url: loaded.url, model: loaded.model, key: '', dropKey: false, extra: loaded.extra, priceIn: priceField(loaded.price_in), priceOut: priceField(loaded.price_out) })
  report.value = await api.usage(today(), range.value)
}

async function attempt(action: () => Promise<void>, success: () => string) {
  busy.value = true
  error.value = done.value = ''
  try {
    await action()
    done.value = success()
  } catch (e) {
    error.value = (e as Error).message
  } finally {
    busy.value = false
  }
}

onMounted(() => attempt(load, () => ''))
watch(range, () => attempt(async () => void (report.value = await api.usage(today(), range.value)), () => ''))

/** Without a service only what names one is asked for; prices and extras come with the first one that is saved. */
const on = computed(() => !!settings.value?.source)

/** A key that is not typed stays the one in force, unless it is to go. */
function proposal(): ModelProposal {
  const priceIn = readPrice(form.priceIn)
  const priceOut = readPrice(form.priceOut)
  if (Number.isNaN(priceIn) || Number.isNaN(priceOut)) throw new Error(t.problems.price_invalid)
  const key = form.key.trim() !== '' ? form.key : form.dropKey || !settings.value?.key ? '' : null
  return { url: form.url, model: form.model, key, extra: form.extra, price_in: priceIn, price_out: priceOut }
}

const save = () =>
  attempt(async () => {
    await api.saveModel(proposal())
    tested.value = null
    await load()
    emit('changed')
  }, () => t.admin.saved)

/** Asks the service for its list of models. Where that names prices they are entered, but saved only with the rest. */
const test = () =>
  attempt(async () => {
    tested.value = null
    const found = await api.testModel(proposal())
    if (found.price_in !== null && found.price_out !== null) Object.assign(form, { priceIn: priceField(found.price_in), priceOut: priceField(found.price_out) })
    tested.value = found
    await nextTick()
    result.value?.scrollIntoView({ block: 'nearest' }) // what was found stands below the button that asked, a few lines at most
  }, () => '')

const remove = () =>
  attempt(async () => {
    await api.removeModel()
    removing.value = false
    tested.value = null
    await load()
    emit('changed')
  }, () => t.admin.removed)

/** What the test of the connection found out, in sentences. */
const learned = computed(() => {
  const found = tested.value
  if (!found) return ''
  const priced = found.price_in !== null && found.price_out !== null
  return [
    t.admin.reachable,
    found.listed === null ? '' : found.listed ? t.admin.listed : t.admin.unlisted,
    priced ? t.admin.priced(priceField(found.price_in), priceField(found.price_out)) : found.listed ? t.admin.unpricedService : '',
  ].filter(Boolean).join(' ')
})

const total = computed(() => report.value?.total)
const cost = computed(() => (total.value ? costOf(total.value) : null))
/** What stands below the three numbers: how the tokens split, and what the numbers leave out. */
const remarks = computed(() => {
  if (!total.value || !cost.value) return ''
  return [
    t.admin.split(formatCount(total.value.tokens_in), formatCount(total.value.tokens_out)),
    total.value.failed ? t.admin.failed(total.value.failed) : '',
    cost.value.how === 'none' ? t.admin.noPrice : cost.value.how === 'atLeast' ? t.admin.unpriced(cost.value.missing) : '',
  ].filter(Boolean).join(' ')
})
/** One line per model or person: how often, how much, and what it cost where that is known. */
function line(row: Usage) {
  const spent = costOf(row)
  const words = t.admin.line(row.requests, formatCount(row.requests), formatCount(row.tokens_in + row.tokens_out))
  if (spent.how === 'none') return words
  return `${words} · ${spent.how === 'atLeast' ? `${t.day.atLeastShort} ` : ''}${formatCost(spent.usd)}`
}
</script>

<template>
  <Sheet :title="t.admin.title" :done="t.common.close" @close="emit('close')">
    <div class="account-parts">
      <template v-if="settings">
        <p v-if="!on" class="hint">{{ t.admin.off }}</p>

        <!-- What was spent stays worth seeing after the service is gone; before the first one there is nothing to show. -->
        <div v-if="report && (on || report.recorded)" class="part spent">
          <h3>{{ t.admin.usage }}</h3>
          <div class="seg small" role="group" :aria-label="t.history.period">
            <button v-for="n in ranges" :key="n" type="button" :aria-pressed="range === n" @click="range = n">{{ t.history.days(n) }}</button>
          </div>
          <template v-if="total && cost && total.requests">
            <dl class="trio">
              <div><dt>{{ t.admin.requests }}</dt><dd>{{ formatCount(total.requests) }}</dd></div>
              <div><dt>{{ t.admin.tokens }}</dt><dd>{{ formatCount(total.tokens_in + total.tokens_out) }}</dd></div>
              <div>
                <dt>{{ t.admin.cost }}</dt>
                <dd v-if="cost.how === 'none'"><small>{{ t.common.unknown }}</small></dd>
                <dd v-else><small v-if="cost.how === 'atLeast'">{{ t.day.atLeastShort }}</small> {{ formatCost(cost.usd) }}</dd>
              </div>
            </dl>
            <p class="hint">{{ remarks }}</p>
            <h4>{{ t.admin.perModel }}</h4>
            <ul>
              <li v-for="row in report.models" :key="row.name"><b>{{ row.name }}</b> <span>{{ line(row) }}</span></li>
            </ul>
            <h4>{{ t.admin.perPerson }}</h4>
            <ul>
              <li v-for="row in report.people" :key="row.name"><b>{{ row.name || t.admin.deleted }}</b> <span>{{ line(row) }}</span></li>
            </ul>
          </template>
          <p v-else class="empty">{{ t.admin.none }}</p>
          <p class="hint">{{ t.admin.usageHint }}</p>
        </div>

        <form novalidate @submit.prevent="save">
          <h3>{{ t.admin.model }}</h3>
          <p v-if="on" class="hint">{{ settings.source === 'admin' ? t.admin.fromAdmin : t.admin.fromEnvironment }}</p>
          <label class="field">{{ t.admin.url }} <input v-model="form.url" type="url" inputmode="url" autocomplete="off" autocapitalize="off" spellcheck="false" :placeholder="t.admin.urlExample" /></label>
          <label class="field">{{ t.admin.modelName }} <input v-model="form.model" maxlength="190" autocomplete="off" autocapitalize="off" spellcheck="false" /></label>
          <label class="field">{{ t.admin.key }}
            <input v-model="form.key" type="password" name="api-key" autocomplete="off" :disabled="!settings.keeps_keys || form.dropKey" :placeholder="settings.key && !form.dropKey ? t.admin.keyKept : ''" />
          </label>
          <label v-if="settings.key" class="check"><input v-model="form.dropKey" type="checkbox" /> {{ t.admin.dropKey }}</label>
          <p v-if="!settings.keeps_keys" class="hint">{{ t.admin.noAppKey }}</p>
          <p v-else-if="settings.key_unreadable" class="error">{{ t.admin.keyUnreadable }}</p>
          <p v-else class="hint">{{ t.admin.keyHint }}</p>

          <template v-if="on">
            <h4>{{ t.admin.prices }}</h4>
            <div class="row pair">
              <label class="field">{{ t.admin.priceIn }} <input v-model="form.priceIn" inputmode="decimal" autocomplete="off" /></label>
              <label class="field">{{ t.admin.priceOut }} <input v-model="form.priceOut" inputmode="decimal" autocomplete="off" /></label>
            </div>
            <p class="hint">{{ t.admin.pricesHint }}</p>
            <label class="field">{{ t.admin.extra }} <textarea v-model="form.extra" rows="2" autocomplete="off" autocapitalize="off" spellcheck="false"></textarea></label>
            <p class="hint">{{ t.admin.extraHint }}</p>
          </template>

          <div class="actions">
            <button class="primary" :disabled="busy">{{ t.common.save }}</button>
            <button type="button" class="quiet" :disabled="busy" @click="test">{{ t.admin.test }}</button>
          </div>
          <p v-if="tested" ref="result" class="hint" role="status">{{ learned }}</p>
        </form>

        <div v-if="settings.source === 'admin'" class="part">
          <h3>{{ t.admin.remove }}</h3>
          <p class="hint">{{ settings.fallback ? t.admin.removeToEnvironment : t.admin.removeToOff }}</p>
          <button v-if="!removing" type="button" class="quiet danger" @click="removing = true">{{ t.admin.removeOpen }}</button>
          <div v-else class="actions">
            <button type="button" class="primary bad" :disabled="busy" @click="remove">{{ t.admin.removeSubmit }}</button>
            <button type="button" class="quiet" @click="removing = false">{{ t.common.cancel }}</button>
          </div>
        </div>
      </template>
      <Said :error="error" :done="done" />
    </div>
  </Sheet>
</template>
