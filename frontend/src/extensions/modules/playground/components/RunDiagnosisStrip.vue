<template>
  <div
    class="run-diagnosis flex flex-wrap items-center gap-1.5 text-[11px] leading-5"
    :class="tone === 'dark' ? 'text-white/80' : 'text-slate-600 dark:text-dark-200'"
    data-testid="run-diagnosis"
  >
    <span v-if="stageKey" class="inline-flex items-center gap-1 rounded-md px-1.5 py-0.5 font-medium ring-1 ring-inset" :class="chipClass">
      {{ t('playgroundRecords.columns.failure') }} · {{ t(stageLabelKey(stageKey)) }}
    </span>
    <span
      v-if="diagnosis.upstreamState"
      class="inline-flex items-center rounded-md px-1.5 py-0.5 font-medium ring-1 ring-inset"
      :class="upstreamStateBadgeClass(diagnosis.upstreamState)"
      :title="t(upstreamStateHintKey(diagnosis.upstreamState))"
    >{{ t(upstreamStateLabelKey(diagnosis.upstreamState)) }}</span>
    <span v-if="diagnosis.errorCategory" class="font-medium">{{ t(categoryLabelKey(diagnosis.errorCategory)) }}</span>
    <span v-if="diagnosis.gatewayStatus" class="font-mono">HTTP {{ diagnosis.gatewayStatus }}</span>
    <span v-if="diagnosis.upstreamStatus" class="font-mono">{{ t('playgroundRecords.upstreamShort', { code: diagnosis.upstreamStatus }) }}</span>
    <RouterLink
      v-if="showLink"
      :to="{ path: '/usage', query: { source: 'playground' } }"
      class="inline-flex items-center gap-0.5 font-medium underline-offset-2 hover:underline"
      :class="tone === 'dark' ? 'text-sky-200' : 'text-sky-600 dark:text-sky-300'"
    >
      {{ t('playgroundRecords.viewInUsage') }}
      <Icon name="arrowRight" size="xs" />
    </RouterLink>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import type { PlaygroundRunTraceSummary } from '@/api/playground'
import { upstreamStateBadgeClass, upstreamStateHintKey, upstreamStateLabelKey } from '@/utils/usageUpstreamState'
import { categoryLabelKey, stageLabelKey } from '../records/runRecordLabels'

const props = withDefaults(
  defineProps<{
    diagnosis: PlaygroundRunTraceSummary
    /** `dark` for overlays on media (board cards, video detail). */
    tone?: 'light' | 'dark'
    showLink?: boolean
  }>(),
  { tone: 'light', showLink: true },
)

const { t } = useI18n()

const stageKey = computed(() => props.diagnosis.failureStage || '')
const chipClass = computed(() =>
  props.tone === 'dark'
    ? 'bg-white/10 text-white ring-white/20'
    : 'bg-white text-slate-700 ring-slate-200 dark:bg-dark-900 dark:text-dark-100 dark:ring-dark-700',
)
</script>
