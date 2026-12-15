<script setup lang="ts">
import { computed } from 'vue'
import { formatDateTimeToMinute } from '@/utils/format'
import type { Quota } from './api'

const props = defineProps<{ value?: Quota; label: string }>()
const percent = computed(() => props.value?.percent)
const reset = computed(() => formatDateTimeToMinute(props.value?.resetAt))
</script>

<template>
  <div class="min-w-0 text-xs tabular-nums">
    <div class="flex items-baseline justify-between gap-1">
      <span class="text-gray-500 dark:text-gray-400">{{ label }}</span>
      <span class="font-medium">{{ percent == null ? '—' : `${Number(percent.toFixed(1))}%` }}</span>
    </div>
    <div class="my-1.5 h-1.5 overflow-hidden rounded-full bg-gray-100 dark:bg-dark-700">
      <div v-if="percent != null" class="h-full rounded-full" :class="percent >= 95 ? 'bg-rose-500' : percent >= 80 ? 'bg-amber-500' : 'bg-primary-500'"
        :style="{ width: `${Math.min(100, Math.max(0, percent))}%` }" />
    </div>
    <div v-if="reset" class="text-[11px] text-gray-500 dark:text-gray-400">{{ reset }} 重置</div>
  </div>
</template>
