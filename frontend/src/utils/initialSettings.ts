import type { InjectionKey } from 'vue'
import type { PublicSettings } from '@/types'

// The initial public view and App.vue mount at different times. Share this
// navigation's live result even when it completes before the view is imported.
export interface InitialSettings {
  path: string
  request: Promise<PublicSettings | null>
  consumed: boolean
}
export const initialSettingsKey: InjectionKey<InitialSettings> = Symbol('initialSettings')

export async function initialViewSettings(
  initial: InitialSettings | null,
  path: string,
  refresh: () => Promise<PublicSettings>
): Promise<PublicSettings> {
  if (!initial || initial.path !== path || initial.consumed) return refresh()
  initial.consumed = true
  const settings = await initial.request
  if (!settings) throw new Error('Public settings unavailable')
  return settings
}
