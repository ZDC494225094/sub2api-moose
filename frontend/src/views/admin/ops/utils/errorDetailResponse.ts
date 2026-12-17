import type { OpsErrorDetail, OpsUpstreamErrorEvent } from '@/api/admin/ops'

const GENERIC_UPSTREAM_MESSAGES = new Set([
  'upstream request failed',
  'upstream request failed after retries',
  'upstream gateway error',
  'service temporarily unavailable',
  'upstream service temporarily unavailable'
])

type ParsedGatewayError = {
  type: string
  message: string
}

function parseGatewayErrorBody(raw: string): ParsedGatewayError | null {
  const text = String(raw || '').trim()
  if (!text) return null

  try {
    const parsed = JSON.parse(text) as Record<string, any>
    const err = parsed?.error as Record<string, any> | undefined
    if (!err || typeof err !== 'object') return null

    const type = typeof err.type === 'string' ? err.type.trim() : ''
    const message = typeof err.message === 'string' ? err.message.trim() : ''
    if (!type && !message) return null

    return { type, message }
  } catch {
    return null
  }
}

function isGenericGatewayUpstreamError(raw: string): boolean {
  const parsed = parseGatewayErrorBody(raw)
  if (!parsed) return false
  if (parsed.type !== 'upstream_error' && parsed.type !== 'api_error' && parsed.type !== 'service_unavailable') return false
  return GENERIC_UPSTREAM_MESSAGES.has(parsed.message.toLowerCase())
}

export function resolveUpstreamPayload(
  detail: Pick<OpsErrorDetail, 'upstream_error_detail' | 'upstream_errors' | 'upstream_error_message'> | null | undefined
): string {
  if (!detail) return ''

  const candidates = [
    detail.upstream_error_detail,
    JSON.stringify(parseUpstreamEvents(detail.upstream_errors)),
    detail.upstream_error_message
  ]

  for (const candidate of candidates) {
    const payload = String(candidate || '').trim()
    if (!payload) continue

    // Normalize common "empty but present" JSON placeholders.
    if (payload === '[]' || payload === '{}' || payload.toLowerCase() === 'null') {
      continue
    }

    return payload
  }

  return ''
}

export function resolvePrimaryResponseBody(
  detail: OpsErrorDetail | null,
  errorType?: 'request' | 'upstream'
): string {
  if (!detail) return ''

  const upstreamPayload = resolveUpstreamPayload(detail)
  const errorBody = String(detail.error_body || '').trim()

  if (errorType === 'upstream') {
    return upstreamPayload || errorBody
  }

  if (!errorBody) {
    return upstreamPayload
  }

  // For request detail modal, keep client-visible body by default.
  // But if that body is a generic gateway wrapper, show upstream payload first.
  if (upstreamPayload && isGenericGatewayUpstreamError(errorBody)) {
    return upstreamPayload
  }

  return errorBody
}

export interface ReportedHeaderGroup {
  /** 稳定 key：账号 + 请求头内容 */
  key: string
  accountId: number | null
  accountName: string
  headers: Array<{ name: string; value: string }>
}

// Historical URLs can include credentials and custom path segments. Keep only
// the HTTP origin and known endpoint suffixes in both the timeline and JSON.
function safeUpstreamUrl(raw: unknown): string | undefined {
  if (typeof raw !== 'string' || !/^https?:\/\/[^/\\?#\s]/i.test(raw)) return undefined
  try {
    const url = new URL(raw)
    const endpoint = url.pathname.match(/\/(?:v1\/)?(?:responses(?:\/compact)?|chat\/completions|messages)$/)
    return url.origin + (endpoint?.[0] || '')
  } catch {
    return undefined
  }
}

export function parseUpstreamEvents(raw: string | null | undefined): OpsUpstreamErrorEvent[] {
  if (!raw) return []
  try {
    const parsed: unknown = JSON.parse(raw, (key, value) => {
      if (key === 'upstream_url') return safeUpstreamUrl(value)
      if (key === 'upstream_model' || key === 'cf_ray' || key === 'requested_reasoning_effort' || key === 'upstream_reasoning_effort') {
        return typeof value === 'string' ? value.trim() : undefined
      }
      return value
    })
    if (Array.isArray(parsed)) return parsed.filter(event => event && typeof event === 'object' && !Array.isArray(event))
  } catch {
    return []
  }
  return []
}

/**
 * 从错误记录的上游事件里提取"身份上报请求头"（账号请求头覆写变量实际发出的值）。
 * 同一账号、内容相同的多次尝试合并为一组；没有上报时返回空数组。
 */
export function extractReportedHeaderGroups(
  upstreamErrors: string | OpsUpstreamErrorEvent[] | null | undefined
): ReportedHeaderGroup[] {
  const events = Array.isArray(upstreamErrors) ? upstreamErrors : parseUpstreamEvents(upstreamErrors)

  const groups: ReportedHeaderGroup[] = []
  const seen = new Set<string>()
  for (const raw of events) {
    const reported = raw?.reported_headers
    if (!raw || !reported || typeof reported !== 'object' || Array.isArray(reported)) continue
    const headers = Object.entries(reported)
      .filter(([name, value]) => !!name && typeof value === 'string' && value !== '')
      .map(([name, value]) => ({ name, value }))
      .sort((a, b) => a.name.localeCompare(b.name))
    if (!headers.length) continue
    const accountId = typeof raw.account_id === 'number' && raw.account_id > 0 ? raw.account_id : null
    const key = JSON.stringify([accountId, headers])
    if (seen.has(key)) continue
    seen.add(key)
    groups.push({ key, accountId, accountName: String(raw.account_name || '').trim(), headers })
  }
  return groups
}
