import { describe, expect, it } from 'vitest'
import { buildMagpieImportDeeplink, resolveMagpieEndpoints } from '@/utils/magpieImport'
import type { GroupPlatform } from '@/types'

function paramsFromDeeplink(deeplink: string): URLSearchParams {
  expect(deeplink.startsWith('magpie://import?')).toBe(true)
  return new URLSearchParams(deeplink.split('?')[1] || '')
}

const baseInput = {
  baseUrl: 'https://api.example.com',
  providerName: 'Moose Cloud',
  apiKey: 'sk-test'
}

describe('magpieImport utils', () => {
  it('imports OpenAI keys as chat, responses and anthropic endpoints', () => {
    const params = paramsFromDeeplink(buildMagpieImportDeeplink({ ...baseInput, platform: 'openai' }))

    expect(params.get('name')).toBe('Moose Cloud')
    expect(params.get('key')).toBe('sk-test')
    expect(params.get('chat')).toBe('https://api.example.com/v1')
    expect(params.get('responses')).toBe('https://api.example.com/v1')
    expect(params.get('anthropic')).toBe('https://api.example.com')
    expect(params.get('gemini')).toBeNull()
    expect(params.get('website')).toBe('https://api.example.com')
  })

  it('imports Anthropic keys with the root Messages endpoint and chat', () => {
    const params = paramsFromDeeplink(buildMagpieImportDeeplink({ ...baseInput, platform: 'anthropic' }))

    expect(params.get('anthropic')).toBe('https://api.example.com')
    expect(params.get('chat')).toBe('https://api.example.com/v1')
    expect(params.get('responses')).toBeNull()
    expect(params.get('gemini')).toBeNull()
  })

  it('imports Gemini keys through the v1beta endpoint only', () => {
    const params = paramsFromDeeplink(buildMagpieImportDeeplink({ ...baseInput, platform: 'gemini' }))

    expect(params.get('gemini')).toBe('https://api.example.com/v1beta')
    expect(params.get('chat')).toBeNull()
    expect(params.get('responses')).toBeNull()
    expect(params.get('anthropic')).toBeNull()
  })

  it('imports Antigravity keys under the /antigravity prefix', () => {
    const params = paramsFromDeeplink(buildMagpieImportDeeplink({ ...baseInput, platform: 'antigravity' }))

    expect(params.get('anthropic')).toBe('https://api.example.com/antigravity')
    expect(params.get('gemini')).toBe('https://api.example.com/antigravity/v1beta')
    expect(params.get('chat')).toBeNull()
  })

  it('treats a missing platform as Anthropic', () => {
    expect(resolveMagpieEndpoints(null, 'https://api.example.com')).toEqual(
      resolveMagpieEndpoints('anthropic', 'https://api.example.com')
    )
  })

  it.each([
    'https://api.example.com',
    'https://api.example.com/',
    'https://api.example.com/v1',
    'https://api.example.com/v1/',
    'https://api.example.com/v1beta'
  ])('appends endpoint suffixes exactly once for base URL %s', (baseUrl) => {
    expect(resolveMagpieEndpoints('openai', baseUrl)).toEqual({
      anthropic: 'https://api.example.com',
      chat: 'https://api.example.com/v1',
      responses: 'https://api.example.com/v1'
    })
    expect(resolveMagpieEndpoints('gemini', baseUrl)).toEqual({
      gemini: 'https://api.example.com/v1beta'
    })
  })

  it('keeps a path prefix on the gateway base URL', () => {
    expect(resolveMagpieEndpoints('grok', 'https://example.com/gateway/v1')).toEqual({
      anthropic: 'https://example.com/gateway',
      chat: 'https://example.com/gateway/v1',
      responses: 'https://example.com/gateway/v1'
    })
  })

  it('routes other platforms through the OpenAI-compatible and Anthropic endpoints', () => {
    const platforms: GroupPlatform[] = ['grok', 'deepseek', 'minimax', 'kimi', 'zhipu', 'composite']
    for (const platform of platforms) {
      expect(resolveMagpieEndpoints(platform, 'https://api.example.com')).toEqual({
        anthropic: 'https://api.example.com',
        chat: 'https://api.example.com/v1',
        responses: 'https://api.example.com/v1'
      })
    }
  })

  it('percent-encodes the provider name and key', () => {
    const deeplink = buildMagpieImportDeeplink({
      ...baseInput,
      providerName: '麋鹿云 & Co',
      apiKey: 'sk-a&b=c d',
      platform: 'openai'
    })
    const params = paramsFromDeeplink(deeplink)

    expect(deeplink).not.toContain(' ')
    expect(params.get('name')).toBe('麋鹿云 & Co')
    expect(params.get('key')).toBe('sk-a&b=c d')
  })

  it('sends an ASCII id so a Chinese-only site name can be imported', () => {
    const params = paramsFromDeeplink(
      buildMagpieImportDeeplink({
        ...baseInput,
        providerName: '麋鹿云',
        baseUrl: 'https://api.moosecloud.cc',
        platform: 'openai'
      })
    )

    // magpie derives the provider id from the name when absent; a Chinese-only
    // name yields an empty slug and magpie rejects the link.
    expect(params.get('name')).toBe('麋鹿云')
    expect(params.get('id')).toBe('api-moosecloud-cc')
  })

  it('slugs an ASCII provider name for the provider id', () => {
    const params = paramsFromDeeplink(
      buildMagpieImportDeeplink({ ...baseInput, providerName: 'Moose Cloud', platform: 'openai' })
    )

    expect(params.get('id')).toBe('moose-cloud')
  })

  it.each(['麋鹿云', '   ', 'magpie', '測試站點'])(
    'never sends an empty or reserved provider id for name %s',
    (providerName) => {
      const params = paramsFromDeeplink(
        buildMagpieImportDeeplink({ ...baseInput, providerName, baseUrl: 'https://api.example.com' })
      )

      expect(params.get('id')).toMatch(/^[a-z0-9][a-z0-9-]*$/)
      expect(params.get('id')).not.toBe('magpie')
    }
  )

  it('still sends an id when the base URL has no parseable host', () => {
    const params = paramsFromDeeplink(
      buildMagpieImportDeeplink({ ...baseInput, providerName: '麋鹿云', baseUrl: 'http://localhost:3000' })
    )

    expect(params.get('id')).toBe('localhost')
  })

  it('omits website for plain-http deployments', () => {
    const params = paramsFromDeeplink(
      buildMagpieImportDeeplink({ ...baseInput, baseUrl: 'http://localhost:8080', platform: 'openai' })
    )

    expect(params.get('website')).toBeNull()
    expect(params.get('chat')).toBe('http://localhost:8080/v1')
  })
})
