<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import ConfirmDialog from '@/components/common/ConfirmDialog.vue'
import { useAppStore } from '@/stores/app'
import ResultDialog from './ResultDialog.vue'
import { iqMonitorAdminAPI, type ConfigView, type Estimate, type GroupPause, type Options, type Result, type RuntimeStatus, type Target, type TriggerScope } from './api'
import { accountLabel, actionLabels, errorMessage, formatTime, formatTokens, formatUSD, resultLabel, statusLabels } from './format'

const props = defineProps<{ config: ConfigView; options: Options | null }>()
const emit = defineEmits<{ goto: [tab: 'targets' | 'logic' | 'drawing' | 'settings'] }>()

const appStore = useAppStore()
const status = ref<RuntimeStatus | null>(null)
const estimate = ref<Estimate | null>(null)
const targets = ref<Target[]>([])
const problems = ref<Result[]>([])
const opened = ref<{ id: number; attempt?: number } | null>(null)
const pauseList = ref<HTMLDetailsElement | null>(null)
const groupPauses = ref<GroupPause[]>([])
const loadingPauses = ref(false)
const resuming = ref(false)
const pauseError = ref('')
const error = ref('')
const triggering = ref<TriggerScope | null>(null)
const clearKey = ref('')
const confirmClear = ref<'one' | 'all' | null>(null)
const clearing = ref(false)
let timer: ReturnType<typeof setTimeout> | undefined
let disposed = false

const groupName = (id: number) => props.options?.groups.find(g => g.id === id)?.name ?? `#${id}`
const degraded = computed(() => (status.value?.recent_degraded ?? []).flatMap(record =>
  (record.drawing_checks ?? []).filter(c => c.verdict === 'degraded').map(check => ({ record, check })),
))

// History is kept per group and model, so one entry clears every effort level.
const clearChoices = computed(() => {
  const seen = new Map<string, { group_id: number; model: string; label: string }>()
  for (const t of targets.value) {
    const key = `${t.group_id}\u0000${t.model}`
    if (!seen.has(key)) seen.set(key, { group_id: t.group_id, model: t.model, label: `${groupName(t.group_id)} / ${t.model}` })
  }
  return [...seen.entries()].map(([key, v]) => ({ key, ...v }))
})
const clearTarget = computed(() => clearChoices.value.find(c => c.key === clearKey.value))

const setupProblems = computed(() => {
  const out: Array<{ text: string; tab: 'targets' | 'logic' | 'drawing' | 'settings' }> = []
  if (!props.config.probe_user_id) out.push({ text: '还没有选择探测账号', tab: 'settings' })
  if (!props.config.logic.enabled && !props.config.drawing.enabled) out.push({ text: '逻辑测试和画图测试都已关闭，不会运行', tab: 'logic' })
  const drawing = props.config.drawing
  const review = props.config.submissions
  const hasJudge = drawing.judge_api_key_id ? drawing.judge_model?.trim() : review.review_api_key_id && review.review_model.trim()
  if (drawing.enabled && !hasJudge) {
    out.push({ text: '尚未配置视觉判图模型，画作无法判为通过', tab: 'drawing' })
  }
  if (!targets.value.some(t => t.enabled)) out.push({ text: '没有启用的监测目标', tab: 'targets' })
  return out
})

async function loadStatus() {
  clearTimeout(timer)
  try {
    const [st, pr] = await Promise.all([iqMonitorAdminAPI.status(), iqMonitorAdminAPI.problems()])
    status.value = st
    problems.value = pr
    if (pauseList.value?.open && !resuming.value) void loadPauses()
  } catch (e) {
    error.value = errorMessage(e, '读取运行状态失败')
  }
  if (!disposed) timer = setTimeout(loadStatus, status.value?.running ? 5000 : 30000)
}

async function loadPauses() {
  if (loadingPauses.value) return
  loadingPauses.value = true
  pauseError.value = ''
  try {
    groupPauses.value = await iqMonitorAdminAPI.groupPauses()
  } catch (e) {
    pauseError.value = errorMessage(e, '读取分组停用名单失败')
  } finally {
    loadingPauses.value = false
  }
}

async function resumeGroup(pause: GroupPause) {
  resuming.value = true
  try {
    await iqMonitorAdminAPI.resumeGroup(pause)
    appStore.showSuccess(`已解除 ${accountLabel(pause)} 在「${pause.group_name}」的调度暂停`)
  } catch (e) {
    appStore.showError(errorMessage(e, '恢复分组调度失败'))
  } finally {
    await loadPauses()
    resuming.value = false
  }
}

async function loadRest() {
  try {
    const [est, t] = await Promise.all([iqMonitorAdminAPI.estimate(), iqMonitorAdminAPI.targets()])
    estimate.value = est
    targets.value = t.items
  } catch (e) {
    error.value = errorMessage(e, '读取费用估算失败')
  }
}

const scheduleText = computed(() => {
  const c = props.config
  const parts: string[] = []
  if (c.drawing.enabled) parts.push(`画图每 ${c.interval_minutes} 分钟一轮${c.logic.enabled && c.logic.mode === 'supplement' ? '（同时问逻辑题）' : ''}`)
  if (c.logic.enabled) parts.push(c.logic.mode === 'supplement' && c.drawing.enabled ? `两轮画图之间每 ${c.logic.interval_minutes} 分钟加测逻辑` : `逻辑每 ${c.logic.interval_minutes} 分钟单独一轮`)
  return parts.join('，')
})

const triggers = computed(() => {
  const c = props.config
  const out: Array<{ scope: TriggerScope; label: string; primary?: boolean }> = []
  if (c.logic.enabled && c.drawing.enabled) out.push({ scope: 'all', label: '立即运行全部测试', primary: true })
  if (c.logic.enabled) out.push({ scope: 'logic', label: '只测逻辑', primary: !c.drawing.enabled })
  if (c.drawing.enabled) out.push({ scope: 'drawing', label: '只测画图', primary: !c.logic.enabled })
  return out
})

function kindsOf(logic: boolean, drawing: boolean) {
  return logic && drawing ? '逻辑 + 画图' : logic ? '逻辑' : drawing ? '画图' : ''
}

async function trigger(scope: TriggerScope) {
  triggering.value = scope
  try {
    const id = await iqMonitorAdminAPI.trigger(scope)
    appStore.showSuccess(`已开始第 ${id} 轮测试`)
    await loadStatus()
  } catch (e) {
    appStore.showError(errorMessage(e, '启动失败'))
  } finally {
    triggering.value = null
  }
}

async function doClear() {
  const mode = confirmClear.value
  if (!mode) return
  clearing.value = true
  try {
    const n = mode === 'all'
      ? await iqMonitorAdminAPI.clearHistory({ all: true })
      : await iqMonitorAdminAPI.clearHistory({ all: false, group_id: clearTarget.value!.group_id, model: clearTarget.value!.model })
    appStore.showSuccess(`已删除 ${n} 条记录`)
    confirmClear.value = null
    await Promise.all([loadRest(), loadStatus()])
  } catch (e) {
    appStore.showError(errorMessage(e, '清空失败'))
  } finally {
    clearing.value = false
  }
}

onMounted(() => {
  void loadStatus()
  void loadRest()
})
onBeforeUnmount(() => {
  disposed = true
  clearTimeout(timer)
})
</script>

<template>
  <div class="space-y-6">
    <p v-if="error" role="alert" class="rounded-xl bg-red-50 px-4 py-3 text-sm text-red-700 dark:bg-red-950/30 dark:text-red-300">{{ error }}</p>

    <div v-if="setupProblems.length" class="rounded-2xl bg-amber-50 p-4 text-sm text-amber-800 ring-1 ring-amber-200 dark:bg-amber-900/20 dark:text-amber-200 dark:ring-amber-800/50">
      <p v-for="p in setupProblems" :key="p.text">
        {{ p.text }}，<button type="button" class="font-medium underline" @click="emit('goto', p.tab)">去设置</button>
      </p>
    </div>

    <section class="card p-5">
      <div class="flex flex-wrap items-start justify-between gap-4">
        <div>
          <h2 class="text-base font-semibold text-gray-900 dark:text-white">运行状态</h2>
          <p class="mt-1 text-sm text-gray-500 dark:text-dark-400">{{ scheduleText || '没有开启的测试' }}；同一时间只运行一轮，多节点部署时每轮只由一个节点执行。</p>
        </div>
        <div class="flex flex-wrap gap-2">
          <button
            v-for="t in triggers"
            :key="t.scope"
            type="button"
            class="btn"
            :class="t.primary ? 'btn-primary' : 'btn-secondary'"
            :disabled="!!triggering || !!status?.running"
            @click="trigger(t.scope)"
          >
            {{ triggering === t.scope ? '启动中…' : status?.running && t.primary ? '本轮进行中' : t.label }}
          </button>
        </div>
      </div>
      <dl v-if="status" class="mt-4 grid gap-4 text-sm sm:grid-cols-2 lg:grid-cols-4">
        <div>
          <dt class="text-xs text-gray-500 dark:text-dark-400">当前轮次</dt>
          <dd class="mt-1 text-gray-900 dark:text-white">
            <template v-if="status.running">第 {{ status.running.id }} 轮（{{ kindsOf(status.running.logic_enabled, status.running.drawing_enabled) }}），{{ formatTime(status.running.started_at) }} 开始</template>
            <template v-else>空闲</template>
          </dd>
        </div>
        <div>
          <dt class="text-xs text-gray-500 dark:text-dark-400">上一轮</dt>
          <dd class="mt-1 text-gray-900 dark:text-white">
            <template v-if="status.latest">#{{ status.latest.id }} · {{ kindsOf(status.latest.logic_enabled, status.latest.drawing_enabled) }} · {{ formatTime(status.latest.started_at) }} · {{ status.latest.status === 'done' ? '完成' : status.latest.status === 'interrupted' ? '中断' : '进行中' }}</template>
            <template v-else>—</template>
          </dd>
        </div>
        <div>
          <dt class="text-xs text-gray-500 dark:text-dark-400">下一轮</dt>
          <dd class="mt-1 text-gray-900 dark:text-white">
            {{ formatTime(status.next_round_at) }}
            <span v-if="status.next_round_at" class="text-xs text-gray-500 dark:text-dark-400">· {{ kindsOf(status.next_logic, status.next_drawing) }}</span>
          </dd>
        </div>
        <div>
          <dt class="text-xs text-gray-500 dark:text-dark-400">投稿</dt>
          <dd class="mt-1 text-gray-900 dark:text-white">待审核 {{ status.pending_topics }} · 排队 {{ status.queued_topics }}</dd>
        </div>
      </dl>
      <p v-if="status?.latest?.topic || status?.latest?.question" class="mt-3 text-xs text-gray-500 dark:text-dark-400">
        <template v-if="status.latest.question">最近题目：{{ status.latest.question.slice(0, 80) }}{{ status.latest.question.length > 80 ? '…' : '' }}</template>
        <template v-if="status.latest.topic"><br />最近主题：{{ status.latest.topic }}</template>
      </p>
      <p v-if="status?.last_error" class="mt-3 rounded-xl bg-red-50 px-3 py-2 text-xs text-red-700 dark:bg-red-950/30 dark:text-red-300">本节点（{{ status.node_id }}）最近错误：{{ status.last_error }}</p>
    </section>

    <section class="card p-5">
      <h2 class="text-base font-semibold text-gray-900 dark:text-white">近期降智账号</h2>
      <p class="mt-1 text-sm text-gray-500 dark:text-dark-400">显示检测当时的处理结果，点击可查看对应画作。单组账号可在「账号管理」恢复调度。</p>
      <p v-if="!degraded.length" class="mt-4 text-sm text-gray-400">暂无降智记录。</p>
      <ul v-else class="mt-3 divide-y divide-gray-100 dark:divide-dark-700">
        <li v-for="{ record, check } in degraded" :key="record.id + '-' + check.attempt">
          <button type="button" class="w-full space-y-1.5 rounded-lg py-3 text-left hover:bg-gray-50 dark:hover:bg-dark-800" @click="opened = { id: record.id, attempt: check.attempt }">
            <span class="flex flex-wrap items-center gap-x-3 gap-y-1 text-sm">
              <span class="break-all font-medium text-gray-900 dark:text-white">{{ accountLabel(check) }}</span>
              <span v-if="check.action" class="rounded-full bg-rose-50 px-2 py-0.5 text-xs text-rose-700 dark:bg-rose-900/30 dark:text-rose-300">{{ actionLabels[check.action] }}</span>
              <span class="text-xs text-gray-500 dark:text-dark-300">{{ record.group_name }} · {{ record.display_name || record.model }} · 第 {{ check.attempt }} 次绘制</span>
              <span class="ml-auto text-xs text-gray-500 dark:text-dark-300">第 {{ record.round_id }} 轮 · {{ formatTime(record.created_at) }}</span>
            </span>
            <span class="flex flex-wrap gap-x-3 gap-y-1 text-xs">
              <span class="min-w-0 flex-1 break-words text-gray-600 dark:text-dark-300">{{ check.reason }}</span>
              <span class="font-medium" :class="record.status === 'retry_pass' ? 'text-emerald-600 dark:text-emerald-400' : 'text-amber-600 dark:text-amber-400'">{{ record.status === 'running' ? '换号重画中' : resultLabel('drawing', record.status) }}</span>
            </span>
          </button>
        </li>
      </ul>
      <details ref="pauseList" class="mt-3 border-t border-gray-100 pt-3 dark:border-dark-700" @toggle="pauseList?.open && loadPauses()">
        <summary class="cursor-pointer text-sm font-medium text-gray-700 dark:text-dark-200">共享账号的分组停用名单</summary>
        <p v-if="pauseError" role="alert" class="mt-3 text-sm text-rose-600">{{ pauseError }}</p>
        <p v-else-if="loadingPauses && !groupPauses.length" class="mt-3 text-sm text-gray-500">加载中…</p>
        <p v-else-if="!groupPauses.length" class="mt-3 text-sm text-gray-500">当前没有按分组停用的共享账号。</p>
        <ul v-else class="mt-2 divide-y divide-gray-100 dark:divide-dark-700">
          <li v-for="p in groupPauses" :key="p.account_id + '-' + p.group_id" class="flex flex-wrap items-center gap-x-3 gap-y-2 py-2 text-sm">
            <span class="break-all font-medium text-gray-900 dark:text-white">{{ accountLabel(p) }}</span>
            <span class="text-gray-600 dark:text-dark-300">{{ p.group_name }} #{{ p.group_id }}</span>
            <span class="text-xs text-gray-500 dark:text-dark-400">{{ formatTime(p.paused_at) }} 停用</span>
            <button type="button" class="btn btn-sm btn-secondary ml-auto" :disabled="resuming || loadingPauses" @click="resumeGroup(p)">恢复本组调度</button>
          </li>
        </ul>
      </details>
    </section>

    <section class="card p-5">
      <h2 class="text-base font-semibold text-gray-900 dark:text-white">最近失败与错误</h2>
      <p class="mt-1 text-sm text-gray-500 dark:text-dark-400">
        最近 30 条未通过的结果。网关在鉴权、计费检查阶段拒绝的请求（如 403）不会写入使用记录，错误原文只保存在这里，点击可查看每次请求的详情。
      </p>
      <p v-if="!problems.length" class="mt-4 text-sm text-gray-400">没有失败记录。</p>
      <ul v-else class="mt-3 divide-y divide-gray-100 dark:divide-dark-700">
        <li v-for="p in problems" :key="p.id">
          <button type="button" class="flex w-full flex-wrap items-start gap-x-3 gap-y-1 py-2.5 text-left text-sm hover:bg-gray-50 dark:hover:bg-dark-800" @click="opened = { id: p.id }">
            <span class="w-24 shrink-0 text-xs tabular-nums text-gray-400">{{ formatTime(p.created_at) }}</span>
            <span class="shrink-0 rounded-full px-2 py-0.5 text-xs" :class="p.status === 'error' ? 'bg-orange-50 text-orange-700 dark:bg-orange-900/30 dark:text-orange-300' : p.status === 'fail' ? 'bg-rose-50 text-rose-700 dark:bg-rose-900/30 dark:text-rose-300' : 'bg-gray-100 text-gray-600 dark:bg-dark-700 dark:text-dark-300'">{{ statusLabels[p.status] }}</span>
            <span class="shrink-0 text-gray-900 dark:text-white">{{ p.display_name || p.model }}<span class="ml-1 text-xs text-gray-400">{{ p.kind === 'logic' ? '逻辑' : '画图' }} · {{ p.group_name }}</span></span>
            <span class="min-w-0 flex-1 basis-full break-words text-xs text-gray-600 sm:basis-auto dark:text-dark-300">{{ p.reason || '—' }}</span>
          </button>
        </li>
      </ul>
    </section>

    <section class="card p-5">
      <h2 class="text-base font-semibold text-gray-900 dark:text-white">每日费用估算</h2>
      <p class="mt-1 text-sm text-gray-500 dark:text-dark-400">
        按最近 {{ estimate?.window_days ?? 7 }} 天每个目标的平均 token 用量和探测令牌的实际扣费单价推算，含重画，判图和投稿审核费用另计。每天逻辑题约 {{ estimate ? Math.round(estimate.logic_runs_per_day) : '—' }} 次、画图约 {{ estimate ? Math.round(estimate.drawing_runs_per_day) : '—' }} 次。
      </p>
      <template v-if="estimate">
        <div class="mt-4 flex flex-wrap gap-6">
          <div>
            <p class="text-xs text-gray-500 dark:text-dark-400">预计每日费用</p>
            <p class="mt-1 text-2xl font-semibold tabular-nums text-gray-900 dark:text-white">{{ formatUSD(estimate.cost_daily) }}<span v-if="!estimate.complete" class="ml-1 text-sm font-normal text-amber-600">起</span></p>
          </div>
          <div>
            <p class="text-xs text-gray-500 dark:text-dark-400">预计每日 tokens</p>
            <p class="mt-1 text-2xl font-semibold tabular-nums text-gray-900 dark:text-white">{{ formatTokens(estimate.tokens_daily) }}</p>
          </div>
        </div>
        <p v-if="!estimate.complete" class="mt-2 text-xs text-amber-600">部分目标还没有运行记录或扣费记录，未计入费用。</p>
        <div v-if="estimate.targets.length" class="mt-4 overflow-x-auto">
          <table class="w-full min-w-[640px] text-sm">
            <thead class="text-left text-xs text-gray-500 dark:text-dark-400">
              <tr>
                <th class="py-2 pr-4 font-medium">目标</th>
                <th class="py-2 pr-4 font-medium">逻辑（平均输入/输出）</th>
                <th class="py-2 pr-4 font-medium">画图（平均输入/输出）</th>
                <th class="py-2 pr-4 text-right font-medium">每日 tokens</th>
                <th class="py-2 text-right font-medium">每日费用</th>
              </tr>
            </thead>
            <tbody class="divide-y divide-gray-100 dark:divide-dark-700">
              <tr v-for="t in estimate.targets" :key="t.target_id">
                <td class="py-2 pr-4 text-gray-900 dark:text-white">{{ t.display_name || t.model }}</td>
                <td class="py-2 pr-4 tabular-nums text-gray-600 dark:text-dark-300">
                  <template v-if="t.logic?.samples">{{ formatTokens(t.logic.avg_input_tokens) }} / {{ formatTokens(t.logic.avg_output_tokens) }} · {{ formatUSD(t.logic.cost_per_run) }}/次</template>
                  <template v-else>—</template>
                </td>
                <td class="py-2 pr-4 tabular-nums text-gray-600 dark:text-dark-300">
                  <template v-if="t.drawing?.samples">{{ formatTokens(t.drawing.avg_input_tokens) }} / {{ formatTokens(t.drawing.avg_output_tokens) }} · {{ formatUSD(t.drawing.cost_per_run) }}/次</template>
                  <template v-else>—</template>
                </td>
                <td class="py-2 pr-4 text-right tabular-nums">{{ formatTokens(t.tokens_daily) }}</td>
                <td class="py-2 text-right tabular-nums">{{ formatUSD(t.cost_daily) }}</td>
              </tr>
            </tbody>
          </table>
        </div>
      </template>
    </section>

    <section class="card p-5">
      <h2 class="text-base font-semibold text-gray-900 dark:text-white">清空历史</h2>
      <p class="mt-1 text-sm text-gray-500 dark:text-dark-400">删除测试轮次、结果和模型回复，重新统计通过率。用户投稿不受影响，正在进行的一轮会保留。</p>
      <div class="mt-4 flex flex-col gap-3 sm:flex-row sm:items-end">
        <label class="flex-1">
          <span class="input-label">分组 / 模型（包含所有思考深度）</span>
          <select v-model="clearKey" class="input">
            <option value="">请选择</option>
            <option v-for="c in clearChoices" :key="c.key" :value="c.key">{{ c.label }}</option>
          </select>
        </label>
        <button type="button" class="btn btn-secondary" :disabled="!clearTarget" @click="confirmClear = 'one'">清空所选</button>
        <button type="button" class="btn btn-danger" @click="confirmClear = 'all'">清空全部</button>
      </div>
    </section>

    <ConfirmDialog
      :show="!!confirmClear"
      :title="confirmClear === 'all' ? '清空全部监测历史？' : `清空「${clearTarget?.label ?? ''}」的历史？`"
      message="删除后无法恢复，用户投稿会保留。"
      :confirm-text="clearing ? '清空中…' : '清空'"
      danger
      @confirm="doClear"
      @cancel="confirmClear = null"
    />
    <ResultDialog :result-id="opened?.id ?? null" :initial-attempt="opened?.attempt" admin @close="opened = null" />
  </div>
</template>
