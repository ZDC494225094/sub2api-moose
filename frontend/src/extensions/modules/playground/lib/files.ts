// Moved verbatim from PlaygroundView.vue by the module split; keep it free of component state.
import { normalizeImageMimeType } from './media'
import type { PlaygroundImageBoardTask, PlaygroundMessage } from '../types'

export function localAssetBaseName(kind: 'image' | 'video', id: string, assetIndex: number): string {
  const fallback = kind === 'image' ? 'image' : 'video'
  const safeID = id.replace(/[^a-zA-Z0-9_-]+/g, '-').replace(/^-+|-+$/g, '').slice(0, 80) || fallback
  return `mooseApi-${kind}-${safeID}-${assetIndex + 1}`
}

export function imageLocalFileName(message: PlaygroundMessage, assetIndex: number, mimeType: string): string {
  return `${localAssetBaseName('image', message.runId || message.id, assetIndex)}.${imageFileExtension(normalizeImageMimeType(mimeType))}`
}

export function videoFileExtension(mimeType: string): string {
  const normalized = mimeType.toLowerCase()
  if (normalized.includes('webm')) return 'webm'
  if (normalized.includes('quicktime')) return 'mov'
  return 'mp4'
}

export function videoLocalFileName(runId: string, assetIndex: number, mimeType: string): string {
  return `${localAssetBaseName('video', runId, assetIndex)}.${videoFileExtension(mimeType)}`
}

export function triggerPlaygroundBlobDownload(blob: Blob, fileName: string) {
  const url = URL.createObjectURL(blob)
  const link = document.createElement('a')
  link.href = url
  link.download = fileName
  document.body.appendChild(link)
  link.click()
  link.remove()
  window.setTimeout(() => URL.revokeObjectURL(url), 1000)
}

export function imageBoardBatchFileName(
  task: PlaygroundImageBoardTask,
  imageIndex: number,
  mimeType: string,
  sequence: number
): string {
  const date = new Date(Number.isFinite(task.message.createdAt) ? task.message.createdAt : Date.now())
  const stamp = date.toISOString().replace(/\D/g, '').slice(0, 14)
  const taskID = task.message.id.replace(/[^a-zA-Z0-9_-]/g, '').slice(-12) || 'image'
  const extension = imageFileExtension(normalizeImageMimeType(mimeType))
  return `mooseApi-image-${String(sequence).padStart(3, '0')}-${stamp}-${taskID}-${imageIndex + 1}.${extension}`
}

export function videoDownloadName(message: PlaygroundMessage, mimeType: string): string {
  const date = new Date(Number.isFinite(message.createdAt) ? message.createdAt : Date.now())
  const stamp = date.toISOString().replace(/\D/g, '').slice(0, 14)
  const normalizedMimeType = mimeType.toLowerCase()
  const extension = normalizedMimeType.includes('webm')
    ? 'webm'
    : normalizedMimeType.includes('quicktime')
      ? 'mov'
      : 'mp4'
  return `mooseApi-video-${stamp}.${extension}`
}

export function imageFileExtension(mimeType: string): string {
  if (mimeType === 'image/jpeg') return 'jpg'
  if (mimeType === 'image/webp') return 'webp'
  if (mimeType === 'image/gif') return 'gif'
  return 'png'
}

export function imagePreviewDownloadName(createdAt: number, index: number, mimeType: string): string {
  const date = new Date(Number.isFinite(createdAt) ? createdAt : Date.now())
  const stamp = date.toISOString().replace(/\D/g, '').slice(0, 14)
  return `mooseApi-image-${stamp}-${index + 1}.${imageFileExtension(normalizeImageMimeType(mimeType))}`
}

export function ensureClipboardImageName(file: File, index: number): File {
  if (file.name && file.name !== 'image.png') return file
  const extension = file.type === 'image/jpeg'
    ? 'jpg'
    : file.type === 'image/webp'
      ? 'webp'
      : file.type === 'image/gif'
        ? 'gif'
        : 'png'
  return new File([file], `pasted-image-${Date.now()}-${index + 1}.${extension}`, { type: file.type })
}
