<script setup lang="ts">
defineProps<{ admin?: boolean }>()
const hidden = defineModel<boolean>({ required: true })
</script>
<template>
  <v-checkbox v-model="hidden" :label="admin ? 'Hide this account from public listings' : 'Hide my account from public listings'" hide-details />
</template>
