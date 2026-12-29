<script setup lang="ts">
import { ApiError } from './api'
defineProps<{ pending: boolean; error: Error | null }>()
defineEmits<{ retry: [] }>()
</script>

<template>
  <div v-if="pending" class="pa-6 text-center" role="status">
    <v-progress-circular color="primary" indeterminate /> Loading…
  </div>
  <v-alert v-else-if="error" type="error" variant="tonal">
    {{ error instanceof ApiError && error.status === 403 ? 'Access denied.' : 'Could not load these details.' }}
    <v-btn class="ma-1" @click="$emit('retry')">Retry</v-btn>
  </v-alert>
  <slot v-else />
</template>
