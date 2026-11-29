<template>
  <div class="space-y-4" data-testid="playground-run-records">
    <div class="card p-4">
      <div class="flex flex-wrap items-end gap-4">
        <div class="w-full sm:w-auto sm:min-w-[150px]">
          <label class="input-label">{{ t('playgroundRecords.columns.mode') }}</label>
          <Select v-model="filter.mode" :options="modeOptions" @change="applyFilters" />
        </div>
        <div class="w-full sm:w-auto sm:min-w-[150px]">
          <label class="input-label">{{ t('playgroundRecords.columns.status') }}</label>
          <Select v-model="filter.status" :options="statusOptions" @change="applyFilters" />
        </div>
        <div class="w-full sm:w-auto sm:min-w-[170px]">
          <label class="input-label">{{ t('usage.upstreamState.title') }}</label>
          <Select v-model="filter.upstream_state" :options="upstreamOptions" @change="applyFilters" />
        </div>
        <div v-if="showSourceFilter" class="w-full sm:w-auto sm:min-w-[150px]">
          <label class="input-label">{{ t('playgroundRecords.columns.source') }}</label>
          <Select v-model="filter.source" :options="sourceOptions" @change="applyFilters" />
        </div>
        <div class="w-full sm:w-auto sm:min-w-[200px]">
          <label class="input-label">{{ t('playgroundRecords.columns.apiKey') }}</label>
          <Select v-model="filter.api_key_id" :options="keyOptions" @change="applyFilters" />
        </div>
        <div class="w-full sm:w-auto sm:min-w-[200px]">
          <label class="input-label">{{ t('playgroundRecords.columns.model') }}</label>
          <input
            v-model.trim="filter.model"
            class="input"
            type="search"
            maxlength="200"
            :placeholder="t('playgroundRecords.modelPlaceholder')"
            @keydown.enter="applyFilters"
            @change="applyFilters"
          />
        </div>
      </div>
      <p class="mt-3 text-xs text-gray-500 dark:text-gray-400">{{ t('playgroundRecords.hint') }}</p>
    </div>

    <div class="card overflow-hidden">
      <DataTable
        :columns="columns"
        :data="rows"
        :loading="loading"
        clickable-rows
        row-key="id"
        @rowClick="(row) => openDetail(row.id)"
      >
        <template #cell-created_at="{ row }">
          <span class="whitespace-nowrap text-sm text-gray-600 dark:text-gray-400">{{ formatDateTime(row.created_at) }}</span>
        </template>

        <template #cell-run="{ row }">
          <div class="flex flex-col gap-1">
            <span class="text-sm font-medium text-gray-900 dark:text-white">{{ t(modeLabelKey(row.mode)) }}</span>
            <span class="text-xs text-gray-500 dark:text-gray-400">{{ t(sourceLabelKey(row.source)) }}</span>
          </div>
        </template>

        <template #cell-model="{ row }">
          <div class="max-w-[240px]">
            <p class="truncate text-sm font-medium text-gray-900 dark:text-white" :title="row.model">{{ row.model || '-' }}</p>
            <p class="truncate text-xs text-gray-500 dark:text-gray-400">
              {{ row.api_key_name || (row.api_key_id ? '#' + row.api_key_id : t('playgroundRecords.sharedKey')) }}
              <template v-if="row.group_name"> · {{ row.group_name }}</template>
            </p>
          </div>
        </template>

        <template #cell-status="{ row }">
          <span class="inline-flex items-center whitespace-nowrap rounded-md px-2 py-0.5 text-xs font-semibold ring-1 ring-inset" :class="statusBadgeClass(row.status)">
            {{ t(statusLabelKey(row.status)) }}
          </span>
        </template>

        <template #cell-upstream_state="{ row }">
          <span
            class="inline-flex items-center whitespace-nowrap rounded-md px-2 py-0.5 text-xs font-medium ring-1 ring-inset"
            :class="upstreamStateBadgeClass(row.upstream_state)"
            :title="t(upstreamStateHintKey(row.upstream_state))"
          >{{ t(upstreamStateLabelKey(row.upstream_state)) }}</span>
        </template>

        <template #cell-failure="{ row }">
          <div v-if="row.status === 'failed' || row.status === 'canceled'" class="flex flex-col gap-0.5 text-xs">
            <span class="font-medium text-gray-800 dark:text-gray-100">{{ t(stageLabelKey(row.failure_stage || row.stage)) }}</span>
            <span class="text-gray-500 dark:text-gray-400">
              {{ t(categoryLabelKey(row.error_category)) }}
              <template v-if="row.gateway_status"> · HTTP {{ row.gateway_status }}</template>
              <template v-if="row.upstream_status"> · {{ t('playgroundRecords.upstreamShort', { code: row.upstream_status }) }}</template>
            </span>
          </div>
          <span v-else-if="row.status === 'running'" class="text-xs text-sky-600 dark:text-sky-300">{{ t(stageLabelKey(row.stage)) }}</span>
          <span v-else class="text-sm text-gray-400 dark:text-gray-500">-</span>
        </template>

        <template #cell-message="{ row }">
          <span
            v-if="row.error_message"
            class="block max-w-[280px] truncate text-sm text-gray-600 dark:text-gray-400"
            :title="row.error_message"
          >{{ row.error_message }}</span>
          <span v-else class="text-sm text-gray-400 dark:text-gray-500">-</span>
        </template>

        <template #cell-calls="{ row }">
          <div class="text-xs text-gray-600 dark:text-gray-300">
            <p>{{ t('playgroundRecords.callsValue', { count: row.request_count }) }}</p>
            <p v-if="row.output_count" class="text-gray-500 dark:text-gray-400">{{ t('playgroundRecords.outputsValue', { count: row.output_count }) }}</p>
          </div>
        </template>

        <template #cell-cost="{ row }">
          <span v-if="row.usage" class="whitespace-nowrap text-sm font-medium text-gray-900 dark:text-white">{{ formatCost(row.usage.actual_cost) }}</span>
          <span v-else class="text-sm text-gray-400 dark:text-gray-500">-</span>
        </template>

        <template #cell-duration="{ row }">
          <span class="whitespace-nowrap text-sm text-gray-600 dark:text-gray-400">{{ formatDurationMs(row.duration_ms) }}</span>
        </template>

        <template #empty><EmptyState :message="t('playgroundRecords.empty')" /></template>
      </DataTable>
    </div>

    <Pagination
      v-if="total > 0"
      :page="page"
      :page-size="pageSize"
      :total="total"
      @update:page="onPage"
      @update:pageSize="onPageSize"
    />

    <PlaygroundRunRecordDetail v-model:show="showDetail" :trace-id="selectedId" />
  </div>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import DataTable from '@/components/common/DataTable.vue'
import EmptyState from '@/components/common/EmptyState.vue'
import Pagination from '@/components/common/Pagination.vue'
import Select, { type SelectOption } from '@/components/common/Select.vue'
import { useAppStore } from '@/stores/app'
import { formatDateTime } from '@/utils/format'
import { extractApiErrorMessage } from '@/utils/apiError'
import { upstreamStateBadgeClass, upstreamStateHintKey, upstreamStateLabelKey, type UsageUpstreamState } from '@/utils/usageUpstreamState'
import type { Column } from '@/components/common/types'
import type { ApiKey } from '@/types'
import {
  listPlaygroundTraces,
  type PlaygroundTrace,
  type PlaygroundTraceMode,
  type PlaygroundTraceSource,
  type PlaygroundTraceStatus,
} from '../api'
import PlaygroundRunRecordDetail from './PlaygroundRunRecordDetail.vue'
import {
  categoryLabelKey,
  formatCost,
  formatDurationMs,
  modeLabelKey,
  sourceLabelKey,
  stageLabelKey,
  statusBadgeClass,
  statusLabelKey,
} from './runRecordLabels'

const props = withDefaults(
  defineProps<{
    startDate: string
    endDate: string
    apiKeys?: ApiKey[]
    /** Load only while the tab is visible. */
    active?: boolean
    showSourceFilter?: boolean
  }>(),
  { apiKeys: () => [], active: true, showSourceFilter: true },
)

const { t } = useI18n()
const appStore = useAppStore()

interface RecordFilter {
  mode: PlaygroundTraceMode | ''
  status: PlaygroundTraceStatus | ''
  upstream_state: UsageUpstreamState | ''
  source: PlaygroundTraceSource | ''
  api_key_id: number | null
  model: string
}

const emptyFilter = (): RecordFilter => ({ mode: '', status: '', upstream_state: '', source: '', api_key_id: null, model: '' })
const filter = reactive<RecordFilter>(emptyFilter())
const rows = ref<PlaygroundTrace[]>([])
const total = ref(0)
const page = ref(1)
const pageSize = ref(20)
const loading = ref(false)
const showDetail = ref(false)
const selectedId = ref<number | null>(null)
const loadedOnce = ref(false)
let controller: AbortController | null = null

const modeOptions = computed<SelectOption[]>(() => [
  { value: '', label: t('playgroundRecords.all') },
  ...(['chat', 'image', 'video', 'audio'] as const).map((value) => ({ value, label: t(modeLabelKey(value)) })),
])
const statusOptions = computed<SelectOption[]>(() => [
  { value: '', label: t('playgroundRecords.all') },
  ...(['succeeded', 'failed', 'canceled', 'running'] as const).map((value) => ({ value, label: t(statusLabelKey(value)) })),
])
const upstreamOptions = computed<SelectOption[]>(() => [
  { value: '', label: t('playgroundRecords.all') },
  ...(['reached', 'not_sent', 'network', 'unknown'] as const).map((value) => ({ value, label: t(upstreamStateLabelKey(value)) })),
])
const sourceOptions = computed<SelectOption[]>(() => [
  { value: '', label: t('playgroundRecords.all') },
  { value: 'playground', label: t(sourceLabelKey('playground')) },
  { value: 'canvas', label: t(sourceLabelKey('canvas')) },
])
const keyOptions = computed<SelectOption[]>(() => [
  { value: null, label: t('playgroundRecords.allKeys') },
  ...props.apiKeys.map((key) => ({ value: key.id, label: key.name })),
])

const columns = computed<Column[]>(() => [
  { key: 'created_at', label: t('playgroundRecords.columns.time') },
  { key: 'run', label: t('playgroundRecords.columns.mode') },
  { key: 'model', label: t('playgroundRecords.columns.modelKey') },
  { key: 'status', label: t('playgroundRecords.columns.status') },
  { key: 'upstream_state', label: t('usage.upstreamState.title') },
  { key: 'failure', label: t('playgroundRecords.columns.failure') },
  { key: 'message', label: t('playgroundRecords.columns.message') },
  { key: 'calls', label: t('playgroundRecords.columns.calls') },
  { key: 'cost', label: t('playgroundRecords.columns.cost') },
  { key: 'duration', label: t('playgroundRecords.columns.duration') },
])

async function load() {
  controller?.abort()
  const current = new AbortController()
  controller = current
  loading.value = true
  try {
    const response = await listPlaygroundTraces(
      {
        page: page.value,
        page_size: pageSize.value,
        start_date: props.startDate,
        end_date: props.endDate,
        mode: filter.mode,
        status: filter.status,
        upstream_state: filter.upstream_state,
        source: filter.source,
        api_key_id: filter.api_key_id,
        model: filter.model,
      },
      current.signal,
    )
    if (current.signal.aborted) return
    rows.value = response.items || []
    total.value = response.total || 0
    loadedOnce.value = true
  } catch (error: any) {
    if (current.signal.aborted || error?.name === 'AbortError' || error?.code === 'ERR_CANCELED') return
    appStore.showError(extractApiErrorMessage(error, t('playgroundRecords.loadFailed')))
  } finally {
    if (controller === current) loading.value = false
  }
}

function applyFilters() {
  page.value = 1
  void load()
}

function onPage(value: number) {
  page.value = value
  void load()
}

function onPageSize(value: number) {
  pageSize.value = value
  page.value = 1
  void load()
}

function openDetail(id: number) {
  selectedId.value = id
  showDetail.value = true
}

function resetFilters() {
  Object.assign(filter, emptyFilter())
  applyFilters()
}

watch(
  () => [props.startDate, props.endDate] as const,
  () => {
    if (props.active) applyFilters()
    else loadedOnce.value = false
  },
)

watch(
  () => props.active,
  (active) => {
    if (active && !loadedOnce.value) void load()
  },
  { immediate: true },
)

onBeforeUnmount(() => controller?.abort())

defineExpose({ reload: load, resetFilters })
</script>
