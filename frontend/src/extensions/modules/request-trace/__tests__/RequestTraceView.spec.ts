import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import { reactive } from 'vue'
import { createI18n } from 'vue-i18n'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import dashboard from '@/i18n/locales/zh/dashboard'
import adminResources from '@/i18n/locales/zh/admin/resources'
import { traceAPI, type Overview, type Records } from '../api'
import RequestTraceView from '../RequestTraceView.vue'

const route = reactive({ path: '/request-trace', query: {} as Record<string, string> })
const auth = reactive({ user: { id: 1 }, isAdmin: true })
const extensions = reactive({ flags: { 'request-trace': true } })
const push = vi.fn()
vi.mock('vue-router', () => ({ useRoute: () => route, useRouter: () => ({ push }) }))
vi.mock('../api', () => ({ traceAPI: { accounts: vi.fn(), records: vi.fn() } }))
vi.mock('@/stores/auth', () => ({ useAuthStore: () => auth }))
vi.mock('@/extensions/store', () => ({ useExtensionStore: () => extensions }))
vi.mock('@/composables/useClipboard', () => ({ useClipboard: () => ({ copyToClipboard: vi.fn() }) }))
vi.mock('@/components/layout/AppLayout.vue', () => ({ default: { template: '<main><slot /></main>' } }))

const code = 'AABBCCDDEEFF'
const timestamp = '2026-12-14T00:00:00Z'
const overview: Overview = {
  accounts_at: timestamp,
  usage_at: timestamp,
  all_accounts: false,
  accounts: [{
    code, plan: 'Pro', status: 'normal', schedulable: true, banned_today: false,
    verification_pending: false, created_at: timestamp, sampled_at: timestamp,
  }],
}
const records: Records = {
  has_more: false,
  items: [{
    id: 42, request_id: 'local-request', model: 'test', stream: false, created_at: timestamp,
    input: 10, output: 2, cache_write: 0, cache_read: 0, code, state: 'candidate',
  }],
}

function mountView(admin = false) {
  return mount(RequestTraceView, {
    props: { admin },
    global: {
      plugins: [createI18n({ legacy: false, locale: 'zh', messages: { zh: { ...dashboard, admin: adminResources } } })],
      stubs: {
        Teleport: true,
        TraceSettings: true,
        BaseDialog: { props: ['show'], template: '<aside v-if="show"><slot /></aside>' },
        RouterLink: true,
        Icon: true,
      },
    },
  })
}

enableAutoUnmount(afterEach)
beforeEach(() => {
  route.query = {}
  auth.user.id = 1
  extensions.flags['request-trace'] = true
  push.mockReset().mockImplementation(({ query }) => { route.query = query ?? {} })
  vi.mocked(traceAPI.accounts).mockReset().mockResolvedValue(overview)
  vi.mocked(traceAPI.records).mockReset().mockResolvedValue(records)
})

describe('RequestTraceView', () => {
  it('shows input, output and nonzero cache counts with exact token details in the same cell', async () => {
    route.query = { tab: 'requests' }
    const base = records.items[0]
    vi.mocked(traceAPI.records).mockResolvedValueOnce({
      has_more: false,
      items: [
        { ...base, input: 1234, output: 2587, cache_read: 128500, cache_write: 3856 },
        { ...base, id: 43 },
      ],
    })
    const wrapper = mountView()
    await flushPromises()
    expect(wrapper.get('thead th:nth-child(3)').text()).toBe('Token')
    const [cached, uncached] = wrapper.findAll('tbody td:nth-child(3)')
    expect(cached.findAll('span').map(span => span.text())).toEqual(['1,234', '2,587', '128.5K', '3.9K'])
    expect(uncached.findAll('span').map(span => span.text())).toEqual(['10', '2'])
    await cached.get('button').trigger('mouseenter')
    const detail = cached.get('.fixed').text()
    expect(detail).toContain('输入 Token1,234')
    expect(detail).toContain('输出 Token2,587')
    expect(detail).toContain('缓存创建 Token3,856')
    expect(detail).toContain('缓存读取 Token128,500')
    expect(detail).toContain('总 Token136,177')
    await cached.get('button').trigger('mouseleave')
    expect(cached.find('.fixed').exists()).toBe(false)
  })

  it('groups the available usage windows in one cell per account, including zero usage', async () => {
    const base = overview.accounts[0]
    vi.mocked(traceAPI.accounts).mockResolvedValueOnce({
      ...overview,
      accounts: [
        {
          ...base,
          five_hour: { percent: 4.4, resetAt: null },
          seven_day: { percent: 0.8, resetAt: null },
          fable: { percent: 0.5, resetAt: null },
        },
        { ...base, code: '001122334455', seven_day: { percent: 0, resetAt: null } },
        { ...base, code: '112233445566' },
      ],
    })
    const wrapper = mountView()
    await flushPromises()

    expect(wrapper.findAll('thead th.quota').map(th => th.text())).toEqual(['用量窗口'])
    const cells = wrapper.findAll('tbody td.quota')
    expect(cells).toHaveLength(3)
    expect(cells[0].findAll('.quota-row').map(row => row.text())).toEqual([
      '5 小时4.4%—', '7 天总量0.8%—', 'Fable 7 天0.5%—',
    ])
    expect(cells[0].findAll('.quota-track')).toHaveLength(3)
    expect(cells[1].text()).toBe('7 天总量0%—')
    expect(cells[2].text()).toBe('暂无额度数据')
  })

  it.each([true, false])('opens the pool table first, then filters and traces an account (admin=%s)', async admin => {
    const limited = { ...overview.accounts[0], code: '001122334455', status: 'limited' as const, schedulable: false }
    vi.mocked(traceAPI.accounts).mockResolvedValue({ ...overview, accounts: [...overview.accounts, limited] })
    const wrapper = mountView(admin)
    await flushPromises()
    expect(wrapper.get('h1').text()).toBe('Claude 号池与溯源')
    expect(wrapper.findAll('table[aria-label="Claude 号池"] tbody tr')).toHaveLength(2)
    expect(traceAPI.records).not.toHaveBeenCalled()
    await wrapper.get('button[data-status="limited"]').trigger('click')
    expect(wrapper.get('button[data-status="limited"]').attributes('aria-pressed')).toBe('true')
    expect(wrapper.findAll('tbody tr')).toHaveLength(1)
    expect(wrapper.get('tbody').text()).toContain(limited.code)
    await wrapper.get('tbody .trace-action').trigger('click')
    await flushPromises()
    expect(traceAPI.records).toHaveBeenCalledWith(admin, { page: 1, code: limited.code })
    expect(wrapper.get('.trace-table').text()).toContain('local-request')
    await wrapper.get('.trace-tab').trigger('click')
    await flushPromises()
    expect(route.query).toEqual({})
    expect(wrapper.get('.pool-table tbody').text()).toContain(limited.code)
  })

  it('discards late admin responses after switching to the user view', async () => {
    route.query = { tab: 'requests' }
    let finishAdmin!: (result: Records) => void
    vi.mocked(traceAPI.accounts).mockResolvedValueOnce({
      ...overview, all_accounts: true, accounts: [{ ...overview.accounts[0], name: 'private-name' }],
    })
    vi.mocked(traceAPI.records).mockReturnValueOnce(new Promise(resolve => { finishAdmin = resolve }))
    const wrapper = mountView(true)
    expect(traceAPI.accounts).toHaveBeenCalledWith(true)
    await wrapper.setProps({ admin: false })
    await flushPromises()
    expect(traceAPI.accounts).toHaveBeenLastCalledWith(false)
    finishAdmin({ has_more: false, items: [{ ...records.items[0], request_id: 'private-id', name: 'private-name' }] })
    await flushPromises()

    expect(wrapper.get('tbody').text()).toContain('local-request')
    expect(wrapper.get('tbody').text()).toContain(code)
    expect(wrapper.text()).not.toContain('private')
    await wrapper.get('.trace-tab[aria-pressed="false"]').trigger('click')
    await flushPromises()
    expect(wrapper.get('.pool-table tbody').text()).toContain(code)
    expect(wrapper.text()).not.toContain('private')
  })

  it('uses the local usage ID for a deep link and only the public code for reverse lookup', async () => {
    route.query = { usage_id: '42' }
    const wrapper = mountView()
    await flushPromises()
    expect(traceAPI.records).toHaveBeenCalledWith(false, { page: 1, usage_id: '42' })
    await wrapper.get('tbody td:last-child button').trigger('click')
    expect(wrapper.get('aside').text()).toContain('实际执行账号待确认')
    await wrapper.get('aside .btn-primary').trigger('click')
    expect(push).toHaveBeenCalledWith({ path: '/request-trace', query: { code } })
    expect(wrapper.find('aside').exists()).toBe(false)
  })

  it('removes the open detail, account summary and records on a denied refresh', async () => {
    route.query = { request_id: 'local-request' }
    const wrapper = mountView()
    await flushPromises()
    await wrapper.get('tbody td:last-child button').trigger('click')
    expect(wrapper.get('aside').text()).toContain('local-request')
    vi.mocked(traceAPI.accounts).mockRejectedValueOnce({ status: 403 })
    await wrapper.get('section .btn-secondary').trigger('click')
    await flushPromises()
    expect(wrapper.get('[role="alert"]').text()).toContain('请求追踪暂未开放')
    expect(wrapper.find('aside, section').exists()).toBe(false)
    expect(wrapper.text()).not.toContain('local-request')
  })

  it('clears the previous account on session change and stops loading when the extension closes', async () => {
    route.query = { tab: 'requests' }
    const wrapper = mountView()
    await flushPromises()
    await wrapper.get('tbody td:last-child button').trigger('click')
    vi.mocked(traceAPI.records).mockResolvedValueOnce({ items: [], has_more: false })
    auth.user.id = 2
    await flushPromises()
    expect(wrapper.find('aside').exists()).toBe(false)
    expect(wrapper.text()).not.toContain('local-request')
    extensions.flags['request-trace'] = false
    await flushPromises()
    expect(wrapper.find('section').exists()).toBe(false)
    expect(traceAPI.records).toHaveBeenCalledTimes(2)
  })
})
