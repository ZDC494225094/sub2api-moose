<template>
  <BaseDialog :show="show" :title="t('chatCompression.title')" @close="emit('close')">
    <fieldset>
      <legend class="mb-2 text-sm font-medium">{{ t('chatCompression.mode') }}</legend>
      <div class="grid grid-cols-3 gap-1 rounded-xl bg-gray-100 p-1 dark:bg-dark-800">
        <label v-for="option in modes" :key="option" class="cursor-pointer rounded-lg px-1 py-2 text-center text-sm font-medium has-[:focus-visible]:ring-2"
          :class="option === mode ? 'bg-white text-primary-600 shadow-sm dark:bg-dark-700 dark:text-primary-300' : 'text-gray-500 dark:text-gray-400'">
          <input type="radio" name="image-compression" class="sr-only" :checked="mode === option" @change="emit('mode', option)" />
          {{ t('chatCompression.' + option) }}
        </label>
      </div>
    </fieldset>
    <p class="mt-2 text-sm leading-6 text-gray-500 dark:text-gray-400">{{ t('chatCompression.' + mode + 'Note') }}</p>
    <div class="my-4 flex items-center justify-between border-y border-gray-100 py-3 dark:border-dark-700">
      <span class="font-medium text-sky-600 dark:text-sky-400">{{ t('chatCompression.saved', { size: formatBytes(total) }) }}</span>
      <button v-if="records.length" type="button" class="text-sm text-gray-500 hover:text-red-500" @click="emit('clear')">{{ t('chatCompression.clear') }}</button>
    </div>
    <p v-if="!records.length" class="py-6 text-center text-sm text-gray-500">{{ t('chatCompression.empty') }}</p>
    <ul v-else class="max-h-[45vh] divide-y divide-gray-100 overflow-y-auto dark:divide-dark-700">
      <li v-for="(record, index) in records" :key="index" class="space-y-1.5 py-3 text-sm">
        <div class="flex items-center justify-between gap-3">
          <span class="truncate font-medium" :title="record.name">{{ record.name }}</span>
          <span class="shrink-0 text-xs text-gray-500">{{ new Date(record.time).toLocaleString() }}</span>
        </div>
        <div class="flex flex-wrap items-center justify-between gap-1 text-xs text-gray-500 dark:text-gray-400">
          <span class="tabular-nums">{{ record.from }} {{ formatBytes(record.before) }} → {{ record.to }} {{ formatBytes(record.after) }}</span>
          <span :class="{ 'text-emerald-600 dark:text-emerald-400': record.status === 'compressed' }">
            {{ t('chatCompression.' + (record.method || record.status)) }}
            <template v-if="record.before > record.after"> · {{ savingsPercent(record) }}</template>
          </span>
        </div>
      </li>
    </ul>
    <p class="mt-3 text-xs text-gray-500 dark:text-gray-400">{{ t(persistent ? 'chatCompression.keep' : 'chatCompression.volatile') }}</p>
  </BaseDialog>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import BaseDialog from '@/components/common/BaseDialog.vue'
import { formatBytes } from '@/utils/format'
import type { CompressionRecord } from '../lib/chatCompression'
import type { CompressionMode } from '../lib/optimizeChatImage'

const modes = ['visual', 'lossless', 'off'] as const
const props = defineProps<{ show: boolean; mode: CompressionMode; records: CompressionRecord[]; persistent: boolean }>()
const emit = defineEmits<{ close: []; mode: [value: CompressionMode]; clear: [] }>()
const { t } = useI18n()
const total = computed(() => props.records.reduce((sum, record) => sum + record.before - record.after, 0))

function savingsPercent({ before, after }: CompressionRecord) {
  const percent = 100 * (before - after) / before
  if (percent > 99.9) return '>99.9%'
  if (percent < 0.1) return '<0.1%'
  return percent.toFixed(1) + '%'
}
</script>
