<script setup lang="ts">
import { Resources } from './resources.ts'
import { computed } from 'vue'
import { useQuery, useQueryClient } from '@tanstack/vue-query'
import { collection, json, request } from './api'
import { dateAt, dateLabel, dateRange, money } from './domain'
import { useEditor } from './admin'
import { useSession } from './session'
import { membershipLabel, checkoutKind, quote, shiftDay, type Application, type Offer, type Purchase, type Summary } from './membership'
import LoadState from './LoadState.vue'
import MembershipDeposits from './MembershipDeposits.vue'

const session = useSession()
const cache = useQueryClient()
const owner = session.user!.user_id
const canBuy = computed(() => session.can(Resources.tm2MembershipOffers,'POST','own'))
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
const renewal = computed(() => data.value?.summary.active || data.value?.purchases.some(p => p.state === 'confirmed'))
const periods = computed(() => {
  const grouped = new Map<number,Offer[]>()
  for (const item of data.value?.offers ?? []) {
    if (!grouped.has(item.cycle_id)) grouped.set(item.cycle_id,[])
    grouped.get(item.cycle_id)!.push(item)
  }
  return [...grouped.values()].map(offers => ({
    id:offers[0].cycle_id, start:offers[0].starts_on, end:shiftDay(offers[0].ends_on,-1),
    status:decision(offers[0].cycle_id)?.status, offers,
  })).sort((a,b) => a.start.localeCompare(b.start))
})
const incomplete = computed(() => data.value?.purchases.some(p => p.state==='checkout' || p.state==='manual'))
const { data: missingBirthDate } = useQuery({
  queryKey: ['membership',owner,'check-birth-date'],
  enabled: computed(() => session.profile && !!data.value && !data.value.summary.active && !periods.value.length && !incomplete.value),
  gcTime: 0, staleTime: 0, retry: false,
  queryFn: async ({signal}) => {
    const profile = await json<{id:number; user_birth_date:string|null}>('/myProfile',signal)
    return profile.id === owner && (!profile.user_birth_date || profile.user_birth_date.startsWith('0001-'))
  },
})
const refresh = () => cache.invalidateQueries({queryKey:['membership']})
function reload() {
  problem.value = notice.value = ''
  void refresh()
}
function apply(offer: Offer) {
  const dates = dateRange(offer.starts_on,shiftDay(offer.ends_on,-1))
  if (!canBuy.value || !confirm((renewal.value ? 'Request renewal for ' : 'Apply for membership for ') + dates + '? No charge now. Return here after approval to complete checkout.')) return
  void run(async () => {
    await request('/tm2/membership-applications',undefined,{cycle_id:offer.cycle_id})
    await refresh()
  },'Application sent. Check this page for the decision.')
}
const action = { free:'Confirm free term', manual:'Get bank reference', card:'Pay by card' }
const state = { confirmed:'Confirmed', manual:'Awaiting deposit', checkout:'Awaiting payment confirmation', revoked:'Revoked' }
async function checkout(row: Offer | Purchase) {
  if (!canBuy.value || !confirm(row.product_name + ' · ' + membershipLabel(row.variant_name) + ' for ' + money(row.amount_minor,row.currency) +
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
      <h2>{{ renewal ? 'Renew membership' : 'Apply for membership' }}</h2>
      <p v-if="!canBuy">You have read-only access. Ask the club for permission to apply or renew.</p>
      <p v-else-if="periods.length">Choose your dates and send one application per period. After approval, return here to pay or confirm a free term. Your cover starts on the confirmed dates.</p>
      <v-card v-if="!periods.length && !incomplete" class="pa-5 stack">
        <p v-if="data?.summary.active">No further renewal period is available yet. Ask the club when the next period opens.</p>
        <p v-else-if="missingBirthDate">Add your date of birth in My profile, then return here to apply. Your fee is based on your age when cover starts.</p>
        <p v-else>There is no membership fee available for your account. Check your date of birth, then ask the club to check the membership dates, age ranges and fees.</p>
        <div class="actions justify-start">
          <v-btn v-if="session.profile" variant="tonal" color="primary" to="/profile">{{ missingBirthDate ? 'Add date of birth' : 'Check my profile' }}</v-btn>
          <v-btn v-if="session.membershipTools.length" variant="text" to="/admin/memberships">Check membership setup</v-btn>
        </div>
      </v-card>
      <v-card v-for="period in periods" :key="period.id" class="pa-5 stack">
        <div>
          <div class="eyebrow">{{ period.start > today ? 'Next period' : 'Current period' }}</div>
          <h3>{{ dateRange(period.start,period.end) }}</h3>
        </div>
        <div v-for="o in period.offers" :key="o.variant_id" class="actions">
          <div class="record-body">
            <strong>{{ o.product_name }} · {{ membershipLabel(o.variant_name) }}</strong>
            <p v-if="o.full_price_minor !== o.amount_minor">Today's price covers the remaining days. The full fee is {{ money(o.full_price_minor,o.currency) }}.</p>
            <p v-if="checkoutKind(o.amount_minor) === 'manual'">Pay by bank transfer using the reference provided after approval.</p>
          </div>
          <strong class="text-h6">{{ money(o.amount_minor,o.currency) }}</strong>
          <v-btn v-if="canBuy && period.status === 'approved'" color="primary" :disabled="busy || isFetching" @click="checkout(o)">{{ action[checkoutKind(o.amount_minor)] }}</v-btn>
        </div>
        <v-alert v-if="period.status==='pending'" type="info" variant="tonal">
          <strong>Awaiting approval</strong><p>Check here for the club's decision before paying.</p>
        </v-alert>
        <p v-else-if="period.status==='approved'"><strong>Approved.</strong> Complete checkout above to confirm your membership.</p>
        <div v-else-if="canBuy">
          <v-btn color="primary" :disabled="busy || isFetching" @click="apply(period.offers[0])">
            {{ period.status==='declined' ? 'Apply again' : renewal ? 'Renew membership' : 'Apply for membership' }}
          </v-btn>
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
