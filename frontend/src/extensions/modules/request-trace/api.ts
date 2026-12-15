import { apiClient } from '@/api/client'

export type AccountStatus = 'normal' | 'limited' | 'banned' | 'unknown'

export interface Quota {
  percent: number | null
  resetAt: string | null
}

export interface TraceAccount {
  code: string
  name?: string
  plan: string
  status: AccountStatus
  schedulable: boolean
  banned_today: boolean
  verification_pending: boolean
  created_at: string
  sampled_at: string
  five_hour?: Quota
  seven_day?: Quota
  fable?: Quota
}

export interface Overview {
  accounts: TraceAccount[]
  accounts_at: string | null
  usage_at: string | null
  all_accounts: boolean
}

export interface TraceRecord {
  id: number
  request_id: string
  created_at: string
  model: string
  stream: boolean
  input: number
  output: number
  cache_write: number
  cache_read: number
  code: string
  state: 'candidate' | 'confirmed' | 'unlinked'
  name?: string
  user_id?: number
}

export interface TraceFilter {
  page: number
  code?: string
  request_id?: string
  usage_id?: string
}

export interface Records {
  items: TraceRecord[]
  has_more: boolean
}

export interface TraceConfig extends Pick<Overview, 'accounts_at' | 'usage_at'> {
  configured: boolean
  visible: boolean
  show_all_accounts: boolean
  syncing: boolean
  accounts_error: string
  usage_error: string
  next_page: number
  linked: number
}

export interface ConfigInput {
  visible: boolean
  show_all_accounts: boolean
  refresh_token?: string
  clear_token?: boolean
}

const userPath = '/request-trace'
const adminPath = '/admin/request-trace'

export const traceAPI = {
  async access() {
    const { data } = await apiClient.get<{ allowed: boolean }>(`${userPath}/access`)
    return data.allowed === true
  },
  async accounts(admin: boolean) {
    const { data } = await apiClient.get<Overview>(`${admin ? adminPath : userPath}/accounts`)
    return data
  },
  async records(admin: boolean, params: TraceFilter) {
    const { data } = await apiClient.get<Records>(`${admin ? adminPath : userPath}/records`, { params })
    return data
  },
  async linkedUsageIds(admin: boolean, usageIds: number[], signal: AbortSignal) {
    const { data } = await apiClient.post<{ usage_ids: number[] }>(
      `${admin ? adminPath : userPath}/linked-usage-ids`, { usage_ids: usageIds }, { signal },
    )
    return data.usage_ids
  },
  async config() {
    const { data } = await apiClient.get<TraceConfig>(`${adminPath}/config`)
    return data
  },
  async save(input: ConfigInput) {
    const { data } = await apiClient.put<TraceConfig>(`${adminPath}/config`, input)
    return data
  },
  async sync() {
    const { data } = await apiClient.post<TraceConfig>(`${adminPath}/sync`, null, { timeout: 50000 })
    return data
  },
}
