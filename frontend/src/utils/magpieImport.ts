import type { GroupPlatform } from '@/types'

/**
 * Builds a magpie (https://github.com/yetone/magpie) import link:
 *   magpie://import?name=…&chat=…&responses=…&anthropic=…&gemini=…&key=…
 *
 * - chat / responses: OpenAI base URL ending in /v1
 * - anthropic: Anthropic Messages root, without /v1
 * - gemini: Gemini API base URL ending in /v1beta
 *
 * magpie only shows a confirmation sheet when the link opens; nothing is saved
 * until the user presses Add. No balance parameters are sent: magpie already
 * probes sub2api's balance paths on its own when none is given.
 */
export interface MagpieImportEndpoints {
  chat?: string
  responses?: string
  anthropic?: string
  gemini?: string
}

export interface MagpieImportDeeplinkInput {
  baseUrl: string
  platform?: GroupPlatform | null
  providerName: string
  apiKey: string
}

const ENDPOINT_PARAMS = ['chat', 'responses', 'anthropic', 'gemini'] as const

function trimTrailingSlashes(value: string): string {
  return value.replace(/\/+$/, '')
}

// Site root without a trailing /v1 or /v1beta, so every endpoint appends its suffix exactly once.
function siteRoot(baseUrl: string): string {
  return trimTrailingSlashes(trimTrailingSlashes(baseUrl).replace(/\/(v1|v1beta)$/, ''))
}

export function resolveMagpieEndpoints(
  platform: GroupPlatform | undefined | null,
  baseUrl: string
): MagpieImportEndpoints {
  const root = siteRoot(baseUrl)
  switch (platform || 'anthropic') {
    case 'gemini':
      // Gemini native API lives under /v1beta and is only served to Gemini groups.
      return { gemini: `${root}/v1beta` }
    case 'antigravity':
      // Antigravity keys use the dedicated /antigravity prefix for both protocols.
      return {
        anthropic: `${root}/antigravity`,
        gemini: `${root}/antigravity/v1beta`
      }
    case 'anthropic':
      return { anthropic: root, chat: `${root}/v1` }
    default:
      // /v1/messages, /v1/chat/completions and /v1/responses all dispatch by group platform.
      return { anthropic: root, chat: `${root}/v1`, responses: `${root}/v1` }
  }
}

export function buildMagpieImportDeeplink(input: MagpieImportDeeplinkInput): string {
  const endpoints = resolveMagpieEndpoints(input.platform, input.baseUrl)
  const entries: [string, string][] = [['name', input.providerName]]

  for (const param of ENDPOINT_PARAMS) {
    const value = endpoints[param]
    if (value) entries.push([param, value])
  }

  entries.push(['key', input.apiKey])

  // magpie requires https for website; skip it for plain-http local deployments.
  const website = trimTrailingSlashes(input.baseUrl)
  if (/^https:\/\//i.test(website)) {
    entries.push(['website', website])
  }

  const query = entries.map(([key, value]) => `${key}=${encodeURIComponent(value)}`).join('&')
  return `magpie://import?${query}`
}
