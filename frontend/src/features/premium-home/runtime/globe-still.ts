import coordinates from './globe-land-points.json'

// Match the initial Three.js camera and rotation so the coastline stays in place
// when the interactive globe takes over from the first frame.
export function drawGlobeStill(canvas: HTMLCanvasElement) {
  const context = canvas.getContext('2d')
  if (!context) return
  const radius = canvas.width / 2
  const distance = 7 / 2 // camera distance in globe radii
  const focalLength = radius * Math.sqrt(distance ** 2 - 1)
  const radians = Math.PI / 180000 // coordinates in thousandths of a degree
  const sinTilt = Math.sin(0.2)
  const cosTilt = Math.cos(0.2)
  context.setTransform(1, 0, 0, 1, radius, radius)
  context.fillStyle = '#8999b0'
  context.beginPath()
  for (let i = 0; i < coordinates.length; i += 2) {
    const lat = coordinates[i] * radians
    const lon = coordinates[i + 1] * radians - 1.7
    const cosLat = Math.cos(lat)
    const sinLat = Math.sin(lat)
    const z = cosLat * Math.cos(lon)
    const depth = sinLat * sinTilt + z * cosTilt
    if (depth <= 1 / distance) continue
    const scale = focalLength / (distance - depth)
    const x = scale * cosLat * Math.sin(lon)
    const y = scale * (z * sinTilt - sinLat * cosTilt)
    const size = scale * 0.0055 * Math.sqrt((distance * depth - 1) / (distance - depth))
    context.moveTo(x + size, y)
    context.arc(x, y, size, 0, 2 * Math.PI)
  }
  context.fill()
}
