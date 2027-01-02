<script setup lang="ts">
import { onMounted, reactive, ref, watch } from 'vue'
import { nameProblem, passwordProblem } from './account'
import { api, avatarAddress, type Imported, type Session, type User } from './api'
import { readHeight } from './body'
import { toField } from './format'
import { catalogs, detected, followChoice, t, type Language } from './i18n'
import { type CarbUnit } from './insulin'
import { portrait } from './photo'
import CheckedField from './CheckedField.vue'
import Said from './Said.vue'
import ImportSheet from './ImportSheet.vue'
import KeysSheet from './KeysSheet.vue'
import Sheet from './Sheet.vue'
import { importSummary } from './transfer'

const props = defineProps<{ session: Session; part: 'account' | 'users' }>()
/** changed: the session carries a new name or language. gone: the account no longer exists. */
const emit = defineEmits<{ close: []; changed: []; gone: [] }>()

const own = reactive({ current: '', next: '' })
const rename = reactive({ name: '', current: '' })
const leave = reactive({ open: false, current: '' })
const fresh = reactive({ name: '', password: '', admin: false })
const users = ref<User[]>([])
/** The account an admin is working on, and what is being done to it. */
const open = ref<{ name: string; action: 'password' | 'remove'; password: string } | null>(null)
const error = ref('')
const done = ref('')
const busy = ref(false)
/** The forms that were sent once: their fields then say at once what is wrong, see CheckedField. */
const tried = reactive({ rename: false, own: false, reset: false, fresh: false })

/** success is asked for after the action, so that it is said in the language the action may have chosen. */
async function attempt(action: () => Promise<void>, success: () => string) {
  busy.value = true
  error.value = done.value = ''
  try {
    await action()
    done.value = success()
    if (props.part === 'users') users.value = await api.users()
  } catch (e) {
    error.value = (e as Error).message
  } finally {
    busy.value = false
  }
}

onMounted(() => props.part === 'users' && attempt(async () => {}, () => ''))

/** The picture is cut to a square here; the server keeps nothing but its pixels. */
function choosePicture(event: Event) {
  const input = event.target as HTMLInputElement
  const file = input.files?.[0]
  input.value = '' // choosing the same photo again must fire another event
  if (!file) return
  attempt(async () => {
    await api.setAvatar(await portrait(file))
    emit('changed')
  }, () => t.account.pictureSaved)
}
const removePicture = () =>
  attempt(async () => {
    await api.removeAvatar()
    emit('changed')
  }, () => t.account.pictureRemoved)

/** The card with the keys for other programs is open. */
const keysOpen = ref(false)

/** The card for reading an export in is open. */
const importing = ref(false)
function imported(result: Imported) {
  importing.value = false
  error.value = ''
  done.value = importSummary(result)
  emit('changed') // the day behind the sheet, and what the account says about the body
}

/** What is set once about the body, as the session has it. */
const known = () => ({
  height: toField(props.session.height),
  born: props.session.born === null ? '' : String(props.session.born),
  sex: props.session.sex,
  activity: props.session.activity || ('sitting' as const), // nobody having chosen counts as a desk, so that is what the form shows
})
/** The form. An emptied field takes its value back. */
const basics = reactive(known())
// An import can fill these behind the form. It must show them then, or the next "Save" would empty them again.
watch(() => [props.session.height, props.session.born, props.session.sex, props.session.activity], () => Object.assign(basics, known()))
function saveBasics() {
  const height = basics.height.trim() === '' ? null : readHeight(basics.height)
  if (height === null && basics.height.trim() !== '') return void ((error.value = t.problems.height_invalid), (done.value = ''))
  const born = basics.born.trim() === '' ? null : Number(basics.born.trim())
  if (born !== null && !Number.isInteger(born)) return void ((error.value = t.problems.born_invalid), (done.value = ''))
  attempt(async () => {
    await api.setBasics({ height, born, sex: basics.sex, activity: basics.activity })
    emit('changed')
  }, () => t.account.basicsSaved)
}

const languages = Object.keys(catalogs) as Language[]
/** Empty leaves the choice to the browser. */
const setLanguage = (chosen: string) =>
  attempt(async () => {
    await api.setLanguage(chosen)
    followChoice(chosen)
    emit('changed')
  }, () => t.account.languageChanged)

/** Empty shows nothing of it, which is what everybody has who does not work out insulin. */
const setCarbUnit = (chosen: string) =>
  attempt(async () => {
    await api.setCarbUnit(chosen as '' | CarbUnit)
    emit('changed')
  }, () => t.insulin.saved)

function changeOwn() {
  tried.own = true
  if (passwordProblem(own.next)) return
  attempt(async () => {
    await api.changePassword(own.current, own.next)
    own.current = own.next = ''
    tried.own = false
  }, () => t.account.passwordChanged)
}

function changeName() {
  tried.rename = true
  if (nameProblem(rename.name)) return
  attempt(async () => {
    await api.renameAccount(rename.current, rename.name)
    rename.name = rename.current = ''
    tried.rename = false
    emit('changed')
  }, () => t.account.renamed)
}

const signOutOthers = () => attempt(api.signOutOthers, () => t.account.othersSignedOut)

const removeOwn = () =>
  attempt(async () => {
    await api.deleteAccount(leave.current)
    emit('gone')
  }, () => '')

function add() {
  tried.fresh = true
  if (nameProblem(fresh.name) || passwordProblem(fresh.password)) return
  attempt(async () => {
    await api.addUser(fresh.name, fresh.password, fresh.admin)
    Object.assign(fresh, { name: '', password: '', admin: false })
    tried.fresh = false
  }, () => t.users.added)
}

function setPassword(user: User) {
  tried.reset = true
  if (passwordProblem(open.value!.password)) return
  attempt(async () => {
    await api.updateUser(user.name, { password: open.value!.password })
    open.value = null
  }, () => t.users.passwordSet(user.name))
}

const setAdmin = (user: User) =>
  attempt(() => api.updateUser(user.name, { admin: !user.admin }), () => (user.admin ? t.users.revoked(user.name) : t.users.granted(user.name)))

const remove = (user: User) =>
  attempt(async () => {
    await api.removeUser(user.name)
    open.value = null
  }, () => t.users.removed(user.name))

const labels = (user: User) =>
  [user.admin && t.menu.admin, user.locked && t.users.locked, user.name === props.session.user && t.users.you]
    .filter(Boolean).join(' · ')
</script>

<template>
  <Sheet :title="part === 'users' ? t.menu.users : t.menu.account" :done="t.common.close" @close="emit('close')">
    <div class="account-parts">
      <template v-if="part === 'account'">
        <p>{{ t.account.signedInAs }} <b>{{ session.user }}</b><template v-if="session.admin"> ({{ t.menu.admin }})</template></p>

        <div class="part">
          <h3>{{ t.account.picture }}</h3>
          <div class="portrait">
            <span aria-hidden="true"><img v-if="session.avatar" :src="avatarAddress(session)" alt="" /><template v-else>{{ session.user.slice(0, 1).toUpperCase() }}</template></span>
            <label class="quiet" :class="{ off: busy }">{{ session.avatar ? t.account.pictureChange : t.account.pictureChoose }}<input type="file" accept="image/*" :disabled="busy" @change="choosePicture" /></label>
            <button v-if="session.avatar" type="button" class="quiet danger" :disabled="busy" @click="removePicture">{{ t.common.remove }}</button>
          </div>
          <p class="hint">{{ t.account.pictureHint }}</p>
        </div>

        <div class="part">
          <h3 id="language">{{ t.account.language }}</h3>
          <label class="field">
            <select aria-labelledby="language" :value="session.language" :disabled="busy" @change="setLanguage(($event.target as HTMLSelectElement).value)">
              <option value="">{{ t.account.automatic(catalogs[detected()].name) }}</option>
              <option v-for="code in languages" :key="code" :value="code" :lang="code">{{ catalogs[code].name }}</option>
            </select>
          </label>
          <p class="hint">{{ t.account.languageHint }}</p>
        </div>

        <form novalidate @submit.prevent="saveBasics">
          <h3>{{ t.common.body }}</h3>
          <div class="row pair">
            <label class="field">{{ t.account.heightCm }} <input v-model="basics.height" inputmode="decimal" autocomplete="off" /></label>
            <label class="field">{{ t.account.born }} <input v-model="basics.born" inputmode="numeric" autocomplete="off" maxlength="4" /></label>
          </div>
          <label class="field">{{ t.account.sex }}
            <select v-model="basics.sex"><option v-for="(name, key) in t.account.sexes" :key="key" :value="key">{{ name }}</option></select>
          </label>
          <label class="field">{{ t.account.activity }}
            <select v-model="basics.activity"><option v-for="(name, key) in t.account.activities" :key="key" :value="key">{{ name }}</option></select>
          </label>
          <p class="hint">{{ t.account.basicsHint }}</p>
          <button class="primary" :disabled="busy">{{ t.common.save }}</button>
        </form>

        <div class="part">
          <h3 id="insulin">{{ t.insulin.heading }}</h3>
          <label class="field">
            <select aria-labelledby="insulin" :value="session.carb_unit" :disabled="busy" @change="setCarbUnit(($event.target as HTMLSelectElement).value)">
              <option v-for="(name, unit) in t.insulin.choices" :key="unit" :value="unit">{{ name }}</option>
            </select>
          </label>
          <p class="hint">{{ t.insulin.hint }}</p>
        </div>

        <p v-if="!session.login" class="hint">{{ t.account.proxy }}</p>
        <template v-else>
          <form @submit.prevent="changeName">
            <h3>{{ t.account.rename }}</h3>
            <CheckedField v-model="rename.name" :label="t.account.newName" :check="nameProblem" :now="tried.rename" autocomplete="off" autocapitalize="off" spellcheck="false" required />
            <label class="field">{{ t.account.current }} <input v-model="rename.current" type="password" autocomplete="current-password" required /></label>
            <p class="hint">{{ t.account.renameHint }}</p>
            <button class="primary" :disabled="busy">{{ t.account.renameSubmit }}</button>
          </form>

          <form @submit.prevent="changeOwn">
            <h3>{{ t.account.password }}</h3>
            <input :value="session.user" name="username" autocomplete="username" hidden />
            <label class="field">{{ t.account.current }} <input v-model="own.current" type="password" autocomplete="current-password" required /></label>
            <CheckedField v-model="own.next" :label="t.account.newPassword" :check="passwordProblem" :now="tried.own" type="password" autocomplete="new-password" required />
            <button class="primary" :disabled="busy">{{ t.account.password }}</button>
          </form>
        </template>

        <div v-if="session.login" class="part">
          <h3>{{ t.account.devices }}</h3>
          <p class="hint">{{ t.account.devicesHint }}</p>
          <button type="button" class="quiet" :disabled="busy" @click="signOutOthers">{{ t.account.signOutOthers }}</button>
        </div>

        <div class="part">
          <h3>{{ t.keys.title }}</h3>
          <p class="hint">{{ t.keys.hint }}</p>
          <button type="button" class="quiet" @click="keysOpen = true">{{ t.keys.manage }}</button>
        </div>

        <div class="part">
          <h3>{{ t.account.data }}</h3>
          <p class="hint">{{ t.account.dataHint }}</p>
          <div class="choices">
            <a class="quiet" href="/api/export" download>{{ t.account.exportData }}</a>
            <button type="button" class="quiet" @click="importing = true">{{ t.account.importData }}</button>
          </div>
        </div>

        <div v-if="session.login" class="part">
          <h3>{{ t.account.remove }}</h3>
          <button v-if="!leave.open" type="button" class="quiet danger" @click="leave.open = true">{{ t.account.removeOpen }}</button>
          <form v-else class="confirm" @submit.prevent="removeOwn">
            <p>{{ t.account.removeBefore }} <b>{{ session.user }}</b> {{ t.account.removeAfter }}</p>
            <label class="field">{{ t.account.current }} <input v-model="leave.current" type="password" autocomplete="current-password" required /></label>
            <div class="actions">
              <button class="primary bad" :disabled="busy">{{ t.account.removeSubmit }}</button>
              <button type="button" class="quiet" @click="((leave.open = false), (leave.current = ''))">{{ t.common.cancel }}</button>
            </div>
          </form>
        </div>
      </template>

      <template v-else>
        <ul class="users">
          <li v-for="user in users" :key="user.name">
            <p><b>{{ user.name }}</b> <small>{{ labels(user) }}</small></p>
            <div v-if="user.name !== session.user" class="actions">
              <button type="button" class="quiet" @click="((tried.reset = false), (open = { name: user.name, action: 'password', password: '' }))">{{ t.users.resetPassword }}</button>
              <button type="button" class="quiet" :disabled="busy" @click="setAdmin(user)">{{ user.admin ? t.users.revoke : t.users.grant }}</button>
              <button type="button" class="quiet danger" @click="open = { name: user.name, action: 'remove', password: '' }">{{ t.common.remove }}</button>
            </div>
            <form v-if="open?.name === user.name && open.action === 'password'" @submit.prevent="setPassword(user)">
              <CheckedField v-model="open.password" :label="t.users.passwordFor(user.name)" :check="passwordProblem" :now="tried.reset" type="password" autocomplete="new-password" required />
              <div class="actions">
                <button class="primary" :disabled="busy">{{ t.users.set }}</button>
                <button type="button" class="quiet" @click="open = null">{{ t.common.cancel }}</button>
              </div>
            </form>
            <div v-if="open?.name === user.name && open.action === 'remove'" class="confirm">
              <p>{{ t.users.removeBefore }} <b>{{ user.name }}</b> {{ t.users.removeAfter }}</p>
              <div class="actions">
                <button type="button" class="primary bad" :disabled="busy" @click="remove(user)">{{ t.account.removeSubmit }}</button>
                <button type="button" class="quiet" @click="open = null">{{ t.common.cancel }}</button>
              </div>
            </div>
          </li>
        </ul>

        <form @submit.prevent="add">
          <h3>{{ t.users.add }}</h3>
          <CheckedField v-model="fresh.name" :label="t.common.username" :check="nameProblem" :now="tried.fresh" autocomplete="off" autocapitalize="off" spellcheck="false" required />
          <CheckedField v-model="fresh.password" :label="t.users.passwordMin" :check="passwordProblem" :now="tried.fresh" type="password" autocomplete="new-password" required />
          <label class="check"><input v-model="fresh.admin" type="checkbox" /> {{ t.users.mayManage }}</label>
          <button class="primary" :disabled="busy">{{ t.users.addSubmit }}</button>
        </form>
      </template>

      <Said :error="error" :done="done" />
    </div>
    <KeysSheet v-if="keysOpen" :user="session.user" :login="session.login" @close="keysOpen = false" />
    <ImportSheet v-if="importing" :user="session.user" @close="importing = false" @done="imported" />
  </Sheet>
</template>
