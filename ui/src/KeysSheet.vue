<script setup lang="ts">
import { computed, onMounted, reactive, ref, shallowRef } from 'vue'
import { api, type AccessKey } from './api'
import { today } from './format'
import { t } from './i18n'
import { exampleOf, keyLine } from './keys'
import Said from './Said.vue'
import Sheet from './Sheet.vue'

/** The keys of the signed-in person for other programs: which there are, making one, deleting one. */
const props = defineProps<{ user: string; login: boolean }>()
const emit = defineEmits<{ close: [] }>()

const keys = ref<AccessKey[]>([])
const form = reactive({ name: '', write: false, current: '' })
/** The key that was just made. Only this answer of the server ever holds it, so it stays until it is put away. */
const fresh = shallowRef<AccessKey | null>(null)
const copied = ref(false)
const shown = ref<HTMLElement>()
/** The key that is about to be deleted. */
const leaving = ref<number | null>(null)
const error = ref('')
const done = ref('')
const busy = ref(false)

async function attempt(action: () => Promise<void>, success = '') {
  busy.value = true
  error.value = done.value = ''
  try {
    await action()
    done.value = success
    keys.value = await api.keys()
  } catch (e) {
    error.value = (e as Error).message
  } finally {
    busy.value = false
  }
}
onMounted(() => attempt(async () => {}))

const add = () =>
  attempt(async () => {
    fresh.value = await api.addKey(form.name, form.write, form.current)
    copied.value = false
    Object.assign(form, { name: '', write: false, current: '' })
  })

const remove = (key: AccessKey) =>
  attempt(async () => {
    await api.removeKey(key.id)
    leaving.value = null
    if (fresh.value?.id === key.id) fresh.value = null
  }, t.keys.removed(key.name))

/** Marks the key, so that it can be copied by hand where the browser does not let a page write to the clipboard. */
async function copy() {
  getSelection()?.selectAllChildren(shown.value!)
  try {
    await navigator.clipboard.writeText(fresh.value!.token!)
    copied.value = true
  } catch {
    copied.value = false
  }
}
const origin = location.origin
/** The keys in the list: all but the one that is being shown. */
const listed = computed(() => keys.value.filter((key) => key.id !== fresh.value?.id))
</script>

<template>
  <Sheet :title="t.keys.title" :done="t.common.close" @close="emit('close')">
    <div class="account-parts">
      <p class="hint">{{ t.keys.about }}</p>

      <ul v-if="listed.length" class="users">
        <li v-for="key in listed" :key="key.id">
          <p><b>{{ key.name }}</b> <small>{{ key.write ? t.keys.writes : t.keys.reads }}</small></p>
          <p class="hint">{{ keyLine(key) }}</p>
          <div v-if="leaving !== key.id" class="actions">
            <button type="button" class="quiet danger" @click="leaving = key.id">{{ t.common.remove }}</button>
          </div>
          <div v-else class="confirm">
            <p>{{ t.keys.removeBefore }} <b>{{ key.name }}</b>. {{ t.keys.removeAfter }}</p>
            <div class="actions">
              <button type="button" class="primary bad" :disabled="busy" @click="remove(key)">{{ t.account.removeSubmit }}</button>
              <button type="button" class="quiet" @click="leaving = null">{{ t.common.cancel }}</button>
            </div>
          </div>
        </li>
      </ul>

      <!-- The new key takes the place of the form that made it, so that it is where the eyes are. It joins the list once it is put away. -->
      <div v-if="fresh" class="part fresh">
        <h3>{{ t.keys.fresh(fresh.name) }}</h3>
        <div class="token">
          <code ref="shown" :aria-label="t.keys.token">{{ fresh.token }}</code>
          <button type="button" class="quiet" @click="copy">{{ copied ? t.keys.copied : t.keys.copy }}</button>
        </div>
        <p class="hint">{{ t.keys.once }}</p>
        <p class="hint">{{ t.keys.example }}</p>
        <pre>{{ exampleOf(origin, fresh.token!, today()) }}</pre>
        <button type="button" class="primary" @click="fresh = null">{{ t.keys.putAway }}</button>
      </div>
      <form v-else @submit.prevent="add">
        <h3>{{ t.keys.add }}</h3>
        <label class="field">{{ t.keys.name }} <input v-model="form.name" maxlength="60" autocomplete="off" required /></label>
        <label class="check"><input v-model="form.write" type="checkbox" /> {{ t.keys.mayWrite }}</label>
        <p class="hint">{{ t.keys.mayRead }}</p>
        <template v-if="login">
          <input :value="user" name="username" autocomplete="username" hidden />
          <label class="field">{{ t.account.current }} <input v-model="form.current" type="password" autocomplete="current-password" required /></label>
        </template>
        <button class="primary" :disabled="busy">{{ t.keys.addSubmit }}</button>
      </form>

      <Said :error="error" :done="done" />
    </div>
  </Sheet>
</template>
