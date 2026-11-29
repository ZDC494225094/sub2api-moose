<template>
  <div class="card overflow-hidden !rounded-3xl !border-0 shadow-sm ring-1 ring-gray-900/5 dark:!bg-dark-800 dark:ring-dark-700" data-testid="monitor-probe-panel">
    <div class="card-header flex flex-wrap items-start justify-between gap-3 !py-3">
      <div class="min-w-0 flex-1">
        <h3 class="flex items-center gap-2 text-sm font-semibold text-gray-900 dark:text-white">
          {{ t('channelMonitorV2.probe.title') }}
          <span
            v-if="status"
            class="inline-flex items-center gap-1 rounded-full px-2 py-0.5 text-[11px] font-medium ring-1 ring-inset"
            :class="status.active
              ? 'bg-emerald-50 text-emerald-700 ring-emerald-600/20 dark:bg-emerald-500/10 dark:text-emerald-300 dark:ring-emerald-400/30'
              : 'bg-gray-100 text-gray-600 ring-gray-500/20 dark:bg-white/5 dark:text-gray-300 dark:ring-white/10'"
            data-testid="probe-runtime-status"
          >
            <span class="h-1.5 w-1.5 rounded-full" :class="status.active ? 'bg-emerald-500' : 'bg-gray-400'"></span>
            {{ status.active ? t('channelMonitorV2.probe.statusActive') : t('channelMonitorV2.probe.statusInactive', { reason: inactiveReasonLabel }) }}
          </span>
        </h3>
        <p class="mt-1 text-xs text-gray-500 dark:text-dark-400">
          {{ t('channelMonitorV2.probe.description', { prompt: status?.probe_prompt || 'hi', tokens: status?.max_output_tokens || 1 }) }}
        </p>
      </div>
      <div class="flex items-center gap-2">
        <span v-if="dirty" class="text-xs text-amber-600 dark:text-amber-300">{{ t('channelMonitorV2.probe.unsaved') }}</span>
        <button type="button" class="btn btn-primary btn-sm" :disabled="saving || !dirty || !draft" data-testid="probe-save" @click="save">
          <Icon name="check" size="sm" />
          {{ t('channelMonitorV2.probe.save') }}
        </button>
      </div>
    </div>

    <div v-if="loading" class="px-5 py-8 text-center text-sm text-gray-400"><span class="animate-pulse">{{ t('common.loading') }}</span></div>
    <div v-else-if="!draft" class="px-5 py-6 text-sm text-rose-600 dark:text-rose-300">{{ loadError || t('channelMonitorV2.probe.loadFailed') }}</div>
    <template v-else>
      <div class="divide-y divide-gray-100 dark:divide-dark-700">
        <div class="flex flex-wrap items-center justify-between gap-4 px-5 py-4">
          <div>
            <strong class="text-sm font-semibold text-gray-900 dark:text-white">{{ t('channelMonitorV2.probe.enable') }}</strong>
            <p class="mt-0.5 text-xs text-gray-500 dark:text-dark-400">{{ t('channelMonitorV2.probe.enableHint') }}</p>
          </div>
          <Toggle v-model="draft.enabled" data-testid="probe-enable" />
        </div>

        <div class="flex flex-wrap items-center justify-between gap-4 px-5 py-4">
          <div>
            <strong class="text-sm font-semibold text-gray-900 dark:text-white">{{ t('channelMonitorV2.probe.markResults') }}</strong>
            <p class="mt-0.5 text-xs text-gray-500 dark:text-dark-400">{{ t('channelMonitorV2.probe.markResultsHint') }}</p>
          </div>
          <Toggle v-model="draft.mark_results" data-testid="probe-mark-results" />
        </div>

        <div class="flex flex-wrap items-center justify-between gap-4 px-5 py-4">
          <div>
            <strong class="text-sm font-semibold text-gray-900 dark:text-white">{{ t('channelMonitorV2.probe.interval') }}</strong>
            <p class="mt-0.5 text-xs text-gray-500 dark:text-dark-400">{{ t('channelMonitorV2.probe.intervalHint') }}</p>
          </div>
          <div class="tabs inline-flex w-auto flex-wrap" role="group" :aria-label="t('channelMonitorV2.probe.interval')">
            <button
              v-for="minutes in intervals"
              :key="minutes"
              type="button"
              class="tab"
              :class="draft.interval_minutes === minutes ? 'tab-active' : ''"
              @click="draft.interval_minutes = minutes"
            >
              {{ t('channelMonitorV2.probe.intervalValue', { count: minutes }) }}
            </button>
          </div>
        </div>

        <!-- Probe account -->
        <div class="px-5 py-4">
          <strong class="text-sm font-semibold text-gray-900 dark:text-white">{{ t('channelMonitorV2.probe.probeUser') }}</strong>
          <p class="mt-0.5 text-xs text-gray-500 dark:text-dark-400">
            {{ t('channelMonitorV2.probe.probeUserHint', { prefix: status?.probe_key_name_prefix || '' }) }}
          </p>
          <div class="mt-3 flex flex-wrap items-center gap-3">
            <div v-if="draft.probe_user_id" class="flex items-center gap-2 rounded-xl bg-gray-50 px-3 py-2 text-sm dark:bg-dark-900/60" data-testid="probe-user-selected">
              <Icon name="userCircle" size="sm" class="text-gray-400" />
              <span class="font-medium text-gray-900 dark:text-white">{{ probeUserLabel }}</span>
              <span v-if="probeUser && probeUser.balance != null" class="text-xs text-gray-500">· ${{ Number(probeUser.balance).toFixed(2) }}</span>
              <button type="button" class="ml-1 text-xs text-gray-500 hover:text-rose-600" @click="clearProbeUser">{{ t('channelMonitorV2.probe.probeUserClear') }}</button>
            </div>
            <div class="relative w-full sm:w-72">
              <input
                v-model.trim="userQuery"
                class="input"
                type="search"
                :placeholder="t('channelMonitorV2.probe.probeUserPlaceholder')"
                data-testid="probe-user-search"
                @input="scheduleUserSearch"
                @focus="userResultsOpen = true"
              />
              <div
                v-if="userResultsOpen && userQuery"
                class="absolute left-0 right-0 top-full z-20 mt-1 max-h-64 overflow-y-auto rounded-xl border border-gray-200 bg-white py-1 shadow-lg dark:border-dark-600 dark:bg-dark-800"
              >
                <p v-if="userSearching" class="px-3 py-2 text-xs text-gray-400">{{ t('channelMonitorV2.probe.probeUserSearching') }}</p>
                <p v-else-if="userResults.length === 0" class="px-3 py-2 text-xs text-gray-400">{{ t('channelMonitorV2.probe.probeUserNone') }}</p>
                <button
                  v-for="user in userResults"
                  :key="user.id"
                  type="button"
                  class="flex w-full items-center justify-between gap-3 px-3 py-2 text-left text-sm hover:bg-gray-50 dark:hover:bg-dark-700"
                  @click="selectProbeUser(user)"
                >
                  <span class="min-w-0 truncate text-gray-900 dark:text-white">{{ user.email || user.username }}</span>
                  <span class="shrink-0 text-xs text-gray-400">#{{ user.id }}</span>
                </button>
              </div>
            </div>
          </div>
        </div>

        <!-- Targets -->
        <div class="px-5 py-4">
          <div class="flex flex-wrap items-end justify-between gap-3">
            <div>
              <strong class="text-sm font-semibold text-gray-900 dark:text-white">{{ t('channelMonitorV2.probe.targets') }}</strong>
              <p class="mt-0.5 text-xs text-gray-500 dark:text-dark-400">{{ t('channelMonitorV2.probe.targetsHint') }}</p>
            </div>
            <p class="text-xs text-gray-500 dark:text-dark-400">
              {{ t('channelMonitorV2.probe.estimate', { count: estimatedDaily }) }}
              <template v-if="status?.last_tick_at"> · {{ t('channelMonitorV2.probe.lastTick', { time: formatDateTime(status.last_tick_at) }) }}</template>
            </p>
          </div>

          <div class="mt-3 grid grid-cols-1 gap-2 sm:grid-cols-[minmax(0,14rem)_minmax(0,1fr)_auto]">
            <Select v-model="newTargetGroup" :options="groupOptions" searchable :placeholder="t('channelMonitorV2.probe.selectGroup')" data-testid="probe-target-group" />
            <Select
              v-model="newTargetModel"
              :options="modelOptions"
              searchable
              creatable
              clearable
              :disabled="!newTargetGroup"
              :placeholder="loadingModels ? t('channelMonitorV2.probe.loadingModels') : t('channelMonitorV2.probe.selectModel')"
              data-testid="probe-target-model"
            />
            <button type="button" class="btn btn-secondary" :disabled="!canAddTarget" data-testid="probe-target-add" @click="addTarget">
              <Icon name="plus" size="sm" />
              {{ t('channelMonitorV2.probe.addTarget') }}
            </button>
          </div>
          <p v-if="draft.targets.length >= maxTargets" class="mt-1 text-xs text-amber-600">{{ t('channelMonitorV2.probe.maxTargets', { max: maxTargets }) }}</p>

          <p v-if="draft.targets.length === 0" class="mt-4 rounded-xl border border-dashed border-gray-200 px-4 py-6 text-center text-sm text-gray-400 dark:border-dark-700">
            {{ t('channelMonitorV2.probe.noTargets') }}
          </p>
          <div v-else class="mt-4 overflow-x-auto">
            <table class="w-full min-w-[720px] text-left text-sm">
              <thead class="text-xs text-gray-500 dark:text-dark-400">
                <tr>
                  <th class="py-2 pr-3 font-medium">{{ t('channelMonitorV2.probe.columns.target') }}</th>
                  <th class="py-2 pr-3 font-medium">{{ t('channelMonitorV2.probe.columns.last') }}</th>
                  <th class="py-2 pr-3 font-medium">{{ t('channelMonitorV2.probe.columns.recent') }}</th>
                  <th class="py-2 pr-3 font-medium">{{ t('channelMonitorV2.probe.columns.next') }}</th>
                  <th class="py-2 text-right font-medium">{{ t('channelMonitorV2.probe.columns.actions') }}</th>
                </tr>
              </thead>
              <tbody class="divide-y divide-gray-100 dark:divide-dark-700">
                <tr v-for="target in draft.targets" :key="targetKey(target)" data-testid="probe-target-row">
                  <td class="py-2.5 pr-3">
                    <p class="font-medium text-gray-900 dark:text-white">{{ target.model }}</p>
                    <p class="text-xs text-gray-500 dark:text-dark-400">{{ groupLabel(target.group_id) }}</p>
                  </td>
                  <td class="py-2.5 pr-3">
                    <template v-if="statusFor(target)?.last">
                      <span class="inline-flex items-center rounded px-1.5 py-0.5 text-xs font-medium ring-1 ring-inset" :class="outcomeClass(statusFor(target)!.last!.outcome)">
                        {{ t('channelMonitorV2.probe.outcomes.' + statusFor(target)!.last!.outcome) }}
                      </span>
                      <span class="ml-1.5 text-xs text-gray-500">{{ formatRelative(statusFor(target)!.last!.created_at) }}</span>
                      <p
                        v-if="statusFor(target)!.last!.error_message"
                        class="mt-0.5 max-w-[280px] truncate text-xs text-rose-600 dark:text-rose-300"
                        :title="statusFor(target)!.last!.error_message"
                      >{{ statusFor(target)!.last!.error_message }}</p>
                      <p v-else-if="statusFor(target)!.last!.ttft_ms != null" class="mt-0.5 text-xs text-gray-500">
                        TTFT {{ statusFor(target)!.last!.ttft_ms }} ms
                      </p>
                    </template>
                    <span v-else class="text-xs text-gray-400">{{ t('channelMonitorV2.probe.never') }}</span>
                  </td>
                  <td class="py-2.5 pr-3">
                    <div v-if="statusFor(target)?.recent?.length" class="flex items-center gap-0.5" aria-hidden="true">
                      <span
                        v-for="result in [...statusFor(target)!.recent].reverse()"
                        :key="result.id"
                        class="h-4 w-1.5 rounded-sm"
                        :class="outcomeDotClass(result.outcome)"
                        :title="formatDateTime(result.created_at) + ' · ' + t('channelMonitorV2.probe.outcomes.' + result.outcome)"
                      ></span>
                    </div>
                    <p v-if="statusFor(target)?.summary_24h" class="mt-0.5 text-xs text-gray-500">
                      {{ t('channelMonitorV2.probe.summary', { success: statusFor(target)!.summary_24h!.success, failure: statusFor(target)!.summary_24h!.failure }) }}
                    </p>
                  </td>
                  <td class="py-2.5 pr-3 text-xs text-gray-500">
                    {{ statusFor(target)?.next_due_at ? formatDateTime(statusFor(target)!.next_due_at!) : t('channelMonitorV2.probe.dueNow') }}
                  </td>
                  <td class="py-2.5 text-right">
                    <div class="inline-flex items-center gap-1">
                      <button
                        type="button"
                        class="btn btn-ghost btn-sm"
                        :disabled="dirty || runningTarget !== null || !draft.probe_user_id"
                        :title="dirty ? t('channelMonitorV2.probe.saveBeforeRun') : ''"
                        data-testid="probe-run-now"
                        @click="runNow(target)"
                      >
                        <Icon name="play" size="sm" :class="runningTarget === targetKey(target) ? 'animate-pulse' : ''" />
                        {{ t('channelMonitorV2.probe.runNow') }}
                      </button>
                      <button type="button" class="btn btn-ghost btn-sm text-rose-600" @click="removeTarget(target)">
                        {{ t('channelMonitorV2.probe.removeTarget') }}
                      </button>
                    </div>
                  </td>
                </tr>
              </tbody>
            </table>
          </div>
          <p class="mt-3 text-xs text-gray-500 dark:text-dark-400">{{ t('channelMonitorV2.probe.setupHint') }}</p>
        </div>
      </div>
    </template>
  </div>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import Select, { type SelectOption } from '@/components/common/Select.vue'
import Toggle from '@/components/common/Toggle.vue'
import { adminAPI } from '@/api/admin'
import { useAppStore } from '@/stores/app'
import { extractApiErrorMessage } from '@/utils/apiError'
import { formatDateTime, formatRelativeTime } from '@/utils/format'
import {
  getProbeGroupModels,
  getProbeStatus,
  runProbe,
  updateProbeConfig,
  type MonitorProbeConfig,
  type MonitorProbeOutcome,
  type MonitorProbeStatus,
  type MonitorProbeTarget,
  type MonitorProbeTargetStatus,
} from '@/api/channelMonitorV2'
import type { AdminGroup, AdminUser } from '@/types'

const props = defineProps<{ groups: AdminGroup[] }>()

const { t } = useI18n()
const appStore = useAppStore()

const maxTargets = 50
const loading = ref(true)
const saving = ref(false)
const loadError = ref('')
const status = ref<MonitorProbeStatus | null>(null)
const draft = ref<MonitorProbeConfig | null>(null)
const original = ref('')
const probeUser = ref<AdminUser | null>(null)
const userQuery = ref('')
const userResults = ref<AdminUser[]>([])
const userSearching = ref(false)
const userResultsOpen = ref(false)
const newTargetGroup = ref<number | null>(null)
const newTargetModel = ref<string | null>(null)
const groupModels = ref<string[]>([])
const loadingModels = ref(false)
const runningTarget = ref<string | null>(null)
let userSearchTimer: number | undefined
let userSearchController: AbortController | null = null
let modelRequestVersion = 0

const intervals = computed(() => status.value?.intervals?.length ? status.value.intervals : [5, 10, 15, 30, 60])
const dirty = computed(() => (draft.value ? serialize(draft.value) !== original.value : false))
const estimatedDaily = computed(() => {
  if (!draft.value || !draft.value.interval_minutes) return 0
  return draft.value.targets.length * Math.floor((24 * 60) / draft.value.interval_minutes)
})
const inactiveReasonLabel = computed(() => {
  const reason = status.value?.inactive_reason
  return reason ? t('channelMonitorV2.probe.inactive.' + reason) : ''
})
const probeUserLabel = computed(() => {
  if (probeUser.value) return probeUser.value.email || probeUser.value.username || `#${probeUser.value.id}`
  return draft.value?.probe_user_id ? t('channelMonitorV2.probe.probeUserId', { id: draft.value.probe_user_id }) : ''
})
const groupOptions = computed<SelectOption[]>(() =>
  props.groups.map((group) => ({ value: group.id, label: `${group.name} · ${group.platform} · #${group.id}` })),
)
const modelOptions = computed<SelectOption[]>(() => groupModels.value.map((model) => ({ value: model, label: model })))
const canAddTarget = computed(() => {
  if (!draft.value || !newTargetGroup.value || !newTargetModel.value?.trim()) return false
  if (draft.value.targets.length >= maxTargets) return false
  return !draft.value.targets.some((target) => target.group_id === newTargetGroup.value && target.model === newTargetModel.value?.trim())
})

function serialize(config: MonitorProbeConfig): string {
  return JSON.stringify({
    enabled: config.enabled,
    mark_results: config.mark_results !== false,
    interval_minutes: config.interval_minutes,
    probe_user_id: config.probe_user_id ?? null,
    targets: config.targets.map((target) => [target.group_id, target.model]),
  })
}

function targetKey(target: MonitorProbeTarget): string {
  return `${target.group_id}:${target.model}`
}

function statusFor(target: MonitorProbeTarget): MonitorProbeTargetStatus | undefined {
  return status.value?.targets.find((item) => item.group_id === target.group_id && item.model === target.model)
}

function groupLabel(groupId: number): string {
  const group = props.groups.find((item) => item.id === groupId)
  return group ? `${group.name} · ${group.platform} · #${group.id}` : `#${groupId}`
}

function outcomeClass(outcome: MonitorProbeOutcome): string {
  switch (outcome) {
    case 'ok':
      return 'bg-emerald-50 text-emerald-700 ring-emerald-600/20 dark:bg-emerald-500/10 dark:text-emerald-300 dark:ring-emerald-400/30'
    case 'fail':
      return 'bg-rose-50 text-rose-700 ring-rose-600/20 dark:bg-rose-500/10 dark:text-rose-300 dark:ring-rose-400/30'
    default:
      return 'bg-amber-50 text-amber-800 ring-amber-600/20 dark:bg-amber-500/10 dark:text-amber-300 dark:ring-amber-400/30'
  }
}

function outcomeDotClass(outcome: MonitorProbeOutcome): string {
  if (outcome === 'ok') return 'bg-emerald-500'
  if (outcome === 'fail') return 'bg-rose-500'
  return 'bg-amber-400'
}

function formatRelative(value: string): string {
  try {
    return formatRelativeTime(value)
  } catch {
    return formatDateTime(value)
  }
}

async function load() {
  loading.value = true
  loadError.value = ''
  try {
    const next = await getProbeStatus()
    status.value = next
    draft.value = {
      ...next.config,
      mark_results: next.config.mark_results !== false,
      probe_user_id: next.config.probe_user_id ?? null,
      targets: [...(next.config.targets || [])],
    }
    original.value = serialize(draft.value)
    await loadProbeUser(draft.value.probe_user_id)
  } catch (error) {
    loadError.value = extractApiErrorMessage(error, t('channelMonitorV2.probe.loadFailed'))
  } finally {
    loading.value = false
  }
}

async function refreshStatus() {
  try {
    status.value = await getProbeStatus()
  } catch {
    // Keep the previous status; the next save or reload reports errors.
  }
}

async function loadProbeUser(id: number | null) {
  if (!id) {
    probeUser.value = null
    return
  }
  if (probeUser.value?.id === id) return
  try {
    probeUser.value = await adminAPI.users.getById(id)
  } catch {
    probeUser.value = null
  }
}

function scheduleUserSearch() {
  window.clearTimeout(userSearchTimer)
  userResultsOpen.value = true
  userSearchTimer = window.setTimeout(searchUsers, 300)
}

async function searchUsers() {
  const query = userQuery.value.trim()
  userSearchController?.abort()
  if (!query) {
    userResults.value = []
    return
  }
  const controller = new AbortController()
  userSearchController = controller
  userSearching.value = true
  try {
    const page = await adminAPI.users.list(1, 8, { search: query, status: 'active' }, { signal: controller.signal })
    if (!controller.signal.aborted) userResults.value = page.items || []
  } catch {
    if (!controller.signal.aborted) userResults.value = []
  } finally {
    if (userSearchController === controller) userSearching.value = false
  }
}

function selectProbeUser(user: AdminUser) {
  if (!draft.value) return
  draft.value.probe_user_id = user.id
  probeUser.value = user
  userQuery.value = ''
  userResults.value = []
  userResultsOpen.value = false
}

function clearProbeUser() {
  if (!draft.value) return
  draft.value.probe_user_id = null
  draft.value.enabled = false
  probeUser.value = null
}

watch(newTargetGroup, async (groupId) => {
  newTargetModel.value = null
  groupModels.value = []
  if (!groupId) return
  const version = ++modelRequestVersion
  loadingModels.value = true
  try {
    const models = await getProbeGroupModels(groupId)
    if (version === modelRequestVersion) groupModels.value = models
  } catch {
    if (version === modelRequestVersion) groupModels.value = []
  } finally {
    if (version === modelRequestVersion) loadingModels.value = false
  }
})

function addTarget() {
  if (!draft.value || !canAddTarget.value || !newTargetGroup.value || !newTargetModel.value) return
  draft.value.targets = [...draft.value.targets, { group_id: newTargetGroup.value, model: newTargetModel.value.trim() }]
  newTargetModel.value = null
}

function removeTarget(target: MonitorProbeTarget) {
  if (!draft.value) return
  draft.value.targets = draft.value.targets.filter((item) => targetKey(item) !== targetKey(target))
}

async function save() {
  if (!draft.value) return
  saving.value = true
  try {
    const saved = await updateProbeConfig({ ...draft.value, probe_user_id: draft.value.probe_user_id ?? null })
    draft.value = { ...saved, probe_user_id: saved.probe_user_id ?? null, targets: [...(saved.targets || [])] }
    original.value = serialize(draft.value)
    appStore.showSuccess(t('channelMonitorV2.probe.saved'))
    await refreshStatus()
  } catch (error) {
    appStore.showError(extractApiErrorMessage(error, t('channelMonitorV2.probe.saveFailed')))
  } finally {
    saving.value = false
  }
}

async function runNow(target: MonitorProbeTarget) {
  if (dirty.value) {
    appStore.showWarning(t('channelMonitorV2.probe.saveBeforeRun'))
    return
  }
  runningTarget.value = targetKey(target)
  try {
    const result = await runProbe(target)
    const outcome = t('channelMonitorV2.probe.outcomes.' + result.outcome)
    if (result.outcome === 'ok') appStore.showSuccess(t('channelMonitorV2.probe.runDone', { outcome }))
    else appStore.showWarning(t('channelMonitorV2.probe.runDone', { outcome }) + (result.error_message ? '：' + result.error_message : ''))
    await refreshStatus()
  } catch (error) {
    appStore.showError(extractApiErrorMessage(error, t('channelMonitorV2.probe.runFailed')))
  } finally {
    runningTarget.value = null
  }
}

onMounted(load)
onBeforeUnmount(() => {
  window.clearTimeout(userSearchTimer)
  userSearchController?.abort()
})

defineExpose({ reload: load })
</script>
