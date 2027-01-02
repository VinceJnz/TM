<script setup lang="ts">
import { Resources } from './resources.ts'
import { useRoute } from 'vue-router'
import { useQuery } from '@tanstack/vue-query'
import { useSession } from './session'
import { json, request } from './api'
import { useEditor } from './admin'
import LoadState from './LoadState.vue'

interface Mail {
  email_addr: string; gmail_loaded: boolean; gmail_refresh_available: boolean; can_reconnect: boolean
  secret_exists: boolean; token_exists: boolean; google_sign_in_loaded: boolean
  stripe_loaded: boolean; stripe_webhook_configured: boolean
}
interface PermissionHealth {
  resources: number; missing_references: number; required: number; missing_required: number
  missing_defaults: number; extra_grants: number; unsupported: number
  policy_matches: boolean; active_sysadmin: boolean; effective_admin: boolean
}
function permissionStatus(report: PermissionHealth) {
  return report.policy_matches && !report.missing_references && !report.missing_required &&
    report.active_sysadmin && report.effective_admin
}
interface Health {
  permissions?: PermissionHealth
  checked_at: string; integration_alerts: string[]; notification_delivery_available: boolean
  notifications_with_retries: number; checkouts_with_failures: number
  pending_account_reviews: number; pending_notifications: number; open_payment_reviews: number
  pending_refunds: number; overdue_checkouts: number; refunds_with_failures: number
  database_pool: { in_use: number; idle: number }
  integrations: Record<string,{ available: boolean; required: boolean }>
}
const session = useSession()
const email = useRoute().meta.tool === 'email'
const { run, busy, error: problem, notice } = useEditor()
const { data, isPending, error, refetch, isFetching } = useQuery({
  queryKey: [email ? 'gmailcert' : 'operations', session.user?.user_id], gcTime: 0, staleTime: 0,
  queryFn: async ({ signal }) => {
    if (email) {
      const m = await json<Mail>('/gmailcert', signal)
      return { sender: m.email_addr, renew: m.can_reconnect, refresh: m.gmail_refresh_available,
        flags: { 'Gmail delivery': m.gmail_loaded, 'OAuth configuration': m.secret_exists, 'Sender authorisation': m.token_exists,
          'Google sign-in': m.google_sign_in_loaded, 'Stripe': m.stripe_loaded, 'Stripe webhook': m.stripe_webhook_configured } }
    }
    const h = await json<Health>('/operations', signal)
    return { checked: h.checked_at, alerts: h.integration_alerts || [], delivery: h.notification_delivery_available,
      metrics: { 'Account reviews': h.pending_account_reviews, 'Notifications waiting': h.pending_notifications,
        'Payment reviews': h.open_payment_reviews, 'Pending refunds': h.pending_refunds, 'Failed refunds': h.refunds_with_failures,
        'Overdue checkouts': h.overdue_checkouts, 'Checkout failures': h.checkouts_with_failures,
        'Notifications with retries': h.notifications_with_retries, 'Database connections in use': h.database_pool.in_use, 'Idle connections': h.database_pool.idle },
      integrations: h.integrations, permissions: h.permissions }
  },
})
function reconnect() {
  const popup = window.open('', '_blank', 'popup,width=600,height=720')
  if (!popup) { problem.value = 'Allow the Google pop-up and try again.'; return }
  popup.opener = null
  void run(async () => {
    try {
      const url = new URL((await json<{ url: string }>('/gmailcert/renew-url')).url)
      if (url.origin !== 'https://accounts.google.com') throw Error()
      popup.location.replace(url.href)
    } catch (e) { popup.close(); throw e }
  }, 'Finish authorisation with Google, then refresh the status.')
}
function refresh() {
  if (!confirm('Refresh Gmail authorisation for this sender?')) return
  void run(async () => { await request('/gmailcert/refresh', undefined, {}, 'PUT'); await refetch() }, 'Gmail authorisation refreshed.')
}
function upload(event: Event, type: string) {
  const input = event.target as HTMLInputElement
  const file = input.files?.[0]
  input.value = ''
  if (!file || !confirm('Replace the Gmail ' + (type === 'token' ? 'sender authorisation' : 'OAuth configuration') + '?')) return
  void run(async () => {
    if (file.size > 65536) throw Error()
    await request('/gmailcert', undefined, { type, content: await file.text() }, 'PUT')
    await refetch()
  }, 'Credential updated.')
}
</script>
<template>
  <section class="stack">
    <header class="actions"><h1>{{ email ? 'Email settings' : 'System health' }}</h1><v-spacer />
      <v-btn variant="tonal" prepend-icon="refresh" :loading="isFetching" :disabled="busy" @click="refetch()">Refresh status</v-btn>
    </header>
    <LoadState :pending="isPending" :error="error" @retry="refetch()">
      <template v-if="data?.flags">
        <v-card class="pa-5 stack"><h2>{{ data.sender || 'Sender not configured' }}</h2>
          <div v-for="(value, key) in data.flags" :key="key" class="actions">
            {{ key }}<v-spacer /><v-chip :color="value ? 'primary' : 'warning'">{{ value ? 'Configured' : 'Unavailable' }}</v-chip>
          </div>
        </v-card>
        <v-card v-if="session.can(Resources.gmailcert,'PUT')" class="pa-5 stack">
          <h2>Gmail authorisation</h2>
          <div class="actions"><v-btn color="primary" :disabled="busy || !data.renew" @click="reconnect">Reconnect Gmail</v-btn>
            <v-btn variant="tonal" :disabled="busy || !data.refresh" @click="refresh">Refresh authorisation</v-btn></div>
          <details><summary>Replace a credential file</summary>
            <p class="my-3">Select the corresponding JSON file. Uploaded credentials are never displayed.</p>
            <label v-for="type in ['secret','token']" :key="type" class="d-block mb-3">
              {{ type === 'secret' ? 'OAuth configuration' : 'Sender authorisation' }}
              <input type="file" accept=".json" class="d-block w-100" :disabled="busy" @change="upload($event, type)">
            </label>
          </details>
          <v-alert v-if="problem" type="error">{{ problem }}</v-alert><p role="status">{{ notice }}</p>
        </v-card>
      </template>
      <template v-if="data?.metrics">
        <p>Checked {{ new Date(data.checked).toLocaleString() }}</p>
        <v-card class="pa-5 stack">
          <h2>Permission integrity</h2>
          <template v-if="data.permissions">
            <v-alert v-if="permissionStatus(data.permissions)" type="success" variant="tonal">
              All {{ data.permissions.required }} required SysAdmin permissions are present.
            </v-alert>
            <v-alert v-else type="error" variant="tonal">
              <p v-if="!data.permissions.policy_matches">The database and application require different SysAdmin permissions.</p>
              <p v-if="data.permissions.missing_references">Missing system references · {{ data.permissions.missing_references }}</p>
              <p v-if="data.permissions.missing_required">Missing required permissions · {{ data.permissions.missing_required }}</p>
              <p v-if="!data.permissions.active_sysadmin">There is no active SysAdmin. Check the first administrator setup.</p>
              <p v-if="!data.permissions.effective_admin">No active account can manage all security settings.</p>
            </v-alert>
            <div class="actions">
              <span>Registered resources · {{ data.permissions.resources }}</span><v-spacer />
              <span>Active SysAdmin · {{ data.permissions.active_sysadmin ? 'Yes' : 'No' }}</span>
            </div>
            <details>
              <summary>Review differences from a new installation</summary>
              <div class="stack mt-3">
                <p>Built-in groups can have different optional permissions. These differences are preserved during upgrades.</p>
                <p>Optional grants missing · {{ data.permissions.missing_defaults }}</p>
                <p>Additional grants · {{ data.permissions.extra_grants }}</p>
                <p>Unsupported grants across all groups · {{ data.permissions.unsupported }}</p>
                <p v-if="data.permissions.unsupported">These grants include retired resources or unsupported methods and scopes. They do not give access.</p>
                <v-btn v-if="session.can(Resources.securityGroup) && session.can(Resources.securityGroupResource)" variant="tonal" to="/system/groups">Review groups</v-btn>
              </div>
            </details>
          </template>
          <p v-else>Permission checks are unavailable.</p>
        </v-card>
        <v-alert v-if="!data.alerts.length" type="success" variant="tonal">No integration alerts</v-alert>
        <v-alert v-for="alert in data.alerts" :key="alert" type="warning" variant="tonal">{{ alert }}</v-alert>
        <div class="schedule-grid">
          <v-card v-for="(value, label) in data.metrics" :key="label" class="pa-5">
            <div>{{ label }}</div><strong class="text-h5">{{ value }}</strong>
          </v-card>
        </div>
        <h2>Integrations</h2>
        <p>Notification delivery · {{ data.delivery ? 'Available' : 'Unavailable' }}</p>
        <p v-for="(item, name) in data.integrations" :key="name">{{ name }} · {{ item.available ? 'Available' : 'Unavailable' }} {{ item.required ? '(required)' : '' }}</p>
      </template>
    </LoadState>
  </section>
</template>
