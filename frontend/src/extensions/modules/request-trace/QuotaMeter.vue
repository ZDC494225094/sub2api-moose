<script setup lang="ts">
import { computed } from 'vue'
import { formatDateTimeToMinute } from '@/utils/format'
import type { Quota } from './api'
import { useQuotaClock } from './display'

const props = defineProps<{ value: Quota; label: string }>()
const now = useQuotaClock()
const percent = computed(() => props.value.percent)
const resetTime = computed(() => formatDateTimeToMinute(props.value.resetAt))
const countdown = computed(() => {
  if (!props.value.resetAt || !resetTime.value) return '—'
  const remaining = Date.parse(props.value.resetAt) - now.value
  if (remaining <= 0) return '待刷新'
  const minutes = Math.floor(remaining / 60_000)
  const hours = Math.floor(minutes / 60)
  if (hours >= 24) return `${Math.floor(hours / 24)}天 ${hours % 24}小时后重置`
  if (hours > 0) return `${hours}小时 ${minutes % 60}分后重置`
  return minutes > 0 ? `${minutes}分钟后重置` : '即将重置'
})
</script>

<template>
  <div class="quota-row">
    <span>{{ label }}</span>
    <span class="text-right">{{ percent == null ? '—' : `${Number(percent.toFixed(1))}%` }}</span>
    <div class="quota-track" aria-hidden="true">
      <div
        v-if="percent != null" class="h-full rounded-full"
        :class="percent >= 95 ? 'bg-rose-500' : percent >= 80 ? 'bg-amber-500' : 'bg-primary-500'"
        :style="{ width: `${Math.min(100, Math.max(0, percent))}%` }"
      />
    </div>
    <span class="text-gray-500 dark:text-gray-400" :title="resetTime">{{ countdown }}</span>
  </div>
</template>

<style scoped>
.quota-row {
  @apply grid items-center gap-x-3 whitespace-nowrap text-sm tabular-nums text-gray-700 dark:text-gray-200;
  grid-template-columns: minmax(4.5rem, 1fr) 3.5rem minmax(0, 1.3fr) 8.25rem;
}
.quota-track { @apply h-2 overflow-hidden rounded-full bg-gray-100 dark:bg-dark-700; }
@container (max-width: 390px) {
  .quota-row {
    @apply gap-x-2 text-xs;
    grid-template-columns: 4rem 2.75rem minmax(0, 1fr) 7rem;
  }
}
@container (max-width: 295px) {
  .quota-row { grid-template-columns: 1fr auto auto; row-gap: 0.25rem; }
  .quota-track { grid-column: 1 / -1; grid-row: 2; }
}
</style>
