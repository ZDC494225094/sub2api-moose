<template>
  <section class="card space-y-4 p-5">
    <div class="flex flex-wrap items-center justify-between gap-3">
      <h2 class="font-semibold text-gray-900 dark:text-white">{{ t(admin ? 'imageGateway.title' : 'imageGateway.userTitle') }}</h2>
      <button type="button" class="btn btn-secondary btn-sm" @click="toggleHistory">
        {{ t(open ? 'imageGateway.close' : 'imageGateway.records') }}
      </button>
    </div>
    <template v-if="admin">
      <p class="text-sm leading-6 text-gray-500 dark:text-gray-400">{{ t('imageGateway.note') }}</p>
      <div v-if="draft" class="flex flex-wrap items-center gap-4">
        <label class="flex cursor-pointer items-center gap-2 text-sm font-medium">
          <input v-model="draft.enabled" class="h-4 w-4 accent-sky-600" type="checkbox" :disabled="saving" />
          {{ t('imageGateway.enable') }}
        </label>
        <label class="flex items-center gap-2 text-sm">
          {{ t('imageGateway.threshold') }}
          <input v-model.number="draft.min_kb" class="input w-24" type="number" min="0" max="16384" step="1"
            :disabled="saving || !draft.enabled" @keydown.enter.prevent="save" /> KB
        </label>
        <button type="button" class="btn btn-primary sm:ml-auto" :disabled="saving || !changed || !valid" @click="save">
          {{ t('imageGateway.save') }}
        </button>
      </div>
      <button v-else-if="loadFailed" class="btn btn-secondary" type="button" @click="load">{{ t('imageGateway.retry') }}</button>
      <p v-else class="text-sm text-gray-500">{{ t('common.loading') }}</p>
      <p v-if="draft && !valid" role="alert" class="text-sm text-red-500">{{ t('imageGateway.invalid') }}</p>
    </template>
    <div v-if="open" class="space-y-3 border-t pt-4 dark:border-dark-700">
      <div class="flex flex-wrap items-center justify-between gap-3 text-sm">
        <span class="text-gray-500 dark:text-gray-400">{{ t('imageGateway.retention') }}</span>
        <button type="button" class="text-primary-600 dark:text-primary-400" :disabled="pending" @click="refresh">{{ t('imageGateway.refresh') }}</button>
      </div>
      <p v-if="error" role="alert" class="text-sm text-red-500">{{ t('imageGateway.unavailable') }}</p>
      <p v-else-if="!records.length" class="py-4 text-center text-sm text-gray-500">{{ t(pending ? 'common.loading' : 'imageGateway.empty') }}</p>
      <div v-else class="max-h-96 overflow-auto">
        <table class="w-full whitespace-nowrap text-left text-sm tabular-nums">
          <thead class="sticky top-0 bg-gray-50 text-xs text-gray-500 dark:bg-dark-800 dark:text-gray-400">
            <tr><th v-for="col in columns" :key="col" class="px-3 py-2">{{ t('imageGateway.' + col) }}</th></tr>
          </thead>
          <tbody class="divide-y divide-gray-100 dark:divide-dark-700">
            <tr v-for="(record, index) in records" :key="index">
              <td class="px-3 py-3">{{ new Date(record.time).toLocaleString() }}</td>
              <td v-if="admin" class="px-3">{{ record.user_id }}</td>
              <td class="px-3">#{{ record.key_id }}</td>
              <td class="px-3">{{ record.endpoint }}</td>
              <td class="px-3">
                {{ format(record.from) }} {{ formatBytes(record.before) }}
                <template v-if="record.after < record.before"> → {{ format(record.to) }} {{ formatBytes(record.after) }}</template>
              </td>
              <td class="px-3">{{ record.duration_ms }} ms</td>
              <td class="px-3" :class="{ 'text-emerald-600': record.status === 'compressed' }">
                {{ t('imageGateway.status.' + record.status) }}
                <template v-if="record.after < record.before"> {{ formatBytes(record.before - record.after) }}</template>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
    </div>
  </section>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { imagePolicy, imageRecords, saveImagePolicy, type GatewayImageRecord, type ImagePolicy } from '@/api/imageCompression'
import { useAppStore } from '@/stores/app'
import { formatBytes } from '@/utils/format'

const props = defineProps<{ admin?: boolean }>()
const { t } = useI18n()
const app = useAppStore()
const saved = ref<ImagePolicy>()
const draft = ref<ImagePolicy>()
const loadFailed = ref(false)
const saving = ref(false)
const records = ref<GatewayImageRecord[]>([])
const open = ref(false)
const pending = ref(false)
const error = ref(false)
const columns = ['time', ...(props.admin ? ['user'] : []), 'key', 'endpoint', 'size', 'duration', 'outcome']
const format = (mime: string) => mime.slice(6).toUpperCase()
const changed = computed(() => saved.value?.enabled !== draft.value?.enabled || saved.value?.min_kb !== draft.value?.min_kb)
const valid = computed(() => {
  const kb = draft.value?.min_kb
  return kb !== undefined && Number.isInteger(kb) && kb >= 0 && kb <= 16384
})

async function load() {
  loadFailed.value = false
  try {
    saved.value = await imagePolicy(true)
    draft.value = { ...saved.value }
  } catch {
    loadFailed.value = true
  }
}

async function save() {
  if (!draft.value || !changed.value || !valid.value || saving.value) return
  saving.value = true
  try {
    saved.value = await saveImagePolicy(draft.value)
    app.showSuccess(t('imageGateway.saved'))
  } catch {
    app.showError(t('imageGateway.saveFailed'))
  } finally {
    saving.value = false
  }
}

async function refresh() {
  pending.value = true
  error.value = false
  try {
    records.value = await imageRecords(!!props.admin)
  } catch {
    error.value = true
  } finally {
    pending.value = false
  }
}

function toggleHistory() {
  open.value = !open.value
  if (open.value && !pending.value) void refresh()
}

onMounted(() => { if (props.admin) void load() })
</script>
