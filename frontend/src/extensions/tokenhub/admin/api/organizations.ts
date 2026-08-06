import { apiClient } from '@/api/client'

export interface AdminOrganization {
  id: number
  name: string
  status: 'active' | 'suspended' | 'closed'
  balance: number
  frozen_balance: number
  member_count: number
  max_members: number
  created_by: number
  owner_email: string
  created_at: string
}

export type OrganizationQuotaPlatform = 'anthropic' | 'openai' | 'gemini' | 'antigravity' | 'grok'
export type OrganizationQuotaWindow = 'daily' | 'weekly' | 'monthly'

export interface AdminOrganizationPlatformQuota {
  platform: OrganizationQuotaPlatform
  daily_limit_usd: number | null
  weekly_limit_usd: number | null
  monthly_limit_usd: number | null
  daily_usage_usd: number
  weekly_usage_usd: number
  monthly_usage_usd: number
  daily_window_start?: string | null
  weekly_window_start?: string | null
  monthly_window_start?: string | null
}

export interface AdminOrganizationBalanceTransaction {
  id: number
  actor_user_id?: number
  type: string
  reference_type?: string
  reference_id?: string
  amount: number
  balance_after: number
  notes?: string
  created_at: string
}

export interface OrganizationBalanceHistoryResponse {
  items: AdminOrganizationBalanceTransaction[]
  total: number
  page: number
  page_size: number
  pages: number
}

export async function list(): Promise<AdminOrganization[]> {
  const { data } = await apiClient.get<AdminOrganization[]>('/admin/organizations')
  return data
}

export async function recharge(id: number, balance: number, notes = ''): Promise<AdminOrganization> {
  const { data } = await apiClient.post<AdminOrganization>(`/admin/organizations/${id}/balance`, {
    balance,
    notes,
  })
  return data
}

export async function refund(id: number, balance: number, notes = ''): Promise<AdminOrganization> {
  const { data } = await apiClient.post<AdminOrganization>(`/admin/organizations/${id}/refund`, {
    balance,
    notes,
  })
  return data
}

export async function balanceHistory(id: number, page = 1, pageSize = 20): Promise<OrganizationBalanceHistoryResponse> {
  const { data } = await apiClient.get<OrganizationBalanceHistoryResponse>(`/admin/organizations/${id}/balance-history`, {
    params: { page, page_size: pageSize },
  })
  return data
}

export async function platformQuotas(id: number): Promise<{ platform_quotas: AdminOrganizationPlatformQuota[] }> {
  const { data } = await apiClient.get<{ platform_quotas: AdminOrganizationPlatformQuota[] }>(`/admin/organizations/${id}/platform-quotas`)
  return data
}

export async function updatePlatformQuotas(
  id: number,
  quotas: Array<Pick<AdminOrganizationPlatformQuota, 'platform' | 'daily_limit_usd' | 'weekly_limit_usd' | 'monthly_limit_usd'>>,
): Promise<{ platform_quotas: AdminOrganizationPlatformQuota[] }> {
  const { data } = await apiClient.put<{ platform_quotas: AdminOrganizationPlatformQuota[] }>(`/admin/organizations/${id}/platform-quotas`, { quotas })
  return data
}

export async function resetPlatformQuota(
  id: number,
  platform: OrganizationQuotaPlatform,
  window: OrganizationQuotaWindow,
): Promise<{ platform_quotas: AdminOrganizationPlatformQuota[] }> {
  const { data } = await apiClient.post<{ platform_quotas: AdminOrganizationPlatformQuota[] }>(`/admin/organizations/${id}/platform-quotas/reset`, { platform, window })
  return data
}

export async function update(
  id: number,
  payload: { name: string; max_members: number },
): Promise<AdminOrganization> {
  const { data } = await apiClient.patch<AdminOrganization>(`/admin/organizations/${id}`, payload)
  return data
}

export const organizationsAPI = {
  list,
  recharge,
  refund,
  balanceHistory,
  platformQuotas,
  updatePlatformQuotas,
  resetPlatformQuota,
  update,
}

export default organizationsAPI
