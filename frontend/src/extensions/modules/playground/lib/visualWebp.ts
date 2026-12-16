// Reject concentrated damage (e.g. text edges) even on a large, mostly blank
// screenshot. Thresholds are RMS errors on a 0–255 scale, not a perceptual guarantee.
const blockSize = 16
const stripHeight = 128
const maxBlockColorError = 14
const maxBlockLumaError = 8
const maxImageColorError = 4.5

export function visualStripError(source: ImageData, output: ImageData): number {
  const { width, height, data: before } = source
  const after = output.data
  let total = 0
  for (let top = 0; top < height; top += blockSize) {
    const bottom = Math.min(top + blockSize, height)
    for (let left = 0; left < width; left += blockSize) {
      const right = Math.min(left + blockSize, width)
      let colorError = 0
      let lumaError = 0
      for (let y = top; y < bottom; y++) {
        let i = (y * width + left) * 4
        for (let x = left; x < right; x++, i += 4) {
          if (before[i + 3] !== after[i + 3]) return Infinity
          const alpha = before[i + 3] / 255
          const red = (before[i] - after[i]) * alpha
          const green = (before[i + 1] - after[i + 1]) * alpha
          const blue = (before[i + 2] - after[i + 2]) * alpha
          colorError += (red * red + green * green + blue * blue) / 3
          lumaError += (0.299 * red + 0.587 * green + 0.114 * blue) ** 2
        }
      }
      const pixels = (bottom - top) * (right - left)
      if (colorError > maxBlockColorError ** 2 * pixels || lumaError > maxBlockLumaError ** 2 * pixels) {
        return Infinity
      }
      total += colorError
    }
  }
  return total
}

async function passesVisualCheck(source: OffscreenCanvasRenderingContext2D, candidate: Blob) {
  const { width, height } = source.canvas
  const decoded = await createImageBitmap(candidate)
  try {
    if (decoded.width !== width || decoded.height !== height) return false
    // Compare strips to bound the extra memory needed for full-resolution photos.
    const scratch = new OffscreenCanvas(width, Math.min(height, stripHeight))
    const output = scratch.getContext('2d', { willReadFrequently: true })
    if (!output) return false
    output.globalCompositeOperation = 'copy'
    const budget = width * height * maxImageColorError ** 2
    let total = 0
    for (let top = 0; top < height; top += stripHeight) {
      const rows = Math.min(stripHeight, height - top)
      output.drawImage(decoded, 0, -top)
      total += visualStripError(source.getImageData(0, top, width, rows), output.getImageData(0, 0, width, rows))
      if (total > budget) return false
    }
    return true
  } finally {
    decoded.close()
  }
}

export async function visualWebp(file: File, input: { width: number; height: number; format: string }) {
  if (typeof OffscreenCanvas === 'undefined' || typeof createImageBitmap === 'undefined') return
  const { width, height } = input
  const canvas = new OffscreenCanvas(width, height)
  const source = canvas.getContext('2d', { willReadFrequently: true })
  if (!source) return
  try {
    const bitmap = await createImageBitmap(file, { imageOrientation: 'from-image' })
    try {
      if (bitmap.width !== width || bitmap.height !== height) return
      source.drawImage(bitmap, 0, 0)
    } finally {
      bitmap.close()
    }
    // Increase quality once for fine detail. For marginal savings prefer the
    // existing lossless path, especially when re-uploading an optimized WebP.
    for (const quality of [0.9, input.format === 'png' ? 1 : 0.95]) {
      const candidate = await canvas.convertToBlob({ type: 'image/webp', quality })
      if (candidate.type !== 'image/webp' || candidate.size === 0) return
      if (candidate.size >= file.size * 0.95) break
      if (await passesVisualCheck(source, candidate)) return candidate
    }
  } finally {
    canvas.width = 0
    canvas.height = 0
  }
}
