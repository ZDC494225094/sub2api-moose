import { createSharedComposable, useTimestamp } from '@vueuse/core'

export const requestTraceTitle = 'Claude 号池与溯源'

export const quotaWindows = [
  { key: 'five_hour', label: '5 小时' },
  { key: 'seven_day', label: '7 天总量' },
  { key: 'fable', label: 'Fable 7 天' },
] as const

// All visible quota rows share a single clock, disposed with the last row.
export const useQuotaClock = createSharedComposable(() => useTimestamp({ interval: 30_000 }))
