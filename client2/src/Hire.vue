<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useQuery } from '@tanstack/vue-query'
import { collection } from './api'
import { dateAt, money } from './domain'
import { nextDate, type Offer } from './booking'
import { useSession } from './session'
import DraftForm from './DraftForm.vue'
import LoadState from './LoadState.vue'

const session = useSession()
const today = dateAt(new Date().toISOString(), 'Pacific/Auckland')
const start = ref(today)
const end = ref(nextDate(today))
const qty = ref(1)
const choice = ref<number | null>(null)
const draft = ref<InstanceType<typeof DraftForm>[]>([])
function choose(id: number) {
  if (draft.value[0] && !draft.value[0].mayLeave()) return
  choice.value = choice.value === id ? null : id
}
const { data, error, isPending, refetch } = useQuery({
  queryKey: ['equipment', session.user!.user_id, start],
  enabled: computed(() => start.value >= today),
  queryFn: ({ signal }) => collection<Offer>('/tm2/direct-offers?date=' + start.value, signal),
})
const selected = computed(() => data.value?.find(o => o.id === choice.value))
watch(start, value => {
  choice.value = null
  if (value) end.value = nextDate(value)
})
watch(selected, offer => {
  if (offer?.charge_unit === 'once') end.value = nextDate(start.value)
})
function build() {
  const o = selected.value
  if (!o || !end.value || end.value <= start.value || !Number.isInteger(qty.value) || qty.value < 1) {
    throw Error('Check your dates, quantity and selection.')
  }
  return { variant_id: o.id, start_date: start.value, end_date: end.value,
    quantity: qty.value, price_minor: o.price_minor, currency: o.currency }
}
</script>

<template>
  <h1>Equipment hire</h1>
  <p class="mt-1 mb-5">Choose a start date to see your eligible rates. Availability is checked when you save.</p>
  <div class="filters">
    <v-text-field label="Start date" v-model="start" type="date" :min="today" :disabled="choice !== null" required />
    <v-btn prepend-icon="refresh" variant="text" :disabled="!start || choice !== null" @click="refetch()">Refresh offers</v-btn>
  </div>
  <p v-if="!start || start < today">Choose today or a future date.</p>
  <LoadState v-else :pending="isPending" :error="error" @retry="refetch()">
    <v-card v-if="!data?.length" class="pa-6">No direct offers for this date.</v-card>
    <div class="stack">
      <template v-for="o in data" :key="o.id">
        <v-card class="record">
          <v-icon size="30" color="primary">backpack</v-icon>
          <div class="record-body">
            <h2>{{ o.product_name }}</h2>
            <p>{{ o.variant_name }} · {{ money(o.price_minor, o.currency) }} {{ o.charge_unit === 'once' ? 'once' : 'per ' + o.charge_unit }}</p>
            <p>{{ o.description }}</p>
          </div>
          <v-btn v-if="session.canBook" :variant="choice === o.id ? 'text' : 'tonal'" color="primary"
            @click="choose(o.id)">{{ choice === o.id ? 'Close' : 'Select' }}</v-btn>
        </v-card>
        <DraftForm v-if="session.canBook && choice === o.id" ref="draft" path="/tm2/bookings/direct" :build="build">
          <div class="filters">
            <v-text-field v-model="end" type="date" label="End date (exclusive)" :min="nextDate(start)"
              :readonly="o.charge_unit === 'once'" required />
            <v-text-field v-model.number="qty" label="Quantity" type="number" min="1" step="1" required />
          </div>
        </DraftForm>
      </template>
    </div>
  </LoadState>
</template>
