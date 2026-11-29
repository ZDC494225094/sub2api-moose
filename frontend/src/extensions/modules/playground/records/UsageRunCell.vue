<template>
  <div class="space-y-1" data-testid="usage-run-cell">
    <div class="flex flex-wrap items-center gap-2">
      <span class="inline-flex items-center rounded bg-indigo-50 px-2 py-0.5 text-xs font-medium text-indigo-700 dark:bg-indigo-500/10 dark:text-indigo-300">
        {{ t(modeLabelKey(run.mode)) }}
      </span>
      <span class="inline-flex items-center rounded px-2 py-0.5 text-xs font-medium ring-1 ring-inset" :class="statusBadgeClass(run.status)">
        {{ t(statusLabelKey(run.status)) }}
      </span>
      <span
        data-testid="usage-run-upstream-state"
        class="inline-flex items-center rounded px-2 py-0.5 text-xs font-medium ring-1 ring-inset"
        :class="upstreamStateBadgeClass(run.upstream_state)"
        :title="t(upstreamStateHintKey(run.upstream_state))"
      >{{ t(upstreamStateLabelKey(run.upstream_state)) }}</span>
      <slot name="badges" />
    </div>
    <div class="max-w-[360px] whitespace-pre-wrap break-words rounded px-2 py-1 text-xs" :class="boxClass">
      <div class="mb-0.5 text-[11px] font-medium">
        <span>{{ stageText }}</span>
        <span v-if="run.gateway_status" class="ml-1">· HTTP {{ run.gateway_status }}</span>
        <span v-if="run.upstream_status" class="ml-1">· {{ t('playgroundRecords.detail.upstreamStatus', { code: run.upstream_status }) }}</span>
      </div>
      {{ run.error_message || t(categoryLabelKey(run.error_category)) }}
    </div>
    <button
      v-if="detail"
      type="button"
      data-testid="usage-run-detail"
      class="text-xs font-medium text-primary-600 hover:underline dark:text-primary-400"
      @click="emit('detail')"
    >
      {{ t('usage.runRecord.viewDetail') }}
    </button>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import type { UsageRunInfo } from '@/types'
import { upstreamStateBadgeClass, upstreamStateHintKey, upstreamStateLabelKey } from '@/utils/usageUpstreamState'
import { categoryLabelKey, modeLabelKey, stageLabelKey, statusBadgeClass, statusLabelKey } from './runRecordLabels'

// One failed / canceled playground or canvas run inside usage records.
const props = withDefaults(defineProps<{ run: UsageRunInfo; detail?: boolean }>(), { detail: true })
const emit = defineEmits<{ (e: 'detail'): void }>()
const { t } = useI18n()

const stageText = computed(() => {
  const stage = t(stageLabelKey(props.run.failure_stage))
  return props.run.status === 'canceled'
    ? t('usage.runRecord.canceledAt', { stage })
    : t('usage.runRecord.failedAt', { stage })
})

const boxClass = computed(() =>
  props.run.status === 'canceled'
    ? 'bg-gray-50 text-gray-600 dark:bg-white/5 dark:text-gray-300'
    : 'bg-rose-50 text-rose-700 dark:bg-rose-950/30 dark:text-rose-300',
)
</script>
