// Moved verbatim from PlaygroundView.vue by the module split; keep it free of component state.
import { type PlaygroundRun, type PlaygroundRunRequest, type PlaygroundRunTraceSummary } from '@/api/playground'
import type { PlaygroundRestorableRunRequest } from '../types'

export function markRunErrorHandled(error: unknown, message: string): Error {
  const handledError = error instanceof Error ? error : new Error(message)
  Object.defineProperty(handledError, '__playgroundHandled', {
    value: true,
    configurable: true
  })
  return handledError
}

export function isHandledRunError(error: unknown): boolean {
  return Boolean(error && typeof error === 'object' && (error as Record<string, unknown>).__playgroundHandled)
}

export function playgroundRequestStatus(error: unknown): number {
  if (!error || typeof error !== 'object') return 0
  const status = Number((error as Record<string, unknown>).status)
  return Number.isFinite(status) ? status : 0
}

export function sleep(ms: number, signal?: AbortSignal): Promise<void> {
  if (signal?.aborted) return Promise.reject(new DOMException('Aborted', 'AbortError'))
  return new Promise((resolve, reject) => {
    const timeout = window.setTimeout(() => {
      signal?.removeEventListener('abort', onAbort)
      resolve()
    }, ms)
    const onAbort = () => {
      window.clearTimeout(timeout)
      reject(new DOMException('Aborted', 'AbortError'))
    }
    signal?.addEventListener('abort', onAbort, { once: true })
  })
}

export function isTerminalPlaygroundRun(run: PlaygroundRun): boolean {
  return run.status === 'succeeded' || run.status === 'failed' || run.status === 'canceled'
}

// Diagnosis for a failure surfaced as an exception: the backend trace when the
// run finished, otherwise a start rejection (4xx) that never left this site.
export function runDiagnosisFromError(error: unknown): PlaygroundRunTraceSummary | undefined {
  if (error && typeof error === 'object') {
    const trace = (error as Record<string, unknown>).__playgroundTrace
    if (trace && typeof trace === 'object') return trace as PlaygroundRunTraceSummary
  }
  const status = playgroundRequestStatus(error)
  if (status >= 400 && status < 500) {
    return {
      failureStage: status === 400 ? 'validation' : undefined,
      upstreamState: 'not_sent',
      gatewayStatus: status,
      errorCategory: status === 400 ? 'invalid_request' : status === 403 ? 'permission' : undefined
    }
  }
  return undefined
}

export function stripRunAPIKey(request: PlaygroundRunRequest): PlaygroundRestorableRunRequest {
  const { apiKey: _apiKey, ...rest } = request
  return rest
}
