<script setup lang="ts">
import { ref } from 'vue'
import { useQuery } from '@tanstack/vue-query'
import { ApiError, collection, request } from './api'
import { byAge, type Age } from './admin'
import Privacy from './Privacy.vue'
import LoadState from './LoadState.vue'

const props = defineProps<{ google: boolean }>()
const emit = defineEmits<{ back: []; restart: [] }>()
const step = ref<'details'|'verify'|'done'>('details')
const busy = ref(false)
const problem = ref('')
const code = ref('')
const password = ref('')
const form = ref({ name:'', username:'', email:'', user_address:'', user_birth_date:'',
  user_age_group_id: null as number | null, user_account_hidden: true })
const { data, isPending, error, refetch } = useQuery({
  queryKey: ['registrationAges'],
  queryFn: async ({ signal }) => (await collection<Age>('/userAgeGroups', signal)).filter(r => r.id > 0).sort(byAge),
})
async function submit(resend = false) {
  if (busy.value) return
  const d = form.value
  busy.value = true
  problem.value = ''
  try {
    if (props.google) {
      await request('/auth/oauth/complete-registration', undefined, { username: d.username.trim(), address: d.user_address,
        birth_date: d.user_birth_date, user_age_group_id: d.user_age_group_id, account_hidden: d.user_account_hidden })
    } else if (step.value === 'details' || resend) {
      await request('/auth/register', undefined, { ...d, user_birth_date: d.user_birth_date + 'T00:00:00Z', user_password: password.value })
      code.value = ''
      step.value = 'verify'
      return
    } else {
      await request('/auth/verify-registration', undefined, { email: d.email, token: code.value.trim() })
    }
    password.value = code.value = ''
    step.value = 'done'
  } catch (e) {
    problem.value = e instanceof ApiError && e.status === 429 ? 'Wait before requesting another code.' :
      e instanceof ApiError && e.status === 409 ? 'The username or email address is already registered.' :
      props.google ? 'Check your details or restart Google registration if it expired.' :
      step.value === 'verify' ? 'Check your code, resend it or correct your details.' : 'Check your details, including the age group and date of birth.'
  } finally { busy.value = false }
}
</script>
<template>
  <form class="pa-6" @submit.prevent="submit()">
    <template v-if="step === 'done'">
      <h1>Awaiting activation</h1><p>An administrator must activate your account before you can sign in.</p>
    </template>
    <template v-else>
      <h1>{{ step === 'verify' ? 'Verify your email' : google ? 'Finish Google registration' : 'Create account' }}</h1>
      <v-alert v-if="problem" type="error" variant="tonal">{{ problem }}</v-alert>
      <fieldset class="stack" :disabled="busy">
        <template v-if="step === 'details'">
          <LoadState :pending="isPending" :error="error" @retry="refetch()">
            <v-text-field v-if="!google" v-model.trim="form.name" label="Full name" autocomplete="name" required />
            <v-text-field v-model.trim="form.username" label="Username" autocomplete="username" minlength="3" maxlength="20" required />
            <v-text-field v-if="!google" v-model.trim="form.email" label="Email address" type="email" autocomplete="email" required />
            <v-text-field v-model="form.user_address" label="Address" maxlength="255" />
            <v-text-field v-model="form.user_birth_date" label="Date of birth" type="date" required />
            <v-select v-model="form.user_age_group_id" :items="data" item-title="age_group" item-value="id" label="Age group" :disabled="busy" />
            <v-text-field v-if="!google" v-model="password" label="Optional password" type="password" minlength="8" maxlength="72" autocomplete="new-password" />
            <Privacy v-model="form.user_account_hidden" />
            <p>Administrator activation is required before sign-in.</p>
            <v-btn type="submit" color="primary" :loading="busy" :disabled="!form.user_age_group_id">{{ google ? 'Finish registration' : 'Send verification code' }}</v-btn>
          </LoadState>
          <v-btn v-if="google" variant="text" @click="emit('restart')">Restart Google registration</v-btn>
        </template>
        <template v-else>
          <p>Enter the code sent to <strong>{{ form.email }}</strong>.</p>
          <v-text-field v-model="code" label="Email code" autocomplete="one-time-code" required />
          <v-btn type="submit" color="primary" :loading="busy">Verify registration</v-btn>
          <v-btn variant="text" @click="submit(true)">Resend code</v-btn>
          <v-btn variant="text" @click="step = 'details'; problem = ''; code = ''">Correct details</v-btn>
        </template>
      </fieldset>
    </template>
    <v-btn variant="text" :disabled="busy" @click="emit('back')">Back to sign in</v-btn>
  </form>
</template>
