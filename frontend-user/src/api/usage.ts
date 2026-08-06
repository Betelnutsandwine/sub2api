import { apiClient } from './client'
import type {
  ModelStat,
  PaginatedResponse,
  TrendDataPoint,
  UsageErrorDetail,
  UsageErrorRequest,
  UsageLog,
  UsageSnapshotResponse,
  UsageStatsResponse
} from '@/types'
import type { UsageRecord } from '@/types'

export async function listRecords(params: Record<string, unknown> = {}): Promise<PaginatedResponse<UsageRecord>> {
  const { data } = await apiClient.get<PaginatedResponse<UsageRecord>>('/usage/records', { params })
  return data
}

export async function listUsage(params: Record<string, unknown> = {}): Promise<PaginatedResponse<UsageLog>> {
  const { data } = await apiClient.get<PaginatedResponse<UsageLog>>('/usage', { params })
  return data
}

export async function usageStats(params: Record<string, unknown> = {}): Promise<UsageStatsResponse> {
  const { data } = await apiClient.get<UsageStatsResponse>('/usage/stats', { params })
  return data
}

export async function usageSnapshot(params: Record<string, unknown> = {}): Promise<UsageSnapshotResponse> {
  const { data } = await apiClient.get<UsageSnapshotResponse>('/usage/dashboard/snapshot-v2', { params })
  return data
}

export async function usageDetail(id: number): Promise<UsageLog> {
  const { data } = await apiClient.get<UsageLog>(`/usage/${id}`)
  return data
}

export async function listUsageErrors(params: Record<string, unknown> = {}): Promise<PaginatedResponse<UsageErrorRequest>> {
  const { data } = await apiClient.get<PaginatedResponse<UsageErrorRequest>>('/usage/errors', { params })
  return data
}

export async function usageErrorDetail(id: number): Promise<UsageErrorDetail> {
  const { data } = await apiClient.get<UsageErrorDetail>(`/usage/errors/${id}`)
  return data
}

export async function dashboardTrend(params: Record<string, unknown> = {}): Promise<{ trend: TrendDataPoint[] }> {
  const { data } = await apiClient.get<{ trend: TrendDataPoint[] }>('/usage/dashboard/trend', { params })
  return data
}

export async function dashboardModels(params: Record<string, unknown> = {}): Promise<{ models: ModelStat[] }> {
  const { data } = await apiClient.get<{ models: ModelStat[] }>('/usage/dashboard/models', { params })
  return data
}
