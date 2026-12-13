import { apiClient } from '@/api/client'
import type { PaginatedResponse } from '@/types'

export interface FinanceRow {
  dimension: 'day' | 'upstream' | 'account' | 'model'
  key: string
  label: string
  upstream: string
  total_orders: number
  paid_orders: number
  excluded_recharge: number
  requests: number
  consumption: number
  list_cost: number
  cost: number
  recharge: number
  subscription: number
  profit: number
  margin: number | null
}

export interface PaymentDay {
  day: string
  currency: string
  recharge_paid: number
  subscription_paid: number
  credited: number
  pending_credit: number
}
export interface FinanceInventory {
  frozen_balance: number
  subscription_remaining: number
  limited_subscriptions: number
  unlimited_subscriptions: number
  gift_remaining: number | null
}
export interface FinanceReport {
  payments: PaymentDay[]
  inventory: FinanceInventory
  start_date: string
  end_date: string
  generated_at: string
  timezone: string
  current_balance: number
  summary: FinanceRow
  rows: FinanceRow[]
}

export async function getOperationsFinance(params: { start_date?: string; end_date?: string; preset?: string }, signal?: AbortSignal) {
  const { data } = await apiClient.get<FinanceReport>('/admin/dashboard/operations-finance', { params, signal })
  return data
}

interface RecordPage {
  start_date: string
  end_date: string
  page: number
  page_size: number
}

export interface OperationsUsageRecord {
  id: number
  request_id: string
  created_at: string
  user_id: number
  email: string
  account_id: number
  account_name: string
  model: string
  consumption: number
  cost: number
  duration_ms: number | null
}

export interface OperationsOrderRecord {
  id: number
  user_id: number
  out_trade_no: string
  order_type: 'balance' | 'subscription'
  payment_type: string
  currency: string
  pay_amount: number
  amount: number
  status: 'PAID' | 'RECHARGING' | 'COMPLETED'
  created_at: string
  paid_at: string | null
}

export async function getOperationsUsage(params: RecordPage & { account_id?: number; user_id?: number; model?: string }, signal: AbortSignal) {
  const { data } = await apiClient.get<PaginatedResponse<OperationsUsageRecord>>('/admin/operations/usage', { params, signal })
  return data
}

export async function getOperationsOrders(params: RecordPage & { currency?: string }, signal: AbortSignal) {
  const { data } = await apiClient.get<PaginatedResponse<OperationsOrderRecord>>('/admin/operations/orders', { params, signal })
  return data
}

export type BalanceGranularity = 'hour' | 'day' | 'week' | 'month' | 'range'
export type BalanceRange = { months: 3 | 6 | 12 } | { start_date: string; end_date: string }

export interface BalanceHistoryPoint {
  period: string
  start_date: string
  end_date: string
  observed_on?: string
  as_of?: string
  source: 'sample' | 'daily' | 'monthly' | 'wallet_snapshot' | 'live' | 'missing'
  total_balance: number | null
  total_subscription_remaining: number | null
  realtime?: boolean
}

export async function getOperationsBalanceHistory(params: BalanceRange & { granularity?: BalanceGranularity }, signal?: AbortSignal) {
  const { data } = await apiClient.get<BalanceHistoryPoint[]>('/admin/operations/balance/history', { params, signal })
  return data
}

export type CustomerSegment = 'all' | 'balance' | 'paying' | 'repeat' | 'new_paying' | 'active' | 'churned'
export interface CustomerSummary {
  total: number; paying: number; repeat: number; new_paying: number; active: number
  churned: number; previous_active: number; balance_users: number
  repeat_rate: number | null; churn_rate: number | null
}
export interface OperationsCustomer {
  id: number; email: string; username: string; balance: number
  period_orders: number; total_orders: number; period_amount: number
  consumption: number; cost: number; profit: number; margin: number | null
  last_used_at: string | null; last_paid_at: string | null; repeat: boolean; churned: boolean
}
export interface CustomersReport {
  summary: CustomerSummary; items: OperationsCustomer[]; total: number; as_of: string; churn_days: number
}
export async function getOperationsCustomers(params: {
  start_date: string; end_date: string; timezone: string; segment: CustomerSegment
  churn_days: number; page: number; search: string
}, signal?: AbortSignal) {
  const { data } = await apiClient.get<CustomersReport>('/admin/dashboard/operations-customers', { params, signal })
  return data
}
