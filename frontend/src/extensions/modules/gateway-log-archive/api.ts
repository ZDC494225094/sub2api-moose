import { apiClient } from '@/api/client'

export interface ModelRule {
  pattern: string
  alias: string
}

export type DetectorKind =
  | 'email'
  | 'phone'
  | 'account'
  | 'payment_card'
  | 'ip_address'
  | 'url'
  | 'common_secret'
  | 'private_address'
  | 'private_date'
  | 'private_person'

/** Model-based detection service (deploy/privacy-detector) used on upload. */
export interface DetectorConfig {
  enabled: boolean
  url: string
  timeout_seconds: number
  min_confidence: number
  kinds: DetectorKind[]
  fail_open: boolean
  /** Request only: a new key; empty keeps the saved one. */
  api_key?: string
  clear_api_key?: boolean
}

export interface DetectorTestInput {
  url: string
  api_key?: string
  timeout_seconds: number
  min_confidence: number
  kinds: DetectorKind[]
  sample?: string
}

export interface DetectorTestResult {
  ok: boolean
  error?: string
  model?: string
  elapsed_ms: number
  sample?: string
  rules_only?: string
  redacted?: string
  findings?: { label: DetectorKind; score: number; text: string; accepted: boolean }[]
}

export interface DetectorStatus {
  enabled: boolean
  url: string
  model?: string
  requests: number
  texts: number
  bytes: number
  cache_hits: number
  errors: number
  fail_open_skips: number
  last_error?: string
  last_error_at?: string | null
}

/** natural_language leaves tool calls, tool results and commands unchanged. */
export type RedactScope = 'all' | 'natural_language'

export interface ArchiveConfig {
  capture_enabled: boolean
  mode: 'all' | 'selected'
  rules: ModelRule[]
  /** Omitted by older nodes; an explicit empty array clears the saved list. */
  excluded_user_ids?: number[]
  success_only: boolean
  redact_pii: boolean
  /** Omitted by older nodes; omitting it keeps the saved scope. */
  redact_scope?: RedactScope
  max_file_size_mb: number
  session_idle_seconds: number
  max_body_mb: number
  keep_local_hours: number
  entry_retention_days: number
  min_free_disk_gb: number
  /** Omitted by older nodes; omitting it keeps the saved settings. */
  detector?: DetectorConfig
  detector_api_key_set?: boolean
  updated_at?: string | null
}

export type BucketProvider = 'aws' | 's3-compatible'
export type StorageRole = 'destination' | 'rustfs'
export type PrivacyMode = 'inherit' | 'redact' | 'original'

export interface BucketUsage {
  bundle_count: number
  size_bytes: number
}

/** A storage destination; secrets are never returned, only whether they are set. */
export interface ArchiveBucket {
  storage_role?: StorageRole
  privacy_mode?: PrivacyMode
  id: number
  name: string
  provider: BucketProvider
  bucket: string
  region: string
  endpoint: string
  prefix: string
  force_path_style: boolean
  enabled: boolean
  priority: number
  /** Masked when read back; send a new value to replace it. */
  access_key_id: string
  secret_access_key_set: boolean
  session_token_set: boolean
  usage: BucketUsage
  created_at: string
  updated_at: string
}

export interface ArchiveBucketInput {
  storage_role?: StorageRole
  privacy_mode?: PrivacyMode
  id?: number
  name: string
  provider: BucketProvider
  bucket: string
  region: string
  endpoint: string
  prefix: string
  force_path_style: boolean
  enabled: boolean
  priority: number
  /** Empty or masked values keep the stored credential. */
  access_key_id?: string
  secret_access_key?: string
  session_token?: string
  clear_credentials?: boolean
  clear_session_token?: boolean
}

export interface BucketList {
  items: ArchiveBucket[]
  /** Totals of deleted buckets, kept so the overall total stays complete. */
  unattributed: BucketUsage
}

export interface ModelStat {
  model_key: string
  bundle_count: number
  entry_count: number
  size_bytes: number
  last_uploaded_at: string | null
}

export interface ModelStats {
  items: ModelStat[]
  total_bundles: number
  total_entries: number
  total_bytes: number
}

/** Archived size of one capture day, from the bundle index. */
export interface DayStat {
  day: string
  uploaded_bytes: number
  /** Sealed, uploading or failed. */
  pending_bytes: number
  open_bytes: number
  bundle_count: number
  entry_count: number
}

export interface DayStats {
  /** Only days with bundles, oldest first. */
  items: DayStat[]
  from: string
  to: string
}

export interface TestResult {
  ok: boolean
  steps: { name: string; ok: boolean; error?: string }[]
}

export interface OpenBundle {
  id: number
  day: string
  model_key: string
  file_name: string
  size_bytes: number
  entry_count: number
}

/** The upload running on the node that answered the status request. */
export interface UploadProgress {
  bundle_id: number
  file_name: string
  /** Expected bytes; the redacted output can differ slightly. */
  total: number
  /** Bytes confirmed by the bucket. */
  sent: number
  /** Bytes handed to the network, including re-sent parts. */
  body_bytes?: number
  part_retries?: number
  phase?: string
  /** Omitted by older nodes. */
  started_at?: string
  attempt?: number
  bucket?: string
  delivery?: boolean
  /** Omitted by older nodes. */
  network_ms?: number
  redacted?: boolean
  redaction?: RedactionCounts
}

export interface ArchiveStatus {
  module_enabled: boolean
  running: boolean
  capturing: boolean
  reason: string
  node_id: string
  data_dir: string
  today: string
  disk_free_bytes: number
  /** Enabled buckets at the last reconcile. */
  storage_buckets: number
  rustfs_fallback?: boolean
  rustfs_probe?: { at: string; error?: string }
  /** Cumulative uploads (not affected by index retention). */
  uploaded_bundles: number
  uploaded_bytes: number
  active_sessions: number
  queued_exchanges: number
  pending_flushes: number
  open_bundles: OpenBundle[]
  uploading: UploadProgress | null
  captured: number
  skipped_user?: number
  skipped_model: number
  skipped_status: number
  dropped: number
  sessions_archived: number
  flush_errors: number
  uploaded: number
  upload_errors: number
  last_error: string
  last_error_at: string | null
  bundles: { status: string; count: number; bytes: number }[] | null
  detector?: DetectorStatus
  /** Omitted by older nodes. */
  upload_stats?: UploadStats
}

/**
 * Redaction work. Replacement keys are `rule:<kind>` for the built-in rules
 * and `model:<label>` for the detection service.
 */
export interface RedactionCounts {
  /** Sessions read. */
  records: number
  /** Sessions with at least one replacement. */
  changed: number
  /** Strings left unchanged as tool content ("natural language only"). */
  tool_skipped: number
  /** Time spent waiting for the detection service. */
  detector_ms: number
  replacements: Record<string, number>
}

export interface UploadRecord {
  file_name: string
  bucket?: string
  bytes: number
  started_at: string
  duration_ms: number
  /** Time with a storage request in flight. */
  network_ms: number
  redacted: boolean
  ok: boolean
  redaction: RedactionCounts
}

/** This node's uploads since it started. */
export interface UploadStats {
  totals: {
    uploads: number
    failed: number
    bytes: number
    duration_ms: number
    network_ms: number
    /** Every session redacted on this node, including staged fragments. */
    redaction: RedactionCounts
    since: string
  }
  /** Newest first. */
  recent: UploadRecord[]
}

export interface Bundle {
  stage_bucket_id?: number
  id: number
  node_id: string
  day: string
  model_key: string
  part: number
  file_name: string
  status: 'open' | 'sealed' | 'uploading' | 'uploaded' | 'failed'
  size_bytes: number
  entry_count: number
  bucket: string
  bucket_id: number | null
  object_key: string
  attempts: number
  last_error: string
  local_deleted: boolean
  created_at: string
  sealed_at: string | null
  uploaded_at: string | null
  /** Set once an admin deleted it; the owning node is removing the data. */
  delete_requested_at?: string | null
}

export interface DeleteBundleResult {
  delete_requested: boolean
  node_id: string
  /** False when another node holds the file and removes it on its own. */
  local: boolean
}

export interface Delivery {
  bucket_id: number
  object_key: string
  status: 'pending' | 'failed' | 'uploaded'
  last_error: string
}

export interface Entry {
  id: number
  bundle_id: number
  seq: number
  entry_name: string
  session_id: string
  model: string
  platform: string
  user_id: number
  api_key_id: number
  exchange_count: number
  compressed_size: number
  uncompressed_size: number
  started_at: string
  ended_at: string
  day: string
  file_name: string
  bundle_status: string
}

export interface Page<T> {
  items: T[]
  total: number
  page: number
  page_size: number
}

export interface EntryContent {
  entry: Entry
  bundle: Bundle
  content: string
  truncated: boolean
  size: number
}

const base = '/admin/gateway-log-archive'

export const archiveAPI = {
  async getConfig(): Promise<ArchiveConfig> {
    const { data } = await apiClient.get(`${base}/config`)
    return data
  },
  async saveConfig(input: ArchiveConfig): Promise<ArchiveConfig> {
    const { data } = await apiClient.put(`${base}/config`, input)
    return data
  },
  /** Sends a sample with unsaved settings; an empty key uses the saved one. */
  async testDetector(input: DetectorTestInput): Promise<DetectorTestResult> {
    const { data } = await apiClient.post(`${base}/detector/test`, input, { timeout: (input.timeout_seconds + 15) * 1000 })
    return data
  },
  async buckets(): Promise<BucketList> {
    const { data } = await apiClient.get(`${base}/buckets`)
    return data
  },
  async createBucket(input: ArchiveBucketInput): Promise<ArchiveBucket> {
    const { data } = await apiClient.post(`${base}/buckets`, input)
    return data
  },
  async updateBucket(id: number, input: ArchiveBucketInput): Promise<ArchiveBucket> {
    const { data } = await apiClient.put(`${base}/buckets/${id}`, input)
    return data
  },
  async deleteBucket(id: number): Promise<void> {
    await apiClient.delete(`${base}/buckets/${id}`)
  },
  /** Tests unsaved form values; with an id, stored secrets fill empty fields. */
  async testBucket(input: ArchiveBucketInput): Promise<TestResult> {
    const { data } = await apiClient.post(`${base}/buckets/test`, input, { timeout: 60000 })
    return data
  },
  async modelStats(bucketId?: number): Promise<ModelStats> {
    const { data } = await apiClient.get(`${base}/stats/models`, { params: { bucket_id: bucketId || undefined } })
    return data
  },
  async dayStats(days: number): Promise<DayStats> {
    const { data } = await apiClient.get(`${base}/stats/days`, { params: { days } })
    return data
  },
  async status(): Promise<ArchiveStatus> {
    const { data } = await apiClient.get(`${base}/status`)
    return data
  },
  async flush(): Promise<ArchiveStatus> {
    const { data } = await apiClient.post(`${base}/flush`, {}, { timeout: 150000 })
    return data
  },
  async bundles(params: { page: number; page_size: number; day?: string; model?: string; status?: string }): Promise<Page<Bundle>> {
    const { data } = await apiClient.get(`${base}/bundles`, { params })
    return data
  },
  async retry(id: number): Promise<void> {
    await apiClient.post(`${base}/bundles/${id}/retry`)
  },
  /** Discards a pending, uploading or failed bundle and its local data. */
  async deleteBundle(id: number): Promise<DeleteBundleResult> {
    const { data } = await apiClient.delete(`${base}/bundles/${id}`)
    return data
  },
  /** Drops the index of a deleted bundle whose node has not cleaned it up (the node is gone). */
  async forgetBundle(id: number): Promise<void> {
    await apiClient.post(`${base}/bundles/${id}/forget`)
  },
  async deliveries(id: number): Promise<Delivery[]> {
    const { data } = await apiClient.get(`${base}/bundles/${id}/deliveries`)
    return data
  },
  async downloadURL(id: number): Promise<string> {
    const { data } = await apiClient.get(`${base}/bundles/${id}/download`)
    return data.url
  },
  async entries(params: {
    page: number
    page_size: number
    bundle_id?: number
    session_id?: string
    day?: string
    model?: string
    user_id?: number
  }): Promise<Page<Entry>> {
    const { data } = await apiClient.get(`${base}/entries`, { params })
    return data
  },
  async entryContent(id: number, limit = 1 << 20): Promise<EntryContent> {
    const { data } = await apiClient.get(`${base}/entries/${id}/content`, { params: { limit }, timeout: 120000 })
    return data
  },
  async downloadEntry(id: number): Promise<Blob> {
    const { data } = await apiClient.get(`${base}/entries/${id}/content`, {
      params: { download: 1 },
      responseType: 'blob',
      timeout: 300000,
    })
    return data
  },
  async exportSession(id: number): Promise<Blob> {
    const { data } = await apiClient.get(`${base}/entries/${id}/session`, {
      responseType: 'blob',
      timeout: 330000,
    })
    return data
  },
}
