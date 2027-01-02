<script setup lang="ts">
import { Resources } from './resources.ts'
import { computed, ref, watch } from 'vue'
import { useQuery } from '@tanstack/vue-query'
import { json, request } from './api'
import { useSession } from './session'
import { useEditor } from './admin'
import BirthDate from './BirthDate.vue'
import Privacy from './Privacy.vue'
import LoadState from './LoadState.vue'

interface Profile {
  id: number; version: number; username: string; member_code: string; name: string; email: string
  user_address: string; user_birth_date: string; user_account_hidden: boolean
}
const session = useSession()
const editable = computed(() => session.can(Resources.myProfile,'PUT','own'))
const { busy, dirty, error: problem, notice, discard, run } = useEditor()
const draft = ref<Profile>()
const mode = ref<'profile'|'email'|'password'>('profile')
const verify = ref(false)
const address = ref('')
const oldCode = ref('')
const code = ref('')
const password = ref('')
const { data, isPending, error, refetch } = useQuery({
  queryKey: ['profile',session.user?.user_id], gcTime: 0,
  queryFn: async ({signal}) => {
    const row = await json<Profile>('/myProfile',signal)
    if (row.id !== session.user?.user_id) throw Error()
    return row
  },
})
function reset() {
  if (!data.value) return
  const row = data.value
  draft.value = { ...row, user_birth_date: row.user_birth_date?.startsWith('0001') ? '' : row.user_birth_date?.slice(0,10) || '' }
  address.value = oldCode.value = code.value = password.value = problem.value = notice.value = ''
  dirty.value = verify.value = false
  mode.value = 'profile'
}
watch(data, () => { if (!dirty.value) reset() }, { immediate: true })
async function reload() {
  if (discard() && !(await refetch()).error) reset()
}
async function refresh() {
  dirty.value = false
  await refetch()
  reset()
  await session.refresh()
}
function save() {
  const d = draft.value
  if (!d || !editable.value) return
  void run(async () => {
    await request('/myProfile',undefined,{ version: d.version, name: d.name, email: d.email, user_address: d.user_address,
      user_birth_date: d.user_birth_date, user_account_hidden: d.user_account_hidden },'PUT')
    await refresh()
  },'Profile updated.')
}
function send() {
  const email = mode.value === 'email'
  void run(async () => {
    await request(email ? '/myProfile/email-change' : '/auth/forgot-password',undefined,
      { email: email ? address.value.trim() : data.value!.email })
    verify.value = true
    oldCode.value = code.value = ''
  }, 'Check your email for the verification code.')
}
function confirmChange() {
  if (mode.value === 'email') {
    void run(async () => {
      await request('/myProfile/email-change/confirm',undefined,{ old_code: oldCode.value.trim(), new_code: code.value.trim() })
      await refresh()
    },'Email address updated.')
  } else {
    void run(async () => {
      await request('/auth/reset-password',undefined,{ code: code.value.trim(), password: password.value })
      reset()
      await session.refresh()
    },'Password updated.')
  }
}
</script>
<template>
  <section class="stack">
    <h1>My profile</h1>
    <LoadState :pending="isPending" :error="error" @retry="refetch()">
      <v-card v-if="draft" class="pa-5 stack">
        <div><div class="eyebrow">{{ draft.username }}</div><h2>{{ draft.email }}</h2>
          <p>Member code · {{ draft.member_code || 'Not assigned' }}</p>
          <router-link v-if="session.membership" to="/membership">My membership</router-link></div>
        <v-alert v-if="problem" type="error" variant="tonal">{{ problem }} <v-btn @click="reload">Reload</v-btn></v-alert>
        <p v-if="notice" role="status">{{ notice }}</p>
        <form v-if="mode === 'profile'" class="stack" @submit.prevent="save" @input="dirty = true">
          <fieldset :disabled="busy || !editable" class="schedule-grid">
            <v-text-field v-model="draft.name" label="Full name" required maxlength="255" pattern=".*\S.*" title="Enter your full name." />
            <BirthDate v-model="draft.user_birth_date" required show-group />
            <v-text-field v-model="draft.user_address" label="Address" maxlength="255" />
            <Privacy v-model="draft.user_account_hidden" />
          </fieldset>
          <div class="actions">
            <v-btn v-if="editable" type="submit" color="primary" :loading="busy">Save profile</v-btn>
            <v-btn v-if="dirty" variant="text" :disabled="busy" @click="discard() && reset()">Cancel edits</v-btn>
            <v-btn v-if="session.can(Resources.myProfile,'POST','own')" :disabled="dirty || busy" variant="tonal"
              @click="reset(); mode = 'email'">Change email</v-btn>
            <v-btn variant="tonal" :disabled="dirty || busy" @click="reset(); mode = 'password'">Change password</v-btn>
          </div>
        </form>
        <form v-else class="stack" @input="dirty = true" @submit.prevent="verify ? confirmChange() : send()">
          <h2>{{ mode === 'email' ? 'Change email' : 'Change password' }}</h2>
          <template v-if="mode === 'email'">
            <p>Confirm this change with codes from both addresses.</p>
            <v-text-field v-model="address" label="New email address" type="email" :readonly="verify" required />
            <v-text-field v-if="verify" v-model="oldCode" label="Current address code" required />
          </template>
          <p v-else>Accounts with a password can request a reset code by email. Changing the password ends existing sessions.</p>
          <template v-if="verify">
            <v-text-field v-model="code" :label="mode === 'email' ? 'New address code' : 'Email code'" required autocomplete="one-time-code" />
            <v-text-field v-if="mode === 'password'" v-model="password" label="New password" type="password" minlength="8" maxlength="72" required autocomplete="new-password" />
          </template>
          <div class="actions">
            <v-btn type="submit" color="primary" :loading="busy">{{ verify ? 'Confirm change' : 'Send verification' }}</v-btn>
            <v-btn v-if="verify" variant="tonal" :disabled="busy" @click="send">Resend</v-btn>
            <v-btn variant="text" :disabled="busy" @click="discard() && reset()">Cancel</v-btn>
          </div>
        </form>
      </v-card>
    </LoadState>
  </section>
</template>
