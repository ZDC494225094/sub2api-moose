import { optimizeChatImage, type CompressionMode } from './optimizeChatImage'

self.onmessage = async ({ data }: MessageEvent<{ file: File; mode: CompressionMode }>) => {
  try {
    const result = await optimizeChatImage(data.file, data.mode)
    self.postMessage(result)
  } catch {
    self.postMessage({ status: 'failed' })
  }
}
