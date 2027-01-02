<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useQuery } from '@tanstack/vue-query'
import { collection, json, request } from './api'
import { useSession } from './session'
import { byAge, useEditor, type Age } from './admin'
import BirthDate from './BirthDate.vue'
import Privacy from './Privacy.vue'
import Relationships from './Relationships.vue'
import LoadState from './LoadState.vue'

const props = defineProps<{ id: number }>()
const emit = defineEmits<{ close: []; saved: [message: string] }>()
const session = useSession()
const { busy, dirty, discard, error: problem, notice, run } = useEditor()
const relation = ref<InstanceType<typeof Relationships>>()
defineExpose({ busy: computed(() => busy.value || relation.value?.busy),
  discard: () => discard() && (!relation.value || relation.value.discard()) })
const writable = computed(() => session.can('users', props.id ? 'PUT' : 'POST'))
const blank = { version: 0, name: '', username: '', email: '', user_address: '', user_birth_date: '',
  member_code: '', user_age_group_id: 0, user_account_status_id: null as number | null,
  member_status_id: null as number | null, user_account_hidden: true }
const draft = ref({ ...blank })
const reason = ref('')
interface Status { id: number; status: string }
const sort = (a: Status,b: Status) => a.status.localeCompare(b.status, 'en-NZ', { sensitivity: 'base' })
const { data, isPending, error, refetch } = useQuery({
  queryKey: ['account', session.user?.user_id, props.id], gcTime: 0,
  queryFn: async ({ signal }) => {
    const [rows, accounts, members, ages] = await Promise.all([
      props.id ? json<(typeof blank & { id: number })[]>('/users/' + props.id, signal) : [],
      collection<Status>('/users/account-status-choices', signal, 'offset'),
      collection<Status>('/users/member-status-choices', signal, 'offset'),
      collection<Age>('/userAgeGroups', signal),
    ])
    if (props.id && rows[0]?.id !== props.id) throw Error()
    // Earlier registrations can have an unset membership. Preserve it on unrelated edits.
    if (rows[0]?.member_status_id === 0 && !members.some(m => m.id === 0)) {
      members.push({ id: 0, status: 'Not set' })
    }
    return { record: rows[0] ?? blank, accounts: accounts.sort(sort), members: members.sort(sort),
      ages: [{ id: 0, age_group: 'Not set' }, ...ages.sort(byAge)] }
  },
})
function reset() {
  const row = data.value?.record
  if (!row) return
  draft.value = { ...row, user_birth_date: row.user_birth_date?.startsWith('0001') ? '' : row.user_birth_date?.slice(0, 10) || '' }
  reason.value = problem.value = ''
  dirty.value = false
}
watch(data, () => { if (!dirty.value) reset() }, { immediate: true })
const sensitive = computed(() => props.id && (['email','username','user_account_status_id'] as const)
  .some(key => draft.value[key] !== data.value?.record[key]))
const valid = computed(() => data.value?.accounts.some(s => s.id === draft.value.user_account_status_id)
  && data.value.members.some(s => s.id === draft.value.member_status_id)
  && data.value.ages.some(s => s.id === draft.value.user_age_group_id))
function save() {
  if (!valid.value || !writable.value || (relation.value && !relation.value.discard())) return
  if (sensitive.value && !reason.value.trim()) { problem.value = 'Enter a reason for the account change.'; return }
  const d = draft.value
  const body = { version: d.version, name: d.name, username: d.username, email: d.email, user_address: d.user_address,
    user_birth_date: (d.user_birth_date || '0001-01-01') + 'T00:00:00Z', member_code: d.member_code,
    user_age_group_id: d.user_age_group_id, user_account_status_id: d.user_account_status_id,
    member_status_id: d.member_status_id, user_account_hidden: d.user_account_hidden }
  void run(async () => {
    const response = await request(props.id ? '/users/' + props.id : '/users', undefined, body,
      props.id ? 'PUT' : 'POST', reason.value.trim())
    dirty.value = false
    if (props.id === session.user?.user_id) await session.refresh()
    emit('saved', props.id ? 'Account updated.' : 'Created user #' + await response.json())
  })
}
function approval() {
  if (!confirm('Queue an approval email for ' + data.value?.record.email + '?')) return
  void run(async () => {
    const response = await json<{ queued: boolean }>('/users/' + props.id + '/approval-email', undefined, {})
    notice.value = response.queued ? 'Approval email queued.' : 'Approval email already requested.'
  })
}
async function reload() {
  if (discard() && !(await refetch()).error) reset()
}
</script>
<template>
  <section class="pa-5 stack">
    <h2>{{ id ? 'Account details' : 'New user' }}</h2>
    <p v-if="id && data">User #{{ id }} · Version {{ data.record.version }}</p>
    <LoadState :pending="isPending" :error="error" @retry="refetch()">
      <form class="stack" @submit.prevent="save" @input="dirty = true">
        <fieldset :disabled="busy || !writable" class="schedule-grid">
          <v-text-field v-model="draft.name" label="Full name" required maxlength="255" />
          <v-text-field v-model="draft.username" label="Username" required minlength="3" maxlength="20" />
          <v-text-field v-model="draft.email" label="Email address" type="email" required />
          <v-text-field v-model="draft.user_address" label="Address" maxlength="255" />
          <BirthDate v-model="draft.user_birth_date" />
          <v-text-field v-model="draft.member_code" label="Member code" maxlength="20" />
          <v-select v-model="draft.user_age_group_id" label="Age group" :items="data?.ages" item-title="age_group" item-value="id" :disabled="busy || !writable" @update:model-value="dirty = true" />
          <v-select v-model="draft.member_status_id" label="Membership status" :items="data?.members" item-title="status" item-value="id" :disabled="busy || !writable" @update:model-value="dirty = true" />
          <v-select v-model="draft.user_account_status_id" label="Account status" :items="data?.accounts" item-title="status" item-value="id" :disabled="busy || !writable" @update:model-value="dirty = true" />
          <Privacy admin v-model="draft.user_account_hidden" />
        </fieldset>
        <div class="stack">
          <p>Membership status alone does not give dated cover or member prices. The person applies or renews from My membership and completes checkout after approval.</p>
          <div v-if="id && session.can('tm2MembershipApprovals')">
            <v-btn color="primary" variant="tonal" :to="{path:'/admin/memberships/approvals',query:{account:id}}">View membership applications</v-btn>
          </div>
        </div>
        <p v-if="sensitive">Changing the username, email or account status signs this account out of existing sessions.</p>
        <v-text-field v-if="sensitive" v-model="reason" label="Reason for account change" required maxlength="500" :disabled="busy" />
        <p v-if="!valid && writable">Choose an available status and age group before saving.</p>
        <v-alert v-if="problem" type="error" variant="tonal">{{ problem }}
          <v-btn v-if="id" @click="reload">Reload user</v-btn>
        </v-alert>
        <div class="actions">
          <v-btn v-if="writable" type="submit" color="primary" :disabled="!valid || !!relation?.busy" :loading="busy">Save user</v-btn>
          <v-btn variant="text" @click="emit('close')">Cancel</v-btn>
          <v-btn v-if="id && data?.record.user_account_status_id === 2 && session.can('users','POST')"
            variant="outlined" :disabled="busy || dirty" @click="approval">Send approval email</v-btn>
        </div>
        <p v-if="notice" role="status">{{ notice }}</p>
      </form>
      <Relationships v-if="id && session.can('securityUserGroup') && session.can('securityGroup')" ref="relation" :parent="id" :disabled="busy" />
    </LoadState>
  </section>
</template>
