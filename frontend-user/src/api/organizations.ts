import { apiClient } from './client'
import type {
  Organization,
  OrganizationAPIKey,
  OrganizationAPIKeyListQuery,
  CreateOrganizationAPIKeyPayload,
  OrganizationBalanceTransaction,
  OrganizationBillingOverview,
  OrganizationGroup,
  OrganizationInvitation,
  OrganizationInvitationResponse,
  OrganizationInvitationListQuery,
  OrganizationListQuery,
  OrganizationMember,
  OrganizationMemberListQuery,
  OrganizationTransactionListQuery,
  OrganizationUsageListQuery,
  OrganizationUsageResponse,
  OrganizationDashboard,
  OrganizationUsageAnalytics,
  OrganizationUsageRecordsResponse,
  OrganizationUsageRecordDetail,
  OrganizationPlatformQuota,
  OrganizationAuditLog,
  OrganizationOption,
  PaginatedResponse,
  UpdateOrganizationAPIKeyPayload
} from '@/types'

const base = '/organizations'

function normalizePage<T>(data: PaginatedResponse<T> | T[], page = 1, pageSize = 20): PaginatedResponse<T> {
  if (!Array.isArray(data)) return data
  return { items: data, total: data.length, page, page_size: pageSize, pages: 1 }
}

export async function list(params: OrganizationListQuery = {}, signal?: AbortSignal): Promise<PaginatedResponse<Organization>> { const { data } = await apiClient.get<PaginatedResponse<Organization> | Organization[]>(base, { params, signal }); return normalizePage(data, params.page, params.page_size) }
export async function create(name: string): Promise<Organization> { const { data } = await apiClient.post<Organization>(base, { name }); return data }
export async function get(id: number): Promise<Organization> { const { data } = await apiClient.get<Organization>(`${base}/${id}`); return data }
export async function dashboard(id: number, range: '1h' | '24h' | '7d' | '30d' = '7d'): Promise<OrganizationDashboard> { const { data } = await apiClient.get<OrganizationDashboard>(`${base}/${id}/dashboard`, { params: { range } }); return data }
export async function update(id: number, payload: Partial<Pick<Organization, 'name' | 'default_monthly_budget_usd' | 'default_rpm_limit'>>): Promise<Organization> { const { data } = await apiClient.patch<Organization>(`${base}/${id}`, payload); return data }
export async function transferOwnership(id: number, userId: number): Promise<void> { await apiClient.post(`${base}/${id}/transfer-ownership`, { user_id: userId }) }
export async function leave(id: number): Promise<void> { await apiClient.post(`${base}/${id}/leave`) }

export async function members(id: number, params: OrganizationMemberListQuery = {}): Promise<PaginatedResponse<OrganizationMember>> { const { data } = await apiClient.get<PaginatedResponse<OrganizationMember> | OrganizationMember[]>(`${base}/${id}/members`, { params }); return normalizePage(data, params.page, params.page_size) }
export async function memberOptions(id: number, params: { page?: number; page_size?: number; search?: string } = {}): Promise<PaginatedResponse<OrganizationOption>> { const { data } = await apiClient.get<PaginatedResponse<OrganizationOption>>(`${base}/${id}/members/options`, { params }); return data }
export async function updateMember(id: number, userId: number, payload: Record<string, unknown>): Promise<OrganizationMember> { const { data } = await apiClient.patch<OrganizationMember>(`${base}/${id}/members/${userId}`, payload); return data }
export async function removeMember(id: number, userId: number): Promise<void> { await apiClient.delete(`${base}/${id}/members/${userId}`) }

export async function invitations(id: number, params: OrganizationInvitationListQuery = {}): Promise<PaginatedResponse<OrganizationInvitation>> { const { data } = await apiClient.get<PaginatedResponse<OrganizationInvitation> | OrganizationInvitation[]>(`${base}/${id}/invitations`, { params }); return normalizePage(data, params.page, params.page_size) }
export async function invite(id: number, email: string, role: 'admin' | 'member'): Promise<OrganizationInvitation> { const { data } = await apiClient.post<OrganizationInvitation>(`${base}/${id}/invitations`, { email, role }); return data }
export async function revokeInvitation(id: number, invitationId: number): Promise<void> { await apiClient.delete(`${base}/${id}/invitations/${invitationId}`) }
export async function acceptInvitation(token: string): Promise<Organization> { const { data } = await apiClient.post<Organization>(`/organization-invitations/${encodeURIComponent(token)}/accept`); return data }
export async function myInvitations(params: OrganizationInvitationListQuery = {}): Promise<PaginatedResponse<OrganizationInvitation>> { const { data } = await apiClient.get<PaginatedResponse<OrganizationInvitation> | OrganizationInvitation[]>('/organization-invitations', { params }); return normalizePage(data, params.page, params.page_size) }
export async function invitationByToken(token: string): Promise<OrganizationInvitation> { const { data } = await apiClient.get<OrganizationInvitation>(`/organization-invitations/${encodeURIComponent(token)}`); return data }
export async function respondToInvitation(invitationId: number, action: 'accept' | 'decline'): Promise<OrganizationInvitationResponse> { const { data } = await apiClient.post<OrganizationInvitationResponse>('/organization-invitations/respond', { invitation_id: invitationId, action }); return data }

export async function groups(id: number): Promise<OrganizationGroup[]> { const { data } = await apiClient.get<OrganizationGroup[]>(`${base}/${id}/groups/available`); return data }
export async function keys(id: number, params: OrganizationAPIKeyListQuery = {}): Promise<PaginatedResponse<OrganizationAPIKey>> { const { data } = await apiClient.get<PaginatedResponse<OrganizationAPIKey> | OrganizationAPIKey[]>(`${base}/${id}/keys`, { params }); return normalizePage(data, params.page, params.page_size) }
export async function keyOptions(id: number, params: { page?: number; page_size?: number; search?: string } = {}): Promise<PaginatedResponse<OrganizationOption>> { const { data } = await apiClient.get<PaginatedResponse<OrganizationOption>>(`${base}/${id}/keys/options`, { params }); return data }
export async function createKey(id: number, payload: CreateOrganizationAPIKeyPayload): Promise<OrganizationAPIKey> { const { data } = await apiClient.post<OrganizationAPIKey>(`${base}/${id}/keys`, payload); return data }
export async function updateKey(id: number, keyId: number, payload: UpdateOrganizationAPIKeyPayload): Promise<OrganizationAPIKey> { const { data } = await apiClient.put<OrganizationAPIKey>(`${base}/${id}/keys/${keyId}`, payload); return data }
export async function deleteKey(id: number, keyId: number): Promise<void> { await apiClient.delete(`${base}/${id}/keys/${keyId}`) }
export async function transferKey(id: number, keyId: number, userId: number): Promise<OrganizationAPIKey> { const { data } = await apiClient.post<OrganizationAPIKey>(`${base}/${id}/keys/${keyId}/transfer`, { user_id: userId }); return data }

export async function usage(id: number, params: OrganizationUsageListQuery = {}): Promise<OrganizationUsageResponse> {
  const { data } = await apiClient.get<OrganizationUsageResponse>(`${base}/${id}/usage`, { params })
  if (data.total == null) {
    data.total = data.items.length; data.page = params.page || 1; data.page_size = params.page_size || 20; data.pages = 1
  }
  return data
}
export async function usageAnalytics(id: number, params: Record<string, unknown>): Promise<OrganizationUsageAnalytics> { const { data } = await apiClient.get<OrganizationUsageAnalytics>(`${base}/${id}/usage/analytics`, { params }); return data }
export async function usageRecords(id: number, params: Record<string, unknown>): Promise<OrganizationUsageRecordsResponse> { const { data } = await apiClient.get<OrganizationUsageRecordsResponse>(`${base}/${id}/usage/records`, { params }); return data }
export async function usageRecordDetail(id: number, kind: 'success' | 'failed', recordId: number): Promise<OrganizationUsageRecordDetail> { const { data } = await apiClient.get<OrganizationUsageRecordDetail>(`${base}/${id}/usage/records/${kind}/${recordId}`); return data }
export async function usageCSV(id: number, params: Record<string, unknown>): Promise<Blob> { const response = await apiClient.get(`${base}/${id}/usage/export.csv`, { params, responseType: 'blob' }); return response.data as Blob }
export async function platformQuotas(id: number): Promise<OrganizationPlatformQuota[]> { const { data } = await apiClient.get<OrganizationPlatformQuota[]>(`${base}/${id}/platform-quotas`); return data }
export async function auditLogs(id: number, params: Record<string, unknown> = {}): Promise<PaginatedResponse<OrganizationAuditLog>> { const { data } = await apiClient.get<PaginatedResponse<OrganizationAuditLog>>(`${base}/${id}/audit-logs`, { params }); return data }
export async function billing(id: number): Promise<OrganizationBillingOverview> { const { data } = await apiClient.get<OrganizationBillingOverview>(`${base}/${id}/billing/overview`); return data }
export async function transactions(id: number, params: OrganizationTransactionListQuery = {}): Promise<PaginatedResponse<OrganizationBalanceTransaction>> { const { data } = await apiClient.get<PaginatedResponse<OrganizationBalanceTransaction>>(`${base}/${id}/billing/transactions`, { params }); return data }
export async function transactionsCSV(id: number, params: Record<string, unknown> = {}): Promise<Blob> { const response = await apiClient.get(`${base}/${id}/billing/transactions/export.csv`, { params, responseType: 'blob' }); return response.data as Blob }
export async function redeem(id: number, code: string): Promise<OrganizationBillingOverview> { const { data } = await apiClient.post<OrganizationBillingOverview>(`${base}/${id}/billing/redeem`, { code }); return data }
