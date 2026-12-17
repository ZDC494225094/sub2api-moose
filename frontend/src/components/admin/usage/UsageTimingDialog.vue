<template>
  <BaseDialog
    :show="!!row"
    :title="t('admin.usage.timing.title')"
    width="wide"
    close-on-click-outside
    @close="emit('close')"
  >
    <div v-if="row && detail" class="space-y-4 text-sm text-gray-700 dark:text-dark-200">
      <div class="flex flex-wrap items-center justify-between gap-x-4 gap-y-1 text-xs">
        <span class="break-all font-medium text-gray-900 dark:text-white">{{ row.model }}</span>
        <span class="break-all font-mono text-gray-500 dark:text-dark-400">{{ row.request_id }}</span>
      </div>

      <dl class="flex flex-wrap justify-around gap-y-3 rounded-xl bg-gray-50 py-3 dark:bg-dark-800">
        <div v-for="metric in metrics" :key="metric.label" class="min-w-[33%] px-1 text-center sm:min-w-0 sm:px-3">
          <dt class="text-xs text-gray-500 dark:text-dark-400">{{ metric.label }}</dt>
          <dd class="mt-1 text-lg font-semibold tabular-nums text-gray-900 dark:text-white" :title="metric.title">
            {{ metric.value }}
          </dd>
        </div>
      </dl>

      <p v-if="detail.timing?.disconnected" class="text-sm font-medium text-amber-700 dark:text-amber-400">
        {{ t('admin.usage.timing.disconnected') }}
      </p>
      <p v-if="!detail.timing" class="text-sm text-gray-500 dark:text-dark-400">
        {{ t('admin.usage.timing.legacy') }}
      </p>
      <div v-if="detail.longest" class="space-y-1">
        <div class="flex flex-wrap items-baseline gap-x-2 gap-y-1 font-medium">
          <span class="text-gray-500 dark:text-dark-400">{{ t('admin.usage.timing.longest') }}</span>
          <strong class="text-base text-gray-900 dark:text-white">{{ stageLabel(detail.longest) }}</strong>
          <span class="tabular-nums text-amber-700 dark:text-amber-400">
            {{ formatDuration(detail.longest.ms) }} · {{ percent(detail.longest.percent) }}
          </span>
        </div>
        <p class="text-xs leading-5 text-gray-600 dark:text-dark-300">{{ stageHint(detail.longest) }}</p>
        <p v-if="detail.beforeBody && detail.beforeBody !== detail.longest" class="text-xs leading-5 text-gray-700 dark:text-dark-200">
          {{ t('admin.usage.timing.beforeBody', { stage: stageLabel(detail.beforeBody), time: formatDuration(detail.beforeBody.ms) }) }}
        </p>
      </div>

      <div v-if="detail.stages.length" class="overflow-hidden rounded-xl border border-gray-200 dark:border-dark-700">
        <div class="timing-row bg-gray-50 text-xs text-gray-500 dark:bg-dark-800 dark:text-dark-400">
          <span class="hidden sm:block">{{ t('admin.usage.timing.direction') }}</span>
          <span>{{ t('admin.usage.timing.stage') }}</span>
          <span class="hidden sm:block"></span>
          <span class="text-right">{{ t('usage.duration') }}</span>
          <span class="text-right">{{ t('admin.usage.timing.share') }}</span>
        </div>
        <div
          v-for="(stage, i) in detail.stages"
          :key="stage.key"
          class="timing-row border-t border-gray-100 dark:border-dark-700"
          :class="{ 'bg-amber-50/80 dark:bg-amber-900/15': stage === detail.longest }"
          :title="stageHint(stage)"
        >
          <span class="hidden text-xs text-gray-500 dark:text-dark-400 sm:block">
            <template v-if="stage.direction !== detail.stages[i - 1]?.direction">{{ directionLabel(stage) }}</template>
          </span>
          <div class="min-w-0">
            <span class="block text-[11px] text-gray-500 dark:text-dark-400 sm:hidden">{{ directionLabel(stage) }}</span>
            <span :class="{ 'font-semibold text-amber-800 dark:text-amber-300': stage === detail.longest }">{{ stageLabel(stage) }}</span>
          </div>
          <div class="hidden h-1.5 overflow-hidden rounded-full bg-gray-100 dark:bg-dark-700 sm:block" aria-hidden="true">
            <div
              class="h-full rounded-full"
              :class="stage === detail.longest ? 'bg-amber-500' : 'bg-primary-500'"
              :style="{ width: stage.percent + '%' }"
            ></div>
          </div>
          <span class="text-right font-medium tabular-nums" :title="stage.ms + ' ms'">{{ formatDuration(stage.ms) }}</span>
          <span class="text-right text-xs tabular-nums text-gray-500 dark:text-dark-400">{{ percent(stage.percent) }}</span>
        </div>
      </div>

      <div v-if="detail.timing" class="space-y-1.5 text-xs leading-5 text-gray-500 dark:text-dark-400">
        <p v-if="detail.timing.max_read_gap_ms">
          {{ t('admin.usage.timing.readGap', { gap: formatDuration(detail.timing.max_read_gap_ms) }) }}
        </p>
        <p v-if="detail.timing.until_terminal">{{ t('admin.usage.timing.terminalScope') }}</p>
        <p v-else>{{ t('admin.usage.timing.scope') }}</p>
        <details v-if="!detail.timing.disconnected && !detail.timing.until_terminal && detail.timing.first_write_ms != null" class="pt-1">
          <summary class="w-fit cursor-pointer font-medium text-primary-600 dark:text-primary-400">{{ t('admin.usage.timing.compare') }}</summary>
          <div class="mt-2 flex flex-wrap items-center gap-x-3 gap-y-2">
            <label class="flex items-center gap-2">
              {{ t('admin.usage.timing.clientTotal') }}
              <input v-model.number="clientSeconds" type="number" min="0" step="0.001" class="input w-28 py-1.5 text-sm" />
            </label>
            <span v-if="clientDifference != null" aria-live="polite" class="font-medium text-gray-800 dark:text-dark-100">
              {{ clientDifference >= 0 ? t('admin.usage.timing.outside', { elapsed: formatDuration(clientDifference) }) : t('admin.usage.timing.checkTotal') }}
            </span>
          </div>
          <p class="mt-1">{{ t('admin.usage.timing.differenceHint') }}</p>
        </details>
      </div>
    </div>
  </BaseDialog>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import BaseDialog from '@/components/common/BaseDialog.vue'
import type { AdminUsageLog } from '@/types'
import { analyzeTiming, formatDuration, validTime, type TimingStage } from './usageTiming'

const props = defineProps<{ row: AdminUsageLog | null }>()
const emit = defineEmits<{ close: [] }>()
const { t } = useI18n()
const detail = computed(() => props.row && analyzeTiming(props.row))
const stageLabel = (stage: TimingStage) => t('admin.usage.timing.stages.' + stage.key)
const stageHint = (stage: TimingStage) => t('admin.usage.timing.hints.' + stage.key)
const directionLabel = (stage: TimingStage) => t('admin.usage.timing.directions.' + stage.direction)
const percent = (value: number) => value > 0 && value < 0.1 ? '<0.1%' : value.toFixed(1) + '%'

const metrics = computed(() => {
  const values: { label: string; value: string; title?: string }[] = []
  const duration = (label: string, ms: number | null | undefined) => {
    if (validTime(ms)) values.push({ label, value: formatDuration(ms), title: ms + ' ms' })
  }
  const timing = detail.value?.timing
  if (timing) {
    duration(t('admin.usage.timing.total'), timing.total_ms)
    duration(t('admin.usage.timing.firstBody'), detail.value?.firstBodyMs)
    duration(t('admin.usage.timing.firstWrite'), timing.first_write_ms)
  }
  duration(t(timing?.until_terminal ? 'usage.latencyFirstToken' : 'admin.usage.timing.firstToken'), props.row?.first_token_ms)
  if (!timing?.until_terminal) duration(t('admin.usage.timing.forwardTotal'), props.row?.duration_ms)
  if (timing?.attempts) {
    values.push({ label: t('admin.usage.timing.calls'), value: String(timing.attempts) })
  }
  return values
})

const clientSeconds = ref<number | ''>('')
watch(() => props.row, () => { clientSeconds.value = '' })
const clientDifference = computed(() => {
  const timing = detail.value?.timing
  if (!timing || typeof clientSeconds.value !== 'number' || !Number.isFinite(clientSeconds.value)) return null
  return Math.round(clientSeconds.value * 1000) - timing.total_ms
})
</script>

<style scoped>
.timing-row {
  @apply grid items-center gap-x-2 px-3 py-2 text-xs sm:gap-x-3 sm:px-4 sm:text-sm;
  grid-template-columns: minmax(0, 1fr) 5rem 3.5rem;
}

@media (min-width: 640px) {
  .timing-row {
    grid-template-columns: 1fr 1.3fr 1.4fr 5rem 3.5rem;
  }
}
</style>
