import type { PlaygroundTraceAttempt, PlaygroundTraceStatus } from '../api'

// i18n keys live under `playgroundRecords` in the custom locale module.

const KNOWN_MODES = ['chat', 'image', 'video', 'audio']
const KNOWN_STATUSES = ['running', 'succeeded', 'failed', 'canceled']
const KNOWN_STAGES = [
  'validation',
  'billing',
  'task_persist',
  'queued',
  'reference_upload',
  'upstream_submit',
  'upstream_poll',
  'result_store',
  'completed',
]
const KNOWN_CATEGORIES = [
  'canceled',
  'timeout',
  'invalid_request',
  'auth',
  'permission',
  'quota',
  'rate_limit',
  'no_account',
  'gateway',
  'upstream',
  'network',
  'result_download',
  'storage',
  'interrupted',
  'internal',
  'unknown',
]
const KNOWN_ATTEMPT_KINDS = ['chat', 'image', 'video_submit', 'video_poll', 'audio', 'asset_download']

export function modeLabelKey(mode?: string): string {
  return mode && KNOWN_MODES.includes(mode) ? `playgroundRecords.modes.${mode}` : 'playgroundRecords.modes.unknown'
}

export function sourceLabelKey(source?: string): string {
  return source === 'canvas' ? 'playgroundRecords.sources.canvas' : 'playgroundRecords.sources.playground'
}

export function statusLabelKey(status?: string): string {
  return status && KNOWN_STATUSES.includes(status) ? `playgroundRecords.statuses.${status}` : 'playgroundRecords.statuses.running'
}

export function statusBadgeClass(status?: PlaygroundTraceStatus | string): string {
  switch (status) {
    case 'succeeded':
      return 'bg-emerald-50 text-emerald-700 ring-emerald-600/20 dark:bg-emerald-500/10 dark:text-emerald-300 dark:ring-emerald-400/30'
    case 'failed':
      return 'bg-rose-50 text-rose-700 ring-rose-600/20 dark:bg-rose-500/10 dark:text-rose-300 dark:ring-rose-400/30'
    case 'canceled':
      return 'bg-gray-100 text-gray-600 ring-gray-500/20 dark:bg-white/5 dark:text-gray-300 dark:ring-white/10'
    default:
      return 'bg-sky-50 text-sky-700 ring-sky-600/20 dark:bg-sky-500/10 dark:text-sky-300 dark:ring-sky-400/30'
  }
}

export function stageLabelKey(stage?: string): string {
  return stage && KNOWN_STAGES.includes(stage) ? `playgroundRecords.stages.${stage}` : 'playgroundRecords.stages.unknown'
}

export function categoryLabelKey(category?: string): string {
  return category && KNOWN_CATEGORIES.includes(category)
    ? `playgroundRecords.categories.${category}`
    : 'playgroundRecords.categories.unknown'
}

export function attemptKindLabelKey(kind?: string): string {
  return kind && KNOWN_ATTEMPT_KINDS.includes(kind) ? `playgroundRecords.attemptKinds.${kind}` : 'playgroundRecords.attemptKinds.other'
}

export function httpStatusClass(status?: number): string {
  if (!status) return 'text-gray-400 dark:text-gray-500'
  if (status >= 200 && status < 300) return 'text-emerald-600 dark:text-emerald-400'
  if (status >= 400 && status < 500) return 'text-amber-600 dark:text-amber-400'
  return 'text-rose-600 dark:text-rose-400'
}

export function formatDurationMs(value?: number | null): string {
  if (value == null || !Number.isFinite(value) || value < 0) return '-'
  if (value < 1000) return Math.round(value) + ' ms'
  const seconds = value / 1000
  if (seconds < 60) return seconds.toFixed(seconds < 10 ? 1 : 0) + ' s'
  const minutes = Math.floor(seconds / 60)
  const rest = Math.round(seconds - minutes * 60)
  return rest > 0 ? minutes + ' min ' + rest + ' s' : minutes + ' min'
}

export function formatCost(value?: number | null): string {
  if (value == null || !Number.isFinite(value)) return '-'
  if (value === 0) return '$0'
  return '$' + (value < 0.01 ? value.toFixed(6) : value.toFixed(4))
}

export function attemptHasError(attempt: PlaygroundTraceAttempt): boolean {
  return Boolean(attempt.error) || (attempt.status != null && attempt.status >= 400)
}

export type PipelineStepState = 'done' | 'failed' | 'current' | 'pending'

export interface PipelineStep {
  stage: string
  state: PipelineStepState
}

const PRE_RUN_STAGES = ['validation', 'billing', 'task_persist']

/**
 * The stages a run of this mode walks through, marked against the ledger row.
 * Rejections before the run started show only the stage that refused them.
 */
export function stagePipeline(mode: string, status: string, stage: string, failureStage?: string): PipelineStep[] {
  const failedAt = failureStage || (status === 'failed' || status === 'canceled' ? stage : '')
  if (failedAt && PRE_RUN_STAGES.includes(failedAt)) {
    return [{ stage: failedAt, state: 'failed' }]
  }
  const stages =
    mode === 'video'
      ? ['queued', 'reference_upload', 'upstream_submit', 'upstream_poll', 'result_store', 'completed']
      : mode === 'image'
        ? ['queued', 'upstream_submit', 'result_store', 'completed']
        : ['queued', 'upstream_submit', 'completed']
  const marker = status === 'succeeded' ? 'completed' : failedAt || stage
  const markerIndex = Math.max(0, stages.indexOf(marker))
  return stages.map((name, index): PipelineStep => {
    if (status === 'succeeded' || index < markerIndex) return { stage: name, state: 'done' }
    if (index === markerIndex) {
      return { stage: name, state: status === 'failed' || status === 'canceled' ? 'failed' : 'current' }
    }
    return { stage: name, state: 'pending' }
  })
}
