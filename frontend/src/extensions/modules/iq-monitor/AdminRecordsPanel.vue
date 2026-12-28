<script setup lang="ts">
import { computed, onMounted, reactive, ref, watch } from 'vue'
import ConfirmDialog from '@/components/common/ConfirmDialog.vue'
import Pagination from '@/components/common/Pagination.vue'
import { useAppStore } from '@/stores/app'
import ResultDialog from './ResultDialog.vue'
import { iqMonitorAdminAPI, type Kind, type RecordItem, type RecordModel, type RecordStatusFilter } from './api'
import { accountLabel, actionLabels, errorMessage, formatMs, formatTime, formatTokens, resultLabel, statusLabels } from './format'

const appStore = useAppStore()

const filter = reactive<{ kind: '' | Kind; status: RecordStatusFilter; model: string; page: number; pageSize: number }>({
  kind: '', status: '', model: '', page: 1, pageSize: 20,
})
const items = ref<RecordItem[]>([])
const total = ref(0)
const models = ref<RecordModel[]>([])
const loading = ref(false)
const error = ref('')
const selected = ref<Set<number>>(new Set())
const opened = ref<{ id: number; attempt?: number } | null>(null)
// Rows to delete: one row, or the selection.
const pendingDelete = ref<number[] | null>(null)
const deleting = ref(false)

const kindTabs: Array<{ value: '' | Kind; label: string }> = [
  { value: '', label: '全部' },
  { value: 'logic', label: '逻辑测试' },
  { value: 'drawing', label: '画图测试' },
]
const statusOptions: Array<{ value: RecordStatusFilter; label: string }> = [
  { value: '', label: '全部结果' },
  { value: 'degraded', label: '降智账号（含重测通过）' },
  { value: 'passed', label: '通过（含重测通过）' },
  { value: 'unverified', label: statusLabels.unverified },
  { value: 'fail', label: statusLabels.fail },
  { value: 'error', label: statusLabels.error },
  { value: 'interrupted', label: statusLabels.interrupted },
  { value: 'skipped', label: statusLabels.skipped },
  { value: 'running', label: '进行中' },
]

const modelKey = (m: Pick<RecordModel, 'group_id' | 'model'>) => `${m.group_id}\u0000${m.model}`
const selectedModel = computed(() => models.value.find(m => modelKey(m) === filter.model))

// Only finished rows can be deleted; a running round keeps its rows.
const deletable = (r: RecordItem) => r.status !== 'pending' && r.status !== 'running'
const pageDeletable = computed(() => items.value.filter(deletable))
const allChecked = computed(() => pageDeletable.value.length > 0 && pageDeletable.value.every(r => selected.value.has(r.id)))

const statusTone: Record<string, string> = {
  pass: 'bg-emerald-50 text-emerald-700 dark:bg-emerald-900/30 dark:text-emerald-300',
  retry_pass: 'bg-lime-50 text-lime-700 dark:bg-lime-900/30 dark:text-lime-300',
  fail: 'bg-rose-50 text-rose-700 dark:bg-rose-900/30 dark:text-rose-300',
  error: 'bg-amber-50 text-amber-700 dark:bg-amber-900/30 dark:text-amber-300',
  unverified: 'bg-violet-50 text-violet-700 dark:bg-violet-900/30 dark:text-violet-300',
  pending: 'bg-sky-50 text-sky-700 dark:bg-sky-900/30 dark:text-sky-300',
  running: 'bg-sky-50 text-sky-700 dark:bg-sky-900/30 dark:text-sky-300',
}

async function load() {
  loading.value = true
  try {
    const page = await iqMonitorAdminAPI.records({
      kind: filter.kind, status: filter.status, page: filter.page, page_size: filter.pageSize,
      group_id: selectedModel.value?.group_id, model: selectedModel.value?.model,
    })
    // A delete can empty the last page; step back to one that has rows.
    if (!page.items.length && page.total > 0 && filter.page > 1) {
      filter.page = Math.ceil(page.total / filter.pageSize)
      return
    }
    items.value = page.items
    total.value = page.total
    models.value = page.models
    error.value = ''
    const ids = new Set(page.items.map(r => r.id))
    selected.value = new Set([...selected.value].filter(id => ids.has(id)))
  } catch (e) {
    error.value = errorMessage(e, '读取检测记录失败')
  } finally {
    loading.value = false
  }
}

watch(() => [filter.kind, filter.status, filter.model, filter.pageSize], () => {
  selected.value = new Set()
  if (filter.page !== 1) filter.page = 1
  else void load()
})
watch(() => filter.page, () => void load())

function toggle(id: number, on: boolean) {
  const next = new Set(selected.value)
  if (on) next.add(id)
  else next.delete(id)
  selected.value = next
}

function toggleAll(on: boolean) {
  const next = new Set(selected.value)
  for (const r of pageDeletable.value) {
    if (on) next.add(r.id)
    else next.delete(r.id)
  }
  selected.value = next
}

async function confirmDelete() {
  const ids = pendingDelete.value
  if (!ids?.length) return
  deleting.value = true
  try {
    const n = await iqMonitorAdminAPI.deleteRecords(ids)
    appStore.showSuccess(n === ids.length ? `已删除 ${n} 条记录` : `已删除 ${n} 条记录，进行中的记录未删除`)
    const next = new Set(selected.value)
    ids.forEach(id => next.delete(id))
    selected.value = next
    pendingDelete.value = null
    await load()
  } catch (e) {
    appStore.showError(errorMessage(e, '删除失败'))
  } finally {
    deleting.value = false
  }
}

onMounted(load)
</script>

<template>
  <section class="card">
    <header class="flex flex-wrap items-start justify-between gap-3 border-b border-gray-100 p-5 dark:border-dark-700">
      <div class="min-w-0">
        <h2 class="text-base font-semibold text-gray-900 dark:text-white">检测记录</h2>
        <p class="mt-1 text-sm text-gray-500 dark:text-dark-400">每个目标每次测试一条，成功和失败都在这里。删除后不再计入通过率；正在进行的记录不能删除。</p>
      </div>
      <div class="flex shrink-0 items-center gap-2">
        <button type="button" class="btn btn-secondary btn-sm" :disabled="loading" @click="load">{{ loading ? '刷新中…' : '刷新' }}</button>
        <button type="button" class="btn btn-danger btn-sm" :disabled="!selected.size" @click="pendingDelete = [...selected]">
          删除所选{{ selected.size ? `（${selected.size}）` : '' }}
        </button>
      </div>
    </header>

    <div class="flex flex-wrap items-end gap-3 px-5 pt-4">
      <div class="tabs inline-flex" role="tablist" aria-label="测试类型">
        <button
          v-for="t in kindTabs"
          :key="t.value"
          type="button"
          role="tab"
          class="tab"
          :class="{ 'tab-active': filter.kind === t.value }"
          :aria-selected="filter.kind === t.value"
          @click="filter.kind = t.value"
        >
          {{ t.label }}
        </button>
      </div>
      <label class="w-56">
        <span class="sr-only">结果</span>
        <select v-model="filter.status" class="input" aria-label="按结果筛选">
          <option v-for="o in statusOptions" :key="o.value" :value="o.value">{{ o.label }}</option>
        </select>
      </label>
      <label class="min-w-[220px] flex-1 sm:max-w-sm">
        <span class="sr-only">模型</span>
        <select v-model="filter.model" class="input" aria-label="按模型筛选">
          <option value="">全部模型</option>
          <option v-for="m in models" :key="modelKey(m)" :value="modelKey(m)">{{ m.group_name || `#${m.group_id}` }} / {{ m.display_name || m.model }}</option>
        </select>
      </label>
      <span class="ml-auto pb-2 text-xs tabular-nums text-gray-400">共 {{ total }} 条</span>
    </div>

    <p v-if="error" role="alert" class="mx-5 mt-4 rounded-xl bg-red-50 px-4 py-3 text-sm text-red-700 dark:bg-red-950/30 dark:text-red-300">{{ error }}</p>

    <div class="mt-3 overflow-x-auto" :class="loading ? 'opacity-60' : ''">
      <table class="w-full min-w-[960px] text-sm">
        <thead class="border-y border-gray-100 bg-gray-50/60 text-left text-xs text-gray-500 dark:border-dark-700 dark:bg-dark-800/40 dark:text-dark-400">
          <tr>
            <th class="w-10 py-2.5 pl-5">
              <input type="checkbox" class="h-4 w-4 rounded" :checked="allChecked" :disabled="!pageDeletable.length" aria-label="全选本页" @change="toggleAll(($event.target as HTMLInputElement).checked)" />
            </th>
            <th class="px-3 py-2.5 font-medium">时间</th>
            <th class="px-3 py-2.5 font-medium">类型</th>
            <th class="px-3 py-2.5 font-medium">模型 / 分组</th>
            <th class="px-3 py-2.5 font-medium">题目 / 主题</th>
            <th class="px-3 py-2.5 font-medium">结果</th>
            <th class="px-3 py-2.5 text-right font-medium">请求</th>
            <th class="px-3 py-2.5 text-right font-medium">耗时</th>
            <th class="px-3 py-2.5 text-right font-medium">输出</th>
            <th class="py-2.5 pl-3 pr-5 text-right font-medium">操作</th>
          </tr>
        </thead>
        <tbody class="divide-y divide-gray-100 dark:divide-dark-700">
          <tr v-for="r in items" :key="r.id" class="align-top hover:bg-gray-50/60 dark:hover:bg-dark-800/40" :class="selected.has(r.id) ? 'bg-primary-50/40 dark:bg-primary-900/10' : ''">
            <td class="py-3 pl-5">
              <input type="checkbox" class="h-4 w-4 rounded" :checked="selected.has(r.id)" :disabled="!deletable(r)" :aria-label="`选择记录 ${r.id}`" @change="toggle(r.id, ($event.target as HTMLInputElement).checked)" />
            </td>
            <td class="whitespace-nowrap px-3 py-3 text-xs tabular-nums text-gray-500 dark:text-dark-400">
              {{ formatTime(r.created_at) }}
              <span class="block text-gray-400">第 {{ r.round_id }} 轮 · {{ r.trigger === 'manual' ? '手动' : '定时' }}</span>
            </td>
            <td class="whitespace-nowrap px-3 py-3 text-xs text-gray-600 dark:text-dark-300">{{ r.kind === 'logic' ? '逻辑' : '画图' }}</td>
            <td class="max-w-[200px] px-3 py-3">
              <p class="truncate font-medium text-gray-900 dark:text-white" :title="r.model">{{ r.display_name || r.model }}</p>
              <p class="truncate text-xs text-gray-500 dark:text-dark-400">{{ r.group_name || '—' }}<template v-if="r.reasoning_effort"> · {{ r.reasoning_effort }}</template></p>
            </td>
            <td class="max-w-[260px] px-3 py-3 text-xs text-gray-600 dark:text-dark-300">
              <p class="line-clamp-2 break-words" :title="r.material">{{ r.material || '—' }}</p>
            </td>
            <td class="max-w-[260px] px-3 py-3">
              <span class="inline-block whitespace-nowrap rounded-full px-2 py-0.5 text-xs" :class="statusTone[r.status] ?? 'bg-gray-100 text-gray-600 dark:bg-dark-700 dark:text-dark-300'">{{ resultLabel(r.kind, r.status) }}</span>
              <p v-if="r.reason" class="mt-1 line-clamp-2 break-words text-xs text-gray-500 dark:text-dark-400" :title="r.reason">{{ r.reason }}</p>
              <div v-for="check in r.drawing_checks?.filter(c => c.verdict === 'degraded' || c.verdict === 'unverified')" :key="check.attempt" class="mt-1 text-xs">
                <button v-if="check.verdict === 'degraded'" type="button" class="break-all text-left font-medium text-rose-700 hover:underline dark:text-rose-300"
                  @click="opened = { id: r.id, attempt: check.attempt }">
                  降智 · {{ accountLabel(check) }}<template v-if="check.action"> · {{ actionLabels[check.action] }}</template>
                </button>
                <p class="line-clamp-2 break-words text-gray-500 dark:text-dark-400" :title="check.reason">{{ check.reason }}</p>
              </div>
            </td>
            <td class="whitespace-nowrap px-3 py-3 text-right text-xs tabular-nums text-gray-600 dark:text-dark-300">{{ r.request_count }}<template v-if="r.attempts > 1"> · {{ r.kind === 'drawing' ? '画' : '答' }} {{ r.attempts }} 次</template></td>
            <td class="whitespace-nowrap px-3 py-3 text-right text-xs tabular-nums text-gray-600 dark:text-dark-300">{{ formatMs(r.total_ms) }}</td>
            <td class="whitespace-nowrap px-3 py-3 text-right text-xs tabular-nums text-gray-600 dark:text-dark-300">{{ formatTokens(r.output_tokens) }}</td>
            <td class="whitespace-nowrap py-3 pl-3 pr-5 text-right">
              <button type="button" class="btn btn-secondary btn-sm" @click="opened = { id: r.id, attempt: filter.status === 'degraded' ? 1 : undefined }">详情</button>
              <button type="button" class="btn btn-secondary btn-sm ml-1.5 text-rose-600" :disabled="!deletable(r)" @click="pendingDelete = [r.id]">删除</button>
            </td>
          </tr>
        </tbody>
      </table>
      <p v-if="!items.length && !loading" class="px-5 py-10 text-center text-sm text-gray-500 dark:text-dark-400">没有符合条件的记录。</p>
    </div>

    <div v-if="total > 0" class="border-t border-gray-100 px-5 py-3 dark:border-dark-700">
      <Pagination v-model:page="filter.page" v-model:page-size="filter.pageSize" :total="total" />
    </div>

    <ConfirmDialog
      :show="!!pendingDelete"
      :title="pendingDelete && pendingDelete.length > 1 ? `删除所选的 ${pendingDelete.length} 条记录？` : '删除这条记录？'"
      message="记录和模型回复会一起删除，无法恢复，并且不再计入通过率。"
      :confirm-text="deleting ? '删除中…' : '删除'"
      danger
      @confirm="confirmDelete"
      @cancel="pendingDelete = null"
    />
    <ResultDialog :result-id="opened?.id ?? null" :initial-attempt="opened?.attempt" admin @close="opened = null" />
  </section>
</template>
