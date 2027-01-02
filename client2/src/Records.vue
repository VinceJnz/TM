<script setup lang="ts">
import { Resources } from './resources.ts'
import { computed, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import { useQuery } from '@tanstack/vue-query'
import { collection, request } from './api'
import { useSession } from './session'
import { useEditor } from './admin'
import LoadState from './LoadState.vue'
import Relationships from './Relationships.vue'

interface Row { id: number; version?: number; [key: string]: string | number | null | undefined }
const session = useSession()
const groups = useRoute().meta.tool === 'groups'
const selected = ref<string | undefined>(session.lists[0]?.resource)
const list = computed(() => groups
  ? { resource: Resources.securityGroup, label: 'Security groups', fields: ['name','description'], fixed: false }
  : session.lists.find(t => t.resource === selected.value) ?? session.lists[0])
const resource = computed(() => list.value.resource)
const { busy, dirty, notice, error: problem, discard, run } = useEditor()
const draft = ref<Row>()
const expanded = ref<number>()
const filter = ref('')
const panel = ref<InstanceType<typeof Relationships>>()
const { data, isPending, error, refetch } = useQuery({
  queryKey: computed(() => ['records', session.user?.user_id, resource.value] as const),
  queryFn: async ({ signal, queryKey: [, , name] }) => collection<Row>('/' + name, signal, 'offset'),
})
const title = (row: Row) => String(row[list.value.fields[0]] ?? '')
const rows = computed(() => (data.value || []).filter(r => !filter.value ||
  list.value.fields.some(f => String(r[f] ?? '').toLowerCase().includes(filter.value.trim().toLowerCase())))
  .sort((a,b) => title(a).localeCompare(title(b),'en-NZ',{ sensitivity: 'base' })))
const references = computed(() => !groups && resource.value.startsWith('security'))
const can = (method: string) => !list.value.fixed && !(references.value && method === 'POST') && session.can(resource.value, method)
const fields: Record<string,string> = { age_group: 'Age group', level_short: 'Short grade', age: 'Age range', level: 'Grade' }
function close() {
  if (!discard() || (expanded.value && panel.value && !panel.value.discard())) return false
  draft.value = undefined
  expanded.value = undefined
  dirty.value = false
  problem.value = notice.value = ''
  return true
}
function edit(row?: Row) {
  if (!close()) return
  draft.value = row ? { ...row } : { id: -1 }
}
watch(resource, () => { filter.value = '' })
function expand(id: number) {
  const next = expanded.value === id ? undefined : id
  if (close()) expanded.value = next
}
async function finish() {
  draft.value = undefined
  dirty.value = false
  await refetch()
  if (groups || resource.value.startsWith('security')) await session.refresh()
}
function save() {
  const row = draft.value
  if (!row) return
  const creating = row.id === -1
  const values = Object.fromEntries(list.value.fields.map(f => [f, String(row[f] ?? '').trim()]))
  if (!values[list.value.fields[0]]) { problem.value = 'Enter a name or value.'; return }
  if (resource.value.startsWith('security') && !confirm('Changing security definitions can affect access across all groups. Continue?')) return
  void run(async () => {
    await request('/' + resource.value + (creating ? '' : '/' + row.id), undefined,
      groups ? { ...values, version: row.version ?? 0 } : values, creating ? 'POST' : 'PUT')
    await finish()
  }, 'Record saved.')
}
function remove(row: Row) {
  if (!close() || !confirm('Delete “' + title(row) + '”? This may affect every record using it.')) return
  void run(async () => {
    const path = '/' + resource.value + '/' + row.id
    if (groups && (!Number.isSafeInteger(row.version) || !row.version || row.version < 1)) throw Error('Missing edit version')
    await request(path + (groups ? '?version=' + row.version : ''), undefined, undefined, 'DELETE')
    await finish()
  }, 'Record removed.')
}
</script>
<template>
  <section class="stack">
    <header class="actions">
      <h1>{{ groups ? 'Security groups' : 'Configuration' }}</h1><v-spacer />
      <v-btn v-if="can('POST')" color="primary" prepend-icon="add" :disabled="busy" @click="edit()">{{ groups ? 'Add group' : 'Add record' }}</v-btn>
    </header>
    <div class="schedule-grid">
      <v-select v-if="!groups" :model-value="resource" :items="session.lists" item-title="label" item-value="resource"
        label="Reference list" :disabled="busy" @update:model-value="value => { if (close()) selected = value }" />
      <v-text-field v-model="filter" label="Filter records" :disabled="busy || !!draft || !!expanded" prepend-inner-icon="search" />
    </div>
    <p v-if="list.fixed">These statuses are defined by the application.</p>
    <p v-if="references">You can edit display names and descriptions. The application uses permanent keys for access checks. Entries without a key cannot grant access.</p>
    <p v-if="notice" role="status">{{ notice }}</p>
    <v-alert v-if="problem" type="error" variant="tonal">{{ problem }}
      <v-btn @click="close() && refetch()">Reload records</v-btn>
    </v-alert>
    <LoadState :pending="isPending" :error="error" @retry="refetch()">
      <p v-if="!rows.length && !draft">No matching records.</p>
      <template v-for="row in [null,...rows]" :key="row?.id ?? 'new'">
        <v-card v-if="row || draft?.id === -1">
          <div v-if="row" class="record">
            <div class="record-body">
              <h2>{{ title(row) }}</h2>
              <p v-if="references" class="eyebrow">{{ row.system_key ? 'System key · ' + row.system_key : 'Unlinked reference' }}</p>
              <p v-if="groups" class="eyebrow">Group #{{ row.id }} · Version {{ row.version }}</p>
              <p v-for="field in list.fields.slice(1)" :key="field">{{ row[field] }}</p>
            </div>
            <v-btn v-if="groups && session.can(Resources.securityGroupResource)" variant="tonal"
              :aria-expanded="expanded === row.id" :disabled="busy" @click="expand(row.id)">Permissions</v-btn>
            <v-btn v-if="can('PUT') && row.id > 0" :disabled="busy" variant="text" @click="edit(row)">Edit</v-btn>
            <v-btn v-if="can('DELETE') && row.id > 0 && !row.system_key" :disabled="busy" variant="text" color="error" @click="remove(row)">Delete</v-btn>
          </div>
          <Relationships v-if="row && expanded === row.id && session.can(Resources.securityGroupResource)"
            :ref="el => { if (el) panel = el as InstanceType<typeof Relationships> }" class="pa-5" :parent="row.id" grants />
          <form v-if="draft && draft.id === (row?.id ?? -1)" class="stack pa-5" @input="dirty = true" @submit.prevent="save">
            <h3>{{ row ? 'Edit' : 'Add' }} · {{ list.label }}</h3>
            <v-text-field v-for="(field, index) in list.fields" :key="field" v-model="draft[field]"
              :label="fields[field] || field[0].toUpperCase() + field.slice(1)" :required="index === 0"
              :disabled="busy" :maxlength="groups ? 45 : undefined" />
            <p v-if="resource === 'userAgeGroups'">Use [18,65) for ages 18 to 64. Ranges cannot overlap. Leave blank for an unbanded category.</p>
            <div class="actions"><v-btn color="primary" type="submit" :loading="busy">Save</v-btn>
              <v-btn variant="text" :disabled="busy" @click="close">Cancel</v-btn></div>
          </form>
        </v-card>
      </template>
    </LoadState>
  </section>
</template>
