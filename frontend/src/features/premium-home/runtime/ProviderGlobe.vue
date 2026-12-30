<template>
  <div ref="scene" class="provider-globe" :class="{ 'is-paused': !visible }" aria-hidden="true">
    <div v-for="side in ['back', 'front']" :key="side" class="orbit" :class="'orbit-' + side">
      <svg class="orbit-track" width="100%" height="100%" fill="none">
        <ellipse v-bind="ellipse" class="orbit-rail" />
        <!-- The two half-dashes wrap around zero so the light stays centered on both bends. -->
        <g class="orbit-glint" stroke-linecap="round">
          <ellipse v-bind="ellipse" class="glint-halo" stroke-dasharray="0 1000" />
          <ellipse v-bind="ellipse" class="glint-tail" stroke-dasharray="28 944 28 0" />
          <ellipse v-bind="ellipse" class="glint-beam" stroke-dasharray="15 970 15 0" />
          <ellipse v-bind="ellipse" class="glint-core" stroke-dasharray="0 1000" />
        </g>
      </svg>
    </div>
    <div class="earth">
      <div v-if="!ready" class="earth-still">
        <canvas ref="stillCanvas" width="800" height="800"></canvas>
        <img :src="siteLogo || '/logo.svg'" alt="" />
      </div>
      <canvas ref="globeCanvas" class="gateway-globe-canvas" :class="{ 'is-ready': ready }"></canvas>
    </div>
    <div class="orbit orbit-logos" :style="{ '--count': orbitLogos.length }">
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
const ellipse = { cx: '50%', cy: '50%', rx: '50%', ry: '50%', pathLength: 1000 }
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
  --interval: 3.6s;
  --sphere-inset: 11.16%; /* Silhouette for the 42° camera at 3.5 globe radii. */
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

.earth::after {
  content: '';
  position: absolute;
  inset: var(--sphere-inset);
  border-radius: 50%;
  pointer-events: none;
  background: linear-gradient(142deg, #fff4, transparent 32% 64%, #93afd318 91%);
  box-shadow: inset 1px 1px 2px #fff9, 0 0 1px #8cadda6b, 0 0 24px #8baef832, 0 0 62px #76a4f423;
}

.dark .earth::after {
  background: linear-gradient(145deg, #9bbff41c, transparent 36% 74%, #5794e906);
  box-shadow: inset 1px 1px 2px #bcd9ff66, 0 0 1px #c6deffb3, 0 0 18px #5c9dff54, 0 0 70px #3a7ec933;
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
  inset: var(--sphere-inset);
  border-radius: 50%;
  background: radial-gradient(circle at 32% 27%, #fff 45%, #dde6f4 92%);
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

/* Split the same path in local coordinates before tilting it, with the globe between the halves. */
.orbit {
  position: absolute;
  inset: 31% 3%;
  transform: rotate(var(--tilt));
  pointer-events: none;
}

.orbit-back,
.orbit-front {
  /* Leave room for the halo outside the SVG without changing the ellipse size. */
  margin: -28px;
  padding: 28px;
}

.orbit-back {
  z-index: -1;
  clip-path: inset(0 0 50%);
  mask-image: linear-gradient(#0006, #000 50%);
}

.orbit-front {
  z-index: 1;
  clip-path: inset(50% 0 0);
}

.orbit-logos { z-index: 2; }
.orbit-track { display: block; overflow: visible; }
.orbit-rail {
  stroke: #839fc9bb;
  stroke-width: 1.7;
  filter: drop-shadow(0 1px 1px #fffe) drop-shadow(0 2px 3px #366da467);
}

/* One lap spans eleven logo intervals so the glint stays in a gap on the near arc. */
.orbit-glint {
  animation: orbit-shimmer calc(11 * var(--interval)) linear infinite;
  animation-play-state: var(--orbit-play-state, running);
}

@keyframes orbit-shimmer {
  from { stroke-dashoffset: -320; }
  to { stroke-dashoffset: -1320; }
}

.glint-halo { stroke: #5695ff9c; stroke-width: 13; filter: blur(4px); }
.glint-tail { stroke: #5796ea5e; stroke-width: 3; }
.glint-beam { stroke: #4084e9ad; stroke-width: 2.5; }
.glint-core {
  stroke: white;
  stroke-width: 4;
  filter: drop-shadow(0 0 2px white) drop-shadow(0 0 3px #2182ff);
}

.dark .orbit-rail {
  stroke: #b4d1f7b3;
  filter: drop-shadow(0 0 1px #b0d6ffb8) drop-shadow(0 1px 4px #629ffcb3);
}
.dark .glint-halo { stroke: #539cffdc; stroke-width: 17; filter: blur(6px); }
.dark .glint-tail { stroke: #7bb9ff7d; }
.dark .glint-beam { stroke: #afdbff; }
.dark .glint-core {
  filter: drop-shadow(0 0 2px white) drop-shadow(0 0 4px #75bdff);
}

.orbit-position {
  position: absolute;
  width: clamp(30px, 9.6%, 64px);
  aspect-ratio: 1;
  offset-path: ellipse(50% 50% at 50% 50%);
  offset-rotate: calc(-1 * var(--tilt));
  /* Each logo crosses the visible arc in a quarter cycle. Start between
     the third and fourth logos, with a negative delay even for the last one. */
  animation: orbit-travel calc(var(--count) * var(--interval)) linear infinite;
  animation-play-state: var(--orbit-play-state, running);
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
  box-shadow: 0 0 0 1px #36436512, 0 2px 5px #182d5214, 0 9px 21px -5px #18376638, 0 0 14px #9cc3e937;
  pointer-events: auto;
  transition: transform .22s ease;
}

.orbit-logo img { width: 61%; height: 61%; object-fit: contain; }
.is-paused { --orbit-play-state: paused; }

.dark .earth-still { background: radial-gradient(circle at 31% 24%, #333741, #0a0d12 76%); }
.dark .earth-still canvas { filter: brightness(1.5); }
.dark .orbit-logo {
  background: linear-gradient(150deg, #333944, #171a20 75%);
  border-color: #eaf4ff83;
  box-shadow: inset 0 1px 2px #fff4, 0 3px 10px #0007, 0 0 16px #6baffb44;
}
.dark .orbit-logo img:not(.invert-ink) { filter: brightness(1.18); }
.invert-ink { filter: invert(1) hue-rotate(180deg); }

@media (max-width: 860px) {
  .orbit-rail { stroke-width: 1.1; }
  .glint-halo, .dark .glint-halo { stroke-width: 9; filter: blur(3px); }
  .glint-tail, .glint-beam { stroke-width: 2; }
  .glint-core, .dark .glint-core {
    stroke-width: 3;
    filter: drop-shadow(0 0 2px #fff) drop-shadow(0 0 4px #3991e8a0);
  }
}

@media (hover: hover) {
  .provider-globe:has(.orbit-logo:hover) { --orbit-play-state: paused; }
  .orbit-logo:hover { transform: scale(1.12); }
}

@media (prefers-reduced-motion: reduce) {
  .provider-globe { --orbit-play-state: paused; }
  .orbit-logo { transition: none; }
}

@supports not (offset-path: ellipse(50% 50% at 50% 50%)) {
  .orbit-logos { display: flex; justify-content: space-evenly; align-items: flex-end; }
  .orbit-position { position: relative; transform: translateY(30%) rotate(12deg); animation: none; }
  .orbit-position:nth-child(n + 7) { display: none; }
}
</style>
