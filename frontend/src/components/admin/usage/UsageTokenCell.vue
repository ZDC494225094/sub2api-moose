<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import type { UsageLog } from '@/types'
import { formatCacheTokens } from '@/utils/formatters'
import { hasImageInputTokens, hasImageOutputTokens, textInputTokens, textOutputTokens } from '@/utils/imageUsage'
import { placeUsageTooltip } from './placeUsageTooltip'

type TokenCounts = Pick<UsageLog, 'input_tokens' | 'output_tokens' | 'cache_read_tokens' | 'cache_creation_tokens'>
type TokenDetails = Pick<UsageLog,
  'image_input_tokens' | 'image_output_tokens' | 'cache_ttl_overridden' |
  'cache_creation_5m_tokens' | 'cache_creation_1h_tokens' | 'cache_creation_30m_tokens' | 'cache_creation_12h_tokens'
>

const props = defineProps<{ usage: TokenCounts & Partial<TokenDetails> }>()
const { t } = useI18n()
const row = computed(() => {
  const usage = props.usage
  return {
    input_tokens: usage.input_tokens,
    output_tokens: usage.output_tokens,
    cache_read_tokens: usage.cache_read_tokens,
    cache_creation_tokens: usage.cache_creation_tokens,
    image_input_tokens: usage.image_input_tokens ?? 0,
    image_output_tokens: usage.image_output_tokens ?? 0,
    cache_creation_5m_tokens: usage.cache_creation_5m_tokens ?? 0,
    cache_creation_1h_tokens: usage.cache_creation_1h_tokens ?? 0,
    cache_creation_30m_tokens: usage.cache_creation_30m_tokens ?? 0,
    cache_creation_12h_tokens: usage.cache_creation_12h_tokens ?? 0,
    cache_ttl_overridden: usage.cache_ttl_overridden,
  }
})
const visible = ref(false)
const tooltipEl = ref<HTMLElement | null>(null)
const position = ref({ x: 0, y: 0 })

function showTooltip(event: Event) {
  visible.value = true
  const target = event.currentTarget as HTMLElement
  placeUsageTooltip(target.getBoundingClientRect(), tooltipEl, position)
}
</script>

<template>
  <div class="flex items-center gap-1.5">
    <div class="space-y-1 text-sm">
      <div class="flex items-center gap-2">
        <div class="inline-flex items-center gap-1">
          <Icon name="arrowDown" size="sm" class="h-3.5 w-3.5 text-emerald-500" />
          <span class="font-medium text-gray-900 dark:text-white">{{ row.input_tokens?.toLocaleString() || 0 }}</span>
        </div>
        <div class="inline-flex items-center gap-1">
          <Icon name="arrowUp" size="sm" class="h-3.5 w-3.5 text-violet-500" />
          <span class="font-medium text-gray-900 dark:text-white">{{ row.output_tokens?.toLocaleString() || 0 }}</span>
        </div>
      </div>
      <div v-if="row.cache_read_tokens > 0 || row.cache_creation_tokens > 0" class="flex items-center gap-2">
        <div v-if="row.cache_read_tokens > 0" class="inline-flex items-center gap-1">
          <svg class="h-3.5 w-3.5 text-sky-500" fill="none" stroke="currentColor" viewBox="0 0 24 24"><path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M5 8h14M5 8a2 2 0 110-4h14a2 2 0 110 4M5 8v10a2 2 0 002 2h10a2 2 0 002-2V8m-9 4h4" /></svg>
          <span class="font-medium text-sky-600 dark:text-sky-400">{{ formatCacheTokens(row.cache_read_tokens) }}</span>
        </div>
        <div v-if="row.cache_creation_tokens > 0" class="inline-flex items-center gap-1">
          <svg class="h-3.5 w-3.5 text-amber-500" fill="none" stroke="currentColor" viewBox="0 0 24 24"><path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M11 5H6a2 2 0 00-2 2v11a2 2 0 002 2h11a2 2 0 002-2v-5m-1.414-9.414a2 2 0 112.828 2.828L11.828 15H9v-2.828l8.586-8.586z" /></svg>
          <span class="font-medium text-amber-600 dark:text-amber-400">{{ formatCacheTokens(row.cache_creation_tokens) }}</span>
          <span v-if="row.cache_creation_1h_tokens > 0" class="inline-flex items-center rounded px-1 py-px text-[10px] font-medium leading-tight bg-orange-100 text-orange-600 ring-1 ring-inset ring-orange-200 dark:bg-orange-500/20 dark:text-orange-400 dark:ring-orange-500/30">1h</span>
          <span v-if="row.cache_creation_12h_tokens > 0" class="inline-flex items-center rounded px-1 py-px text-[10px] font-medium leading-tight bg-orange-100 text-orange-600 ring-1 ring-inset ring-orange-200 dark:bg-orange-500/20 dark:text-orange-400 dark:ring-orange-500/30">12h</span>
          <span v-if="row.cache_ttl_overridden" :title="t('usage.cacheTtlOverriddenHint')" class="inline-flex items-center rounded px-1 py-px text-[10px] font-medium leading-tight bg-rose-100 text-rose-600 ring-1 ring-inset ring-rose-200 dark:bg-rose-500/20 dark:text-rose-400 dark:ring-rose-500/30 cursor-help">R</span>
        </div>
      </div>
      <div v-if="hasImageInputTokens(row)" class="flex items-center gap-2">
        <div class="inline-flex items-center gap-1">
          <svg class="h-3.5 w-3.5 text-fuchsia-500" fill="none" stroke="currentColor" viewBox="0 0 24 24"><path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M4 16l4.586-4.586a2 2 0 012.828 0L16 16m-2-2l1.586-1.586a2 2 0 012.828 0L20 14m-6-6h.01M6 20h12a2 2 0 002-2V6a2 2 0 00-2-2H6a2 2 0 00-2 2v12a2 2 0 002 2z" /></svg>
          <span class="font-medium text-fuchsia-600 dark:text-fuchsia-400">{{ row.image_input_tokens.toLocaleString() }}</span>
        </div>
      </div>
      <div v-if="hasImageOutputTokens(row)" class="flex items-center gap-2">
        <div class="inline-flex items-center gap-1">
          <svg class="h-3.5 w-3.5 text-pink-500" fill="none" stroke="currentColor" viewBox="0 0 24 24"><path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M4 16l4.586-4.586a2 2 0 012.828 0L16 16m-2-2l1.586-1.586a2 2 0 012.828 0L20 14m-6-6h.01M6 20h12a2 2 0 002-2V6a2 2 0 00-2-2H6a2 2 0 00-2 2v12a2 2 0 002 2z" /></svg>
          <span class="font-medium text-pink-600 dark:text-pink-400">{{ row.image_output_tokens.toLocaleString() }}</span>
        </div>
      </div>
    </div>
    <button
      type="button"
      class="group relative flex h-4 w-4 shrink-0 cursor-help items-center justify-center rounded-full bg-gray-100 transition-colors hover:bg-blue-100 dark:bg-gray-700 dark:hover:bg-blue-900/50"
      :aria-label="t('usage.tokenDetails')"
      @mouseenter="showTooltip"
      @mouseleave="visible = false"
      @focus="showTooltip"
      @blur="visible = false"
      @keydown.esc="visible = false"
    >
      <Icon name="infoCircle" size="xs" class="text-gray-400 group-hover:text-blue-500 dark:text-gray-500 dark:group-hover:text-blue-400" />
    </button>
  </div>

  <Teleport v-if="visible" to="body">
    <div
      ref="tooltipEl"
      class="fixed z-[9999] pointer-events-none"
      :style="{
        left: position.x + 'px',
        top: position.y + 'px'
      }"
    >
      <div class="whitespace-nowrap rounded-lg border border-gray-700 bg-gray-900 px-3 py-2.5 text-xs text-white shadow-xl dark:border-gray-600 dark:bg-gray-800">
        <div class="space-y-1.5">
          <div>
            <div class="text-xs font-semibold text-gray-300 mb-1">{{ t('usage.tokenDetails') }}</div>
            <div v-if="textInputTokens(row) > 0" class="flex items-center justify-between gap-4">
              <span class="text-gray-400">{{ t('admin.usage.inputTokens') }}</span>
              <span class="font-medium text-white">{{ textInputTokens(row).toLocaleString() }}</span>
            </div>
            <div v-if="hasImageInputTokens(row)" class="flex items-center justify-between gap-4">
              <span class="text-gray-400">{{ t('usage.imageInputTokens') }}</span>
              <span class="font-medium text-fuchsia-300">{{ row.image_input_tokens.toLocaleString() }}</span>
            </div>
            <div v-if="textOutputTokens(row) > 0" class="flex items-center justify-between gap-4">
              <span class="text-gray-400">{{ t('admin.usage.outputTokens') }}</span>
              <span class="font-medium text-white">{{ textOutputTokens(row).toLocaleString() }}</span>
            </div>
            <div v-if="hasImageOutputTokens(row)" class="flex items-center justify-between gap-4">
              <span class="text-gray-400">{{ t('usage.imageOutputTokens') }}</span>
              <span class="font-medium text-pink-300">{{ row.image_output_tokens.toLocaleString() }}</span>
            </div>
            <div v-if="row.cache_creation_tokens > 0">
              <!-- Expand only the lifetimes reported by the upstream. -->
              <template v-if="row.cache_creation_5m_tokens > 0 || row.cache_creation_1h_tokens > 0 || row.cache_creation_30m_tokens > 0 || row.cache_creation_12h_tokens > 0">
                <div v-if="row.cache_creation_5m_tokens > 0" class="flex items-center justify-between gap-4">
                  <span class="text-gray-400 flex items-center gap-1.5">
                    {{ t('admin.usage.cacheCreation5mTokens') }}
                    <span class="inline-flex items-center rounded px-1 py-px text-[10px] font-medium leading-tight bg-amber-500/20 text-amber-400 ring-1 ring-inset ring-amber-500/30">5m</span>
                  </span>
                  <span class="font-medium text-white">{{ row.cache_creation_5m_tokens.toLocaleString() }}</span>
                </div>
                <div v-if="row.cache_creation_1h_tokens > 0" class="flex items-center justify-between gap-4">
                  <span class="text-gray-400 flex items-center gap-1.5">
                    {{ t('admin.usage.cacheCreation1hTokens') }}
                    <span class="inline-flex items-center rounded px-1 py-px text-[10px] font-medium leading-tight bg-orange-500/20 text-orange-400 ring-1 ring-inset ring-orange-500/30">1h</span>
                  </span>
                  <span class="font-medium text-white">{{ row.cache_creation_1h_tokens.toLocaleString() }}</span>
                </div>
                <template v-for="bucket in [{ ttl: '30m', tokens: row.cache_creation_30m_tokens }, { ttl: '12h', tokens: row.cache_creation_12h_tokens }]" :key="bucket.ttl">
                  <div v-if="bucket.tokens > 0" class="flex items-center justify-between gap-4">
                    <span class="text-gray-400 flex items-center gap-1.5">
                      {{ t('admin.usage.cacheCreationTokens') }}
                      <span class="inline-flex items-center rounded px-1 py-px text-[10px] font-medium leading-tight bg-amber-500/20 text-amber-400 ring-1 ring-inset ring-amber-500/30">{{ bucket.ttl }}</span>
                    </span>
                    <span class="font-medium text-white">{{ bucket.tokens.toLocaleString() }}</span>
                  </div>
                </template>
              </template>
              <!-- 无明细时，只显示聚合值 -->
              <div v-else class="flex items-center justify-between gap-4">
                <span class="text-gray-400">{{ t('admin.usage.cacheCreationTokens') }}</span>
                <span class="font-medium text-white">{{ row.cache_creation_tokens.toLocaleString() }}</span>
              </div>
            </div>
            <div v-if="row.cache_ttl_overridden" class="flex items-center justify-between gap-4">
              <span class="text-gray-400 flex items-center gap-1.5">
                {{ t('usage.cacheTtlOverriddenLabel') }}
                <span class="inline-flex items-center rounded px-1 py-px text-[10px] font-medium leading-tight bg-rose-500/20 text-rose-400 ring-1 ring-inset ring-rose-500/30">R-{{ row.cache_creation_1h_tokens > 0 ? '5m' : '1H' }}</span>
              </span>
              <span class="font-medium text-rose-400">{{ row.cache_creation_1h_tokens > 0 ? t('usage.cacheTtlOverridden1h') : t('usage.cacheTtlOverridden5m') }}</span>
            </div>
            <div v-if="row.cache_read_tokens > 0" class="flex items-center justify-between gap-4">
              <span class="text-gray-400">{{ t('admin.usage.cacheReadTokens') }}</span>
              <span class="font-medium text-white">{{ row.cache_read_tokens.toLocaleString() }}</span>
            </div>
          </div>
          <div class="flex items-center justify-between gap-6 border-t border-gray-700 pt-1.5">
            <span class="text-gray-400">{{ t('usage.totalTokens') }}</span>
            <span class="font-semibold text-blue-400">{{ ((row.input_tokens || 0) + (row.output_tokens || 0) + (row.cache_creation_tokens || 0) + (row.cache_read_tokens || 0)).toLocaleString() }}</span>
          </div>
        </div>
        <div class="absolute right-full top-1/2 h-0 w-0 -translate-y-1/2 border-b-[6px] border-r-[6px] border-t-[6px] border-b-transparent border-r-gray-900 border-t-transparent dark:border-r-gray-800"></div>
      </div>
    </div>
  </Teleport>
</template>
