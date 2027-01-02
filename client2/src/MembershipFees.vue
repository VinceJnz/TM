<script setup lang="ts">
import { Resources } from './resources.ts'
import { computed, ref } from 'vue'
import { useQuery, useQueryClient } from '@tanstack/vue-query'
import { collection, json, request } from './api'
import { byName, type Choice, useEditor } from './admin'
import { useSession } from './session'
import { cents, feeAvailability, membershipFees, type FeeProduct } from './membership'
import { money } from './domain'
import LoadState from './LoadState.vue'

const path = '/tm2/catalogue/admin'
const session = useSession()
const cache = useQueryClient()
const { data, isPending, error, refetch } = useQuery({
  queryKey: ['membershipFees',session.user?.user_id],
  queryFn: async ({signal}) => {
    const [products, choices] = await Promise.all([
      collection<FeeProduct>(path,signal),
      json<{groups: Choice[]; age_groups: Choice[]}>(path + '/choices',signal),
    ])
    return {
      groups: choices.groups.sort(byName), ages: choices.age_groups.sort(byName),
      fees: membershipFees(products),
    }
  },
})
const available = computed(() => feeAvailability(data.value?.fees ?? []))
const { dirty, busy, discard, error: problem, notice, run } = useEditor()
const adding = ref(false)
const name = ref('')
const groups = ref<number[]>([])
const rate = () => ({ age: null as number|null, code:'', amount:'' })
const rows = ref([rate()])
const valid = computed(() => {
  const assigned = new Set<string>()
  return name.value.trim() && rows.value.every(row => {
    if (!row.code.trim() || cents(row.amount) === null || !data.value?.ages.some(a => a.id === row.age)) return false
    for (const key of ['code-' + row.code.trim().toLowerCase(), 'age-' + row.age]) {
      if (assigned.has(key)) return false
      assigned.add(key)
    }
    return true
  })
})
function rates(row: ReturnType<typeof rate>) {
  // The catalogue also serves trip pricing. Both compatibility flags share one fee here.
  return [false,true].map(is_member => ({ age_group_id: row.age, is_member }))
}
function close() {
  adding.value = dirty.value = false
  name.value = problem.value = ''
  groups.value = []
  rows.value = [rate()]
}
function publish() {
  if (!valid.value || !confirm('Publish ' + name.value.trim() + ' for eligible accounts? Check all fees before publishing.')) return
  void run(async () => {
    await request(path,undefined,{
      name: name.value.trim(), description: '', data: {}, stock_pools: [],
      visibility: groups.value.length ? 'restricted' : 'authenticated', group_ids: groups.value,
      variants: rows.value.map(row => ({
        name: data.value!.ages.find(a => a.id === row.age)!.name,
        description: '', stock_code: row.code.trim(), data: {}, pool_number: 0, charge_unit: 'membership_term',
        price_minor: cents(row.amount), currency: 'NZD', rates: rates(row),
      })),
    })
    close()
    await Promise.all([refetch(), ...['fees','membership'].map(key => cache.invalidateQueries({ queryKey: [key] }))])
  }, 'Membership fees published.')
}
</script>
<template>
  <section class="stack">
    <header class="actions"><h2>Membership fees</h2>
      <v-spacer />
      <v-btn v-if="session.can(Resources.tm2Catalogue,'POST') && !adding && data?.ages.length" color="primary" prepend-icon="add" @click="adding = true">Add membership fee</v-btn>
    </header>
    <p>Set prices for a full membership cycle. People apply through My membership. The club calendar determines the fee for the remaining days.</p>
    <LoadState :pending="isPending" :error="error" @retry="refetch()">
      <v-alert v-if="!available" type="warning" variant="tonal">Publish a fee for each eligible age group to enable applications and renewals.</v-alert>
      <p v-if="!data?.ages.length">Configure age ranges in System administration before creating fees.</p>
      <v-card v-if="adding && session.can(Resources.tm2Catalogue,'POST')" class="pa-5">
        <form class="stack" @submit.prevent="publish" @input="dirty = true">
          <v-text-field v-model="name" label="Membership name" maxlength="255" required :disabled="busy" />
          <v-autocomplete v-model="groups" label="Restrict to groups (optional)" multiple chips closable-chips
            :items="data?.groups" item-title="name" item-value="id" :disabled="busy" @update:model-value="dirty = true" />
          <p>Leave groups empty to include all signed-in accounts. Use a unique stock code per rate and choose one fee per age group.</p>
          <p>The same price applies to new and renewing members in each age group.</p>
          <div v-for="(row,i) in rows" :key="i" class="stack">
            <div class="actions"><h3>Rate {{ i+1 }}</h3>
              <v-btn v-if="rows.length > 1" variant="text" :disabled="busy" @click="rows.splice(i,1); dirty = true">Remove rate</v-btn>
            </div>
            <div class="schedule-grid">
              <v-select v-model="row.age" label="Age group" :items="data?.ages" item-title="name" item-value="id" :disabled="busy" @update:model-value="dirty = true" />
              <v-text-field v-model="row.amount" label="Full fee (NZD)" inputmode="decimal" required :disabled="busy" />
              <v-text-field v-model="row.code" label="Stock code" maxlength="255" required :disabled="busy" />
            </div>
          </div>
          <v-alert v-if="problem" type="error" variant="tonal">{{ problem }}</v-alert>
          <div class="actions">
            <v-btn variant="tonal" :disabled="busy" @click="rows.push(rate()); dirty = true">Add rate</v-btn>
            <v-btn type="submit" color="primary" :loading="busy" :disabled="!valid">Publish fees</v-btn>
            <v-btn variant="text" @click="discard() && close()">Cancel</v-btn>
          </div>
        </form>
      </v-card>
      <p v-if="notice" role="status">{{ notice }}</p>
      <v-card v-if="!data?.fees.length" class="pa-5">No membership fees yet.</v-card>
      <v-card v-for="fee in data?.fees" :key="fee.id" class="record">
        <v-icon color="primary">sell</v-icon>
        <div class="record-body"><h3>{{ fee.product }}</h3>
          <p>{{ fee.ages.map(id => data?.ages.find(a => a.id === id)?.name ?? '#' + id).join(', ') || 'No age groups' }}
            · {{ fee.restricted ? 'Restricted groups' : 'All signed-in accounts' }}</p>
          <p>{{ fee.stock_code }} · {{ fee.state }}</p>
        </div>
        <strong>{{ money(fee.price_minor,'NZD') }}</strong>
      </v-card>
    </LoadState>
  </section>
</template>
