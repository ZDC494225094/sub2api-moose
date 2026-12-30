<template>
  <div ref="scene" class="provider-globe" :class="{ 'is-paused': !visible }" aria-hidden="true">
    <div class="orbit orbit-back"></div>
    <div class="earth">
      <div v-if="!ready" class="earth-still">
        <canvas ref="stillCanvas" width="800" height="800"></canvas>
        <img :src="siteLogo || '/logo.svg'" alt="" />
      </div>
      <canvas ref="globeCanvas" class="gateway-globe-canvas" :class="{ 'is-ready': ready }"></canvas>
    </div>
    <div class="orbit orbit-front" :style="{ '--count': orbitLogos.length }">
      <span
        v-for="(logo, index) in orbitLogos"
        :key="logo.name"
        class="orbit-position"
        :style="{ '--index': index }"
      >
        <span class="orbit-logo" :title="logo.name">
          <img
            :src="logo.src"
            :class="{ 'invert-ink': logo.invertOn === (isDark ? 'dark' : 'light') }"
            alt=""
            draggable="false"
          />
        </span>
      </span>
    </div>
  </div>
</template>

<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useElementVisibility, usePreferredReducedMotion } from '@vueuse/core'
import { useConsoleThemeApplied } from '@/extensions/modules/console-theme/useConsoleThemeApplied'
import type { PremiumHomeGlobeController, PremiumHomeGlobePalette } from './premium-home-globe'
import { orbitLogos } from './orbit-logos'

const props = defineProps<{ isDark: boolean; siteLogo?: string }>()
const scene = ref<HTMLElement | null>(null)
const stillCanvas = ref<HTMLCanvasElement | null>(null)
const globeCanvas = ref<HTMLCanvasElement | null>(null)
const ready = ref(false)
const visible = useElementVisibility(scene)
const motion = usePreferredReducedMotion()
const glassTheme = useConsoleThemeApplied()
const palette = (): PremiumHomeGlobePalette => glassTheme.value ? 'glass' : 'default'
let controller: PremiumHomeGlobeController | undefined
let idleHandle: number | undefined

watch(() => props.isDark, (dark) => controller?.setTheme(dark))
watch(glassTheme, () => controller?.setPalette(palette()))
watch(motion, (value) => controller?.setAnimating(value !== 'reduce'))
watch(() => props.siteLogo, (logo) => controller?.setSiteLogo(logo || '/logo.svg'))

async function loadGlobe() {
  try {
    const { mountPremiumHomeGlobe } = await import('./premium-home-globe')
    if (!globeCanvas.value) return
    const mounted = await mountPremiumHomeGlobe(globeCanvas.value, {
      variant: 'orbit',
      maxSize: 900,
      maxPixelRatio: 1.75,
      isDark: props.isDark,
      palette: palette(),
      animate: false,
    })
    if (!globeCanvas.value) {
      mounted()
      return
    }
    controller = mounted
    controller.setPalette(palette())
    controller.setTheme(props.isDark)
    controller.setAnimating(motion.value !== 'reduce')
    void controller.setSiteLogo(props.siteLogo || '/logo.svg')
    ready.value = true
  } catch (error) {
    console.warn('Using static globe:', error)
  }
}

onMounted(() => {
  // Keep the map and the orbit visible while WebGL starts or on data-saving devices.
  void import('./globe-still')
    .then(({ drawGlobeStill }) => {
      if (stillCanvas.value) drawGlobeStill(stillCanvas.value)
    })
    .catch((error) => console.warn('Static globe unavailable:', error))
  const connection = (navigator as Navigator & { connection?: { saveData?: boolean; effectiveType?: string } }).connection
  if (connection?.saveData || /(^|-)2g$/.test(connection?.effectiveType || '')) return
  if ('requestIdleCallback' in window) {
    idleHandle = window.requestIdleCallback(loadGlobe, { timeout: 1500 })
  } else {
    void loadGlobe()
  }
})

onBeforeUnmount(() => {
  if (idleHandle !== undefined) window.cancelIdleCallback(idleHandle)
  controller?.()
})
</script>

<style scoped>
.provider-globe {
  --tilt: -12deg;
  position: relative;
  isolation: isolate;
  width: 100%;
  aspect-ratio: 100 / 72;
  user-select: none;
}

.earth {
  position: absolute;
  top: 50%;
  left: 50%;
  width: var(--globe-earth-width, 75%);
  aspect-ratio: 1;
  transform: translate(-50%, -50%);
}

.earth::before {
  content: '';
  position: absolute;
  z-index: -1;
  inset: 84% 17% 4%;
  background: radial-gradient(ellipse, #15171e30, transparent 69%);
  filter: blur(6px);
}

.gateway-globe-canvas,
.earth-still canvas {
  display: block;
  width: 100%;
  height: 100%;
}

.gateway-globe-canvas:not(.is-ready) { visibility: hidden; }

.earth-still {
  position: absolute;
  inset: 11.2%;
  border-radius: 50%;
  background: radial-gradient(circle at 49% 45%, #fff 55%, #e5e5e6 99%);
}

.earth-still img {
  position: absolute;
  left: 68%;
  top: 24%;
  width: 8%;
  aspect-ratio: 1;
  object-fit: contain;
  border-radius: 50%;
  background: white;
  box-shadow: 0 3px 7px #0002;
}

/* Both arcs share the same ellipse. Only the near half is drawn over the globe. */
.orbit {
  position: absolute;
  inset: 31% 3%;
  transform: rotate(var(--tilt));
  pointer-events: none;
}

.orbit::before {
  content: '';
  position: absolute;
  inset: 0;
  border-radius: 50%;
  border: 1px solid #939aa88f;
  box-shadow: inset 0 1px 1px #fff, inset 0 -2px 1px #fff, 0 1px 1px #fffe, 0 3px 4px #36436538;
}

.orbit-back::before { clip-path: inset(-8px -8px 50%); opacity: .8; }
.orbit-front::before { clip-path: inset(50% -8px -8px); }

.orbit-position {
  position: absolute;
  width: clamp(30px, 9.6%, 64px);
  aspect-ratio: 1;
  offset-path: ellipse(50% 50% at 50% 50%);
  offset-rotate: calc(-1 * var(--tilt));
  /* Each logo crosses the visible arc in a quarter cycle. Start between
     the third and fourth logos, with a negative delay even for the last one. */
  --interval: 3.6s;
  animation: orbit-travel calc(var(--count) * var(--interval)) linear infinite;
  animation-delay: calc((var(--index) - var(--count) * 1.125 - 2.3) * var(--interval));
}

@keyframes orbit-travel {
  0% { offset-distance: -9%; opacity: 0; visibility: hidden; transform: scale(.31); }
  2%, 23% { opacity: 0; visibility: hidden; }
  3.3% { opacity: .95; visibility: visible; transform: scale(.5); }
  8% { opacity: 1; transform: scale(.78); }
  12.5% { transform: scale(1); }
  17% { opacity: 1; transform: scale(.78); }
  21.7% { opacity: .95; visibility: visible; transform: scale(.5); }
  25%, 100% { offset-distance: 59%; opacity: 0; visibility: hidden; transform: scale(.31); }
}

.orbit-logo {
  display: grid;
  place-items: center;
  width: 100%;
  height: 100%;
  border-radius: 50%;
  border: 1px solid #fff;
  background: linear-gradient(155deg, #fff 38%, #f4f4f7);
  box-shadow: 0 0 0 1px #141b3010, 0 3px 6px #1016290a, 0 12px 24px -6px #10162938;
  pointer-events: auto;
  transition: transform .22s ease;
}

.orbit-logo img { width: 61%; height: 61%; object-fit: contain; }
.is-paused .orbit-position { animation-play-state: paused; }

.dark .earth-still { background: radial-gradient(circle at 46% 37%, #2d2d2e, #0b0b0b 72%); }
.dark .earth-still canvas { filter: brightness(1.5); }
.dark .orbit::before {
  border-color: #c7d5e784;
  box-shadow: inset 0 -1px 1px #fffe, 0 0 1px #eef4ff99, 0 1px 7px #5c98fa55;
}
.dark .orbit-logo {
  background: linear-gradient(150deg, #444, #1a1a1b 65%);
  border-color: #ffffff73;
  box-shadow: inset 0 1px 2px #ffffff52, 0 8px 22px -4px #000b;
}
.dark .orbit-logo img:not(.invert-ink) { filter: brightness(1.18); }
.invert-ink { filter: invert(1) hue-rotate(180deg); }

@media (min-width: 861px) {
  .orbit::before { border-width: 2px; }
}

@media (hover: hover) {
  .orbit-front:has(.orbit-logo:hover) .orbit-position { animation-play-state: paused; }
  .orbit-logo:hover { transform: scale(1.12); }
}

@media (prefers-reduced-motion: reduce) {
  .orbit-position { animation-play-state: paused; }
  .orbit-logo { transition: none; }
}

@supports not (offset-path: ellipse(50% 50% at 50% 50%)) {
  .orbit-front { display: flex; justify-content: space-evenly; align-items: flex-end; }
  .orbit-position { position: relative; transform: translateY(30%) rotate(12deg); animation: none; }
  .orbit-position:nth-child(n + 7) { display: none; }
}
</style>
