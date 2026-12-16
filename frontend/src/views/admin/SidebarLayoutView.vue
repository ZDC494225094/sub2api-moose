<template>
  <AppLayout>
    <div class="mx-auto max-w-7xl space-y-5">
      <div class="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h2 class="text-xl font-semibold text-gray-900 dark:text-white">{{ t('sidebarEditor.title') }}</h2>
          <p class="mt-1 text-sm text-gray-500 dark:text-gray-400">{{ t('sidebarEditor.intro') }}</p>
        </div>
        <div v-if="ready" class="flex flex-wrap items-center gap-2">
          <span v-if="dirty" class="text-xs text-amber-600 dark:text-amber-400">{{ t('sidebarEditor.draft') }}</span>
          <button class="btn btn-secondary" :disabled="saving" @click="resetTab">{{ t('sidebarEditor.reset') }}</button>
          <button class="btn btn-primary" :disabled="saving || !dirty" @click="save">{{ t('sidebarEditor.save') }}</button>
        </div>
      </div>
      <button v-if="sidebar.error" class="btn btn-secondary" @click="sidebar.load('admin', true)">{{ t('sidebarEditor.retry') }}</button>
      <p v-else-if="!ready" role="status">{{ t('sidebarEditor.loading') }}</p>
      <template v-else>
        <div class="flex flex-wrap items-center justify-between gap-3">
          <div class="inline-flex gap-1 rounded-xl bg-gray-100 p-1 dark:bg-dark-800">
            <button v-for="tab in tabs" :key="tab" class="rounded-lg px-5 py-2 text-sm font-medium"
              :aria-pressed="scope === tab" :class="scope === tab ? 'bg-white text-primary-600 shadow-sm dark:bg-dark-700 dark:text-primary-300' : 'text-gray-500'"
              @click="scope = tab; query = ''">{{ t('sidebarEditor.' + tab) }}</button>
          </div>
          <button v-if="dirty" class="text-sm text-primary-600 dark:text-primary-400" :disabled="saving" @click="discard">{{ t('sidebarEditor.revert') }}</button>
        </div>
        <div class="grid items-start gap-5 xl:grid-cols-[minmax(0,1fr)_280px]">
          <fieldset class="min-w-0 space-y-4" :disabled="saving">
            <div class="card space-y-3 p-4">
              <div class="flex flex-wrap items-center justify-between gap-2">
                <span class="text-sm font-medium">{{ t('sidebarEditor.category') }}</span>
                <form class="flex min-w-0 gap-2" @submit.prevent="addGroup">
                  <input v-model="name" class="input min-w-0 flex-1 sm:max-w-52" maxlength="40" :placeholder="t('sidebarEditor.addName')" :aria-label="t('sidebarEditor.addName')" />
                  <button class="btn btn-secondary shrink-0" :disabled="!name.trim() || layout.groups.length >= 64"><Icon name="plus" size="sm" />{{ t('sidebarEditor.add') }}</button>
                </form>
              </div>
              <div v-if="layout.groups.length" class="grid grid-cols-1 gap-2 sm:grid-cols-2 2xl:grid-cols-3">
                <div v-for="group in layout.groups" :key="group.id" class="flex min-w-0 items-center gap-2 rounded-lg border border-gray-200 px-3 py-2 dark:border-dark-700">
                  <Icon name="folder" size="sm" class="shrink-0 text-primary-500" />
                  <input v-model="group.title" :aria-label="t('sidebarEditor.addName')" maxlength="40" class="min-w-0 flex-1 bg-transparent text-sm" />
                  <button class="text-gray-400 hover:text-red-500" :title="t('sidebarEditor.remove')" :aria-label="t('sidebarEditor.remove')" @click="removeGroup(group.id)"><Icon name="x" size="sm" /></button>
                </div>
              </div>
              <p class="text-xs text-gray-500 dark:text-gray-400">{{ t('sidebarEditor.groupHelp') }}</p>
            </div>
            <div class="card divide-y divide-gray-100 dark:divide-dark-700">
              <div class="flex flex-wrap items-center justify-between gap-2 p-4">
                <input v-model="query" type="search" class="input sm:max-w-xs" :placeholder="t('sidebarEditor.search')" :aria-label="t('sidebarEditor.search')" />
                <span class="text-sm tabular-nums text-gray-500">{{ t('sidebarEditor.count', { shown: known.filter(row => !row.hidden).length, all: known.length }) }}</span>
              </div>
              <p v-if="!rows.length" class="p-6 text-center text-sm text-gray-500">{{ t('sidebarEditor.empty') }}</p>
              <div v-for="(row, index) in rows" :key="row.path" class="flex flex-wrap items-center gap-2 px-4 py-3">
                <button class="rounded-lg p-2" :class="row.hidden ? 'text-gray-400' : 'bg-primary-50 text-primary-600 dark:bg-primary-900/20 dark:text-primary-300'"
                  :aria-label="t(row.hidden ? 'sidebarEditor.show' : 'sidebarEditor.hide') + ' ' + labels.get(row.path)" :aria-pressed="!row.hidden" @click="row.hidden = !row.hidden">
                  <Icon :name="row.hidden ? 'eyeOff' : 'eye'" size="md" />
                </button>
                <div class="min-w-0 flex-1" :class="{ 'opacity-50': row.hidden }">
                  <div class="truncate text-sm font-medium">{{ labels.get(row.path) }}</div>
                  <div class="truncate text-xs text-gray-500">{{ row.path }}</div>
                </div>
                <select v-model="row.group" :aria-label="t('sidebarEditor.category') + ' ' + labels.get(row.path)" class="input order-last w-full text-sm sm:order-none sm:w-44">
                  <option value="">{{ t('sidebarEditor.top') }}</option>
                  <option v-for="group in layout.groups" :key="group.id" :value="group.id">{{ group.title }}</option>
                </select>
                <button v-for="delta in [-1, 1]" :key="delta" class="rounded-lg p-2 text-gray-500 hover:bg-gray-100 disabled:opacity-25 dark:hover:bg-dark-700"
                  :disabled="!rows[index + delta] || !!query.trim()" :aria-label="t(delta < 0 ? 'sidebarEditor.up' : 'sidebarEditor.down') + ' ' + labels.get(row.path)" @click="move(index, delta)">
                  <Icon :name="delta < 0 ? 'arrowUp' : 'arrowDown'" size="sm" />
                </button>
              </div>
            </div>
          </fieldset>
          <aside class="card space-y-3 p-4 xl:sticky xl:top-20 xl:max-h-[calc(100vh-6rem)] xl:overflow-auto">
            <h3 class="text-sm font-semibold">{{ t('sidebarEditor.preview') }}</h3>
            <p v-if="!preview.length" class="text-sm text-gray-500">{{ t('sidebarEditor.noItems') }}</p>
            <div v-for="item in preview" :key="item.path" class="text-sm">
              <div class="flex items-center gap-2"><Icon :name="item.children ? 'folder' : 'link'" size="sm" class="shrink-0 text-gray-400" /><span class="truncate">{{ item.label }}</span></div>
              <div v-if="item.children" class="ml-2 mt-2 space-y-2 border-l pl-4 text-gray-500 dark:border-dark-600 dark:text-gray-400">
                <div v-for="child in item.children" :key="child.path" class="truncate">{{ child.label }}</div>
              </div>
            </div>
          </aside>
        </div>
      </template>
    </div>
  </AppLayout>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import AppLayout from '@/components/layout/AppLayout.vue'
import { useAppStore } from '@/stores/app'
import { arrangeMenu, defaultLayout, mergeLayout, useSidebarLayout, type Layout, type Layouts, type Scope } from '@/stores/sidebarLayout'

const { t } = useI18n()
const app = useAppStore()
const sidebar = useSidebarLayout()
const tabs: Scope[] = ['admin', 'user']
const scope = ref<Scope>('admin')
const name = ref('')
const query = ref('')
const saving = ref(false)
const drafts = ref<Record<Scope, Layout>>({ admin: defaultLayout([]), user: defaultLayout([]) })
const ready = computed(() => sidebar.loaded && !sidebar.error && sidebar.catalog.admin.length > 0)
const layout = computed(() => drafts.value[scope.value])
const menu = computed(() => sidebar.catalog[scope.value])
const labels = computed(() => new Map(menu.value.flatMap(item => item.children ?? [item]).map(item => [item.path, item.label])))
const known = computed(() => layout.value.items.filter(item => labels.value.has(item.path)))
const rows = computed(() => known.value.filter(item => (item.path + ' ' + labels.value.get(item.path)).toLowerCase().includes(query.value.trim().toLowerCase())))
const preview = computed(() => arrangeMenu(menu.value, layout.value, null))
const baseline = ref<Record<Scope, string>>({ admin: '', user: '' })
const changed = (key: Scope) => JSON.stringify(drafts.value[key]) !== baseline.value[key]
const dirty = computed(() => tabs.some(changed))

function discard() {
  for (const key of tabs) {
    drafts.value[key] = mergeLayout(sidebar.catalog[key], sidebar.layouts[key])
    baseline.value[key] = JSON.stringify(drafts.value[key])
  }
  name.value = ''
}
watch([ready, () => sidebar.layouts], () => { if (ready.value) discard() }, { immediate: true })
watch(() => sidebar.catalog, catalog => {
  if (!ready.value) return
  for (const key of tabs) {
    const edited = changed(key)
    drafts.value[key] = mergeLayout(catalog[key], edited ? drafts.value[key] : sidebar.layouts[key])
    baseline.value[key] = JSON.stringify(mergeLayout(catalog[key], sidebar.layouts[key]))
  }
})
function resetTab() {
  drafts.value[scope.value] = defaultLayout(menu.value)
  query.value = ''
}
function addGroup() {
  if (!name.value.trim()) return
  layout.value.groups.push({ id: 'group-' + crypto.randomUUID(), title: name.value.trim() })
  name.value = ''
}
function removeGroup(id: string) {
  layout.value.groups = layout.value.groups.filter(group => group.id !== id)
  for (const row of layout.value.items) if (row.group === id) row.group = ''
}
function move(index: number, delta: number) {
  const items = layout.value.items
  const from = items.indexOf(rows.value[index])
  const to = items.indexOf(rows.value[index + delta])
  const [row] = items.splice(from, 1)
  items.splice(to, 0, row)
}
async function save() {
  const next: Layouts = { ...sidebar.layouts }
  for (const key of tabs) {
    if (!changed(key)) continue
    const draft = drafts.value[key]
    const names = draft.groups.map(group => group.title.trim())
    if (names.includes('') || new Set(names).size !== names.length) {
      scope.value = key
      app.showError(t('sidebarEditor.invalid'))
      return
    }
    if (JSON.stringify(draft) === JSON.stringify(defaultLayout(sidebar.catalog[key]))) delete next[key]
    else next[key] = draft
  }
  saving.value = true
  try {
    await sidebar.save(next)
    app.showSuccess(t('sidebarEditor.saved'))
  } catch {
    app.showError(t('sidebarEditor.failed'))
  } finally {
    saving.value = false
  }
}
</script>
