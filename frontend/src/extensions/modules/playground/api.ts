import { apiClient } from '@/api/client'
import type { PaginatedResponse } from '@/types'
import type { UsageUpstreamState } from '@/utils/usageUpstreamState'

export type PlaygroundTraceMode = 'chat' | 'image' | 'video' | 'audio'
export type PlaygroundTraceStatus = 'running' | 'succeeded' | 'failed' | 'canceled'
export type PlaygroundTraceSource = 'playground' | 'canvas'

/** One HTTP call a run made: to this site's gateway or to a provider asset host. */
export interface PlaygroundTraceAttempt {
  seq: number
  kind: 'chat' | 'image' | 'video_submit' | 'video_poll' | 'audio' | 'asset_download' | string
  method: string
  target: 'gateway' | 'remote'
  /** Gateway path, or only the host name for remote asset downloads. */
  endpoint: string
  status?: number
  upstream_state?: UsageUpstreamState
  upstream_status?: number
  error_type?: string
  error?: string
  request_id?: string
  client_request_id?: string
  started_at: string
  duration_ms: number
  /** >1 when repeated status polls were folded into this entry. */
  count?: number
}

export interface PlaygroundTraceUsage {
  records: number
  input_tokens: number
  output_tokens: number
  actual_cost: number
  usage_log_ids?: number[]
}

export interface PlaygroundTrace {
  id: number
  run_id: string
  source: PlaygroundTraceSource
  mode: PlaygroundTraceMode
  model: string
  api_key_id?: number
  api_key_name?: string
  api_key_deleted?: boolean
  group_id?: number
  group_name?: string
  platform?: string
  status: PlaygroundTraceStatus
  stage: string
  failure_stage?: string
  upstream_state: UsageUpstreamState
  gateway_status?: number
  upstream_status?: number
  error_category?: string
  error_message?: string
  upstream_task_id?: string
  request_count: number
  output_count: number
  attempts?: PlaygroundTraceAttempt[]
  duration_ms?: number
  created_at: string
  updated_at: string
  completed_at?: string
  usage?: PlaygroundTraceUsage
  error_log_ids?: number[]
}

export interface PlaygroundTraceListParams {
  page?: number
  page_size?: number
  start_date?: string
  end_date?: string
  mode?: PlaygroundTraceMode | ''
  status?: PlaygroundTraceStatus | ''
  upstream_state?: UsageUpstreamState | ''
  source?: PlaygroundTraceSource | ''
  model?: string
  api_key_id?: number | null
}

function compactParams(params: PlaygroundTraceListParams): Record<string, unknown> {
  const out: Record<string, unknown> = {}
  for (const [key, value] of Object.entries(params)) {
    if (value === '' || value === null || value === undefined) continue
    out[key] = value
  }
  return out
}

export async function listPlaygroundTraces(
  params: PlaygroundTraceListParams,
  signal?: AbortSignal,
): Promise<PaginatedResponse<PlaygroundTrace>> {
  const { data } = await apiClient.get<PaginatedResponse<PlaygroundTrace>>('/playground/traces', {
    params: compactParams(params),
    signal,
  })
  return data
}

export async function getPlaygroundTrace(id: number, signal?: AbortSignal): Promise<PlaygroundTrace> {
  const { data } = await apiClient.get<PlaygroundTrace>(`/playground/traces/${id}`, { signal })
  return data
}
