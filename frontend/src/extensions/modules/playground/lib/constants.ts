// Moved verbatim from PlaygroundView.vue by the module split; keep it free of component state.
import type { BoardColumnCount, ImageResolution } from '../types'

export const PLAYGROUND_STORAGE_VERSION = 1

export const PLAYGROUND_DB_NAME = 'sub2api-playground'

export const PLAYGROUND_DB_VERSION = 3

export const PLAYGROUND_STATE_STORE = 'states'

export const PLAYGROUND_IMAGE_STORE = 'images'

export const PLAYGROUND_HANDLE_STORE = 'handles'

export const PLAYGROUND_IMAGE_URL_PREFIX = 'playground-image://'

export const PLAYGROUND_STATE_UPDATED_EVENT = 'sub2api:playground-state-updated'

export const PLAYGROUND_PENDING_IMAGE_TTL_MS = 60 * 60 * 1000
// The server keeps finished runs and their images for 6 h (PlaygroundRunService
// ttl); images missing locally are fetched again inside this window.
export const PLAYGROUND_RUN_RESULT_TTL_MS = 6 * 60 * 60 * 1000 - 10 * 60 * 1000

export const PLAYGROUND_RUN_POLL_INTERVAL_MS = 900

export const PLAYGROUND_RUN_POLL_MAX_MS = 45 * 60 * 1000

export const PLAYGROUND_RUN_START_MAX_ATTEMPTS = 6

export const PLAYGROUND_RUN_NOT_FOUND_MAX_ATTEMPTS = 10

export const PLAYGROUND_IMAGE_FETCH_MAX_ATTEMPTS = 6

export const PLAYGROUND_VIDEO_RESTORE_CONCURRENCY = 3

export const PLAYGROUND_RUN_RECOVERY_BASE_MS = 5000

export const PLAYGROUND_RUN_RECOVERY_MAX_MS = 60000

export const PLAYGROUND_RUN_RECOVERY_MAX_ATTEMPTS = 3

export const PLAYGROUND_CHAT_IMAGE_MAX_BYTES = 3.5 * 1024 * 1024

export const PLAYGROUND_CHAT_IMAGE_EDGE_STEPS = [1568, 1280, 1024, 768]

export const PLAYGROUND_CHAT_IMAGE_QUALITY_STEPS = [0.82, 0.72, 0.62, 0.52]

export const PLAYGROUND_DOODLE_MAX_DISPLAY_EDGE = 1600

export const PLAYGROUND_DOODLE_STICKER_MIN_SIZE = 24

export const PLAYGROUND_DOODLE_STICKER_MAX_SIZE = 480

export const PLAYGROUND_COMPOSER_MIN_HEIGHT = 64

export const doodleColors = ['#ef4444', '#f97316', '#facc15', '#22c55e', '#0ea5e9', '#8b5cf6', '#ffffff', '#111827']

export const doodleStickers = ['😀', '😍', '🤩', '😎', '🥳', '🔥', '✨', '⭐', '💥', '💯', '❤️', '👍', '👋', '🎨', '🎯', '🚀', '🌈', '🍀', '🌸', '💡', '🎉', '🎈', '🪄', '👑']

export const imageResolutionEdges: Record<ImageResolution, number> = {
  '1K': 1024,
  '2K': 2048,
  '4K': 4096
}

export const GPT_IMAGE_2_MAX_DIMENSION = 3840

export const imageResolutionOptions: ImageResolution[] = ['1K', '2K', '4K']

export const boardColumnOptions: BoardColumnCount[] = [3, 4, 5]

export const imageBoardPageSize = 18

export const outputFormatSegmentOptions = [
  { value: 'png', label: 'PNG' },
  { value: 'webp', label: 'WEBP' },
  { value: 'jpeg', label: 'JPEG' }
] as const
