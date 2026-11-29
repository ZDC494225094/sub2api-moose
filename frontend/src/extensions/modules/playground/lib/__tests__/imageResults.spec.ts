import { describe, expect, it, vi } from 'vitest'
import { PLAYGROUND_RUN_RESULT_TTL_MS } from '../constants'
import { createImageDownloadTracker, needsRunImageRecovery } from '../imageResults'
import type { PlaygroundMessage } from '../../types'

describe('createImageDownloadTracker', () => {
  it('stays indeterminate until a size is known, then reports one percent for all images', () => {
    const onProgress = vi.fn()
    const tracker = createImageDownloadTracker(2, onProgress)
    tracker.update(0, 300)
    expect(onProgress).toHaveBeenLastCalledWith(null)
    tracker.update(0, 500, 1000)
    expect(onProgress).toHaveBeenLastCalledWith(25)
    tracker.update(1, 1000, 1000)
    expect(onProgress).toHaveBeenLastCalledWith(75)
    tracker.complete(0)
    tracker.complete(1)
    expect(onProgress).toHaveBeenLastCalledWith(100)
  })

  it('counts finished images of unknown size and restarts a retried image', () => {
    const onProgress = vi.fn()
    const tracker = createImageDownloadTracker(2, onProgress)
    tracker.complete(0)
    expect(onProgress).toHaveBeenLastCalledWith(50)
    tracker.update(1, 400, 800)
    expect(onProgress).toHaveBeenLastCalledWith(75)
    tracker.reset(1)
    tracker.update(1, 0, 800)
    expect(onProgress).toHaveBeenLastCalledWith(50)
    // A reset reports nothing by itself; out-of-range indexes are ignored.
    tracker.update(5, 1, 1)
    expect(onProgress).toHaveBeenCalledTimes(3)
  })
})

describe('needsRunImageRecovery', () => {
  const now = Date.UTC(2026, 10, 29, 12)
  const finished = (overrides: Partial<PlaygroundMessage> = {}): Partial<PlaygroundMessage> => ({
    role: 'assistant',
    imageConfig: { size: '1024x1024' } as PlaygroundMessage['imageConfig'],
    runId: 'run-1',
    createdAt: now - 60_000,
    content: 'Images generated',
    images: [],
    ...overrides,
  })

  it('recovers runs whose images never reached local storage', () => {
    expect(needsRunImageRecovery(finished({ imagesExpected: 2, images: [{ url: 'data:a' }] as PlaygroundMessage['images'] }), now, 'Images generated', 'Cache missing')).toBe(true)
    // Runs recorded before imagesExpected: the generated text without pictures.
    expect(needsRunImageRecovery(finished(), now, 'Images generated', 'Cache missing')).toBe(true)
    expect(needsRunImageRecovery(finished({ content: 'Cache missing' }), now, 'Images generated', 'Cache missing')).toBe(true)
  })

  it('leaves complete, failed, pending, expired and non-run messages alone', () => {
    const generated = 'Images generated'
    expect(needsRunImageRecovery(finished({ imagesExpected: 1, images: [{ url: 'data:a' }] as PlaygroundMessage['images'] }), now, generated, '')).toBe(false)
    expect(needsRunImageRecovery(finished({ imagesExpected: 1, error: true }), now, generated, '')).toBe(false)
    expect(needsRunImageRecovery(finished({ imagesExpected: 0, content: 'No image returned' }), now, generated, '')).toBe(false)
    expect(needsRunImageRecovery(finished({ pending: true }), now, generated, '')).toBe(false)
    expect(needsRunImageRecovery(finished({ runId: undefined }), now, generated, '')).toBe(false)
    expect(needsRunImageRecovery(finished({ role: 'user' }), now, generated, '')).toBe(false)
    expect(needsRunImageRecovery(finished({ createdAt: now - PLAYGROUND_RUN_RESULT_TTL_MS - 1 }), now, generated, '')).toBe(false)
    expect(needsRunImageRecovery(finished({ content: 'a reply' }), now, generated, '')).toBe(false)
  })
})
