import type { AdminErrorDiagnostic } from '@/types'
import type { OpsErrorDetail, OpsImageSignals, OpsUpstreamErrorEvent } from '@/api/admin/ops'

type Translate = (key: string, params?: Record<string, number | string>) => string
type ErrorRow = {
  status_code?: number | null
  error_diagnostic?: AdminErrorDiagnostic
  phase?: string
  message?: string
  error_phase?: string | null
  error_message?: string | null
}

const imagePermission = 'image generation is not enabled for this group'
const genericMessage = /^(?:(?:upstream )?service (?:temporarily )?unavailable|upstream request failed(?: after retries)?|upstream gateway error|bad gateway|internal server error|(?:error code:\s*|http )?[45]\d{2})[.!]?$/i

function readableMessage(value: unknown): string {
  if (typeof value !== 'string') return ''
  const text = value.trim()
  if (!text || text === 'null' || text.startsWith('[') || text.startsWith('<')) return ''
  if (!text.startsWith('{')) return text
  try {
    const parsed = JSON.parse(text)
    const message = parsed.error?.message || parsed.message || parsed.detail || parsed.error?.code || parsed.error
    return typeof message === 'string' ? message.trim() : ''
  } catch {
    return ''
  }
}

export function attemptMessage(event: OpsUpstreamErrorEvent): string {
  const candidates = [event.message, event.detail, event.upstream_response_body, event.reason].map(readableMessage)
  return candidates.find(text => text && !genericMessage.test(text)) || candidates.find(Boolean) || ''
}

export function detailDiagnostic(detail: OpsErrorDetail, events: OpsUpstreamErrorEvent[]): AdminErrorDiagnostic {
  if (detail.error_diagnostic) return detail.error_diagnostic
  const dropped = events[0]?.dropped_earlier_attempts || 0
  const result: AdminErrorDiagnostic = {
    log_id: detail.id,
    attempt_count: dropped + events.length,
    account_count: !dropped && events.every(event => event.account_id) ? new Set(events.map(event => event.account_id)).size : undefined,
    upstream_status: detail.upstream_status_code || undefined
  }
  for (let index = events.length - 1; index >= 0; index--) {
    const event = events[index]
    const message = attemptMessage(event)
    if (message && !genericMessage.test(message)) {
      result.evidence = { message, attempt: index + dropped + 1, status: event.upstream_status_code, account_id: event.account_id }
      return result
    }
    if (event.stage === 'account_auth') break
  }
  const message = attemptMessage({ message: detail.upstream_error_message, detail: detail.upstream_error_detail })
  if (message && !genericMessage.test(message)) result.evidence = { message, status: result.upstream_status }
  return result
}

export function describeError(row: ErrorRow, translate: Translate) {
  const diagnostic = row.error_diagnostic
  const evidence = diagnostic?.evidence
  const phase = row.error_phase || row.phase
  const response = readableMessage(row.error_message || row.message)
  const status = evidence?.status || diagnostic?.upstream_status
  const upstream = !!(evidence || status || diagnostic?.attempt_count || phase === 'upstream')
  const message = evidence?.message || response
  const key = 'admin.ops.errorDiagnostic.'
  const meta: string[] = []
  if (diagnostic?.attempt_count) {
    const count = diagnostic.attempt_count
    const accounts = diagnostic.account_count
    if (count > 1) {
      if (accounts === 1) meta.push(translate(key + 'sameAccount', { count }))
      else if (accounts) meta.push(translate(key + 'manyAccounts', { count, accounts }))
      else meta.push(translate(key + 'attempts', { count }))
    }
    if (evidence?.attempt && evidence.attempt !== count) meta.push(translate(key + 'earlier', { attempt: evidence.attempt }))
  }
  if (evidence?.account_id) meta.push(`#${evidence.account_id}`)
  if (status) meta.push(translate(key + 'upstreamStatus', { status }))

  let reason = ''
  if (message.toLowerCase() === imagePermission) reason = upstream ? 'imageUpstream' : 'imageLocal'
  else if (phase === 'account_auth') reason = 'accountAuth'
  else if (upstream && /^(?:upstream )?access forbidden(?:, please contact administrator)?[.!]?$/i.test(message)) reason = 'forbidden'
  else if (/context deadline exceeded|i\/o timeout|timed out/i.test(message)) reason = 'timeout'
  else if (/connection refused/i.test(message)) reason = 'connection'
  else if (!message || genericMessage.test(message)) {
    if (phase === 'network') reason = 'network'
    else if (upstream) {
      switch (status) {
        case 401: reason = 'unauthorized'; break
        case 403: reason = 'forbidden'; break
        case 413: reason = 'tooLarge'; break
        case 429: reason = 'rateLimit'; break
        case 408: case 504: reason = 'timeout'; break
        default: reason = 'upstreamUnknown'
      }
    } else if (phase === 'routing') reason = 'routing'
    else reason = 'unknown'
  }
  return {
    title: reason ? translate(key + 'reason.' + reason) : message,
    meta: meta.join(' · '),
    hint: reason ? translate(key + 'hint.' + reason) : '',
    message: evidence?.message,
    imageUpstream: reason === 'imageUpstream'
  }
}

export function imageSignalLabels(signals: OpsImageSignals, translate: Translate): string[] {
  const labels: string[] = []
  if (signals.image_model) labels.push(translate('admin.ops.errorDiagnostic.imageModel'))
  if (signals.hosted) labels.push('tools: image_generation')
  if (signals.namespace) labels.push('tools: image_gen (namespace)')
  if (signals.image_function) labels.push(translate('admin.ops.errorDiagnostic.imageFunction'))
  if (signals.additional_tools) labels.push('input: additional_tools')
  if (signals.tool_choice) labels.push('tool_choice')
  return labels
}
