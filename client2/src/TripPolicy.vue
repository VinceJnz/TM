<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { ApiError, request } from './api'
import { basisPoints, eventPath, penaltyError, type BookingPolicy } from './tripAdmin'
import { useTripAdmin } from './useTripAdmin'
import { useSession } from './session'
import LoadState from './LoadState.vue'

const session = useSession()
const dirty = ref(false)
const { choices, signal, saving } = useTripAdmin(dirty)
const { data, error, isPending, isFetching, refetch } = choices
const original = ref<BookingPolicy>()
const onPublish = ref(true)
const open = ref('')
const close = ref('')
const cutoff = ref('')
const penalty = ref('')
const problem = ref('')
const notice = ref('')
const conflict = ref(false)
function load(p: BookingPolicy) {
  original.value = {...p}
  onPublish.value = p.open_days === null
  open.value = p.open_days === null ? '' : String(p.open_days)
  close.value = String(p.close_days)
  cutoff.value = String(p.cutoff_days)
  penalty.value = String(p.cancellation_penalty_bps / 100)
  dirty.value = conflict.value = false
  problem.value = ''
}
watch([data,isFetching], ([result,loading]) => {
  if (result && !loading && !original.value) load(result.booking_policy)
},{immediate:true})
const locked = computed(() => saving.value || isFetching.value || !session.canManageTrips)
const days = (value:string) => /^\d+$/.test(value) && Number(value) <= 3660
const validDates = computed(() => days(close.value) && days(cutoff.value) &&
  (onPublish.value || (days(open.value) && Number(open.value)>Number(close.value))))
const valid = computed(() => validDates.value && !penaltyError(penalty.value))
async function reload() {
  if (dirty.value && !confirm('Discard the edited defaults and reload the club policy?')) return
  const result = await refetch()
  if (result.isSuccess) load(result.data.booking_policy)
}
async function save() {
  if (!original.value || !valid.value || locked.value || conflict.value || !dirty.value ||
      !confirm('Use these dates and a ' + penalty.value.trim() + '% late penalty for new trips and series? Saved trips keep their existing terms.')) return
  saving.value = true
  notice.value = problem.value = ''
  try {
    await request(eventPath+'/booking-policy',signal,{
      version:original.value.version,open_days:onPublish.value ? null : Number(open.value),
      close_days:Number(close.value),cutoff_days:Number(cutoff.value),
      cancellation_penalty_bps:basisPoints(penalty.value),
    })
    dirty.value = false
    notice.value = 'Booking policy saved. Existing trips keep their dates and penalties.'
    const result = await refetch()
    if (result.isSuccess) load(result.data.booking_policy)
    else conflict.value = true
  } catch (err) {
    conflict.value = err instanceof ApiError && err.code === 'stale_record'
    problem.value = conflict.value ? 'Another administrator changed this policy. Your edits are still here.' : 'Could not save the policy. Check the settings and retry.'
  } finally { saving.value = false }
}
</script>
<template>
  <div class="stack">
    <div><v-btn prepend-icon="arrow_back" variant="text" to="/admin/events">Manage trips</v-btn></div>
    <h1>Booking policy</h1>
    <p>Set defaults for new trips and series across the club. Saved trips keep their dates and penalties. Administrators can adjust these settings for individual trips.</p>
    <p v-if="notice" role="status">{{ notice }}</p>
    <LoadState :pending="isPending" :error="error" @retry="reload">
      <v-card v-if="original" class="pa-5 stack">
        <form class="stack" @submit.prevent="save">
          <fieldset class="stack" :disabled="locked" @input="dirty = true; notice = ''">
            <h2>Days before departure</h2>
            <p>Use whole calendar days in the trip's time zone. Five days before a Saturday 9 am start is Monday at 9 am. Enter 0 for the departure time.</p>
            <v-checkbox v-model="onPublish" hide-details label="Open bookings on publication" @update:model-value="dirty = true; notice = ''" />
            <div class="schedule-grid">
              <v-text-field v-if="!onPublish" v-model="open" label="Open bookings (days)" type="number" min="1" max="3660" required />
              <v-text-field v-model="close" label="Close bookings (days)" type="number" min="0" max="3660" required />
              <v-text-field v-model="cutoff" label="Cancellation cutoff (days)" type="number" min="0" max="3660" required />
            </div>
            <h2>Late cancellation penalty</h2>
            <p>Set the percentage of the fee charged for cancellations after the cutoff and before departure. Enter 0 to waive this penalty.</p>
            <v-text-field v-model="penalty" label="Default late penalty (%)" inputmode="decimal" required
              :error-messages="penaltyError(penalty)" hint="0 to 100, with up to two decimal places" persistent-hint />
            <p>From departure, the full fee applies unless the committee approves an exception.</p>
          </fieldset>
          <p v-if="!validDates">Enter whole days up to 3660. Bookings must open before they close.</p>
          <v-alert v-if="problem" type="error" variant="tonal">{{ problem }}</v-alert>
          <div class="actions justify-start">
            <v-btn v-if="session.canManageTrips" color="primary" type="submit" :disabled="locked || !dirty || conflict || !valid">Save booking policy</v-btn>
            <v-btn variant="text" :disabled="saving || isFetching" @click="reload">Reload policy</v-btn>
          </div>
        </form>
      </v-card>
    </LoadState>
  </div>
</template>
