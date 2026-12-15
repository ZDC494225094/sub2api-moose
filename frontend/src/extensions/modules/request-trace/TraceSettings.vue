<script setup lang="ts">
import { onMounted, onUnmounted, ref } from 'vue'
import Icon from '@/components/icons/Icon.vue'
import Toggle from '@/components/common/Toggle.vue'
import ConfirmDialog from '@/components/common/ConfirmDialog.vue'
import { useAppStore } from '@/stores/app'
import { formatDateTime } from '@/utils/format'
import { refreshTraceAccess } from './access'
import { traceAPI, type TraceConfig } from './api'

const emit = defineEmits<{ updated: [] }>()
const app = useAppStore()
const config = ref<TraceConfig>()
const visible = ref(false)
const allAccounts = ref(false)
const token = ref('')
const busy = ref(false)
const confirming = ref(false)
const expanded = ref(false)
const error = ref('')
let timer: ReturnType<typeof setTimeout> | undefined
let disposed = false
let configRevision = 0

function setConfig(value: TraceConfig, resetForm = false) {
  if (disposed) return
  config.value = value
  if (resetForm) {
    visible.value = value.visible
    allAccounts.value = value.show_all_accounts
    expanded.value = !value.configured
  }
  clearTimeout(timer)
  if (value.syncing) timer = setTimeout(() => load(false), 3500)
}

async function load(resetForm: boolean) {
  if (busy.value) return
  const revision = ++configRevision
  try {
    error.value = ''
    const data = await traceAPI.config()
    if (revision !== configRevision) return
    setConfig(data, resetForm)
    if (!resetForm && !data.syncing) emit('updated')
  } catch {
    if (revision === configRevision) error.value = '读取设置失败，请重试'
  }
}

async function submit(action: 'save' | 'clear' | 'sync') {
  if (busy.value) return
  // A status poll started before saving may finish after the new settings.
  configRevision++
  busy.value = true
  confirming.value = false
  error.value = ''
  clearTimeout(timer)
  try {
    const replace = action === 'save' && !!token.value.trim()
    if (action !== 'sync') {
      const saved = await traceAPI.save({
        visible: action === 'save' && visible.value,
        show_all_accounts: allAccounts.value,
        refresh_token: replace ? token.value.trim() : undefined,
        clear_token: action === 'clear',
      })
      token.value = ''
      setConfig(saved, true)
      void refreshTraceAccess()
      app.showSuccess(action === 'clear' ? '已清除授权并关闭展示' : '已保存追踪设置')
    }
    if (action === 'sync' || replace) {
      setConfig(await traceAPI.sync())
    }
  } catch (e) {
    error.value = (e as { message?: string }).message || '操作失败，请稍后重试'
  } finally {
    busy.value = false
    emit('updated')
  }
}

onMounted(() => load(true))
onUnmounted(() => {
  disposed = true
  configRevision++
  clearTimeout(timer)
})
</script>

<template>
  <section class="card p-4 sm:p-5">
    <div class="flex flex-wrap items-center gap-3">
      <h2 class="flex items-center gap-2 font-semibold"><Icon name="cog" />追踪设置</h2>
      <template v-if="config">
        <span class="badge" :class="config.visible ? 'badge-success' : 'badge-gray'">
          {{ config.visible ? '用户可见' : '仅管理员可见' }}
        </span>
        <span class="text-xs text-gray-500 dark:text-gray-400">{{ config.configured ? '已配置授权 · 每分钟同步' : '待配置授权' }}</span>
        <div class="ml-auto flex gap-2">
          <button type="button" class="btn btn-secondary" :disabled="busy || config.syncing || !config.configured" @click="submit('sync')">
            <Icon name="sync" size="sm" :class="{ 'animate-spin': busy || config.syncing }" />
            {{ busy || config.syncing ? '处理中' : '立即同步' }}
          </button>
          <button type="button" class="btn btn-ghost" :aria-expanded="expanded" @click="expanded = !expanded">
            {{ expanded ? '收起' : '设置' }}<Icon :name="expanded ? 'chevronUp' : 'chevronDown'" size="sm" />
          </button>
        </div>
      </template>
    </div>
    <div v-if="error" role="alert" class="mt-3 text-sm text-red-600 dark:text-red-400">
      {{ error }} <button class="underline" @click="load(!config)">重新读取</button>
    </div>
    <template v-if="config">
      <div v-if="config.configured" class="mt-3 flex flex-wrap gap-x-6 gap-y-1 text-xs text-gray-500 dark:text-gray-400" aria-live="polite">
        <span :class="{ 'text-red-500': config.accounts_error }">账号状态 · {{ config.accounts_error || formatDateTime(config.accounts_at) || '等待同步' }}</span>
        <span :class="{ 'text-red-500': config.usage_error }">请求记录 · {{ config.usage_error || formatDateTime(config.usage_at) || '等待同步' }}</span>
        <span v-if="config.usage_at">上次匹配 {{ config.linked }} 条</span>
        <span v-if="config.next_page > 1">历史记录同步中 · 下次从第 {{ config.next_page }} 页继续</span>
      </div>
      <form v-if="expanded" class="mt-4 space-y-4 border-t border-gray-100 pt-4 dark:border-dark-700" @submit.prevent="submit('save')">
        <div class="grid gap-5 lg:grid-cols-2">
          <div>
            <label class="input-label" for="trace-secret">刷新令牌（refresh_token）</label>
            <input id="trace-secret" v-model="token" class="input" type="password" autocomplete="new-password" spellcheck="false"
              :placeholder="config.configured ? '已加密保存，留空沿用现有令牌' : '输入刷新令牌'" maxlength="16384"
              :disabled="busy" />
            <p class="mt-2 text-xs leading-5 text-gray-500 dark:text-gray-400">
              在<router-link to="/admin/accounts" class="text-primary-600 hover:underline dark:text-primary-400">账号管理</router-link>中编辑对应账号，将“上游ID”填为
              <code class="select-all">X-Client-Request-ID</code>。保存后发起新请求即可追踪。
            </p>
          </div>
          <div class="space-y-4">
            <div class="flex items-center justify-between gap-4">
              <div><p class="font-medium">向用户展示请求追踪</p><p class="mt-1 text-xs text-gray-500 dark:text-gray-400">登录用户可查自己的请求和关联账号。</p></div>
              <Toggle v-model="visible" aria-label="向用户展示请求追踪" :disabled="busy" />
            </div>
            <div class="flex items-center justify-between gap-4">
              <div><p class="font-medium">展示全部账号状态</p><p class="mt-1 text-xs text-gray-500 dark:text-gray-400">开启后，所有用户可查看全部账号的站内编号、状态和额度。</p></div>
              <Toggle v-model="allAccounts" aria-label="展示全部账号状态" :disabled="busy || !visible" />
            </div>
          </div>
        </div>
        <div class="flex flex-wrap justify-end gap-2">
          <button v-if="config.configured" type="button" class="btn btn-ghost text-red-500" :disabled="busy || config.syncing" @click="confirming = true">清除授权</button>
          <button class="btn btn-primary" :disabled="busy || (!config.configured && !token.trim())">{{ token.trim() ? '保存并同步' : '保存设置' }}</button>
        </div>
      </form>
    </template>
    <ConfirmDialog :show="confirming" title="清除授权" message="清除后将停止同步并关闭用户入口，已有的请求关联会保留。" danger @cancel="confirming = false" @confirm="submit('clear')" />
  </section>
</template>
