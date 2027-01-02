<script setup lang="ts">
import { Resources, grantOptions } from './resources.ts'
import { computed, ref } from 'vue'
import { useQuery } from '@tanstack/vue-query'
import { useSession } from './session'
import { collection, request } from './api'
import { byName, useEditor, type Choice } from './admin'
import LoadState from './LoadState.vue'

interface Link {
  id: number; version: number; group_id: number; group_name: string; user_id?: number
  resource_id?: number; resource?: string; access_level_id?: number; access_level?: string
  access_scope_id?: number; access_scope?: string
}
const props = defineProps<{ parent: number; grants?: boolean; disabled?: boolean }>()
const session = useSession()
const resource = props.grants ? Resources.securityGroupResource : Resources.securityUserGroup
const path = '/' + resource
const noun = props.grants ? 'grant' : 'membership'
const { busy, dirty, error, notice, discard, run } = useEditor()
defineExpose({ busy, discard })
const draft = ref<Partial<Link>>()
const fields = props.grants ? [
  { key: 'resource_id', label: 'Resource', path: '/securityResource' },
  { key: 'access_level_id', label: 'Method', path: '/securityAccessLevel' },
  { key: 'access_scope_id', label: 'Scope', path: '/securityAccessScope' },
] as const : [{ key: 'group_id', label: 'Security group', path: '/securityGroup' }] as const
const hasChoices = computed(() => fields.every(f => session.can(f.path.slice(1))))
const locked = computed(() => props.disabled || busy.value)
const key = [resource, session.user?.user_id, props.parent]
const { data, isPending, error: loadError, refetch } = useQuery({
  queryKey: key, staleTime: 0,
  queryFn: async ({ signal }) => {
    const rows = await collection<Link>(path + (props.grants ? '?group_id=' : '?user_id=') + props.parent, signal)
    if (rows.some(r => (props.grants ? r.group_id : r.user_id) !== props.parent)) throw Error()
    return rows
  },
})
const choices = useQuery({
  queryKey: [...key, 'choices'], enabled: computed(() => !!draft.value && hasChoices.value),
  queryFn: ({ signal }) => Promise.all(fields.map(async field => {
    const items = await collection<Choice & { system_key?: string | null }>(field.path, signal)
    return { ...field, items: items.sort(byName) }
  })),
})
const available = computed(() => {
  const lists = choices.data.value || []
  if (!props.grants) return lists
  const selected = (key: keyof Link) => lists.find(f => f.key === key)?.items.find(i => i.id === draft.value?.[key])?.system_key
  const resource = selected('resource_id')
  const method = selected('access_level_id')
  return lists.map(field => ({ ...field, items: field.items.filter(item => grantOptions.some(option => {
    if (field.key === 'resource_id') return option.resource === item.system_key
    if (option.resource !== resource) return false
    if (field.key === 'access_level_id') return option.method === item.system_key
    return option.method === method && option.scope === item.system_key
  })) }))
})
const valid = computed(() => available.value.length > 0 && available.value.every(f => f.items.some(i => i.id === draft.value?.[f.key])))
function changed(key: string) {
  dirty.value = true
  if (!draft.value || !props.grants) return
  if (key === 'resource_id') draft.value.access_level_id = undefined
  if (key !== 'access_scope_id') draft.value.access_scope_id = undefined
}
function edit(row?: Link) {
  if (!discard()) return
  draft.value = row ? { ...row } : {}
  error.value = notice.value = ''
  dirty.value = false
}
function label(row: Link) {
  return props.grants ? [row.resource, row.access_level?.toUpperCase(), row.access_scope].join(' · ') : row.group_name
}
async function refresh() {
  draft.value = undefined
  dirty.value = false
  await refetch()
  if (props.grants || props.parent === session.user?.user_id) await session.refresh()
}
function save() {
  const d = draft.value
  if (!d || !session.can(resource, d.id ? 'PUT' : 'POST') || !valid.value || !confirm('Save this ' + noun + ' and update access?')) return
  void run(async () => {
    const body = props.grants ? { group_id: props.parent, resource_id: d.resource_id,
      access_level_id: d.access_level_id, access_scope_id: d.access_scope_id } :
      { user_id: props.parent, group_id: d.group_id }
    await request(path + (d.id ? '/' + d.id : ''), undefined, { ...body, version: d.version ?? 0 }, d.id ? 'PUT' : 'POST')
    await refresh()
  }, 'Access updated.')
}
function remove(row: Link) {
  if (!session.can(resource, 'DELETE') || !discard() || !confirm('Remove ' + label(row) + ' from this ' + (props.grants ? 'group' : 'user') + '?')) return
  void run(async () => {
    if (!Number.isSafeInteger(row.version) || row.version < 1) throw Error('Missing edit version')
    await request(path + '/' + row.id + '?version=' + row.version, undefined, undefined, 'DELETE')
    await refresh()
    notice.value = props.grants ? 'Grant removed.' : 'Group membership removed.'
  })
}
</script>
<template>
  <section class="stack">
    <v-divider />
    <div class="actions">
      <h3>{{ grants ? 'Resource permissions' : 'Group memberships' }}</h3>
      <v-btn v-if="hasChoices && session.can(resource,'POST')" color="primary" variant="tonal" :disabled="locked" @click="edit()">
        {{ grants ? 'Add grant' : 'Add to group' }}
      </v-btn>
    </div>
    <LoadState :pending="isPending" :error="loadError" @retry="refetch()">
      <v-alert v-if="error" type="error" variant="tonal">{{ error }}
        <v-btn :disabled="locked" @click="discard() && refresh()">Reload</v-btn>
      </v-alert>
      <p v-if="notice" role="status">{{ notice }}</p>
      <p v-if="!data?.length">No {{ grants ? 'grants' : 'memberships' }} yet.</p>
      <div v-for="row in [null, ...(data || [])]" :key="row?.id ?? 'new'" class="stack">
        <div v-if="row" class="actions">
          <strong>{{ label(row) }}</strong><v-spacer />
          <v-btn v-if="hasChoices && session.can(resource,'PUT')" variant="text" :disabled="locked" @click="edit(row)">Edit {{ noun }}</v-btn>
          <v-btn v-if="session.can(resource,'DELETE')" variant="text" color="error" :disabled="locked" @click="remove(row)">Remove {{ noun }}</v-btn>
        </div>
        <form v-if="draft && draft.id === row?.id && hasChoices" class="stack" @submit.prevent="save">
          <LoadState :pending="choices.isPending.value" :error="choices.error.value" @retry="choices.refetch()">
            <v-autocomplete v-for="field in available" :key="field.key" v-model="draft[field.key]"
              :label="field.label" :items="field.items" item-title="name" item-value="id" variant="outlined"
              :disabled="locked || !field.items.length" hide-details @update:model-value="changed(field.key)" />
            <p v-if="!valid">Choose an available value in each field.</p>
          </LoadState>
          <div class="actions">
            <v-btn color="primary" type="submit" :disabled="!valid || locked">Save {{ noun }}</v-btn>
            <v-btn variant="text" :disabled="locked" @click="discard() && (draft = undefined, dirty = false)">Cancel</v-btn>
          </div>
        </form>
      </div>
    </LoadState>
  </section>
</template>
