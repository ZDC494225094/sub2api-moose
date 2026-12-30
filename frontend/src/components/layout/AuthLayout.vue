<template>
  <div
    class="auth-layout relative overflow-hidden"
    :class="variant ? 'auth-with-hero' : 'flex min-h-screen items-center justify-center p-4'"
  >
    <!-- Background -->
    <div
      class="auth-layout-bg absolute inset-0 bg-gradient-to-br from-gray-50 via-primary-50/30 to-gray-100 dark:from-dark-950 dark:via-dark-900 dark:to-dark-950"
    ></div>

    <!-- Decorative Elements -->
    <div class="auth-layout-decor pointer-events-none absolute inset-0 overflow-hidden">
      <!-- Gradient Orbs -->
      <div
        class="absolute -right-40 -top-40 h-80 w-80 rounded-full bg-primary-400/20 blur-3xl"
      ></div>
      <div
        class="absolute -bottom-40 -left-40 h-80 w-80 rounded-full bg-primary-500/15 blur-3xl"
      ></div>
      <div
        class="absolute left-1/2 top-1/2 h-96 w-96 -translate-x-1/2 -translate-y-1/2 rounded-full bg-primary-300/10 blur-3xl"
      ></div>

      <!-- Grid Pattern -->
      <div
        class="absolute inset-0 bg-[linear-gradient(rgba(20,184,166,0.03)_1px,transparent_1px),linear-gradient(90deg,rgba(20,184,166,0.03)_1px,transparent_1px)] bg-[size:64px_64px]"
      ></div>
    </div>

    <div
      v-if="variant"
      class="auth-page"
      :class="{ 'auth-register': variant === 'register', 'keyboard-open': keyboardOpen }"
      :style="{ paddingBottom: keyboardInset ? keyboardInset + 'px' : undefined }"
    >
      <header class="auth-header">
        <div v-if="settingsLoaded" class="auth-brand">
          <img :src="siteLogo || '/logo.svg'" alt="" />
          <span class="truncate">{{ siteName }}</span>
        </div>
        <div class="auth-actions">
          <RouterLink
            v-if="!appStore.backendModeEnabled"
            class="auth-home-link"
            to="/"
            :aria-label="t('auth.backToHome')"
            :title="t('auth.backToHome')"
          >
            <Icon name="arrowLeft" size="sm" aria-hidden="true" />
            <span>{{ t('auth.backToHome') }}</span>
          </RouterLink>
          <div class="auth-preferences">
            <button
              type="button"
              :disabled="switchingLanguage"
              :aria-label="t('auth.switchLanguage')"
              :title="t('auth.switchLanguage')"
              @click="switchLanguage"
            >
              <Icon name="globe" size="sm" aria-hidden="true" />
              <span :lang="nextLocale">{{ nextLocale === 'en' ? 'EN' : '中文' }}</span>
            </button>
            <ThemeToggle />
          </div>
        </div>
      </header>
      <main class="auth-columns">
        <div class="auth-hero">
          <div class="auth-hero-art">
            <ProviderGlobe :is-dark="isDark" :site-logo="siteLogo" />
          </div>
          <p>{{ t('auth.loginTagline') }}<span>{{ t('auth.loginTaglineEmphasis') }}</span></p>
        </div>
        <section ref="panel" class="auth-layout-card auth-panel" @focusin="updateKeyboard">
          <slot />
          <div v-if="$slots.footer" class="auth-panel-footer">
            <slot name="footer" />
          </div>
        </section>
      </main>
      <footer class="auth-copyright">
        <template v-if="settingsLoaded">&copy; {{ currentYear }} {{ siteName }}</template>
      </footer>
    </div>

    <div v-else class="relative z-10 w-full max-w-md">
      <!-- Logo/Brand -->
      <div class="mb-8 text-center">
        <!-- Custom Logo or Default Logo -->
        <template v-if="settingsLoaded">
          <div
            class="auth-layout-logo mb-4 inline-flex h-16 w-16 items-center justify-center overflow-hidden rounded-2xl shadow-lg shadow-primary-500/30"
          >
            <img :src="siteLogo || '/logo.svg'" alt="Logo" class="h-full w-full object-contain" />
          </div>
          <h1 class="auth-layout-title text-gradient mb-2 text-3xl font-bold">
            {{ siteName }}
          </h1>
          <p class="auth-layout-subtitle text-sm text-gray-500 dark:text-dark-400">
            {{ siteSubtitle }}
          </p>
        </template>
      </div>

      <!-- Card Container -->
      <div class="auth-layout-card card-glass rounded-2xl p-8 shadow-glass">
        <slot />
      </div>

      <!-- Footer Links -->
      <div class="mt-6 text-center text-sm">
        <slot name="footer" />
      </div>

      <!-- Copyright -->
      <div class="mt-8 text-center text-xs text-gray-400 dark:text-dark-500">
        &copy; {{ currentYear }} {{ siteName }}. All rights reserved.
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, defineAsyncComponent, nextTick, onMounted, ref } from 'vue'
import { useEventListener } from '@vueuse/core'
import { useI18n } from 'vue-i18n'
import { setLocale } from '@/i18n'
import Icon from '@/components/icons/Icon.vue'
import ThemeToggle from '@/components/common/ThemeToggle.vue'
import { useThemeMode } from '@/extensions/modules/console-theme/themeMode'
import { useAppStore } from '@/stores'
import { sanitizeUrl } from '@/utils/url'

defineProps<{ variant?: 'login' | 'register' }>()

const ProviderGlobe = defineAsyncComponent(() => import('@/features/premium-home/runtime/ProviderGlobe.vue'))
const { t, locale } = useI18n()
const { isDark } = useThemeMode()
const nextLocale = computed(() => locale.value === 'zh' ? 'en' : 'zh')
const switchingLanguage = ref(false)
const appStore = useAppStore()

const siteName = computed(() => appStore.siteName || 'Sub2API')
const siteLogo = computed(() => sanitizeUrl(appStore.siteLogo || '', { allowRelative: true, allowDataUrl: true }))
const siteSubtitle = computed(() => appStore.cachedPublicSettings?.site_subtitle || 'Subscription to API Conversion Platform')
const settingsLoaded = computed(() => appStore.publicSettingsLoaded)

const currentYear = computed(() => new Date().getFullYear())

const panel = ref<HTMLElement | null>(null)
const keyboardOpen = ref(false)
const keyboardInset = ref(0)
let restingHeight = 0
let layoutWidth = 0

function revealField(field: HTMLInputElement) {
  if (!keyboardOpen.value || !panel.value || document.activeElement !== field) return
  const viewport = window.visualViewport
  const top = viewport?.offsetTop ?? 0
  const height = viewport?.height ?? window.innerHeight
  const gutter = 12
  const bounds = field.getBoundingClientRect()
  const labelTop = field.labels?.[0]?.getBoundingClientRect().top ?? bounds.top
  const submit = field.form?.querySelector('.auth-submit')?.getBoundingClientRect()
  // Include the primary action only when the field and its label will still fit.
  const bottom = submit && submit.bottom - labelTop <= height - 2 * gutter ? submit.bottom : bounds.bottom
  let shift = Math.min(0, labelTop - top - gutter)
  if (bottom > top + height - gutter) {
    const needed = bottom - top - height + gutter
    // Scroll to a natural boundary instead of leaving a cut-off header or title.
    const cardStart = panel.value.getBoundingClientRect().top - top
    const formStart = (field.form?.getBoundingClientRect().top ?? labelTop) - top - gutter
    shift = [cardStart, formStart].find(offset => offset >= needed) ?? needed
  }
  if (shift) window.scrollBy({ top: shift, behavior: 'instant' })
}

function updateKeyboard() {
  if (!panel.value) return
  const viewport = window.visualViewport
  if (viewport && viewport.scale > 1.05) return
  const field = document.activeElement
  const editing = field instanceof HTMLInputElement && field.classList.contains('input') && panel.value.contains(field)
  const { innerHeight, innerWidth } = window
  if (layoutWidth !== innerWidth || (!editing && !keyboardOpen.value)) {
    layoutWidth = innerWidth
    restingHeight = innerHeight
  }

  // Some browsers resize the whole page, others shrink just the visual viewport.
  // Ignore smaller height changes from browser toolbars and wait for the keyboard
  // to retract before restoring the globe, even when focus moves to a button.
  const visibleHeight = viewport?.height ?? innerHeight
  const mobile = innerWidth <= 860 || window.matchMedia('(pointer: coarse)').matches
  const lostHeight = Math.max(restingHeight, innerHeight) - visibleHeight
  keyboardOpen.value = mobile && (editing || keyboardOpen.value) && lostHeight > 100
  keyboardInset.value = keyboardOpen.value ? Math.max(0, innerHeight - visibleHeight) : 0
  if (keyboardOpen.value && editing) void nextTick(() => revealField(field))
}

async function switchLanguage() {
  if (switchingLanguage.value) return
  switchingLanguage.value = true
  try {
    await setLocale(nextLocale.value)
  } catch {
    appStore.showError(t('auth.languageSwitchFailed'))
  } finally {
    switchingLanguage.value = false
  }
}

onMounted(() => {
  appStore.fetchPublicSettings()
  if (!panel.value) return
  updateKeyboard()
  useEventListener(window, 'resize', updateKeyboard)
  useEventListener(window.visualViewport, 'resize', updateKeyboard)
  if (window.innerWidth > 860 && window.matchMedia('(pointer: fine)').matches && document.activeElement === document.body) {
    panel.value.querySelector<HTMLInputElement>('input[autocomplete="email"]')?.focus({ preventScroll: true })
  }
})
</script>

<style scoped>
.text-gradient {
  @apply bg-gradient-to-r from-primary-600 to-primary-500 bg-clip-text text-transparent;
}

.auth-with-hero .auth-layout-decor { opacity: .6; }

.auth-page {
  --page-inset: 4.6%;
  position: relative;
  display: flex;
  flex-direction: column;
  margin: auto;
  width: min(100%, 2400px);
  min-height: 100vh;
  min-height: 100svh;
  color: var(--ct-ink, #172033);
}

.dark .auth-page { color: var(--ct-ink, #f8fafc); }

.auth-header, .auth-brand, .auth-actions, .auth-home-link {
  display: flex;
  align-items: center;
  gap: 12px;
}

.auth-header {
  position: relative;
  z-index: 1;
  min-height: clamp(68px, 10vh, 102px);
  padding: 12px var(--page-inset);
}

.auth-brand {
  min-width: 0;
  font-size: 23px;
  font-weight: 750;
  letter-spacing: -.04em;
}

.auth-brand img {
  flex: none;
  width: 40px;
  height: 40px;
  object-fit: contain;
  border-radius: 12px;
  background: white;
  box-shadow: 0 0 0 1px #1818180a, 0 4px 10px #18181812;
}

.auth-actions {
  flex: none;
  margin-left: auto;
  gap: 24px;
}

.auth-home-link {
  gap: 8px;
  min-height: 40px;
  font-size: 14px;
  opacity: .8;
}

.auth-home-link:hover { opacity: 1; }

.auth-preferences {
  display: flex;
  align-items: center;
  padding: 2px;
  border: 1px solid var(--ct-line-input, #8491a538);
  border-radius: 999px;
  background: #ffffffa6;
  box-shadow: 0 2px 6px #15171e08;
}

.dark .auth-preferences { background: #ffffff0d; }

.auth-preferences button {
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 6px;
  min-width: 36px;
  height: 36px;
  border-radius: 999px;
  font-size: 13px;
  font-weight: 600;
}

.auth-preferences button:first-child { min-width: 68px; }
.auth-preferences button:hover { background: var(--ct-fill, #8491a51c); }
.auth-preferences button:focus-visible { outline: 2px solid var(--ct-blue, #315cf4); }
.auth-preferences button:disabled { cursor: wait; opacity: .65; }

.auth-hero {
  --globe-earth-width: clamp(75%, 660px, 81%);
  min-width: 0;
  width: 100%;
  text-align: center;
}

.auth-hero p {
  margin: clamp(12px, 2vh, 24px) 0 0;
  font-size: clamp(22px, 2.4vw, 38px);
  font-weight: 750;
  letter-spacing: -.035em;
  line-height: 1.35;
  text-wrap: balance;
}

.auth-hero p span {
  background: linear-gradient(105deg, currentColor, var(--ct-muted, #8491a5));
  background-clip: text;
  -webkit-text-fill-color: transparent;
}

.auth-hero-art { aspect-ratio: 100 / 72; }

.auth-columns {
  --hero-size: clamp(52.5%, 920px, 58%);
  flex: 1;
  display: grid;
  /* Keep the columns together when the globe reaches its height limit. */
  grid-template-columns: minmax(0, min(var(--hero-size), 100svh)) clamp(380px, 31.5vw, 456px);
  justify-content: center;
  align-items: center;
  gap: clamp(48px, 22vw - 210px, 244px);
  padding-right: var(--page-inset);
}

.auth-panel {
  position: relative;
  min-width: 0;
  padding: clamp(28px, 4.8vh, 44px) clamp(28px, 2.7vw, 40px);
  border: 1px solid #fff9;
  border-radius: 32px;
  background: #ffffffc9;
  box-shadow: 0 24px 72px -30px #19264238;
  backdrop-filter: blur(28px);
}

.dark .auth-with-hero .auth-panel {
  border-color: #ffffff42;
  border-top-color: #ffffff61;
  background: linear-gradient(145deg, #ffffff10, transparent 35%, #ffffff03), var(--ct-surface-glass, #0f172ad9);
  box-shadow: 0 24px 64px -18px #0008, inset 0 1px 0 #ffffff14;
}

.auth-panel-footer {
  margin-top: clamp(18px, 3vh, 30px);
  text-align: center;
  font-size: 14px;
}

.auth-copyright {
  padding-block: clamp(16px, 3vh, 32px);
  text-align: center;
  font-size: 12px;
  color: var(--ct-muted, #8491a5);
}

@media (min-width: 861px) and (min-height: 900px) {
  .auth-panel { padding-block: clamp(44px, 5.4vh, 56px); }
  .auth-panel-footer { margin-top: 36px; }
}

@media (min-width: 861px) and (max-height: 800px) {
  .auth-panel { padding-block: 24px; }
  .auth-copyright { padding-block: 12px; }
}

@media (min-width: 861px) {
  .auth-register .auth-panel { padding-block: clamp(22px, 3.4vh, 40px); }
  .auth-register .auth-panel-footer { margin-top: clamp(16px, 2.4vh, 26px); }
}

@media (min-width: 861px) and (max-height: 960px) {
  .auth-register .auth-header { min-height: clamp(60px, 8vh, 78px); padding-block: 8px; }
  .auth-register .auth-copyright { padding-block: 8px; }
  .auth-register .auth-panel { padding-block: clamp(18px, 10vh - 60px, 30px); }
  .auth-register .auth-panel-footer { margin-top: clamp(12px, 6vh - 34px, 22px); }
}

@media (max-width: 860px) {
  .auth-hero { width: min(100%, 36svh); }
  .auth-register .auth-hero { width: min(100%, 32svh); }
  .auth-hero p { display: none; }
  .auth-page { padding-inline: 12px; }
  .auth-header { min-height: 56px; padding: 8px 10px; }
  .auth-brand { font-size: 19px; gap: 8px; }
  .auth-brand img { width: 32px; height: 32px; border-radius: 10px; }
  .auth-actions { gap: 14px; }
  .auth-home-link { font-size: 13px; }
  .auth-columns {
    display: flex;
    flex-direction: column;
    justify-content: center;
    width: min(100%, 460px);
    margin-inline: auto;
    padding: 0;
    gap: 0;
  }
  .auth-page .auth-panel { width: 100%; padding: 20px clamp(16px, 5vw, 30px); border-radius: 24px; }
  .auth-panel-footer { margin-top: 15px; font-size: 13px; }
  .auth-copyright { padding-block: 10px; }
}

.keyboard-open .auth-hero { display: none; }
.keyboard-open .auth-columns {
  display: block;
  width: min(100%, 460px);
  margin-inline: auto;
  padding: 0;
}
.keyboard-open .auth-header { min-height: 52px; padding-block: 6px; }
.keyboard-open .auth-panel { padding-block: 16px; }

@media (max-width: 480px) {
  .auth-header { gap: 6px; padding-inline: 4px; }
  .auth-actions { gap: 4px; }
  .auth-home-link { width: 36px; justify-content: center; }
  .auth-home-link span { display: none; }
}
</style>
