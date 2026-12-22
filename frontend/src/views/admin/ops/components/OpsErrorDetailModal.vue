<template>
  <BaseDialog :show="show" :title="title" width="full" :close-on-click-outside="true" @close="close">
    <div v-if="loading" class="flex items-center justify-center py-16">
      <div class="flex flex-col items-center gap-3">
        <div class="h-8 w-8 animate-spin rounded-full border-b-2 border-primary-600"></div>
        <div class="text-sm font-medium text-gray-500 dark:text-gray-400">{{ t('admin.ops.errorDetail.loading') }}</div>
      </div>
    </div>

    <div v-else-if="!detail" class="py-10 text-center text-sm text-gray-500 dark:text-gray-400">
      {{ emptyText }}
    </div>

    <div v-else class="space-y-6 p-6">
      <section v-if="summary" class="rounded-xl border border-amber-200 bg-amber-50 p-4 text-sm text-amber-950 dark:border-amber-900/60 dark:bg-amber-900/10 dark:text-amber-100" data-testid="error-diagnostic">
        <div class="flex flex-wrap items-baseline justify-between gap-x-3 gap-y-1">
          <h3 class="break-words font-bold">{{ summary.title }}</h3>
          <span v-if="summary.meta" class="text-xs font-medium">{{ summary.meta }}</span>
        </div>
        <p v-if="summary.message && summary.message !== summary.title" class="mt-1 break-words font-mono text-xs">{{ summary.message }}</p>
        <p v-if="selectionHint || summary.hint" class="mt-2">{{ selectionHint || summary.hint }}</p>
        <p v-if="selectionFailure" class="mt-2 break-words" data-testid="selection-failure">
          {{ t('admin.ops.errorDiagnostic.selectionLog') }}
          <span class="font-mono text-xs">{{ selectionFailure }}</span>
        </p>
        <p v-if="summary.imageUpstream && !evidenceEvent?.image_check" class="mt-1">{{ t('admin.ops.errorDiagnostic.noImageCheck') }}</p>
        <p v-if="diagnostic?.account_count === 1 && events.filter(event => event.upstream_status_code === 403).length > 1" class="mt-1">{{ t('admin.ops.errorDiagnostic.retry403') }}</p>
      </section>

      <section v-if="attempts.length" class="space-y-2" data-testid="error-attempts">
        <h3 class="text-sm font-bold text-gray-900 dark:text-white">{{ t('admin.ops.errorDiagnostic.timeline') }}</h3>
        <p v-if="dropped" class="text-xs text-gray-500">{{ t('admin.ops.errorDiagnostic.dropped', { count: dropped }) }}</p>
        <ol class="max-h-[440px] divide-y divide-gray-100 overflow-y-auto rounded-xl border border-gray-200 dark:divide-dark-700 dark:border-dark-700">
          <li v-for="attempt in attempts" :key="attempt.number" class="space-y-1.5 px-4 py-3 text-xs text-gray-600 dark:text-gray-300" :class="{ 'bg-amber-50/50 dark:bg-amber-900/10': attempt.highlight }">
            <div class="flex flex-wrap items-center gap-x-3 gap-y-1">
              <span class="font-mono text-gray-400">{{ attempt.number }}.</span>
              <span v-if="attempt.event.upstream_status_code" :class="statusBadgeClass(attempt.event.upstream_status_code)" class="rounded px-1.5 py-0.5 font-semibold ring-1 ring-inset">{{ attempt.event.upstream_status_code }}</span>
              <span class="break-all font-semibold text-gray-900 dark:text-white">{{ attempt.event.account_name }} <span v-if="attempt.event.account_id">#{{ attempt.event.account_id }}</span></span>
              <span v-if="attempt.highlight" class="font-medium text-amber-700 dark:text-amber-400">{{ t('admin.ops.errorDiagnostic.evidence') }}</span>
              <span class="break-all">{{ attempt.event.proxy_name }}</span>
              <span class="ml-auto font-mono">{{ attempt.time }}</span>
              <span v-if="attempt.gap != null">{{ t('admin.ops.errorDiagnostic.delta', { ms: attempt.gap }) }}</span>
            </div>
            <p class="break-words text-sm">{{ attempt.message || t('admin.ops.errorDiagnostic.noMessage') }}</p>
            <div
              v-if="attempt.event.upstream_status_code === 502 && (attempt.event.upstream_url || attempt.event.upstream_model || attempt.event.cf_ray)"
              class="flex flex-wrap gap-x-4 gap-y-1 break-all text-gray-500 dark:text-gray-400"
              data-testid="upstream-attempt-route"
            >
              <span v-if="attempt.event.upstream_url">{{ t('admin.ops.errorDetail.upstreamEndpoint') }}: <code>{{ attempt.event.upstream_url }}</code></span>
              <span v-if="attempt.event.upstream_model">{{ t('admin.ops.errorDetail.upstreamModel') }}: <code>{{ attempt.event.upstream_model }}</code></span>
              <span v-if="attempt.event.cf_ray">CF-Ray: <code class="select-all">{{ attempt.event.cf_ray }}</code></span>
            </div>
            <div
              v-if="attempt.event.requested_reasoning_effort || attempt.event.upstream_reasoning_effort != null"
              class="flex flex-wrap gap-x-4 gap-y-1 text-gray-500 dark:text-gray-400"
              data-testid="upstream-attempt-effort"
            >
              <span>{{ t('usage.requestedReasoningEffort') }} <code>{{ attempt.event.requested_reasoning_effort || t('usage.effortNotDetected') }}</code></span>
              <span v-if="attempt.event.upstream_reasoning_effort != null">{{ t('usage.upstreamReasoningEffort') }} <code>{{ attempt.event.upstream_reasoning_effort || t('usage.effortNotDetected') }}</code></span>
            </div>
            <button
              v-if="attempt.event.upstream_request_id"
              type="button"
              class="flex max-w-full items-center gap-1.5 text-left font-mono text-primary-700 hover:underline dark:text-primary-300"
              :title="t('keys.copyToClipboard')"
              @click="copyToClipboard(attempt.event.upstream_request_id, t('admin.usage.upstreamRequestIdCopied'))"
            >
              <span class="break-all">{{ t('admin.usage.upstreamRequestId') }}: {{ attempt.event.upstream_request_id }}</span>
              <Icon name="copy" size="xs" class="shrink-0" />
            </button>
            <details v-if="attempt.event.image_check" :open="attempt.highlight" class="rounded-lg bg-gray-50 px-3 py-2 dark:bg-dark-900" data-testid="image-check">
              <summary class="cursor-pointer font-semibold">{{ t('admin.ops.errorDiagnostic.imageCheck') }}</summary>
              <div v-for="side in attempt.signals" :key="side.key" class="mt-2 flex flex-wrap items-center gap-2">
                <span class="font-medium">{{ t('admin.ops.errorDiagnostic.' + side.key) }}</span>
                <span>{{ t('admin.ops.errorDiagnostic.shape', { bytes: side.value.bytes, count: side.value.tools }) }}</span>
                <span class="break-all font-mono">{{ side.labels.join(' · ') || t('admin.ops.errorDiagnostic.noSignal') }}</span>
              </div>
              <p v-if="attempt.event.image_check.bridge_injected" class="mt-2 font-medium">{{ t('admin.ops.errorDiagnostic.bridge') }}</p>
              <p v-else-if="attempt.declared" class="mt-2 font-medium">{{ t('admin.ops.errorDiagnostic.declared') }}</p>
              <p v-if="attempt.noOutbound" class="mt-2 font-medium">{{ t('admin.ops.errorDiagnostic.noOutbound') }}</p>
            </details>
          </li>
        </ol>
      </section>

      <!-- Summary -->
      <div class="grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-4">
        <div class="rounded-xl bg-gray-50 p-4 dark:bg-dark-900">
          <div class="text-xs font-bold uppercase tracking-wider text-gray-400">{{ t('admin.ops.errorDetail.requestId') }}</div>
          <div class="mt-1 break-all font-mono text-sm font-medium text-gray-900 dark:text-white">
            {{ requestId || '—' }}
          </div>
        </div>

        <div class="rounded-xl bg-gray-50 p-4 dark:bg-dark-900">
          <div class="text-xs font-bold uppercase tracking-wider text-gray-400">{{ t('admin.ops.errorDetail.time') }}</div>
          <div class="mt-1 text-sm font-medium text-gray-900 dark:text-white">
            {{ formatDateTime(detail.created_at) }}
          </div>
        </div>

        <div
          v-if="!isUpstreamError(detail) || (errorType !== 'upstream' && (detail.user_email || detail.user_id != null))"
          class="rounded-xl bg-gray-50 p-4 dark:bg-dark-900"
        >
          <div class="text-xs font-bold uppercase tracking-wider text-gray-400">
            {{ t('admin.ops.errorDetail.user') }}
          </div>
          <div class="mt-1 text-sm font-medium text-gray-900 dark:text-white">
            {{ detail.user_email || (detail.user_id != null ? String(detail.user_id) : '—') }}
          </div>
        </div>

        <div v-if="isUpstreamError(detail)" class="rounded-xl bg-gray-50 p-4 dark:bg-dark-900">
          <div class="text-xs font-bold uppercase tracking-wider text-gray-400">{{ t('admin.ops.errorDetail.account') }}</div>
          <div class="mt-1 text-sm font-medium text-gray-900 dark:text-white">
            {{ detail.account_name || (detail.account_id != null ? String(detail.account_id) : '—') }}
          </div>
        </div>

        <div class="rounded-xl bg-gray-50 p-4 dark:bg-dark-900">
          <div class="text-xs font-bold uppercase tracking-wider text-gray-400">{{ t('admin.ops.errorDetail.platform') }}</div>
          <div class="mt-1 text-sm font-medium text-gray-900 dark:text-white">
            {{ detail.platform || '—' }}
          </div>
        </div>

        <div class="rounded-xl bg-gray-50 p-4 dark:bg-dark-900">
          <div class="text-xs font-bold uppercase tracking-wider text-gray-400">{{ t('admin.ops.errorDetail.group') }}</div>
          <div class="mt-1 text-sm font-medium text-gray-900 dark:text-white">
            {{ detail.group_name || (detail.group_id != null ? String(detail.group_id) : '—') }}
          </div>
        </div>

        <div class="rounded-xl bg-gray-50 p-4 dark:bg-dark-900">
          <div class="text-xs font-bold uppercase tracking-wider text-gray-400">{{ t('admin.ops.errorDetail.model') }}</div>
          <div class="mt-1 text-sm font-medium text-gray-900 dark:text-white">
            <template v-if="hasModelMapping(detail)">
              <span class="font-mono">{{ detail.requested_model }}</span>
              <span class="mx-1 text-gray-400">→</span>
              <span class="font-mono text-primary-600 dark:text-primary-400">{{ detail.upstream_model }}</span>
            </template>
            <template v-else>
              {{ displayModel(detail) || '—' }}
            </template>
          </div>
        </div>

        <div class="rounded-xl bg-gray-50 p-4 dark:bg-dark-900">
          <div class="text-xs font-bold uppercase tracking-wider text-gray-400">{{ t('admin.ops.errorDetail.inboundEndpoint') }}</div>
          <div class="mt-1 break-all font-mono text-sm font-medium text-gray-900 dark:text-white">
            {{ detail.inbound_endpoint || '—' }}
          </div>
        </div>

        <div class="rounded-xl bg-gray-50 p-4 dark:bg-dark-900">
          <div class="text-xs font-bold uppercase tracking-wider text-gray-400">{{ t('admin.ops.errorDetail.upstreamEndpoint') }}</div>
          <div class="mt-1 break-all font-mono text-sm font-medium text-gray-900 dark:text-white">
            {{ detail.upstream_endpoint || '—' }}
          </div>
        </div>

        <div class="rounded-xl bg-gray-50 p-4 dark:bg-dark-900">
          <div class="text-xs font-bold uppercase tracking-wider text-gray-400">{{ t(detail.error_diagnostic?.gateway_status ? 'admin.ops.errorDiagnostic.gatewayStatus' : 'admin.ops.errorDetail.status') }}</div>
          <div class="mt-1">
            <span :class="['inline-flex items-center rounded-lg px-2 py-1 text-xs font-black ring-1 ring-inset shadow-sm', statusClass]">
              {{ gatewayStatus || '—' }}
            </span>
          </div>
        </div>

        <div class="rounded-xl bg-gray-50 p-4 dark:bg-dark-900">
          <div class="text-xs font-bold uppercase tracking-wider text-gray-400">{{ t('admin.ops.errorDetail.upstreamStatus') }}</div>
          <div class="mt-1">
            <span :class="['inline-flex items-center rounded-lg px-2 py-1 text-xs font-black ring-1 ring-inset shadow-sm', upstreamStatusClass]">
              {{ detail.upstream_status_code || '—' }}
            </span>
          </div>
        </div>

        <div class="rounded-xl bg-gray-50 p-4 dark:bg-dark-900">
          <div class="text-xs font-bold uppercase tracking-wider text-gray-400">{{ t('admin.ops.errorDetail.requestType') }}</div>
          <div class="mt-1 text-sm font-medium text-gray-900 dark:text-white">
            {{ formatRequestTypeLabel(detail.request_type) }}
          </div>
        </div>

        <div class="rounded-xl bg-gray-50 p-4 dark:bg-dark-900">
          <div class="text-xs font-bold uppercase tracking-wider text-gray-400">{{ t('admin.ops.errorDetail.message') }}</div>
          <div class="mt-1 break-words text-sm font-medium text-gray-900 dark:text-white">
            {{ detail.message || '—' }}
          </div>
        </div>

        <div v-if="detail.user_agent" class="rounded-xl bg-gray-50 p-4 dark:bg-dark-900 sm:col-span-2">
          <div class="text-xs font-bold uppercase tracking-wider text-gray-400">{{ t('usage.userAgent') }}</div>
          <div class="mt-1 break-all font-mono text-sm text-gray-900 dark:text-white">{{ detail.user_agent }}</div>
        </div>

        <div v-if="detail.api_key_prefix" class="rounded-xl bg-gray-50 p-4 dark:bg-dark-900">
          <div class="text-xs font-bold uppercase tracking-wider text-gray-400">{{ t('admin.ops.errorDetail.apiKeyPrefix') }}</div>
          <div class="mt-1 font-mono text-sm font-medium text-gray-900 dark:text-white">
            {{ detail.api_key_prefix }}
          </div>
        </div>

      </div>

      <!-- 身份上报请求头：账号请求头覆写变量实际发给上游的值 -->
      <div
        v-if="reportedHeaderGroups.length"
        class="rounded-xl bg-gray-50 p-6 dark:bg-dark-900"
        data-testid="error-detail-reported-headers"
      >
        <h3 class="text-sm font-black uppercase tracking-wider text-gray-900 dark:text-white">{{ t('admin.ops.errorDetail.reportedHeaders.title') }}</h3>
        <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">{{ t('admin.ops.errorDetail.reportedHeaders.hint') }}</p>
        <div class="mt-4 space-y-3">
          <div
            v-for="group in reportedHeaderGroups"
            :key="group.key"
            class="overflow-hidden rounded-xl border border-gray-200 bg-white dark:border-dark-700 dark:bg-dark-800"
          >
            <div
              v-if="group.accountName || group.accountId != null"
              class="flex items-center gap-2 border-b border-gray-100 px-4 py-2 text-xs dark:border-dark-700"
            >
              <span class="text-gray-400">{{ t('admin.ops.errorDetail.account') }}</span>
              <span class="font-medium text-gray-900 dark:text-white">{{ group.accountName || '—' }}</span>
              <span v-if="group.accountId != null" class="font-mono text-gray-400">#{{ group.accountId }}</span>
            </div>
            <div class="divide-y divide-gray-100 dark:divide-dark-700">
              <div
                v-for="header in group.headers"
                :key="header.name"
                class="flex items-center gap-3 px-4 py-2"
              >
                <span class="w-2/5 min-w-0 flex-shrink-0 break-all font-mono text-xs text-gray-500 dark:text-gray-400 sm:w-1/3">{{ header.name }}</span>
                <span class="min-w-0 flex-1 break-all font-mono text-sm font-medium text-gray-900 dark:text-white">{{ header.value }}</span>
                <button
                  type="button"
                  class="flex-shrink-0 rounded-md px-2 py-1 text-[10px] font-bold text-primary-700 transition-colors hover:bg-primary-50 dark:text-primary-200 dark:hover:bg-dark-700"
                  @click="copyReportedHeader(header.name, header.value)"
                >
                  {{ t('admin.ops.errorDetail.reportedHeaders.copy') }}
                </button>
              </div>
            </div>
          </div>
        </div>
      </div>

      <div class="rounded-xl bg-gray-50 p-6 dark:bg-dark-900">
        <h3 class="text-sm font-black uppercase tracking-wider text-gray-900 dark:text-white">{{ t('admin.ops.errorDetail.diagnosticPayloads') }}</h3>
        <div v-if="!diagnosticPayloadSections.length" class="mt-4 text-sm text-gray-500 dark:text-gray-400">{{ t('common.noData') }}</div>
        <div v-else class="mt-4 space-y-4">
          <div v-for="section in diagnosticPayloadSections" :key="section.key">
            <div class="mb-2 text-xs font-bold uppercase tracking-wider text-gray-500 dark:text-gray-400">{{ diagnosticPayloadLabel(section.key) }}</div>
            <pre class="max-h-[520px] overflow-auto rounded-xl border border-gray-200 bg-white p-4 text-xs text-gray-800 dark:border-dark-700 dark:bg-dark-800 dark:text-gray-100"><code>{{ prettyJSON(section.value) }}</code></pre>
          </div>
        </div>
      </div>

      <!-- Upstream errors list (only for request errors) -->
      <div v-if="showUpstreamList" class="rounded-xl bg-gray-50 p-6 dark:bg-dark-900">
        <div class="flex flex-wrap items-center justify-between gap-2">
          <h3 class="text-sm font-black uppercase tracking-wider text-gray-900 dark:text-white">{{ t('admin.ops.errorDetails.upstreamErrors') }}</h3>
          <div class="text-xs text-gray-500 dark:text-gray-400" v-if="correlatedUpstreamLoading">{{ t('common.loading') }}</div>
        </div>

        <div v-if="!correlatedUpstreamLoading && !correlatedUpstreamErrors.length" class="mt-3 text-sm text-gray-500 dark:text-gray-400">
          {{ t('common.noData') }}
        </div>

        <div v-else class="mt-4 space-y-3">
          <div
            v-for="(ev, idx) in correlatedUpstreamErrors"
            :key="ev.id"
            class="rounded-xl border border-gray-200 bg-white p-4 dark:border-dark-700 dark:bg-dark-800"
          >
            <div class="flex flex-wrap items-center justify-between gap-2">
              <div class="text-xs font-black text-gray-900 dark:text-white">
                #{{ idx + 1 }}
                <span v-if="ev.type" class="ml-2 rounded-md bg-gray-100 px-2 py-0.5 font-mono text-[10px] font-bold text-gray-700 dark:bg-dark-700 dark:text-gray-200">{{ ev.type }}</span>
              </div>
              <div class="flex items-center gap-2">
                <div class="font-mono text-xs text-gray-500 dark:text-gray-400">
                  {{ ev.status_code ?? '—' }}
                </div>
                <button
                  type="button"
                  class="inline-flex items-center gap-1.5 rounded-md px-1.5 py-1 text-[10px] font-bold text-primary-700 hover:bg-primary-50 disabled:cursor-not-allowed disabled:opacity-60 dark:text-primary-200 dark:hover:bg-dark-700"
                  :disabled="!getUpstreamResponsePreview(ev)"
                  :title="getUpstreamResponsePreview(ev) ? '' : t('common.noData')"
                  @click="toggleUpstreamDetail(ev.id)"
                >
                  <Icon
                    :name="expandedUpstreamDetailIds.has(ev.id) ? 'chevronDown' : 'chevronRight'"
                    size="xs"
                    :stroke-width="2"
                  />
                  <span>
                    {{
                      expandedUpstreamDetailIds.has(ev.id)
                        ? t('admin.ops.errorDetail.responsePreview.collapse')
                        : t('admin.ops.errorDetail.responsePreview.expand')
                    }}
                  </span>
                </button>
              </div>
            </div>

            <div class="mt-3 grid grid-cols-1 gap-2 text-xs text-gray-600 dark:text-gray-300 sm:grid-cols-2">
              <div>
                <span class="text-gray-400">{{ t('admin.ops.errorDetail.upstreamEvent.status') }}:</span>
                <span class="ml-1 font-mono">{{ ev.status_code ?? '—' }}</span>
              </div>
              <div>
                <span class="text-gray-400">{{ t('admin.ops.errorDetail.upstreamEvent.requestId') }}:</span>
                <span class="ml-1 font-mono">{{ ev.request_id || ev.client_request_id || '—' }}</span>
              </div>
            </div>

            <div v-if="ev.message" class="mt-3 break-words text-sm font-medium text-gray-900 dark:text-white">{{ ev.message }}</div>

            <pre
              v-if="expandedUpstreamDetailIds.has(ev.id)"
              class="mt-3 max-h-[240px] overflow-auto rounded-xl border border-gray-200 bg-gray-50 p-3 text-xs text-gray-800 dark:border-dark-700 dark:bg-dark-900 dark:text-gray-100"
            ><code>{{ prettyJSON(getUpstreamResponsePreview(ev)) }}</code></pre>
          </div>
        </div>
      </div>
    </div>
    <template v-if="backToList" #footer>
      <button
        type="button"
        class="btn btn-secondary"
        data-testid="error-detail-back-to-list"
        @click="goBack"
      >
        {{ t('admin.ops.errorDetail.backToList') }}
      </button>
    </template>
  </BaseDialog>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import BaseDialog from '@/components/common/BaseDialog.vue'
import Icon from '@/components/icons/Icon.vue'
import { useAppStore } from '@/stores'
import { opsAPI, type OpsErrorDetail } from '@/api/admin/ops'
import { formatDateTime } from '@/utils/format'
import { useClipboard } from '@/composables/useClipboard'
import { extractReportedHeaderGroups, parseUpstreamEvents, resolveUpstreamPayload } from '../utils/errorDetailResponse'
import { attemptMessage, describeError, detailDiagnostic, imageSignalLabels } from '../utils/errorDiagnostic'

interface Props {
  show: boolean
  errorId: number | null
  errorType?: 'request' | 'upstream'
  backToList?: boolean
}

interface Emits {
  (e: 'update:show', value: boolean): void
  (e: 'back'): void
}

const props = defineProps<Props>()
const emit = defineEmits<Emits>()

const { t } = useI18n()
const appStore = useAppStore()

const loading = ref(false)
const detail = ref<OpsErrorDetail | null>(null)

const showUpstreamList = computed(() => props.errorType === 'request' && (correlatedUpstreamLoading.value || correlatedUpstreamErrors.value.length > 0))

const requestId = computed(() => detail.value?.request_id || detail.value?.client_request_id || '')

type DiagnosticPayloadKey = 'client' | 'upstream_message' | 'upstream_detail' | 'upstream_events'

const events = computed(() => parseUpstreamEvents(detail.value?.upstream_errors))
const diagnostic = computed(() => detail.value ? detailDiagnostic(detail.value, events.value) : undefined)
const summary = computed(() => detail.value ? describeError({ ...detail.value, error_diagnostic: diagnostic.value }, t) : undefined)
const selectionFailure = ref('')
const selectionHint = computed(() => {
  const reason = selectionFailure.value
  if (reason.includes('model_probe=limited')) return t('admin.ops.errorDiagnostic.hint.modelProbeLimited')
  if (reason.includes('model_probe=slot_busy')) return t('admin.ops.errorDiagnostic.hint.modelProbeBusy')
  if (reason.includes('selection_order_exhausted')) return t('admin.ops.errorDiagnostic.hint.selectionExhausted')
  if (reason.includes('profit_threshold=')) return t('admin.ops.errorDiagnostic.hint.profitThreshold')
  if (reason.includes('capability_mismatch=')) return t('admin.ops.errorDiagnostic.hint.capabilityMismatch')
  if (reason.includes('model_rate_limited=')) return t('admin.ops.errorDiagnostic.hint.modelCooldown')
  if (reason.includes('runtime_blocked=')) return t('admin.ops.errorDiagnostic.hint.runtimeBlocked')
  if (reason.includes('pool=0')) return t('admin.ops.errorDiagnostic.hint.emptyPool')
  return ''
})
const dropped = computed(() => events.value[0]?.dropped_earlier_attempts || 0)
const evidenceEvent = computed(() => events.value[(diagnostic.value?.evidence?.attempt || 0) - dropped.value - 1])
const attempts = computed(() => events.value.map((event, index) => {
  const timestamp = event.at_unix_ms
  const previous = events.value[index - 1]?.at_unix_ms
  const signals = (['before', 'outbound'] as const).flatMap(key => {
    const value = event.image_check?.[key]
    return value ? [{ key, value, labels: imageSignalLabels(value, t) }] : []
  })
  return {
    number: dropped.value + index + 1,
    event,
    highlight: event === evidenceEvent.value,
    time: timestamp ? formatAttemptTime(timestamp) : '',
    gap: timestamp && previous && timestamp >= previous ? timestamp - previous : null,
    message: attemptMessage(event),
    signals,
    declared: signals.some(side => side.key === 'before' && side.labels.length > Number(!!side.value.image_model)),
    noOutbound: signals.some(side => side.key === 'outbound' && !side.labels.length)
  }
}))

function formatAttemptTime(timestamp: number): string {
  const date = new Date(timestamp)
  if (Number.isNaN(date.getTime())) return ''
  const time = formatDateTime(date, { hour: '2-digit', minute: '2-digit', second: '2-digit', hour12: false })
  return `${time}.${String(date.getMilliseconds()).padStart(3, '0')}`
}

const diagnosticPayloadSections = computed(() => {
  const current = detail.value
  if (!current) return []
  const candidates: Array<{ key: DiagnosticPayloadKey; value: string }> = [
    { key: 'client', value: meaningfulPayload(current.error_body) },
    { key: 'upstream_message', value: meaningfulPayload(current.upstream_error_message) },
    { key: 'upstream_detail', value: meaningfulPayload(current.upstream_error_detail) },
    { key: 'upstream_events', value: meaningfulPayload(JSON.stringify(events.value)) }
  ]
  return candidates.filter((section, index, all) => {
    return section.value && all.findIndex(candidate => candidate.value === section.value) === index
  })
})

const { copyToClipboard } = useClipboard()

const reportedHeaderGroups = computed(() => extractReportedHeaderGroups(events.value))

function copyReportedHeader(name: string, value: string) {
  void copyToClipboard(`${name}: ${value}`, t('admin.ops.errorDetail.reportedHeaders.copied'))
}

function meaningfulPayload(candidate: unknown): string {
  const value = String(candidate || '').trim()
  if (!value || value === '[]' || value === '{}' || value.toLowerCase() === 'null') return ''
  return value
}

function diagnosticPayloadLabel(key: DiagnosticPayloadKey): string {
  return t(`admin.ops.errorDetail.payloads.${key}`)
}

const title = computed(() => {
  if (!props.errorId) return t('admin.ops.errorDetail.title')
  return t('admin.ops.errorDetail.titleWithId', { id: String(props.errorId) })
})

const emptyText = computed(() => t('admin.ops.errorDetail.noErrorSelected'))

function isUpstreamError(d: OpsErrorDetail | null): boolean {
  if (!d) return false
  const phase = String(d.phase || '').toLowerCase()
  const owner = String(d.error_owner || '').toLowerCase()
  return phase === 'upstream' && owner === 'provider'
}

function formatRequestTypeLabel(type: number | null | undefined): string {
  switch (type) {
    case 1: return t('admin.ops.errorDetail.requestTypeSync')
    case 2: return t('admin.ops.errorDetail.requestTypeStream')
    case 3: return t('admin.ops.errorDetail.requestTypeWs')
    default: return t('admin.ops.errorDetail.requestTypeUnknown')
  }
}

function hasModelMapping(d: OpsErrorDetail | null): boolean {
  if (!d) return false
  const requested = String(d.requested_model || '').trim()
  const upstream = String(d.upstream_model || '').trim()
  return !!requested && !!upstream && requested !== upstream
}

function displayModel(d: OpsErrorDetail | null): string {
  if (!d) return ''
  const upstream = String(d.upstream_model || '').trim()
  if (upstream) return upstream
  const requested = String(d.requested_model || '').trim()
  if (requested) return requested
  return String(d.model || '').trim()
}

const correlatedUpstream = ref<OpsErrorDetail[]>([])
const correlatedUpstreamLoading = ref(false)

const correlatedUpstreamErrors = computed(() => correlatedUpstream.value.filter(item => item.id !== detail.value?.id))

const expandedUpstreamDetailIds = ref(new Set<number>())

function getUpstreamResponsePreview(ev: OpsErrorDetail): string {
  const upstreamPayload = resolveUpstreamPayload(ev)
  if (upstreamPayload) return upstreamPayload
  return String(ev.error_body || '').trim()
}

function toggleUpstreamDetail(id: number) {
  const next = new Set(expandedUpstreamDetailIds.value)
  if (next.has(id)) next.delete(id)
  else next.add(id)
  expandedUpstreamDetailIds.value = next
}

async function fetchCorrelatedUpstreamErrors(requestErrorId: number) {
  correlatedUpstreamLoading.value = true
  try {
    const res = await opsAPI.listRequestErrorUpstreamErrors(
      requestErrorId,
      { page: 1, page_size: 100, view: 'all' },
      { include_detail: true }
    )
    if (props.errorId === requestErrorId) correlatedUpstream.value = res.items || []
  } catch (err) {
    console.error('[OpsErrorDetailModal] Failed to load correlated upstream errors', err)
    if (props.errorId === requestErrorId) correlatedUpstream.value = []
  } finally {
    if (props.errorId === requestErrorId) correlatedUpstreamLoading.value = false
  }
}

function close() {
  emit('update:show', false)
}

function goBack() {
  emit('update:show', false)
  emit('back')
}

function prettyJSON(raw?: string): string {
  if (!raw) return 'N/A'
  try {
    return JSON.stringify(JSON.parse(raw), null, 2)
  } catch {
    return raw
  }
}

// Routing failures have no upstream event. The gateway records its filter
// counts in the system log, which can also be available for older requests.
async function fetchSelectionFailure(current: OpsErrorDetail) {
  const time = Date.parse(current.created_at)
  if (!current.request_id || !Number.isFinite(time)) return
  try {
    const { items } = await opsAPI.listSystemLogs({
      request_id: current.request_id,
      start_time: new Date(time - 120_000).toISOString(),
      end_time: new Date(time + 120_000).toISOString(),
      q: 'openai.account_select_failed'
    })
    if (!props.show || props.errorId !== current.id || detail.value?.request_id !== current.request_id) return
    const log = items.find(item => item.request_id === current.request_id && item.message === 'openai.account_select_failed')
    if (typeof log?.extra?.error === 'string') selectionFailure.value = log.extra.error.trim()
  } catch {
    // The separate system log may have expired or be unavailable to this admin.
  }
}

async function fetchDetail(id: number) {
  loading.value = true
  try {
    const kind = props.errorType || (detail.value?.phase === 'upstream' ? 'upstream' : 'request')
    const response = kind === 'upstream' ? await opsAPI.getUpstreamErrorDetail(id) : await opsAPI.getRequestErrorDetail(id)
    if (!props.show || props.errorId !== id) return
    detail.value = response
    if (kind === 'request' && response.phase === 'routing' && response.platform === 'openai' &&
      [429, 503].includes(response.status_code) && !events.value.length && !diagnostic.value?.upstream_status && !diagnostic.value?.evidence) {
      void fetchSelectionFailure(response)
    }
    if (props.errorType === 'request' && !events.value.length) void fetchCorrelatedUpstreamErrors(id)
  } catch (err: any) {
    if (!props.show || props.errorId !== id) return
    detail.value = null
    appStore.showError(err?.message || t('admin.ops.failedToLoadErrorDetail'))
  } finally {
    if (props.errorId === id) loading.value = false
  }
}

watch(
  () => [props.show, props.errorId] as const,
  ([show, id]) => {
    correlatedUpstream.value = []
    selectionFailure.value = ''
    correlatedUpstreamLoading.value = false
    if (!show) {
      detail.value = null
      return
    }
    if (typeof id === 'number' && id > 0) {
      expandedUpstreamDetailIds.value = new Set()
      fetchDetail(id)
    }
  },
  { immediate: true }
)

function statusBadgeClass(code: number): string {
  if (code >= 500) return 'bg-red-50 text-red-700 ring-red-600/20 dark:bg-red-900/30 dark:text-red-400 dark:ring-red-500/30'
  if (code === 429) return 'bg-purple-50 text-purple-700 ring-purple-600/20 dark:bg-purple-900/30 dark:text-purple-400 dark:ring-purple-500/30'
  if (code >= 400) return 'bg-amber-50 text-amber-700 ring-amber-600/20 dark:bg-amber-900/30 dark:text-amber-400 dark:ring-amber-500/30'
  return 'bg-gray-50 text-gray-700 ring-gray-600/20 dark:bg-gray-900/30 dark:text-gray-400 dark:ring-gray-500/30'
}

const gatewayStatus = computed(() => diagnostic.value?.gateway_status ?? detail.value?.status_code ?? 0)
const statusClass = computed(() => statusBadgeClass(gatewayStatus.value))

const upstreamStatusClass = computed(() => statusBadgeClass(detail.value?.upstream_status_code ?? 0))

</script>
