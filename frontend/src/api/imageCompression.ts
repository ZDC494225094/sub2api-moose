import { apiClient } from './client'

export interface ImagePolicy {
  enabled: boolean
  min_kb: number
}

export interface GatewayImageRecord {
  time: number
  user_id: number
  key_id: number
  endpoint: string
  from: string
  to: string
  before: number
  after: number
  duration_ms: number
  status: 'compressed' | 'original' | 'quality' | 'skipped' | 'busy' | 'failed' | 'small' | 'client'
}

const adminPath = '/admin/settings/image-compression'
const userPath = '/user/image-compression'

export async function imagePolicy(admin = false, signal?: AbortSignal): Promise<ImagePolicy> {
  const { data } = await apiClient.get<ImagePolicy>(admin ? adminPath : userPath, { signal, timeout: 4000 })
  return data
}

export async function saveImagePolicy(policy: ImagePolicy) {
  return (await apiClient.put<ImagePolicy>(adminPath, policy)).data
}

export async function imageRecords(admin: boolean) {
  return (await apiClient.get<GatewayImageRecord[]>((admin ? adminPath : userPath) + '/records')).data
}
