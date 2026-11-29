// Moved verbatim from PlaygroundView.vue by the module split; keep it free of component state.
import type { DoodleOperation, DoodlePoint, DoodleSticker } from '../types'

export function drawDoodleOperation(context: CanvasRenderingContext2D, operation: DoodleOperation) {
  context.save()
  if (operation.kind === 'sticker') {
    context.font = `${operation.size}px "Segoe UI Emoji", "Apple Color Emoji", sans-serif`
    context.textAlign = 'center'
    context.textBaseline = 'middle'
    context.fillText(operation.emoji, operation.point.x, operation.point.y)
    context.restore()
    return
  }
  if (operation.points.length === 0) {
    context.restore()
    return
  }
  context.globalCompositeOperation = operation.tool === 'eraser' ? 'destination-out' : 'source-over'
  context.globalAlpha = operation.tool === 'brush' ? operation.opacity : 1
  context.strokeStyle = operation.color
  context.fillStyle = operation.color
  context.lineWidth = operation.size
  context.lineCap = 'round'
  context.lineJoin = 'round'
  if (operation.points.length === 1) {
    const point = operation.points[0]
    context.beginPath()
    context.arc(point.x, point.y, operation.size / 2, 0, Math.PI * 2)
    context.fill()
  } else {
    context.beginPath()
    context.moveTo(operation.points[0].x, operation.points[0].y)
    for (const point of operation.points.slice(1)) {
      context.lineTo(point.x, point.y)
    }
    context.stroke()
  }
  context.restore()
}

export function doodleStickerResizeHandlePoint(sticker: DoodleSticker): DoodlePoint {
  const halfSize = sticker.size / 2
  return {
    x: sticker.point.x + halfSize,
    y: sticker.point.y + halfSize
  }
}
