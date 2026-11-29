// Moved verbatim from PlaygroundView.vue by the module split; keep it free of component state.
import { type PlaygroundImageResult, type PlaygroundRunRequest, type PlaygroundRunTraceSummary, type PlaygroundVideoResult } from '@/api/playground'
import type Icon from '@/components/icons/Icon.vue'
import { type GroupPlatform } from '@/types'
import { type ImageBoardThreadTask, type VideoBoardThreadTask } from '@/utils/playgroundBoardTools'
import { type PlaygroundVideoResolution } from '@/utils/playgroundVideoModelRules'

export type PlaygroundMode = 'chat' | 'image' | 'video' | 'audio'

export type MessageRole = 'user' | 'assistant'

export type AttachmentKind = 'image' | 'video' | 'text' | 'file'

export type PlaygroundVideoFrameRole = 'first' | 'last' | 'reference'

export type IconName = InstanceType<typeof Icon>['$props']['name']

export type ImageSizeMode = 'auto' | 'ratio' | 'custom'

export type ImageResolution = '1K' | '2K' | '4K'

export type VideoResolution = PlaygroundVideoResolution

export type ImagePromptStyle = 'auto' | 'photo' | 'illustration' | 'anime' | 'cinematic' | 'product' | 'poster' | 'watercolor' | 'pixel'

export type DoodleDrawingTool = 'brush' | 'eraser'

export type DoodleTool = DoodleDrawingTool | 'sticker' | 'pan'

export type ImageWorkspaceMode = 'chat' | 'board'

export type BoardColumnCount = 3 | 4 | 5

export type ComposerPanel = 'model' | 'image' | 'video'

export type PlaygroundKeySource = 'saved' | 'manual'

export type PlaygroundRestorableRunRequest = Omit<PlaygroundRunRequest, 'apiKey'>

export interface PlaygroundKeyState {
  selectedKeyId: string
  keySourceMode: PlaygroundKeySource
  manualApiKey: string
}

export interface DoodlePoint {
  x: number
  y: number
}

export interface DoodleStroke {
  kind: 'stroke'
  tool: DoodleDrawingTool
  color: string
  size: number
  opacity: number
  points: DoodlePoint[]
}

export interface DoodleSticker {
  kind: 'sticker'
  id: string
  emoji: string
  size: number
  point: DoodlePoint
}

export type DoodleOperation = DoodleStroke | DoodleSticker

export interface DoodleEditorState {
  attachmentId: string
  name: string
  naturalWidth: number
  naturalHeight: number
}

export interface PlaygroundAttachment {
  id: string
  name: string
  type: string
  size: number
  kind: AttachmentKind
  dataUrl?: string
  chatDataUrl?: string
  storageId?: string
  thumbnailUrl?: string
  durationSeconds?: number
  videoFrameRole?: PlaygroundVideoFrameRole
  text?: string
}

export interface PlaygroundMessage {
  id: string
  role: MessageRole
  content: string
  createdAt: number
  model?: string
  platform?: GroupPlatform
  attachments?: PlaygroundAttachment[]
  images?: PlaygroundStoredImageResult[]
  videos?: PlaygroundVideoResult[]
  imageConfig?: PlaygroundImageConfig
  videoConfig?: PlaygroundVideoConfig
  raw?: unknown
  pending?: boolean
  progress?: string
  runId?: string
  runStarted?: boolean
  runKeyId?: string
  runRequest?: PlaygroundRestorableRunRequest
  durationMs?: number
  error?: boolean
  favorite?: boolean
  videoDownloadProgress?: number | null
  videoRestoreUnavailable?: boolean
  /** Download progress (0-100, null when the size is unknown) of generated images being saved locally. */
  imageDownloadProgress?: number | null
  /** Images the finished run returned; fewer stored locally means they are fetched again. */
  imagesExpected?: number
  /** The run is being resumed only to fetch images missing from local storage. */
  imageRecovery?: boolean
  /** Run ledger diagnosis of a failed run (stage, upstream state, statuses). */
  diagnosis?: PlaygroundRunTraceSummary
}

export interface PlaygroundPersistedPayload {
  version: number
  savedAt: number
  activeThreadId: string
  mode: PlaygroundMode
  selectedKeyId: string
  keySourceMode?: PlaygroundKeySource
  manualApiKey?: string
  keySelectionsByMode?: Partial<Record<PlaygroundMode, PlaygroundKeyState>>
  selectedModel: string
  selectedModelsByMode?: Partial<Record<PlaygroundMode, string>>
  systemPrompt: string
  temperature: number
  topP: number
  maxTokens: number | null
  presencePenalty: number
  frequencyPenalty: number
  imageSizeMode: ImageSizeMode
  imageResolution: ImageResolution
  imageRatio: string
  customImageWidth: number
  customImageHeight: number
  imageQuality: string
  imageCount: number
  outputFormat: string
  imagePromptStyle: ImagePromptStyle
  imageWorkspaceMode?: ImageWorkspaceMode
  imageBoardColumns?: BoardColumnCount
  videoBoardColumns?: BoardColumnCount
  videoDuration?: number
  videoResolution?: VideoResolution
  videoAspectRatio?: string
  promptOptimizerKeyId?: string
  promptOptimizerModel: string
  showComposerConfig: boolean
  composerInputHeight: number
  composerInputHeightCustomized?: boolean
  threads: PlaygroundThread[]
}

export interface PlaygroundThread {
  id: string
  mode: PlaygroundMode
  title: string
  messages: PlaygroundMessage[]
  createdAt: number
  updatedAt: number
  draftPrompt: string
  pendingAttachments: PlaygroundAttachment[]
  lastPrompt: string
  running?: boolean
  lastRunError?: string
  unreadCount?: number
}

export type PlaygroundImageBoardTask = ImageBoardThreadTask<PlaygroundMessage, PlaygroundThread>

export type PlaygroundVideoBoardTask = VideoBoardThreadTask<PlaygroundMessage, PlaygroundThread>

export interface ImageBoardSelection {
  startX: number
  startY: number
  currentX: number
  currentY: number
}

export interface ImageBoardSelectionState {
  pointerId: number
  taskId: string | null
  additive: boolean
  initialSelectedIds: Set<string>
  startX: number
  startY: number
  didDrag: boolean
}

export interface PlaygroundRunContext {
  mode: PlaygroundMode
  keyId: string
  apiKey: string
  model: string
  platform?: GroupPlatform
  temperature: number
  topP: number
  maxTokens: number | null
  presencePenalty: number
  frequencyPenalty: number
  imageSize: string
  imageCount: number
  imageQuality: string
  outputFormat: string
  videoDuration: number
  videoResolution: VideoResolution
  videoAspectRatio: string
}

export interface PlaygroundImageConfig {
  sizeMode: ImageSizeMode
  resolution: ImageResolution
  ratio: string
  customWidth: number
  customHeight: number
  size: string
  quality: string
  outputFormat: string
  count: number
}

export interface PlaygroundVideoConfig {
  duration: number
  resolution: VideoResolution
  aspectRatio: string
  firstFrame?: boolean
  lastFrame?: boolean
}

export interface PlaygroundStoredImageResult extends PlaygroundImageResult {
  storageId?: string
  mimeType?: string
  thumbnailUrl?: string
}

export interface PlaygroundPersistedImage {
  id: string
  blob?: Blob
  thumbnailBlob?: Blob
  url?: string
  mimeType?: string
  revisedPrompt?: string
  savedAt: number
}

export interface PlaygroundFileSystemWritable {
  write(data: Blob): Promise<void>
  close(): Promise<void>
}

export interface PlaygroundFileSystemFileHandle {
  getFile(): Promise<File>
  createWritable(): Promise<PlaygroundFileSystemWritable>
}

export type PlaygroundPermissionState = 'granted' | 'denied' | 'prompt'

export interface PlaygroundFileSystemDirectoryHandle {
  readonly name: string
  getFileHandle(name: string, options?: { create?: boolean }): Promise<PlaygroundFileSystemFileHandle>
  queryPermission?(options?: { mode: 'readwrite' }): Promise<PlaygroundPermissionState>
  requestPermission?(options?: { mode: 'readwrite' }): Promise<PlaygroundPermissionState>
}

export type PlaygroundDirectoryPermission = PlaygroundPermissionState | 'unsupported'

export interface PlaygroundImagePersistBatch {
  records: PlaygroundPersistedImage[]
  applyThumbnails: () => void
}

export interface PlaygroundAttachmentPersistBatch {
  records: PlaygroundPersistedImage[]
  persistedIds: string[]
  applyThumbnails: () => void
  markPersisted: () => void
}

export interface PlaygroundRunHandle {
  controller: AbortController
  mode: PlaygroundMode
  threadId: string
  runId?: string
}

export interface PlaygroundConversationExportImage {
  id: string
  dataUrl?: string
  url?: string
  mimeType?: string
  revisedPrompt?: string
  width?: number
  height?: number
}

export interface PlaygroundConversationExportPayload {
  type: 'sub2api-playground-conversations'
  version: number
  exportedAt: number
  mode: PlaygroundMode
  threads: PlaygroundThread[]
  images?: PlaygroundConversationExportImage[]
}

export interface PlaygroundImagePreview {
  url: string
  title: string
  downloadName: string
  mimeType: string
  revisedPrompt?: string
  messageId: string
  index: number
  total: number
  ownsObjectUrl?: boolean
}
