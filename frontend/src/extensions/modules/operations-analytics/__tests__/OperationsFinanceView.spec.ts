import { flushPromises, mount } from '@vue/test-utils'
import { reactive } from 'vue'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { createI18n, type MessageContext } from 'vue-i18n'
import type { ChartConfiguration } from 'chart.js'
import en from '@/i18n/locales/en/custom'
import zh from '@/i18n/locales/zh/custom'
import type { BalanceHistoryPoint } from '../api'
import OperationsFinanceView from '../OperationsFinanceView.vue'

const { getReport, getHistory, createChart, push, replace, openRecords } = vi.hoisted(() => ({
  getReport: vi.fn(), getHistory: vi.fn(), push: vi.fn(), replace: vi.fn(), openRecords: vi.fn(),
  createChart: vi.fn(function (_canvas: HTMLCanvasElement, _config: ChartConfiguration<'line'>) { return { destroy: vi.fn() } })
}))
vi.mock('@/extensions/modules/operations-analytics/api', () => ({ getOperationsFinance: getReport, getOperationsBalanceHistory: getHistory }))
vi.mock('chart.js/auto', () => ({ Chart: createChart }))
vi.mock('@/components/common/BaseDialog.vue', () => ({ default: { props: ['show', 'title'], emits: ['close'], template: '<div v-if="show" role="dialog"><h2>{{ title }}</h2><button aria-label="关闭弹窗" @click="$emit(\'close\')">关闭</button><slot /></div>' } }))
const route = reactive<{ query: Record<string, string> }>({ query: {} })
vi.mock('vue-router', () => ({ useRouter: () => ({ push, replace }), useRoute: () => route }))
vi.mock('vue-chartjs', () => ({ Line: { name: 'Line', props: ['data', 'options'], template: '<canvas />' }, Bar: { name: 'Bar', props: ['data', 'options'], template: '<canvas />' } }))
vi.mock('@/components/layout/AppLayout.vue', () => ({ default: { template: '<main><slot /></main>' } }))
vi.mock('../components/OperationsCustomers.vue', () => ({ default: { template: '<section />', methods: { open() {} } } }))
vi.mock('../components/OperationsRecords.vue', () => ({ default: { template: '<section />', methods: { open: openRecords } } }))
const row = { total_orders: 5, paid_orders: 2, excluded_recharge: 45, key: '7', label: 'Account A', upstream: 'Vendor A', requests: 3, consumption: 10, cost: 12, list_cost: 20, recharge: 30, subscription: 0, profit: -2, margin: -20 }
const payments = [
 { day: '2026-09-01', currency: 'CNY', recharge_paid: 70, subscription_paid: 30, credited: 120, pending_credit: 50 },
 { day: '2026-09-02', currency: 'CNY', recharge_paid: 20, subscription_paid: 10, credited: 40, pending_credit: 0 },
 { day: '2026-09-01', currency: 'USD', recharge_paid: 4, subscription_paid: 0, credited: 5, pending_credit: 0 }
]
const data = { payments, inventory: { frozen_balance: 3, subscription_remaining: 75, limited_subscriptions: 2, unlimited_subscriptions: 1, gift_remaining: null }, start_date: '2026-09-01', end_date: '2026-09-14', generated_at: '2026-09-14T10:00:00Z', current_balance: 50, summary: row, rows: [{ ...row, dimension: 'day', key: '2026-09-01' }, { ...row, dimension: 'upstream', key: 'Vendor A', label: 'Vendor A' }, { ...row, dimension: 'account' }] }
const history: BalanceHistoryPoint[] = [
  { period: '2026-07', start_date: '2026-07-01', end_date: '2026-07-31', observed_on: '2026-07-31', source: 'monthly', total_balance: 30, total_subscription_remaining: 60 },
  { period: '2026-08', start_date: '2026-08-01', end_date: '2026-08-31', observed_on: '2026-08-31', source: 'monthly', total_balance: 40, total_subscription_remaining: 70 },
  { period: '2026-09', start_date: '2026-09-01', end_date: '2026-09-14', observed_on: '2026-09-14', source: 'live', total_balance: 50, total_subscription_remaining: 75, realtime: true }
]
const balanceMessages = (source: typeof en) => ({ admin: { operations: {
  balanceTrend: Object.fromEntries(Object.entries(source.admin.operations.balanceTrend).map(([key, message]) => [
    key, (context: MessageContext) => message.replace(/\{(\w+)\}/g, (_match, name: string) => String(context.named(name)))
  ]))
} } })
const create = (locale = 'zh') => mount(OperationsFinanceView, { global: {
  plugins: [createI18n({ legacy: false, locale, messages: { en: balanceMessages(en), zh: balanceMessages(zh) } })],
  stubs: { RouterLink: { template: '<a><slot /></a>' } }
} })
describe('Operations finance', () => {
  beforeEach(() => { route.query = {}; vi.clearAllMocks(); Element.prototype.scrollIntoView = vi.fn(); getReport.mockResolvedValue(structuredClone(data)); getHistory.mockReset().mockResolvedValue(structuredClone(history)) })
  it('keeps only the latest preset response and never writes a stale URL', async () => {
    let finishFirst!: (value: unknown) => void
    getReport.mockImplementationOnce(() => new Promise(resolve => { finishFirst = resolve }))
    const wrapper = create()
    const signal = getReport.mock.calls[0][1] as AbortSignal
    await wrapper.findAll('button').find(button => button.text() === '近7天')!.trigger('click')
    await flushPromises()
    expect(signal.aborted).toBe(true)
    finishFirst({ ...data, start_date: '2026-01-01' }); await flushPromises()
    expect(wrapper.findAll('input[type="date"]')[0].element.value).toBe(data.start_date)
    expect(replace).toHaveBeenCalledTimes(1)
    expect(replace).toHaveBeenCalledWith({ query: { preset: '7d' } })
    wrapper.unmount()
  })
  it('applies route changes once and preserves other parameters', async () => {
    route.query = { preset: '30d', source: 'toolbar' }
    replace.mockImplementationOnce(({ query }) => { route.query = query })
    const wrapper = create(); await flushPromises()
    expect(getReport).toHaveBeenCalledTimes(1)
    expect(replace).toHaveBeenLastCalledWith({ query: { preset: '30d', source: 'toolbar' } })
    route.query = { start_date: data.start_date, end_date: data.end_date }
    await flushPromises()
    expect(getReport.mock.lastCall?.[0]).toEqual(route.query)
    expect(getReport).toHaveBeenCalledTimes(2)
    wrapper.unmount()
  })
  it('rejects an invalid calendar date from a saved link without silently loading today', async () => {
    route.query = { start_date: '2026-02-29', end_date: '2026-03-02' }
    const wrapper = create(); await flushPromises()
    expect(getReport).not.toHaveBeenCalled()
    expect(wrapper.get('[role="alert"]').text()).toContain('有效日期')
    wrapper.unmount()
  })
  it('offers retry instead of rendering an invalid trend date', async () => {
    getReport.mockResolvedValueOnce({ ...data, rows: [{ ...row, dimension: 'day', key: '2026-09-1' }] })
    const wrapper = create(); await flushPromises()
    expect(wrapper.find('canvas').exists()).toBe(false)
    await wrapper.get('[role="alert"] button').trigger('click'); await flushPromises()
    expect(wrapper.find('[role="alert"]').exists()).toBe(false)
    expect(wrapper.find('canvas').exists()).toBe(true)
    wrapper.unmount()
  })
  it('identifies unapplied edits and retains a labelled snapshot only for a failed refresh', async () => {
    const wrapper = create(); await flushPromises()
    getReport.mockRejectedValueOnce(new Error('offline'))
    await wrapper.get('[aria-label="刷新数据"]').trigger('click'); await flushPromises()
    expect(wrapper.get('[role="alert"]').text()).toContain('上次成功')
    expect(wrapper.findAll('.metric-card')).toHaveLength(8)
    await wrapper.get('[role="alert"] button').trigger('click'); await flushPromises()
    expect(wrapper.find('[role="alert"]').exists()).toBe(false)
    await wrapper.get('input[type="date"]').setValue('2026-09-03')
    expect(wrapper.text()).toContain('日期尚未应用')
    getReport.mockRejectedValueOnce(new Error('offline'))
    await wrapper.get('form').trigger('submit'); await flushPromises()
    expect(wrapper.find('.metric-card').exists()).toBe(false)
    expect(wrapper.get('[role="alert"]').text()).not.toContain('上次成功')
    wrapper.unmount()
  })
  it('keeps the chart currency for both the breakdown and paginated orders', async () => {
    const wrapper = create(); await flushPromises()
    await wrapper.get('[aria-label="付款币种"]').setValue('USD')
    const chart = wrapper.findAllComponents({ name: 'Bar' }).find(component => component.props('data').datasets[0].label === '充值付款')!
    chart.props('options').onClick({}, [{ index: 0 }]); await flushPromises()
    expect(openRecords).toHaveBeenCalledWith(expect.objectContaining({ mode: 'orders', start_date: '2026-09-01', end_date: '2026-09-01', currency: 'USD' }))
    const dialog = wrapper.get('[role="dialog"]')
    expect(dialog.text()).toContain('USD 4.00')
    expect(dialog.text()).toContain('$5.00')
    expect(dialog.text()).not.toContain('CNY')
    expect(dialog.text()).not.toContain('$50.00')
    wrapper.unmount()
  })
  it('shows a single-day breakdown and lets the operator open the selected currency', async () => {
    getReport.mockResolvedValue({ ...data, end_date: data.start_date, rows: [...data.rows, { ...row, dimension: 'model', label: 'model-a', key: 'model-a' }] })
    const wrapper = create(); await flushPromises()
    expect(wrapper.findComponent({ name: 'Line' }).exists()).toBe(false)
    expect(wrapper.text()).toContain('计费亏损')
    expect(wrapper.text()).toContain('model-a')
    await wrapper.get('[aria-label="付款币种"]').setValue('USD')
    await wrapper.findAll('button').find(button => button.text().includes('付款合计'))!.trigger('click'); await flushPromises()
    expect(openRecords).toHaveBeenCalledWith(expect.objectContaining({ currency: 'USD', start_date: data.start_date, end_date: data.start_date }))
    wrapper.unmount()
  })
  it('does not show a zero trend or a fictitious currency when there is no activity', async () => {
    getReport.mockResolvedValue({ ...data, rows: [], summary: { ...row, margin: null, requests: 0, cost: 0, consumption: 0, paid_orders: 0 }, payments: [] })
    const wrapper = create(); await flushPromises()
    expect(wrapper.find('canvas').exists()).toBe(false)
    expect(wrapper.find('[aria-label="付款币种"]').exists()).toBe(false)
    expect(wrapper.text()).toContain('暂无请求记录')
    expect(wrapper.text()).toContain('无法计算毛利率')
    wrapper.unmount()
  })
  it('uses the server date despite a changed local clock', async () => {
    vi.useFakeTimers({ toFake: ['Date'] })
    vi.setSystemTime(new Date('2040-01-01T00:00:00Z'))
    try {
      const wrapper = create(); await flushPromises()
      expect(getReport.mock.calls[0][0]).toEqual({ preset: 'today' })
      expect(wrapper.findAll('input[type="date"]')[0].element.value).toBe(data.start_date)
      await wrapper.findAll('button').find(button => button.text() === '昨天')!.trigger('click')
      await flushPromises()
      expect(getReport.mock.lastCall?.[0]).toEqual({ preset: 'yesterday' })
      wrapper.unmount()
    } finally { vi.useRealTimers() }
  })
  it('drills from upstream to account to date-filtered requests', async () => {
    const wrapper = create(); await flushPromises()
    await wrapper.findAll('button').find(b => b.text() === '上游汇总')!.trigger('click')
    await wrapper.find('tbody button').trigger('click')
    expect(wrapper.text()).toContain('上游：Vendor A')
    await wrapper.find('tbody button').trigger('click')
    await flushPromises()
    expect(openRecords).toHaveBeenCalledWith({ mode: 'usage', title: 'Account A · 请求消耗明细', account_id: 7 })
    expect(push).not.toHaveBeenCalled()
    wrapper.unmount()
  })
  it('opens successful recharge orders in place', async () => {
    const wrapper = create(); await flushPromises()
    const rechargeMetric = wrapper.findAll('button').find(button => button.text().includes('期间实际付款'))
    expect(rechargeMetric).toBeDefined()
    await rechargeMetric!.trigger('click')
    await flushPromises()
    expect(openRecords).toHaveBeenCalledWith({ mode: 'orders', title: '期间成功付款订单' })
    expect(push).not.toHaveBeenCalled()
    expect(wrapper.find('[role="dialog"]').text()).toContain('充值付款')
    expect(wrapper.text()).toContain('¥130.00 元')
    expect(wrapper.text()).toContain('USD 4.00')
    expect(wrapper.text()).toContain('$165.00')
    expect(Element.prototype.scrollIntoView).not.toHaveBeenCalled()
    expect(wrapper.text()).toContain('40.00%')
    wrapper.unmount()
  })
  it('aggregates monthly amounts and computes weighted margin instead of averaging rates', async () => {
    getReport.mockResolvedValue({ ...structuredClone(data), rows: [
      { ...row, dimension: 'day', key: '2026-09-01', consumption: 10, cost: 5, profit: 5, margin: 50, recharge: 30, subscription: 10 },
      { ...row, dimension: 'day', key: '2026-09-02', consumption: 90, cost: 85, profit: 5, margin: 5.5555, recharge: 70, subscription: 20 }
    ] })
    const wrapper = create(); await flushPromises()
    await wrapper.findAll('button').find(b => b.text() === '月')!.trigger('click')
    const lines = wrapper.findAllComponents({ name: 'Line' })
    expect(lines[0].props('data').datasets[0].data).toEqual([100])
    expect(lines[1].props('data').datasets[0].data).toEqual([10])
    const recharge = wrapper.findAllComponents({ name: 'Bar' }).find(b => b.props('data').datasets[0].label === '充值付款')!
    expect(recharge.props('data').datasets.map((d: { data: number[] }) => d.data)).toEqual([[90], [40]])
    recharge.props('options').onClick({}, [{ index: 0 }]); await flushPromises()
    await flushPromises()
    expect(openRecords).toHaveBeenCalledWith(expect.objectContaining({ mode: 'orders', start_date: '2026-09-01', end_date: '2026-09-02' }))
    expect(push).not.toHaveBeenCalled()
    wrapper.unmount()
  })
  it('resets loss filters when changing dimensions', async () => {
    const wrapper = create(); await flushPromises()
    await wrapper.findAll('button').find(b => b.text().includes('亏损账号'))!.trigger('click')
    expect((wrapper.find('input[type="checkbox"]').element as HTMLInputElement).checked).toBe(true)
    await wrapper.findAll('[role="tab"]')[0].trigger('click')
    expect((wrapper.find('input[type="checkbox"]').element as HTMLInputElement).checked).toBe(false)
    expect(wrapper.text()).toContain('加权毛利率')
    wrapper.unmount()
  })
  it('opens balance inventory in a modal and never invents a remaining gift balance', async () => {
    const wrapper = create(); await flushPromises()
    await wrapper.findAll('button').find(b => b.text().includes('当前用户余额'))!.trigger('click')
    const dialog = wrapper.get('[role="dialog"]')
    expect(dialog.text()).toContain('$75.00')
    expect(dialog.text()).toContain('1 份无限额订阅')
    expect(dialog.text()).toContain('未单独核算')
    expect(Element.prototype.scrollIntoView).not.toHaveBeenCalled()
    expect(push).not.toHaveBeenCalled()
    await dialog.get('[aria-label="关闭弹窗"]').trigger('click')
    expect(wrapper.find('[role="dialog"]').exists()).toBe(false)
    wrapper.unmount()
  })
  it('loads balance history only when the modal opens, starting with today by the hour', async () => {
    const wrapper = create(); await flushPromises()
    expect(getHistory).not.toHaveBeenCalled()
    await wrapper.findAll('button').find(button => button.text().includes('当前用户余额'))!.trigger('click')
    await flushPromises()
    expect(getHistory).toHaveBeenCalledWith({ start_date: '2026-09-14', end_date: '2026-09-14', granularity: 'hour' }, expect.any(AbortSignal))
    expect(createChart).toHaveBeenCalledOnce()
    await wrapper.get('[aria-label="关闭弹窗"]').trigger('click')
    for (const result of createChart.mock.results) expect(result.value.destroy).toHaveBeenCalledOnce()
    wrapper.unmount()
  })
  it('destroys the balance chart when drilling into customers and recreates it on return', async () => {
    const wrapper = create(); await flushPromises()
    await wrapper.findAll('button').find(button => button.text().includes('当前用户余额'))!.trigger('click')
    await flushPromises()
    const charts = createChart.mock.results.map(result => result.value)
    await wrapper.findAll('button').find(button => button.text() === '查看有余额用户明细')!.trigger('click')
    for (const chart of charts) expect(chart.destroy).toHaveBeenCalledOnce()
    await wrapper.findAll('button').find(button => button.text() === '返回上一级')!.trigger('click')
    await flushPromises()
    expect(getHistory).toHaveBeenCalledTimes(2)
    expect(createChart).toHaveBeenCalledTimes(2)
    wrapper.unmount()
  })
  it('keeps dimension filters when returning from a request drilldown', async () => {
    const wrapper = create(); await flushPromises()
    await wrapper.findAll('button').find(b => b.text() === '上游汇总')!.trigger('click')
    await wrapper.find('tbody button').trigger('click')
    await wrapper.find('tbody button').trigger('click'); await flushPromises()
    await wrapper.findAll('button').find(b => b.text() === '返回上一级')!.trigger('click')
    expect(wrapper.get('[role="dialog"]').text()).toContain('上游：Vendor A')
    expect(Element.prototype.scrollIntoView).not.toHaveBeenCalled()
    wrapper.unmount()
  })
  it('rejects ranges beyond 90 days and clears stale data', async () => {
    const wrapper = create(); await flushPromises()
    const dates = wrapper.findAll('input[type="date"]')
    await dates[0].setValue('2025-01-01'); await dates[1].setValue('2026-09-14')
    await wrapper.find('form').trigger('submit'); await flushPromises()
    expect(getReport).toHaveBeenCalledTimes(1)
    expect(wrapper.find('[role="alert"]').text()).toContain('90')
    expect(wrapper.find('table').exists()).toBe(false)
    wrapper.unmount()
  })
  it('shows failures instead of fabricated zero metrics', async () => {
    getReport.mockRejectedValue(new Error('unavailable'))
    const wrapper = create(); await flushPromises()
    expect(wrapper.find('[role="alert"]').exists()).toBe(true)
    expect(wrapper.find('table').exists()).toBe(false)
    wrapper.unmount()
  })
})
