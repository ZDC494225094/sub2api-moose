// Moved verbatim from PlaygroundView.vue by the module split; keep it free of component state.
import { formatDateOnly } from '@/utils/format'
import { formatMessageTime } from './threads'
import type { PlaygroundImageBoardTask, PlaygroundMessage } from '../types'

export function imageBoardTaskDate(timestamp: number): string {
  const date = new Date(timestamp)
  return `${formatDateOnly(date)} ${formatMessageTime(timestamp)}`
}

export function toggleImageBoardTaskFavorite(task: PlaygroundImageBoardTask) {
  task.message.favorite = !task.message.favorite
}

export function videoBoardSizeLabel(message: PlaygroundMessage): string {
  const video = message.videos?.[0]
  if (video?.width && video.height) return `${video.width}x${video.height}`
  const resolution = message.runRequest?.resolution || ''
  const aspectRatio = message.runRequest?.aspectRatio || ''
  return [resolution, aspectRatio].filter(Boolean).join(' / ') || '-'
}

export function videoDownloadProgressPercent(message: PlaygroundMessage): number | null {
  return clampDownloadPercent(message.videoDownloadProgress)
}

export function imageDownloadProgressPercent(message: PlaygroundMessage): number | null {
  return clampDownloadPercent(message.imageDownloadProgress)
}

function clampDownloadPercent(progress: number | null | undefined): number | null {
  return typeof progress === 'number' && Number.isFinite(progress)
    ? Math.min(100, Math.max(0, progress))
    : null
}

export function videoElementFromBoardEvent(event: Event): HTMLVideoElement | null {
  return (event.currentTarget as HTMLElement | null)?.querySelector('video') || null
}

export function playVideoBoardPreview(event: Event) {
  const video = videoElementFromBoardEvent(event)
  if (!video) return
  video.muted = true
  if (video.ended) video.currentTime = videoBoardPreviewTime(video)
  void video.play().catch(() => undefined)
}

export function stopVideoBoardPreview(event: Event) {
  const video = videoElementFromBoardEvent(event)
  if (!video) return
  video.pause()
  if (video.readyState > 0) video.currentTime = videoBoardPreviewTime(video)
}

export function videoBoardPreviewTime(video: HTMLVideoElement): number {
  const stored = Number(video.dataset.previewTime)
  return Number.isFinite(stored) && stored >= 0 ? stored : 0
}

export function primeVideoBoardPreview(event: Event) {
  const video = event.currentTarget as HTMLVideoElement | null
  if (!video || !Number.isFinite(video.duration) || video.duration <= 0) return
  const previewTime = Math.min(0.5, Math.max(0.08, video.duration * 0.02))
  video.dataset.previewTime = String(previewTime)
  try {
    video.currentTime = previewTime
  } catch {
    video.dataset.previewTime = '0'
  }
}
