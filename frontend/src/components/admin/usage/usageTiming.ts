import type { AdminUsageLog } from '@/types'

type Direction = 'inbound' | 'server' | 'outbound' | 'upstream' | 'downstream' | 'other' | 'forward'
type TimingRow = Pick<AdminUsageLog, 'request_timing' | 'duration_ms' | 'first_token_ms' | 'run'>

export interface TimingStage {
  direction: Direction
  key: string
  ms: number
  percent: number
}

export function validTime(value: number | null | undefined): value is number {
  return value != null && Number.isFinite(value) && value >= 0
}

// Preserve the original forward duration for TPS, exports and historical rows.
export function measuredTiming(row: TimingRow) {
  return row.request_timing && validTime(row.request_timing.total_ms) ? row.request_timing : null
}

export function analyzeTiming(row: TimingRow) {
  const timing = measuredTiming(row)
  const total = timing?.total_ms ?? row.duration_ms
  const stages: TimingStage[] = []
  let beforeBody: TimingStage | null = null
  let firstBodyMs: number | undefined
  const add = (direction: Direction, key: string, ms?: number | null) => {
    if (!validTime(ms)) return
    stages.push({ direction, key, ms, percent: total && total > 0 ? ms * 100 / total : 0 })
  }

  if (timing) {
    add('inbound', 'read', timing.read_ms)
    add('server', 'prepare', timing.prepare_ms)
    add('server', 'imageQueue', timing.image_queue_ms)
    add('server', 'userQueue', timing.user_queue_ms)
    add('server', 'accountQueue', timing.account_queue_ms)
    add('server', 'messageQueue', timing.message_queue_ms)
    add('server', timing.prepare_ms == null ? 'preForward' : 'route', timing.route_ms)
    add('outbound', 'previous', timing.previous_ms)
    add('outbound', timing.reused ? 'reuse' : 'connect', timing.connect_ms)
    add('outbound', timing.connect_ms == null ? 'connectSend' : 'send', timing.send_ms)
    // Custom transports can omit httptrace callbacks. Keep the combined
    // interval instead of assigning an unmeasured send to provider processing.
    add('upstream', timing.send_ms == null ? 'call' : 'wait', timing.wait_ms)
    add('upstream', timing.websocket ? 'frameWait' : 'bodyWait', timing.body_wait_ms)
    if (validTime(timing.body_wait_ms)) {
      firstBodyMs = stages.reduce((sum, stage) => sum + stage.ms, 0)
      beforeBody = longestStage(stages)
    }
    add('upstream', 'emptyWait', timing.empty_wait_ms)
    add('upstream', 'streamRead', timing.stream_read_ms)
    add('server', 'output', timing.output_ms)
    add('downstream', 'write', timing.write_ms)
    const remainder = timing.total_ms - stages.reduce((sum, stage) => sum + stage.ms, 0)
    if (remainder > 0) add('other', 'other', remainder)
  } else if (validTime(total) && validTime(row.first_token_ms) && row.first_token_ms <= total && !row.run) {
    add('forward', 'beforeToken', row.first_token_ms)
    add('forward', 'afterToken', total - row.first_token_ms)
  }

  return { timing, stages, longest: longestStage(stages), beforeBody, firstBodyMs }
}

function longestStage(stages: TimingStage[]) {
  return stages.reduce<TimingStage | null>((largest, stage) =>
    stage.ms > (largest?.ms ?? 0) ? stage : largest, null)
}

export function formatDuration(ms: number | null | undefined): string {
  if (!validTime(ms)) return '-'
  if (ms < 1000) return `${ms}ms`
  if (ms < 60_000) return `${(ms / 1000).toFixed(2)}s`
  const totalSec = Math.round(ms / 1000)
  if (totalSec < 3600) return `${Math.floor(totalSec / 60)}m ${totalSec % 60}s`
  return `${Math.floor(totalSec / 3600)}h ${Math.floor((totalSec % 3600) / 60)}m`
}
