<script setup lang="ts">
import { computed } from 'vue'
import { formatDate, formatDateTimeToMinute } from '@/utils/format'
import type { Quota } from './api'

const props = defineProps<{ value?: Quota; label: string; compact?: boolean }>()
const percent = computed(() => props.value?.percent)
const reset = computed(() => props.compact
  ? formatDate(props.value?.resetAt, { month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit', hour12: false })
  : formatDateTimeToMinute(props.value?.resetAt))
</script>

<template>
  <div class="min-w-0 text-xs tabular-nums">
    <div :class="compact ? 'flex items-center gap-2' : 'space-y-1.5'">
      <div class="flex items-baseline justify-between gap-1" :class="{ 'order-last min-w-10 justify-end': compact }">
        <span :class="compact ? 'sr-only' : 'text-gray-500 dark:text-gray-400'">{{ label }}</span>
        <span class="font-medium">{{ percent == null ? '—' : `${Number(percent.toFixed(1))}%` }}</span>
      </div>
      <div class="h-1.5 flex-1 overflow-hidden rounded-full bg-gray-100 dark:bg-dark-700">
        <div v-if="percent != null" class="h-full rounded-full" :class="percent >= 95 ? 'bg-rose-500' : percent >= 80 ? 'bg-amber-500' : 'bg-primary-500'"
          :style="{ width: `${Math.min(100, Math.max(0, percent))}%` }" />
      </div>
    </div>
    <div v-if="reset" class="mt-1 text-[11px] text-gray-500 dark:text-gray-400">{{ reset }} 重置</div>
  </div>
</template>
