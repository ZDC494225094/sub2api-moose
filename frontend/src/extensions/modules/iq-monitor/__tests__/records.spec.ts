import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import AdminRecordsPanel from '../AdminRecordsPanel.vue'
import AdminOverviewPanel from '../AdminOverviewPanel.vue'
import AdminDrawingPanel from '../AdminDrawingPanel.vue'
import ResultDialog from '../ResultDialog.vue'
import AdminLogicPanel from '../AdminLogicPanel.vue'
import { iqMonitorAdminAPI, type ConfigView, type RecordItem } from '../api'

const showSuccess = vi.fn()
vi.mock('@/stores/app', () => ({ useAppStore: () => ({ showSuccess, showError: vi.fn() }) }))

vi.mock('../api', async (importOriginal) => {
  const actual = await importOriginal<typeof import('../api')>()
  return {
    ...actual,
    iqMonitorAdminAPI: {
      records: vi.fn(), deleteRecords: vi.fn(), result: vi.fn(), questions: vi.fn(), saveConfig: vi.fn(),
      status: vi.fn(), problems: vi.fn(), estimate: vi.fn(), targets: vi.fn(), groupPauses: vi.fn(), resumeGroup: vi.fn(),
      models: vi.fn(), topics: vi.fn(),
    },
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

const recovered = record(35, {
  kind: 'drawing', status: 'retry_pass', material: '一辆自行车骑着鹈鹕，在沙漠', attempts: 3, request_count: 3, degraded_count: 2, disabled_count: 2,
  drawing_checks: [
    { attempt: 1, account_id: 71, account_name: 'artist-A', actual_group_id: 10, verdict: 'degraded', action: 'disabled', reason: '车架断裂' },
    { attempt: 2, account_id: 72, account_name: 'artist-B', actual_group_id: 10, verdict: 'degraded', action: 'group_disabled', reason: '动作关系与题意不符：题目要求自行车骑鹈鹕，画中却是鹈鹕骑自行车' },
    { attempt: 3, account_id: 73, account_name: 'artist-C', actual_group_id: 10, verdict: 'pass', reason: '主体完整' },
  ],
})

describe('admin record list', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    vi.clearAllMocks()
  })

  it('filters for degraded accounts even if a later redraw passed and opens the selected failure', async () => {
    vi.mocked(iqMonitorAdminAPI.records).mockResolvedValue({ items: [recovered], total: 1, page: 1, page_size: 20, models: [] })
    const wrapper = mount(AdminRecordsPanel, { global: { stubs } })
    await flushPromises()
    await wrapper.get('select[aria-label="按结果筛选"]').setValue('degraded')
    await flushPromises()
    expect(iqMonitorAdminAPI.records).toHaveBeenLastCalledWith(expect.objectContaining({ status: 'degraded', page: 1 }))
    expect(wrapper.text()).toContain('重画通过')
    expect(wrapper.text()).toContain('artist-A #71 · 已停用')
    expect(wrapper.text()).toContain('artist-B #72 · 已在本组停用')
    expect(wrapper.text()).not.toContain('artist-C')
    await wrapper.findAll('button').find(b => b.text().includes('artist-B'))!.trigger('click')
    expect(wrapper.getComponent(ResultDialog).props()).toMatchObject({ admin: true, resultId: 35, initialAttempt: 2 })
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

describe('admin drawing quality', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    vi.clearAllMocks()
  })

  it('can reuse the submission model or save an independent model and retry limit', async () => {
    const cfg = config()
    cfg.submissions.review_api_key_id = 11
    cfg.submissions.review_model = 'review-default'
    vi.mocked(iqMonitorAdminAPI.models).mockResolvedValue({ models: ['vision'] })
    vi.mocked(iqMonitorAdminAPI.topics).mockResolvedValue({ items: [], total: 0 })
    vi.mocked(iqMonitorAdminAPI.saveConfig).mockResolvedValue(cfg)
    const options = { keys: [{ id: 12, name: 'vision-key', group_ids: [20], status: 'active' }], groups: [], bots: [], probe_user: null }
    const wrapper = mount(AdminDrawingPanel, { props: { config: cfg, options }, global: { stubs } })
    await flushPromises()
    const model = wrapper.get('input[list="iq-judge-models"]')
    const key = wrapper.get('select[aria-label="判图令牌"]')
    expect(model.attributes('placeholder')).toBe('review-default')
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(iqMonitorAdminAPI.saveConfig).toHaveBeenCalledWith(expect.objectContaining({ drawing: expect.objectContaining({ judge_api_key_id: 0, redraw_limit: 1 }) }))
    await key.setValue('12')
    await wrapper.get('form').trigger('submit')
    expect(wrapper.get('[role="alert"]').text()).toContain('填写视觉模型')
    expect(iqMonitorAdminAPI.saveConfig).toHaveBeenCalledTimes(1)
    await model.setValue('vision')
    await wrapper.get('select[aria-label="每个目标最多重画"]').setValue('3')
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(vi.mocked(iqMonitorAdminAPI.saveConfig).mock.calls[1][0].drawing).toMatchObject({ judge_api_key_id: 12, judge_model: 'vision', redraw_limit: 3 })
    await key.setValue('0')
    expect((model.element as HTMLInputElement).value).toBe('')
    expect(cfg.drawing.judge_model).toBeUndefined()
  })

  it('keeps shared pauses accessible independently of retained records and resumes only the selected group', async () => {
    vi.mocked(iqMonitorAdminAPI.status).mockResolvedValue({
      node_id: 'node', recent_degraded: [recovered], local_running: false, last_error: '', running: null, latest: null,
      pending_topics: 0, queued_topics: 0, now: '', next_round_at: null, next_logic: false, next_drawing: true,
    })
    vi.mocked(iqMonitorAdminAPI.problems).mockResolvedValue([])
    vi.mocked(iqMonitorAdminAPI.estimate).mockResolvedValue({
      rounds_per_day: 48, logic_runs_per_day: 48, drawing_runs_per_day: 48, window_days: 7, tokens_daily: 0, cost_daily: 0, complete: false, targets: [],
    })
    vi.mocked(iqMonitorAdminAPI.targets).mockResolvedValue({ items: [], max: 10 })
    const pause = { account_id: 72, account_name: 'artist-B', group_id: 10, group_name: 'Claude 组', paused_at: '2026-12-27T01:00:00Z' }
    const other = { ...pause, group_id: 20, group_name: '另一组' }
    vi.mocked(iqMonitorAdminAPI.groupPauses).mockResolvedValue([pause, other])
    vi.mocked(iqMonitorAdminAPI.resumeGroup).mockImplementation(async () => {
      vi.mocked(iqMonitorAdminAPI.groupPauses).mockResolvedValue([other])
    })
    const wrapper = mount(AdminOverviewPanel, { props: { config: config(), options: null }, global: { stubs } })
    await flushPromises()
    expect(wrapper.text()).toContain('尚未配置视觉判图模型')
    expect(wrapper.text()).toContain('近期降智账号')
    expect(wrapper.text()).not.toContain('artist-C')
    await wrapper.findAll('button').find(b => b.text().includes('artist-B'))!.trigger('click')
    expect(wrapper.getComponent(ResultDialog).props()).toMatchObject({ resultId: 35, initialAttempt: 2 })
    expect(iqMonitorAdminAPI.groupPauses).not.toHaveBeenCalled()
    const list = wrapper.get('details')
    await list.get('summary').trigger('click')
    await vi.waitFor(() => expect(list.text()).toContain('Claude 组 #10'))
    await list.get('button').trigger('click')
    await flushPromises()
    expect(iqMonitorAdminAPI.resumeGroup).toHaveBeenCalledWith(pause)
    expect(list.text()).not.toContain('Claude 组 #10')
    expect(list.text()).toContain('另一组 #20')
    wrapper.unmount()
  })
})

describe('logic schedule settings', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    vi.clearAllMocks()
  })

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
