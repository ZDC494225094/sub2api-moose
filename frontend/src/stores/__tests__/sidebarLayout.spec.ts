import { describe, expect, it, vi } from 'vitest'
import { arrangeMenu, mergeLayout, type Layout } from '../sidebarLayout'

vi.mock('@/api/client', () => ({ apiClient: {} }))

describe('sidebar layouts', () => {
  const saved: Layout = {
    groups: [{ id: 'tools', title: 'Tools' }],
    items: [
      { path: '/disabled', group: 'tools', hidden: false },
      { path: '/custom/help', group: 'tools', hidden: false },
      { path: '/keys', group: '', hidden: true }
    ]
  }

  it('preserves hidden entries, omits unavailable links and keeps external links intact', () => {
    const help = { path: '/custom/help', label: 'Help', externalUrl: 'https://example.com/' }
    const menu = [help, { path: '/keys', label: 'Keys' }, { path: '/new', label: 'New' }]
    const arranged = arrangeMenu(menu, saved, null)
    expect(arranged.map(item => item.label)).toEqual(['Tools', 'New'])
    expect(arranged[0].children).toEqual([help])
    expect(mergeLayout(menu, saved).items.map(item => item.path)).toEqual(['/disabled', '/custom/help', '/keys', '/new'])
  })

  it('hides empty folders and allows moving an existing child back to the top level', () => {
    const link = { path: '/custom/help', label: 'Help' }
    const menu = [{ path: '/links', label: 'Links', children: [link] }]
    const draft = mergeLayout(menu, saved)
    draft.items[1].group = ''
    expect(arrangeMenu(menu, draft, null)).toEqual([link])
    expect(saved.items[1].group).toBe('tools')
  })
})
