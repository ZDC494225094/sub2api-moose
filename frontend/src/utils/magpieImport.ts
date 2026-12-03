import type { GroupPlatform } from '@/types'

/**
 * Builds a magpie (https://github.com/yetone/magpie) import link:
 *   magpie://import?name=…&id=…&chat=…&responses=…&anthropic=…&gemini=…&key=…
 *
 * - chat / responses: OpenAI base URL ending in /v1
 * - anthropic: Anthropic Messages root, without /v1
 * - gemini: Gemini API base URL ending in /v1beta
 * - id: ASCII slug of the provider, sent explicitly because magpie derives it
 *   from `name` when absent and rejects a name with no ASCII letters or digits
 *   (a Chinese-only site name), see provider/importurl.go in magpie.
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
  /** Site name; shown together with keyName as the magpie provider name. */
  providerName: string
  /** The API key's own name, appended to the provider name. */
  keyName?: string
  /** The API key's id, appended to the provider id so keys never replace each other. */
  keyId?: number | string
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

function slugify(value: string): string {
  return value
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, '-')
    .replace(/^-+|-+$/g, '')
}

/** The provider name magpie shows: the site name, then the key's own name. */
export function resolveMagpieProviderName(providerName: string, keyName?: string): string {
  const site = providerName.trim()
  const key = (keyName ?? '').trim()
  if (site && key) return `${site} ${key}`
  return site || key || 'sub2api'
}

/**
 * magpie rejects a provider id of "magpie" (agents call the gateway itself by
 * that name) and derives an id only from ASCII letters and digits. Fall back
 * from the provider name to the gateway host, then to a fixed slug. The key id
 * is appended so importing another key from the same site does not replace the
 * provider imported before it.
 */
export function resolveMagpieProviderId(
  providerName: string,
  baseUrl: string,
  keyId?: number | string
): string {
  let host = ''
  try {
    host = slugify(new URL(baseUrl).hostname)
  } catch {
    // An unparseable base URL is handled by the endpoint resolution.
  }
  const name = slugify(providerName)
  const hasKeyId = keyId !== undefined && keyId !== null && String(keyId).trim() !== ''
  // With a key id the id must survive a key rename, so the site host names it;
  // without one the name is the readable choice.
  const candidates = hasKeyId ? [host, name] : [name, host]
  const base = candidates.find((id) => id && id !== 'magpie') || 'sub2api'
  const suffix = hasKeyId ? slugify(String(keyId)) : ''
  return suffix ? `${base}-${suffix}` : base
}

export function buildMagpieImportDeeplink(input: MagpieImportDeeplinkInput): string {
  const endpoints = resolveMagpieEndpoints(input.platform, input.baseUrl)
  const name = resolveMagpieProviderName(input.providerName, input.keyName)
  const entries: [string, string][] = [
    ['name', name],
    ['id', resolveMagpieProviderId(name, input.baseUrl, input.keyId)]
  ]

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
