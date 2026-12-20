import { flushPromises, mount } from '@vue/test-utils'
import { expect, it, vi } from 'vitest'
import BotNotifyView from './BotNotifyView.vue'
import { botAPI, type Status } from './api'

vi.mock('./api', () => {
  const bot = {
    id: 7, name: 'QQ', platform: 'qq', bot_token: '****', chat_ids: ['group:test'],
    receive_enabled: true, push_enabled: true, announce_sync_enabled: true,
    push_template: '{channel_status}', interval_minutes: 60,
  }
  return {
    botAPI: {
      listBots: async () => [bot],
      getBot: async () => ({ ...bot }),
      status: vi.fn(),
      rules: async () => [],
      messages: async () => ({ items: [], total: 0 }),
      aiConfig: async () => ({}),
      aiKeys: async () => [],
      aiRecords: async () => ({ items: [], total: 0 }),
    },
  }
})

it('shows lock contention, failed status reads and automatic takeover separately', async () => {
  const waiting: Status = {
    bot: { id: 123, username: 'QQ' }, polling: false, pushing: false, announcing: false,
    waiting_for_lease: true, last_error: '', last_error_at: null,
  }
  vi.mocked(botAPI.status)
    .mockResolvedValueOnce(waiting)
    .mockRejectedValueOnce(new Error('offline'))
    .mockResolvedValueOnce({ ...waiting, waiting_for_lease: false, polling: true, pushing: true, announcing: true })
  vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval'] })
  const wrapper = mount(BotNotifyView, {
    global: { stubs: { AppLayout: { template: '<main><slot /></main>' }, Icon: true, BaseDialog: true } },
  })
  try {
    await flushPromises()
    expect(wrapper.get('article').text()).toContain('等待任务锁')
    await wrapper.findAll('button').find(button => button.text().includes('管理配置'))!.trigger('click')
    await flushPromises()
    const status = wrapper.get('.config-status')
    expect(status.text()).toContain('等待任务锁')
    expect(status.text()).not.toContain('已停止')
    await vi.advanceTimersByTimeAsync(5000)
    expect(status.text()).toContain('暂时无法读取状态')
    await vi.advanceTimersByTimeAsync(5000)
    expect(status.text()).toContain('收消息 · 运行中')
    expect(status.text()).toContain('定时推送 · 运行中')
    expect(status.text()).toContain('公告同步 · 运行中')
  } finally {
    wrapper.unmount()
    vi.useRealTimers()
  }
})
