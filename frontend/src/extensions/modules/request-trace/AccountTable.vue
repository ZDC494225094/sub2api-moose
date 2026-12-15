<script setup lang="ts">
import { ref, watch } from 'vue'
import Icon from '@/components/icons/Icon.vue'
import { formatDateOnly, formatDateTimeToMinute } from '@/utils/format'
import AccountQuotas from './AccountQuotas.vue'
import AccountStatus from './AccountStatus.vue'
import QuotaMeter from './QuotaMeter.vue'
import type { TraceAccount } from './api'
import { quotaWindows } from './display'

const props = defineProps<{ accounts: TraceAccount[] }>()
const emit = defineEmits<{ trace: [code: string] }>()
const expanded = ref('')

watch(() => props.accounts, rows => {
  if (!rows.some(row => row.code === expanded.value)) expanded.value = ''
})
</script>

<template>
  <div class="pool-container">
    <table class="pool-table" aria-label="Claude 号池">
      <thead>
        <tr>
          <th scope="col">账号<span class="inline-plan"> / 套餐</span></th>
          <th scope="col" class="plan">套餐</th>
          <th scope="col" class="status">状态</th>
          <th v-for="window in quotaWindows" :key="window.key" scope="col" class="quota">{{ window.label }} 已用</th>
          <th scope="col" class="created">创建时间</th>
          <th scope="col" class="action">操作</th>
        </tr>
      </thead>
      <tbody>
        <template v-for="account in accounts" :key="account.code">
          <tr class="account-row" :class="{ expanded: expanded === account.code }">
            <th scope="row">
              <div class="flex min-w-0 items-center gap-1.5">
                <button
                  class="details-toggle" type="button" :aria-expanded="expanded === account.code"
                  :aria-label="`查看 ${account.code} 额度明细`"
                  @click="expanded = expanded === account.code ? '' : account.code"
                >
                  <Icon :name="expanded === account.code ? 'chevronDown' : 'chevronRight'" size="sm" />
                </button>
                <div class="min-w-0">
                  <div v-if="account.name" :title="account.name" class="truncate font-medium">{{ account.name }}</div>
                  <div class="font-mono" :class="account.name ? 'secondary' : 'font-medium'">{{ account.code }}</div>
                  <div class="inline-plan secondary truncate" :title="account.plan">{{ account.plan }}</div>
                </div>
              </div>
            </th>
            <td class="plan"><div class="truncate" :title="account.plan">{{ account.plan || '—' }}</div></td>
            <td class="status">
              <AccountStatus :account="account" />
              <div v-if="account.banned_today" class="secondary">今日停用</div>
              <time class="compact-date secondary" :datetime="account.created_at" :title="`创建于 ${formatDateTimeToMinute(account.created_at)}`">{{ formatDateOnly(account.created_at) }}</time>
            </td>
            <td v-for="window in quotaWindows" :key="window.key" class="quota">
              <QuotaMeter v-if="account[window.key]" :value="account[window.key]" :label="window.label" compact />
              <span v-else class="text-gray-400 dark:text-gray-500" aria-label="暂无额度数据">—</span>
            </td>
            <td class="created">
              <time :datetime="account.created_at" :title="formatDateTimeToMinute(account.created_at)">{{ formatDateOnly(account.created_at) }}</time>
            </td>
            <td class="action">
              <button type="button" class="trace-action" :aria-label="`溯源 ${account.code}`" @click="emit('trace', account.code)">
                溯源<Icon name="arrowRight" size="sm" aria-hidden="true" />
              </button>
            </td>
          </tr>
          <tr v-if="expanded === account.code" class="details-row">
            <td colspan="3">
              <div class="mb-3 flex flex-wrap items-center justify-between gap-1 text-xs text-gray-500 dark:text-gray-400">
                <span>额度已用比例</span><span>创建于 {{ formatDateTimeToMinute(account.created_at) }}</span>
              </div>
              <AccountQuotas :account="account" />
            </td>
          </tr>
        </template>
      </tbody>
    </table>
  </div>
</template>

<style scoped>
.pool-container { container-type: inline-size; }
.pool-table { @apply w-full table-fixed text-left text-sm tabular-nums; }
th, td { @apply border-t border-gray-100 px-3 py-3.5 align-middle dark:border-dark-700; }
th:first-child { @apply pl-5; }
th { @apply font-normal; }
thead th { @apply whitespace-nowrap border-gray-200 bg-gray-50 py-3 text-xs font-medium text-gray-600 dark:border-dark-700 dark:bg-dark-900/60 dark:text-gray-300; }
.account-row { @apply transition-colors hover:bg-gray-50/80 dark:hover:bg-dark-700/40; }
.plan { width: 13%; }
.status { width: 104px; }
.quota { width: 15%; }
.created { @apply w-28 whitespace-nowrap text-xs text-gray-500 dark:text-gray-400; }
.action { @apply w-24 pr-5 text-right; }
.trace-action { @apply inline-flex items-center gap-1 whitespace-nowrap py-1 text-sm font-medium text-primary-700 hover:underline dark:text-primary-400; }
.secondary { @apply mt-0.5 text-xs font-normal text-gray-500 dark:text-gray-400; }
.inline-plan, .compact-date, .details-toggle, .details-row { display: none; }
@container (max-width: 1050px) {
  .plan { display: none; }
  .inline-plan { display: block; }
  span.inline-plan { display: inline; }
  .status { width: 90px; }
  .quota { width: 16%; }
  .action { width: 88px; }
  th, td { @apply px-2; }
}
@container (max-width: 850px) {
  .created { display: none; }
  .quota { width: 17%; }
  .compact-date { display: block; }
}
@container (max-width: 730px) {
  .quota, .compact-date { display: none; }
  .status { width: 86px; }
  .action { @apply pr-4; width: 76px; }
  th:first-child { @apply pl-4; }
  .details-toggle { @apply -ml-2 inline-flex shrink-0 items-center justify-center rounded-lg px-1 py-2 text-gray-500 hover:bg-gray-100 dark:text-gray-300 dark:hover:bg-dark-700; }
  .details-row { display: table-row; }
  .details-row td { @apply p-4; }
  .details-row, .expanded { @apply bg-gray-50 dark:bg-dark-900/50; }
}
@container (max-width: 365px) {
  .status { width: 76px; }
  .action { @apply pr-3; width: 52px; }
  .trace-action svg { display: none; }
  th:first-child { @apply pl-3 text-xs; }
  th, td { @apply px-1; }
}
</style>
