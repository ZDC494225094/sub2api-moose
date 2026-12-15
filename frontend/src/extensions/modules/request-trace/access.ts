import { shallowRef } from 'vue'
import { useAuthStore } from '@/stores/auth'
import { useExtensionStore } from '@/extensions/store'
import { traceAPI } from './api'

// Shared by the sidebar and the usage table. Only the sidebar requests the
// flag, once per layout mount, never once per row.
export const traceAccess = shallowRef({ user: false, admin: false })
let revision = 0

export async function refreshTraceAccess() {
  const current = ++revision
  const auth = useAuthStore()
  const enabled = useExtensionStore().enabled('request-trace') && !!auth.user?.id
  const admin = enabled && auth.isAdmin
  traceAccess.value = { user: false, admin }
  if (!enabled) return
  const user = await traceAPI.access().catch(() => false)
  if (current === revision) traceAccess.value = { user, admin }
}
