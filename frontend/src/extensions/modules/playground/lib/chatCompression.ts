import { ref, watch, type Ref } from 'vue'
import type { CompressionMode, CompressionResult, CompressionStatus } from './optimizeChatImage'

export interface CompressionRecord {
  name: string
  before: number
  after: number
  status: CompressionStatus
  method?: CompressionResult['method']
  from?: string
  to?: string
  time: number
}

export function compressFile(file: File, signal: AbortSignal, mode: CompressionMode = 'visual'): Promise<CompressionResult> {
  if (mode === 'off' || signal.aborted || file.size > 32 * 1024 * 1024 || !['image/jpeg', 'image/jpg', 'image/png', 'image/webp'].includes(file.type)) {
    return Promise.resolve({ status: 'skipped' })
  }
  return new Promise(resolve => {
    let worker: Worker | undefined
    const fail = () => finish({ status: 'failed' })
    const timer = window.setTimeout(fail, 15000)
    function finish(result: CompressionResult) {
      worker?.terminate()
      window.clearTimeout(timer)
      signal.removeEventListener('abort', fail)
      resolve(result)
    }
    try {
      worker = new Worker(new URL('./chatImage.worker.ts', import.meta.url), { type: 'module' })
      signal.addEventListener('abort', fail, { once: true })
      worker.onmessage = ({ data }: MessageEvent<CompressionResult>) => finish(data)
      worker.onerror = fail
      worker.onmessageerror = fail
      worker.postMessage({ file, mode })
    } catch {
      fail()
    }
  })
}

export function useCompressionHistory(account: Ref<number | undefined>) {
  const records = ref<CompressionRecord[]>([])
  const mode = ref<CompressionMode>('visual')
  const persistent = ref(true)
  const key = () => 'playground:compression:v1:' + account.value
  watch(account, id => {
    records.value = []
    mode.value = 'visual'
    persistent.value = !!id
    if (!id) return
    try {
      const data = JSON.parse(localStorage.getItem(key()) || '{}')
      // Keep the opt-out from the original on/off control.
      if (data.mode === 'off' || data.enabled === false) mode.value = 'off'
      else if (data.mode === 'lossless') mode.value = 'lossless'
      if (Array.isArray(data.records)) records.value = data.records.slice(0, 100).filter((item: CompressionRecord) =>
        item && typeof item.name === 'string' && Number.isFinite(item.before) && Number.isFinite(item.after) && Number.isFinite(item.time))
    } catch {
      persistent.value = false
    }
  }, { immediate: true, flush: 'sync' })
  function save() {
    if (!account.value) return
    try {
      localStorage.setItem(key(), JSON.stringify({ mode: mode.value, records: records.value }))
      persistent.value = true
    } catch {
      persistent.value = false
    }
  }
  function add(record: CompressionRecord) {
    records.value = [record, ...records.value.slice(0, 99)]
    save()
  }
  function clear() {
    records.value = []
    save()
  }
  function setMode(next: CompressionMode) {
    mode.value = next
    save()
  }
  return { mode, records, persistent, add, setMode, clear }
}
