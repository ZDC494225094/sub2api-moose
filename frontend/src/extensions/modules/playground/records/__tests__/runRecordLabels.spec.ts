import { describe, expect, it } from 'vitest'
import { categoryLabelKey, formatCost, formatDurationMs, stageLabelKey, stagePipeline } from '../runRecordLabels'
import { normalizeUpstreamState, upstreamStateLabelKey } from '@/utils/usageUpstreamState'

describe('playground run record labels', () => {
  it('walks a video run up to the failed stage', () => {
    const steps = stagePipeline('video', 'failed', 'upstream_poll', 'upstream_poll')
    expect(steps.map((step) => step.stage)).toEqual(['queued', 'reference_upload', 'upstream_submit', 'upstream_poll', 'result_store', 'completed'])
    expect(steps.map((step) => step.state)).toEqual(['done', 'done', 'done', 'failed', 'pending', 'pending'])
  })

  it('shows only the refusing stage for pre-run rejections', () => {
    expect(stagePipeline('chat', 'failed', 'billing', 'billing')).toEqual([{ stage: 'billing', state: 'failed' }])
  })

  it('marks every stage done for a successful image run and the current stage for running ones', () => {
    expect(stagePipeline('image', 'succeeded', 'completed').every((step) => step.state === 'done')).toBe(true)
    const running = stagePipeline('chat', 'running', 'upstream_submit')
    expect(running.map((step) => step.state)).toEqual(['done', 'current', 'pending'])
  })

  it('falls back to safe keys for unknown values', () => {
    expect(stageLabelKey('nope')).toBe('playgroundRecords.stages.unknown')
    expect(categoryLabelKey(undefined)).toBe('playgroundRecords.categories.unknown')
    expect(normalizeUpstreamState('weird')).toBe('unknown')
    expect(upstreamStateLabelKey('reached')).toBe('usage.upstreamState.reached')
  })

  it('formats durations and costs', () => {
    expect(formatDurationMs(850)).toBe('850 ms')
    expect(formatDurationMs(4200)).toBe('4.2 s')
    expect(formatDurationMs(125000)).toBe('2 min 5 s')
    expect(formatDurationMs(undefined)).toBe('-')
    expect(formatCost(0)).toBe('$0')
    expect(formatCost(0.0012346)).toBe('$0.001235')
    expect(formatCost(1.5)).toBe('$1.5000')
  })
})
