import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'

const getPublic = vi.fn()
const copyToClipboard = vi.fn()
const push = vi.fn()
const route = { hash: '' }

vi.mock('vue-router', () => ({
  RouterLink: { template: '<a><slot /></a>' },
  useRoute: () => route,
  useRouter: () => ({ push }),
}))

vi.mock('@/composables/useClipboard', () => ({
  useClipboard: () => ({ copyToClipboard }),
}))

vi.mock('../api', () => ({
  guideAPI: { getPublic: () => getPublic() },
}))

vi.mock('@/stores', () => ({
  useAppStore: () => ({
    cachedPublicSettings: { site_name: '麋鹿云', site_logo: '' },
    siteName: '麋鹿云',
    siteLogo: '',
    fetchPublicSettings: vi.fn().mockResolvedValue(undefined),
  }),
  useAuthStore: () => ({ isAuthenticated: false }),
}))

import GuideView from '../GuideView.vue'

const content = ['## 一、注册账号', '正文', '### 细节', '正文', '## 二、充值', '正文'].join('\n\n')
const chapters = [
  '<!-- guide:chapters -->',
  '## 教程',
  '### 选择应用 {#start}',
  '[![](/icon.webp) 客户端](#client)',
  '### 密钥 {#key}',
  '创建一把密钥',
  '<nav>下一章</nav>',
  '### 客户端 {#client}',
  '[查看密钥步骤](#key)',
  '> [配置密钥](#key)',
  '~~~text\n第一行\n第二行\n~~~',
  '![发送位置](/send.webp)',
].join('\n\n')

class FakeObserver {
  static instances: FakeObserver[] = []
  observed: Element[] = []
  constructor(public callback: IntersectionObserverCallback) {
    FakeObserver.instances.push(this)
  }
  observe(element: Element) { this.observed.push(element) }
  disconnect() { this.observed = [] }
  unobserve() {}
  takeRecords() { return [] }
}

function mountView() {
  return mount(GuideView, { global: { stubs: { RouterLink: { template: '<a><slot /></a>' } } } })
}

describe('docs centre view', () => {
  beforeEach(() => {
    route.hash = ''
    push.mockReset()
    copyToClipboard.mockReset()
    FakeObserver.instances = []
    vi.stubGlobal('IntersectionObserver', FakeObserver)
  })

  afterEach(() => {
    vi.unstubAllGlobals()
    getPublic.mockReset()
  })

  it('falls back to the index and navigates to a chapter when its icon is clicked', async () => {
    route.hash = '#missing'
    getPublic.mockResolvedValue({ title: '使用手册', content_md: chapters, is_default: true })
    const wrapper = mountView()
    await flushPromises()
    expect(wrapper.get('.guide-title').text()).toBe('使用手册')
    expect(wrapper.get('.guide-toc-card a.is-active').attributes('href')).toBe('#start')
    expect(wrapper.find('.guide-copy-code').exists()).toBe(false)
    await wrapper.get('.guide-index a img').trigger('click')
    expect(push).toHaveBeenCalledWith({ hash: '#client' })
    expect(wrapper.find('dialog img').exists()).toBe(false)
    wrapper.unmount()
  })

  it('opens the requested client, expands prerequisites in place and copies the full command', async () => {
    route.hash = '#client'
    getPublic.mockResolvedValue({ title: '使用手册', content_md: chapters, is_default: true })
    copyToClipboard.mockResolvedValue(true)
    const wrapper = mountView()
    await flushPromises()
    expect(wrapper.get('.guide-title').text()).toBe('客户端')
    expect(wrapper.get('.guide-toc-card a.is-active').attributes('href')).toBe('#client')
    const steps = wrapper.get('details')
    const scroll = vi.fn()
    steps.get('summary').element.scrollIntoView = scroll
    await wrapper.get('.markdown-body a[href="#key"]').trigger('click')
    expect(steps.element.open).toBe(true)
    await steps.get('.guide-resume').trigger('click')
    expect(steps.element.open).toBe(false)
    expect(scroll).toHaveBeenCalledTimes(2)
    expect(push).not.toHaveBeenCalled()

    await wrapper.get('.guide-copy-code').trigger('click')
    expect(copyToClipboard).toHaveBeenCalledWith('第一行\n第二行', '已复制')
    expect(wrapper.get('.guide-copy-code').text()).toBe('已复制')
    await wrapper.get('.guide-return').trigger('click')
    expect(push).toHaveBeenCalledWith({ hash: '#start' })
    wrapper.unmount()
  })

  it.each(['![截图](/send.webp)', '行内 ![截图](/send.webp) 说明'])('enlarges an unlinked image in %s', async (md) => {
    getPublic.mockResolvedValue({ title: '使用手册', content_md: md, is_default: false })
    const wrapper = mountView()
    await flushPromises()
    const dialog = wrapper.get('dialog')
    dialog.element.showModal = vi.fn()
    await wrapper.get('.markdown-body img').trigger('click')
    await flushPromises()
    expect(dialog.element.showModal).toHaveBeenCalledOnce()
    expect(dialog.get('img').attributes('alt')).toBe('截图')
    await dialog.get('img').trigger('click')
    expect(dialog.get('.guide-image-viewer').classes()).toContain('is-full')
    wrapper.unmount()
  })

  it('shows the update date only for an edited manual', async () => {
    getPublic.mockResolvedValue({ title: '使用手册', content_md: content, updated_at: '2026-11-05T08:00:00Z', is_default: false })
    const edited = mountView()
    await flushPromises()
    expect(edited.find('.guide-eyebrow').text()).toBe('文档中心')
    expect(edited.find('.guide-meta').text()).toContain('2026')
    edited.unmount()

    getPublic.mockResolvedValue({ title: '使用手册', content_md: content, updated_at: null, is_default: true })
    const fallback = mountView()
    await flushPromises()
    expect(fallback.find('.guide-meta').exists()).toBe(false)
    fallback.unmount()
  })

  it('marks the table-of-contents entry of the heading in view', async () => {
    getPublic.mockResolvedValue({ title: '使用手册', content_md: content, updated_at: null, is_default: true })
    const wrapper = mountView()
    await flushPromises()

    const links = wrapper.findAll('.guide-toc-card a')
    expect(links).toHaveLength(3)
    expect(links[0].classes()).toContain('is-active')
    expect(links[0].attributes('aria-current')).toBe('location')

    const observer = FakeObserver.instances.at(-1)!
    expect(observer.observed).toHaveLength(3)
    observer.callback([{ target: observer.observed[2], isIntersecting: true } as unknown as IntersectionObserverEntry], observer as unknown as IntersectionObserver)
    await wrapper.vm.$nextTick()
    expect(links[2].classes()).toContain('is-active')
    expect(links[0].classes()).not.toContain('is-active')
    wrapper.unmount()
    expect(observer.observed).toHaveLength(0)
  })
})
