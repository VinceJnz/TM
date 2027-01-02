<script setup lang="ts">
import { computed } from 'vue'
import { useRoute } from 'vue-router'
import { useSession } from './session'
import MembershipOverview from './MembershipOverview.vue'
import MembershipApprovals from './MembershipApprovals.vue'
import MembershipPolicy from './MembershipPolicy.vue'
import MembershipCycles from './MembershipCycles.vue'
import MembershipDeposits from './MembershipDeposits.vue'
import MembershipFees from './MembershipFees.vue'

const session = useSession()
const route = useRoute()
const section = computed(() => route.meta.area)
</script>
<template>
  <div class="stack">
    <h1>Memberships</h1>
    <nav class="actions justify-start" aria-label="Membership administration">
      <v-btn to="/admin/memberships" :variant="section ? 'tonal' : 'flat'" color="primary"
        :aria-current="section ? undefined : 'page'">Overview</v-btn>
      <v-btn v-for="tool in session.membershipTools" :key="tool.path" :to="'/admin/memberships/' + tool.path"
        :variant="tool.path === section ? 'flat' : 'tonal'" color="primary"
        :aria-current="tool.path === section ? 'page' : undefined">{{ tool.title }}</v-btn>
    </nav>
    <MembershipOverview v-if="!section" />
    <MembershipApprovals v-if="section === 'approvals'" />
    <MembershipPolicy v-if="section === 'policy'" />
    <MembershipCycles v-if="section === 'cycles'" />
    <MembershipFees v-if="section === 'fees'" />
    <MembershipDeposits v-if="section === 'deposits'" />
  </div>
</template>
