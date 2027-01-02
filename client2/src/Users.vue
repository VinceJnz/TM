<script setup lang="ts">
import { Resources } from './resources.ts'
import { computed, ref, watch } from 'vue'
import { useQuery } from '@tanstack/vue-query'
import { json, request } from './api'
import { useSession } from './session'
import Account from './Account.vue'
import LoadState from './LoadState.vue'

interface Summary { id: number; name: string; username: string; user_account_status_id?: number }
const session = useSession()
const search = ref('')
const term = ref('')
const cursors = ref([0])
const after = computed(() => cursors.value.at(-1)!)
const opened = ref<number>()
const notice = ref('')
const editor = ref<InstanceType<typeof Account>>()
const blocked = computed(() => !!editor.value?.busy)
function open(id?: number) {
  if (editor.value && !editor.value.discard()) return false
  if (id !== opened.value) editor.value = undefined
  opened.value = id
  notice.value = ''
  return true
}
watch(search, (value, _, cleanup) => {
  const timer = window.setTimeout(() => {
    if (value.trim() === term.value) return
    if (!open()) { search.value = term.value; return }
    cursors.value = [0]
    term.value = value.trim()
  }, 300)
  cleanup(() => clearTimeout(timer))
})
const { data, isPending, error, refetch } = useQuery({
  queryKey: computed(() => ['directory', session.user?.user_id, term.value, after.value] as const),
  queryFn: async ({ signal, queryKey: [, , q, cursor] }) => {
    if (q) return { rows: q.length < 2 ? [] : await json<Summary[]>('/users/lookup?q=' + encodeURIComponent(q), signal), next: 0 }
    const response = await request('/users?pagination=cursor&limit=25&after=' + cursor, signal)
    const next = Number(response.headers.get('X-Next-Cursor'))
    if (next && (!Number.isSafeInteger(next) || next <= cursor)) throw Error()
    const rows: Summary[] = await response.json()
    return { rows: rows.map(({ id, name, username, user_account_status_id }) =>
      ({ id, name, username, user_account_status_id })), next }
  },
})
async function saved(message: string) {
  editor.value = undefined
  opened.value = undefined
  notice.value = message
  await refetch()
}
</script>
<template>
  <div class="stack">
    <header class="actions"><h1>Users</h1><v-spacer />
      <v-btn v-if="session.can(Resources.users,'POST') && opened !== 0" color="primary" prepend-icon="person_add" :disabled="blocked" @click="open(0)">Add user</v-btn>
    </header>
    <v-text-field v-model="search" label="Search by name or username" maxlength="100" prepend-inner-icon="search"
      hint="Enter at least two characters. Refine your search if 25 matches appear." persistent-hint :disabled="blocked" />
    <p v-if="notice" role="status">{{ notice }}</p>
    <Account v-if="opened === 0" ref="editor" :id="0" @close="open()" @saved="saved" />
    <LoadState :pending="isPending" :error="error" @retry="refetch()">
      <p v-if="!data?.rows.length" role="status">{{ term.length === 1 ? 'Keep typing to search.' : 'No matching accounts.' }}</p>
      <v-card v-for="item in data?.rows" :key="item.id">
        <div class="record">
          <v-avatar color="primary">{{ item.name.slice(0,1) }}</v-avatar>
          <div class="record-body"><h2>{{ item.name }}</h2><p>{{ item.username }} · #{{ item.id }}</p></div>
          <v-chip v-if="item.user_account_status_id != null" color="primary">
            {{ ['New','Verified','Active','Disabled','Reset required','For deletion','Reset required'][item.user_account_status_id] || 'Review' }}
          </v-chip>
          <v-btn variant="tonal" :disabled="blocked" :aria-expanded="opened === item.id"
            @click="open(opened === item.id ? undefined : item.id)">{{ opened === item.id ? 'Close user' : 'Manage user' }}</v-btn>
        </div>
        <Account v-if="opened === item.id" :ref="el => { if (el) editor = el as InstanceType<typeof Account> }"
          :id="item.id" @close="open()" @saved="saved" />
      </v-card>
    </LoadState>
    <nav v-if="cursors.length > 1 || data?.next" class="actions" aria-label="User pages">
      <v-btn :disabled="cursors.length === 1 || blocked" @click="open() && cursors.pop()">Previous</v-btn>
      <span>Page {{ cursors.length }}</span>
      <v-btn :disabled="!data?.next || blocked" @click="open() && data?.next && cursors.push(data.next)">Next</v-btn>
    </nav>
  </div>
</template>
