import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { defineComponent } from 'vue'

const api = vi.hoisted(() => ({ getPlaygroundTrace: vi.fn(), getAdminPlaygroundTrace: vi.fn() }))
const appState = vi.hoisted(() => ({ cachedPublicSettings: { allow_user_view_error_requests: false } as Record<string, unknown> }))

vi.mock('../../api', () => api)
vi.mock('@/stores/app', () => ({ useAppStore: () => appState }))
vi.mock('@/composables/useClipboard', () => ({ useClipboard: () => ({ copyToClipboard: vi.fn() }) }))
vi.mock('vue-i18n', async () => {
  const actual = await vi.importActual<typeof import('vue-i18n')>('vue-i18n')
  return { ...actual, useI18n: () => ({ t: (key: string) => key }) }
})
vi.mock('@/views/admin/ops/components/OpsErrorDetailModal.vue', () => ({
  __esModule: true,
  default: defineComponent({ name: 'OpsErrorDetailStub', props: ['show', 'errorId', 'errorType'], template: '<div data-testid="ops-error-detail" :data-id="errorId" :data-type="errorType" />' }),
}))

import PlaygroundRunRecordDetail from '../PlaygroundRunRecordDetail.vue'

function trace(overrides: Record<string, unknown> = {}) {
  return {
    id: 7,
    run_id: 'run-7',
    source: 'canvas',
    mode: 'image',
    model: 'gpt-image-1',
    status: 'failed',
    stage: 'upstream_submit',
    failure_stage: 'upstream_submit',
    upstream_state: 'reached',
    error_category: 'upstream',
    error_message: 'upstream busy',
    request_count: 1,
    output_count: 0,
    attempts: [],
    created_at: '2026-11-29T09:00:00Z',
    updated_at: '2026-11-29T09:00:01Z',
    error_log_ids: [91],
    ...overrides,
  }
}

function mountDetail(props: Record<string, unknown>) {
  return mount(PlaygroundRunRecordDetail, {
    props: { show: true, traceId: 7, ...props },
    global: {
      stubs: {
        BaseDialog: { props: ['show'], template: '<div><slot /></div>' },
        Icon: true,
        UserErrorDetailModal: { name: 'UserErrorDetailStub', props: ['show', 'errorId'], template: '<div data-testid="user-error-detail" />' },
      },
    },
  })
}

describe('PlaygroundRunRecordDetail', () => {
  beforeEach(() => {
    api.getPlaygroundTrace.mockReset().mockResolvedValue(trace())
    api.getAdminPlaygroundTrace.mockReset().mockResolvedValue(trace())
    appState.cachedPublicSettings = { allow_user_view_error_requests: false }
  })

  it('reads the user\'s own run and hides error requests the user may not view', async () => {
    const wrapper = mountDetail({})
    await flushPromises()
    expect(api.getPlaygroundTrace).toHaveBeenCalledWith(7)
    expect(api.getAdminPlaygroundTrace).not.toHaveBeenCalled()
    expect(wrapper.get('[data-testid="playground-record-detail"]').text()).toContain('upstream busy')
    expect(wrapper.text()).not.toContain('#91')
    expect(wrapper.find('[data-testid="user-error-detail"]').exists()).toBe(true)
  })

  it('reads any user\'s run in admin mode and opens the admin error detail', async () => {
    const wrapper = mountDetail({ admin: true })
    await flushPromises()
    expect(api.getAdminPlaygroundTrace).toHaveBeenCalledWith(7)
    expect(api.getPlaygroundTrace).not.toHaveBeenCalled()
    const errorButton = wrapper.findAll('button').find((button) => button.text() === '#91')
    expect(errorButton).toBeDefined()
    await errorButton!.trigger('click')
    await flushPromises()
    const opsDetail = wrapper.get('[data-testid="ops-error-detail"]')
    expect(opsDetail.attributes('data-id')).toBe('91')
    expect(opsDetail.attributes('data-type')).toBe('request')
    expect(wrapper.find('[data-testid="user-error-detail"]').exists()).toBe(false)
  })
})
