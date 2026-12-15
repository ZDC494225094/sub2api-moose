import { computed, shallowRef, watch } from 'vue'
import { useAuthStore } from '@/stores/auth'
import { useExtensionStore } from '@/extensions/store'
import type { AdminUsageLog } from '@/types'
import { traceAPI } from './api'

// Shared by the sidebar and the usage table. Only the sidebar requests the
// flag, once per layout mount, never once per row.
export const traceAccess = shallowRef({ user: false, admin: false, userId: 0 })
let revision = 0

export async function refreshTraceAccess() {
  const current = ++revision
  const auth = useAuthStore()
  const userId = auth.user?.id ?? 0
  const enabled = useExtensionStore().enabled('request-trace') && !!userId
  const admin = enabled && auth.isAdmin
  traceAccess.value = { user: false, admin, userId }
  if (!enabled) return
  const user = await traceAPI.access().catch(() => false)
  if (current === revision) traceAccess.value = { user, admin, userId }
}

type UsageRow = Pick<AdminUsageLog, 'id' | 'run' | 'request_kind'>

function isUsageRecord(row: UsageRow) {
  return Number.isSafeInteger(row.id) && row.id > 0 && !row.run && row.request_kind !== 'error'
}

export function useUsageTraceLinks(props: { data: UsageRow[]; loading: boolean; showAccountBilling: boolean }) {
  const tracePath = computed(() => {
    if (props.showAccountBilling) return traceAccess.value.admin ? '/admin/request-trace' : ''
    return traceAccess.value.user ? '/request-trace' : ''
  })
  const linked = shallowRef(new Set<number>())
  watch(
    [tracePath, () => traceAccess.value.userId, () => props.data, () => props.loading],
    async (_, __, onCleanup) => {
      linked.value = new Set()
      if (!tracePath.value || props.loading) return

      const ids = [...new Set(props.data.filter(isUsageRecord).map(row => row.id))]
      if (!ids.length) return
      const controller = new AbortController()
      onCleanup(() => controller.abort())
      const result = await traceAPI.linkedUsageIds(props.showAccountBilling, ids, controller.signal).catch(() => [])
      if (!controller.signal.aborted) linked.value = new Set(result)
    },
    { immediate: true },
  )

  // Failed runs and errors can share a numeric ID with a successful usage log.
  const canTrace = (row: UsageRow) => isUsageRecord(row) && linked.value.has(row.id)
  return { tracePath, canTrace }
}
