import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { createI18n, type MessageContext } from 'vue-i18n'
import type { ChartConfiguration, ScriptableLineSegmentContext } from 'chart.js'
import en from '@/i18n/locales/en/custom'
import zh from '@/i18n/locales/zh/custom'
import type { BalanceHistoryPoint } from '../api'
import OperationsBalanceTrend from '../components/OperationsBalanceTrend.vue'

const { getHistory, createChart } = vi.hoisted(() => ({
  getHistory: vi.fn(),
  createChart: vi.fn(function (_canvas: HTMLCanvasElement, _config: ChartConfiguration<'line'>) { return { destroy: vi.fn() } })
}))
vi.mock('@/extensions/modules/operations-analytics/api', () => ({ getOperationsBalanceHistory: getHistory }))
vi.mock('chart.js/auto', () => ({ Chart: createChart }))

const today = '2026-11-28' // a Saturday
const hour = (period: string, balance: number | null, subscription: number | null, extra: Partial<BalanceHistoryPoint> = {}): BalanceHistoryPoint => ({
  period, start_date: period.slice(0, 10), end_date: period.slice(0, 10),
  source: balance == null && subscription == null ? 'missing' : 'sample',
  total_balance: balance, total_subscription_remaining: subscription, ...extra
})
const intraday: BalanceHistoryPoint[] = [
  hour('2026-11-28 00:00', 100, 10, { as_of: '2026-11-27T16:59:59Z' }),
  hour('2026-11-28 01:00', null, null),
  hour('2026-11-28 02:00', 90, 8),
  hour('2026-11-28 03:00', 80, 6, { source: 'live', realtime: true, as_of: '2026-11-27T19:20:00Z' })
]
const messages = (source: typeof en) => ({ admin: { operations: {
  balanceTrend: Object.fromEntries(Object.entries(source.admin.operations.balanceTrend).map(([key, message]) => [
    key, (context: MessageContext) => message.replace(/\{(\w+)\}/g, (_match, name: string) => String(context.named(name)))
  ]))
} } })
const create = (locale = 'zh') => mount(OperationsBalanceTrend, {
  props: { today, timezone: 'Asia/Shanghai' },
  global: { plugins: [createI18n({ legacy: false, locale, messages: { en: messages(en), zh: messages(zh) } })] }
})
const button = (wrapper: ReturnType<typeof create>, text: string) => wrapper.findAll('button').find(item => item.text() === text)!
const lastConfig = () => createChart.mock.lastCall![1]

describe('Operations balance trend', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    getHistory.mockReset().mockResolvedValue(structuredClone(intraday))
  })

  it('opens on today with hourly balance, subscription and combined curves', async () => {
    const wrapper = create(); await flushPromises()
    expect(getHistory).toHaveBeenCalledWith({ start_date: today, end_date: today, granularity: 'hour' }, expect.any(AbortSignal))
    expect(createChart).toHaveBeenCalledOnce()
    const config = lastConfig()
    expect(config.data.labels).toEqual(['00:00', '01:00', '02:00', '03:00'])
    expect(config.data.datasets.map(series => series.label)).toEqual(['余额 + 订阅合计', '余额剩余总额', '订阅余额剩余总额'])
    expect(config.data.datasets.map(series => series.data)).toEqual([[110, null, 98, 86], [100, null, 90, 80], [10, null, 8, 6]])
    expect(config.data.datasets.map(series => series.borderColor)).toEqual(['#eb6834', '#6366f1', '#10b981'])
    expect(config.options?.plugins?.legend).toMatchObject({ position: 'bottom' })
    expect(config.options?.scales?.y).toMatchObject({ beginAtZero: false })
    for (const series of config.data.datasets) {
      expect(series.fill).toBe(false)
      expect(series.pointStyle).toEqual(['circle', 'circle', 'circle', 'rectRot'])
      expect(series.pointRadius).toEqual([3, 2.5, 2.5, 5])
      const borderDash = series.segment!.borderDash as (context: ScriptableLineSegmentContext) => number[]
      expect(borderDash({ p0DataIndex: 0, p1DataIndex: 1 } as ScriptableLineSegmentContext)).toEqual([])
      expect(borderDash({ p0DataIndex: 2, p1DataIndex: 3 } as ScriptableLineSegmentContext)).toEqual([6, 4])
    }
    const summary = wrapper.get('[data-testid="balance-summary"]').text()
    expect(summary).toContain('$86.00')
    expect(summary).toContain('▼ −$24.00 (−21.82%)')
    expect(wrapper.text()).toContain('菱形点和虚线表示查询时的实时结余')
    const rows = wrapper.get('table:has(caption)').findAll('tbody tr')
    expect(rows.map(row => row.find('th').text())).toEqual(['2026-11-28 03:00', '2026-11-28 02:00', '2026-11-28 01:00', '2026-11-28 00:00'])
    expect(rows[0].text()).toContain('$86.00')
    expect(rows[2].text()).toContain('无记录')
    expect(rows[2].text()).not.toContain('$')
    wrapper.unmount()
    expect(createChart.mock.results[0].value.destroy).toHaveBeenCalledOnce()
  })

  it('steps back and forward by day without going past today', async () => {
    const wrapper = create(); await flushPromises()
    expect(wrapper.get('[aria-label="下一期"]').attributes('disabled')).toBeDefined()
    await wrapper.get('[aria-label="上一期"]').trigger('click'); await flushPromises()
    expect(getHistory.mock.lastCall![0]).toEqual({ start_date: '2026-11-27', end_date: '2026-11-27', granularity: 'hour' })
    expect(wrapper.get('[aria-label="下一期"]').attributes('disabled')).toBeUndefined()
    await button(wrapper, '回到当前').trigger('click'); await flushPromises()
    expect(getHistory.mock.lastCall![0]).toEqual({ start_date: today, end_date: today, granularity: 'hour' })
    await wrapper.get('input[type="date"]').setValue('2026-11-03'); await flushPromises()
    expect(getHistory.mock.lastCall![0]).toEqual({ start_date: '2026-11-03', end_date: '2026-11-03', granularity: 'hour' })
    await wrapper.get('input[type="date"]').setValue('2026-12-01'); await flushPromises()
    expect(getHistory.mock.lastCall![0].start_date).toBe('2026-11-03')
    wrapper.unmount()
  })

  it('shows a week hour by hour, labelling the axis once per day', async () => {
    const wrapper = create(); await flushPromises()
    getHistory.mockResolvedValue([hour('2026-11-23 00:00', 5, 1), hour('2026-11-23 01:00', 6, 1), hour('2026-11-24 00:00', 7, 1)])
    await button(wrapper, '按周').trigger('click'); await flushPromises()
    expect(getHistory.mock.lastCall![0]).toEqual({ start_date: '2026-11-23', end_date: today, granularity: 'hour' })
    expect(wrapper.get('[data-testid="balance-period-caption"]').text()).toContain('2026-11-23 至 2026-11-29')
    const config = lastConfig()
    expect(config.data.labels).toEqual(['11-23 00:00', '11-23 01:00', '11-24 00:00'])
    const ticks = config.options!.scales!.x!.ticks as { autoSkip: boolean; callback: (value: number, index: number) => string | null }
    expect(ticks.autoSkip).toBe(false)
    expect([0, 1, 2].map(index => ticks.callback(index, index))).toEqual(['11-23', null, '11-24'])
    await wrapper.get('[aria-label="上一期"]').trigger('click'); await flushPromises()
    expect(getHistory.mock.lastCall![0]).toEqual({ start_date: '2026-11-16', end_date: '2026-11-22', granularity: 'hour' })
    wrapper.unmount()
  })

  it('shows a month day by day and switches months', async () => {
    const wrapper = create(); await flushPromises()
    await button(wrapper, '按月').trigger('click'); await flushPromises()
    expect(getHistory.mock.lastCall![0]).toEqual({ start_date: '2026-11-01', end_date: today, granularity: 'day' })
    await wrapper.get('input[type="month"]').setValue('2026-09'); await flushPromises()
    expect(getHistory.mock.lastCall![0]).toEqual({ start_date: '2026-09-01', end_date: '2026-09-30', granularity: 'day' })
    await wrapper.get('[aria-label="下一期"]').trigger('click'); await flushPromises()
    expect(getHistory.mock.lastCall![0]).toEqual({ start_date: '2026-10-01', end_date: '2026-10-31', granularity: 'day' })
    wrapper.unmount()
  })

  it('chooses the point resolution for custom ranges and presets', async () => {
    const wrapper = create(); await flushPromises()
    await button(wrapper, '自定义时间段').trigger('click'); await flushPromises()
    expect(getHistory.mock.lastCall![0]).toEqual({ start_date: '2026-10-30', end_date: today, granularity: 'day' })
    await button(wrapper, '近 7 天').trigger('click'); await flushPromises()
    expect(getHistory.mock.lastCall![0]).toEqual({ start_date: '2026-11-22', end_date: today, granularity: 'hour' })
    await button(wrapper, '近 12 个月').trigger('click'); await flushPromises()
    expect(getHistory.mock.lastCall![0]).toEqual({ start_date: '2025-11-29', end_date: today, granularity: 'day' })
    const [start, end] = wrapper.findAll('input[type="date"]')
    await start.setValue('2024-01-01')
    await end.setValue('2026-11-01')
    await wrapper.get('form').trigger('submit'); await flushPromises()
    expect(getHistory.mock.lastCall![0]).toEqual({ start_date: '2024-01-01', end_date: '2026-11-01', granularity: 'week' })
    expect(wrapper.findAll('[aria-pressed="true"]').map(item => item.text())).toEqual(['自定义时间段'])
    wrapper.unmount()
  })

  it('shows loading, errors with retry, and an empty state instead of invented zeroes', async () => {
    let reject!: (error: Error) => void
    getHistory.mockImplementationOnce(() => new Promise<BalanceHistoryPoint[]>((_resolve, fail) => { reject = fail }))
    const wrapper = create()
    expect(wrapper.get('[role="status"]').text()).toContain('正在加载余额趋势')
    reject(new Error('unavailable')); await flushPromises()
    expect(wrapper.get('[role="alert"]').text()).toContain('余额趋势加载失败')
    expect(createChart).not.toHaveBeenCalled()
    getHistory.mockResolvedValueOnce([hour('2026-11-28 00:00', null, null)])
    await button(wrapper, '重试').trigger('click'); await flushPromises()
    expect(getHistory).toHaveBeenCalledTimes(2)
    expect(wrapper.get('[role="status"]').text()).toContain('该时间段暂无结余记录')
    expect(createChart).not.toHaveBeenCalled()
    wrapper.unmount()
  })

  it('keeps real zero balances and leaves the combined line empty when one part is unknown', async () => {
    getHistory.mockResolvedValue([hour('2026-11-28 00:00', 0, 0), hour('2026-11-28 01:00', 0, null, { source: 'wallet_snapshot' })])
    const wrapper = create(); await flushPromises()
    expect(lastConfig().data.datasets.map(series => series.data)).toEqual([[0, null], [0, 0], [0, null]])
    expect(wrapper.text()).not.toContain('查询时的实时结余')
    wrapper.unmount()
  })

  it('ignores stale responses and aborts pending requests on unmount', async () => {
    const pending: { signal: AbortSignal; resolve: (points: BalanceHistoryPoint[]) => void }[] = []
    getHistory.mockImplementation((_params, signal: AbortSignal) => new Promise<BalanceHistoryPoint[]>(resolve => { pending.push({ signal, resolve }) }))
    const wrapper = create()
    await button(wrapper, '按月').trigger('click')
    expect(pending[0].signal.aborted).toBe(true)
    pending[1].resolve(intraday); await flushPromises()
    pending[0].resolve([]); await flushPromises()
    expect(createChart).toHaveBeenCalledOnce()
    await button(wrapper, '按周').trigger('click')
    wrapper.unmount()
    expect(pending[2].signal.aborted).toBe(true)
    pending[2].resolve(intraday); await flushPromises()
    expect(createChart).toHaveBeenCalledOnce()
  })

  it('redraws in the new language without refetching', async () => {
    const wrapper = create('en'); await flushPromises()
    expect(wrapper.text()).toContain('Credit Balance History')
    expect(lastConfig().data.datasets[0].label).toBe('Balance + subscription')
    const chart = createChart.mock.results[0].value
    wrapper.vm.$i18n.locale = 'zh'
    await flushPromises()
    expect(chart.destroy).toHaveBeenCalledOnce()
    expect(lastConfig().data.datasets[0].label).toBe('余额 + 订阅合计')
    expect(getHistory).toHaveBeenCalledOnce()
    wrapper.unmount()
  })
})
