<script setup lang="ts">
import QuotaMeter from './QuotaMeter.vue'
import type { TraceAccount } from './api'
defineProps<{ account: TraceAccount }>()
</script>

<template>
  <div class="grid grid-cols-2 gap-4">
    <QuotaMeter v-if="account.five_hour" label="5 小时" :value="account.five_hour" />
    <QuotaMeter v-if="account.seven_day" label="7 天" :value="account.seven_day" />
    <QuotaMeter v-if="account.fable" label="Fable" :value="account.fable" />
    <span v-if="!account.five_hour && !account.seven_day && !account.fable" class="col-span-full text-xs text-gray-400">暂无额度数据</span>
  </div>
</template>
