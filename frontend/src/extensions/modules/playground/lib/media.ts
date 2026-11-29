// Moved verbatim from PlaygroundView.vue by the module split; keep it free of component state.
import { type PlaygroundImageInput, type PlaygroundVideoInput } from '@/api/playground'
import { gptImage2SizeFor, isGptImage2Model } from '@/utils/playgroundImageTools'
import { playgroundVideoModelKind } from '@/utils/playgroundVideoModelRules'
import { PLAYGROUND_CHAT_IMAGE_EDGE_STEPS, PLAYGROUND_CHAT_IMAGE_MAX_BYTES, PLAYGROUND_CHAT_IMAGE_QUALITY_STEPS, PLAYGROUND_PENDING_IMAGE_TTL_MS, PLAYGROUND_VIDEO_RESTORE_CONCURRENCY, imageResolutionEdges } from './constants'
import { uid } from './helpers'
import { storedImageIdFromURL } from './storage'
import type { ImagePromptStyle, ImageResolution, PlaygroundAttachment, PlaygroundMessage } from '../types'

export function dataURLToBlob(dataUrl: string): Blob | null {
  const match = dataUrl.match(/^data:([^;,]+)?(;base64)?,(.*)$/)
  if (!match) return null
  const mimeType = match[1] || 'application/octet-stream'
  const isBase64 = Boolean(match[2])
  const data = match[3] || ''
  try {
    const binary = isBase64 ? atob(data) : decodeURIComponent(data)
    const bytes = new Uint8Array(binary.length)
    for (let index = 0; index < binary.length; index += 1) {
      bytes[index] = binary.charCodeAt(index)
    }
    return new Blob([bytes], { type: mimeType })
  } catch {
    return null
  }
}

export function normalizeImageMimeType(mimeType: string): string {
  const normalized = mimeType.trim().toLowerCase()
  return normalized === 'image/jpg' ? 'image/jpeg' : normalized
}

export function detectImageMimeTypeFromBytes(bytes: Uint8Array): string {
  if (
    bytes.length >= 8 &&
    bytes[0] === 0x89 &&
    bytes[1] === 0x50 &&
    bytes[2] === 0x4e &&
    bytes[3] === 0x47 &&
    bytes[4] === 0x0d &&
    bytes[5] === 0x0a &&
    bytes[6] === 0x1a &&
    bytes[7] === 0x0a
  ) return 'image/png'
  if (bytes.length >= 3 && bytes[0] === 0xff && bytes[1] === 0xd8 && bytes[2] === 0xff) {
    return 'image/jpeg'
  }
  const ascii = String.fromCharCode(...bytes.slice(0, Math.min(bytes.length, 12)))
  if (ascii.startsWith('GIF87a') || ascii.startsWith('GIF89a')) return 'image/gif'
  if (bytes.length >= 12 && ascii.slice(0, 4) === 'RIFF' && ascii.slice(8, 12) === 'WEBP') {
    return 'image/webp'
  }
  return ''
}

export function detectBase64ImageMimeType(base64Data: string): string {
  const prefix = base64Data.replace(/\s/g, '').slice(0, 64)
  if (!prefix) return ''
  const padded = prefix.padEnd(Math.ceil(prefix.length / 4) * 4, '=')
  try {
    const binary = atob(padded)
    const bytes = new Uint8Array(binary.length)
    for (let index = 0; index < binary.length; index += 1) {
      bytes[index] = binary.charCodeAt(index)
    }
    return detectImageMimeTypeFromBytes(bytes)
  } catch {
    return ''
  }
}

export function normalizeImageDataURLHeader(dataUrl: string): string {
  const match = dataUrl.match(/^data:([^;,]+)?;base64,/i)
  if (!match) return dataUrl
  const declaredMimeType = normalizeImageMimeType(match[1] || '')
  if (!declaredMimeType.startsWith('image/')) return dataUrl
  const dataStart = match[0].length
  const actualMimeType = detectBase64ImageMimeType(dataUrl.slice(dataStart))
  if (!actualMimeType || actualMimeType === declaredMimeType) return dataUrl
  return `data:${actualMimeType};base64,${dataUrl.slice(dataStart)}`
}

export function isPreferredChatImageDataURL(dataUrl: string): boolean {
  return /^data:image\/(?:jpeg|png);base64,/i.test(dataUrl)
}

export function blobToDataURL(blob: Blob): Promise<string> {
  return new Promise((resolve, reject) => {
    const reader = new FileReader()
    reader.onload = () => resolve(normalizeImageDataURLHeader(String(reader.result || '')))
    reader.onerror = () => reject(reader.error || new Error('Failed to read image data'))
    reader.readAsDataURL(blob)
  })
}

export async function createImageThumbnailBlob(blob: Blob, maxEdge = 640): Promise<Blob> {
  const image = await loadImageElement(blob)
  return renderImageBlob(image, blob, {
    maxEdge,
    mimeType: 'image/webp',
    quality: 0.82
  })
}

export function loadImageElement(blob: Blob): Promise<HTMLImageElement> {
  return new Promise((resolve, reject) => {
    const objectUrl = URL.createObjectURL(blob)
    const element = new Image()
    element.onload = () => {
      URL.revokeObjectURL(objectUrl)
      resolve(element)
    }
    element.onerror = () => {
      URL.revokeObjectURL(objectUrl)
      reject(new Error('Failed to load image data'))
    }
    element.src = objectUrl
  })
}

export function renderImageBlob(
  image: HTMLImageElement,
  fallbackBlob: Blob,
  options: {
    maxEdge: number
    mimeType: string
    quality: number
    fillStyle?: string
  }
): Promise<Blob> {
  const ratio = image.naturalWidth > 0 && image.naturalHeight > 0
    ? Math.min(1, options.maxEdge / Math.max(image.naturalWidth, image.naturalHeight))
    : 1
  const width = Math.max(1, Math.round((image.naturalWidth || options.maxEdge) * ratio))
  const height = Math.max(1, Math.round((image.naturalHeight || options.maxEdge) * ratio))
  const canvas = document.createElement('canvas')
  canvas.width = width
  canvas.height = height
  const context = canvas.getContext('2d')
  if (!context) return Promise.resolve(fallbackBlob)
  if (options.fillStyle) {
    context.fillStyle = options.fillStyle
    context.fillRect(0, 0, width, height)
  }
  context.drawImage(image, 0, 0, width, height)
  return new Promise((resolve) => {
    canvas.toBlob((resized) => resolve(resized || fallbackBlob), options.mimeType, options.quality)
  })
}

export async function createChatImageBlob(blob: Blob): Promise<Blob> {
  const image = await loadImageElement(blob)
  let bestBlob: Blob | null = null
  for (const maxEdge of PLAYGROUND_CHAT_IMAGE_EDGE_STEPS) {
    for (const quality of PLAYGROUND_CHAT_IMAGE_QUALITY_STEPS) {
      const candidate = await renderImageBlob(image, blob, {
        maxEdge,
        mimeType: 'image/jpeg',
        quality,
        fillStyle: '#fff'
      })
      if (!bestBlob || candidate.size < bestBlob.size) {
        bestBlob = candidate
      }
      if (candidate.size <= PLAYGROUND_CHAT_IMAGE_MAX_BYTES) {
        return candidate
      }
    }
  }
  return bestBlob || blob
}

export async function createChatImageDataURL(blob: Blob, fallbackDataUrl = ''): Promise<string> {
  const chatBlob = await createChatImageBlob(blob)
  if (chatBlob === blob && fallbackDataUrl.startsWith('data:')) {
    return normalizeImageDataURLHeader(fallbackDataUrl)
  }
  return blobToDataURL(chatBlob)
}

export function clampImageDimension(value: number, maxDimension = 4096): number {
  const parsed = Number(value)
  if (!Number.isFinite(parsed)) return 1024
  return Math.min(Math.max(Math.round(parsed), 256), maxDimension)
}

export function calculateImageSize(resolution: ImageResolution, ratio: string, model: string): string {
  if (isGptImage2Model(model)) {
    return gptImage2SizeFor(resolution, ratio) || gptImage2SizeFor('2K', ratio) || '2048x2048'
  }
  const edge = imageResolutionEdges[resolution] || imageResolutionEdges['2K']
  const [rawW, rawH] = ratio.split(':').map((item) => Number(item))
  if (!rawW || !rawH || ratio === '1:1') {
    return `${edge}x${edge}`
  }
  if (rawW >= rawH) {
    const height = Math.max(256, Math.round(edge * rawH / rawW))
    return `${edge}x${height}`
  }
  const width = Math.max(256, Math.round(edge * rawW / rawH))
  return `${width}x${edge}`
}

export function isImagePromptStyle(value: unknown): value is ImagePromptStyle {
  return value === 'auto' ||
    value === 'photo' ||
    value === 'illustration' ||
    value === 'anime' ||
    value === 'cinematic' ||
    value === 'product' ||
    value === 'poster' ||
    value === 'watercolor' ||
    value === 'pixel'
}

export function isImageModel(model: string): boolean {
  return !isVideoModel(model) && (/(^|[-_])(image|dall-e|flux|sd|midjourney)(?:$|[-_])/i.test(model) || /^gpt-image-/i.test(model))
}

export function isVideoModel(model: string): boolean {
  return playgroundVideoModelKind(model) !== 'default'
    || /(^|[-_])(video|sora|gen-|veo-|seedance|doubao|kling|keling)/i.test(model)
    || /grok-imagine-video|gemini-omni-flash/i.test(model)
}

export function isRecoverablePendingImageMessage(message: Partial<PlaygroundMessage>): boolean {
  if (message.pending && message.runId) return true
  return Boolean(
    message.pending &&
    message.imageConfig &&
    typeof message.createdAt === 'number' &&
    Date.now() - message.createdAt < PLAYGROUND_PENDING_IMAGE_TTL_MS
  )
}

export async function runVideoRestoreTasks(tasks: Array<() => Promise<void>>) {
  let nextTask = 0
  const workerCount = Math.min(PLAYGROUND_VIDEO_RESTORE_CONCURRENCY, tasks.length)
  await Promise.all(Array.from({ length: workerCount }, async () => {
    while (nextTask < tasks.length) {
      const taskIndex = nextTask
      nextTask += 1
      await tasks[taskIndex]()
    }
  }))
}

export function formatImageGenerationDuration(durationMs?: number): string {
  if (typeof durationMs !== 'number' || !Number.isFinite(durationMs) || durationMs < 0) return '-'
  if (durationMs < 1000) return `${Math.max(1, Math.round(durationMs))}ms`
  const seconds = durationMs / 1000
  if (seconds < 10) return `${seconds.toFixed(1)}s`
  if (seconds < 60) return `${Math.round(seconds)}s`
  const minutes = Math.floor(seconds / 60)
  const restSeconds = Math.round(seconds % 60)
  return `${minutes}m ${restSeconds}s`
}

export function imageInputToReusableAttachment(image: PlaygroundImageInput, index: number): PlaygroundAttachment {
  const storageId = image.storageId || storedImageIdFromURL(image.dataUrl || '')
  return {
    id: uid('file'),
    name: image.name || `image-${index + 1}.png`,
    type: image.type || '',
    size: 0,
    kind: 'image',
    dataUrl: image.dataUrl,
    videoFrameRole: image.frame,
    storageId: storageId || undefined
  }
}

export function videoInputToReusableAttachment(video: PlaygroundVideoInput): PlaygroundAttachment {
  const storageId = video.storageId || storedImageIdFromURL(video.dataUrl || '')
  return {
    id: uid('file'),
    name: video.name || 'reference-video.mp4',
    type: video.type || '',
    size: 0,
    kind: 'video',
    dataUrl: video.dataUrl,
    durationSeconds: video.durationSeconds,
    storageId: storageId || undefined
  }
}

export function attachmentPreviewUrl(attachment: PlaygroundAttachment): string {
  return attachment.thumbnailUrl || (attachment.dataUrl?.startsWith('data:') ? attachment.dataUrl : '')
}

export function buildImageEditInputs(attachments: PlaygroundAttachment[]): PlaygroundImageInput[] {
  return attachments
    .filter((attachment) => attachment.kind === 'image' && typeof attachment.dataUrl === 'string' && attachment.dataUrl.startsWith('data:'))
    .map((attachment) => ({
      name: attachment.name || 'image.png',
      type: attachment.type,
      dataUrl: attachment.dataUrl || '',
      storageId: attachment.storageId
    }))
}

export function buildVideoReferenceInput(attachments: PlaygroundAttachment[]): PlaygroundVideoInput | undefined {
  const attachment = attachments.find((item) => item.kind === 'video' && item.dataUrl?.startsWith('data:video/'))
  if (!attachment?.dataUrl) return undefined
  return {
    name: attachment.name || 'reference-video.mp4',
    type: attachment.type,
    dataUrl: attachment.dataUrl,
    durationSeconds: attachment.durationSeconds,
    storageId: attachment.storageId
  }
}

export function attachmentChatImageUrl(attachment: PlaygroundAttachment): string {
  const chatDataUrl = attachment.chatDataUrl?.startsWith('data:')
    ? normalizeImageDataURLHeader(attachment.chatDataUrl)
    : ''
  const dataUrl = attachment.dataUrl?.startsWith('data:')
    ? normalizeImageDataURLHeader(attachment.dataUrl)
    : ''
  if (isPreferredChatImageDataURL(chatDataUrl)) return chatDataUrl
  if (isPreferredChatImageDataURL(dataUrl)) return dataUrl
  return chatDataUrl || dataUrl
}
