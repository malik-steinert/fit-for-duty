<script setup lang="ts">
import { nextTick, onMounted, onUnmounted, ref } from 'vue'
import { avatarAddress, type Session } from './api'
import { t } from './i18n'

defineProps<{ session: Session; model: string }>()
const emit = defineEmits<{ account: []; users: []; model: []; signOut: [] }>()

const open = ref(false)
const root = ref<HTMLElement>()
const button = ref<HTMLButtonElement>()

async function toggle() {
  open.value = !open.value
  if (!open.value) return
  await nextTick()
  root.value?.querySelector<HTMLElement>('[role=menuitem]')?.focus()
}

function close(focus = false) {
  open.value = false
  if (focus) button.value?.focus()
}

function choose(action: 'account' | 'users' | 'model' | 'signOut') {
  close(true) // the entry is gone with the menu; what opens now gives the keyboard back to the button
  if (action === 'account') emit('account')
  else if (action === 'users') emit('users')
  else if (action === 'model') emit('model')
  else emit('signOut')
}

/** Arrow keys walk through the entries like in any menu. */
function move(event: KeyboardEvent, step: number) {
  const items = [...(root.value?.querySelectorAll<HTMLElement>('[role=menuitem]') ?? [])]
  if (!items.length) return
  event.preventDefault()
  items[(items.indexOf(document.activeElement as HTMLElement) + step + items.length) % items.length].focus()
}

const outside = (event: Event) => {
  if (open.value && !root.value?.contains(event.target as Node)) close()
}
onMounted(() => document.addEventListener('pointerdown', outside))
onUnmounted(() => document.removeEventListener('pointerdown', outside))
</script>

<template>
  <div ref="root" class="who" @keydown.esc.stop="close(true)" @keydown.down="move($event, 1)" @keydown.up="move($event, -1)">
    <button ref="button" type="button" class="avatar" aria-haspopup="menu" :aria-expanded="open" :aria-label="t.menu.of(session.user)" @click="toggle">
      <img v-if="session.avatar" :src="avatarAddress(session)" alt="" />
      <template v-else>{{ session.user.slice(0, 1).toUpperCase() }}</template>
    </button>
    <div v-if="open" class="menu" role="menu" :aria-label="t.menu.label">
      <p class="name">{{ session.user }} <small v-if="session.admin">{{ t.menu.admin }}</small></p>
      <button type="button" role="menuitem" @click="choose('account')">{{ t.menu.account }}</button>
      <button v-if="session.admin" type="button" role="menuitem" @click="choose('users')">{{ t.menu.users }}</button>
      <button v-if="session.admin" type="button" role="menuitem" @click="choose('model')">{{ t.admin.title }}</button>
      <a role="menuitem" :href="session.source" target="_blank" rel="noopener noreferrer" @click="open = false">{{ t.menu.source }}</a>
      <button v-if="session.login" type="button" role="menuitem" @click="choose('signOut')">{{ t.menu.signOut }}</button>
      <p v-if="model" class="about">{{ t.menu.model(model) }}</p>
      <p class="about">{{ t.menu.version(session.version) }}</p>
    </div>
  </div>
</template>
