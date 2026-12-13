<template>
  <div class="min-w-0 text-left" data-testid="admin-error-summary" :title="tooltip">
    <div class="line-clamp-2 whitespace-normal break-words font-medium">{{ summary.title }}</div>
    <div v-if="summary.meta" class="mt-0.5 whitespace-normal text-xs opacity-80">{{ summary.meta }}</div>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import type { AdminUsageLog } from '@/types'
import type { OpsErrorLog } from '@/api/admin/ops'
import { describeError } from '../utils/errorDiagnostic'

const props = defineProps<{ row: AdminUsageLog | OpsErrorLog }>()
const { t } = useI18n()
const summary = computed(() => describeError(props.row, t))
const tooltip = computed(() => {
  const message = 'message' in props.row ? props.row.message : props.row.error_message
  return [...new Set([summary.value.message, message].filter(Boolean))].join('\n')
})
</script>
