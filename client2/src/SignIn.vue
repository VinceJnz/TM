<script setup lang="ts">
import { ref, computed, onBeforeUnmount } from 'vue'
import { ApiError, apiUrl, request } from './api'
import Register from './Register.vue'
import { useSession } from './session'

const session = useSession()
const account = ref('')
const password = ref('')
const code = ref('')
const remember = ref(false)
const busy = ref(false)
const feedback = ref('')
const registration = ref<'email'|'google'|null>(new URLSearchParams(location.search).has('oauth-register') ? 'google' : null)
const error = ref('')
const step = ref<'credentials' | 'verify' | 'recover' | 'reset'>('credentials')
const withPassword = ref(false)
const title = computed(() => ({
  credentials: 'Sign in', verify: 'Check your email', recover: 'Recover your password', reset: 'Set a new password',
})[step.value])
const action = computed(() => ({
  credentials: 'Send sign-in code', verify: 'Sign in', recover: 'Send reset code', reset: 'Reset password',
})[step.value])
let popup: Window | null
let timer: number
const controller = new AbortController()

function stopGoogle() {
  clearInterval(timer)
  popup?.close()
  popup = null
}
onBeforeUnmount(() => { controller.abort(); stopGoogle() })

function change(next: typeof step.value) {
  password.value = code.value = error.value = feedback.value = ''
  step.value = next
}

async function submit() {
  if (busy.value) return
  busy.value = true
  error.value = feedback.value = ''
  const send = (path: string, body: unknown) => request('/auth/' + path, controller.signal, body)
  try {
    if (step.value === 'credentials') {
      const identity = account.value.trim()
      await send(withPassword.value ? 'login-password' : 'login', {
        username: identity, email: identity.includes('@') ? identity : '',
        ...(withPassword.value ? { user_password: password.value } : {}),
      })
      change('verify')
    } else if (step.value === 'verify') {
      await send(withPassword.value ? 'verify-password-otp' : 'verify-otp',
        { token: code.value.trim(), remember_me: remember.value })
      code.value = ''
      await session.signedIn()
      if (!session.user) error.value = 'A session could not be confirmed. Please sign in again.'
    } else if (step.value === 'recover') {
      await send('forgot-password', { email: account.value.trim() })
      change('reset')
    } else {
      await send('reset-password', { code: code.value.trim(), password: password.value })
      change('credentials')
      withPassword.value = true
      feedback.value = 'Password changed. Sign in with your new password.'
    }
  } catch (e) {
    if (e instanceof ApiError && e.status === 429) error.value = 'Too many attempts. Wait before trying again.'
    else if (step.value === 'verify' || step.value === 'reset') error.value = 'Check the code and try again, or request a new one.'
    else error.value = 'Could not continue. Check your details and try again.'
  } finally {
    busy.value = false
  }
}

function resend() {
  const reset = step.value === 'reset'
  change(reset ? 'recover' : 'credentials')
  if (reset || !withPassword.value) void submit()
}

function google(signup = false) {
  registration.value = null
  error.value = ''
  popup = window.open(apiUrl('/auth/oauth/login'), 'tm-google', 'popup,width=560,height=720')
  if (!popup) {
    error.value = 'Allow the Google sign-in window and try again.'
    return
  }
  busy.value = true
  const expires = Date.now() + 180000
  timer = window.setInterval(async () => {
    if (!popup?.closed && Date.now() < expires) {
      try {
        if (popup && popup.location.origin === location.origin && new URLSearchParams(popup.location.search).has('oauth-register')) signup = true
        else return
      } catch { return } // The popup is still at Google.
    }
    stopGoogle()
    await session.signedIn()
    busy.value = false
    if (!session.user && signup) registration.value = 'google'
    else if (!session.user) error.value = 'Google sign-in did not finish. Try again with an active club account.'
  }, 750)
}
</script>

<template>
  <v-card class="sign-in">
    <div class="scenery" />
    <Register v-if="registration" :google="registration === 'google'" @back="registration = null; change('credentials')" @restart="google(true)" />
    <form v-else class="pa-6" @submit.prevent="submit">
      <h1>{{ title }}</h1>
      <p v-if="step === 'credentials'">Use your club account to view trips and bookings.</p>
      <p v-else-if="step === 'verify' || step === 'reset'">
        If this account is eligible, a code will arrive at the email address for <strong>{{ account }}</strong>.
      </p>
      <p v-else>Enter the email address on your club account.</p>
      <v-alert v-if="error" type="error" variant="tonal">{{ error }}</v-alert>
      <v-alert v-if="feedback" type="success" variant="tonal">{{ feedback }}</v-alert>
      <v-text-field v-if="step === 'credentials' || step === 'recover'" v-model="account"
        :label="step === 'recover' ? 'Email address' : 'Username or email'"
        :type="step === 'recover' ? 'email' : 'text'" autocomplete="username" :disabled="busy" required />
      <v-text-field v-if="step === 'verify' || step === 'reset'" v-model="code" label="Email code"
        autocomplete="one-time-code" :disabled="busy" required />
      <v-text-field v-if="(withPassword && step === 'credentials') || step === 'reset'" v-model="password"
        :label="step === 'reset' ? 'New password' : 'Password'" type="password" :disabled="busy" required
        :autocomplete="step === 'reset' ? 'new-password' : 'current-password'" :minlength="step === 'reset' ? 8 : undefined" />
      <v-checkbox v-if="step === 'verify'" v-model="remember" label="Remember me on this device" hide-details />
      <v-btn type="submit" color="primary" :loading="busy" block>{{ action }}</v-btn>
      <template v-if="step === 'credentials'">
        <v-btn variant="outlined" :disabled="busy" block @click="google()">Sign in with Google</v-btn>
        <v-btn variant="tonal" :disabled="busy" block @click="change('credentials'); registration = 'email'">Create account</v-btn>
        <v-btn variant="text" :disabled="busy" block @click="google(true)">Register with Google</v-btn>
        <v-btn variant="text" :disabled="busy" @click="withPassword = !withPassword; password = ''">
          {{ withPassword ? 'Use email code only' : 'Use password and code' }}
        </v-btn>
        <v-btn v-if="withPassword" variant="text" :disabled="busy" @click="change('recover')">Forgot password?</v-btn>
      </template>
      <template v-else>
        <v-btn v-if="step === 'verify' || step === 'reset'" variant="text" :disabled="busy"
          @click="resend">
          {{ step === 'verify' && withPassword ? 'Enter password to resend' : 'Resend code' }}
        </v-btn>
        <v-btn variant="text" :disabled="busy" @click="change('credentials')">Back to sign in</v-btn>
      </template>
    </form>
  </v-card>
</template>
