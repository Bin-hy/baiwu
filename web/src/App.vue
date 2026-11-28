<script setup lang="ts">
import { computed } from 'vue'
import { AlertCircle, CheckCircle2, Info } from 'lucide-vue-next'
import { state } from './store'

const toastIcon = computed(() => {
  if (state.toast?.kind === 'success') return CheckCircle2
  if (state.toast?.kind === 'error') return AlertCircle
  return Info
})
</script>

<template>
  <RouterView />
  <Transition name="toast">
    <div v-if="state.toast" class="toast" :class="`toast-${state.toast.kind}`">
      <component :is="toastIcon" :size="16" />
      <span>{{ state.toast.message }}</span>
    </div>
  </Transition>
</template>
