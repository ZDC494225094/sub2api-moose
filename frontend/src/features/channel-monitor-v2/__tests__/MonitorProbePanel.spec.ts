import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import MonitorProbePanel from '../MonitorProbePanel.vue'

const api = vi.hoisted(() => ({
  getProbeStatus: vi.fn(),
  updateProbeConfig: vi.fn(),
  runProbe: vi.fn(),
  getProbeGroupModels: vi.fn(),
}))
const users = vi.hoisted(() => ({ getById: vi.fn(), list: vi.fn() }))
const toast = vi.hoisted(() => ({ showSuccess: vi.fn(), showError: vi.fn(), showWarning: vi.fn() }))

vi.mock('@/api/channelMonitorV2', () => api)
vi.mock('@/api/admin', () => ({ adminAPI: { users } }))
vi.mock('@/stores/app', () => ({ useAppStore: () => toast }))
vi.mock('vue-i18n', async () => {
  const actual = await vi.importActual<typeof import('vue-i18n')>('vue-i18n')
  return { ...actual, useI18n: () => ({ t: (key: string) => key }) }
})

const SelectStub = {
  props: ['modelValue', 'options', 'disabled'],
  emits: ['update:modelValue'],
  template: `<select :disabled="disabled" :value="modelValue ?? ''" @change="$emit('update:modelValue', $event.target.value === '' ? null : (isNaN(Number($event.target.value)) ? $event.target.value : Number($event.target.value)))">
    <option value=""></option><option v-for="o in options" :key="o.value" :value="o.value">{{ o.label }}</option></select>`,
}
const ToggleStub = {
  props: ['modelValue'],
  emits: ['update:modelValue'],
  template: '<input type="checkbox" class="toggle" :checked="modelValue" @change="$emit(\'update:modelValue\', $event.target.checked)" />',
}

function status(overrides: Record<string, unknown> = {}) {
  return {
    config: { version: 2, enabled: true, interval_minutes: 5, probe_user_id: 42, mark_results: true, targets: [{ group_id: 1, model: 'gpt-4o-mini' }] },
    active: true,
    intervals: [5, 10, 15, 30, 60],
    targets: [{ group_id: 1, group_name: 'Alpha', platform: 'openai', model: 'gpt-4o-mini', recent: [], last: null }],
    max_daily_probes: 288,
    probe_key_name_prefix: '[渠道探测] 分组 #',
    max_output_tokens: 1,
    probe_prompt: 'hi',
    ...overrides,
  }
}

function mountPanel() {
  return mount(MonitorProbePanel, {
    props: { groups: [{ id: 1, name: 'Alpha', platform: 'openai' }, { id: 2, name: 'Beta', platform: 'anthropic' }] as any },
    global: { stubs: { Select: SelectStub, Toggle: ToggleStub, Icon: true } },
  })
}

describe('MonitorProbePanel', () => {
  beforeEach(() => {
    Object.values(api).forEach((fn) => fn.mockReset())
    Object.values(users).forEach((fn) => fn.mockReset())
    Object.values(toast).forEach((fn) => fn.mockReset())
    users.getById.mockResolvedValue({ id: 42, email: 'probe@example.com', balance: 12.5 })
    api.getProbeGroupModels.mockResolvedValue(['claude-haiku-4', 'claude-sonnet-4'])
  })

  it('shows the runtime state, the probe account and saved targets', async () => {
    api.getProbeStatus.mockResolvedValue(status())
    const wrapper = mountPanel()
    await flushPromises()
    expect(wrapper.find('[data-testid="probe-runtime-status"]').text()).toContain('channelMonitorV2.probe.statusActive')
    expect(wrapper.find('[data-testid="probe-user-selected"]').text()).toContain('probe@example.com')
    expect(wrapper.findAll('[data-testid="probe-target-row"]')).toHaveLength(1)
    expect((wrapper.find('[data-testid="probe-save"]').element as HTMLButtonElement).disabled).toBe(true)
  })

  it('adds a target from the group model list and saves the normalised config', async () => {
    api.getProbeStatus.mockResolvedValue(status())
    api.updateProbeConfig.mockImplementation(async (config: any) => ({ ...config, version: 3 }))
    const wrapper = mountPanel()
    await flushPromises()

    await wrapper.find('[data-testid="probe-target-group"]').setValue('2')
    await flushPromises()
    expect(api.getProbeGroupModels).toHaveBeenCalledWith(2)
    await wrapper.find('[data-testid="probe-target-model"]').setValue('claude-haiku-4')
    await wrapper.find('[data-testid="probe-target-add"]').trigger('click')
    expect(wrapper.findAll('[data-testid="probe-target-row"]')).toHaveLength(2)

    // Probing an unsaved draft is blocked.
    const runButtons = wrapper.findAll('[data-testid="probe-run-now"]')
    expect((runButtons[0].element as HTMLButtonElement).disabled).toBe(true)

    await wrapper.find('[data-testid="probe-save"]').trigger('click')
    await flushPromises()
    expect(api.updateProbeConfig).toHaveBeenCalledWith(expect.objectContaining({
      version: 2,
      probe_user_id: 42,
      mark_results: true,
      targets: [{ group_id: 1, model: 'gpt-4o-mini' }, { group_id: 2, model: 'claude-haiku-4' }],
    }))
    expect(toast.showSuccess).toHaveBeenCalled()
  })

  it('runs one probe for a saved target and reports a failed outcome as a warning', async () => {
    api.getProbeStatus.mockResolvedValue(status())
    api.runProbe.mockResolvedValue({ id: 1, outcome: 'fail', error_message: 'upstream 529' })
    const wrapper = mountPanel()
    await flushPromises()
    await wrapper.find('[data-testid="probe-run-now"]').trigger('click')
    await flushPromises()
    expect(api.runProbe).toHaveBeenCalledWith({ group_id: 1, model: 'gpt-4o-mini' })
    expect(toast.showWarning).toHaveBeenCalled()
    expect(api.getProbeStatus).toHaveBeenCalledTimes(2)
  })

  it('saves the plain display choice', async () => {
    api.getProbeStatus.mockResolvedValue(status())
    api.updateProbeConfig.mockImplementation(async (config: any) => ({ ...config, version: 3 }))
    const wrapper = mountPanel()
    await flushPromises()
    await wrapper.find('[data-testid="probe-mark-results"]').setValue(false)
    await wrapper.find('[data-testid="probe-save"]').trigger('click')
    await flushPromises()
    expect(api.updateProbeConfig).toHaveBeenCalledWith(expect.objectContaining({ mark_results: false }))
  })

  it('explains why scheduled probes are not running', async () => {
    api.getProbeStatus.mockResolvedValue(status({ active: false, inactive_reason: 'mode_not_v2' }))
    const wrapper = mountPanel()
    await flushPromises()
    expect(wrapper.find('[data-testid="probe-runtime-status"]').text()).toContain('channelMonitorV2.probe.statusInactive')
  })
})
