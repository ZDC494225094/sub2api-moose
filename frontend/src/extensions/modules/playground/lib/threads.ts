// Moved verbatim from PlaygroundView.vue by the module split; keep it free of component state.
import { formatDateOnly, formatRelativeTime, formatTime } from '@/utils/format'
import type { PlaygroundThread } from '../types'

export function cloneThreadForTransfer(thread: PlaygroundThread): PlaygroundThread {
  return JSON.parse(JSON.stringify(thread)) as PlaygroundThread
}

export function formatThreadDate(timestamp: number): string {
  const date = new Date(timestamp)
  const now = new Date()
  if (date.toDateString() === now.toDateString()) {
    return formatRelativeTime(date)
  }
  return formatDateOnly(date)
}

export function formatMessageTime(timestamp: number): string {
  return formatTime(new Date(timestamp))
}
