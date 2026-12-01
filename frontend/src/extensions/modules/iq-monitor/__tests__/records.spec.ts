import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import AdminRecordsPanel from '../AdminRecordsPanel.vue'
import AdminLogicPanel from '../AdminLogicPanel.vue'
import { iqMonitorAdminAPI, type ConfigView, type RecordItem } from '../api'

const showSuccess = vi.fn()
vi.mock('@/stores/app', () => ({ useAppStore: () => ({ showSuccess, showError: vi.fn() }) }))

vi.mock('../api', async (importOriginal) => {
  const actual = await importOriginal<typeof import('../api')>()
  return {
    ...actual,
    iqMonitorAdminAPI: { records: vi.fn(), deleteRecords: vi.fn(), result: vi.fn(), questions: vi.fn(), saveConfig: vi.fn() },
  }
})

const stubs = {
  ResultDialog: true,
  Pagination: true,
  Toggle: true,
  QuestionDialog: true,
  ConfirmDialog: {
    props: ['show', 'title'],
    emits: ['confirm', 'cancel'],
    template: '<div v-if="show" data-confirm-dialog><p>{{ title }}</p><button data-confirm @click="$emit(\'confirm\')">ok</button></div>',
  },
}

function record(id: number, overrides: Partial<RecordItem> = {}): RecordItem {
  return {
    id, round_id: 9, kind: 'logic', group_name: 'Claude 组', model: 'claude-sonnet-4-5', display_name: 'Sonnet', reasoning_effort: '', sent_effort: '',
    status: 'pass', reason: '', attempts: 1, request_count: 1, input_tokens: 100, output_tokens: 1200, first_token_ms: 800, total_ms: 6400,
    truncated: false, started_at: null, finished_at: null, created_at: '2026-11-30T02:00:00Z', trigger: 'schedule', material: '6×7=?', ...overrides,
  }
}

describe('admin record list', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    vi.clearAllMocks()
  })

  it('lists passed and failed records, filters by kind and deletes the selection', async () => {
    vi.mocked(iqMonitorAdminAPI.records).mockResolvedValue({
      items: [
        record(1),
        record(2, { kind: 'drawing', status: 'fail', reason: '回复中没有 SVG', material: '一只猫追蝴蝶', trigger: 'manual' }),
        record(3, { status: 'running' }),
      ],
      total: 3, page: 1, page_size: 20,
      models: [{ group_id: 10, group_name: 'Claude 组', model: 'claude-sonnet-4-5', display_name: 'Sonnet' }],
    })
    vi.mocked(iqMonitorAdminAPI.deleteRecords).mockResolvedValue(2)
    const wrapper = mount(AdminRecordsPanel, { global: { stubs } })
    await flushPromises()

    const text = wrapper.text()
    expect(text).toContain('6×7=?')
    expect(text).toContain('回复中没有 SVG')
    expect(text).toContain('手动')
    expect(text).toContain('共 3 条')

    // A running record cannot be selected or deleted.
    const boxes = wrapper.findAll('tbody input[type="checkbox"]')
    expect(boxes[2].attributes('disabled')).toBeDefined()

    await wrapper.find('thead input[type="checkbox"]').setValue(true)
    const bulk = wrapper.findAll('button').find(b => b.text().startsWith('删除所选'))!
    expect(bulk.text()).toContain('（2）')
    await bulk.trigger('click')
    expect(wrapper.find('[data-confirm-dialog]').text()).toContain('删除所选的 2 条记录')
    await wrapper.find('[data-confirm]').trigger('click')
    await flushPromises()
    expect(iqMonitorAdminAPI.deleteRecords).toHaveBeenCalledWith([1, 2])
    expect(showSuccess).toHaveBeenCalledWith('已删除 2 条记录')

    await wrapper.findAll('[role="tab"]').find(t => t.text() === '画图测试')!.trigger('click')
    await flushPromises()
    expect(vi.mocked(iqMonitorAdminAPI.records).mock.calls.at(-1)![0]).toMatchObject({ kind: 'drawing', page: 1 })

    await wrapper.find('select[aria-label="按模型筛选"]').setValue('10\u0000claude-sonnet-4-5')
    await flushPromises()
    expect(vi.mocked(iqMonitorAdminAPI.records).mock.calls.at(-1)![0]).toMatchObject({ group_id: 10, model: 'claude-sonnet-4-5' })
  })
})

describe('logic schedule settings', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    vi.clearAllMocks()
  })

  function config(logic: Partial<ConfigView['logic']> = {}): ConfigView {
    return {
      probe_user_id: 1, interval_minutes: 30, timeout_seconds: 180, request_retries: 2, max_output_tokens: 0, retention_days: 30,
      logic: { enabled: true, prompt_template: '{question}', retry_wrong: 1, mode: 'supplement', interval_minutes: 15, ...logic },
      drawing: { enabled: true, prompt_template: '{topic}', topics: '' },
      thresholds: { normal: 95, unstable: 80 }, notify: { enabled: false, bot_ids: [] },
      submissions: { enabled: true, daily_quota: 2, max_length: 60, review_prompt: '{topic}', review_api_key_id: 0, review_model: '' },
      visibility: 'all', default_logic_prompt: '', default_draw_prompt: '', default_review_prompt: '', default_topics: '',
    }
  }

  it('saves the scheduled mode with its own interval', async () => {
    vi.mocked(iqMonitorAdminAPI.questions).mockResolvedValue([{ id: 1, question: 'q', answers: ['a'], enabled: true, last_used_at: null }])
    vi.mocked(iqMonitorAdminAPI.saveConfig).mockImplementation(async cfg => ({ ...config(), ...cfg }))
    const wrapper = mount(AdminLogicPanel, { props: { config: config() }, global: { stubs } })
    await flushPromises()
    // Supplement 30/15: 96 logic slots + 48 drawing rounds - 48 shared moments.
    expect(wrapper.text()).toContain('每天约 96 次')
    await wrapper.find('input[value="scheduled"]').setValue(true)
    await wrapper.find('input[type="number"][min="5"]').setValue(20)
    expect(wrapper.text()).toContain('每天约 72 次')
    await wrapper.find('form').trigger('submit')
    await flushPromises()
    expect(vi.mocked(iqMonitorAdminAPI.saveConfig).mock.calls[0][0].logic).toMatchObject({ mode: 'scheduled', interval_minutes: 20 })
  })

  it('fills the interval of older settings from the drawing interval', async () => {
    vi.mocked(iqMonitorAdminAPI.questions).mockResolvedValue([])
    const wrapper = mount(AdminLogicPanel, { props: { config: config({ interval_minutes: 0, mode: undefined as never }) }, global: { stubs } })
    await flushPromises()
    expect((wrapper.find('input[type="number"][min="5"]').element as HTMLInputElement).value).toBe('30')
    expect((wrapper.find('input[value="supplement"]').element as HTMLInputElement).checked).toBe(true)
  })
})
