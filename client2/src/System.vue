<script setup lang="ts">
import { useSession } from './session'
const session = useSession()
</script>
<template>
  <section class="stack">
    <header><div class="eyebrow">Administration</div><h1>System administration</h1>
      <p>Choose a task. Your account permissions determine the tools available here.</p>
    </header>
    <div class="schedule-grid">
      <v-card v-for="item in session.sections" :key="item.path" :to="'/system/' + item.path" class="pa-6">
        <div class="actions mb-3"><v-icon color="primary" size="32">{{ item.icon }}</v-icon>
          <h2>{{ item.title }}</h2><v-spacer /><v-icon>arrow_forward</v-icon></div>
        <p>{{ item.text }}</p>
      </v-card>
    </div>
  </section>
</template>
