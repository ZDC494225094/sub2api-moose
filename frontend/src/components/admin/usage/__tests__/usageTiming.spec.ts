import { describe, expect, it } from 'vitest'
import { analyzeTiming } from '../usageTiming'

const original = { duration_ms: 6000, first_token_ms: 1200 }

describe('usage timing breakdown', () => {
  it('counts retries and each transfer interval once, locating startup and streaming bottlenecks separately', () => {
    const detail = analyzeTiming({
      ...original,
      request_timing: {
        total_ms: 10_000, attempts: 2, read_ms: 20, prepare_ms: 40, route_ms: 40,
        user_queue_ms: 800, account_queue_ms: 300, message_queue_ms: 200, image_queue_ms: 100,
        previous_ms: 2500, reused: true, connect_ms: 0, send_ms: 20, wait_ms: 230,
        body_wait_ms: 750, stream_read_ms: 4300, output_ms: 500, write_ms: 200,
        first_write_ms: 5100, max_read_gap_ms: 2200,
      },
    })
    expect(detail.longest).toMatchObject({ key: 'streamRead', percent: 43 })
    expect(detail.beforeBody).toMatchObject({ key: 'previous', percent: 25 })
    expect(detail.firstBodyMs).toBe(5000)
    expect(detail.stages).toContainEqual(expect.objectContaining({ key: 'reuse', ms: 0 }))
    expect(detail.stages.reduce((sum, stage) => sum + stage.ms, 0)).toBe(10_000)
    expect(detail.stages.some(stage => stage.key === 'other')).toBe(false)
  })

  it('shows the combined call when the transport supplies no connection or send markers', () => {
    const detail = analyzeTiming({
      ...original, request_timing: { total_ms: 3000, attempts: 1, wait_ms: 2800, route_ms: 50 },
    })
    expect(detail.stages.map(stage => stage.key)).toEqual(['preForward', 'call', 'other'])
    expect(detail.stages[2].ms).toBe(150)
    expect(detail.beforeBody).toBeNull()
  })

  it('does not report a first chunk when an upstream read timed out after the headers', () => {
    const detail = analyzeTiming({
      ...original, request_timing: { total_ms: 1050, attempts: 1, wait_ms: 50, empty_wait_ms: 1000 },
    })
    expect(detail.longest?.key).toBe('emptyWait')
    expect(detail.firstBodyMs).toBeUndefined()
    expect(detail.beforeBody).toBeNull()
  })

  it('uses WebSocket frame labels and does not fabricate a client write for a terminal-only response', () => {
    const detail = analyzeTiming({
      ...original, request_timing: { total_ms: 500, attempts: 1, websocket: true, until_terminal: true, body_wait_ms: 500 },
    })
    expect(detail.stages.map(stage => stage.key)).toEqual(['frameWait'])
    expect(detail.beforeBody).toBe(detail.longest)
  })

  it('splits historical timing only when both timestamps belong to a valid interval', () => {
    expect(analyzeTiming(original).stages.map(stage => stage.ms)).toEqual([1200, 4800])
    expect(analyzeTiming({ ...original, first_token_ms: null }).stages).toEqual([])
    expect(analyzeTiming({ ...original, duration_ms: 50 }).stages).toEqual([])
    expect(analyzeTiming({ ...original, first_token_ms: -2 }).stages).toEqual([])
    const zero = analyzeTiming({ ...original, request_timing: { total_ms: 0, attempts: 0, read_ms: 0 } })
    expect(zero.stages[0]).toMatchObject({ ms: 0, percent: 0 })
    expect(zero.longest).toBeNull()
  })
})
