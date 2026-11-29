<template>
  <div v-if="doodleEditor" class="fixed inset-0 z-[80] flex items-center justify-center bg-black/60" :class="doodleEditorFullscreen ? 'p-0' : 'p-2 sm:p-4'" @click.self="closeDoodleEditor()">
    <section
      class="flex w-full flex-col overflow-hidden bg-white shadow-2xl dark:bg-dark-900"
      :class="doodleEditorFullscreen ? 'h-[100dvh] max-w-none rounded-none border-0' : 'h-[min(92vh,900px)] max-w-6xl rounded-lg border border-slate-200 dark:border-dark-700'"
      :aria-busy="doodleSaving"
    >
      <header class="flex items-center justify-between border-b border-slate-200 px-4 py-3 dark:border-dark-700">
        <div class="min-w-0">
          <h2 class="text-sm font-semibold text-slate-900 dark:text-white">{{ t('playground.doodleEditor') }}</h2>
          <p class="mt-0.5 truncate text-xs text-slate-500 dark:text-dark-400">{{ doodleEditor.name }}</p>
        </div>
        <div class="flex items-center gap-1">
          <button
            type="button"
            class="flex h-9 w-9 items-center justify-center rounded-lg text-slate-500 transition hover:bg-slate-100 hover:text-slate-900 disabled:cursor-wait disabled:opacity-50 dark:text-dark-300 dark:hover:bg-dark-800 dark:hover:text-white"
            :title="doodleEditorFullscreen ? t('playground.doodleExitFullscreen') : t('playground.doodleEnterFullscreen')"
            :aria-label="doodleEditorFullscreen ? t('playground.doodleExitFullscreen') : t('playground.doodleEnterFullscreen')"
            :aria-pressed="doodleEditorFullscreen"
            :disabled="doodleSaving"
            @click="toggleDoodleEditorFullscreen"
          >
            <Icon :name="doodleEditorFullscreen ? 'shrink' : 'expand'" size="md" />
          </button>
          <button type="button" class="flex h-9 w-9 items-center justify-center rounded-lg text-slate-500 transition hover:bg-slate-100 hover:text-slate-900 disabled:cursor-wait disabled:opacity-50 dark:text-dark-300 dark:hover:bg-dark-800 dark:hover:text-white" :title="t('common.close')" :disabled="doodleSaving" @click="closeDoodleEditor()">
            <Icon name="x" size="md" />
          </button>
        </div>
      </header>

      <div class="flex flex-wrap items-center gap-2 border-b border-slate-200 px-3 py-2 dark:border-dark-700">
        <div class="inline-flex overflow-hidden rounded-lg border border-slate-200 dark:border-dark-700">
          <button type="button" class="doodle-tool-button" :class="doodleTool === 'brush' ? 'is-active' : ''" :title="t('playground.doodleBrush')" :disabled="doodleSaving" @click="doodleTool = 'brush'">
            <Icon name="edit" size="sm" />
          </button>
          <button type="button" class="doodle-tool-button" :class="doodleTool === 'eraser' ? 'is-active' : ''" :title="t('playground.doodleEraser')" :disabled="doodleSaving" @click="doodleTool = 'eraser'">
            <Icon name="eraser" size="sm" />
          </button>
          <button type="button" class="doodle-tool-button" :class="doodleTool === 'sticker' ? 'is-active' : ''" :title="t('playground.doodleStickers')" :disabled="doodleSaving" @click="toggleDoodleStickerPanel">
            <Icon name="sparkles" size="sm" />
          </button>
          <button type="button" class="doodle-tool-button" :class="doodleTool === 'pan' ? 'is-active' : ''" :title="t('playground.doodlePan')" :disabled="doodleSaving" @click="doodleTool = 'pan'">
            <Icon name="move" size="sm" />
          </button>
        </div>

        <div class="flex items-center gap-1.5" :aria-label="t('playground.doodleColor')">
          <button
            v-for="color in doodleColors"
            :key="color"
            type="button"
            class="h-6 w-6 rounded-full border-2 shadow-sm transition hover:scale-110 disabled:cursor-wait disabled:opacity-50"
            :class="doodleColor === color ? 'border-sky-500 ring-2 ring-sky-200 dark:ring-sky-900' : 'border-white dark:border-dark-600'"
            :style="{ backgroundColor: color }"
            :title="color"
            :aria-label="color"
            :aria-pressed="doodleColor === color"
            :disabled="doodleSaving"
            @click="selectDoodleColor(color)"
          ></button>
        </div>

        <label class="flex min-w-[150px] flex-1 items-center gap-2 text-xs font-medium text-slate-500 dark:text-dark-300">
          <span class="shrink-0">{{ t('playground.doodleSize') }}</span>
          <input v-model.number="doodleBrushSize" type="range" min="2" max="48" step="1" class="min-w-[80px] flex-1 accent-sky-500 disabled:cursor-wait disabled:opacity-50" :disabled="doodleSaving">
          <span class="w-7 text-right tabular-nums">{{ doodleBrushSize }}</span>
        </label>

        <label class="flex min-w-[160px] flex-1 items-center gap-2 text-xs font-medium text-slate-500 dark:text-dark-300">
          <span class="shrink-0">{{ t('playground.doodleOpacity') }}</span>
          <input v-model.number="doodleBrushOpacity" type="range" min="0.1" max="1" step="0.05" class="min-w-[80px] flex-1 accent-sky-500 disabled:cursor-wait disabled:opacity-50" :disabled="doodleSaving || doodleTool === 'eraser' || doodleTool === 'sticker'">
          <span class="w-9 text-right tabular-nums">{{ Math.round(doodleBrushOpacity * 100) }}%</span>
        </label>

        <div class="inline-flex items-center overflow-hidden rounded-lg border border-slate-200 dark:border-dark-700" :aria-label="t('playground.doodleZoom')">
          <button type="button" class="doodle-tool-button" :title="t('playground.doodleZoomOut')" :disabled="doodleSaving || doodleZoom <= 0.02" @click="adjustDoodleZoom(-0.25)">
            <Icon name="minus" size="sm" />
          </button>
          <span class="min-w-12 px-1 text-center text-xs font-medium tabular-nums text-slate-500 dark:text-dark-300">{{ Math.round(doodleZoom * 100) }}%</span>
          <button type="button" class="doodle-tool-button" :title="t('playground.doodleZoomIn')" :disabled="doodleSaving" @click="adjustDoodleZoom(0.25)">
            <Icon name="plus" size="sm" />
          </button>
        </div>

        <div class="ml-auto flex items-center gap-1">
          <button type="button" class="doodle-action-button" :disabled="doodleSaving || doodleStrokes.length === 0" :title="t('playground.doodleUndo')" @click="undoDoodleStroke">
            <Icon name="undo" size="sm" />
          </button>
          <button type="button" class="doodle-action-button" :disabled="doodleSaving || doodleRedoStrokes.length === 0" :title="t('playground.doodleRedo')" @click="redoDoodleStroke">
            <Icon name="redo" size="sm" />
          </button>
          <button type="button" class="doodle-action-button hover:!text-red-500" :disabled="doodleSaving || doodleStrokes.length === 0" :title="t('playground.doodleClear')" @click="clearDoodleStrokes">
            <Icon name="trash" size="sm" />
          </button>
          <button type="button" class="doodle-action-button hover:!text-red-500" :disabled="doodleSaving || !selectedDoodleStickerId" :title="t('playground.doodleDeleteSticker')" @click="deleteSelectedDoodleSticker">
            <Icon name="x" size="sm" />
          </button>
        </div>
      </div>

      <div v-if="doodleStickerPanelOpen" class="doodle-sticker-panel border-b border-slate-200 px-3 py-2 dark:border-dark-700">
        <p class="mb-1.5 text-xs font-medium text-slate-500 dark:text-dark-300">{{ t('playground.doodleStickers') }}</p>
        <div class="flex flex-wrap gap-1">
          <button
            v-for="sticker in doodleStickers"
            :key="sticker"
            type="button"
            class="doodle-sticker-button"
            :class="doodleSelectedSticker === sticker ? 'is-active' : ''"
            :title="sticker"
            :aria-label="sticker"
            :aria-pressed="doodleSelectedSticker === sticker"
            :disabled="doodleSaving"
            @click="selectDoodleSticker(sticker)"
          >
            {{ sticker }}
          </button>
        </div>
      </div>

      <div ref="doodleCanvasViewport" class="doodle-canvas-stage relative min-h-0 flex-1 touch-none overflow-hidden p-3 sm:p-5">
        <canvas
          ref="doodleCanvas"
          class="pointer-events-auto absolute left-1/2 top-1/2 block max-w-none touch-none rounded border border-slate-300 bg-white shadow-sm will-change-transform dark:border-dark-600"
          :class="[doodleCanvasPanning ? 'transition-none' : 'transition-transform duration-100', doodleSaving ? 'pointer-events-none cursor-wait' : doodleCanvasCursorClass]"
          :style="{ width: `${doodleCanvasBaseSize.width}px`, height: `${doodleCanvasBaseSize.height}px`, transform: `translate(calc(-50% + ${doodlePanX}px), calc(-50% + ${doodlePanY}px)) scale(${doodleZoom})` }"
          :aria-label="t('playground.doodleCanvas')"
          @pointerdown="handleDoodlePointerDown"
          @pointermove="handleDoodlePointerMove"
          @pointerup="handleDoodlePointerUp"
          @pointercancel="handleDoodlePointerUp"
          @wheel.prevent="handleDoodleCanvasWheel"
          @dblclick="fitDoodleCanvas"
        ></canvas>
      </div>

      <footer class="flex justify-end gap-2 border-t border-slate-200 px-4 py-3 dark:border-dark-700">
        <button type="button" class="h-10 rounded-lg border border-slate-200 px-4 text-sm font-semibold text-slate-600 transition hover:bg-slate-50 disabled:cursor-wait disabled:opacity-50 dark:border-dark-700 dark:text-dark-200 dark:hover:bg-dark-800" :disabled="doodleSaving" @click="closeDoodleEditor()">
          {{ t('common.cancel') }}
        </button>
        <button type="button" class="inline-flex h-10 items-center gap-2 rounded-lg bg-sky-500 px-4 text-sm font-semibold text-white transition hover:bg-sky-600 disabled:cursor-not-allowed disabled:opacity-60" :disabled="doodleSaving" @click="saveDoodleAttachment">
          <Icon :name="doodleSaving ? 'refresh' : 'check'" size="sm" :class="doodleSaving ? 'animate-spin' : ''" />
          {{ t('playground.doodleApply') }}
        </button>
      </footer>
    </section>
  </div>
</template>

<script setup lang="ts">
// Image doodle editor of the playground: brush, eraser, stickers, zoom and
// pan on a working copy of an attachment. The parent opens it with the image
// blob and commits the result back to its pending attachments.
import { computed, nextTick, onBeforeUnmount, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import { useAppStore } from '@/stores'
import { mapClientPointToCanvas } from '@/utils/playgroundImageTools'
import {
  PLAYGROUND_DOODLE_MAX_DISPLAY_EDGE,
  PLAYGROUND_DOODLE_STICKER_MAX_SIZE,
  PLAYGROUND_DOODLE_STICKER_MIN_SIZE,
  doodleColors,
  doodleStickers
} from '../lib/constants'
import { doodleStickerResizeHandlePoint, drawDoodleOperation } from '../lib/doodle'
import { uid } from '../lib/helpers'
import { loadImageElement } from '../lib/media'
import type {
  DoodleDrawingTool,
  DoodleEditorState,
  DoodleOperation,
  DoodlePoint,
  DoodleSticker,
  DoodleTool,
  PlaygroundAttachment
} from '../types'

export interface DoodleSaveResult {
  attachmentId: string
  name: string
  blob: Blob
}

const props = defineProps<{
  /** Replaces the attachment with the rendered doodle; throws to keep the editor open. */
  commit: (result: DoodleSaveResult) => Promise<void>
}>()

const { t } = useI18n()
const appStore = useAppStore()

const doodleEditor = ref<DoodleEditorState | null>(null)
const doodleEditorFullscreen = ref(false)
const doodleCanvas = ref<HTMLCanvasElement | null>(null)
const doodleCanvasViewport = ref<HTMLElement | null>(null)
const doodleTool = ref<DoodleTool>('brush')
const doodleCanvasPanning = ref(false)
const doodleCtrlPanning = ref(false)
const doodleStickerResizing = ref(false)
const doodleColor = ref('#ef4444')
const doodleBrushSize = ref(12)
const doodleBrushOpacity = ref(0.5)
const doodleZoom = ref(1)
const doodlePanX = ref(0)
const doodlePanY = ref(0)
const doodleCanvasWidth = ref(0)
const doodleCanvasHeight = ref(0)
const doodleCanvasViewportWidth = ref(0)
const doodleCanvasViewportHeight = ref(0)
const doodleStickerPanelOpen = ref(false)
const doodleSelectedSticker = ref('😀')
const selectedDoodleStickerId = ref<string | null>(null)
const doodleStrokes = ref<DoodleOperation[]>([])
const doodleRedoStrokes = ref<DoodleOperation[]>([])
const doodleSaving = ref(false)
let doodleResizeObserver: ResizeObserver | null = null
let doodleSourceImage: HTMLImageElement | null = null
let doodleOverlayCanvas: HTMLCanvasElement | null = null
let doodlePointerId: number | null = null
let doodleStickerDragState: { pointerId: number; stickerId: string; offsetX: number; offsetY: number } | null = null
let doodleStickerResizeState: { pointerId: number; stickerId: string; startSize: number; startDistance: number } | null = null
let doodleCanvasPanState: { pointerId: number; startX: number; startY: number; panX: number; panY: number } | null = null
let doodleRenderFrame: number | null = null
const doodleCanvasBaseSize = computed(() => {
  const canvasWidth = doodleCanvasWidth.value || 1
  const canvasHeight = doodleCanvasHeight.value || 1
  const viewportWidth = Math.max(doodleCanvasViewportWidth.value, 1)
  const viewportHeight = Math.max(doodleCanvasViewportHeight.value, 1)
  const fitScale = Math.min(viewportWidth / canvasWidth, viewportHeight / canvasHeight, 1)
  return {
    width: Math.max(1, Math.round(canvasWidth * fitScale)),
    height: Math.max(1, Math.round(canvasHeight * fitScale))
  }
})
const doodleCanvasDisplaySize = computed(() => ({
  width: Math.max(1, Math.round(doodleCanvasBaseSize.value.width * doodleZoom.value)),
  height: Math.max(1, Math.round(doodleCanvasBaseSize.value.height * doodleZoom.value))
}))
const doodleCanvasCanPan = computed(() => {
  return doodleCanvasDisplaySize.value.width > doodleCanvasViewportWidth.value ||
    doodleCanvasDisplaySize.value.height > doodleCanvasViewportHeight.value
})
const doodleCanvasCursorClass = computed(() => {
  if (doodleStickerResizing.value) return 'cursor-se-resize'
  if (doodleCanvasPanning.value) return 'cursor-grabbing'
  return doodleCtrlPanning.value || doodleTool.value === 'pan' || doodleCanvasCanPan.value
    ? 'cursor-grab'
    : 'cursor-crosshair'
})
function closeDoodleEditor(force = false) {
  if (doodleSaving.value && !force) return
  if (doodleRenderFrame !== null) {
    cancelAnimationFrame(doodleRenderFrame)
    doodleRenderFrame = null
  }
  doodlePointerId = null
  doodleStickerDragState = null
  doodleStickerResizeState = null
  doodleCanvasPanState = null
  doodleCanvasPanning.value = false
  doodleCtrlPanning.value = false
  doodleStickerResizing.value = false
  doodleResizeObserver?.disconnect()
  doodleResizeObserver = null
  doodleSourceImage = null
  doodleOverlayCanvas = null
  doodleEditorFullscreen.value = false
  doodleEditor.value = null
  doodleStrokes.value = []
  doodleRedoStrokes.value = []
  doodleCanvasWidth.value = 0
  doodleCanvasHeight.value = 0
  doodleCanvasViewportWidth.value = 0
  doodleCanvasViewportHeight.value = 0
  doodleZoom.value = 1
  doodlePanX.value = 0
  doodlePanY.value = 0
  doodleStickerPanelOpen.value = false
  selectedDoodleStickerId.value = null
  doodleSaving.value = false
}

async function toggleDoodleEditorFullscreen() {
  if (doodleSaving.value) return
  doodleEditorFullscreen.value = !doodleEditorFullscreen.value
  await nextTick()
  updateDoodleCanvasViewportSize()
  clampDoodleCanvasPan()
}

function selectDoodleColor(color: string) {
  doodleColor.value = color
  doodleTool.value = 'brush'
}

function clampDoodleZoom(value: number): number {
  if (!Number.isFinite(value)) return doodleZoom.value || 1
  return Math.max(value, 0.02)
}

function adjustDoodleZoom(delta: number) {
  doodleZoom.value = clampDoodleZoom(doodleZoom.value + delta)
  clampDoodleCanvasPan()
}

function doodleCanvasPanLimit() {
  const overflowX = Math.max(0, (doodleCanvasDisplaySize.value.width - doodleCanvasViewportWidth.value) / 2)
  const overflowY = Math.max(0, (doodleCanvasDisplaySize.value.height - doodleCanvasViewportHeight.value) / 2)
  return {
    x: overflowX,
    y: overflowY
  }
}

function clampDoodleCanvasPan() {
  const limit = doodleCanvasPanLimit()
  doodlePanX.value = Math.min(Math.max(doodlePanX.value, -limit.x), limit.x)
  doodlePanY.value = Math.min(Math.max(doodlePanY.value, -limit.y), limit.y)
}

function updateDoodleCanvasViewportSize() {
  const viewport = doodleCanvasViewport.value
  if (!viewport) return
  doodleCanvasViewportWidth.value = viewport.clientWidth
  doodleCanvasViewportHeight.value = viewport.clientHeight
  clampDoodleCanvasPan()
}

function fitDoodleCanvas() {
  doodleZoom.value = 1
  doodlePanX.value = 0
  doodlePanY.value = 0
  doodleCanvasPanning.value = false
}

function toggleDoodleStickerPanel() {
  doodleTool.value = 'sticker'
  doodleStickerPanelOpen.value = !doodleStickerPanelOpen.value
}

function selectDoodleSticker(sticker: string) {
  doodleSelectedSticker.value = sticker
  doodleTool.value = 'sticker'
  doodleStickerPanelOpen.value = true
}

function selectedDoodleSticker(): DoodleSticker | null {
  const selectedId = selectedDoodleStickerId.value
  if (!selectedId) return null
  const operation = doodleStrokes.value.find((item) => item.kind === 'sticker' && item.id === selectedId)
  return operation?.kind === 'sticker' ? operation : null
}

function findDoodleStickerAtPoint(point: DoodlePoint): DoodleSticker | null {
  for (let index = doodleStrokes.value.length - 1; index >= 0; index -= 1) {
    const operation = doodleStrokes.value[index]
    if (operation.kind !== 'sticker') continue
    const halfSize = operation.size / 2
    if (Math.abs(point.x - operation.point.x) <= halfSize && Math.abs(point.y - operation.point.y) <= halfSize) {
      return operation
    }
  }
  return null
}

function doodleStickerResizeHandleRadius(): number {
  const canvas = doodleCanvas.value
  if (!canvas) return 12
  const rect = canvas.getBoundingClientRect()
  if (!rect.width) return 12
  return Math.max(8, 8 * canvas.width / rect.width)
}

function isDoodleStickerResizeHandle(point: DoodlePoint, sticker: DoodleSticker): boolean {
  const handle = doodleStickerResizeHandlePoint(sticker)
  return Math.hypot(point.x - handle.x, point.y - handle.y) <= doodleStickerResizeHandleRadius() * 1.8
}

function drawDoodleStickerSelection(context: CanvasRenderingContext2D) {
  const sticker = selectedDoodleSticker()
  if (!sticker) return
  const halfSize = sticker.size / 2
  const handle = doodleStickerResizeHandlePoint(sticker)
  const handleRadius = doodleStickerResizeHandleRadius()
  context.save()
  context.strokeStyle = '#0ea5e9'
  context.lineWidth = Math.max(1, sticker.size / 32)
  context.setLineDash([context.lineWidth * 3, context.lineWidth * 2])
  context.strokeRect(sticker.point.x - halfSize, sticker.point.y - halfSize, sticker.size, sticker.size)
  context.setLineDash([])
  context.beginPath()
  context.arc(handle.x, handle.y, handleRadius, 0, Math.PI * 2)
  context.fillStyle = '#0ea5e9'
  context.fill()
  context.strokeStyle = '#ffffff'
  context.lineWidth = Math.max(1.5, handleRadius / 4)
  context.stroke()
  context.restore()
}

function renderDoodleCanvas() {
  const canvas = doodleCanvas.value
  const overlay = doodleOverlayCanvas
  const image = doodleSourceImage
  if (!canvas || !overlay || !image) return
  const overlayContext = overlay.getContext('2d')
  const context = canvas.getContext('2d')
  if (!overlayContext || !context) return
  overlayContext.clearRect(0, 0, overlay.width, overlay.height)
  for (const operation of doodleStrokes.value) drawDoodleOperation(overlayContext, operation)
  context.clearRect(0, 0, canvas.width, canvas.height)
  context.drawImage(image, 0, 0, canvas.width, canvas.height)
  context.drawImage(overlay, 0, 0)
  drawDoodleStickerSelection(context)
}

function scheduleDoodleRender() {
  if (doodleRenderFrame !== null) return
  doodleRenderFrame = requestAnimationFrame(() => {
    doodleRenderFrame = null
    renderDoodleCanvas()
  })
}

function doodlePointFromEvent(event: PointerEvent): DoodlePoint | null {
  const canvas = doodleCanvas.value
  if (!canvas) return null
  const rect = canvas.getBoundingClientRect()
  return mapClientPointToCanvas(event.clientX, event.clientY, rect, canvas.width, canvas.height)
}

function handleDoodleCanvasWheel(event: WheelEvent) {
  if (doodleSaving.value) return
  const viewport = doodleCanvasViewport.value
  if (!viewport) return
  const previousZoom = doodleZoom.value
  const zoomFactor = event.deltaY < 0 ? 1.12 : 1 / 1.12
  const nextZoom = clampDoodleZoom(Number((previousZoom * zoomFactor).toFixed(3)))
  if (nextZoom === previousZoom) return

  const rect = viewport.getBoundingClientRect()
  const pointerX = event.clientX - rect.left - rect.width / 2
  const pointerY = event.clientY - rect.top - rect.height / 2
  const scaleRatio = nextZoom / previousZoom
  doodlePanX.value = pointerX - (pointerX - doodlePanX.value) * scaleRatio
  doodlePanY.value = pointerY - (pointerY - doodlePanY.value) * scaleRatio
  doodleZoom.value = nextZoom
  clampDoodleCanvasPan()
}

function startDoodleCanvasPan(event: PointerEvent) {
  const canvas = doodleCanvas.value
  const viewport = doodleCanvasViewport.value
  if (!canvas || !viewport) return
  event.preventDefault()
  canvas.setPointerCapture(event.pointerId)
  doodleCanvasPanState = {
    pointerId: event.pointerId,
    startX: event.clientX,
    startY: event.clientY,
    panX: doodlePanX.value,
    panY: doodlePanY.value
  }
  doodleCanvasPanning.value = true
}

function handleDoodlePointerDown(event: PointerEvent) {
  if (doodleSaving.value || (event.button !== 0 && event.button !== 1) || doodlePointerId !== null || doodleStickerDragState || doodleStickerResizeState || doodleCanvasPanState) return
  if (event.button === 1 || doodleTool.value === 'pan' || doodleCtrlPanning.value || event.ctrlKey) {
    startDoodleCanvasPan(event)
    return
  }
  const canvas = doodleCanvas.value
  const point = doodlePointFromEvent(event)
  if (!canvas || !point) return
  event.preventDefault()
  if (doodleTool.value === 'sticker') {
    const selectedSticker = selectedDoodleSticker()
    if (selectedSticker && isDoodleStickerResizeHandle(point, selectedSticker)) {
      canvas.setPointerCapture(event.pointerId)
      doodleStickerResizeState = {
        pointerId: event.pointerId,
        stickerId: selectedSticker.id,
        startSize: selectedSticker.size,
        startDistance: Math.max(1, Math.hypot(point.x - selectedSticker.point.x, point.y - selectedSticker.point.y))
      }
      doodleStickerResizing.value = true
      return
    }
    const existingSticker = findDoodleStickerAtPoint(point)
    if (existingSticker) {
      selectedDoodleStickerId.value = existingSticker.id
      canvas.setPointerCapture(event.pointerId)
      doodleStickerDragState = {
        pointerId: event.pointerId,
        stickerId: existingSticker.id,
        offsetX: point.x - existingSticker.point.x,
        offsetY: point.y - existingSticker.point.y
      }
      scheduleDoodleRender()
      return
    }
    doodleRedoStrokes.value = []
    const sticker: DoodleSticker = {
      kind: 'sticker',
      id: uid('doodle-sticker'),
      emoji: doodleSelectedSticker.value,
      size: Math.min(160, Math.max(40, doodleBrushSize.value * 5)),
      point
    }
    doodleStrokes.value = [...doodleStrokes.value, {
      ...sticker
    }]
    selectedDoodleStickerId.value = sticker.id
    scheduleDoodleRender()
    return
  }
  selectedDoodleStickerId.value = null
  doodleRedoStrokes.value = []
  canvas.setPointerCapture(event.pointerId)
  doodlePointerId = event.pointerId
  const tool: DoodleDrawingTool = doodleTool.value === 'eraser' ? 'eraser' : 'brush'
  doodleStrokes.value = [...doodleStrokes.value, {
    kind: 'stroke',
    tool,
    color: doodleColor.value,
    size: doodleBrushSize.value,
    opacity: doodleBrushOpacity.value,
    points: [point]
  }]
  scheduleDoodleRender()
}

function handleDoodlePointerMove(event: PointerEvent) {
  const canvasPan = doodleCanvasPanState
  if (canvasPan?.pointerId === event.pointerId) {
    doodlePanX.value = canvasPan.panX + event.clientX - canvasPan.startX
    doodlePanY.value = canvasPan.panY + event.clientY - canvasPan.startY
    clampDoodleCanvasPan()
    return
  }
  const stickerResize = doodleStickerResizeState
  if (stickerResize?.pointerId === event.pointerId) {
    const point = doodlePointFromEvent(event)
    const sticker = doodleStrokes.value.find((item) => item.kind === 'sticker' && item.id === stickerResize.stickerId)
    if (!point || !sticker || sticker.kind !== 'sticker') return
    const distance = Math.hypot(point.x - sticker.point.x, point.y - sticker.point.y)
    sticker.size = Math.min(
      PLAYGROUND_DOODLE_STICKER_MAX_SIZE,
      Math.max(PLAYGROUND_DOODLE_STICKER_MIN_SIZE, stickerResize.startSize * distance / stickerResize.startDistance)
    )
    scheduleDoodleRender()
    return
  }
  const stickerDrag = doodleStickerDragState
  if (stickerDrag?.pointerId === event.pointerId) {
    const point = doodlePointFromEvent(event)
    const sticker = doodleStrokes.value.find((item) => item.kind === 'sticker' && item.id === stickerDrag.stickerId)
    if (!point || !sticker || sticker.kind !== 'sticker') return
    sticker.point = {
      x: point.x - stickerDrag.offsetX,
      y: point.y - stickerDrag.offsetY
    }
    scheduleDoodleRender()
    return
  }
  if (doodlePointerId !== event.pointerId) return
  const point = doodlePointFromEvent(event)
  const operation = doodleStrokes.value[doodleStrokes.value.length - 1]
  if (!point || !operation || operation.kind !== 'stroke') return
  operation.points.push(point)
  scheduleDoodleRender()
}

function handleDoodlePointerUp(event: PointerEvent) {
  const canvasPan = doodleCanvasPanState
  if (canvasPan?.pointerId === event.pointerId) {
    const canvas = doodleCanvas.value
    if (canvas?.hasPointerCapture(event.pointerId)) canvas.releasePointerCapture(event.pointerId)
    doodleCanvasPanState = null
    doodleCanvasPanning.value = false
    return
  }
  const stickerResize = doodleStickerResizeState
  if (stickerResize?.pointerId === event.pointerId) {
    const canvas = doodleCanvas.value
    if (canvas?.hasPointerCapture(event.pointerId)) canvas.releasePointerCapture(event.pointerId)
    doodleStickerResizeState = null
    doodleStickerResizing.value = false
    scheduleDoodleRender()
    return
  }
  const stickerDrag = doodleStickerDragState
  if (stickerDrag?.pointerId === event.pointerId) {
    const canvas = doodleCanvas.value
    if (canvas?.hasPointerCapture(event.pointerId)) canvas.releasePointerCapture(event.pointerId)
    doodleStickerDragState = null
    scheduleDoodleRender()
    return
  }
  if (doodlePointerId !== event.pointerId) return
  const canvas = doodleCanvas.value
  if (canvas?.hasPointerCapture(event.pointerId)) canvas.releasePointerCapture(event.pointerId)
  doodlePointerId = null
  scheduleDoodleRender()
}

function undoDoodleStroke() {
  const stroke = doodleStrokes.value[doodleStrokes.value.length - 1]
  if (!stroke) return
  doodleStrokes.value = doodleStrokes.value.slice(0, -1)
  doodleRedoStrokes.value = [...doodleRedoStrokes.value, stroke]
  if (stroke.kind === 'sticker' && stroke.id === selectedDoodleStickerId.value) selectedDoodleStickerId.value = null
  scheduleDoodleRender()
}

function redoDoodleStroke() {
  const stroke = doodleRedoStrokes.value[doodleRedoStrokes.value.length - 1]
  if (!stroke) return
  doodleRedoStrokes.value = doodleRedoStrokes.value.slice(0, -1)
  doodleStrokes.value = [...doodleStrokes.value, stroke]
  if (stroke.kind === 'sticker') selectedDoodleStickerId.value = stroke.id
  scheduleDoodleRender()
}

function clearDoodleStrokes() {
  doodleStrokes.value = []
  doodleRedoStrokes.value = []
  selectedDoodleStickerId.value = null
  scheduleDoodleRender()
}

function deleteSelectedDoodleSticker() {
  const selectedId = selectedDoodleStickerId.value
  if (!selectedId) return
  doodleStrokes.value = doodleStrokes.value.filter((operation) => operation.kind !== 'sticker' || operation.id !== selectedId)
  doodleRedoStrokes.value = []
  selectedDoodleStickerId.value = null
  scheduleDoodleRender()
}

function canvasToPNGBlob(canvas: HTMLCanvasElement): Promise<Blob> {
  return new Promise((resolve, reject) => {
    canvas.toBlob((blob) => blob ? resolve(blob) : reject(new Error(t('playground.doodleSaveFailed'))), 'image/png')
  })
}


async function open(attachment: PlaygroundAttachment, blob: Blob) {
  try {
    const image = await loadImageElement(blob)
    doodleSourceImage = image
    doodleStrokes.value = []
    doodleRedoStrokes.value = []
    doodleTool.value = 'brush'
    doodleBrushOpacity.value = 0.5
    doodleEditorFullscreen.value = false
    doodleStickerResizing.value = false
    doodleStickerPanelOpen.value = false
    doodleEditor.value = {
      attachmentId: attachment.id,
      name: attachment.name,
      naturalWidth: image.naturalWidth,
      naturalHeight: image.naturalHeight
    }
    await nextTick()
    const canvas = doodleCanvas.value
    if (!canvas) throw new Error(t('playground.doodleLoadFailed'))
    const ratio = Math.min(1, PLAYGROUND_DOODLE_MAX_DISPLAY_EDGE / Math.max(image.naturalWidth, image.naturalHeight))
    canvas.width = Math.max(1, Math.round(image.naturalWidth * ratio))
    canvas.height = Math.max(1, Math.round(image.naturalHeight * ratio))
    doodleCanvasWidth.value = canvas.width
    doodleCanvasHeight.value = canvas.height
    doodleOverlayCanvas = document.createElement('canvas')
    doodleOverlayCanvas.width = canvas.width
    doodleOverlayCanvas.height = canvas.height
    renderDoodleCanvas()
    await nextTick()
    updateDoodleCanvasViewportSize()
    doodleResizeObserver?.disconnect()
    if (doodleCanvasViewport.value) {
      doodleResizeObserver = new ResizeObserver(updateDoodleCanvasViewportSize)
      doodleResizeObserver.observe(doodleCanvasViewport.value)
    }
    fitDoodleCanvas()
  } catch (error) {
    closeDoodleEditor()
    appStore.showError((error as Error)?.message || t('playground.doodleLoadFailed'))
  }
}


async function saveDoodleAttachment() {
  const editor = doodleEditor.value
  const sourceImage = doodleSourceImage
  const overlay = doodleOverlayCanvas
  if (!editor || !sourceImage || !overlay || doodleSaving.value) return
  doodleSaving.value = true
  try {
    renderDoodleCanvas()
    const output = document.createElement('canvas')
    output.width = editor.naturalWidth
    output.height = editor.naturalHeight
    const context = output.getContext('2d')
    if (!context) throw new Error(t('playground.doodleSaveFailed'))
    context.drawImage(sourceImage, 0, 0, output.width, output.height)
    context.drawImage(overlay, 0, 0, output.width, output.height)
    const blob = await canvasToPNGBlob(output)
    await props.commit({ attachmentId: editor.attachmentId, name: editor.name, blob })
    closeDoodleEditor(true)
    appStore.showSuccess(t('playground.doodleSaved'))
  } catch (error) {
    doodleSaving.value = false
    appStore.showError((error as Error)?.message || t('playground.doodleSaveFailed'))
  }
}

/** Keyboard shortcuts while the editor is open; returns true when handled. */
function handleKeydown(event: KeyboardEvent): boolean {
  if (!doodleEditor.value) return false
  if (event.key === 'Control') {
    doodleCtrlPanning.value = true
    return true
  }
  if (event.key === 'Escape') {
    event.preventDefault()
    if (doodleEditorFullscreen.value) {
      void toggleDoodleEditorFullscreen()
    } else {
      closeDoodleEditor()
    }
    return true
  }
  if (selectedDoodleStickerId.value && (event.key === 'Delete' || event.key === 'Backspace')) {
    event.preventDefault()
    deleteSelectedDoodleSticker()
    return true
  }
  if ((event.ctrlKey || event.metaKey) && event.key.toLowerCase() === 'z') {
    event.preventDefault()
    if (doodleSaving.value) return true
    if (event.shiftKey) redoDoodleStroke()
    else undoDoodleStroke()
  }
  return true
}

function handleKeyup(event: KeyboardEvent) {
  if (event.key === 'Control') {
    doodleCtrlPanning.value = false
  }
}

onBeforeUnmount(() => closeDoodleEditor(true))

defineExpose({
  open,
  close: closeDoodleEditor,
  handleKeydown,
  handleKeyup,
  isOpen: () => Boolean(doodleEditor.value)
})
</script>
