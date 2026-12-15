import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import { afterEach, expect, it, vi } from 'vitest'
import { traceAPI, type TraceConfig } from '../api'
import TraceSettings from '../TraceSettings.vue'

vi.mock('../api', () => ({ traceAPI: { config: vi.fn(), save: vi.fn() } }))
vi.mock('../access', () => ({ refreshTraceAccess: vi.fn() }))
vi.mock('@/stores/app', () => ({ useAppStore: () => ({ showSuccess: vi.fn() }) }))

enableAutoUnmount(afterEach)
afterEach(() => vi.useRealTimers())

it('keeps the saved visibility when a previous sync status poll finishes late', async () => {
  vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] })
  const initial: TraceConfig = {
    configured: true, visible: true, show_all_accounts: false,
    syncing: true, accounts_at: null, usage_at: null, accounts_error: '', usage_error: '',
    next_page: 0, linked: 0,
  }
  let finishPoll!: (config: TraceConfig) => void
  vi.mocked(traceAPI.config).mockResolvedValueOnce(initial)
    .mockReturnValueOnce(new Promise(resolve => { finishPoll = resolve }))
  vi.mocked(traceAPI.save).mockResolvedValueOnce({ ...initial, visible: false, syncing: false })
  const wrapper = mount(TraceSettings, {
    global: { stubs: { ConfirmDialog: true, Icon: true, RouterLink: true } },
  })
  await flushPromises()
  await vi.advanceTimersByTimeAsync(3500)
  expect(traceAPI.config).toHaveBeenCalledTimes(2)
  await wrapper.get('button[aria-expanded]').trigger('click')
  await wrapper.get('button[aria-label="向用户展示请求追踪"]').trigger('click')
  await wrapper.get('form').trigger('submit')
  await flushPromises()
  expect(traceAPI.save).toHaveBeenCalledWith(expect.objectContaining({ visible: false }))

  finishPoll({ ...initial, syncing: false })
  await flushPromises()
  expect(wrapper.get('.badge').text()).toBe('仅管理员可见')
  expect(wrapper.emitted('updated')).toHaveLength(1)
})
