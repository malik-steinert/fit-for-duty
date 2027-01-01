<script setup lang="ts">
import { reactive, ref } from 'vue'
import { api } from './api'
import { t } from './i18n'

const emit = defineEmits<{ done: [] }>()
const form = reactive({ user: '', password: '' })
const error = ref('')
const busy = ref(false)

async function submit() {
  busy.value = true
  error.value = ''
  try {
    await api.login(form.user, form.password)
    emit('done')
  } catch (e) {
    error.value = (e as Error).message
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <main class="login">
    <h1>Fit for Duty</h1>
    <form class="card" @submit.prevent="submit">
      <label class="field">{{ t.common.username }} <input v-model="form.user" name="username" autocomplete="username" autocapitalize="off" spellcheck="false" required /></label>
      <label class="field">{{ t.common.password }} <input v-model="form.password" name="password" type="password" autocomplete="current-password" required /></label>
      <p v-if="error" class="error" role="alert">{{ error }}</p>
      <button class="primary" :disabled="busy">{{ busy ? t.login.busy : t.login.submit }}</button>
    </form>
  </main>
</template>
