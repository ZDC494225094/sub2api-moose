import { optimizeImage, probeImage } from 'wimages'
import { visualWebp } from './visualWebp'

export type CompressionMode = 'visual' | 'lossless' | 'off'
export type CompressionStatus = 'compressed' | 'original' | 'skipped' | 'failed'
export interface CompressionResult {
  status: CompressionStatus
  method?: 'visual' | 'lossless'
  blob?: Blob
}

export async function optimizeChatImage(file: File, mode: CompressionMode): Promise<CompressionResult> {
  if (mode === 'off') return { status: 'skipped' }
  const bytes = new Uint8Array(await file.arrayBuffer())
  const limits = { maxPixels: 16_777_216 }
  const input = probeImage(bytes, limits)
  if (input.animated || !['png', 'jpeg', 'webp'].includes(input.format)) return { status: 'skipped' }
  if (mode === 'visual') {
    // Browser support for WebP encoding varies. Fall back to the source codec.
    const blob = await visualWebp(file, input).catch(() => undefined)
    if (blob) return { status: 'compressed', method: 'visual', blob }
  }
  const result = optimizeImage(bytes, { ...limits, keepMetadata: true })
  if (!result.changed || result.bytes.length >= bytes.length) return { status: 'original' }
  const output = probeImage(result.bytes, limits)
  if (output.format !== input.format || output.width !== input.width || output.height !== input.height ||
      output.orientation !== input.orientation || output.animated) return { status: 'failed' }
  return { status: 'compressed', method: 'lossless', blob: new Blob([result.bytes], { type: 'image/' + result.format }) }
}
