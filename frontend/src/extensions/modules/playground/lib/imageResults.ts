// Downloading finished image results into local storage, and finding results
// that never got there. Free of component state so it can be unit tested.
import { PLAYGROUND_RUN_RESULT_TTL_MS } from './constants'
import type { PlaygroundMessage } from '../types'

export interface ImageDownloadTracker {
  /** Bytes received for one image; `total` is unknown when the server sends no length. */
  update(index: number, loaded: number, total?: number): void
  /** A retry starts that image over. */
  reset(index: number): void
  complete(index: number): void
}

/**
 * Tracks several image downloads as one percent (0-100). Reports null while
 * no download has a known size, so the caller can show an indeterminate bar.
 */
export function createImageDownloadTracker(count: number, onProgress?: (percent: number | null) => void): ImageDownloadTracker {
  const loaded = Array.from({ length: count }, () => 0)
  const totals: Array<number | undefined> = Array.from({ length: count }, () => undefined)
  const done = Array.from({ length: count }, () => false)
  const report = () => {
    if (!onProgress || count === 0) return
    let fraction = 0
    let measurable = false
    for (let index = 0; index < count; index += 1) {
      if (done[index]) {
        fraction += 1
        measurable = true
        continue
      }
      const total = totals[index]
      if (total) {
        fraction += Math.min(1, loaded[index] / total)
        measurable = true
      }
    }
    onProgress(measurable ? (fraction / count) * 100 : null)
  }
  return {
    update(index, value, total) {
      if (index < 0 || index >= count) return
      loaded[index] = value
      totals[index] = total && total > 0 ? total : undefined
      report()
    },
    reset(index) {
      if (index < 0 || index >= count) return
      loaded[index] = 0
    },
    complete(index) {
      if (index < 0 || index >= count) return
      done[index] = true
      report()
    },
  }
}

/**
 * Whether a finished image run's pictures are missing from local storage and
 * can still be fetched from the server. `generatedText` / `cacheMissingText`
 * identify runs recorded before `imagesExpected` existed.
 */
export function needsRunImageRecovery(
  message: Partial<PlaygroundMessage>,
  now: number,
  generatedText: string,
  cacheMissingText: string,
): boolean {
  if (message.role !== 'assistant' || !message.imageConfig || !message.runId || message.pending) return false
  if (typeof message.createdAt !== 'number' || now - message.createdAt > PLAYGROUND_RUN_RESULT_TTL_MS) return false
  const stored = message.images?.length || 0
  if (typeof message.imagesExpected === 'number') {
    return !message.error && message.imagesExpected > stored
  }
  return stored === 0 && (message.content === generatedText || message.content === cacheMissingText)
}
