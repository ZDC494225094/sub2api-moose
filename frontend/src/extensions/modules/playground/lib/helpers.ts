// Moved verbatim from PlaygroundView.vue by the module split; keep it free of component state.
import { type SelectOption } from '@/components/common/Select.vue'
import { type GroupPlatform } from '@/types'
import { PLAYGROUND_COMPOSER_MIN_HEIGHT } from './constants'
import type { IconName, PlaygroundMode } from '../types'

export function uid(prefix: string): string {
  return `${prefix}-${Date.now()}-${Math.random().toString(36).slice(2, 8)}`
}

export function clampComposerInputHeight(value: number): number {
  const parsed = Number(value)
  if (!Number.isFinite(parsed)) return PLAYGROUND_COMPOSER_MIN_HEIGHT
  return Math.min(Math.max(Math.round(parsed), PLAYGROUND_COMPOSER_MIN_HEIGHT), 360)
}

export function isRecord(value: unknown): value is Record<string, unknown> {
  return Boolean(value && typeof value === 'object' && !Array.isArray(value))
}

export function isPlaygroundMode(value: unknown): value is PlaygroundMode {
  return value === 'chat' || value === 'image' || value === 'video' || value === 'audio'
}

export function isGroupPlatform(value: unknown): value is GroupPlatform {
  return value === 'anthropic' || value === 'openai' || value === 'gemini' || value === 'antigravity' || value === 'grok'
}

export function optionPlatform(option: SelectOption | Record<string, unknown> | null): GroupPlatform | undefined {
  if (!option || typeof option !== 'object') return undefined
  const platform = option.platform
  return isGroupPlatform(platform) ? platform : undefined
}

export function isAudioModel(model: string): boolean {
  return /(^|[-_])(audio|tts|whisper|speech)/i.test(model)
}

export function modeIcon(value: PlaygroundMode): IconName {
  if (value === 'image') return 'sparkles'
  if (value === 'video') return 'play'
  if (value === 'audio') return 'cloud'
  return 'chat'
}

export function stripPromptOptimizerFences(value: string): string {
  return value
    .replace(/^```(?:text|markdown|prompt)?\s*/i, '')
    .replace(/\s*```$/i, '')
    .trim()
}

export function handleComposerDragOver(event: DragEvent) {
  if (event.dataTransfer) event.dataTransfer.dropEffect = 'copy'
}
