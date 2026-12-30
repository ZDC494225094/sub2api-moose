<template>
  <div class="premium-home docs-home">
    <!-- Unstyled hook: the console theme draws its honeycomb backdrop here. -->
    <div class="home-backdrop" aria-hidden="true"></div>
    <header class="topbar">
      <nav class="shell nav" aria-label="主导航">
        <RouterLink class="brand" to="/">
          <span class="brand-mark" aria-hidden="true">
            <img v-if="siteLogo" class="brand-logo-img" :src="siteLogo" alt="" />
            <svg v-else width="20" height="20" viewBox="0 0 24 24" fill="none">
              <path d="M12 2 21 7v10l-9 5-9-5V7l9-5Z" fill="#2563ff" opacity=".95" />
              <path d="M8 8.3 12 6l4 2.3v4.4L12 15l-4-2.3V8.3Z" fill="#6ddcff" />
            </svg>
          </span>
          <span class="brand-text">{{ siteName }}</span>
        </RouterLink>

        <div class="nav-links">
          <RouterLink to="/">首页</RouterLink>
          <RouterLink :to="{ path: '/', hash: '#plans' }">套餐服务</RouterLink>
          <RouterLink class="active" to="/docs">文档中心</RouterLink>
        </div>

        <div class="nav-actions">
          <RouterLink class="primary-btn" :to="isAuthenticated ? '/dashboard' : '/login'">
            {{ isAuthenticated ? '打开控制台' : '登录' }}
          </RouterLink>
        </div>
      </nav>
    </header>

    <main class="shell guide-shell">
      <div v-if="loading" class="guide-state">正在加载文档…</div>
      <div v-else-if="loadError" class="guide-state">
        <h1>文档暂时无法加载</h1>
        <p>{{ loadError }}</p>
      </div>
      <div v-else :id="chapterId" class="guide-layout" :class="{ 'guide-chapters': manual.chapters }">
        <aside v-if="manual.toc.length" ref="tocRef" class="guide-toc" aria-label="文档目录" @keydown.esc="menuOpen = false">
          <button
            type="button"
            class="guide-menu-toggle"
            aria-controls="guide-menu"
            :aria-expanded="menuOpen"
            @click="menuOpen = !menuOpen"
          >
            <span>目录</span>
            <strong>{{ currentItem?.text }}</strong>
          </button>
          <nav id="guide-menu" ref="menuRef" class="guide-toc-card" :class="{ 'is-open': menuOpen }">
            <p v-if="!manual.chapters" class="guide-toc-title">本页目录</p>
            <template v-for="item in manual.toc" :key="item.id">
              <p v-if="manual.chapters && item.level === 2" class="guide-toc-title">{{ item.text }}</p>
              <a
                v-else
                :href="'#' + item.id"
                :class="{ 'is-h3': !manual.chapters && item.level === 3, 'is-active': item.id === activeId }"
                :aria-current="item.id === activeId ? 'location' : undefined"
                @click="onLinkClick"
              >
                <template v-if="manual.chapters">
                  <img
                    v-if="chapterLogos.has(item.id)"
                    class="guide-toc-icon"
                    :src="'/guide-images/icon-' + chapterLogos.get(item.id) + '.webp'"
                    alt=""
                  />
                  <Icon v-else class="guide-toc-icon" :name="chapterIcons.get(item.id) ?? 'document'" aria-hidden="true" />
                </template>
                {{ item.text }}
              </a>
            </template>
          </nav>
        </aside>
        <article class="guide-article" :class="{ 'guide-index': isIndex }">
          <p v-if="!manual.chapters" class="guide-eyebrow">文档中心</p>
          <h1 class="guide-title">{{ pageTitle }}</h1>
          <p v-if="updatedText" class="guide-meta">更新于 {{ updatedText }}</p>
          <!-- Admin-authored markdown, rendered through marked + DOMPurify. -->
          <!-- eslint-disable-next-line vue/no-v-html -->
          <div ref="contentRef" class="markdown-body" v-html="html" @click="onContentClick" @error.capture="useLocalScreenshot"></div>
          <a v-if="chapterId && !isIndex" class="guide-return" :href="'#' + firstChapter?.id" @click="onLinkClick">
            ← {{ firstChapter?.text }}
          </a>
        </article>
      </div>
    </main>

    <dialog ref="dialogRef" class="guide-lightbox" aria-label="查看截图" @close="lightbox = null">
      <template v-if="lightbox">
        <div class="guide-lightbox-controls">
          <span>{{ lightbox.alt }}</span>
          <button type="button" @click="toggleSize()">{{ fullSize ? '适应屏幕' : '查看原图' }}</button>
          <button type="button" autofocus @click="dialogRef?.close()">关闭</button>
        </div>
        <div ref="viewerRef" class="guide-image-viewer" :class="{ 'is-full': fullSize }" @click.self="dialogRef?.close()">
          <img
            ref="imageRef"
            :src="lightbox.src"
            :alt="lightbox.alt"
            :data-local-screenshot="lightbox.local"
            draggable="false"
            @error="useLocalScreenshot"
            @pointerdown="startPan"
            @pointermove="pan"
            @lostpointercapture="panStart = null"
            @click="toggleSize"
          />
        </div>
      </template>
    </dialog>
  </div>
</template>

<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, shallowRef, watch } from 'vue'
import { onClickOutside } from '@vueuse/core'
import { RouterLink, useRoute, useRouter } from 'vue-router'
import Icon from '@/components/icons/Icon.vue'
import type { IconName } from '@/components/icons/registry'
import { useAppStore, useAuthStore } from '@/stores'
import { useClipboard } from '@/composables/useClipboard'
import { guideAPI } from './api'
import { renderMarkdown, useLocalScreenshot, type GuideContent } from './render'
import '@/features/premium-home/runtime/premium-home.css'
import './guide.css'

const appStore = useAppStore()
const authStore = useAuthStore()
const route = useRoute()
const router = useRouter()
const { copyToClipboard } = useClipboard()

// Chapter anchors stay stable when the guide's display names are edited.
const chapterLogos = new Map([
  ['ccswitch', 'ccswitch'],
  ['magpie', 'magpie'],
  ['codex-desktop', 'codex'],
  ['claude-desktop', 'claude'],
  ['antigravity', 'antigravity'],
  ['harness', 'deepseek'],
  ['workbuddy', 'workbuddy'],
  ['opencode', 'opencode'],
  ['zcode', 'zcode'],
  ['codex-cli', 'codex'],
  ['claude-cli', 'claudecode'],
])
const chapterIcons = new Map<string, IconName>([
  ['start', 'grid'],
  ['account', 'userPlus'],
  ['apikey', 'key'],
  ['test', 'checkCircle'],
  ['troubleshooting', 'questionCircle'],
])

const siteName = computed(() => appStore.cachedPublicSettings?.site_name || appStore.siteName || 'AI Hub')
const siteLogo = computed(() => appStore.cachedPublicSettings?.site_logo || appStore.siteLogo || '')
const isAuthenticated = computed(() => authStore.isAuthenticated)

const loading = ref(true)
const loadError = ref('')
const title = ref('')
const updatedAt = ref<string | null>(null)
const manual = shallowRef<GuideContent>({ toc: [], html: '' })
const tocRef = ref<HTMLElement>()
const menuRef = ref<HTMLElement>()
const menuOpen = ref(false)
const contentRef = ref<HTMLElement>()
const activeHeading = ref('')
const dialogRef = ref<HTMLDialogElement>()
const viewerRef = ref<HTMLElement>()
const imageRef = ref<HTMLImageElement>()
const lightbox = ref<{ src: string; alt: string; local?: string } | null>(null)
const fullSize = ref(false)
let panStart: { x: number; y: number; left: number; top: number } | null = null
let panned = false

const firstChapter = computed(() => manual.value.toc.find(item => item.level === 3))
const chapterId = computed(() => {
  const chapters = manual.value.chapters
  if (!chapters) return undefined
  const requested = route.hash.slice(1)
  return chapters.has(requested) ? requested : firstChapter.value?.id
})
const isIndex = computed(() => !!chapterId.value && chapterId.value === firstChapter.value?.id)
const activeId = computed(() => chapterId.value || activeHeading.value)
const currentItem = computed(() => manual.value.toc.find(item => item.id === activeId.value))
const pageTitle = computed(() => chapterId.value && !isIndex.value ? currentItem.value?.text : title.value)
const html = computed(() => manual.value.chapters?.get(chapterId.value || '') ?? manual.value.html)

onClickOutside(tocRef, () => { menuOpen.value = false })

watch(chapterId, () => {
  menuOpen.value = false
  if (dialogRef.value?.open) dialogRef.value.close()
  if (chapterId.value) document.title = isIndex.value ? title.value : pageTitle.value + ' · ' + title.value
})

watch([activeId, menuOpen], () => {
  const menu = menuRef.value
  const link = menu?.querySelector<HTMLElement>('.is-active')
  if (!menu || !link || !menu.clientHeight) return
  const offset = link.getBoundingClientRect().top - menu.getBoundingClientRect().top
  if (offset < 0 || offset + link.offsetHeight > menu.clientHeight) {
    menu.scrollTop += offset - menu.clientHeight / 2
  }
}, { flush: 'post' })

const updatedText = computed(() => {
  if (!updatedAt.value) return ''
  const date = new Date(updatedAt.value)
  return Number.isNaN(date.getTime()) ? '' : date.toLocaleDateString('zh-CN', { year: 'numeric', month: 'long', day: 'numeric' })
})

// Highlights the table-of-contents entry of the heading nearest the top of the
// viewport (below the sticky top bar) while the reader scrolls.
let headingObserver: IntersectionObserver | undefined
function watchHeadings() {
  headingObserver?.disconnect()
  const root = contentRef.value
  if (!root || typeof IntersectionObserver === 'undefined') return
  const headings = Array.from(root.querySelectorAll<HTMLElement>('h2[id], h3[id]'))
  if (headings.length === 0) return
  activeHeading.value = headings[0].id
  const visible = new Set<string>()
  headingObserver = new IntersectionObserver((entries) => {
    entries.forEach((entry) => {
      if (entry.isIntersecting) visible.add(entry.target.id)
      else visible.delete(entry.target.id)
    })
    const first = headings.find((heading) => visible.has(heading.id))
    if (first) {
      activeHeading.value = first.id
      return
    }
    // Between headings: keep the last one that scrolled above the band.
    const passed = headings.filter((heading) => heading.getBoundingClientRect().top < 120)
    if (passed.length > 0) activeHeading.value = passed[passed.length - 1].id
  }, { rootMargin: '-96px 0px -60% 0px' })
  headings.forEach((heading) => headingObserver?.observe(heading))
}

function showSteps(steps: HTMLDetailsElement, open: boolean) {
  steps.open = open
  const summary = steps.querySelector('summary')
  summary?.focus({ preventScroll: true })
  summary?.scrollIntoView()
}

function onLinkClick(event: MouseEvent) {
  if (event.ctrlKey || event.metaKey || event.shiftKey || event.altKey) return
  menuOpen.value = false
  const anchor = (event.target as Element).closest<HTMLAnchorElement>('a[href^="#"]')
  if (anchor && manual.value.chapters?.has(anchor.hash.slice(1))) {
    event.preventDefault()
    // A prerequisite may link to the next set of steps on this same page.
    const steps = contentRef.value?.querySelector<HTMLDetailsElement>(
      'details[data-chapter="' + anchor.hash.slice(1) + '"]',
    )
    if (steps && contentRef.value?.contains(anchor)) {
      showSteps(steps, true)
      return
    }
    void router.push({ hash: anchor.hash })
  }
}

function startPan(event: PointerEvent) {
  panned = false
  const viewer = viewerRef.value
  // Leave touch scrolling and pinch gestures to the browser.
  if (!viewer || !fullSize.value || event.pointerType !== 'mouse' || event.button !== 0) return
  imageRef.value?.setPointerCapture(event.pointerId)
  panStart = { x: event.clientX, y: event.clientY, left: viewer.scrollLeft, top: viewer.scrollTop }
}

function pan(event: PointerEvent) {
  const viewer = viewerRef.value
  if (!panStart || !viewer || !imageRef.value?.hasPointerCapture(event.pointerId)) return
  const dx = event.clientX - panStart.x
  const dy = event.clientY - panStart.y
  if (Math.abs(dx) + Math.abs(dy) < 4 && !panned) return
  panned = true
  viewer.scrollLeft = panStart.left - dx
  viewer.scrollTop = panStart.top - dy
}

async function toggleSize(event?: MouseEvent) {
  const viewer = viewerRef.value
  const image = imageRef.value
  if (!viewer || !image || (event && panned)) return
  fullSize.value = !fullSize.value
  if (!fullSize.value) return

  // Zoom around the selected control, or the centre for keyboard activation.
  const bounds = image.getBoundingClientRect()
  const x = event && bounds.width ? (event.clientX - bounds.left) / bounds.width : 0.5
  const y = event && bounds.height ? (event.clientY - bounds.top) / bounds.height : 0.5
  await nextTick()
  const frame = viewer.getBoundingClientRect()
  const original = image.getBoundingClientRect()
  viewer.scrollLeft += original.left + x * original.width - frame.left - viewer.clientWidth / 2
  viewer.scrollTop += original.top + y * original.height - frame.top - viewer.clientHeight / 2
}

async function onContentClick(event: MouseEvent) {
  const target = event.target as Element
  if (target.closest('a')) return onLinkClick(event)
  const button = target.closest('button')
  if (button?.classList.contains('guide-resume')) {
    const steps = button.closest('details')
    if (steps) showSteps(steps, false)
    return
  }
  if (button?.classList.contains('guide-copy-code')) {
    const code = button.previousElementSibling?.textContent?.replace(/\n$/, '')
    if (code && await copyToClipboard(code, '已复制')) {
      button.textContent = '已复制'
      window.setTimeout(() => { button.textContent = '复制' }, 1800)
    }
    return
  }
  const img = target instanceof HTMLImageElement ? target : button?.querySelector('img')
  if (!img) return
  fullSize.value = false
  panned = false
  panStart = null
  lightbox.value = { src: img.src, alt: img.alt, local: img.dataset.localScreenshot }
  await nextTick()
  dialogRef.value?.showModal()
}

onMounted(async () => {
  try {
    await appStore.fetchPublicSettings()
  } catch { /* brand falls back to defaults */ }
  try {
    const cfg = await guideAPI.getPublic()
    title.value = cfg.title
    updatedAt.value = cfg.is_default ? null : cfg.updated_at
    document.title = cfg.title
    manual.value = renderMarkdown(cfg.content_md, true, cfg.image_base_url)
  } catch {
    loadError.value = '文档中心暂时不可用，请稍后再试。'
  } finally {
    loading.value = false
  }
  if (manual.value.chapters) return
  await nextTick()
  watchHeadings()
  const target = document.getElementById(route.hash.slice(1))
  if (target && contentRef.value?.contains(target)) target.scrollIntoView()
})

onBeforeUnmount(() => headingObserver?.disconnect())
</script>
