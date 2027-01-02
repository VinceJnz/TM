<script setup lang="ts">
import { Resources } from './resources.ts'
import { computed, ref, watch } from 'vue'
import { useQuery } from '@tanstack/vue-query'
import { json, request } from './api'
import { useEditor } from './admin'
import { useSession } from './session'
import LoadState from './LoadState.vue'

const session = useSession()
const path = '/tm2/membership-policy'
const writable = computed(() => session.can(Resources.tm2MembershipPolicy,'PUT'))
const { run, busy, dirty, discard, error: problem, notice } = useEditor()
const { data, isPending, error, refetch, isFetching } = useQuery({
  queryKey: ['membershipPolicy',session.user?.user_id], staleTime: 0,
  queryFn: ({signal}) => json<{same_checkout:boolean;version:number}>(path,signal),
})
const same = ref(false)
const version = ref(0)
function reset() {
  if (dirty.value || !data.value) return
  same.value = data.value.same_checkout
  version.value = data.value.version
}
watch(data,reset,{immediate:true})
async function reload() {
  if (!discard()) return
  dirty.value = false
  problem.value = notice.value = ''
  await refetch()
  reset()
}
function save() {
  if (!dirty.value || !writable.value || !confirm('Save this pricing rule for future combined checkouts?')) return
  void run(async () => {
    await request(path,undefined,{same_checkout:same.value,version:version.value},'PUT')
    dirty.value = false
    await refetch()
    reset()
  },'Pricing policy saved.')
}
</script>
<template>
  <section class="stack">
    <h2>Trip pricing</h2>
    <LoadState :pending="isPending" :error="error" @retry="refetch()">
      <v-card class="pa-5 stack">
        <h3>Membership and trip in one payment</h3>
        <p>Combined checkout is planned. This setting is saved for that release. Today, trips and memberships are paid separately.</p>
        <v-checkbox v-model="same" color="primary" hide-details :disabled="!writable || busy || isFetching"
          label="Allow an approved membership purchased with a trip to qualify for member prices"
          @update:model-value="dirty = same !== data?.same_checkout" />
        <p>Cover must include the trip start date. Pending or declined applications never qualify.</p>
        <v-alert v-if="problem" type="error" variant="tonal">{{ problem }}</v-alert>
        <p v-if="notice" role="status">{{ notice }}</p>
        <div class="actions">
          <v-btn v-if="writable" color="primary" :loading="busy" :disabled="!dirty || isFetching" @click="save">Save policy</v-btn>
          <v-btn variant="text" :disabled="busy || isFetching" @click="reload">Reload policy</v-btn>
        </div>
      </v-card>
    </LoadState>
  </section>
</template>
