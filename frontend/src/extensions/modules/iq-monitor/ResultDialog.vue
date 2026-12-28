<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import BaseDialog from '@/components/common/BaseDialog.vue'
import DrawingFrame from './DrawingFrame.vue'
import { iqMonitorAPI, iqMonitorAdminAPI, type ResultDetail } from './api'
import { accountLabel, actionLabels, errorMessage, formatMs, formatTime, formatTokens, resultLabel, statusLabels } from './format'

const props = defineProps<{ resultId: number | null; admin?: boolean; initialAttempt?: number }>()
const emit = defineEmits<{ close: [] }>()

const detail = ref<ResultDetail | null>(null)
const loading = ref(false)
const error = ref('')
const fullscreen = ref<HTMLElement | null>(null)
const selectedAttempt = ref<number | null>(null)

watch(() => [props.resultId, props.admin, props.initialAttempt] as const, async ([id, admin, initialAttempt], _, onCleanup) => {
  let canceled = false
  onCleanup(() => { canceled = true })
  detail.value = null
  selectedAttempt.value = null
  error.value = ''
  if (!id) return
  loading.value = true
  try {
    const result = admin ? await iqMonitorAdminAPI.result(id) : await iqMonitorAPI.result(id)
    if (canceled) return
    detail.value = result
    const requested = result.responses.find(a => a.attempt === initialAttempt)
    selectedAttempt.value = requested?.attempt ?? result.responses.at(-1)?.attempt ?? null
  } catch (e) {
    if (!canceled) error.value = errorMessage(e, '读取结果失败')
  } finally {
    if (!canceled) loading.value = false
  }
}, { immediate: true })

const r = computed(() => detail.value?.result)
const drawing = computed(() => detail.value?.responses.find(a => a.attempt === selectedAttempt.value))
const check = computed(() => props.admin ? detail.value?.drawing_checks?.find(c => c.attempt === selectedAttempt.value) : undefined)
const previewURL = computed(() => {
  if ((detail.value?.responses.length ?? 0) > 1) return drawing.value?.preview_url
  return drawing.value?.preview_url || detail.value?.preview_url
})
const title = computed(() => {
  if (!r.value) return '测试结果'
  const kind = r.value.kind === 'logic' ? '逻辑测试' : '画图测试'
  return `${r.value.display_name || r.value.model} · ${kind}`
})
const verdictClass = computed(() => {
  switch (r.value?.status) {
    case 'pass': return 'text-emerald-600 dark:text-emerald-400'
    case 'retry_pass': return 'text-lime-600 dark:text-lime-400'
    case 'unverified': return 'text-violet-600 dark:text-violet-400'
    case 'fail': case 'error': return 'text-rose-600 dark:text-rose-400'
    default: return 'text-gray-500'
  }
})

function openFullscreen() {
  void fullscreen.value?.requestFullscreen?.()
}
</script>

<template>
  <BaseDialog :show="resultId !== null" :title="title" width="extra-wide" @close="emit('close')">
    <div v-if="loading" class="py-12 text-center text-sm text-gray-500">加载中…</div>
    <p v-else-if="error" role="alert" class="rounded-xl bg-red-50 px-4 py-3 text-sm text-red-700 dark:bg-red-950/30 dark:text-red-300">{{ error }}</p>
    <div v-else-if="detail && r" class="space-y-5">
      <div class="flex flex-wrap items-center gap-x-6 gap-y-2 text-sm">
        <span class="font-semibold" :class="verdictClass">{{ resultLabel(r.kind, r.status) }}</span>
        <span v-if="r.reason" class="text-gray-600 dark:text-dark-300">{{ r.reason }}</span>
        <span class="text-gray-500 dark:text-dark-400">分组 {{ r.group_name || '—' }}</span>
        <span v-if="r.reasoning_effort" class="text-gray-500 dark:text-dark-400">
          思考深度 {{ r.reasoning_effort }}<template v-if="r.sent_effort && r.sent_effort !== r.reasoning_effort">（实际发送 {{ r.sent_effort }}）</template>
        </span>
        <span class="text-gray-500 dark:text-dark-400">首字 {{ formatMs(r.first_token_ms) }} · 总耗时 {{ formatMs(r.total_ms) }}</span>
        <span class="text-gray-500 dark:text-dark-400">输入 {{ formatTokens(r.input_tokens) }} / 输出 {{ formatTokens(r.output_tokens) }} tokens · {{ r.request_count }} 次请求</span>
        <span v-if="r.truncated" class="rounded-full bg-amber-50 px-2 py-0.5 text-xs text-amber-700 dark:bg-amber-900/30 dark:text-amber-300">回复被截断</span>
        <span class="text-gray-400">{{ formatTime(r.created_at) }}</span>
      </div>

      <template v-if="r.kind === 'logic'">
        <section class="rounded-2xl border border-gray-100 p-4 dark:border-dark-700">
          <h4 class="text-xs font-medium uppercase tracking-wide text-gray-400">题目</h4>
          <p class="mt-2 whitespace-pre-wrap text-sm text-gray-900 dark:text-white">{{ detail.question }}</p>
          <h4 class="mt-4 text-xs font-medium uppercase tracking-wide text-gray-400">可接受答案</h4>
          <div class="mt-2 flex flex-wrap gap-2">
            <span v-for="a in detail.answers" :key="a" class="rounded-lg bg-gray-100 px-2 py-1 font-mono text-xs text-gray-700 dark:bg-dark-700 dark:text-dark-200">{{ a }}</span>
          </div>
        </section>
        <section v-for="resp in detail.responses" :key="resp.id" class="rounded-2xl border p-4"
          :class="resp.correct ? 'border-emerald-200 dark:border-emerald-800/50' : 'border-gray-100 dark:border-dark-700'">
          <div class="flex flex-wrap items-center justify-between gap-2 text-xs">
            <span class="font-medium text-gray-700 dark:text-dark-200">
              第 {{ resp.attempt }} 次回答
              <span :class="resp.correct ? 'text-emerald-600' : 'text-rose-600'">· {{ resp.error ? '请求出错' : resp.correct ? '正确' : '错误' }}</span>
            </span>
            <span class="text-gray-400">提取答案：{{ resp.extracted || '（未找到）' }} · {{ formatMs(resp.total_ms) }} · {{ resp.output_tokens }} tokens<template v-if="resp.truncated"> · 被截断</template></span>
          </div>
          <p v-if="resp.error" class="mt-2 text-sm text-rose-600">{{ resp.error }}</p>
          <pre class="mt-3 max-h-96 overflow-auto whitespace-pre-wrap break-words rounded-xl bg-gray-50 p-3 text-xs leading-5 text-gray-800 dark:bg-dark-900 dark:text-dark-200">{{ resp.content || '（无内容）' }}</pre>
        </section>
      </template>

      <template v-else>
        <div class="flex flex-wrap items-center justify-between gap-2">
          <p class="text-sm text-gray-600 dark:text-dark-300">主题：{{ detail.topic }}</p>
          <div v-if="previewURL" class="flex gap-2">
            <button type="button" class="btn btn-secondary btn-sm" @click="openFullscreen">全屏查看</button>
            <a :href="previewURL" target="_blank" rel="noopener noreferrer" class="btn btn-secondary btn-sm">新窗口打开</a>
          </div>
        </div>
        <div v-if="detail.responses.length > 1" class="flex flex-wrap items-center gap-2" role="group" aria-label="切换画作">
          <button v-for="resp in detail.responses" :key="resp.id" type="button" class="btn btn-sm"
            :class="selectedAttempt === resp.attempt ? 'btn-primary' : 'btn-secondary'"
            :aria-pressed="selectedAttempt === resp.attempt" @click="selectedAttempt = resp.attempt">
            {{ resp.attempt === 1 ? '首次画作' : '第 ' + (resp.attempt - 1) + ' 次重画' }}
            <template v-if="resp.correct"> · 通过</template>
            <template v-else-if="resp.error"> · 请求出错</template>
            <template v-else-if="resp.attempt <= (r.degraded_count || 0)"> · 降智</template>
            <template v-else> · {{ statusLabels[r.status] }}</template>
          </button>
        </div>
        <div v-if="check" class="space-y-1 rounded-xl border border-gray-200 px-4 py-3 text-sm dark:border-dark-700">
          <p class="flex flex-wrap items-center gap-x-3 gap-y-1">
            <span class="break-all font-medium text-gray-900 dark:text-white">{{ accountLabel(check) }}</span>
            <span v-if="check.account_id" class="text-xs text-gray-500 dark:text-dark-400">实际分组 #{{ check.actual_group_id }}</span>
            <span :class="check.verdict === 'degraded' ? 'font-medium text-rose-600 dark:text-rose-400' : 'text-gray-500 dark:text-dark-300'">
              {{ check.verdict === 'degraded' ? '降智' : statusLabels[check.verdict] }}<template v-if="check.action"> · {{ actionLabels[check.action] }}</template>
            </span>
            <span v-if="check.judge_model" class="text-xs text-gray-500 dark:text-dark-400">判图模型 {{ check.judge_model }}</span>
          </p>
          <p class="break-words text-xs leading-5 text-gray-600 dark:text-dark-300">{{ check.reason }}</p>
        </div>
        <div v-if="previewURL" ref="fullscreen" class="mx-auto max-w-4xl overflow-hidden rounded-2xl ring-1 ring-gray-200 dark:ring-dark-700">
          <DrawingFrame :src="previewURL" :title="title" interactive />
        </div>
        <details v-if="drawing" :key="drawing.id" class="rounded-2xl border border-gray-100 p-4 dark:border-dark-700">
          <summary class="cursor-pointer text-xs text-gray-500">第 {{ drawing.attempt }} 次原始回复（{{ formatMs(drawing.total_ms) }} · {{ drawing.output_tokens }} tokens<template v-if="drawing.finish_reason"> · {{ drawing.finish_reason }}</template>）</summary>
          <p v-if="drawing.error" class="mt-2 text-sm text-rose-600">{{ drawing.error }}</p>
          <pre class="mt-3 max-h-96 overflow-auto whitespace-pre-wrap break-words rounded-xl bg-gray-50 p-3 text-xs leading-5 text-gray-800 dark:bg-dark-900 dark:text-dark-200">{{ drawing.content || '（无内容）' }}</pre>
        </details>
      </template>
    </div>
  </BaseDialog>
</template>
