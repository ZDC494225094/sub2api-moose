<script setup lang="ts">
import { computed, defineAsyncComponent, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import AppLayout from '@/components/layout/AppLayout.vue'
import BaseDialog from '@/components/common/BaseDialog.vue'
import Icon from '@/components/icons/Icon.vue'
import { useClipboard } from '@/composables/useClipboard'
import { useExtensionStore } from '@/extensions/store'
import { useAuthStore } from '@/stores/auth'
import { formatDateTime, formatDateTimeToMinute } from '@/utils/format'
import AccountQuotas from './AccountQuotas.vue'
import AccountStatus from './AccountStatus.vue'
import { traceAPI, type Overview, type Records, type TraceRecord } from './api'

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
const tab = ref<'requests' | 'accounts'>('requests')
const search = ref('')
const accountSearch = ref('')
const selected = ref<TraceRecord>()
const page = ref(1)
const accountPage = ref(1)
const loading = ref(false)
const error = ref('')
const forbidden = ref(false)
const requestId = computed(() => typeof route.query.request_id === 'string' ? route.query.request_id : '')
const usageId = computed(() => typeof route.query.usage_id === 'string' ? route.query.usage_id : '')
const accountCode = computed(() => typeof route.query.code === 'string' ? route.query.code : '')
const filtered = computed(() => requestId.value || usageId.value || accountCode.value)
const accounts = computed(() => overview.value?.accounts ?? [])
const byCode = computed(() => new Map(accounts.value.map(a => [a.code, a])))
const selectedAccount = computed(() => byCode.value.get(selected.value?.code || ''))
const selectedState = { candidate: '候选账号', confirmed: '已确认', unlinked: '未关联' }
const number = new Intl.NumberFormat('zh-CN')
const format = (n: number) => number.format(n)
const accountPageSize = 12
const summary = computed(() => [
  { key: 'all', label: '全部账号', dot: 'bg-primary-500', count: accounts.value.length },
  { key: 'available', label: '可用', dot: 'bg-emerald-500', count: accounts.value.filter(a => a.schedulable).length },
  { key: 'limited', label: '受限', dot: 'bg-amber-500', count: accounts.value.filter(a => a.status === 'limited').length },
  { key: 'banned', label: '已停用', dot: 'bg-rose-500', count: accounts.value.filter(a => a.status === 'banned').length },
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
const accountPages = computed(() => Math.max(1, Math.ceil(visibleAccounts.value.length / accountPageSize)))
const pageAccounts = computed(() => visibleAccounts.value.slice((accountPage.value - 1) * accountPageSize, accountPage.value * accountPageSize))
watch([status, accountSearch], () => { accountPage.value = 1 })
watch(accountPages, total => { accountPage.value = Math.min(total, accountPage.value) })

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
      traceAPI.records(props.admin, {
        page: target,
        code: accountCode.value || undefined,
        usage_id: usageId.value || undefined,
        request_id: requestId.value || undefined,
      }),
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

watch([() => props.admin, () => auth.user?.id, canRead, usageId, requestId, accountCode], () => {
  selected.value = undefined
  records.value = undefined
  overview.value = undefined
  search.value = requestId.value
  tab.value = 'requests'
  status.value = 'all'
  accountSearch.value = ''
  page.value = 1
  void load()
}, { immediate: true })

function showAccounts(filter: StatusFilter) {
  tab.value = 'accounts'
  status.value = filter
  accountPage.value = 1
}

function showRecords(query: { code?: string; request_id?: string } = {}) {
  selected.value = undefined
  tab.value = 'requests'
  search.value = query.request_id || ''
  if ((query.code || '') === accountCode.value && search.value === requestId.value && !usageId.value) {
    void load(1)
    return
  }
  void router.push({ path: route.path, query })
}
</script>

<template>
  <AppLayout>
    <div class="space-y-5 text-sm text-gray-900 dark:text-gray-100">
      <TraceSettings v-if="admin && canRead && !forbidden" :key="auth.user?.id" @updated="load(1)" />
      <div v-if="error" role="alert" class="card flex items-center justify-between gap-3 p-5">
        <span>{{ error }}</span><button class="btn btn-secondary" @click="load()">重试</button>
      </div>
      <template v-if="!forbidden">
        <section class="card overflow-hidden">
          <div class="flex flex-wrap items-center justify-between gap-3 px-5 pt-4">
            <div>
              <h2 class="text-base font-semibold">{{ overview?.all_accounts ? '账号概览' : '我的关联账号' }}</h2>
              <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">{{ overview?.accounts_at ? `状态更新于 ${formatDateTime(overview.accounts_at)}` : loading ? '读取中…' : '暂无账号状态' }}</p>
            </div>
            <button class="btn btn-secondary" :disabled="loading" @click="load()"><Icon name="refresh" size="sm" :class="{ 'animate-spin': loading }" />刷新</button>
          </div>
          <div class="grid grid-cols-2 gap-2 p-3 sm:grid-cols-4">
            <button v-for="entry in summary" :key="entry.key" type="button" class="group rounded-xl p-3 text-left transition-colors hover:bg-gray-50 dark:hover:bg-dark-700"
              :class="{ 'bg-primary-50 dark:bg-primary-900/20': tab === 'accounts' && status === entry.key }" @click="showAccounts(entry.key)">
              <span class="flex items-center gap-2 text-xs text-gray-500 dark:text-gray-400"><span class="size-2 rounded-full" :class="entry.dot" />{{ entry.label }}</span>
              <span class="mt-1 flex items-center justify-between text-2xl font-semibold tabular-nums">{{ overview ? format(entry.count) : '—' }}<Icon name="chevronRight" size="sm" class="text-gray-400 group-hover:text-primary-500" /></span>
            </button>
          </div>
        </section>

        <section class="card overflow-hidden">
          <div class="flex flex-wrap items-center justify-between gap-3 border-b border-gray-100 px-4 py-3 dark:border-dark-700 sm:px-5">
            <div class="flex gap-1 rounded-xl bg-gray-100 p-1 dark:bg-dark-900">
              <button class="trace-tab" :aria-pressed="tab === 'requests'" @click="tab = 'requests'">请求记录</button>
              <button class="trace-tab" :aria-pressed="tab === 'accounts'" @click="showAccounts('all')">账号状态</button>
            </div>
            <form v-if="tab === 'requests'" class="flex w-full gap-2 sm:w-auto" @submit.prevent="showRecords(search.trim() ? { request_id: search.trim() } : {})">
              <input v-model="search" class="input min-w-0 sm:w-72" type="search" placeholder="输入本站请求 ID" aria-label="本站请求 ID" maxlength="128" />
              <button class="btn btn-primary shrink-0" :disabled="loading"><Icon name="search" size="sm" />查询</button>
            </form>
            <div v-else class="flex w-full gap-2 sm:w-auto">
              <select v-model="status" class="input w-28 shrink-0" aria-label="账号状态">
                <option v-for="entry in summary" :key="entry.key" :value="entry.key">{{ entry.label }}</option>
              </select>
              <input v-model="accountSearch" class="input min-w-0 sm:w-60" type="search" placeholder="搜索账号或套餐" aria-label="搜索账号或套餐" />
            </div>
          </div>

          <template v-if="tab === 'requests'">
            <div class="flex flex-wrap items-center justify-between gap-2 px-5 py-3 text-xs text-gray-500 dark:text-gray-400">
              <div v-if="filtered" class="flex flex-wrap items-center gap-2">
                <span class="break-all">{{ accountCode ? `账号 ${accountCode}` : usageId ? `用量 #${usageId}` : `请求 ${requestId}` }}</span>
                <button class="trace-link" @click="showRecords()">清除筛选</button>
              </div>
              <span v-else>近 30 天{{ admin ? '' : '我的' }}已关联请求</span>
              <span v-if="overview?.usage_at">记录更新于 {{ formatDateTime(overview.usage_at) }}</span>
            </div>
            <div v-if="records?.items.length" class="overflow-x-auto">
              <table class="trace-table w-full whitespace-nowrap text-left">
                <thead class="bg-gray-50 text-xs text-gray-500 dark:bg-dark-900/50 dark:text-gray-400">
                  <tr><th>时间 / 请求 ID</th><th>模型</th><th>输入 / 输出</th><th>关联账号</th><th>当前状态</th><th><span class="sr-only">详情</span></th></tr>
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
                    <td class="tabular-nums"><span class="compact-label">输入 / 输出 </span>{{ format(row.input) }} <span class="text-gray-400">/</span> {{ format(row.output) }}</td>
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

          <template v-else>
            <div class="flex justify-between px-5 pt-4 text-xs text-gray-500 dark:text-gray-400">
              <span>共 {{ visibleAccounts.length }} 个账号</span><span>额度已用比例</span>
            </div>
            <div v-if="pageAccounts.length" class="grid gap-3 p-4 sm:p-5 md:grid-cols-2 2xl:grid-cols-3">
              <article v-for="a in pageAccounts" :key="a.code" class="flex flex-col gap-4 rounded-xl border border-gray-200 p-4 dark:border-dark-700">
                <div class="flex items-start justify-between gap-2">
                  <div><h3 class="font-mono font-semibold">{{ a.name || a.code }}</h3><div class="trace-secondary">{{ a.name ? `${a.code} · ` : '' }}{{ a.plan }}</div></div>
                  <AccountStatus :account="a" />
                </div>
                <AccountQuotas :account="a" />
                <div class="mt-auto flex flex-wrap items-center justify-between gap-2 text-xs text-gray-500 dark:text-gray-400">
                  <span>{{ a.banned_today ? '今日停用' : `创建于 ${formatDateTimeToMinute(a.created_at)}` }}</span>
                  <button class="trace-link" @click="showRecords({ code: a.code })">{{ admin ? '关联请求' : '我的请求' }} →</button>
                </div>
              </article>
            </div>
            <div v-else role="status" class="py-12 text-center text-gray-500">{{ loading ? '读取中…' : '暂无符合条件的账号' }}</div>
            <div v-if="accountPages > 1" class="trace-pagination">
              <button class="btn btn-secondary" :disabled="accountPage <= 1" @click="accountPage--">上一页</button>
              {{ accountPage }} / {{ accountPages }}
              <button class="btn btn-secondary" :disabled="accountPage >= accountPages" @click="accountPage++">下一页</button>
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
.trace-tab { @apply rounded-lg px-3 py-2 text-sm font-medium text-gray-500 transition-colors dark:text-gray-400; }
.trace-tab[aria-pressed='true'] { @apply bg-white text-primary-700 shadow-sm dark:bg-dark-700 dark:text-primary-400; }
.trace-secondary, dt { @apply mt-1 text-xs text-gray-500 dark:text-gray-400; }
.trace-link { @apply font-medium text-primary-600 hover:underline dark:text-primary-400; }
.trace-pagination { @apply flex items-center justify-end gap-3 border-t border-gray-100 px-5 py-3 text-xs tabular-nums text-gray-500 dark:border-dark-700 dark:text-gray-400; }
th, td { @apply px-5 py-3; }
th { @apply font-medium; }
.compact-label { display: none; }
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
  .compact-label { @apply inline text-xs text-gray-500 dark:text-gray-400; }
}
</style>
