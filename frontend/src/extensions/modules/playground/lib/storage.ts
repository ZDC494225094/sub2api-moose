// Moved verbatim from PlaygroundView.vue by the module split; keep it free of component state.
import { PLAYGROUND_IMAGE_URL_PREFIX } from './constants'
import { uid } from './helpers'
import type { PlaygroundAttachment, PlaygroundRestorableRunRequest } from '../types'

export function storedImagePlaceholder(storageId: string): string {
  return `${PLAYGROUND_IMAGE_URL_PREFIX}${storageId}`
}

export function storedImageIdFromURL(url: string): string {
  return url.startsWith(PLAYGROUND_IMAGE_URL_PREFIX)
    ? url.slice(PLAYGROUND_IMAGE_URL_PREFIX.length)
    : ''
}

export function ensureAttachmentStorageId(attachment: PlaygroundAttachment) {
  if ((attachment.kind === 'image' || attachment.kind === 'video') && !attachment.storageId) {
    attachment.storageId = uid(`upload-${attachment.id || attachment.kind}`)
  }
}

export function serializeAttachmentForPersistence(attachment: PlaygroundAttachment): PlaygroundAttachment {
  if (attachment.kind !== 'image' && attachment.kind !== 'video') return attachment
  return {
    ...attachment,
    dataUrl: attachment.storageId ? storedImagePlaceholder(attachment.storageId) : attachment.dataUrl,
    thumbnailUrl: undefined
  }
}

export function stripAttachmentDataForLocalStorage(attachment: PlaygroundAttachment): PlaygroundAttachment {
  if (attachment.kind !== 'image' && attachment.kind !== 'video') return attachment
  return {
    ...attachment,
    dataUrl: attachment.storageId ? storedImagePlaceholder(attachment.storageId) : undefined,
    thumbnailUrl: undefined
  }
}

export function stripRunRequestImageDataForLocalStorage(request?: PlaygroundRestorableRunRequest): PlaygroundRestorableRunRequest | undefined {
  if (!request) return request
  return {
    ...request,
    images: request.images?.map((image) => ({
      ...image,
      dataUrl: image.storageId ? storedImagePlaceholder(image.storageId) : ''
    })),
    referenceVideo: request.referenceVideo
      ? {
          ...request.referenceVideo,
          dataUrl: request.referenceVideo.storageId ? storedImagePlaceholder(request.referenceVideo.storageId) : ''
        }
      : undefined
  }
}
