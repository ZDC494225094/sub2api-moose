<script setup lang="ts">
import { computed } from 'vue'
import QuotaMeter from './QuotaMeter.vue'
import type { TraceAccount } from './api'
import { quotaWindows } from './display'

const props = defineProps<{ account: TraceAccount }>()
const windows = computed(() => quotaWindows.flatMap(({ key, label }) => {
  const value = props.account[key]
  return value ? [{ key, label, value }] : []
}))
</script>

<template>
  <div class="quota-windows space-y-2">
    <QuotaMeter v-for="item in windows" :key="item.key" :label="item.label" :value="item.value" />
    <span v-if="!windows.length" class="text-xs text-gray-400">暂无额度数据</span>
  </div>
</template>

<style scoped>
.quota-windows { container-type: inline-size; }
</style>
