import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import { reactive } from 'vue'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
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
      stubs: {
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
  push.mockReset()
  vi.mocked(traceAPI.accounts).mockReset().mockResolvedValue(overview)
  vi.mocked(traceAPI.records).mockReset().mockResolvedValue(records)
})

describe('RequestTraceView', () => {
  it('discards late admin responses after switching to the user view', async () => {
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
    await wrapper.get('button[aria-pressed="false"]').trigger('click')
    expect(wrapper.get('article h3').text()).toBe(code)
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
