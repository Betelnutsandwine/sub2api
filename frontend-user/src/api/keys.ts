import { apiClient } from './client'
import type { ApiKey, BatchApiKeyUsageStats, CreateApiKeyRequest, Group, PaginatedResponse, UpdateApiKeyRequest } from '@/types'

export async function listKeys(params: Record<string, unknown> = {}): Promise<PaginatedResponse<ApiKey>> {
  const { data } = await apiClient.get<PaginatedResponse<ApiKey>>('/keys', { params })
  return data
}

export async function createKey(payload: CreateApiKeyRequest): Promise<ApiKey> {
  const { data } = await apiClient.post<ApiKey>('/keys', payload)
  return data
}

export async function updateKey(id: number, payload: UpdateApiKeyRequest): Promise<ApiKey> {
  const { data } = await apiClient.put<ApiKey>(`/keys/${id}`, payload)
  return data
}

export async function deleteKey(id: number): Promise<void> {
  await apiClient.delete(`/keys/${id}`)
}

export async function listAvailableGroups(): Promise<Group[]> {
  const { data } = await apiClient.get<Group[]>('/groups/available')
  return data
}

export async function getApiKeysUsage(apiKeyIds: number[]): Promise<Record<string, BatchApiKeyUsageStats>> {
  const { data } = await apiClient.post<{ stats: Record<string, BatchApiKeyUsageStats> }>('/usage/dashboard/api-keys-usage', {
    api_key_ids: apiKeyIds
  })
  return data.stats || {}
}
