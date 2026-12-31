<script setup lang="ts">
import { computed, ref } from 'vue'
import { useQuery } from '@tanstack/vue-query'
import { useSession } from './session'
import { request } from './api'
import LoadState from './LoadState.vue'

interface Entry {
  id: string; recorded_at: string; actor_id: string | null
  resource: string; operation: string; record_id: number
}
const session = useSession()
const names: Record<string,string> = { account: 'Account', profile_email: 'Profile email',
  st_group: 'Group', st_group_resource: 'Grant', st_user_group: 'Membership' }
const verbs: Record<string,string> = { INSERT: 'Created', UPDATE: 'Updated', DELETE: 'Removed' }
const cursors = ref(['0'])
const { data, error, isPending, isFetching, refetch } = useQuery({
  queryKey: computed(() => ['securityAudit', session.user?.user_id, cursors.value.at(-1)!] as const),
  staleTime: 0, gcTime: 0,
  queryFn: async ({ signal, queryKey: [, , before] }) => {
    const response = await request('/securityAudit?limit=25&before=' + before, signal)
    const rows: Entry[] = await response.json()
    const next = response.headers.get('X-Next-Cursor')
    if (!Array.isArray(rows) || (next && (!/^[1-9]\d*$/.test(next) || next !== rows.at(-1)?.id ||
        (before !== '0' && BigInt(next) >= BigInt(before))))) throw Error('Invalid audit page')
    return { rows, next }
  },
})
function newest() {
  if (cursors.value.length === 1) void refetch()
  else cursors.value = ['0']
}
</script>
<template>
  <section class="stack">
    <header class="actions">
      <h1>Security audit</h1><v-spacer />
      <v-btn variant="tonal" prepend-icon="refresh" :loading="isFetching" @click="newest">Latest changes</v-btn>
    </header>
    <p>Account and permission changes, newest first. Times use your local time zone. Only recorded user IDs are shown.</p>
    <LoadState :pending="isPending" :error="error" @retry="refetch()">
      <p v-if="!data?.rows.length">No recorded changes.</p>
      <v-card v-for="item in data?.rows" :key="item.id" class="record">
        <v-icon color="primary">history</v-icon>
        <div class="record-body">
          <h2>{{ names[item.resource] ?? 'Record' }} #{{ item.record_id }}</h2>
          <p>{{ item.actor_id ? 'User #' + item.actor_id : 'No user ID recorded' }}</p>
          <time :datetime="item.recorded_at">{{ new Date(item.recorded_at).toLocaleString('en-NZ') }}</time>
        </div>
        <v-chip color="primary">{{ verbs[item.operation] ?? 'Changed' }}</v-chip>
      </v-card>
      <nav v-if="data?.next || cursors.length > 1" aria-label="Audit pages" class="actions">
        <v-btn variant="outlined" :disabled="cursors.length === 1" @click="cursors.pop()">Newer</v-btn>
        <span aria-live="polite">Page {{ cursors.length }}</span>
        <v-btn variant="outlined" :disabled="!data?.next" @click="data?.next && cursors.push(data.next)">Older</v-btn>
      </nav>
    </LoadState>
  </section>
</template>
