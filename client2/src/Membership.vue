<script setup lang="ts">
import { computed } from 'vue'
import { useQuery, useQueryClient } from '@tanstack/vue-query'
import { collection, json, request } from './api'
import { dateAt, dateLabel, dateRange, money } from './domain'
import { useEditor } from './admin'
import { useSession } from './session'
import { checkoutKind, quote, shiftDay, type Application, type Offer, type Purchase, type Summary } from './membership'
import LoadState from './LoadState.vue'
import MembershipDeposits from './MembershipDeposits.vue'

const session = useSession()
const cache = useQueryClient()
const owner = session.user!.user_id
const canBuy = computed(() => session.can('tm2MembershipOffers','POST','own'))
const { run, busy, error: problem, notice } = useEditor()
const { data, error, isPending, isFetching, refetch } = useQuery({
  queryKey: ['membership',owner,'account'], staleTime: 0,
  queryFn: async ({signal}) => {
    const [summary, applications, purchases, offers] = await Promise.all([
      json<Summary>('/tm2/membership-summary',signal),
      collection<Application>('/tm2/membership-applications',signal),
      collection<Purchase>('/tm2/membership-history',signal),
      collection<Offer>('/tm2/membership-offers',signal,'offset'),
    ])
    return { summary, applications: applications.reverse(), purchases: purchases.reverse(),
      offers: offers.filter(o => !purchases.some(p => p.cycle_id === o.cycle_id)) }
  },
})
const today = dateAt(new Date().toISOString(),'Pacific/Auckland')
const decision = (cycle: number) => data.value?.applications.find(a => a.cycle_id === cycle)
const refresh = () => cache.invalidateQueries({queryKey:['membership']})
function reload() {
  problem.value = notice.value = ''
  void refresh()
}
function apply(offer: Offer) {
  if (!canBuy.value || !confirm('Request approval for cycle #' + offer.cycle_id + '? You will choose a current offer and pay after approval.')) return
  void run(async () => {
    await request('/tm2/membership-applications',undefined,{cycle_id:offer.cycle_id})
    await refresh()
  },'Application sent. Check this page for the decision.')
}
const action = { free:'Confirm free term', manual:'Get bank reference', card:'Pay by card' }
const state = { confirmed:'Confirmed', manual:'Awaiting deposit', checkout:'Awaiting payment confirmation', revoked:'Revoked' }
async function checkout(row: Offer | Purchase) {
  if (!canBuy.value || !confirm(row.product_name + ' · ' + row.variant_name + ' for ' + money(row.amount_minor,row.currency) +
    ' through ' + dateLabel(shiftDay(row.ends_on,-1)) + '. Continue?')) return
  let destination: string | undefined
  await run(async () => {
    const result = await json<{state:string; checkout_url?:string; manual_payment_id?:number}>('/tm2/membership-checkout',undefined,quote(row))
    if (result.state === 'checkout' && result.checkout_url) {
      const url = new URL(result.checkout_url)
      if (url.origin !== 'https://checkout.stripe.com' || url.username || url.password) throw Error()
      destination = url.href
      return
    }
    if (result.state === 'manual' && result.manual_payment_id) {
      notice.value = 'Quote reference TM2-M-' + result.manual_payment_id + ' when paying the club.'
    } else if (result.state === 'confirmed') notice.value = 'Membership term confirmed.'
    else throw Error()
    await refresh()
  })
  if (destination && session.user?.user_id === owner) window.location.assign(destination)
}
</script>
<template>
  <div class="stack">
    <header class="actions"><h1>My membership</h1>
      <v-btn variant="text" prepend-icon="refresh" :disabled="busy || isFetching" @click="reload">Refresh membership</v-btn>
    </header>
    <v-alert v-if="problem" type="error" variant="tonal">{{ problem }}</v-alert>
    <v-alert v-if="notice" role="status" type="success" variant="tonal">{{ notice }}</v-alert>
    <LoadState :pending="isPending" :error="error" @retry="refetch()">
      <v-card class="record">
        <v-icon size="36" color="primary">card_membership</v-icon>
        <div class="record-body"><div class="eyebrow">Current cover</div>
          <h2 v-if="data?.summary.active">Active {{ data.summary.covered_until ? 'through ' + dateLabel(data.summary.covered_until) : '' }}</h2>
          <h2 v-else>No active membership</h2>
          <p>Member pricing requires valid cover on the local start date of each trip.</p>
        </div>
      </v-card>
      <template v-if="data?.purchases.length">
        <h2>Purchases and payments</h2>
        <v-card v-for="p in data.purchases" :key="p.id" class="record">
          <div class="record-body"><div class="eyebrow">{{ state[p.state] }}</div>
            <h3>{{ p.product_name }} · {{ p.variant_name }}</h3>
            <p>{{ dateRange(p.starts_on,shiftDay(p.ends_on,-1)) }} · {{ money(p.amount_minor,p.currency) }}</p>
            <p v-if="p.state === 'checkout'">If you have paid, refresh membership after the club receives payment confirmation.</p>
          </div>
          <v-btn v-if="p.state === 'checkout' && canBuy" :disabled="busy || isFetching" @click="checkout(p)">Resume checkout</v-btn>
        </v-card>
      </template>
      <h2>Join or renew</h2>
      <p>Apply once for each cycle. Approval lets you select a current offer. Cover starts on the quoted dates once payment or a free term is confirmed.</p>
      <v-card v-if="!data?.offers.length" class="pa-5">
        No new offers are available for your account. The club needs a current cycle and a fee matching your age and membership status.
        <router-link v-if="session.membershipTools.length" to="/admin/memberships">Manage memberships</router-link>
      </v-card>
      <div class="schedule-grid">
        <v-card v-for="o in data?.offers" :key="o.cycle_id + '-' + o.variant_id" class="pa-5 stack">
          <div><div class="eyebrow">{{ o.starts_on > today ? 'Advance renewal' : 'Current cycle' }} · #{{ o.cycle_id }}</div>
            <h3>{{ o.product_name }} · {{ o.variant_name }}</h3>
            <p>{{ dateRange(o.starts_on,shiftDay(o.ends_on,-1)) }}</p>
          </div>
          <div><strong class="text-h6">{{ money(o.amount_minor,o.currency) }}</strong>
            <p v-if="o.full_price_minor !== o.amount_minor">Prorated from {{ money(o.full_price_minor,o.currency) }} for the full cycle.</p>
            <p v-if="checkoutKind(o.amount_minor) === 'manual'">Pay the club by bank transfer. A deposit reference will be provided.</p>
          </div>
          <div class="actions">
            <strong v-if="decision(o.cycle_id)?.status === 'pending'">Awaiting approval</strong>
            <template v-else-if="decision(o.cycle_id)?.status === 'approved'">
              <strong>Approved</strong>
              <v-btn v-if="canBuy" color="primary" :disabled="busy || isFetching" @click="checkout(o)">{{ action[checkoutKind(o.amount_minor)] }}</v-btn>
            </template>
            <v-btn v-else-if="canBuy" color="primary" :disabled="busy || isFetching" @click="apply(o)">
              {{ decision(o.cycle_id)?.status === 'declined' ? 'Apply again' : 'Request approval' }}
            </v-btn>
          </div>
        </v-card>
      </div>
      <template v-if="data?.applications.length">
        <h2>Application history</h2>
        <v-card v-for="a in data.applications" :key="a.id" class="record">
          <div class="record-body"><div class="eyebrow">Cycle #{{ a.cycle_id }} · {{ a.status }}</div>
            <p>Applied {{ dateLabel(dateAt(a.requested_at,'Pacific/Auckland')) }}</p><p v-if="a.reason">{{ a.reason }}</p>
          </div>
        </v-card>
      </template>
    </LoadState>
    <MembershipDeposits personal />
  </div>
</template>
