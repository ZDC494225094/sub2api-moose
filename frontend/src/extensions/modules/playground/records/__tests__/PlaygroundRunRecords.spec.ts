import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import PlaygroundRunRecords from '../PlaygroundRunRecords.vue'

const listPlaygroundTraces = vi.hoisted(() => vi.fn())
const getPlaygroundTrace = vi.hoisted(() => vi.fn())
const showError = vi.hoisted(() => vi.fn())

vi.mock('../../api', () => ({ listPlaygroundTraces, getPlaygroundTrace }))
vi.mock('@/stores/app', () => ({
  useAppStore: () => ({ showError, cachedPublicSettings: { allow_user_view_error_requests: true } }),
}))
vi.mock('vue-i18n', async () => {
  const actual = await vi.importActual<typeof import('vue-i18n')>('vue-i18n')
  return { ...actual, useI18n: () => ({ t: (key: string, params?: Record<string, unknown>) => (params ? `${key}:${JSON.stringify(params)}` : key) }) }
})

const DataTableStub = {
  props: ['columns', 'data', 'loading'],
  emits: ['rowClick'],
  template: `<div class="table"><div v-for="row in data" :key="row.id" class="row" @click="$emit('rowClick', row)">
    <slot name="cell-status" :row="row" /><slot name="cell-upstream_state" :row="row" /><slot name="cell-failure" :row="row" /><slot name="cell-cost" :row="row" />
  </div><slot v-if="!data.length" name="empty" /></div>`,
}

function failedRow() {
  return {
    id: 7,
    run_id: 'run-7',
    source: 'playground',
    mode: 'video',
    model: 'veo-3',
    status: 'failed',
    stage: 'upstream_poll',
    failure_stage: 'upstream_poll',
    upstream_state: 'reached',
    gateway_status: 502,
    upstream_status: 529,
    error_category: 'upstream',
    error_message: 'overloaded',
    request_count: 4,
    output_count: 0,
    created_at: '2026-11-29T10:00:00Z',
    updated_at: '2026-11-29T10:01:00Z',
    usage: { records: 1, input_tokens: 0, output_tokens: 0, actual_cost: 0.5 },
  }
}

function mountRecords(props: Record<string, unknown> = {}) {
  return mount(PlaygroundRunRecords, {
    props: { startDate: '2026-11-28', endDate: '2026-11-29', ...props },
    global: {
      stubs: {
        DataTable: DataTableStub,
        Pagination: { template: '<div class="pagination" />' },
        EmptyState: { props: ['message'], template: '<p class="empty">{{ message }}</p>' },
        Select: { props: ['modelValue', 'options'], template: '<div class="select" />' },
        PlaygroundRunRecordDetail: { props: ['show', 'traceId'], template: '<div class="detail" :data-show="show" :data-id="traceId" />' },
      },
    },
  })
}

describe('PlaygroundRunRecords', () => {
  beforeEach(() => {
    listPlaygroundTraces.mockReset()
    showError.mockReset()
  })

  it('loads the date range and renders the diagnosis of a failed run', async () => {
    listPlaygroundTraces.mockResolvedValue({ items: [failedRow()], total: 1, page: 1, page_size: 20, pages: 1 })
    const wrapper = mountRecords()
    await flushPromises()

    expect(listPlaygroundTraces).toHaveBeenCalledTimes(1)
    expect(listPlaygroundTraces.mock.calls[0][0]).toMatchObject({ page: 1, page_size: 20, start_date: '2026-11-28', end_date: '2026-11-29' })
    const text = wrapper.text()
    expect(text).toContain('playgroundRecords.statuses.failed')
    expect(text).toContain('usage.upstreamState.reached')
    expect(text).toContain('playgroundRecords.stages.upstream_poll')
    expect(text).toContain('HTTP 502')
    expect(text).toContain('$0.5000')
  })

  it('does not load while hidden and opens the detail on row click', async () => {
    listPlaygroundTraces.mockResolvedValue({ items: [failedRow()], total: 1, page: 1, page_size: 20, pages: 1 })
    const wrapper = mountRecords({ active: false })
    await flushPromises()
    expect(listPlaygroundTraces).not.toHaveBeenCalled()

    await wrapper.setProps({ active: true })
    await flushPromises()
    expect(listPlaygroundTraces).toHaveBeenCalledTimes(1)

    await wrapper.find('.row').trigger('click')
    const detail = wrapper.find('.detail')
    expect(detail.attributes('data-show')).toBe('true')
    expect(detail.attributes('data-id')).toBe('7')
  })

  it('reloads from the first page when the date range changes and reports load errors', async () => {
    listPlaygroundTraces.mockResolvedValueOnce({ items: [], total: 0, page: 1, page_size: 20, pages: 0 })
    const wrapper = mountRecords()
    await flushPromises()
    expect(wrapper.find('.empty').exists()).toBe(true)

    listPlaygroundTraces.mockRejectedValueOnce(new Error('boom'))
    await wrapper.setProps({ startDate: '2026-11-01' })
    await flushPromises()
    expect(listPlaygroundTraces).toHaveBeenLastCalledWith(expect.objectContaining({ page: 1, start_date: '2026-11-01' }), expect.anything())
    expect(showError).toHaveBeenCalled()
  })
})
