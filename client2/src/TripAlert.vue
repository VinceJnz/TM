<script setup lang="ts">
import { useQuery } from '@tanstack/vue-query'
import { useSession } from './session'
import { collection } from './api'
interface Note {recipient:boolean; response:string|null}
const session = useSession()
const { data } = useQuery({
  queryKey:['inbox',session.user?.user_id],staleTime:0,
  queryFn:async ({signal})=>(await collection<Note>('/tm2/trip-updates',signal))
    .filter(n=>n.recipient && !n.response).length,
})
</script>
<template>
  <v-alert v-if="data" type="info" variant="tonal" class="mb-4" role="status">
    {{ data }} trip {{ data===1 ? 'change needs' : 'changes need' }} your attention.
    <router-link to="/trip-updates">Review updates</router-link>
  </v-alert>
</template>
