import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import UsageCleanupDialog from '../UsageCleanupDialog.vue'
import Pagination from '@/components/common/Pagination.vue'
import ConfirmDialog from '@/components/common/ConfirmDialog.vue'

const { listCleanupTasks, createCleanupTask, showError, showSuccess } = vi.hoisted(() => ({
  listCleanupTasks: vi.fn(),
  createCleanupTask: vi.fn(),
  showError: vi.fn(),
  showSuccess: vi.fn()
}))
vi.mock('@/components/admin/usage/UsageFilters.vue', () => ({ default: { template: '<div />' } }))
vi.mock('@/api/admin/usage', () => ({ adminUsageAPI: { listCleanupTasks, createCleanupTask } }))
vi.mock('@/stores/app', () => ({ useAppStore: () => ({ showError, showSuccess }) }))
vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }))
enableAutoUnmount(afterEach)
beforeEach(() => { vi.clearAllMocks(); vi.spyOn(console, 'error').mockImplementation(() => {}) })
afterEach(() => { vi.restoreAllMocks() })
const page = (number: number) => ({ items: [{ id: number, status: 'succeeded', deleted_rows: number, filters: {} }], total: 15, page: number, page_size: 5 })
async function openDialog() {
  listCleanupTasks.mockResolvedValueOnce(page(1))
  const wrapper = mount(UsageCleanupDialog, {
    props: { show: false, filters: {}, startDate: '2026-09-01', endDate: '2026-09-02' },
    global: { stubs: { BaseDialog: { template: '<div><slot/><slot name="footer"/></div>' }, UsageFilters: true, ConfirmDialog: true, Pagination: true } },
  })
  await wrapper.setProps({ show: true })
  await flushPromises()
  return wrapper
}

describe('cleanup task pagination', () => {
  it.each(['success', 'failure'])('ignores an older page request that completes with %s', async (outcome) => {
    const wrapper = await openDialog()
    let resolve!: (value: object) => void
    let reject!: (error: Error) => void
    listCleanupTasks.mockImplementationOnce(() => new Promise((res, rej) => { resolve = res; reject = rej }))
    wrapper.findComponent(Pagination).vm.$emit('update:page', 2)
    await flushPromises()
    listCleanupTasks.mockResolvedValueOnce(page(3))
    wrapper.findComponent(Pagination).vm.$emit('update:page', 3)
    await flushPromises()
    if (outcome === 'success') resolve(page(2))
    else reject(new Error('old failure'))
    await flushPromises()
    expect(wrapper.findComponent(Pagination).props('page')).toBe(3)
    expect(wrapper.text()).toContain('#3')
    expect(showError).not.toHaveBeenCalled()
  })

  it('ignores a pending result after the dialog is closed and reopened', async () => {
    const wrapper = await openDialog()
    let resolve!: (value: object) => void
    listCleanupTasks.mockImplementationOnce(() => new Promise(res => { resolve = res }))
    wrapper.findComponent(Pagination).vm.$emit('update:page', 2)
    await flushPromises()
    await wrapper.setProps({ show: false })
    listCleanupTasks.mockResolvedValueOnce(page(1))
    await wrapper.setProps({ show: true })
    await flushPromises()
    resolve(page(2))
    await flushPromises()
    expect(wrapper.findComponent(Pagination).props('page')).toBe(1)
    expect(wrapper.text()).toContain('#1')
  })
})

describe('cleanup date modes', () => {
  const confirm = async (wrapper: Awaited<ReturnType<typeof openDialog>>) => {
    const submit = wrapper.findAll('button').find(b => b.text() === 'admin.usage.cleanup.submit')!
    await submit.trigger('click')
    await flushPromises()
    const dialog = wrapper.findAllComponents(ConfirmDialog)[0]
    if (dialog.props('show')) {
      dialog.vm.$emit('confirm')
      await flushPromises()
    }
  }

  it('submits the edited date range', async () => {
    createCleanupTask.mockResolvedValueOnce({})
    listCleanupTasks.mockResolvedValue(page(1))
    const wrapper = await openDialog()
    expect((wrapper.find('[data-test="cleanup-start-date"]').element as HTMLInputElement).value).toBe('2026-09-01')
    await wrapper.find('[data-test="cleanup-start-date"]').setValue('2026-08-20')
    await confirm(wrapper)
    expect(createCleanupTask).toHaveBeenCalledWith(expect.objectContaining({
      mode: 'range', start_date: '2026-08-20', end_date: '2026-09-02'
    }))
    expect(createCleanupTask.mock.calls[0][0]).not.toHaveProperty('before_date')
  })

  it('rejects an end date before the start date without submitting', async () => {
    const wrapper = await openDialog()
    await wrapper.find('[data-test="cleanup-end-date"]').setValue('2026-08-01')
    await confirm(wrapper)
    expect(showError).toHaveBeenCalledWith('admin.usage.cleanup.invalidRange')
    expect(createCleanupTask).not.toHaveBeenCalled()
  })

  it('submits a before-date cleanup and requires a date first', async () => {
    createCleanupTask.mockResolvedValueOnce({})
    listCleanupTasks.mockResolvedValue(page(1))
    const wrapper = await openDialog()
    await wrapper.find('[data-test="cleanup-mode-before"]').trigger('click')
    expect(wrapper.find('[data-test="cleanup-start-date"]').exists()).toBe(false)

    await confirm(wrapper)
    expect(showError).toHaveBeenCalledWith('admin.usage.cleanup.missingBeforeDate')
    expect(createCleanupTask).not.toHaveBeenCalled()

    await wrapper.find('[data-test="cleanup-before-date"]').setValue('2026-06-01')
    await confirm(wrapper)
    expect(createCleanupTask).toHaveBeenCalledTimes(1)
    const payload = createCleanupTask.mock.calls[0][0]
    expect(payload).toMatchObject({ mode: 'before', before_date: '2026-06-01' })
    expect(payload).not.toHaveProperty('start_date')
    expect(payload).not.toHaveProperty('end_date')
  })

  it('resets to range mode when reopened', async () => {
    const wrapper = await openDialog()
    await wrapper.find('[data-test="cleanup-mode-before"]').trigger('click')
    await wrapper.find('[data-test="cleanup-before-date"]').setValue('2026-06-01')
    await wrapper.setProps({ show: false })
    listCleanupTasks.mockResolvedValueOnce(page(1))
    await wrapper.setProps({ show: true })
    await flushPromises()
    expect(wrapper.find('[data-test="cleanup-start-date"]').exists()).toBe(true)
    await wrapper.find('[data-test="cleanup-mode-before"]').trigger('click')
    expect((wrapper.find('[data-test="cleanup-before-date"]').element as HTMLInputElement).value).toBe('')
  })
})
