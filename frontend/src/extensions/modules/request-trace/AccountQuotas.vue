<script setup lang="ts">
import QuotaMeter from './QuotaMeter.vue'
import type { TraceAccount } from './api'
import { quotaWindows } from './display'
defineProps<{ account: TraceAccount }>()
</script>

<template>
  <div class="grid grid-cols-2 gap-4">
    <template v-for="window in quotaWindows" :key="window.key">
      <QuotaMeter v-if="account[window.key]" :label="window.label" :value="account[window.key]" />
    </template>
    <span v-if="!account.five_hour && !account.seven_day && !account.fable" class="col-span-full text-xs text-gray-400">暂无额度数据</span>
  </div>
</template>
