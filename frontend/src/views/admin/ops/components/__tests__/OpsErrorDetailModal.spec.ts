import { flushPromises, shallowMount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import OpsErrorDetailModal from '../OpsErrorDetailModal.vue'

const mocks = vi.hoisted(() => ({
  copyToClipboard: vi.fn(),
  getRequestErrorDetail: vi.fn(),
  listSystemLogs: vi.fn(),
  listRequestErrorUpstreamErrors: vi.fn()
}))

vi.mock('@/api/admin/ops', () => ({
  opsAPI: {
    getRequestErrorDetail: mocks.getRequestErrorDetail,
    listSystemLogs: mocks.listSystemLogs,
    getUpstreamErrorDetail: vi.fn(),
    listRequestErrorUpstreamErrors: mocks.listRequestErrorUpstreamErrors
  }
}))

vi.mock('@/stores', () => ({
  useAppStore: () => ({ showError: vi.fn() })
}))

vi.mock('@/composables/useClipboard', () => ({
  useClipboard: () => ({ copyToClipboard: mocks.copyToClipboard })
}))

vi.mock('vue-i18n', async (importOriginal) => {
  const actual = await importOriginal<typeof import('vue-i18n')>()
  return {
    ...actual,
    useI18n: () => ({ t: (key: string) => key })
  }
})

describe('OpsErrorDetailModal', () => {
  beforeEach(() => {
    mocks.getRequestErrorDetail.mockReset()
    mocks.listSystemLogs.mockReset()
    mocks.listRequestErrorUpstreamErrors.mockReset()
    mocks.listRequestErrorUpstreamErrors.mockResolvedValue({ items: [] })
  })

  it('links a historical routing failure to the selector log for the same gateway request', async () => {
    mocks.getRequestErrorDetail.mockResolvedValue({
      id: 81, request_id: 'gateway-81', client_request_id: 'client-81', created_at: '2026-12-20T13:36:53+08:00',
      status_code: 503, platform: 'openai', phase: 'routing', message: 'Service temporarily unavailable'
    })
    mocks.listSystemLogs.mockResolvedValue({ items: [
      { request_id: 'other', message: 'openai.account_select_failed', extra: { error: 'pool=0' } },
      { request_id: 'gateway-81', message: 'other', extra: { error: 'unrelated' } },
      { request_id: 'gateway-81', message: 'openai.account_select_failed', extra: { error: 'pool=2, filtered: profit_threshold=2' } }
    ] })
    const wrapper = shallowMount(OpsErrorDetailModal, {
      props: { show: true, errorId: 81, errorType: 'request' },
      global: { stubs: { BaseDialog: { template: '<div><slot /></div>' }, Icon: true } }
    })
    await flushPromises()
    expect(mocks.listSystemLogs).toHaveBeenCalledWith(expect.objectContaining({
      request_id: 'gateway-81', start_time: '2026-12-20T05:34:53.000Z', end_time: '2026-12-20T05:38:53.000Z'
    }))
    expect(wrapper.get('[data-testid="selection-failure"]').text()).toContain('profit_threshold=2')
    expect(wrapper.get('[data-testid="error-diagnostic"]').text()).toContain('admin.ops.errorDiagnostic.hint.profitThreshold')
    expect(wrapper.find('[data-testid="error-attempts"]').exists()).toBe(false)
  })

  it.each([
    ['', 'runtimeBlocked'],
    [', model_probe=limited', 'modelProbeLimited'],
    [', model_probe=slot_busy', 'modelProbeBusy']
  ])('explains an original group cooldown with probe status %s', async (marker, hint) => {
    mocks.getRequestErrorDetail.mockResolvedValue({
      id: 81, request_id: 'gateway-81', created_at: '2026-12-20T05:36:53Z',
      status_code: 503, platform: 'openai', phase: 'routing', message: 'Service temporarily unavailable'
    })
    const error = 'no available OpenAI accounts supporting model: gpt-6.2-astra (pool=2, filtered: runtime_blocked=2)' + marker
    mocks.listSystemLogs.mockResolvedValue({ items: [
      { request_id: 'gateway-81', message: 'openai.account_select_failed', extra: { error } }
    ] })
    const wrapper = shallowMount(OpsErrorDetailModal, {
      props: { show: true, errorId: 81, errorType: 'request' },
      global: { stubs: { BaseDialog: { template: '<div><slot /></div>' }, Icon: true } }
    })
    await flushPromises()
    expect(wrapper.get('[data-testid="selection-failure"]').text()).toContain(error)
    expect(wrapper.get('[data-testid="error-diagnostic"]').text()).toContain('admin.ops.errorDiagnostic.hint.' + hint)
  })

  it('ignores a late scheduler log after switching to a request without system logs', async () => {
    mocks.getRequestErrorDetail.mockImplementation(async (id: number) => ({
      id, request_id: String(id), created_at: '2026-12-20T05:36:53Z', status_code: 503,
      platform: 'openai', phase: 'routing', message: 'Service temporarily unavailable'
    }))
    let finish!: (response: unknown) => void
    mocks.listSystemLogs.mockReturnValueOnce(new Promise(resolve => { finish = resolve }))
      .mockRejectedValueOnce(new Error('unavailable'))
    const wrapper = shallowMount(OpsErrorDetailModal, {
      props: { show: true, errorId: 81, errorType: 'request' },
      global: { stubs: { BaseDialog: { template: '<div><slot /></div>' }, Icon: true } }
    })
    await flushPromises()
    await wrapper.setProps({ errorId: 82 })
    await flushPromises()
    finish({ items: [{ request_id: '81', message: 'openai.account_select_failed', extra: { error: 'selection_order_exhausted' } }] })
    await flushPromises()
    expect(mocks.listSystemLogs).toHaveBeenCalledTimes(2)
    expect(wrapper.find('[data-testid="selection-failure"]').exists()).toBe(false)
    expect(wrapper.get('[data-testid="error-diagnostic"]').text()).toContain('admin.ops.errorDiagnostic.hint.routing')
  })

  it('shows the earlier specific failure with its own account and upstream request ID', async () => {
    const events = [
      { at_unix_ms: 1797174408730, account_id: 252, upstream_status_code: 502, detail: '{"error":{"message":"Upstream access forbidden, please contact administrator"}}', upstream_request_id: 'upstream-a' },
      { at_unix_ms: 1797174418625, account_id: 253, upstream_status_code: 502, detail: 'error code: 502' },
      { at_unix_ms: 1797174428521, account_id: 164, upstream_status_code: 502, detail: 'error code: 502' }
    ]
    mocks.getRequestErrorDetail.mockResolvedValue({
      id: 7, phase: 'upstream', status_code: 502, upstream_status_code: 502, account_id: 164,
      message: 'Upstream service temporarily unavailable', upstream_error_detail: 'error code: 502',
      upstream_errors: JSON.stringify(events), user_agent: 'test-plugin'
    })
    const wrapper = shallowMount(OpsErrorDetailModal, {
      props: { show: true, errorId: 7, errorType: 'request' },
      global: { stubs: { BaseDialog: { template: '<div><slot /></div>' }, Icon: true } }
    })
    await flushPromises()
    const summary = wrapper.get('[data-testid="error-diagnostic"]').text()
    expect(summary).toContain('admin.ops.errorDiagnostic.reason.forbidden')
    expect(summary).toContain('#252')
    expect(summary).not.toContain('#164')
    const rows = wrapper.findAll('[data-testid="error-attempts"] li')
    expect(rows).toHaveLength(3)
    expect(rows[0].text()).toContain('admin.ops.errorDiagnostic.evidence')
    expect(rows[0].text()).toContain('.730')
    expect(rows[1].text()).toContain('admin.ops.errorDiagnostic.delta')
    expect(wrapper.text()).toContain('test-plugin')
    await rows[0].get('button').trigger('click')
    expect(mocks.copyToClipboard).toHaveBeenCalledWith('upstream-a', 'admin.usage.upstreamRequestIdCopied')
  })

  it('shows only the route observed for each 502 attempt and redacts historical URLs in the JSON', async () => {
    mocks.getRequestErrorDetail.mockResolvedValue({
      id: 8, phase: 'upstream', status_code: 502, upstream_model: 'last-model',
      upstream_errors: JSON.stringify([
        {
          account_id: 253, upstream_status_code: 502, detail: 'error code: 502',
          upstream_url: 'https://private-user:private-password@relay.test:8443/private-path/v1/responses?private-query#private-fragment',
          upstream_model: 'first-model', cf_ray: '1234567890abcdef-HKG',
          requested_reasoning_effort: 'max', upstream_reasoning_effort: 'medium'
        },
        { account_id: 164, upstream_status_code: 502, upstream_model: 'last-model', requested_reasoning_effort: 'max', upstream_reasoning_effort: '' },
        { account_id: 42, upstream_status_code: 502, detail: 'error code: 502' },
        { account_id: 43, upstream_status_code: 429, upstream_url: 'https://other.test/v1/responses' }
      ])
    })
    const wrapper = shallowMount(OpsErrorDetailModal, {
      props: { show: true, errorId: 8, errorType: 'request' },
      global: { stubs: { BaseDialog: { template: '<div><slot /></div>' }, Icon: true } }
    })
    await flushPromises()

    const rows = wrapper.findAll('[data-testid="error-attempts"] li')
    const route = '[data-testid="upstream-attempt-route"]'
    expect(rows[0].get(route).text()).toContain('https://relay.test:8443/v1/responses')
    expect(rows[0].get(route).text()).toContain('first-model')
    expect(rows[0].get(route).text()).toContain('CF-Ray: 1234567890abcdef-HKG')
    expect(rows[1].get(route).text()).toBe('admin.ops.errorDetail.upstreamModel: last-model')
    expect(rows[2].find(route).exists()).toBe(false)
    expect(rows[3].find(route).exists()).toBe(false)
    const effort = '[data-testid="upstream-attempt-effort"]'
    expect(rows[0].get(effort).text()).toContain('usage.requestedReasoningEffort max')
    expect(rows[0].get(effort).text()).toContain('usage.upstreamReasoningEffort medium')
    expect(rows[1].get(effort).text()).toContain('usage.upstreamReasoningEffort usage.effortNotDetected')
    expect(rows[2].find(effort).exists()).toBe(false)
    expect(wrapper.get('pre').text()).toContain('https://relay.test:8443/v1/responses')
    expect(wrapper.html()).not.toContain('private-')
  })

  it('distinguishes a provider image permission error, its tool signals and the gateway status', async () => {
    const message = 'Image generation is not enabled for this group'
    const attempt = { account_id: 7728, upstream_status_code: 403, message }
    const check = { before: { tools: 0, bytes: 40 }, outbound: { tools: 1, bytes: 110, hosted: true }, bridge_injected: true }
    mocks.getRequestErrorDetail.mockResolvedValue({
      id: 10, phase: 'upstream', status_code: 403, upstream_status_code: 403, model: 'gpt-5.4',
      error_diagnostic: { log_id: 10, gateway_status: 502, upstream_status: 403, attempt_count: 4, account_count: 1, evidence: { attempt: 4, ...attempt } },
      upstream_errors: JSON.stringify([attempt, attempt, attempt, { ...attempt, image_check: check }])
    })
    const wrapper = shallowMount(OpsErrorDetailModal, {
      props: { show: true, errorId: 10, errorType: 'request' },
      global: { stubs: { BaseDialog: { template: '<div><slot /></div>' }, Icon: true } }
    })
    await flushPromises()
    const summary = wrapper.get('[data-testid="error-diagnostic"]').text()
    expect(summary).toContain('admin.ops.errorDiagnostic.reason.imageUpstream')
    expect(summary).toContain('admin.ops.errorDiagnostic.sameAccount')
    expect(summary).not.toContain('admin.ops.errorDiagnostic.noImageCheck')
    expect(wrapper.text()).toContain('502')
    expect(wrapper.text()).toContain('403')
    const checkPanel = wrapper.get('[data-testid="image-check"]')
    expect(checkPanel.text()).toContain('admin.ops.errorDiagnostic.bridge')
    expect(checkPanel.text()).toContain('tools: image_generation')
    expect(checkPanel.attributes('open')).toBeDefined()
  })

  it('prioritizes upstream root cause and deduplicates diagnostic payloads', async () => {
    mocks.getRequestErrorDetail.mockResolvedValue({
      id: 1,
      created_at: '2026-08-19T00:00:00Z',
      phase: 'request',
      type: 'upstream_error',
      error_owner: 'provider',
      error_source: 'gateway',
      severity: 'P1',
      status_code: 502,
      upstream_status_code: 429,
      platform: 'openai',
      model: 'gpt-5.6',
      resolved: false,
      request_id: 'rid-1',
      message: 'All available accounts exhausted',
      error_body: '{"error":"same"}',
      upstream_error_message: 'provider rate limit exhausted',
      upstream_error_detail: '{"error":"same"}',
      upstream_errors: '[]',
      account_name: 'account',
      group_name: 'group',
      is_business_limited: false
    })

    const wrapper = shallowMount(OpsErrorDetailModal, {
      props: { show: true, errorId: 1, errorType: 'request' },
      global: {
        stubs: {
          BaseDialog: { template: '<div><slot /></div>' },
          Icon: true
        }
      }
    })
    await flushPromises()

    expect(wrapper.text()).toContain('provider rate limit exhausted')
    expect(wrapper.text()).toContain('admin.ops.errorDetail.upstreamStatus')
    expect(wrapper.text()).toContain('429')
    expect(wrapper.findAll('pre')).toHaveLength(2)
    expect(wrapper.text()).not.toContain('admin.ops.errorDetail.payloads.upstream_detail')
    expect(wrapper.find('[data-testid="error-detail-reported-headers"]').exists()).toBe(false)
  })

  it('shows the identity headers that were reported upstream and copies them', async () => {
    mocks.getRequestErrorDetail.mockResolvedValue({
      id: 2,
      created_at: '2026-11-24T00:00:00Z',
      phase: 'upstream',
      error_owner: 'provider',
      status_code: 502,
      platform: 'openai',
      request_id: 'rid-2',
      upstream_errors: JSON.stringify([
        {
          account_id: 5,
          account_name: 'relay-a',
          upstream_status_code: 400,
          reported_headers: { 'x-gateway-user-id': '7' }
        }
      ])
    })

    const wrapper = shallowMount(OpsErrorDetailModal, {
      props: { show: true, errorId: 2, errorType: 'request' },
      global: { stubs: { BaseDialog: { template: '<div><slot /></div>' }, Icon: true } }
    })
    await flushPromises()

    const section = wrapper.get('[data-testid="error-detail-reported-headers"]')
    expect(section.text()).toContain('relay-a')
    expect(section.text()).toContain('x-gateway-user-id')
    await section.get('button').trigger('click')
    expect(mocks.copyToClipboard).toHaveBeenCalledWith(
      'x-gateway-user-id: 7',
      'admin.ops.errorDetail.reportedHeaders.copied'
    )
  })

  it('shows the requester alongside the account for a provider 400 in request details', async () => {
    mocks.getRequestErrorDetail.mockResolvedValue({
      id: 2,
      created_at: '2026-11-20T00:00:00Z',
      phase: 'upstream',
      type: 'upstream_error',
      error_owner: 'provider',
      status_code: 400,
      upstream_status_code: 400,
      platform: 'openai',
      account_name: 'test-provider-account',
      user_id: 42,
      user_email: 'requester@example.test'
    })

    const wrapper = shallowMount(OpsErrorDetailModal, {
      props: { show: true, errorId: 2, errorType: 'request' },
      global: {
        stubs: {
          BaseDialog: { template: '<div><slot /></div>' },
          Icon: true
        }
      }
    })
    await flushPromises()

    expect(wrapper.text()).toContain('test-provider-account')
    expect(wrapper.text()).toContain('requester@example.test')
  })
})
