<script setup lang="ts">
import { Resources } from './resources.ts'
import { computed } from 'vue'
import { useQuery } from '@tanstack/vue-query'
import { collection } from './api'
import { dateAt, dateLabel, dateRange } from './domain'
import { feeAvailability, membershipFees, shiftDay, type Cycle, type FeeProduct } from './membership'
import { useSession } from './session'
import LoadState from './LoadState.vue'

const session = useSession()
const today = dateAt(new Date().toISOString(),'Pacific/Auckland')
const { data, error, isPending, refetch } = useQuery({
  queryKey: ['membership',session.user?.user_id,'setup',session.can(Resources.tm2MembershipCycles),session.catalogueAccess],
  staleTime: 0,
  queryFn: async ({signal}) => {
    const [cycles,products] = await Promise.all([
      session.can(Resources.tm2MembershipCycles) ? collection<Cycle>('/tm2/membership-cycles',signal) : null,
      session.catalogueAccess ? collection<FeeProduct>('/tm2/catalogue/admin',signal) : null,
    ])
    const current = cycles?.find(c => c.starts_on <= today && today < c.ends_on)
    return { current, next: cycles?.find(c => c.starts_on === current?.ends_on),
      rates: products && feeAvailability(membershipFees(products)) }
  },
})
const cycle = computed(() => data.value?.current)
</script>
<template>
  <section class="stack">
    <v-card class="pa-5 stack">
      <h2>How someone becomes a member</h2>
      <ol class="pl-5 stack">
        <li><strong>The applicant requests membership.</strong> They sign in, check their date of birth in My profile and open My membership to apply or renew.</li>
        <li><strong>A different person reviews the application.</strong> Find the applicant in Approvals and check the membership dates.</li>
        <li><strong>The applicant completes checkout.</strong> They return to My membership to pay or confirm a free term. This activates cover for the agreed dates.</li>
      </ol>
      <p>Changing the membership status or security groups in Users cannot create a membership term.</p>
      <div class="actions justify-start">
        <v-btn v-if="session.can(Resources.tm2MembershipApprovals)" color="primary" to="/admin/memberships/approvals">Review applications</v-btn>
        <v-btn v-if="session.membership" variant="tonal" color="primary" to="/membership">My membership</v-btn>
      </div>
    </v-card>
    <template v-if="session.can(Resources.tm2MembershipCycles) || session.catalogueAccess">
      <h2>Joining and renewal setup</h2>
      <LoadState :pending="isPending" :error="error" @retry="refetch()">
        <v-card v-if="session.catalogueAccess && data" class="record">
          <v-icon :color="data.rates ? 'primary' : 'warning'">{{ data.rates ? 'check_circle' : 'warning' }}</v-icon>
          <div class="record-body">
            <h3>{{ data.rates ? 'Membership fees published' : 'Membership fees needed' }}</h3>
            <p>The same age-based fees apply to joining and renewing.</p>
            <p>Check that rates cover the right age groups and that applicants can see them.</p>
          </div>
          <v-btn color="primary" variant="tonal" to="/admin/memberships/fees">Review fees</v-btn>
        </v-card>
        <v-card v-if="session.can(Resources.tm2MembershipCycles)" class="record">
          <v-icon color="primary">date_range</v-icon>
          <div class="record-body">
            <h3>{{ cycle ? 'Current membership cycle' : 'No current membership cycle' }}</h3>
            <template v-if="cycle">
              <p>{{ dateRange(cycle.starts_on,shiftDay(cycle.ends_on,-1)) }}</p>
              <p v-if="data?.next">The next cycle starts {{ dateLabel(cycle.ends_on) }}.</p>
              <p v-else>To offer advance renewals, add the next cycle starting {{ dateLabel(cycle.ends_on) }}.</p>
            </template>
            <p v-else>Add a period covering today before people can join.</p>
          </div>
          <v-btn variant="tonal" color="primary" to="/admin/memberships/cycles">Review cycles</v-btn>
        </v-card>
      </LoadState>
    </template>
  </section>
</template>
