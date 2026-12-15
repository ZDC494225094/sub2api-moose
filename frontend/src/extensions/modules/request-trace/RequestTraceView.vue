<script setup lang="ts">
import { computed, defineAsyncComponent, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import UsageTokenCell from '@/components/admin/usage/UsageTokenCell.vue'
import AppLayout from '@/components/layout/AppLayout.vue'
import BaseDialog from '@/components/common/BaseDialog.vue'
import Pagination from '@/components/common/Pagination.vue'
import Icon from '@/components/icons/Icon.vue'
import { useClipboard } from '@/composables/useClipboard'
import { getPersistedPageSize } from '@/composables/usePersistedPageSize'
import { useExtensionStore } from '@/extensions/store'
import { useAuthStore } from '@/stores/auth'
import { formatDateTime, formatDateTimeToMinute } from '@/utils/format'
import AccountQuotas from './AccountQuotas.vue'
import AccountStatus from './AccountStatus.vue'
import AccountTable from './AccountTable.vue'
import { traceAPI, type Overview, type Records, type TraceRecord } from './api'
import { requestTraceTitle } from './display'

const TraceSettings = defineAsyncComponent(() => import('./TraceSettings.vue'))
const props = withDefaults(defineProps<{ admin?: boolean }>(), { admin: false })
const route = useRoute()
const router = useRouter()
const auth = useAuthStore()
const extensions = useExtensionStore()
const canRead = computed(() => !!auth.user?.id && (!props.admin || auth.isAdmin) && extensions.flags['request-trace'] !== false)
const { copyToClipboard } = useClipboard()
const overview = ref<Overview>()
const records = ref<Records>()
const search = ref('')
const accountSearch = ref('')
const selected = ref<TraceRecord>()
const page = ref(1)
const accountPage = ref(1)
const accountPageSize = ref(getPersistedPageSize())
const loading = ref(false)
const error = ref('')
const forbidden = ref(false)
const requestId = computed(() => typeof route.query.request_id === 'string' ? route.query.request_id : '')
const usageId = computed(() => typeof route.query.usage_id === 'string' ? route.query.usage_id : '')
const accountCode = computed(() => typeof route.query.code === 'string' ? route.query.code : '')
const filtered = computed(() => requestId.value || usageId.value || accountCode.value)
const tab = computed(() => filtered.value || route.query.tab === 'requests' ? 'requests' : 'accounts')
const updatedAt = computed(() => tab.value === 'accounts' ? overview.value?.accounts_at : overview.value?.usage_at)
const accounts = computed(() => overview.value?.accounts ?? [])
const byCode = computed(() => new Map(accounts.value.map(a => [a.code, a])))
const selectedAccount = computed(() => byCode.value.get(selected.value?.code || ''))
const selectedState = { candidate: '候选账号', confirmed: '已确认', unlinked: '未关联' }
const number = new Intl.NumberFormat('zh-CN')
const format = (n: number) => number.format(n)
const summary = computed(() => [
  { key: 'all', label: overview.value?.all_accounts === false ? '关联账号' : '全部账号', icon: 'users', count: accounts.value.length },
  { key: 'available', label: '可用', icon: 'checkCircle', count: accounts.value.filter(a => a.schedulable).length },
  { key: 'limited', label: '受限', icon: 'clock', count: accounts.value.filter(a => a.status === 'limited').length },
  { key: 'banned', label: '已停用', icon: 'ban', count: accounts.value.filter(a => a.status === 'banned').length },
] as const)
type StatusFilter = typeof summary.value[number]['key']
const status = ref<StatusFilter>('all')
const visibleAccounts = computed(() => {
  const q = accountSearch.value.trim().toLowerCase()
  return accounts.value.filter(a => {
    if (status.value === 'available' && !a.schedulable) return false
    if (status.value !== 'available' && status.value !== 'all' && a.status !== status.value) return false
    return `${a.name || ''} ${a.code} ${a.plan}`.toLowerCase().includes(q)
  }).sort((a, b) => Number(b.schedulable) - Number(a.schedulable) || Number(a.status === 'banned') - Number(b.status === 'banned'))
})

const pageAccounts = computed(() => {
  const start = (accountPage.value - 1) * accountPageSize.value
  return visibleAccounts.value.slice(start, start + accountPageSize.value)
})
watch([status, accountSearch, accountPageSize], () => { accountPage.value = 1 })
watch(visibleAccounts, rows => {
  const pages = Math.max(1, Math.ceil(rows.length / accountPageSize.value))
  accountPage.value = Math.min(accountPage.value, pages)
})

let revision = 0
function denyAccess() {
  forbidden.value = true
  overview.value = undefined
  records.value = undefined
  selected.value = undefined
  error.value = '请求追踪暂未开放'
}

async function load(target = page.value, includeAccounts = true) {
  const seq = ++revision
  if (!canRead.value) {
    loading.value = false
    denyAccess()
    return
  }
  loading.value = true
  error.value = ''
  try {
    const [nextOverview, nextRecords] = await Promise.all([
      includeAccounts ? traceAPI.accounts(props.admin) : overview.value,
      tab.value === 'requests' ? traceAPI.records(props.admin, {
        page: target,
        code: accountCode.value || undefined,
        usage_id: usageId.value || undefined,
        request_id: requestId.value || undefined,
      }) : undefined,
    ])
    if (seq !== revision) return
    forbidden.value = false
    overview.value = nextOverview
    records.value = nextRecords
    page.value = target
  } catch (e) {
    if (seq !== revision) return
    const status = (e as { status?: number })?.status
    if (status === 401 || status === 403) denyAccess()
    else error.value = '读取追踪数据失败，请重试'
  } finally {
    if (seq === revision) loading.value = false
  }
}

const accessScope = [() => props.admin, () => auth.user?.id, canRead] as const
watch(accessScope, () => {
  overview.value = undefined
  status.value = 'all'
  accountSearch.value = ''
})

watch([...accessScope, tab, usageId, requestId, accountCode], () => {
  selected.value = undefined
  records.value = undefined
  search.value = requestId.value
  page.value = 1
  void load()
}, { immediate: true })

function showAccounts(filter = status.value) {
  status.value = filter
  if (tab.value !== 'accounts') void router.push({ path: route.path })
}

function showRecords(query: { code?: string; request_id?: string } = {}) {
  selected.value = undefined
  search.value = query.request_id || ''
  if (tab.value === 'requests' && (query.code || '') === accountCode.value && search.value === requestId.value && !usageId.value) {
    void load(1)
    return
  }
  void router.push({ path: route.path, query: query.code || query.request_id ? query : { tab: 'requests' } })
}
</script>

<template>
  <AppLayout>
    <div class="space-y-4 text-sm text-gray-900 dark:text-gray-100">
      <h1 class="text-lg font-semibold lg:hidden">{{ requestTraceTitle }}</h1>
      <div v-if="error" role="alert" class="card flex items-center justify-between gap-3 p-5">
        <span>{{ error }}</span><button class="btn btn-secondary" @click="load()">重试</button>
      </div>
      <template v-if="!forbidden">
        <section aria-label="账号状态筛选" class="grid grid-cols-2 gap-3 sm:grid-cols-4 xl:gap-4">
          <button
            v-for="entry in summary" :key="entry.key" type="button"
            class="summary-card" :data-status="entry.key"
            :aria-pressed="tab === 'accounts' && status === entry.key"
            @click="showAccounts(entry.key)"
          >
            <span>
              <span class="block text-xs font-medium text-gray-600 dark:text-gray-300 sm:text-sm">{{ entry.label }}</span>
              <span class="mt-1.5 block text-2xl font-semibold leading-none tracking-tight tabular-nums xl:text-3xl">
                {{ overview ? format(entry.count) : '—' }}
              </span>
            </span>
            <span class="summary-icon"><Icon :name="entry.icon" aria-hidden="true" /></span>
          </button>
        </section>

        <TraceSettings v-if="admin && canRead" :key="auth.user?.id" @updated="load(1)" />

        <section class="card overflow-hidden border-gray-200 dark:border-dark-600" :aria-busy="loading">
          <div class="flex items-center justify-between gap-2 border-b border-gray-200 px-4 dark:border-dark-700 sm:px-5">
            <div class="flex gap-5 sm:gap-7" role="group" aria-label="切换视图">
              <button class="trace-tab" :aria-pressed="tab === 'accounts'" @click="showAccounts()">
                <Icon name="database" size="sm" />号池列表
              </button>
              <button class="trace-tab" :aria-pressed="tab === 'requests'" @click="showRecords()">
                <Icon name="link" size="sm" />请求溯源
              </button>
            </div>
            <div class="flex items-center gap-3 text-xs text-gray-500 dark:text-gray-400">
              <span v-if="updatedAt" class="hidden items-center gap-1.5 tabular-nums sm:flex">
                <Icon name="clock" size="sm" />更新于 {{ formatDateTime(updatedAt) }}
              </span>
              <button class="btn btn-secondary btn-sm h-8" aria-label="刷新" :disabled="loading" @click="load()">
                <Icon name="refresh" size="sm" :class="{ 'animate-spin': loading }" /><span class="hidden sm:inline">刷新</span>
              </button>
            </div>
          </div>
          <div v-if="updatedAt" class="px-4 pt-3 text-xs tabular-nums text-gray-500 dark:text-gray-400 sm:hidden">
            更新于 {{ formatDateTime(updatedAt) }}
          </div>

          <template v-if="tab === 'accounts'">
            <div class="flex flex-wrap items-center justify-between gap-3 px-4 py-3.5 sm:px-5">
              <label class="relative min-w-0 flex-1 sm:max-w-xs">
                <Icon name="search" size="sm" class="pointer-events-none absolute left-3 top-1/2 -translate-y-1/2 text-gray-400" />
                <input v-model="accountSearch" class="input h-9 rounded-lg pl-9" type="search" placeholder="搜索账号或套餐" aria-label="搜索账号或套餐" />
              </label>
              <span v-if="overview" class="text-xs text-gray-500 dark:text-gray-400" aria-live="polite">
                共 <b class="font-semibold tabular-nums text-gray-700 dark:text-gray-200">{{ format(visibleAccounts.length) }}</b> 个账号
              </span>
            </div>
            <AccountTable v-if="pageAccounts.length" :accounts="pageAccounts" @trace="showRecords({ code: $event })" />
            <div v-else role="status" class="border-t border-gray-100 py-14 text-center text-gray-500 dark:border-dark-700 dark:text-gray-400">
              <Icon name="inbox" size="xl" class="mx-auto mb-3 text-gray-400" />
              <template v-if="loading">正在读取号池…</template>
              <template v-else-if="status !== 'all' || accountSearch">
                暂无符合条件的账号
                <button class="trace-link ml-2" @click="accountSearch = ''; showAccounts('all')">清除筛选</button>
              </template>
              <template v-else>{{ overview?.all_accounts === false ? '暂无关联账号' : '暂无账号状态' }}</template>
            </div>
            <Pagination
              v-if="visibleAccounts.length > accountPageSize"
              v-model:page="accountPage" v-model:page-size="accountPageSize" :total="visibleAccounts.length"
            />
          </template>

          <template v-else>
            <div class="flex flex-wrap items-center justify-between gap-3 px-4 py-3.5 text-xs text-gray-500 dark:text-gray-400 sm:px-5">
              <form class="flex w-full gap-2 sm:w-auto" @submit.prevent="showRecords(search.trim() ? { request_id: search.trim() } : {})">
                <input v-model="search" class="input h-9 min-w-0 rounded-lg sm:w-64" type="search" placeholder="输入本站请求 ID" aria-label="本站请求 ID" maxlength="128" />
                <button class="btn btn-primary btn-sm h-9 shrink-0" :disabled="loading"><Icon name="search" size="sm" />查询</button>
              </form>
              <div v-if="filtered" class="flex min-w-0 flex-wrap items-center gap-2">
                <span class="break-all">{{ accountCode ? `账号 ${accountCode}` : usageId ? `用量 #${usageId}` : `请求 ${requestId}` }}</span>
                <button class="trace-link" @click="showRecords()">清除筛选</button>
              </div>
              <span v-else>近 30 天{{ admin ? '' : '我的' }}已关联请求</span>
            </div>
            <div v-if="records?.items.length" class="overflow-x-auto">
              <table class="trace-table w-full whitespace-nowrap text-left">
                <thead class="bg-gray-50 text-xs text-gray-500 dark:bg-dark-900/50 dark:text-gray-400">
                  <tr><th>时间 / 请求 ID</th><th>模型</th><th>Token</th><th>关联账号</th><th>当前状态</th><th><span class="sr-only">详情</span></th></tr>
                </thead>
                <tbody class="divide-y divide-gray-100 dark:divide-dark-700">
                  <tr v-for="row in records.items" :key="row.id" class="hover:bg-gray-50 dark:hover:bg-dark-700/50">
                    <td>
                      <div class="tabular-nums">{{ formatDateTime(row.created_at) }}</div>
                      <button class="mt-1 flex items-center gap-1 text-xs text-gray-500 hover:text-primary-600 dark:text-gray-400" :title="row.request_id" aria-label="复制请求 ID" @click="copyToClipboard(row.request_id)">
                        <span class="max-w-40 truncate font-mono">{{ row.request_id }}</span><Icon name="copy" size="xs" />
                      </button>
                    </td>
                    <td>{{ row.model }}<div class="trace-secondary">{{ row.stream ? '流式' : '非流式' }}{{ row.user_id ? ` · 用户 #${row.user_id}` : '' }}</div></td>
                    <td class="tabular-nums">
                      <UsageTokenCell :usage="{
                        input_tokens: row.input,
                        output_tokens: row.output,
                        cache_creation_tokens: row.cache_write,
                        cache_read_tokens: row.cache_read,
                      }" />
                    </td>
                    <td>
                      <button v-if="row.code" class="trace-link font-mono" @click="selected = row">{{ row.name || row.code }}</button>
                      <div :class="row.code ? 'trace-secondary' : 'text-gray-400'">{{ selectedState[row.state] }}</div>
                    </td>
                    <td><AccountStatus v-if="row.code" :account="byCode.get(row.code)" /><span v-else>—</span></td>
                    <td><button class="trace-link" @click="selected = row">详情</button></td>
                  </tr>
                </tbody>
              </table>
            </div>
            <div v-else class="py-14 text-center text-gray-500 dark:text-gray-400" role="status">
              <Icon name="inbox" size="xl" class="mx-auto mb-3 text-gray-400" />
              {{ loading ? '正在读取请求…' : filtered ? '没有符合条件的请求' : '暂无关联请求' }}
              <p v-if="!filtered && !loading" class="mt-2 text-xs">可从<router-link :to="admin ? '/admin/usage' : '/usage'" class="trace-link">用量明细</router-link>选择一条请求查看关联结果。</p>
            </div>
            <div v-if="page > 1 || records?.has_more" class="trace-pagination">
              <button class="btn btn-secondary" :disabled="loading || page === 1" @click="load(page - 1, false)">上一页</button>
              第 {{ page }} 页
              <button class="btn btn-secondary" :disabled="loading || !records?.has_more" @click="load(page + 1, false)">下一页</button>
            </div>
          </template>
        </section>
      </template>

      <BaseDialog :show="!!selected" title="请求详情" @close="selected = undefined">
        <div v-if="selected" class="space-y-5">
          <div>
            <div class="flex items-center justify-between gap-2"><b>{{ selected.model }}</b><span class="text-xs text-gray-500">{{ formatDateTime(selected.created_at) }}</span></div>
            <button class="mt-2 flex items-center gap-2 break-all text-left font-mono text-xs text-gray-500 dark:text-gray-400" @click="copyToClipboard(selected.request_id)">{{ selected.request_id }}<Icon name="copy" size="xs" /></button>
          </div>
          <dl class="grid grid-cols-2 gap-3 rounded-xl bg-gray-50 p-4 tabular-nums dark:bg-dark-900">
            <div><dt>输入</dt><dd>{{ format(selected.input) }}</dd></div><div><dt>输出</dt><dd>{{ format(selected.output) }}</dd></div>
            <div><dt>缓存写入</dt><dd>{{ format(selected.cache_write) }}</dd></div><div><dt>缓存读取</dt><dd>{{ format(selected.cache_read) }}</dd></div>
          </dl>
          <template v-if="selected.code">
            <div>
              <div class="flex flex-wrap items-center gap-2">
                <span>{{ selectedState[selected.state] }}</span><b class="font-mono">{{ selected.code }}</b><span v-if="selected.name">{{ selected.name }}</span>
                <AccountStatus :account="selectedAccount" />
              </div>
              <p v-if="selected.state === 'candidate'" class="mt-2 text-xs text-amber-600 dark:text-amber-400">此请求仅有候选账号记录，实际执行账号待确认。</p>
            </div>
            <template v-if="selectedAccount">
              <p class="trace-secondary">{{ selectedAccount.plan }} · 额度已用比例 · {{ formatDateTimeToMinute(selectedAccount.sampled_at) }}</p>
              <AccountQuotas :account="selectedAccount" />
            </template>
            <button class="btn btn-primary w-full" @click="showRecords({ code: selected.code })">查看该账号的关联请求</button>
          </template>
          <p v-else class="text-gray-500 dark:text-gray-400">未关联。新请求可能仍在同步，缺少追踪标识的请求无法回溯。</p>
        </div>
      </BaseDialog>
    </div>
  </AppLayout>
</template>

<style scoped>
.summary-card {
  @apply flex min-w-0 items-center justify-between gap-2 rounded-2xl border border-gray-200 bg-white px-4 py-3.5 text-left shadow-sm transition-colors;
  @apply dark:border-dark-600 dark:bg-dark-800 xl:p-5;
  @apply hover:border-gray-400 focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary-500 dark:hover:border-dark-400;
}
.summary-icon { @apply flex size-9 shrink-0 items-center justify-center rounded-xl bg-primary-50 text-primary-700 dark:bg-primary-900/40 dark:text-primary-300 xl:size-11; }
.summary-card[data-status='available'] .summary-icon { @apply bg-emerald-50 text-emerald-600 dark:bg-emerald-900/40 dark:text-emerald-400; }
.summary-card[data-status='limited'] .summary-icon { @apply bg-amber-50 text-amber-600 dark:bg-amber-900/40 dark:text-amber-400; }
.summary-card[data-status='banned'] .summary-icon { @apply bg-rose-50 text-rose-600 dark:bg-rose-900/40 dark:text-rose-400; }
.summary-card[aria-pressed='true'] { @apply border-primary-500 ring-1 ring-inset ring-primary-500 dark:border-primary-400 dark:ring-primary-400; }
.trace-tab { @apply -mb-px flex items-center gap-1.5 whitespace-nowrap border-b-2 border-transparent py-4 text-sm font-medium text-gray-500 transition-colors hover:text-gray-900 dark:text-gray-400 dark:hover:text-white; }
.trace-tab[aria-pressed='true'] { @apply border-primary-600 text-primary-700 dark:border-primary-400 dark:text-primary-400; }
@media (max-width: 365px) {
  .summary-card { @apply px-3; }
  .summary-icon { @apply size-7 rounded-lg; }
  .trace-tab svg { display: none; }
}
.trace-secondary, dt { @apply mt-1 text-xs text-gray-500 dark:text-gray-400; }
.trace-link { @apply font-medium text-primary-600 hover:underline dark:text-primary-400; }
.trace-pagination { @apply flex items-center justify-end gap-3 border-t border-gray-100 px-5 py-3 text-xs tabular-nums text-gray-500 dark:border-dark-700 dark:text-gray-400; }
th, td { @apply px-5 py-3; }
th { @apply font-medium; }
@media (max-width: 900px), (min-width: 1024px) and (max-width: 1199px) {
  .trace-table, tbody { display: block; }
  thead { @apply sr-only; }
  tbody tr {
    @apply grid gap-2 px-4 py-4;
    grid-template-columns: minmax(0, 1fr) auto;
    grid-template-areas: 'time account' 'model status' 'tokens detail';
  }
  td { padding: 0; white-space: normal; overflow-wrap: anywhere; }
  td:nth-child(1) { grid-area: time; }
  td:nth-child(2) { grid-area: model; }
  td:nth-child(3) { grid-area: tokens; }
  td:nth-child(4) { grid-area: account; }
  td:nth-child(5) { grid-area: status; }
  td:nth-child(6) { grid-area: detail; }
  td:nth-child(n+4) { text-align: right; }
}
</style>
