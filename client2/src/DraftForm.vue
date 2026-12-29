<script setup lang="ts">
import { onBeforeUnmount, ref } from 'vue'
import { onBeforeRouteLeave } from 'vue-router'
import { useQueryClient } from '@tanstack/vue-query'
import { ApiError, json } from './api'
import { money } from './domain'
import { useSession } from './session'

interface Quote { booking_id: number; amount_minor: number; currency: string }
const props = defineProps<{ path: string; build: () => unknown }>()
const session = useSession()
const cache = useQueryClient()
const quote = ref<Quote>()
const saving = ref(false)
const error = ref('')
const uncertain = ref(false)
const controller = new AbortController()
function editing() {
  return !quote.value && !uncertain.value
}
function guardClose(event: BeforeUnloadEvent) {
  if (editing()) event.preventDefault()
}
function mayLeave() {
  return !editing() || (!saving.value && window.confirm('Discard the unsaved booking?'))
}
defineExpose({ mayLeave })
onBeforeRouteLeave(() => mayLeave())
window.addEventListener('beforeunload', guardClose)
onBeforeUnmount(() => {
  controller.abort()
  window.removeEventListener('beforeunload', guardClose)
})
async function save() {
  if (!session.canBook || saving.value || quote.value || uncertain.value) return
  error.value = ''
  let draft: unknown
  try {
    draft = props.build()
  } catch (e) {
    error.value = e instanceof Error ? e.message : 'Check the form.'
    return
  }
  saving.value = true
  try {
    quote.value = await json<Quote>(props.path, controller.signal, draft)
  } catch (e) {
    if (e instanceof ApiError && e.status === 409) error.value = 'Availability or pricing changed. Refresh the offers and check your selection.'
    else if (e instanceof ApiError && e.status === 422) error.value = 'Check dates, people, prices and required selections.'
    else if (e instanceof ApiError && e.status === 403) error.value = 'You do not have permission to create a booking.'
    else {
      uncertain.value = true
      error.value = 'The result is unknown. Check My bookings before starting another draft.'
    }
  } finally {
    saving.value = false
    if (!controller.signal.aborted) await cache.invalidateQueries({ queryKey: ['bookings'] })
  }
}
</script>

<template>
  <v-card class="pa-5">
    <div v-if="quote" role="status">
      <h2>Booking #{{ quote.booking_id }} saved as a draft</h2>
      <p class="my-4">Quoted total {{ money(quote.amount_minor, quote.currency) }}. No payment has been taken or place confirmed.</p>
      <v-btn to="/bookings" color="primary">My bookings</v-btn>
    </div>
    <form v-else @submit.prevent="save">
      <fieldset :disabled="saving || uncertain">
        <slot />
      </fieldset>
      <v-alert v-if="error" type="error" variant="tonal" class="my-4">{{ error }}</v-alert>
      <v-btn v-if="uncertain" to="/bookings">My bookings</v-btn>
      <div v-else class="actions mt-5">
        <v-btn :loading="saving" color="primary" type="submit">Save draft</v-btn>
        <p>Saving a draft does not reserve stock or take payment.</p>
      </div>
    </form>
  </v-card>
</template>
