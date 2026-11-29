const i18nT = (key: string, params?: Record<string, unknown>) =>
  params ? `${key}:${Object.entries(params).map(([name, value]) => `${name}=${value}`).join(',')}` : key

vi.mock('vue-i18n', async (importOriginal) => {
  const actual = await importOriginal<typeof import('vue-i18n')>()
  return {
    ...actual,
    useI18n: () => ({ t: i18nT, te: () => true, locale: { value: 'zh' } }),
  }
})

import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import RelayPulseMatrix from '../RelayPulseMatrix.vue'
import type { MonitorHealth, MonitorMatrixRow, MonitorMetric, MonitorProbeSummary } from '@/api/channelMonitorV2'

const unknownHealth: MonitorHealth = { overall: 'unknown', error_rate: 'unknown', ttft: 'unknown', minimum_sample: 50 }
const scoredHealth: MonitorHealth = { ...unknownHealth, overall: 'healthy', error_rate: 'healthy', score: 95, error_rate_score: 100 }

function metric(requests: number): MonitorMetric {
  return {
    success_requests: requests,
    error_requests: 0,
    request_count: requests,
    token_count: 0,
    rpm: 0,
    tpm: 0,
    error_rate: 0,
    cache_rate: 0,
    cache_rate_numerator: 0,
    cache_rate_denominator: 0,
    ttft: { sample_count: 0, p50_ms: null, p95_ms: null, avg_ms: null },
    duration: { sample_count: 0, p50_ms: null, p95_ms: null, avg_ms: null },
  }
}

function probe(status: MonitorProbeSummary['status'], success: number, failure: number): MonitorProbeSummary {
  return { count: success + failure, success, failure, status, avg_ttft_ms: 820, avg_duration_ms: 1300 }
}

const coverage = {
  requested_start: '2026-11-29T10:00:00Z',
  requested_end: '2026-11-29T10:04:00Z',
  coverage_start: '2026-11-29T10:00:00Z',
  data_through: '2026-11-29T10:04:00Z',
  computed_at: '2026-11-29T10:04:00Z',
  aggregation_lag_seconds: 0,
  coverage_complete: true,
  bucket_seconds: 60,
}

function row(): MonitorMatrixRow {
  return {
    platform: 'openai',
    group_id: 1,
    group_name: 'Alpha',
    model: 'gpt-4o-mini',
    metrics: metric(1),
    health: unknownHealth,
    probe: probe('warning', 3, 1),
    buckets: [
      // Real traffic scored: passive colour wins, probe only adds tooltip lines.
      { bucket_start: '2026-11-29T10:00:00Z', metrics: metric(80), health: scoredHealth, probe: probe('critical', 0, 1) },
      // Idle bucket: coloured by the probe.
      { bucket_start: '2026-11-29T10:01:00Z', metrics: metric(0), health: unknownHealth, probe: probe('healthy', 2, 0) },
      { bucket_start: '2026-11-29T10:02:00Z', metrics: metric(0), health: unknownHealth, probe: probe('critical', 0, 1) },
    ],
  }
}

describe('RelayPulseMatrix active probe overlay', () => {
  it('paints idle buckets from probe results with a marker and keeps scored buckets passive', () => {
    const wrapper = mount(RelayPulseMatrix, { props: { rows: [row()], coverage, healthMode: 'overall' } })
    const cells = wrapper.findAll('.pulse-cell')
    expect(cells).toHaveLength(4)
    expect(cells[0].classes()).toContain('health-score10')
    expect(cells[0].classes()).not.toContain('is-probe')
    expect(cells[1].classes()).toEqual(expect.arrayContaining(['health-score10', 'is-probe']))
    expect(cells[2].classes()).toEqual(expect.arrayContaining(['health-score1', 'is-probe']))
    expect(cells[3].classes()).toContain('health-unknown')
    expect(cells[2].text()).toContain('channelMonitorV2.probe.cellTitle:count=1,success=0,failure=1')
    // Row status dot falls back to the probe summary and shows the badge.
    expect(wrapper.find('.dimension-cell .status-dot').classes()).toContain('health-score5')
    expect(wrapper.find('.probe-badge').exists()).toBe(true)
  })

  it('shows probe-coloured cells like regular data when marking is off', () => {
    const plain = row()
    plain.probe = { ...plain.probe!, marked: false }
    plain.buckets = plain.buckets.map((bucket) => ({ ...bucket, probe: bucket.probe ? { ...bucket.probe, marked: false } : undefined }))
    const wrapper = mount(RelayPulseMatrix, { props: { rows: [plain], coverage, healthMode: 'overall' } })
    const cells = wrapper.findAll('.pulse-cell')
    // Still coloured from the probe, but without the marker, badge, legend or probe lines.
    expect(cells[1].classes()).toContain('health-score10')
    expect(cells[1].classes()).not.toContain('is-probe')
    expect(cells[2].text()).not.toContain('channelMonitorV2.probe.cellTitle')
    expect(cells[2].text()).toContain('channelMonitorV2.metrics.cacheRateValue:value=-')
    expect(wrapper.find('.probe-badge').exists()).toBe(false)
    expect(wrapper.find('.probe-legend-swatch').exists()).toBe(false)
  })

  it('ignores probes for cache colouring, which probes cannot measure', () => {
    const wrapper = mount(RelayPulseMatrix, { props: { rows: [row()], coverage, healthMode: 'cache' } })
    const cells = wrapper.findAll('.pulse-cell')
    expect(cells[1].classes()).toContain('health-unknown')
    expect(cells[1].classes()).not.toContain('is-probe')
  })
})
