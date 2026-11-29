<template>
  <BaseDialog :show="show" :title="t('playgroundRecords.detail.title')" width="extra-wide" @close="emit('update:show', false)">
    <div v-if="loading" class="flex min-h-[200px] items-center justify-center text-sm text-gray-400">
      <span class="animate-pulse">{{ t('common.loading') }}</span>
    </div>
    <div v-else-if="loadError" class="rounded-xl border border-rose-200 bg-rose-50 px-4 py-3 text-sm text-rose-700 dark:border-rose-800/50 dark:bg-rose-900/20 dark:text-rose-200">
      {{ loadError }}
    </div>
    <div v-else-if="trace" class="space-y-6" data-testid="playground-record-detail">
      <!-- Headline: what happened, in one line -->
      <section class="rounded-2xl border p-4" :class="headlineClass">
        <div class="flex flex-wrap items-center gap-2">
          <span class="inline-flex items-center rounded-md px-2 py-0.5 text-xs font-semibold ring-1 ring-inset" :class="statusBadgeClass(trace.status)">
            {{ t(statusLabelKey(trace.status)) }}
          </span>
          <span
            class="inline-flex items-center rounded-md px-2 py-0.5 text-xs font-semibold ring-1 ring-inset"
            :class="upstreamStateBadgeClass(trace.upstream_state)"
            :title="t(upstreamStateHintKey(trace.upstream_state))"
          >{{ t(upstreamStateLabelKey(trace.upstream_state)) }}</span>
          <span v-if="trace.error_category" class="text-xs font-medium text-gray-600 dark:text-gray-300">
            {{ t(categoryLabelKey(trace.error_category)) }}
          </span>
          <span class="ml-auto text-xs text-gray-500 dark:text-gray-400">{{ formatDateTime(trace.created_at) }}</span>
        </div>
        <p class="mt-2 text-sm text-gray-700 dark:text-gray-200">{{ headline }}</p>
        <p v-if="trace.error_message" class="mt-2 whitespace-pre-wrap break-words rounded-lg bg-white/70 px-3 py-2 font-mono text-xs text-rose-700 dark:bg-black/20 dark:text-rose-200">
          {{ trace.error_message }}
        </p>
      </section>

      <!-- Stage pipeline -->
      <section>
        <h4 class="text-xs font-semibold uppercase tracking-wide text-gray-500 dark:text-gray-400">{{ t('playgroundRecords.detail.pipeline') }}</h4>
        <ol class="mt-3 flex flex-wrap items-center gap-2" aria-label="pipeline">
          <li v-for="(step, index) in pipeline" :key="step.stage" class="flex items-center gap-2">
            <span class="inline-flex items-center gap-1.5 rounded-full px-3 py-1 text-xs font-medium ring-1 ring-inset" :class="pipelineStepClass(step.state)">
              <Icon v-if="step.state === 'done'" name="check" size="xs" />
              <Icon v-else-if="step.state === 'failed'" name="x" size="xs" />
              <Icon v-else-if="step.state === 'current'" name="clock" size="xs" />
              {{ t(stageLabelKey(step.stage)) }}
            </span>
            <Icon v-if="index < pipeline.length - 1" name="chevronRight" size="xs" class="text-gray-300 dark:text-gray-600" />
          </li>
        </ol>
      </section>

      <!-- Facts -->
      <section class="grid grid-cols-2 gap-x-6 gap-y-3 text-sm sm:grid-cols-3 lg:grid-cols-4">
        <div v-for="fact in facts" :key="fact.label" class="min-w-0">
          <p class="text-xs text-gray-500 dark:text-gray-400">{{ fact.label }}</p>
          <p class="mt-0.5 truncate font-medium text-gray-900 dark:text-white" :title="fact.value">{{ fact.value }}</p>
        </div>
      </section>

      <!-- Billing joined from usage logs -->
      <section class="rounded-2xl bg-gray-50 p-4 dark:bg-dark-900/60">
        <h4 class="text-xs font-semibold uppercase tracking-wide text-gray-500 dark:text-gray-400">{{ t('playgroundRecords.detail.billing') }}</h4>
        <p v-if="!trace.usage" class="mt-2 text-sm text-gray-500 dark:text-gray-400">{{ billingEmptyText }}</p>
        <div v-else class="mt-2 flex flex-wrap gap-x-8 gap-y-2 text-sm">
          <span>{{ t('playgroundRecords.detail.usageRecords', { count: trace.usage.records }) }}</span>
          <span>{{ t('playgroundRecords.detail.tokens', { input: trace.usage.input_tokens, output: trace.usage.output_tokens }) }}</span>
          <span class="font-semibold text-gray-900 dark:text-white">{{ formatCost(trace.usage.actual_cost) }}</span>
          <span v-if="trace.usage.usage_log_ids?.length" class="text-xs text-gray-500 dark:text-gray-400">
            {{ t('playgroundRecords.detail.usageLogIds', { ids: trace.usage.usage_log_ids.join(', ') }) }}
          </span>
        </div>
      </section>

      <!-- Gateway call timeline -->
      <section>
        <div class="flex items-center justify-between">
          <h4 class="text-xs font-semibold uppercase tracking-wide text-gray-500 dark:text-gray-400">
            {{ t('playgroundRecords.detail.attempts', { count: trace.request_count }) }}
          </h4>
        </div>
        <p v-if="!trace.attempts?.length" class="mt-2 text-sm text-gray-500 dark:text-gray-400">{{ t('playgroundRecords.detail.noAttempts') }}</p>
        <ol v-else class="mt-3 space-y-2">
          <li
            v-for="attempt in trace.attempts"
            :key="attempt.seq"
            class="rounded-xl border px-4 py-3"
            :class="attemptHasError(attempt) ? 'border-rose-200 bg-rose-50/40 dark:border-rose-800/40 dark:bg-rose-900/10' : 'border-gray-200 dark:border-dark-700'"
          >
            <div class="flex flex-wrap items-center gap-x-3 gap-y-1 text-sm">
              <span class="font-mono text-xs text-gray-400">#{{ attempt.seq }}</span>
              <span class="font-medium text-gray-900 dark:text-white">{{ t(attemptKindLabelKey(attempt.kind)) }}</span>
              <span v-if="(attempt.count || 0) > 1" class="text-xs text-gray-500">{{ t('playgroundRecords.detail.polled', { count: attempt.count }) }}</span>
              <span class="rounded bg-gray-100 px-1.5 py-0.5 text-[11px] text-gray-600 dark:bg-dark-800 dark:text-gray-300">
                {{ attempt.target === 'gateway' ? t('playgroundRecords.detail.targetGateway') : t('playgroundRecords.detail.targetRemote') }}
              </span>
              <span class="min-w-0 break-all font-mono text-xs text-gray-600 dark:text-gray-300">{{ attempt.method }} {{ attempt.endpoint }}</span>
              <span class="ml-auto flex items-center gap-3 text-xs">
                <span :class="httpStatusClass(attempt.status)" class="font-mono font-semibold">{{ attempt.status || t('playgroundRecords.detail.noResponse') }}</span>
                <span class="text-gray-500 dark:text-gray-400">{{ formatDurationMs(attempt.duration_ms) }}</span>
              </span>
            </div>
            <div v-if="attempt.target === 'gateway'" class="mt-2 flex flex-wrap items-center gap-2 text-xs">
              <span
                class="inline-flex items-center rounded px-1.5 py-0.5 font-medium ring-1 ring-inset"
                :class="upstreamStateBadgeClass(attempt.upstream_state)"
                :title="t(upstreamStateHintKey(attempt.upstream_state))"
              >{{ t(upstreamStateLabelKey(attempt.upstream_state)) }}</span>
              <span v-if="attempt.upstream_status" class="text-gray-600 dark:text-gray-300">
                {{ t('playgroundRecords.detail.upstreamStatus', { code: attempt.upstream_status }) }}
              </span>
              <span v-if="attempt.error_type" class="font-mono text-gray-500">{{ attempt.error_type }}</span>
              <button
                v-if="attempt.client_request_id || attempt.request_id"
                type="button"
                class="ml-auto inline-flex items-center gap-1 rounded px-1.5 py-0.5 font-mono text-[11px] text-gray-500 hover:bg-gray-100 dark:hover:bg-dark-800"
                :title="t('playgroundRecords.detail.copyRequestId')"
                @click="copyRequestIds(attempt)"
              >
                <Icon name="copy" size="xs" />
                {{ attempt.client_request_id || attempt.request_id }}
              </button>
            </div>
            <p v-if="attempt.error" class="mt-2 whitespace-pre-wrap break-words text-xs text-rose-700 dark:text-rose-300">{{ attempt.error }}</p>
          </li>
        </ol>
      </section>

      <section v-if="(admin || errorViewEnabled) && trace.error_log_ids?.length" class="flex flex-wrap items-center gap-2 text-sm">
        <span class="text-gray-500 dark:text-gray-400">{{ t('playgroundRecords.detail.errorRequests') }}</span>
        <button
          v-for="id in trace.error_log_ids"
          :key="id"
          type="button"
          class="rounded-lg bg-gray-100 px-2 py-1 text-xs font-medium text-gray-700 hover:bg-gray-200 dark:bg-dark-800 dark:text-gray-200 dark:hover:bg-dark-700"
          @click="openErrorDetail(id)"
        >#{{ id }}</button>
      </section>
    </div>

    <OpsErrorDetailModal v-if="admin" v-model:show="showErrorDetail" :error-id="errorDetailId" error-type="request" />
    <UserErrorDetailModal v-else v-model:show="showErrorDetail" :error-id="errorDetailId" />
  </BaseDialog>
</template>

<script setup lang="ts">
import { computed, defineAsyncComponent, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import BaseDialog from '@/components/common/BaseDialog.vue'
import Icon from '@/components/icons/Icon.vue'
import UserErrorDetailModal from '@/components/user/UserErrorDetailModal.vue'
import { useAppStore } from '@/stores/app'
import { useClipboard } from '@/composables/useClipboard'
import { formatDateTime } from '@/utils/format'
import { extractApiErrorMessage } from '@/utils/apiError'
import { upstreamStateBadgeClass, upstreamStateHintKey, upstreamStateLabelKey } from '@/utils/usageUpstreamState'
import { getAdminPlaygroundTrace, getPlaygroundTrace, type PlaygroundTrace, type PlaygroundTraceAttempt } from '../api'
import {
  attemptHasError,
  attemptKindLabelKey,
  categoryLabelKey,
  formatCost,
  formatDurationMs,
  httpStatusClass,
  modeLabelKey,
  sourceLabelKey,
  stageLabelKey,
  stagePipeline,
  statusBadgeClass,
  statusLabelKey,
  type PipelineStepState,
} from './runRecordLabels'

// Admin mode reads any user's run and opens the admin error detail.
const OpsErrorDetailModal = defineAsyncComponent(() => import('@/views/admin/ops/components/OpsErrorDetailModal.vue'))

const props = defineProps<{ show: boolean; traceId: number | null; admin?: boolean }>()
const emit = defineEmits<{ (e: 'update:show', value: boolean): void }>()

const { t } = useI18n()
const appStore = useAppStore()
const { copyToClipboard } = useClipboard()

const trace = ref<PlaygroundTrace | null>(null)
const loading = ref(false)
const loadError = ref('')
const showErrorDetail = ref(false)
const errorDetailId = ref<number | null>(null)
let requestVersion = 0

const errorViewEnabled = computed(() => appStore.cachedPublicSettings?.allow_user_view_error_requests ?? false)

watch(
  () => [props.show, props.traceId] as const,
  async ([show, id]) => {
    if (!show || !id) return
    const version = ++requestVersion
    loading.value = true
    loadError.value = ''
    trace.value = null
    try {
      const result = props.admin ? await getAdminPlaygroundTrace(id) : await getPlaygroundTrace(id)
      if (version === requestVersion) trace.value = result
    } catch (error) {
      if (version === requestVersion) loadError.value = extractApiErrorMessage(error, t('playgroundRecords.detail.loadFailed'))
    } finally {
      if (version === requestVersion) loading.value = false
    }
  },
  { immediate: true },
)

const pipeline = computed(() =>
  trace.value ? stagePipeline(trace.value.mode, trace.value.status, trace.value.stage, trace.value.failure_stage) : [],
)

const headline = computed(() => {
  const record = trace.value
  if (!record) return ''
  const stage = t(stageLabelKey(record.failure_stage || record.stage))
  switch (record.status) {
    case 'succeeded':
      return t('playgroundRecords.headline.succeeded', { count: record.output_count })
    case 'canceled':
      return t('playgroundRecords.headline.canceled', { stage })
    case 'running':
      return t('playgroundRecords.headline.running', { stage })
  }
  if (record.upstream_state === 'not_sent') return t('playgroundRecords.headline.failedNotSent', { stage })
  if (record.upstream_state === 'network') return t('playgroundRecords.headline.failedNetwork', { stage })
  if (record.upstream_state === 'reached') return t('playgroundRecords.headline.failedReached', { stage })
  return t('playgroundRecords.headline.failedUnknown', { stage })
})

const headlineClass = computed(() => {
  switch (trace.value?.status) {
    case 'succeeded':
      return 'border-emerald-200 bg-emerald-50/60 dark:border-emerald-800/40 dark:bg-emerald-900/10'
    case 'failed':
      return 'border-rose-200 bg-rose-50/60 dark:border-rose-800/40 dark:bg-rose-900/10'
    default:
      return 'border-gray-200 bg-gray-50/60 dark:border-dark-700 dark:bg-dark-900/40'
  }
})

const billingEmptyText = computed(() => {
  const record = trace.value
  if (!record) return ''
  if (record.status === 'running') return t('playgroundRecords.detail.billingPending')
  if (!record.api_key_id) return t('playgroundRecords.detail.billingSharedKey')
  if (record.upstream_state === 'not_sent') return t('playgroundRecords.detail.billingNotCharged')
  return t('playgroundRecords.detail.billingNone')
})

const facts = computed(() => {
  const record = trace.value
  if (!record) return []
  const dash = '-'
  return [
    { label: t('playgroundRecords.columns.source'), value: t(sourceLabelKey(record.source)) },
    { label: t('playgroundRecords.columns.mode'), value: t(modeLabelKey(record.mode)) },
    { label: t('playgroundRecords.columns.model'), value: record.model || dash },
    { label: t('playgroundRecords.columns.apiKey'), value: record.api_key_name || (record.api_key_id ? `#${record.api_key_id}` : t('playgroundRecords.sharedKey')) },
    { label: t('playgroundRecords.columns.group'), value: record.group_name || dash },
    { label: t('playgroundRecords.detail.platform'), value: record.platform || dash },
    { label: t('playgroundRecords.detail.gatewayStatus'), value: record.gateway_status ? String(record.gateway_status) : dash },
    { label: t('playgroundRecords.detail.upstreamStatusLabel'), value: record.upstream_status ? String(record.upstream_status) : dash },
    { label: t('playgroundRecords.columns.duration'), value: formatDurationMs(record.duration_ms) },
    { label: t('playgroundRecords.detail.outputs'), value: String(record.output_count ?? 0) },
    { label: t('playgroundRecords.detail.upstreamTaskId'), value: record.upstream_task_id || dash },
    { label: t('playgroundRecords.detail.runId'), value: record.run_id },
  ]
})

function pipelineStepClass(state: PipelineStepState): string {
  switch (state) {
    case 'done':
      return 'bg-emerald-50 text-emerald-700 ring-emerald-600/20 dark:bg-emerald-500/10 dark:text-emerald-300 dark:ring-emerald-400/30'
    case 'failed':
      return 'bg-rose-50 text-rose-700 ring-rose-600/30 dark:bg-rose-500/10 dark:text-rose-300 dark:ring-rose-400/40'
    case 'current':
      return 'bg-sky-50 text-sky-700 ring-sky-600/20 dark:bg-sky-500/10 dark:text-sky-300 dark:ring-sky-400/30'
    default:
      return 'bg-white text-gray-400 ring-gray-200 dark:bg-transparent dark:text-gray-500 dark:ring-dark-700'
  }
}

function copyRequestIds(attempt: PlaygroundTraceAttempt) {
  const parts = [attempt.client_request_id && `client_request_id=${attempt.client_request_id}`, attempt.request_id && `request_id=${attempt.request_id}`]
  void copyToClipboard(parts.filter(Boolean).join('\n'), t('playgroundRecords.detail.requestIdCopied'))
}

function openErrorDetail(id: number) {
  errorDetailId.value = id
  showErrorDetail.value = true
}
</script>
