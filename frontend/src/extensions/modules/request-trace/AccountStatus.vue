<script setup lang="ts">
import type { TraceAccount } from './api'

defineProps<{ account?: TraceAccount }>()
</script>

<template>
  <span v-if="!account" class="text-xs text-gray-400">暂无状态</span>
  <span v-else-if="account.status === 'banned'" class="badge badge-danger">已停用</span>
  <span v-else-if="account.verification_pending" class="badge badge-warning">待验证</span>
  <span v-else-if="account.status === 'limited'" class="badge badge-warning">受限</span>
  <span v-else-if="account.schedulable" class="badge badge-success">可用</span>
  <span v-else class="badge badge-gray">暂不可用</span>
</template>
