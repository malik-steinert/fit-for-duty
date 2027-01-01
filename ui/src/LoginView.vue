<script setup lang="ts">
import { reactive, ref } from 'vue'
import { nameProblem, passwordProblem } from './account'
import { api } from './api'
import CheckedField from './CheckedField.vue'
import { t } from './i18n'

/** first: nobody has an account yet, so this creates the first one instead of signing in. */
const props = defineProps<{ first: boolean }>()
const emit = defineEmits<{ done: [] }>()
const creating = ref(props.first)
const form = reactive({ user: '', password: '', again: '' })
const error = ref('')
const busy = ref(false)
/** The form was sent once, so every field now says what is wrong with it. */
const tried = ref(false)
/** Nobody could reset a password typed wrong here, so it is typed twice. */
const again = (typed: string) => (typed === form.password ? '' : t.setup.mismatch)

async function submit() {
  error.value = ''
  tried.value = true
  if (creating.value && (nameProblem(form.user) || passwordProblem(form.password) || again(form.again))) return
  busy.value = true
  try {
    await (creating.value ? api.setup(form.user, form.password) : api.login(form.user, form.password))
    emit('done')
  } catch (e) {
    error.value = (e as Error).message
    if (error.value === t.problems.setup_done) ((creating.value = false), (form.password = '')) // somebody else was first: what is left is signing in
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <main class="login">
    <h1>Fit for Duty</h1>
    <form class="card" @submit.prevent="submit">
      <template v-if="creating">
        <h2>{{ t.setup.title }}</h2>
        <p class="hint">{{ t.setup.intro }}</p>
      </template>
      <template v-if="creating">
        <CheckedField v-model="form.user" :label="t.common.username" :check="nameProblem" :now="tried" name="username" autocomplete="username" autocapitalize="off" spellcheck="false" required />
        <CheckedField v-model="form.password" :label="t.setup.password" :check="passwordProblem" :now="tried" name="new-password" type="password" autocomplete="new-password" required />
        <CheckedField v-model="form.again" :label="t.setup.again" :check="again" :now="tried" name="repeat-password" type="password" autocomplete="new-password" required />
      </template>
      <template v-else>
        <label class="field">{{ t.common.username }} <input v-model="form.user" name="username" autocomplete="username" autocapitalize="off" spellcheck="false" required /></label>
        <label class="field">{{ t.common.password }} <input v-model="form.password" name="password" type="password" autocomplete="current-password" required /></label>
      </template>
      <p v-if="error" class="error" role="alert">{{ error }}</p>
      <button class="primary" :disabled="busy">{{ busy ? t.login.busy : creating ? t.setup.submit : t.login.submit }}</button>
    </form>
  </main>
</template>
