/**
 * Whether a request reached an upstream provider, as reported by the backend
 * for error requests (`upstream_state`) and playground run records.
 */
export type UsageUpstreamState = 'pending' | 'reached' | 'not_sent' | 'network' | 'unknown'

const KNOWN_STATES: readonly UsageUpstreamState[] = ['pending', 'reached', 'not_sent', 'network', 'unknown']

export function normalizeUpstreamState(value: unknown): UsageUpstreamState {
  return KNOWN_STATES.includes(value as UsageUpstreamState) ? (value as UsageUpstreamState) : 'unknown'
}

/** i18n key under `usage.upstreamState`. */
export function upstreamStateLabelKey(value: unknown): string {
  return `usage.upstreamState.${normalizeUpstreamState(value)}`
}

/** i18n key of the one-line explanation shown in tooltips. */
export function upstreamStateHintKey(value: unknown): string {
  return `usage.upstreamState.hints.${normalizeUpstreamState(value)}`
}

export function upstreamStateBadgeClass(value: unknown): string {
  switch (normalizeUpstreamState(value)) {
    case 'reached':
      return 'bg-emerald-50 text-emerald-700 ring-emerald-600/20 dark:bg-emerald-500/10 dark:text-emerald-300 dark:ring-emerald-400/30'
    case 'not_sent':
      return 'bg-slate-100 text-slate-700 ring-slate-500/20 dark:bg-slate-500/15 dark:text-slate-300 dark:ring-slate-400/30'
    case 'network':
      return 'bg-amber-50 text-amber-800 ring-amber-600/20 dark:bg-amber-500/10 dark:text-amber-300 dark:ring-amber-400/30'
    case 'pending':
      return 'bg-sky-50 text-sky-700 ring-sky-600/20 dark:bg-sky-500/10 dark:text-sky-300 dark:ring-sky-400/30'
    default:
      return 'bg-gray-50 text-gray-500 ring-gray-500/20 dark:bg-white/5 dark:text-gray-400 dark:ring-white/10'
  }
}
