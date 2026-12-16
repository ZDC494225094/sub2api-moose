import { defineStore } from 'pinia'
import { ref, shallowRef } from 'vue'
import type { CustomMenuIconName } from '@/components/icons/registry'
import { apiClient } from '@/api/client'

export type Scope = 'admin' | 'user'
export interface MenuEntry {
  path: string
  label: string
  icon?: unknown
  iconName?: CustomMenuIconName
  iconSvg?: string
  externalUrl?: string
  hideInSimpleMode?: boolean
  children?: MenuEntry[]
  /**
   * When true, the parent item only toggles the expand/collapse state and
   * does NOT navigate to its `path`. The `path` is purely a stable key.
   */
  expandOnly?: boolean
  /**
   * 可选的功能开关 getter。返回 false 时菜单项被隐藏；返回 undefined/true 时显示。
   * 宽容策略（undefined → 显示）避免 public settings 未加载完成时菜单闪烁消失。
   * Getter 里访问的 reactive 来源（store / composable）会被 computed 自动追踪，
   * 开关切换时菜单自动更新。
   */
  featureFlag?: () => boolean | undefined
}

export interface LayoutEntry { path: string; group: string; hidden: boolean }
export interface LayoutGroup { id: string; title: string }
export interface Layout { groups: LayoutGroup[]; items: LayoutEntry[] }
export type Layouts = Partial<Record<Scope, Layout>>
export type Catalog = Record<Scope, MenuEntry[]>

export function defaultLayout(menu: MenuEntry[]): Layout {
  const groups: LayoutGroup[] = []
  const items: LayoutEntry[] = []
  for (const item of menu) {
    if (item.children) {
      groups.push({ id: item.path, title: item.label })
      for (const child of item.children) items.push({ path: child.path, group: item.path, hidden: false })
    } else {
      items.push({ path: item.path, group: '', hidden: false })
    }
  }
  return { groups, items }
}

// Preserve settings for temporarily unavailable features. Append newly introduced routes.
export function mergeLayout(menu: MenuEntry[], saved?: Layout): Layout {
  const defaults = defaultLayout(menu)
  if (!saved) return defaults
  const groups = (saved.groups ?? []).map(group => ({ ...group }))
  const items = (saved.items ?? []).map(item => ({ ...item }))
  const known = new Set(items.map(item => item.path))
  for (const item of defaults.items) {
    if (known.has(item.path)) continue
    if (item.group && !groups.some(group => group.id === item.group)) {
      groups.push(defaults.groups.find(group => group.id === item.group)!)
    }
    items.push(item)
  }
  return { groups, items }
}

// Only use links from the already filtered menu. Saved paths are lookup keys.
export function arrangeMenu(menu: MenuEntry[], saved: Layout | undefined, folderIcon: unknown): MenuEntry[] {
  if (!saved) return menu.filter(item => !item.children || item.children.length > 0)
  const layout = mergeLayout(menu, saved)
  const links = new Map<string, MenuEntry>()
  for (const item of menu) {
    if (item.children) {
      for (const child of item.children) links.set(child.path, child)
    } else links.set(item.path, item)
  }
  const result: MenuEntry[] = []
  const folders = new Map<string, MenuEntry & { children: MenuEntry[] }>()
  for (const row of layout.items) {
    const link = links.get(row.path)
    if (row.hidden || !link) continue
    const group = layout.groups.find(group => group.id === row.group)
    if (!group) {
      result.push(link)
      continue
    }
    let folder = folders.get(group.id)
    if (!folder) {
      folder = { path: 'folder:' + group.id, label: group.title, icon: folderIcon, expandOnly: true, children: [] }
      folders.set(group.id, folder)
      result.push(folder)
    }
    folder.children.push(link)
  }
  return result
}

const adminEndpoint = '/admin/settings/sidebar-layout'
export const useSidebarLayout = defineStore('sidebar-layout', () => {
  const layouts = ref<Layouts>({})
  const catalog = shallowRef<Catalog>({ admin: [], user: [] })
  const loaded = ref(false)
  const error = ref(false)
  let currentScope: Scope | undefined
  let revision = 0
  let loadedAt = 0
  let loading = false

  async function load(scope: Scope, force = false) {
    if (currentScope !== scope) {
      currentScope = scope
      loaded.value = false
      layouts.value = {}
      loading = false
    }
    if (loading || (!force && loaded.value && Date.now() - loadedAt < 60000)) return
    const request = ++revision
    loading = true
    error.value = false
    try {
      const { data } = await apiClient.get<Layouts>(scope === 'admin' ? adminEndpoint : '/user/sidebar-layout')
      if (revision !== request) return
      layouts.value = data
      loadedAt = Date.now()
      loaded.value = true
    } catch {
      if (revision === request) error.value = true
    } finally {
      if (revision === request) loading = false
    }
  }

  async function save(next: Layouts) {
    const { data } = await apiClient.put<Layouts>(adminEndpoint, next)
    if (currentScope !== 'admin') return
    revision++
    loading = false
    layouts.value = data
    loadedAt = Date.now()
    loaded.value = true
    error.value = false
  }
  return { catalog, layouts, loaded, error, load, save }
})
