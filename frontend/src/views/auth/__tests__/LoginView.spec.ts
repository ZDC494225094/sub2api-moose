import { flushPromises, mount } from '@vue/test-utils'
import { ref } from 'vue'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import * as i18n from '@/i18n'
import LoginView from '@/views/auth/LoginView.vue'

const locale = ref('zh')

const { getPublicSettingsMock, pushMock, loginMock, showWarningMock, buildOAuthLoginStartURLMock } = vi.hoisted(() => ({
  getPublicSettingsMock: vi.fn(),
  pushMock: vi.fn(),
  loginMock: vi.fn(),
  showWarningMock: vi.fn(),
  buildOAuthLoginStartURLMock: vi.fn()
}))

const publicSettings = {
  registration_enabled: true,
  turnstile_enabled: false,
  turnstile_site_key: '',
  tencent_captcha_enabled: false,
  tencent_captcha_app_id: '',
  aliyun_captcha_enabled: false,
  aliyun_captcha_scene_id: '',
  aliyun_captcha_prefix: '',
  linuxdo_oauth_enabled: false,
  dingtalk_oauth_enabled: false,
  wechat_oauth_enabled: false,
  backend_mode_enabled: false,
  oidc_oauth_enabled: false,
  oidc_oauth_provider_name: 'OIDC',
  github_oauth_enabled: false,
  google_oauth_enabled: false,
  password_reset_enabled: false,
  passkey_enabled: false,
  login_agreement_enabled: false,
  login_agreement_documents: []
}

vi.mock('vue-router', () => ({
  useRouter: () => ({
    push: pushMock,
    currentRoute: { value: { query: {} } }
  })
}))

vi.mock('vue-i18n', () => ({
  createI18n: () => ({
    global: {
      t: (key: string) => key
    }
  }),
  useI18n: () => ({
    locale,
    t: (key: string) => key
  })
}))

vi.mock('@/stores', () => ({
  useAuthStore: () => ({
    login: loginMock,
    loginWithPasskey: vi.fn(),
    login2FA: vi.fn()
  }),
  useAppStore: () => ({
    fetchPublicSettings: vi.fn(),
    showError: vi.fn(),
    showSuccess: vi.fn(),
    showWarning: showWarningMock
  })
}))

vi.mock('@/api/auth', () => ({
  buildOAuthLoginStartURL: buildOAuthLoginStartURLMock,
  getPublicSettings: (...args: unknown[]) => getPublicSettingsMock(...args),
  isTotp2FARequired: vi.fn(() => false),
  isWeChatWebOAuthEnabled: vi.fn(() => false),
  startOAuthLogin: vi.fn()
}))

function mountLogin(attachTo?: HTMLElement) {
  return mount(LoginView, {
    attachTo,
    global: {
      stubs: {
        ProviderGlobe: true,
        DingTalkOAuthSection: true,
        EmailOAuthButtons: true,
        Icon: true,
        LinuxDoOAuthSection: true,
        OidcOAuthSection: true,
        RouterLink: { template: '<a><slot /></a>' },
        TotpLoginModal: true,
        WechatOAuthSection: true,
        transition: false
      }
    }
  })
}

describe('LoginView', () => {
  beforeEach(() => {
    locale.value = 'zh'
    localStorage.removeItem('sub2api_login_agreement_consent')
    loginMock.mockReset()
    loginMock.mockResolvedValue({})
    showWarningMock.mockReset()
    buildOAuthLoginStartURLMock.mockReset()
    getPublicSettingsMock.mockReset()
    pushMock.mockReset()
    getPublicSettingsMock.mockResolvedValue(publicSettings)
  })

  it.each(['visual viewport', 'window'])('keeps mobile input visible when the keyboard resizes the %s', async (target) => {
    const viewport = Object.assign(new EventTarget(), { height: 844, offsetTop: 0, scale: 1 })
    const scrollBy = vi.fn()
    vi.stubGlobal('innerWidth', 390)
    vi.stubGlobal('innerHeight', 844)
    vi.stubGlobal('visualViewport', target === 'window' ? undefined : viewport)
    vi.stubGlobal('scrollBy', scrollBy)
    const resize = async (height: number) => {
      if (target === 'window') {
        vi.stubGlobal('innerHeight', height)
        window.dispatchEvent(new Event('resize'))
      } else {
        viewport.height = height
        viewport.dispatchEvent(new Event('resize'))
      }
      await flushPromises()
    }
    const wrapper = mountLogin(document.body)
    try {
      await flushPromises()
      const page = wrapper.get<HTMLElement>('.auth-page')
      const email = wrapper.get<HTMLInputElement>('#email')
      const password = wrapper.get<HTMLInputElement>('#password')
      expect(document.activeElement).not.toBe(email.element)
      email.element.focus()
      await email.setValue('user@example.com')
      await resize(790)
      expect(page.classes()).not.toContain('keyboard-open')

      vi.spyOn(wrapper.get('label[for="email"]').element, 'getBoundingClientRect').mockReturnValue(new DOMRect(0, 120, 200, 20))
      vi.spyOn(wrapper.get('label[for="password"]').element, 'getBoundingClientRect').mockReturnValue(new DOMRect(0, 214, 200, 20))
      vi.spyOn(wrapper.get('.auth-submit').element, 'getBoundingClientRect').mockReturnValue(new DOMRect(0, 400, 280, 48))
      await resize(360)
      expect(page.classes()).toContain('keyboard-open')
      expect(page.element.style.paddingBottom).toBe(target === 'window' ? '' : '484px')
      expect(scrollBy).toHaveBeenCalledWith({ top: 100, behavior: 'instant' })
      scrollBy.mockClear()

      viewport.offsetTop = 20
      password.element.focus()
      await flushPromises()
      expect(scrollBy).toHaveBeenCalledWith({ top: target === 'window' ? 100 : 80, behavior: 'instant' })
      await resize(844)
      expect(page.classes()).not.toContain('keyboard-open')
      expect(page.element.style.paddingBottom).toBe('')
      expect(document.activeElement).toBe(password.element)
      expect(email.element.value).toBe('user@example.com')
    } finally {
      wrapper.unmount()
      vi.unstubAllGlobals()
    }
  })

  it('keeps the form and consent but refreshes the challenge when switching language or theme', async () => {
    const previousTheme = localStorage.getItem('theme')
    const wasDark = document.documentElement.classList.contains('dark')
    localStorage.setItem('theme', 'light')
    const render = vi.fn<NonNullable<typeof window.turnstile>['render']>(() => 'widget-id')
    vi.stubGlobal('turnstile', { render, remove: vi.fn(), reset: vi.fn() })
    const switchLocale = vi.spyOn(i18n, 'setLocale').mockImplementation(async (code) => {
      locale.value = code
    })
    getPublicSettingsMock.mockResolvedValueOnce({
      ...publicSettings,
      turnstile_enabled: true,
      turnstile_site_key: 'site-key',
      login_agreement_enabled: true,
      login_agreement_mode: 'checkbox',
      login_agreement_documents: [{ id: 'terms', title: '服务条款' }, { id: 'usage-policy', title: 'Site rules' }]
    })
    const wrapper = mountLogin()
    try {
      await flushPromises()
      expect(render.mock.calls[0]![1].language).toBe('zh-cn')
      await wrapper.get('#email').setValue('user@example.com')
      await wrapper.get('#password').setValue('sample-password')
      await wrapper.get('#login-agreement-consent').setValue(true)
      render.mock.calls[0]![1].callback('first-proof')
      await flushPromises()
      expect(wrapper.get('button[type="submit"]').attributes('disabled')).toBeUndefined()

      await wrapper.get('button[aria-label="auth.switchLanguage"]').trigger('click')
      await flushPromises()

      expect(switchLocale).toHaveBeenCalledWith('en')
      expect(render.mock.calls[1]![1].language).toBe('en')
      expect(render.mock.calls[1]![1].theme).toBe('light')
      expect(wrapper.get('button[type="submit"]').attributes('disabled')).toBeDefined()
      render.mock.calls[1]![1].callback('translated-proof')
      await flushPromises()
      expect(wrapper.get('button[type="submit"]').attributes('disabled')).toBeUndefined()

      await wrapper.get('button[aria-label="home.switchToDark"]').trigger('click')
      await flushPromises()
      expect(render.mock.calls[2]![1]).toMatchObject({ language: 'en', theme: 'dark' })
      expect(wrapper.get('button[type="submit"]').attributes('disabled')).toBeDefined()
      expect(wrapper.find('button[aria-label="home.switchToLight"]').exists()).toBe(true)
      expect(wrapper.get<HTMLInputElement>('#email').element.value).toBe('user@example.com')
      expect(wrapper.get<HTMLInputElement>('#password').element.value).toBe('sample-password')
      expect(wrapper.get<HTMLInputElement>('#login-agreement-consent').element.checked).toBe(true)
      expect(wrapper.text()).toContain('legal.documentTitles.terms')
      expect(wrapper.text()).toContain('Site rules')
    } finally {
      wrapper.unmount()
      if (previousTheme === null) localStorage.removeItem('theme')
      else localStorage.setItem('theme', previousTheme)
      document.documentElement.classList.toggle('dark', wasDark)
      vi.unstubAllGlobals()
      switchLocale.mockRestore()
    }
  })

  it('allows typing while loading but requires live settings before submitting', async () => {
    let resolveSettings!: (settings: typeof publicSettings) => void
    getPublicSettingsMock.mockReturnValueOnce(new Promise(resolve => { resolveSettings = resolve }))
    const wrapper = mountLogin()
    expect(wrapper.get('#email').attributes('disabled')).toBeUndefined()
    expect(wrapper.get('#password').attributes('disabled')).toBeUndefined()
    await wrapper.get('#email').setValue('user@example.com')
    await wrapper.get('#password').setValue('secret-123')
    await wrapper.get('form').trigger('submit')
    expect(loginMock).not.toHaveBeenCalled()
    resolveSettings(publicSettings)
    await flushPromises()
    expect(wrapper.get('button[type="submit"]').attributes('disabled')).toBeUndefined()
  })

  it('allows editing before consent, blocks submission, and submits the same values after consent', async () => {
    getPublicSettingsMock.mockResolvedValueOnce({
      ...publicSettings,
      github_oauth_enabled: true,
      login_agreement_enabled: true,
      login_agreement_mode: 'checkbox',
      login_agreement_revision: 'login-test-v1',
      login_agreement_documents: [{ id: 'terms', title: 'Terms', content: 'Terms' }]
    })
    const wrapper = mountLogin()
    await flushPromises()

    for (const selector of ['#email', '#password', 'button[type="submit"]']) {
      expect(wrapper.get(selector).attributes('disabled')).toBeUndefined()
    }
    await wrapper.get('#email').setValue('user@example.com')
    await wrapper.get('#password').setValue('secret-123')
    expect(showWarningMock).not.toHaveBeenCalled()
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(showWarningMock).not.toHaveBeenCalled()
    expect(wrapper.find('.agreement-shake').exists()).toBe(true)
    expect(wrapper.get('#login-agreement-consent').attributes('aria-invalid')).toBe('true')
    expect(loginMock).not.toHaveBeenCalled()

    await wrapper.get('.agreement-shake').trigger('animationend')
    expect(wrapper.find('.agreement-shake').exists()).toBe(false)
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(wrapper.find('.agreement-shake').exists()).toBe(true)
    expect(loginMock).not.toHaveBeenCalled()

    wrapper.getComponent({ name: 'EmailOAuthButtons' }).vm.$emit('start', { provider: 'github' })
    await flushPromises()
    expect(buildOAuthLoginStartURLMock).not.toHaveBeenCalled()

    await wrapper.get('#login-agreement-consent').setValue(true)
    expect(wrapper.find('.agreement-shake').exists()).toBe(false)
    expect(wrapper.get('#login-agreement-consent').attributes('aria-invalid')).toBeUndefined()
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(loginMock).toHaveBeenCalledOnce()
    expect(loginMock).toHaveBeenCalledWith(expect.objectContaining({ email: 'user@example.com', password: 'secret-123' }))

    await wrapper.get('#login-agreement-consent').setValue(false)
    expect(wrapper.get('#email').attributes('disabled')).toBeUndefined()
    expect((wrapper.get('#password').element as HTMLInputElement).value).toBe('secret-123')
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(loginMock).toHaveBeenCalledOnce()
    expect(showWarningMock).not.toHaveBeenCalled()
    wrapper.unmount()
  })

  it('shows the registration entry when registration is enabled', async () => {
    const wrapper = mountLogin()
    await flushPromises()

    expect(wrapper.text()).toContain('auth.signUp')
  })

  it('hides the registration entry when registration is disabled', async () => {
    getPublicSettingsMock.mockResolvedValueOnce({
      ...publicSettings,
      registration_enabled: false
    })

    const wrapper = mountLogin()
    await flushPromises()

    expect(wrapper.text()).not.toContain('auth.signUp')
  })
})
