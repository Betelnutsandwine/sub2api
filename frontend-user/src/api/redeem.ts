import { apiClient } from './client'
import type { PersonalRedemptionsResponse } from '@/types'

export interface RedeemResult {
  id: number
  type: string
  value: number
  status: string
  group_id?: number | null
  validity_days: number
}

export async function redeem(code: string): Promise<RedeemResult> {
  const { data } = await apiClient.post<RedeemResult>('/redeem', { code })
  return data
}

export async function history(limit = 8): Promise<PersonalRedemptionsResponse> {
  const { data } = await apiClient.get<PersonalRedemptionsResponse>('/user-console/redemptions', {
    params: { limit }
  })
  return data
}
