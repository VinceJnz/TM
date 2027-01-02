<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useQuery } from '@tanstack/vue-query'
import { collection, json } from './api'
import { membershipLabel } from './membership'
import { money } from './domain'
import { useSession } from './session'
import LoadState from './LoadState.vue'

interface TripRate {
  trip_cost_group_id: number
  member_status: string
  user_age_group: string
  season: string
  amount: number
}
interface Product {
  id: number
  name: string
  state: string
  stock_pools: { id: number; name: string; quantity: number }[]
  variants: {
    id: number; name: string; charge_unit: 'night' | 'day' | 'once' | 'membership_term'
    price_minor: number; currency: string; stock_code: string; stock_pool_id: number | null
    retired: boolean; rates: { age_group_id: number; is_member: boolean }[]
  }[]
}
interface Rate {
  label: string
  detail: string
  price: string
}
interface Schedule {
  key: string
  name: string
  kind: string
  icon: string
  state: string
  rates: Rate[]
}
const session = useSession()
const search = ref('')
const kind = ref('All types')
const page = ref(1)
const categories = {
  membership_term: ['Membership', 'card_membership', 'per term'],
  day: ['Equipment hire', 'backpack', 'per day'],
  once: ['Equipment hire', 'backpack', 'once'],
  night: ['Accommodation', 'cabin', 'per night'],
} as const

async function tripSchedules(signal: AbortSignal): Promise<Schedule[]> {
  const [groups, rates] = await Promise.all([
    collection<{ id: number; description: string }>('/tripCostGroups', signal),
    collection<TripRate>('/tripCosts', signal),
  ])
  return groups.map(group => ({
    key: 'trip-' + group.id, name: group.description, kind: 'Trip', icon: 'landscape',
    state: 'Original trips',
    rates: rates.filter(rate => rate.trip_cost_group_id === group.id).map(rate => ({
      label: [rate.user_age_group, rate.member_status].filter(Boolean).join(' · '),
      detail: rate.season,
      price: 'NZ$' + rate.amount.toFixed(2) + ' per day',
    })),
  }))
}

async function productSchedules(signal: AbortSignal): Promise<Schedule[]> {
  const [products, choices] = await Promise.all([
    collection<Product>('/tm2/catalogue/admin', signal),
    json<{ age_groups: { id: number; name: string }[] }>('/tm2/catalogue/admin/choices', signal),
  ])
  const ages = new Map(choices.age_groups.map(group => [group.id, group.name]))
  const schedules = new Map<string, Schedule>()
  for (const product of products) {
    for (const variant of product.variants) {
      const [type, icon, unit] = categories[variant.charge_unit]
      const key = product.id + '-' + type
      const schedule: Schedule = schedules.get(key) ?? {
        key, name: product.name, kind: type, icon, state: product.state, rates: [],
      }
      const pool = product.stock_pools.find(p => p.id === variant.stock_pool_id)
      const criteria = [...new Set(variant.rates.map(r =>
        (ages.get(r.age_group_id) ?? 'Age group #' + r.age_group_id) +
        (variant.charge_unit === 'membership_term' ? '' : r.is_member ? ' member' : ' non-member')))]
      schedule.rates.push({
        label: (variant.charge_unit === 'membership_term' ? membershipLabel(variant.name) : variant.name) + (variant.retired ? ' (retired)' : ''),
        detail: [variant.stock_code, ...criteria, pool && (pool.name + ' · pool capacity ' + pool.quantity)]
          .filter(Boolean).join(' · '),
        price: money(variant.price_minor, variant.currency) + ' ' + unit,
      })
      schedules.set(key, schedule)
    }
  }
  return [...schedules.values()]
}

const { data, isPending, error, refetch } = useQuery({
  queryKey: computed(() => ['fees', session.user?.user_id, session.tripFeeAccess, session.catalogueAccess]),
  queryFn: async ({ signal }) => (await Promise.all([
    session.tripFeeAccess ? tripSchedules(signal) : [],
    session.catalogueAccess ? productSchedules(signal) : [],
  ])).flat().sort((a, b) => a.name.localeCompare(b.name, 'en-NZ', { sensitivity: 'base' })),
})
const types = computed(() => ['All types', ...new Set(data.value?.map(s => s.kind))])
const matches = computed(() => {
  const term = search.value.trim().toLowerCase()
  return (data.value ?? []).filter(s => (kind.value === 'All types' || s.kind === kind.value) &&
    [s.name, s.kind, ...s.rates.map(rate => rate.label + ' ' + rate.detail)].some(text => text.toLowerCase().includes(term)))
})
watch([search, kind, data], () => { page.value = 1 })
</script>

<template>
  <div class="stack">
    <header class="actions">
      <h1>Fees and stock</h1>
      <v-btn prepend-icon="refresh" variant="text" @click="refetch()">Refresh</v-btn>
    </header>
    <p>Review standard prices before discounts or membership adjustments. Stock capacity is shared by variants using the same pool.</p>
    <LoadState :pending="isPending" :error="error" @retry="refetch()">
      <v-card v-if="!data?.length" class="pa-6">No fee schedules are available for your account.</v-card>
      <template v-else>
        <div class="filters">
          <v-text-field v-model="search" label="Search schedules or stock codes" prepend-inner-icon="search" />
          <v-select v-model="kind" :items="types" label="Fee type" />
        </div>
        <p role="status">{{ matches.length }} {{ matches.length === 1 ? 'schedule' : 'schedules' }}</p>
        <v-card v-for="item in matches.slice((page - 1) * 10, page * 10)" :key="item.key" class="pa-4">
          <details>
            <summary class="pa-1">
              <v-icon color="primary" class="mx-2">{{ item.icon }}</v-icon>{{ item.name }}
              <span class="d-block mt-2 text-body-2">{{ item.kind }} · {{ item.state }} ·
                {{ item.rates.length }} {{ item.rates.length === 1 ? 'rate' : 'rates' }}</span>
            </summary>
            <p v-if="!item.rates.length" class="mt-2">No rates assigned.</p>
            <div v-for="(rate, index) in item.rates" :key="index" class="actions fee-row">
              <div><strong>{{ rate.label }}</strong><p class="text-body-2">{{ rate.detail }}</p></div>
              <strong class="text-primary">{{ rate.price }}</strong>
            </div>
          </details>
        </v-card>
        <v-pagination v-if="matches.length > 10" v-model="page" :length="Math.ceil(matches.length / 10)" />
      </template>
    </LoadState>
  </div>
</template>

<style scoped>
details { overflow-wrap: anywhere; }
.fee-row { padding: 14px 4px 4px; margin-top: 10px; border-top: 1px solid var(--rule); }
.fee-row > div { flex: 1 1 220px; min-width: 0; }
</style>
