import type { BalanceGranularity } from './api'

// Dates are plain YYYY-MM-DD strings in the business timezone. They are
// handled as UTC calendar dates so the browser's own timezone never shifts them.
export type BalanceView = 'day' | 'week' | 'month' | 'range'
export interface BalanceQuery { start_date: string; end_date: string; granularity: BalanceGranularity }

const parse = (date: string) => {
  const [year, month, day] = date.split('-').map(Number)
  return new Date(Date.UTC(year, month - 1, day))
}
const format = (date: Date) => date.toISOString().slice(0, 10)

export function addDays(date: string, days: number): string {
  const value = parse(date)
  value.setUTCDate(value.getUTCDate() + days)
  return format(value)
}

/** Moves by whole months, clamping the day (03-31 minus one month is 02-28). */
export function addMonths(date: string, months: number): string {
  const value = parse(date)
  const target = new Date(Date.UTC(value.getUTCFullYear(), value.getUTCMonth() + months, 1))
  const lastDay = new Date(Date.UTC(target.getUTCFullYear(), target.getUTCMonth() + 1, 0)).getUTCDate()
  target.setUTCDate(Math.min(value.getUTCDate(), lastDay))
  return format(target)
}

export function daysInclusive(start: string, end: string): number {
  return Math.round((parse(end).getTime() - parse(start).getTime()) / 86400000) + 1
}

/** Monday through Sunday of the week containing the date. */
export function weekBounds(date: string): [string, string] {
  const monday = addDays(date, -((parse(date).getUTCDay() + 6) % 7))
  return [monday, addDays(monday, 6)]
}

export function monthBounds(date: string): [string, string] {
  const value = parse(date)
  return [
    format(new Date(Date.UTC(value.getUTCFullYear(), value.getUTCMonth(), 1))),
    format(new Date(Date.UTC(value.getUTCFullYear(), value.getUTCMonth() + 1, 0)))
  ]
}

/** Hourly points up to a week, daily points up to a year, weekly beyond. */
export function rangeGranularity(start: string, end: string): BalanceGranularity {
  const days = daysInclusive(start, end)
  if (days <= 7) return 'hour'
  return days <= 366 ? 'day' : 'week'
}

export function periodBounds(view: Exclude<BalanceView, 'range'>, anchor: string): [string, string] {
  if (view === 'day') return [anchor, anchor]
  return view === 'week' ? weekBounds(anchor) : monthBounds(anchor)
}

export function periodQuery(view: BalanceView, anchor: string, today: string, range: { start: string; end: string }): BalanceQuery {
  if (view === 'range') return { start_date: range.start, end_date: range.end, granularity: rangeGranularity(range.start, range.end) }
  const [start, end] = periodBounds(view, anchor)
  return { start_date: start, end_date: end > today ? today : end, granularity: view === 'month' ? 'day' : 'hour' }
}

export function shiftAnchor(view: Exclude<BalanceView, 'range'>, anchor: string, step: number): string {
  if (view === 'month') return monthBounds(addMonths(monthBounds(anchor)[0], step))[0]
  return addDays(anchor, step * (view === 'week' ? 7 : 1))
}
