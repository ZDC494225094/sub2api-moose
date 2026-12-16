import { ref } from 'vue'
import { describe, expect, it } from 'vitest'
import { compressFile, useCompressionHistory } from '@/extensions/modules/playground/lib/chatCompression'
import { visualStripError } from '@/extensions/modules/playground/lib/visualWebp'

describe('chat image optimization', () => {
  it('skips GIF files so animations can be sent intact', async () => {
    const file = new File(['GIF89a'], 'test.gif', { type: 'image/gif' })
    expect(await compressFile(file, new AbortController().signal)).toEqual({ status: 'skipped' })
  })

  it('limits history to the current account and preserves its preference when cleared', () => {
    const account = ref(88201)
    const history = useCompressionHistory(account)
    for (let i = 0; i <= 100; i++) {
      history.add({ name: i + '.png', before: 500, after: 350, status: 'compressed', time: i })
    }
    history.setMode('lossless')
    account.value = 88202
    expect(history.records.value).toHaveLength(0)
    expect(history.mode.value).toBe('visual')
    account.value = 88201
    expect(history.records.value).toHaveLength(100)
    expect(history.records.value[0].name).toBe('100.png')
    history.clear()
    const reloaded = useCompressionHistory(account)
    expect(reloaded.records.value).toHaveLength(0)
    expect(reloaded.mode.value).toBe('lossless')
    localStorage.removeItem('playground:compression:v1:88201')
  })

  it('preserves an existing opt-out and reads previous lossless records', () => {
    const key = 'playground:compression:v1:88203'
    const record = { name: 'old.png', before: 100, after: 80, time: 1, status: 'compressed' }
    localStorage.setItem(key, JSON.stringify({ enabled: false, records: [record] }))
    const history = useCompressionHistory(ref(88203))
    expect(history.mode.value).toBe('off')
    expect(history.records.value).toEqual([record])
    localStorage.removeItem(key)
  })

  it('rejects local detail loss and changed transparency even on a mostly identical background', () => {
    const width = 256
    const height = 128
    const data = new Uint8ClampedArray(width * height * 4).fill(255)
    const source = { width, height, data } as ImageData
    const output = { ...source, data: data.slice() } as ImageData
    output.data[0] -= 2
    expect(visualStripError(source, output)).toBeLessThan(2)
    output.data[3] -= 1
    expect(visualStripError(source, output)).toBe(Infinity)
    output.data[3] = 255
    for (let i = 0; i < 16; i++) output.data[i * 4 + 1] -= 80
    expect(visualStripError(source, output)).toBe(Infinity)
  })
})
