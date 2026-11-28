import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { reactive } from 'vue'
import HeaderInviteButton from '../HeaderInviteButton.vue'

const { getAffiliateDetail, copyToClipboard, showError, route } = vi.hoisted(() => ({
  getAffiliateDetail: vi.fn(),
  copyToClipboard: vi.fn(),
  showError: vi.fn(),
  route: { fullPath: '/dashboard' }
}))
const reactiveRoute = reactive(route)

vi.mock('vue-i18n', () => ({
  useI18n: () => ({ t: (key: string, named?: Record<string, unknown>) => named ? `${key}:${JSON.stringify(named)}` : key })
}))
vi.mock('vue-router', () => ({ useRoute: () => reactiveRoute }))
vi.mock('@/stores', () => ({
  useAppStore: () => ({ showError }),
  useAuthStore: () => ({ user: { id: 1 }, isSimpleMode: false })
}))
vi.mock('@/api/user', () => ({ getAffiliateDetail }))
vi.mock('@/composables/useClipboard', () => ({ useClipboard: () => ({ copyToClipboard }) }))
vi.mock('@/utils/featureFlags', () => ({ FeatureFlags: { affiliate: 'affiliate' }, isFeatureFlagEnabled: () => true }))

function mockMedia(matches: boolean) {
  window.matchMedia = vi.fn().mockImplementation((query: string) => ({
    matches, media: query, addEventListener: vi.fn(), removeEventListener: vi.fn()
  })) as unknown as typeof window.matchMedia
}
const create = () => mount(HeaderInviteButton, {
  attachTo: document.body,
  global: { stubs: { RouterLink: { props: ['to'], template: '<a :href="to"><slot /></a>' }, Transition: { template: '<slot />' } } }
})
const sheet = () => document.body.querySelector<HTMLElement>('[data-testid="header-invite-sheet"]')

describe('HeaderInviteButton', () => {
  const originalMatchMedia = window.matchMedia
  beforeEach(() => {
    vi.clearAllMocks()
    reactiveRoute.fullPath = '/dashboard'
    getAffiliateDetail.mockResolvedValue({ aff_code: 'AB C', effective_rebate_rate_percent: 10 })
  })
  afterEach(() => {
    window.matchMedia = originalMatchMedia
    document.body.innerHTML = ''
  })

  it('copies on click and shows the hover card on pointer devices', async () => {
    mockMedia(false)
    const wrapper = create(); await flushPromises()
    expect(wrapper.find('[data-testid="header-invite-card"]').exists()).toBe(true)
    await wrapper.get('[data-testid="header-invite-button"]').trigger('click'); await flushPromises()
    expect(copyToClipboard).toHaveBeenCalledWith(`${window.location.origin}/register?aff=AB%20C`, 'affiliate.linkCopied')
    expect(sheet()).toBeNull()
    wrapper.unmount()
  })

  it('opens a full-width sheet on touch screens instead of copying straight away', async () => {
    mockMedia(true)
    const wrapper = create(); await flushPromises()
    expect(wrapper.find('[data-testid="header-invite-card"]').exists()).toBe(false)
    const button = wrapper.get('[data-testid="header-invite-button"]')
    expect(button.attributes('aria-expanded')).toBe('false')
    await button.trigger('click'); await flushPromises()
    expect(copyToClipboard).not.toHaveBeenCalled()
    expect(button.attributes('aria-expanded')).toBe('true')
    const panel = sheet()!
    expect(panel.parentElement).toBe(document.body)
    expect(panel.querySelector('[role="dialog"]')).not.toBeNull()
    expect(panel.querySelector('[data-testid="header-invite-link"]')!.textContent).toContain('/register?aff=AB%20C')
    expect(panel.textContent).toContain('affiliate.header.line1:{"rate":"10%"}')

    panel.querySelector<HTMLButtonElement>('[data-testid="header-invite-copy"]')!.click(); await flushPromises()
    expect(copyToClipboard).toHaveBeenCalledWith(`${window.location.origin}/register?aff=AB%20C`, 'affiliate.linkCopied')

    panel.querySelector<HTMLButtonElement>('[data-testid="header-invite-sheet-close"]')!.click(); await flushPromises()
    expect(sheet()).toBeNull()
    wrapper.unmount()
  })

  it('closes the sheet from the backdrop and on navigation', async () => {
    mockMedia(true)
    const wrapper = create(); await flushPromises()
    await wrapper.get('[data-testid="header-invite-button"]').trigger('click'); await flushPromises()
    sheet()!.dispatchEvent(new MouseEvent('click', { bubbles: true }))
    await flushPromises()
    expect(sheet()).toBeNull()

    await wrapper.get('[data-testid="header-invite-button"]').trigger('click'); await flushPromises()
    expect(sheet()).not.toBeNull()
    reactiveRoute.fullPath = '/keys'
    await flushPromises()
    expect(sheet()).toBeNull()
    wrapper.unmount()
  })
})
