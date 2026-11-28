import { describe, expect, it } from 'vitest'
import { addMonths, periodQuery, rangeGranularity, shiftAnchor, weekBounds } from '../balanceTrendPeriods'

const range = { start: '2026-11-01', end: '2026-11-28' }

describe('balance trend periods', () => {
  it('maps each view to the stock-style resolution', () => {
    expect(periodQuery('day', '2026-11-20', '2026-11-28', range)).toEqual({ start_date: '2026-11-20', end_date: '2026-11-20', granularity: 'hour' })
    expect(periodQuery('week', '2026-11-20', '2026-11-28', range)).toEqual({ start_date: '2026-11-16', end_date: '2026-11-22', granularity: 'hour' })
    expect(periodQuery('month', '2026-10-15', '2026-11-28', range)).toEqual({ start_date: '2026-10-01', end_date: '2026-10-31', granularity: 'day' })
  })

  it('never asks for days after today', () => {
    expect(periodQuery('week', '2026-11-26', '2026-11-26', range)).toEqual({ start_date: '2026-11-23', end_date: '2026-11-26', granularity: 'hour' })
    expect(periodQuery('month', '2026-11-28', '2026-11-28', range).end_date).toBe('2026-11-28')
  })

  it('starts weeks on Monday, including when the anchor is a Sunday', () => {
    expect(weekBounds('2026-11-29')).toEqual(['2026-11-23', '2026-11-29'])
    expect(weekBounds('2026-11-23')).toEqual(['2026-11-23', '2026-11-29'])
  })

  it('picks hourly, daily or weekly points for custom ranges', () => {
    expect(rangeGranularity('2026-11-22', '2026-11-28')).toBe('hour')
    expect(rangeGranularity('2026-11-21', '2026-11-28')).toBe('day')
    expect(rangeGranularity('2025-11-28', '2026-11-28')).toBe('day')
    expect(rangeGranularity('2024-11-28', '2026-11-28')).toBe('week')
  })

  it('moves by day, week or calendar month', () => {
    expect(shiftAnchor('day', '2026-03-01', -1)).toBe('2026-02-28')
    expect(shiftAnchor('week', '2026-11-28', -1)).toBe('2026-11-21')
    expect(shiftAnchor('month', '2026-03-31', -1)).toBe('2026-02-01')
    expect(addMonths('2026-03-31', -1)).toBe('2026-02-28')
  })
})
